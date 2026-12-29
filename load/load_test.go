package load

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// play gives the rules the same facts for some seconds and returns the last answer.
func play(rules *rules, now *time.Time, seconds int, facts facts) State {
	state := State{}
	for range seconds {
		*now = now.Add(time.Second)
		state = rules.next(*now, facts)
	}
	return state
}

func TestWhatMayRunWithoutAStream(t *testing.T) {
	rules, now := &rules{}, time.Now()
	state := play(rules, &now, 1, facts{})
	assert.Equal(t, State{MayCopy: true, BytesPerSecond: freeRate}, state)
	assert.EqualValues(t, 1_500_000, play(rules, &now, 1, facts{lineBits: 20e6}).BytesPerSecond, "0.6 of what was measured")

	state = play(rules, &now, 1, facts{recording: true, enabled: true})
	assert.False(t, state.MayCopy)
	assert.EqualValues(t, freeRate/4, state.BytesPerSecond, "somebody may drive from home")
	assert.NotEmpty(t, state.Why)
	assert.False(t, play(rules, &now, 5, facts{}).MayCopy, "the next enable may come at once")
	assert.True(t, play(rules, &now, 5, facts{}).MayCopy)

	assert.Zero(t, play(rules, &now, 1, facts{testing: true}).BytesPerSecond, "the test measures the connection")
	state = play(rules, &now, 1, facts{unknown: true})
	assert.True(t, state.Streaming)
	assert.EqualValues(t, leastRate, state.BytesPerSecond)
}

func TestUploadsBesideAStream(t *testing.T) {
	rules, now := &rules{}, time.Now()
	well := facts{live: true, wantedBits: 4e6}
	state := play(rules, &now, 55, well)
	assert.True(t, state.Streaming)
	assert.False(t, state.MayCopy)
	assert.Zero(t, state.BytesPerSecond, "the stream shows first how it does alone")
	first := play(rules, &now, 10, well).BytesPerSecond
	assert.InDelta(t, firstRate, first, firstRate*0.11)
	assert.EqualValues(t, mostInStream, play(rules, &now, 600, well).BytesPerSecond)

	bad := well
	bad.trouble = "the internet does not take all of it."
	assert.Zero(t, play(rules, &now, 1, bad).BytesPerSecond, "at once")
	assert.Zero(t, play(rules, &now, 55, well).BytesPerSecond)
	assert.InDelta(t, mostInStream/2, play(rules, &now, 8, well).BytesPerSecond, 1000)
	assert.InDelta(t, belowTrouble*mostInStream, play(rules, &now, 200, well).BytesPerSecond, 1000, "never as fast again")

	play(rules, &now, 1, bad)
	assert.Zero(t, play(rules, &now, 115, well).BytesPerSecond, "it came back soon, so longer")
	assert.NotZero(t, play(rules, &now, 10, well).BytesPerSecond)

	play(rules, &now, 1, facts{})
	assert.EqualValues(t, freeRate, play(rules, &now, 1, facts{}).BytesPerSecond, "the stream has ended")
	assert.Zero(t, play(rules, &now, 1, well).BytesPerSecond, "a new one begins alone again")
}

func TestUploadsTakeOnlyWhatTheStreamLeaves(t *testing.T) {
	for _, test := range []struct{ line, want float64 }{{6e6, 0}, {8e6, 125_000}, {50e6, mostInStream}} {
		rules, now := &rules{}, time.Now()
		state := play(rules, &now, 600, facts{live: true, wantedBits: 4e6, lineBits: test.line})
		assert.EqualValues(t, test.want, state.BytesPerSecond, "a line of %v", test.line)
		assert.NotEmpty(t, state.Why)
	}
}

func TestTroubleThatNeverEnds(t *testing.T) {
	rules, now := &rules{}, time.Now()
	for range 50 {
		play(rules, &now, 1000, facts{live: true})
		play(rules, &now, 3, facts{live: true, trouble: "x"})
	}
	assert.GreaterOrEqual(t, rules.rate, float64(leastRate))
	assert.LessOrEqual(t, rules.pause, longestPause)
}

func TestReadingTheLivestreamProgram(t *testing.T) {
	answer := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if answer == "" {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	obs, fails := false, error(nil)
	watcher := newWatcher(server.URL)
	watcher.obsRuns = func() (bool, error) { return obs, fails }
	look := func(text string) State {
		answer, watcher.rules, watcher.lookedAt = text, rules{}, time.Time{}
		return watcher.look(context.Background(), false, false)
	}
	assert.True(t, look("").MayCopy, "no program, no OBS")
	assert.True(t, look(`{"obs":{"connected":true}}`).MayCopy)
	assert.True(t, look(`{"obs":{"connected":true,"streaming":true}}`).Streaming)
	assert.True(t, look(`{"obs":{"open":true}}`).Streaming, "nobody can say")
	for _, health := range []string{`"congestion":0.4`, `"dropped_percent":2`, `"slow_percent":3`, `"reconnecting":true`} {
		state := look(`{"obs":{"connected":true,"streaming":true},"health":{` + health + `}}`)
		assert.Contains(t, state.Why, "trouble", health)
	}
	for _, busy := range []string{`"test":{"running":"The disk"}`, `"testing_upload":true`} {
		assert.Zero(t, look(`{"obs":{"connected":true},`+busy+`}`).BytesPerSecond)
	}
	obs = true
	assert.True(t, look("").Streaming, "OBS runs, and its program does not answer")
	obs, fails = false, errors.New("no list of programs")
	assert.True(t, look("").Streaming, "nobody can say whether OBS runs")
}

func TestUploadKeepsTheRate(t *testing.T) {
	for _, uploads := range []int{1, 3} {
		end := Pretend(State{BytesPerSecond: 400_000})
		began, done := time.Now(), make(chan int64)
		for range uploads {
			go func() {
				count, _ := io.Copy(io.Discard, Upload(context.Background(), bytes.NewReader(make([]byte, 400_000/uploads))))
				done <- count
			}()
		}
		for range uploads {
			assert.EqualValues(t, 400_000/uploads, <-done)
		}
		assert.InDelta(t, 0.9, time.Since(began).Seconds(), 0.3, "%d at once", uploads)
		end()
	}
}

func TestUploadStandsStill(t *testing.T) {
	defer Pretend(State{})()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	count, err := io.Copy(io.Discard, Upload(ctx, bytes.NewReader(make([]byte, 100))))
	assert.Zero(t, count)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestWhileFree(t *testing.T) {
	end := Pretend(State{})
	time.AfterFunc(100*time.Millisecond, end)
	began := time.Now()
	assert.NoError(t, WhileFree(context.Background(), func(context.Context) error { return nil }))
	assert.Greater(t, time.Since(began), 90*time.Millisecond, "it waited")

	broken := errors.New("broken")
	assert.Equal(t, broken, WhileFree(context.Background(), func(context.Context) error { return broken }))

	again := func() {}
	err := WhileFree(context.Background(), func(ctx context.Context) error {
		again = Pretend(State{})
		<-ctx.Done()
		return ctx.Err()
	})
	defer again()
	assert.Equal(t, ErrInterrupted, err)
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, WhileFree(ended, nil), context.Canceled)
}

func TestThePageSaysWhatNowSays(t *testing.T) {
	defer Pretend(State{Streaming: true, BytesPerSecond: 7, Why: "x"})()
	answer := httptest.NewRecorder()
	ServeHTTP(answer, nil)
	got := State{}
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &got))
	assert.Equal(t, Now(), got)
}

func TestMeter(t *testing.T) {
	meter := NewMeter()
	for began := time.Now(); time.Since(began) < 300*time.Millisecond; {
	}
	assert.Greater(t, meter.Percent(), 1.0)
}
