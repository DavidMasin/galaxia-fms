package stream

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestACameraThatJoinsALiveStreamIsKeptOff(t *testing.T) {
	studio := newTestStudio(t)
	studio.greet([]camera{{Name: "a"}, {Name: "b"}}, true)
	assert.Empty(t, studio.config.Cameras.Off, "the usual cameras, when this program starts during a stream")
	studio.greet([]camera{{Name: "a"}, {Name: "practice"}}, false)
	assert.Empty(t, studio.config.Cameras.Off, "somebody sees it on the page before the stream begins")

	cameras := []camera{{Name: "a", Live: true}, {Name: "phone", Live: true}}
	studio.greet(cameras, true)
	assert.False(t, cameras[0].Off)
	assert.True(t, cameras[1].Off)
	assert.Equal(t, []camera{cameras[0]}, onStream(cameras))
	studio.cameras = cameras

	again, err := NewStudio(studio.path) // After a restart.
	require.NoError(t, err)
	assert.Equal(t, []string{"phone"}, again.config.Cameras.Off)

	require.NoError(t, studio.KeepOff("phone", false))
	studio.greet(cameras, true)
	assert.False(t, cameras[1].Off, "a person let it on")
	require.NoError(t, studio.KeepOff("a", true))
	assert.Equal(t, "phone", firstLive(onStream(studio.cameras)))
	assert.Error(t, studio.KeepOff("nobody", true))

	old := studio.Config()
	old.Cameras.Off, old.Cameras.Seen, old.Auto.On = nil, nil, !old.Auto.On
	require.NoError(t, studio.SetConfig(old))
	assert.Equal(t, []string{"a"}, studio.config.Cameras.Off, "settings from a page opened long ago change nothing here")
	assert.NotEqual(t, old.Auto.On, studio.config.Auto.On)
}

func TestACameraWithFacesToBlurIsKeptOff(t *testing.T) {
	answer, status := `{"cameras":{"a":{"faces":true},"b":{"faces":false}}}`, http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	studio := newTestStudio(t)
	studio.lock.Lock()
	studio.cameras = []camera{{Name: "a", Label: "A", Live: true, Faces: true}, {Name: "b", Label: "B", Live: true}}
	studio.lock.Unlock()
	look := func() (off, shown []string) {
		faces, _ := newReceiver(server.URL).faces(context.Background())
		studio.lock.Lock()
		defer studio.lock.Unlock()
		studio.keepFacesOff(faces)
		return studio.config.Cameras.Off, studio.config.Cameras.FacesShown
	}
	off, _ := look()
	assert.Equal(t, []string{"a"}, off)
	require.Eventually(t, func() bool { return studio.State().Cameras[0].Off }, 5*time.Second, time.Millisecond)

	require.NoError(t, studio.KeepOff("a", false))
	off, shown := look()
	assert.Empty(t, off, "a person let it on")
	assert.Equal(t, []string{"a"}, shown)
	assert.Equal(t, []string{"A"}, facesOnStream(studio.State().Cameras))
	status = http.StatusInternalServerError
	_, shown = look()
	assert.Equal(t, []string{"a"}, shown, "no answer changes nothing")
	answer, status = `{"cameras":{}}`, http.StatusOK
	_, shown = look()
	assert.Empty(t, shown, "so that it is kept off when faces are to be blurred again")

	answer = `{"cameras":{"b":{"faces":true,"faces_live":true}}}`
	off, _ = look()
	assert.Empty(t, off, "chosen on the page for blurring")

	status = http.StatusNotFound
	_, blurs := newReceiver(server.URL).faces(context.Background())
	assert.False(t, blurs)
}
