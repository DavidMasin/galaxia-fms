package stream

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
