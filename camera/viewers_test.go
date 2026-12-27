package camera

import (
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestViewersFromTheFieldApp(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.ViewersFile = filepath.Join(t.TempDir(), "viewers.json")
	receiver.Viewers, _ = ParseViewers("10.0.100.9")
	look := func(from, method, path string) int {
		return request(receiver, method, path, from, "10.0.100.20:8791", nil).Code
	}
	write := func(text string) { assert.Nil(t, os.WriteFile(receiver.ViewersFile, []byte(text), 0o644)) }
	assert.Equal(t, http.StatusForbidden, look("10.0.100.5", "GET", "/cameras.json"), "no file")
	write(`["10.0.100.5"]`)
	assert.Equal(t, http.StatusOK, look("10.0.100.5", "GET", "/cameras.json"))
	assert.Equal(t, http.StatusOK, look("10.0.100.9", "GET", "/cameras.json"), "the program's own setting still holds")
	assert.Equal(t, http.StatusForbidden, look("10.0.100.6", "GET", "/cameras.json"))
	assert.Equal(t, http.StatusForbidden, look("10.0.100.5", "POST", "/api/cameras/a"), "looking is not changing")
	for _, text := range []string{`[]`, `["10.0.100.50"]`, `{"10.0.100.5"`, `["0.0.0.0/0"]`, ``} {
		write(text)
		assert.Equal(t, http.StatusForbidden, look("10.0.100.5", "GET", "/cameras.json"), text)
	}
}

func TestAViewerTakenOffTheListStopsSeeing(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.ViewersFile = filepath.Join(t.TempDir(), "viewers.json")
	assert.Nil(t, os.WriteFile(receiver.ViewersFile, []byte(`["10.0.100.5"]`), 0o644))
	stream := newVideoStream()
	receiver.feeds["a"] = &feed{Name: "a", video: stream}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = netip.MustParseAddrPort("10.0.100.5:5000").String()
		receiver.ServeHTTP(w, r)
	}))
	defer server.Close()
	connection, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:]+"/live/a", nil)
	if !assert.Nil(t, err) {
		return
	}
	defer connection.Close()
	assert.Nil(t, os.Remove(receiver.ViewersFile))
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
				stream.send([]byte("piece"))
			}
		}
	}()
	_ = connection.SetReadDeadline(time.Now().Add(6 * time.Second))
	for err == nil {
		_, _, err = connection.ReadMessage()
	}
	assert.NotContains(t, err.Error(), "timeout")
}
