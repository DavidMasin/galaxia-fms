package fieldctl

import (
	"context"
	"github.com/stretchr/testify/assert"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTheDoorLeadsToOnePageOnly(t *testing.T) {
	field, _ := newJoinField(t)
	door := field.JoinDoor()
	for _, test := range []struct{ method, host, path, to string }{
		{"GET", "join.local", "/", "/join"}, {"GET", "JOIN.local:80", "/join", "/join"}, {"GET", "join.internal", "/", "/join"},
		{"GET", "10.0.100.5", "/", "/join"}, {"GET", "join.local", "/join/sign", "/join/sign"},
		{"GET", "join.local", "/api/state", ""}, {"POST", "join.local", "/", ""}, {"GET", "evil.example", "/", ""},
		{"GET", "join.local", "/join/get/Linux-x86_64", ""}, {"GET", "join.local", "//evil.example", ""},
	} {
		request := httptest.NewRequest(test.method, "http://x/", nil)
		request.Host, request.URL.Path = test.host, test.path
		recorder := httptest.NewRecorder()
		door.ServeHTTP(recorder, request)
		if test.to == "" {
			assert.Equal(t, http.StatusNotFound, recorder.Code, "%+v", test)
			continue
		}
		assert.Equal(t, http.StatusFound, recorder.Code, "%+v", test)
		assert.Equal(t, "http://10.0.100.5:8770"+test.to, recorder.Header().Get("Location"), "%+v", test)
	}
}

// The door opens on the field address, gives port 80 up for the sign-in page, and the name is only said while it leads
// somewhere.
func TestTheDoorAndTheSignInPageShareAPort(t *testing.T) {
	field, _ := newJoinField(t)
	free := func() int {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		assert.NoError(t, err)
		defer listener.Close()
		return listener.Addr().(*net.TCPAddr).Port
	}
	for _, mode := range field.Profile.Modes {
		if mode.Address.Kind == "static" {
			mode.Address.Ip = "127.0.0.1"
		}
	}
	field.shortName.port, field.shortName.secure = free(), free()
	field.SetJoinPrograms([]JoinProgram{{File: "galaxia-join.exe"}})
	assert.Empty(t, field.localName(JoinName))
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { field.runShortName(ctx); close(ended) }()
	assert.Eventually(t, field.shortName.answers, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "http://join.local", field.JoinStart().Short)
	assert.Equal(t, "127.0.0.1", field.localName(JoinName))
	networkMutex.Lock()
	field.Profile.Access.On = true
	networkMutex.Unlock()
	assert.Eventually(t, func() bool { return !field.shortName.answers() }, 5*time.Second, 10*time.Millisecond)
	stop()
	<-ended
}
