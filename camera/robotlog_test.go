package camera

import (
	"context"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRobotLogsAreKeptWithTheFilm(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder = recorder
	fms := &pretendFms{clock: clock, state: "in_match", phase: "one", match: 7, ahead: 42 * time.Second}
	server := httptest.NewServer(fms)
	defer server.Close()
	follower, err := NewFmsFollower(server.URL, "", receiver, recorder, true)
	require.NoError(t, err)
	follower.now = clock.now
	follow := func() {
		require.NoError(t, follower.ask(context.Background()))
		recorder.mutex.Lock()
		recorder.tick(clock.now())
		recorder.mutex.Unlock()
	}
	empty := map[string]bool{}
	ask := func() error { return follower.askRobotLog(context.Background(), empty) }

	require.NoError(t, ask(), "the FMS has not answered yet")
	camera := plugIn(t, recorder, clock, "pi")
	began := clock.now()
	follow()
	camera.send(30)
	require.NoError(t, ask())
	assert.Empty(t, fms.asked, "not during a match")
	fms.happen("post_match", "")
	follow()
	clock.add(recordAfterEnd + time.Second)
	follow()
	recorder.finishing.Wait()

	assert.Error(t, ask(), "an FMS from before it knew this")
	assert.False(t, recorder.List().Recordings[0].RobotLog)

	// Somebody sets the FMS's clock: what counts is what it was during the match.
	fms.ahead = time.Hour
	clock.add(2 * askClockEvery)
	follow()
	fms.logs = []any{map[string]any{"match": "Practice 3", "team": 5951, "station": "R1",
		"start": began.Add(42*time.Second + 1500*time.Millisecond), "samples": map[string]any{"time": []float64{.5}},
		"report": map[string]any{"verdict": "good"}}}
	require.NoError(t, ask())
	recording := recorder.List().Recordings[0]
	assert.True(t, recording.RobotLog)
	from, to, _ := strings.Cut(fms.asked[len(fms.asked)-1], " ")
	asked, err := time.Parse(time.RFC3339Nano, from)
	require.NoError(t, err)
	assert.WithinDuration(t, began.Add(42*time.Second), asked, 50*time.Millisecond)
	until, err := time.Parse(time.RFC3339Nano, to)
	require.NoError(t, err)
	assert.InDelta(t, recording.Seconds, until.Sub(asked).Seconds(), 1.1)
	count := len(fms.asked)
	require.NoError(t, ask())
	assert.Len(t, fms.asked, count, "asked once")

	get := func(target, from string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		answer := httptest.NewRecorder()
		receiver.ServeHTTP(answer, r)
		return answer
	}
	target := "/recordings/" + strings.ReplaceAll(recording.Id, " ", "%20") + "/robots.json"
	answer := get(target, "127.0.0.1")
	assert.Equal(t, "application/json", answer.Header().Get("Content-Type"))
	var logs robotLogs
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &logs))
	require.Len(t, logs.Robots, 1)
	assert.Equal(t, 7.0, logs.BrownoutRiskVolts)
	assert.InDelta(t, 1.5, logs.Robots[0].StartsAt, 0.05)
	assert.JSONEq(t, `{"time":[0.5]}`, string(logs.Robots[0].Samples))
	assert.Equal(t, 200, get("/recordings/review", "127.0.0.1").Code)
	assert.Contains(t, get("/recordings/review.js", "127.0.0.1").Header().Get("Content-Type"), "javascript")
	assert.Equal(t, 403, get(target, "10.0.100.9").Code)
	assert.Equal(t, 403, get("/recordings/review", "10.0.100.9").Code)

	// Another start of the program knows it too, and deleting takes it along.
	recorder.disk.flush()
	other, err := NewRecorder(folder, 0)
	require.NoError(t, err)
	assert.True(t, other.List().Recordings[0].RobotLog)
	require.NoError(t, recorder.Delete(recording.Id))
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))
	require.NoError(t, recorder.keepRobotLog(recording.Id, []byte("{}")), "it came after the recording was deleted")
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))

	// The FMS knows of no match while this was recorded.
	fms.logs = []any{}
	_, err = recorder.StartByHand("Practice")
	require.NoError(t, err)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	require.NoError(t, ask())
	count = len(fms.asked)
	require.NoError(t, ask())
	assert.Len(t, fms.asked, count)
	assert.False(t, recorder.List().Recordings[0].RobotLog)
}
