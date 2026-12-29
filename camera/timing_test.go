package camera

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func film(t *testing.T, recorder *Recorder, camera *testCamera, count int) *Recording {
	camera.send(count)
	started, err := recorder.StartByHand("Practice")
	require.NoError(t, err)
	camera.send(20)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	return recorder.recordingOf(started.Id)
}

func (recorder *Recorder) recordingOf(id string) *Recording {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	one := recorder.find(id).clone()
	return &one
}

func TestACamerasDelayIsCorrectedAndKept(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	corrected := ""
	recorder.OnTiming = func(id string) { corrected = id }
	first := film(t, recorder, plugIn(t, recorder, clock, "goal"), 2)
	began := first.Cameras[0].StartsAt
	plan, err := recorder.LineUp(first.Id)
	require.NoError(t, err)
	name := first.Cameras[0].base + ".mp4"
	before := plan.Film(name)
	assert.InDelta(t, -3-began, before.Seconds, 0.001)
	assert.False(t, before.Sure, "nobody compared the clocks")

	assert.ErrorIs(t, recorder.Correct("no such one", "goal", 0.2, false), os.ErrNotExist)
	assert.Error(t, recorder.Correct(first.Id, "side", 0.2, false))
	assert.Error(t, recorder.Correct(first.Id, "goal", 7, false))
	assert.Error(t, recorder.Correct(first.Id, "goal", math.NaN(), false))
	assert.Empty(t, corrected)

	// What is seen 0.2 s late began 0.2 s earlier. A second correction is in place of the first one.
	require.NoError(t, recorder.Correct(first.Id, "goal", 0.5, false))
	require.NoError(t, recorder.Correct(first.Id, "goal", 0.2, true))
	assert.Equal(t, first.Id, corrected)
	plan, err = recorder.LineUp(first.Id)
	require.NoError(t, err)
	assert.InDelta(t, before.Seconds+0.2, plan.Film(name).Seconds, 0.0011)
	assert.True(t, plan.Film(name).Checked)
	recorder.Close()

	// Kept on the disk, for this camera and no other one.
	again, clock := newTestRecorder(t, folder, 0)
	assert.InDelta(t, began-0.2, again.recordingOf(first.Id).Cameras[0].StartsAt, 0.0011)
	clock.add(time.Hour)
	next := film(t, again, plugIn(t, again, clock, "goal"), 2)
	assert.InDelta(t, began-0.2, next.Cameras[0].StartsAt, 0.001)
	assert.True(t, next.Cameras[0].Checked)
	again.mutex.Lock()
	delete(again.tapes, "goal")
	again.mutex.Unlock()
	clock.add(time.Hour)
	other := film(t, again, plugIn(t, again, clock, "side"), 2)
	assert.InDelta(t, began, other.Cameras[0].StartsAt, 0.001)
	assert.False(t, other.Cameras[0].Checked)
}

func TestFilmsBesideTheRobotsClock(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	ahead := 100.0
	recorder.clockAhead, recorder.clockWithin, recorder.comparedAt = &ahead, 4*time.Millisecond, clock.now()
	one := film(t, recorder, plugIn(t, recorder, clock, "goal"), 2)
	assert.Equal(t, 5, one.ClockWithinMs)
	started := one.Started.Add(100*time.Second + 250*time.Millisecond) // By the FMS's clock.
	about := func(timing string) {
		data := `{"clock_unknown":false,"recordings":[{"id":"a","starts_at":0.4,"about":{"startUs":7000000` + timing + `}}]}`
		require.NoError(t, os.WriteFile(filepath.Join(recorder.folder, one.Id, robotValuesFile), []byte(data), 0o600))
		recorder.mutex.Lock()
		recorder.find(one.Id).RobotData = true
		recorder.mutex.Unlock()
	}
	name := one.Cameras[0].base + ".mp4"

	about(`,"timing":{"startedAt":"` + started.UTC().Format(time.RFC3339Nano) + `","withinMs":1.5}`)
	plan, err := recorder.LineUp(one.Id)
	require.NoError(t, err)
	assert.True(t, plan.Film(name).Sure, plan.Film(name).Why)
	assert.Equal(t, int64(7e6-3.25e6), plan.ZeroUs, "the robot's clock showed 7 s a quarter of a second after the start")

	about("") // An FMS from before.
	plan, err = recorder.LineUp(one.Id)
	require.NoError(t, err)
	assert.False(t, plan.Film(name).Sure)
	assert.Equal(t, int64(7e6-3.4e6), plan.ZeroUs)
}

func TestTheSurestComparisonOfTheClocksStays(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	var trips []time.Duration
	ahead := time.Hour
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trip := time.Millisecond
		if len(trips) > 0 {
			trip, trips = trips[0], trips[1:]
		}
		at := clock.now().Add(ahead) // The whole delay is on the way back, which is as wrong as it can be.
		clock.add(trip)
		_ = json.NewEncoder(w).Encode(map[string]int64{"us": at.UnixMicro()})
	}))
	defer fms.Close()
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	follower, err := NewFmsFollower(fms.URL, "", receiver, recorder, false)
	require.NoError(t, err)
	follower.now = clock.now
	ask := func(these ...time.Duration) (off time.Duration, within int) {
		trips = these
		require.NoError(t, follower.askClock(context.Background()))
		recorder.mutex.Lock()
		defer recorder.mutex.Unlock()
		return (time.Duration(*recorder.clockAhead*float64(time.Second)) - ahead).Abs(), recorder.clockWithinMs()
	}
	const ms = time.Millisecond
	off, within := ask(200*ms, 30*ms, 90*ms, 80*ms, 70*ms)
	assert.InDelta(t, 15*ms, off, float64(ms), "the fastest of the five")
	assert.Equal(t, 16, within)
	off, _ = ask(2 * ms)
	assert.InDelta(t, ms, off, float64(ms)/2)
	off, _ = ask(100*ms, 100*ms, 100*ms, 100*ms, 100*ms)
	assert.InDelta(t, ms, off, float64(ms)/2, "a slow one does not spoil it")
	ahead += 3 * time.Second
	off, _ = ask(100*ms, 100*ms, 100*ms, 100*ms, 100*ms)
	assert.InDelta(t, 50*ms, off, float64(ms), "but a clock that was set counts")
	clock.add(time.Hour)
	off, _ = ask(60*ms, 60*ms, 60*ms, 60*ms, 60*ms)
	assert.InDelta(t, 30*ms, off, float64(ms), "and so do an hour's drifts")
}

// ffmpeg takes a stream of JPEGs for 25 a second, whatever its camera sends.
func TestPicturesWithoutTimesGetTheirTimes(t *testing.T) {
	for _, source := range []Source{{KindNetwork, "http://10.0.100.61:8080/video"}, {KindPi, "0"}} {
		for _, way := range source.inputs("linux", 30) {
			arguments := outputArguments(way.filter, 30, "127.0.0.1:1")
			assert.Contains(t, arguments, arrivalTimes+"fps=1")
			assert.Contains(t, arguments, arrivalTimes+"fps=30,scale='min(1280,iw)':-2,format=yuv420p")
		}
	}
	for _, source := range []Source{{KindNetwork, "rtsp://10.0.100.60/stream"}, {KindUSB, "/dev/video0"}} {
		for _, way := range source.inputs("linux", 30) {
			assert.Empty(t, way.filter, "it tells the times itself")
		}
	}
}
