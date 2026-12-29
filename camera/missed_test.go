package camera

import (
	"context"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// missedBench is a robot whose enables the FMS tells as events and as recordings.
type missedBench struct {
	*enableBench
	missed *MissedEnables
}

func newMissedBench(t *testing.T) *missedBench {
	bench := &missedBench{enableBench: newEnableBench(t)}
	bench.missed = NewMissedEnables(bench.follower, bench.recorder)
	bench.look()
	bench.camera.send(5)
	return bench
}

func (bench *missedBench) look() { _ = bench.missed.look(context.Background()) }

func (bench *missedBench) event(on bool) {
	at := bench.clock.now().Add(bench.fms.ahead)
	event := map[string]any{"type": "robot.disabled", "data": map[string]any{"reason": "disabled", "at": at}}
	if on {
		event = map[string]any{"type": "robot.enabled", "data": map[string]any{"mode": "teleop", "at": at}}
	}
	bench.fms.happen("pre_match", "", event)
}

func (bench *missedBench) settle() {
	bench.clock.add(missedSettles)
	bench.look()
	bench.recorder.finishing.Wait()
}

func (bench *missedBench) recordings() []Recording {
	bench.recorder.finishing.Wait()
	return bench.recorder.List().Recordings
}

func TestAShortEnableIsSavedAfterwards(t *testing.T) {
	bench := newMissedBench(t)
	began := bench.clock.now()
	bench.event(true)
	bench.camera.send(5)
	bench.event(false)
	bench.camera.send(20)
	bench.look()
	assert.Empty(t, bench.recordings(), "it may still get its own film")
	bench.settle()

	list := bench.recordings()
	require.Len(t, list, 1)
	film := list[0]
	assert.Equal(t, KindEnable, film.Kind)
	assert.True(t, film.Recovered)
	assert.True(t, film.Short)
	assert.Empty(t, film.NoFilm)
	assert.WithinDuration(t, began.Add(-recordBefore), film.Started, time.Millisecond)
	assert.True(t, strings.HasPrefix(film.Id, began.Format("2006-01-02 15-04-05 ")), film.Id)
	assert.Equal(t, []Mark{{At: 3, Kind: "phase", Text: "Driving"}, {At: 3.33, Kind: "phase", Text: "Disabled"}}, film.Marks)
	require.Len(t, film.Cameras, 1)
	assert.Empty(t, film.Cameras[0].Problem)
	assert.Less(t, film.Cameras[0].StartsAt, 3.0)
	assert.Greater(t, film.Cameras[0].StartsAt+film.Cameras[0].Seconds, 4.0)
	checkVideo(t, filepath.Join(bench.folder, film.Id, "pi.mp4"))
	assert.False(t, bench.recorder.Recording())

	// Once, also when somebody deletes it, and after a restart.
	bench.settle()
	require.Len(t, bench.recordings(), 1)
	require.NoError(t, bench.recorder.Delete(film.Id))
	bench.settle()
	bench.recorder.disk.flush()
	bench.missed = NewMissedEnables(bench.follower, bench.recorder)
	bench.settle()
	assert.Empty(t, bench.recordings())
}

func TestWhatHasAFilmIsLeftAlone(t *testing.T) {
	bench := newMissedBench(t)
	bench.askRobot()
	bench.robot(true)
	bench.event(true)
	bench.askRobot()
	for range 15 {
		bench.clock.add(time.Second)
		bench.askRobot()
		bench.look()
	}
	bench.robot(false)
	bench.event(false)
	bench.askRobot()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.saved()
	bench.askRobot()
	bench.settle()
	list := bench.recordings()
	require.Len(t, list, 1)
	assert.False(t, list[0].Recovered)
}

// The film that EnableFollower began of a touch is thrown away, and the one from the memory stays.
func TestATouchThatWasSeenIsOneRecording(t *testing.T) {
	bench := newMissedBench(t)
	bench.askRobot()
	bench.robot(true)
	bench.event(true)
	bench.askRobot()
	bench.camera.send(6)
	bench.robot(false)
	bench.event(false)
	bench.askRobot()
	bench.look()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.askRobot()
	bench.askRobot()
	assert.Equal(t, 1, bench.recorder.List().Touches)
	bench.settle()
	list := bench.recordings()
	require.Len(t, list, 1)
	assert.True(t, list[0].Short)
	assert.NotEmpty(t, list[0].Cameras[0].File)
	assert.Zero(t, bench.recorder.List().Touches)
}

func TestWithoutAFilmItSaysWhy(t *testing.T) {
	bench := newMissedBench(t)
	bench.event(true)
	bench.clock.add(4 * time.Second)
	bench.event(false)
	bench.clock.add(2 * keepTape)
	bench.camera.send(1) // What is older leaves the memory.
	bench.look()
	list := bench.recordings()
	require.Len(t, list, 1)
	assert.Equal(t, whyLate, list[0].NoFilm)
	assert.False(t, list[0].Recovered)
	assert.Empty(t, list[0].Cameras)
	assert.False(t, list[0].GoingOn)
	assert.Equal(t, 12.0, list[0].Seconds)

	// It stays, also when the FMS has nothing about the robot.
	bench.recorder.nothingMore(list[0].Id)
	require.Len(t, bench.recordings(), 1)

	// While this program does not run. The robot's recordings tell of it when the FMS has started again too.
	bench.recorder.disk.flush()
	bench.clock.add(time.Minute)
	bench.robot(true)
	bench.clock.add(3 * time.Second)
	bench.robot(false)
	bench.saved()
	bench.clock.add(5 * time.Minute)
	bench.askRobot()
	require.Len(t, bench.recorder.List().Missed, 1)
	bench.missed = NewMissedEnables(bench.follower, bench.recorder)
	bench.look()
	list = bench.recordings()
	require.Len(t, list, 2)
	assert.NotEmpty(t, list[0].NoFilm)
	assert.Empty(t, bench.recorder.List().Missed, "it is not told twice")

	// Longer ago than that nothing is made up any more.
	bench.robot(true)
	bench.clock.add(3 * time.Second)
	bench.robot(false)
	bench.saved()
	bench.clock.add(time.Hour)
	bench.look()
	assert.Len(t, bench.recordings(), 2)
}

func TestAnEnableWithoutCamerasSaysWhy(t *testing.T) {
	bench := newMissedBench(t)
	bench.recorder.mutex.Lock()
	clear(bench.recorder.tapes)
	bench.recorder.mutex.Unlock()
	bench.askRobot()
	bench.robot(true)
	bench.event(true)
	bench.askRobot()
	bench.clock.add(3 * time.Second)
	bench.robot(false)
	bench.event(false)
	bench.askRobot()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.saved()
	bench.askRobot()
	require.Len(t, bench.recordings(), 1)
	bench.settle()
	list := bench.recordings()
	require.Len(t, list, 1)
	assert.Equal(t, whyNoCamera, list[0].NoFilm)
}

func TestAnEnableThatIsAboutToBeForgotten(t *testing.T) {
	bench := newMissedBench(t)
	bench.event(true)
	bench.camera.send(20)
	bench.clock.add(missedAtRisk)
	bench.look()
	list := bench.recordings()
	require.Len(t, list, 1, "it still goes on, and its start would be lost")
	assert.NotEmpty(t, list[0].Cameras[0].File)
	bench.look()
	require.Len(t, bench.recordings(), 1)
}

func TestTheFmsStartedAgain(t *testing.T) {
	bench := newMissedBench(t)
	bench.event(true)
	bench.look()
	bench.camera.send(20)
	bench.fms.events = nil
	bench.settle()
	assert.Len(t, bench.recordings(), 1, "what was known before is not forgotten")
	bench.event(true)
	bench.camera.send(3)
	bench.event(false)
	bench.settle()
	assert.Len(t, bench.recordings(), 2)
}

func TestAClockThatWasSet(t *testing.T) {
	bench := newMissedBench(t)
	bench.event(true)
	bench.camera.send(5)
	bench.event(false)
	bench.fms.ahead += time.Hour
	bench.clock.add(askClockEvery + time.Second)
	bench.follow()
	bench.settle()
	assert.Empty(t, bench.recordings(), "rather none than another minute's film")
	bench.event(true)
	bench.camera.send(5)
	bench.event(false)
	bench.settle()
	assert.Len(t, bench.recordings(), 1)
}

func TestEnablesThatNobodyWants(t *testing.T) {
	bench := newMissedBench(t)
	no, yes := false, true
	_, err := bench.recorder.choose(choicesChange{Enables: &no})
	require.NoError(t, err)
	bench.event(true)
	bench.camera.send(5)
	bench.event(false)
	bench.settle()
	_, err = bench.recorder.choose(choicesChange{Enables: &yes})
	require.NoError(t, err)
	bench.settle()
	assert.Empty(t, bench.recordings())
	bench.recorder.disk.flush()
	data, err := os.ReadFile(filepath.Join(bench.folder, missedFile))
	require.NoError(t, err)
	var notes missedNotes
	require.NoError(t, json.Unmarshal(data, &notes))
	assert.False(t, notes.Since.IsZero())
}

func TestStretchesWithoutOthers(t *testing.T) {
	at := func(seconds int) time.Time { return time.Unix(int64(seconds), 0) }
	one := span{at(10), at(20)}
	for name, test := range map[string]struct{ others, left []span }{
		"nothing":   {nil, []span{one}},
		"beside":    {[]span{{at(0), at(10)}, {at(20), at(30)}}, []span{one}},
		"all":       {[]span{{at(0), at(15)}, {at(14), at(30)}}, nil},
		"its start": {[]span{{at(0), at(12)}}, []span{{at(12), at(20)}}},
		"inside":    {[]span{{at(12), at(14)}, {at(16), at(17)}}, []span{{at(10), at(12)}, {at(14), at(16)}, {at(17), at(20)}}},
	} {
		assert.Equal(t, test.left, one.without(test.others), name)
	}
}
