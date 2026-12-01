package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
	"time"
)

func TestTimerGamesAndControls(t *testing.T) {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	list := profile.TimerGames()
	assert.NotEmpty(t, list)
	var rebuilt *TimerGame
	for i := range list {
		if list[i].Id == "rebuilt-style" {
			rebuilt = &list[i]
		}
	}
	if assert.NotNil(t, rebuilt) {
		assert.Equal(t, 20.0, rebuilt.Phases[0].Duration)
		assert.Equal(t, "start", rebuilt.Phases[0].StartSound) // match_start is start.wav
	}

	timer := &Timer{}
	now := time.Now()
	_, err := timer.Do("game", "rebuilt-style", now)
	assert.Nil(t, err)
	state, _ := timer.Do("start", "", now)
	assert.True(t, state.Running)
	state, _ = timer.Do("pause", "", now.Add(5*time.Second))
	assert.InDelta(t, 5, state.Paused, 0.01)
	state, _ = timer.Do("start", "", now.Add(10*time.Second))
	assert.Equal(t, now.Add(5*time.Second).Unix(), state.StartedAt.Unix())
	state, _ = timer.Do("reset", "", now)
	assert.False(t, state.Running)
	_, err = timer.Do("launch", "", now)
	assert.NotNil(t, err)
}
