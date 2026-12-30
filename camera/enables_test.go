package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// enableBench is a robot that the FMS records, and a camera, in the test's time.
type enableBench struct {
	*replayBench
	enables *EnableFollower
	camera  *testCamera
	going   *robotEnable
	over    []robotEnable // The oldest first.
	on      bool
}

func newEnableBench(t *testing.T) *enableBench {
	bench := &enableBench{replayBench: newReplayBench(t)}
	bench.follow() // So that the clocks are known: the FMS's is 42 seconds ahead.
	bench.enables = NewEnableFollower(bench.follower, bench.recorder)
	bench.camera = plugIn(t, bench.recorder, bench.clock, "pi")
	bench.camera.send(20)
	return bench
}

// robot enables or disables the robot, as the FMS notes it.
func (bench *enableBench) robot(on bool) {
	now := bench.clock.now().Add(bench.fms.ahead)
	mode := disabledMode
	if on {
		mode = "teleop"
	}
	if bench.going == nil {
		bench.going = &robotEnable{Id: now.Format("20060102-150405"), Started: now, GoingOn: true}
	}
	bench.going.Modes = append(bench.going.Modes, struct {
		Mode string  `json:"mode"`
		At   float64 `json:"at"`
	}{mode, now.Sub(bench.going.Started).Seconds()})
	bench.going.Seconds = now.Sub(bench.going.Started).Seconds()
	bench.on = on
}

// saved is what the FMS does 3 seconds after the robot was disabled.
func (bench *enableBench) saved() {
	bench.going.GoingOn = false
	bench.over, bench.going = append(bench.over, *bench.going), nil
}

func (bench *enableBench) askRobot() {
	robot := bench.fms.robot
	robot.enabled, robot.mode, robot.more = &bench.on, "teleop", map[string]any{"recording": bench.going}
	robot.recordings = nil
	for _, one := range bench.over {
		var told map[string]any
		data, _ := json.Marshal(one)
		_ = json.Unmarshal(data, &told)
		robot.recordings = append([]map[string]any{told}, robot.recordings...)
	}
	if len(robot.recordings) > 0 {
		robot.more["newest"] = robot.recordings[0]
	}
	_ = bench.enables.ask(context.Background())
	bench.tick()
}

func (bench *enableBench) newest() Recording { return bench.recorder.List().Recordings[0] }

func TestAnEnableIsRecordedFromTheStart(t *testing.T) {
	bench := newEnableBench(t)
	list := bench.recorder.List()
	assert.True(t, list.Choices.Enables)
	assert.Equal(t, askNewOn, list.EnablesAsk)
	bench.askRobot()
	bench.clock.add(300 * time.Millisecond)
	bench.robot(true)
	began := bench.clock.now()
	bench.clock.add(200 * time.Millisecond)
	bench.askRobot()
	film := bench.newest()
	assert.WithinDuration(t, began, film.Started.Add(recordBefore), 5*time.Millisecond, "when it was enabled, and not when this heard of it")
	assert.Equal(t, []Mark{{At: 3, Kind: "phase", Text: "Driving"}}, film.Marks)

	// Enabled for 1.1 seconds, which looks like half a second when asked now and then.
	bench.clock.add(400 * time.Millisecond)
	bench.askRobot()
	bench.clock.add(500 * time.Millisecond)
	bench.robot(false)
	bench.askRobot()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.saved()
	bench.askRobot()
	assert.False(t, bench.recorder.Recording())
	require.Len(t, bench.recorder.List().Recordings, 1)
	assert.Equal(t, 4.1, bench.newest().Marks[1].At)
	assert.Empty(t, bench.recorder.List().Missed)
}

func TestTheFmsIsGoneForAWhile(t *testing.T) {
	bench := newEnableBench(t)
	bench.askRobot()
	lose := func(gone time.Duration) {
		bench.fms.robot.status = 502
		for range int(gone / time.Second) {
			bench.clock.add(time.Second)
			bench.askRobot()
		}
		bench.fms.robot.status = 0
	}
	// In the middle of an enable: one film goes on.
	bench.robot(true)
	bench.askRobot()
	lose(time.Minute)
	assert.Contains(t, bench.recorder.List().EnablesProblem, "does not answer")
	bench.askRobot()
	assert.Empty(t, bench.recorder.List().EnablesProblem)
	bench.robot(false)
	bench.askRobot()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.saved()
	bench.askRobot()
	bench.askRobot()
	require.Len(t, bench.recorder.List().Recordings, 1)
	marks := []string{}
	for _, mark := range bench.newest().Marks {
		marks = append(marks, mark.Text)
	}
	assert.Equal(t, []string{"Driving", "Not known", "Driving", "Disabled"}, marks)

	// Enabled while it is gone, and still enabled afterwards: the film goes back to there.
	bench.fms.robot.status = 502
	bench.askRobot()
	bench.clock.add(5 * time.Second)
	bench.camera.send(1)
	bench.robot(true)
	began := bench.clock.now()
	bench.camera.send(20)
	bench.clock.add(20 * time.Second)
	bench.fms.robot.status = 0
	bench.askRobot()
	assert.WithinDuration(t, began, bench.newest().Started.Add(recordBefore), 5*time.Millisecond)
	bench.robot(false)
	bench.askRobot()
	bench.clock.add(recordAfterEnable + time.Second)
	bench.saved()
	bench.askRobot()
	bench.askRobot()
	require.Len(t, bench.recorder.List().Recordings, 2)

	// It came and went: once just now, so that the cameras' last seconds have it, and once before that.
	short := func(before time.Duration) time.Time {
		bench.clock.add(before)
		bench.robot(true)
		began := bench.clock.now()
		bench.clock.add(4 * time.Second)
		bench.robot(false)
		bench.clock.add(4 * time.Second)
		bench.saved()
		return began
	}
	bench.fms.robot.status = 502
	bench.askRobot()
	long := short(10 * time.Second)
	recent := short(70 * time.Second)
	bench.fms.robot.status = 0
	bench.askRobot()
	bench.askRobot()
	list := bench.recorder.List()
	require.Len(t, list.Recordings, 3)
	assert.WithinDuration(t, recent, list.Recordings[0].Started.Add(recordBefore), 5*time.Millisecond)
	assert.Len(t, list.Recordings[0].Marks, 2)
	require.Len(t, list.Missed, 1)
	assert.WithinDuration(t, long, list.Missed[0].Started, 5*time.Millisecond)
	assert.Equal(t, whyFmsLost, list.Missed[0].Why)
}

func TestTheProgramIsEndedInAnEnable(t *testing.T) {
	bench := newEnableBench(t)
	bench.askRobot()
	bench.robot(true)
	bench.askRobot()
	bench.camera.send(20)
	// As after a crash: what the disk has at this moment is what the next start finds.
	bench.recorder.disk.flush()
	folder := t.TempDir()
	require.NoError(t, os.CopyFS(folder, os.DirFS(bench.folder)))
	next, err := NewRecorder(folder, 0)
	require.NoError(t, err)
	t.Cleanup(next.Close)
	next.finishing.Wait()
	next.now = bench.clock.now
	told := make(chan Recording, 5)
	next.OnFinished(func(recording Recording) { told <- recording })
	first := <-told
	assert.True(t, first.CutOff)
	assert.Positive(t, first.Seconds)
	require.Len(t, first.Cameras, 1)
	checkVideo(t, filepath.Join(folder, first.Id, "pi.mp4"))

	bench.follower.recorder, bench.recorder = next, next
	bench.enables = NewEnableFollower(bench.follower, next)
	bench.askRobot()
	list := next.List()
	require.Len(t, list.Recordings, 2)
	assert.Equal(t, "Robot enabled, part 2", list.Recordings[0].Match)
	assert.Equal(t, first.Id, list.Recordings[0].Follows)
	assert.Equal(t, list.Recordings[0].Id, list.Recordings[1].GoesOnIn)
	assert.WithinDuration(t, bench.clock.now(), list.Recordings[0].Started.Add(recordBefore), time.Second, "not over the film before it")
	assert.Empty(t, list.Missed)
}

// The FMS answers the new program before the cut-off film is finished, as on a computer that has just started.
func TestTheCutOffFilmIsFinishedLate(t *testing.T) {
	for name, again := range map[string]bool{"the same enable": false, "a new enable": true} {
		t.Run(name, func(t *testing.T) {
			bench := newEnableBench(t)
			bench.askRobot()
			bench.robot(true)
			bench.askRobot()
			bench.camera.send(20)
			bench.recorder.disk.flush()
			folder := t.TempDir()
			next, err := NewRecorder(folder, 0)
			require.NoError(t, err)
			t.Cleanup(next.Close)
			next.now = bench.clock.now
			require.NoError(t, os.CopyFS(folder, os.DirFS(bench.folder)))
			finish := make(chan struct{})
			next.disk.add(func() { <-finish })
			id := bench.newest().Id
			data, err := os.ReadFile(filepath.Join(folder, id, recordingFile))
			require.NoError(t, err)
			cut := &Recording{}
			require.NoError(t, json.Unmarshal(data, cut))
			next.mutex.Lock()
			next.list = append(next.list, cut)
			next.rescue(cut)
			next.mutex.Unlock()

			if again {
				bench.clock.add(5 * time.Second)
				bench.robot(false)
				bench.clock.add(time.Second)
				bench.robot(true)
			}
			bench.follower.recorder, bench.recorder = next, next
			bench.enables = NewEnableFollower(bench.follower, next)
			bench.askRobot()
			assert.Equal(t, enableName, next.List().Recordings[0].Match, "not known yet")
			close(finish)
			next.finishing.Wait()
			bench.askRobot()
			list := next.List()
			require.Len(t, list.Recordings, 2)
			first, second := list.Recordings[1], list.Recordings[0]
			assert.True(t, first.CutOff)
			if again {
				assert.Equal(t, enableName, second.Match)
				assert.Empty(t, second.Follows)
				assert.Empty(t, first.GoesOnIn)
				return
			}
			assert.Equal(t, "Robot enabled, part 2", second.Match)
			assert.Equal(t, 2, second.Part)
			assert.Equal(t, first.Id, second.Follows)
			assert.Equal(t, second.Id, first.GoesOnIn)
		})
	}
}

func TestWhyThereIsNoFilm(t *testing.T) {
	bench := newEnableBench(t)
	// Before the program ran.
	bench.robot(true)
	bench.clock.add(2 * time.Second)
	bench.robot(false)
	bench.clock.add(10 * time.Minute)
	bench.saved()
	bench.askRobot()
	require.Len(t, bench.recorder.List().Missed, 1)
	assert.Equal(t, whyNotRunning, bench.recorder.List().Missed[0].Why)

	// And a moment before it ran, when the cameras were not there yet either.
	soon := newEnableBench(t)
	delete(soon.recorder.tapes, "pi")
	soon.robot(true)
	soon.clock.add(2 * time.Second)
	soon.robot(false)
	soon.clock.add(4 * time.Second)
	soon.saved()
	soon.camera = plugIn(t, soon.recorder, soon.clock, "pi")
	soon.camera.send(10)
	soon.askRobot()
	require.Len(t, soon.recorder.List().Missed, 1)
	assert.Equal(t, whyNotRunning, soon.recorder.List().Missed[0].Why)
	assert.Empty(t, soon.recorder.List().Recordings)

	// The disk is full.
	bench.recorder.freeSpace = func(string) (uint64, error) { return 1 << 30, nil }
	bench.recorder.checkDisk()
	bench.robot(true)
	bench.askRobot()
	bench.clock.add(2 * time.Second)
	bench.robot(false)
	bench.askRobot()
	bench.clock.add(4 * time.Second)
	bench.saved()
	bench.askRobot()
	list := bench.recorder.List()
	require.Len(t, list.Missed, 2)
	assert.Equal(t, diskFull, list.Missed[0].Why)
	assert.Empty(t, list.Recordings)

	// There is no robot: nothing is broken, and the page can say so.
	bench.fms.robot.enabled, bench.fms.robot.more = nil, map[string]any{"problem": "Looking for the robot."}
	require.NoError(t, bench.enables.ask(context.Background()))
	list = bench.recorder.List()
	assert.Equal(t, "Looking for the robot.", list.EnablesWaits)
	assert.Empty(t, list.EnablesProblem)
}

func TestWhatWasChosenAboutEnables(t *testing.T) {
	for _, one := range []struct {
		file, ask string
		on        bool
	}{
		{"", askNewOn, true},
		{`{"keep_gb": 200, "keep_days": 0}`, "", true},
		{`{"enables": true, "keep_days": 0}`, "", true},
		{`{"enables": false, "keep_gb": 200, "keep_days": 0}`, askOldOff, false},
		{`{"enables": false, "enables_chosen": true, "keep_days": 0}`, "", false},
		{`{"ena`, askUnreadable, false},
	} {
		folder := t.TempDir()
		if one.file != "" {
			require.NoError(t, os.WriteFile(filepath.Join(folder, choicesFile), []byte(one.file), 0o644))
		}
		recorder, err := NewRecorder(folder, 1<<30)
		require.NoError(t, err)
		assert.Equal(t, one.on, recorder.choices.Enables, one.file)
		assert.Equal(t, one.ask, recorder.enablesAsk, one.file)
		// Whoever answers is not asked again, and what somebody turned off stays off.
		no := false
		_, err = recorder.choose(choicesChange{Enables: &no})
		require.NoError(t, err)
		assert.Empty(t, recorder.enablesAsk)
		again, err := NewRecorder(folder, 1<<30)
		require.NoError(t, err)
		assert.False(t, again.choices.Enables)
		assert.Empty(t, again.enablesAsk)
	}
	recorder, err := NewRecorder(t.TempDir(), 0)
	require.NoError(t, err)
	recorder.OnlyWhenAsked()
	assert.False(t, recorder.choices.Enables)
}

func TestOthersAreToldOfRecordings(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	var news []string
	record := func(name string) string {
		recorder.mutex.Lock()
		session, err := recorder.startNow(KindEnable, name)
		require.NoError(t, err)
		clock.add(time.Second)
		recorder.stop(session)
		recorder.mutex.Unlock()
		recorder.finishing.Wait()
		return session.Id
	}
	early := record("early")
	recorder.OnFinished(func(recording Recording) {
		assert.False(t, recording.GoingOn)
		news = append(news, "finished "+recording.Match)
	})
	recorder.OnChanged(func(recording Recording) { news = append(news, fmt.Sprint("changed ", recording.Kept)) })
	recorder.OnDeleted(func(recording Recording, byPerson bool) {
		news = append(news, fmt.Sprint("deleted ", recording.Match, " ", byPerson))
	})
	settle := func() {
		for _, one := range recorder.onFinished {
			one.waiting.flush()
		}
		for _, one := range recorder.onChanged {
			one.waiting.flush()
		}
		for _, one := range recorder.onDeleted {
			one.waiting.flush()
		}
	}
	settle()
	record("late")
	settle()
	require.NoError(t, recorder.Keep(early, true))
	settle()
	require.NoError(t, recorder.Delete(early))
	settle()
	assert.Equal(t, []string{"finished early", "finished late", "changed true", "deleted early true"}, news)
}

func TestTheRoomForManyEvenings(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 100<<30)
	assert.Nil(t, recorder.List().Evenings)
	recorder.mutex.Lock()
	sizes := map[*Recording]int64{}
	for day := range 10 {
		for i := range 4 {
			recording := &Recording{Id: fmt.Sprint(day, "-", i), Kind: KindEnable, Seconds: 60, Cameras: []*RecordedCamera{{Name: "pi", Bytes: 2 << 30}},
				Started: clock.now().Add(time.Duration(day-9)*24*time.Hour + time.Duration(i-3)*time.Minute)}
			if i == 0 {
				recording.Kind = KindMatch
			}
			recorder.list, sizes[recording] = append(recorder.list, recording), 2<<30
		}
	}
	recorder.usedBytes, recorder.freeBytes = 80<<30, 500<<30
	evenings := recorder.evenings(clock.now())
	assert.InDelta(t, 12.5, evenings.Fit, 0.01)
	assert.InDelta(t, 8<<30, evenings.Bytes, 10)
	assert.Empty(t, recorder.tooOld(clock.now(), sizes))

	// Something else fills the disk: enables of earlier evenings go, one after the other, and nothing else does.
	recorder.freeBytes = 7 << 30
	old := recorder.tooOld(clock.now(), sizes)
	require.Len(t, old, 2)
	assert.Equal(t, []string{"0-1", "0-2"}, []string{old[0].Id, old[1].Id})
	recorder.freeBytes = 0
	recorder.list = recorder.list[36:]
	assert.Empty(t, recorder.tooOld(clock.now(), sizes), "tonight's stay")
	recorder.list = nil
	recorder.mutex.Unlock()
}

func TestTheFmsHearsOfMatchesToo(t *testing.T) {
	var recordings []Recording
	for i := range 500 {
		recording := Recording{Kind: KindEnable}
		if i >= 300 {
			recording.Kind = KindMatch
		}
		recordings = append(recordings, recording)
	}
	picked := worthReporting(recordings)
	assert.Len(t, picked, reportRecordings)
	assert.Equal(t, KindMatch, picked[reportEnables].Kind)
	assert.Len(t, worthReporting(recordings[:300]), reportRecordings)
	assert.Equal(t, KindEnable, worthReporting(recordings[:300])[199].Kind)
	assert.Empty(t, worthReporting(nil))
}

func TestAskForTheNewestOnly(t *testing.T) {
	bench := newReplayBench(t)
	for range 3 { // In the same second.
		bench.recorder.mutex.Lock()
		session, err := bench.recorder.startNow(KindHand, "Same")
		require.NoError(t, err)
		bench.recorder.stop(session)
		bench.recorder.mutex.Unlock()
	}
	bench.recorder.finishing.Wait()
	var list RecordingList
	answer := bench.ask("GET", "/recordings.json?"+url.Values{"newest": {"2"}}.Encode(), "127.0.0.1", "")
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &list))
	require.Len(t, list.Recordings, 2)
	assert.Equal(t, 3, list.Total)
	assert.Equal(t, "2026-12-25 18-30-00 Same 3", list.Recordings[0].Id)
}

func TestFilesOfOthersBesideAFilm(t *testing.T) {
	before := besideFilms
	defer func() { besideFilms = before }()
	keepsBeside("preview-*.jpg", "notes/*.json")
	assert.Panics(t, func() { keepsBeside("*") })
	bench := newReplayBench(t)
	record := func() string {
		bench.recorder.mutex.Lock()
		session, err := bench.recorder.startNow(KindHand, "Notes")
		require.NoError(t, err)
		bench.recorder.stop(session)
		bench.recorder.mutex.Unlock()
		bench.recorder.finishing.Wait()
		folder := filepath.Join(bench.folder, session.Id)
		require.NoError(t, os.Mkdir(filepath.Join(folder, "notes"), 0o755))
		for _, name := range []string{"preview-pi.jpg", "notes/a.json"} {
			require.NoError(t, os.WriteFile(filepath.Join(folder, name), make([]byte, 5000), 0o644))
		}
		return session.Id
	}
	id := record()
	bench.recorder.checkDisk()
	assert.Greater(t, bench.recorder.List().UsedBytes, int64(10_000))
	require.NoError(t, bench.recorder.Delete(id))
	assert.NoDirExists(t, filepath.Join(bench.folder, id))
	id = record()
	own := filepath.Join(bench.folder, id, "my notes.txt")
	require.NoError(t, os.WriteFile(own, nil, 0o644))
	require.NoError(t, bench.recorder.Delete(id))
	assert.FileExists(t, own)
	assert.NoFileExists(t, filepath.Join(bench.folder, id, "preview-pi.jpg"))
}
