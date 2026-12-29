package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func timerAt(running bool, elapsed float64) practiceRun {
	var timer practiceTimer
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) // Its clock is not ours.
	_ = json.Unmarshal([]byte(`{"games":[{"id":"other"},{"id":"a","name":"Game A","phases":[
		{"name":"One","duration":5},{"name":"Two","duration":10}]}],"state":{"game":"a"}}`), &timer)
	timer.Now = now
	timer.State.Running, timer.State.Paused = running, elapsed
	if running {
		timer.State.StartedAt = now.Add(-time.Duration(elapsed * float64(time.Second)))
	}
	return timer.run()
}

func TestPracticeIsRecorded(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	fms, err := NewFmsFollower("10.0.100.5", "", nil, recorder, true)
	require.NoError(t, err)
	practice, err := NewPracticeFollower("", fms, recorder)
	require.NoError(t, err)
	assert.Equal(t, "http://10.0.100.5:8770", practice.address)
	camera := plugIn(t, recorder, clock, "pi")
	camera.send(10)
	at := func(running bool, elapsed float64) {
		clock.add(500 * time.Millisecond)
		practice.follow(timerAt(running, elapsed))
		recorder.mutex.Lock()
		recorder.tick(clock.now())
		recorder.mutex.Unlock()
	}
	state := func() FmsState {
		state := fms.State()
		practice.show(&state)
		return state
	}
	at(false, 0)
	assert.False(t, recorder.Recording())
	assert.False(t, state().Practice)

	at(true, 0.2)
	assert.True(t, recorder.Recording())
	shown := state()
	assert.True(t, shown.Practice && shown.Running)
	assert.Equal(t, []any{"Practice, Game A", "One", 5}, []any{shown.Match, shown.State, shown.SecondsLeft})
	camera.send(10)
	at(true, 5.5)
	at(false, 6) // Paused, and on again.
	clock.add(30 * time.Second)
	at(false, 6)
	assert.True(t, recorder.Recording())
	at(true, 6.5)
	at(true, 15.5) // The timer goes on counting after the match.
	assert.False(t, state().Running)
	clock.add(3 * time.Second)
	at(true, 19)
	assert.True(t, recorder.Recording())
	clock.add(3 * time.Second)
	at(true, 23)
	assert.False(t, recorder.Recording())
	at(true, 24)
	at(false, 0)
	assert.False(t, recorder.Recording())
	recorder.finishing.Wait()
	recordings := recorder.List().Recordings
	require.Len(t, recordings, 1)
	assert.Equal(t, KindMatch, recordings[0].Kind)
	var marks []string
	for _, mark := range recordings[0].Marks {
		marks = append(marks, mark.Text)
	}
	assert.Equal(t, []string{"One", "Two", "Paused", "End"}, marks)
	assert.InDelta(t, 3-0.2, recordings[0].Marks[0].At, 0.02)

	// Started by mistake: not kept. Begun again in the middle: two recordings.
	at(true, 1)
	at(false, 0)
	assert.Len(t, recorder.List().Recordings, 1)
	clock.add(time.Second)
	at(true, 1)
	at(true, 8)
	clock.add(time.Second)
	at(true, 0.5)
	assert.Len(t, recorder.List().Recordings, 3)
	// A pause that lasts ends it.
	at(true, 7)
	at(false, 7)
	clock.add(longestPause)
	at(false, 7)
	at(false, 7)
	assert.False(t, recorder.Recording())

	// A match of the FMS is recorded on its own.
	fms.match, fms.game = &fmsMatch{State: "in_match"}, &fmsGame{}
	at(true, 8)
	assert.False(t, recorder.Recording())
	assert.False(t, state().Practice)
}

func TestAskThePracticeTimer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/timer", r.URL.Path)
		_, _ = fmt.Fprint(w, `{"games":[{"id":"a","name":"A","phases":[{"name":"One","duration":15}]}],
			"now":"2026-12-26T01:00:10.5+02:00",
			"state":{"game":"a","running":true,"startedAt":"2026-12-26T01:00:00.25+02:00","paused":0,"revision":3}}`)
	}))
	defer server.Close()
	practice, err := NewPracticeFollower(server.URL, nil, nil)
	require.NoError(t, err)
	timer, err := practice.ask(context.Background())
	require.NoError(t, err)
	run := timer.run()
	assert.True(t, run.running)
	assert.InDelta(t, 10.25, run.elapsed, 0.001)
}
