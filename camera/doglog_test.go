package camera

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// pretendTeam is a team's storage and DogLog's Cloud, with parts that say little.
type pretendTeam struct {
	settings dogsync.Settings
	storage  map[string]string // What is in each file.
	record   *dogsync.Record
	seen     doglog.Recording
	version  string
}

func (team *pretendTeam) parts() dogLogParts {
	return dogLogParts{
		settings: func() dogsync.Settings { return team.settings },
		why:      func() string { return "" },
		plan: func(_ context.Context, recording doglog.Recording, _ bool) (dogsync.Plan, error) {
			plan := dogsync.Plan{Go: true}
			for _, film := range recording.Films {
				plan.Films = append(plan.Films, dogsync.Local{Name: film.Name, Kind: dogsync.KindVideo, Path: film.File})
			}
			return plan, nil
		},
		describe: func(recording doglog.Recording, files []dogsync.Local) (dogsync.Description, error) {
			team.seen = recording
			about := dogsync.Description{Key: "run", Files: map[string]dogsync.FileDescription{}}
			for _, file := range files {
				about.Files[file.Name] = dogsync.FileDescription{Path: file.Name}
			}
			return about, nil
		},
		join: func(recording doglog.Recording, to io.Writer, open func(string) (io.ReadCloser, error)) error {
			for _, robot := range recording.Robots {
				part, err := open(robot.ID)
				if os.IsNotExist(err) {
					continue
				}
				if _, err := io.Copy(to, part); err != nil {
					return err
				}
				_ = part.Close()
			}
			return nil
		},
		version: func(string) string { return team.version },
		room:    func(context.Context, string, int64) error { return nil },
		link:    func(id string) string { return "link to " + id },
		forget:  func(string) {},
		storage: team, cloud: team,
	}
}

func (team *pretendTeam) Put(_ context.Context, path, file string) error {
	data, err := os.ReadFile(file)
	team.storage[path] = string(data)
	return err
}

func (team *pretendTeam) Size(_ context.Context, path string) (int64, error) {
	return int64(len(team.storage[path])), nil
}

func (team *pretendTeam) Remove(_ context.Context, path string) error {
	delete(team.storage, path)
	return nil
}

func (team *pretendTeam) Tidy(context.Context, func(string) bool) error { return nil }

func (team *pretendTeam) Change(_ context.Context, change dogsync.Change) (dogsync.Outcome, error) {
	team.record = change.Want
	return dogsync.Outcome{Id: "cloud"}, nil
}

func (team *pretendTeam) files() []string { return slices.Sorted(maps.Keys(team.storage)) }

func (bench *replayBench) sendsTo(team *pretendTeam) *DogLog {
	sender, err := newDogLog(bench.recorder, bench.follower, team.parts())
	require.NoError(bench.t, err)
	return sender
}

func comesToRest(t *testing.T, sender *DogLog) {
	for range 100 {
		if !sender.queue.Round(context.Background()) {
			return
		}
	}
	t.Fatal("it does not come to rest")
}

// anEnable records one film in which the robot was enabled twice.
func (bench *replayBench) anEnable() string {
	camera := plugIn(bench.t, bench.recorder, bench.clock, "pi")
	bench.follow()
	bench.recorder.mutex.Lock()
	session, err := bench.recorder.startNow(KindEnable, "Robot enabled")
	bench.recorder.mutex.Unlock()
	require.NoError(bench.t, err)
	camera.send(40)
	bench.recorder.mutex.Lock()
	bench.recorder.stop(session)
	bench.recorder.mutex.Unlock()
	bench.recorder.finishing.Wait()
	began := session.Started.Add(bench.fms.ahead)
	robot := bench.fms.robot
	robot.recordings = []map[string]any{
		{"id": "20261225-183002", "started": began.Add(2 * time.Second), "seconds": 0.5, "startUs": 92_000_000, "driver": "Noa"},
		{"id": "20261225-183001", "started": began.Add(time.Second), "seconds": 0.5, "startUs": 91_000_000, "team": 5987,
			"modes": []any{map[string]any{"mode": "auto", "at": 0}}},
	}
	robot.files = map[string]string{"/20261225-183001/log.wpilog": "first,", "/20261225-183002/log.wpilog": "second"}
	return session.Id
}

func TestARecordingGoesToDogLog(t *testing.T) {
	bench := newReplayBench(t)
	team := &pretendTeam{storage: map[string]string{},
		settings: dogsync.Settings{On: true, Name: "Pretend", Team: "one", Since: bench.clock.now()}}
	sender := bench.sendsTo(team)
	id := bench.anEnable()
	state := func() DogLogState {
		recording := bench.recorder.List().Recordings[0]
		require.NotNil(t, recording.DogLog)
		return *recording.DogLog
	}
	comesToRest(t, sender)
	assert.Equal(t, "waiting", state().State, "the FMS has not told yet which logs there are")
	assert.Empty(t, team.storage)

	bench.fms.robot.own = map[string]any{"state": "waiting"}
	require.NoError(t, bench.follower.askRobotValues(context.Background(), map[string]*emptyLog{}))
	comesToRest(t, sender)
	assert.Equal(t, []string{"field", "pi"}, team.files())
	assert.Equal(t, "first,second", team.storage["field"])
	film, err := os.ReadFile(bench.recorder.folder + "/" + id + "/pi.mp4")
	require.NoError(t, err)
	assert.True(t, string(film) == team.storage["pi"], "the film as it is")
	assert.Equal(t, []string{"registered", "run", "cloud", "link to cloud", ""},
		[]string{state().State, state().Run, state().Id, state().Link, state().Problem})
	require.Len(t, team.seen.Robots, 2)
	assert.Equal(t, int64(91_000_000), team.seen.Robots[0].StartUs)
	assert.Equal(t, 5987, team.seen.Robots[0].Team)
	assert.InDelta(t, 1, team.seen.Robots[0].StartsAt, 0.01)
	assert.Equal(t, []doglog.Mode{{Mode: "auto"}}, team.seen.Robots[0].Modes)
	told, _ := json.Marshal(team.seen)
	assert.NotContains(t, string(told), "Noa", "no driver leaves the computer")

	// The robot's own log comes later, for one of the two.
	robot := bench.fms.robot
	robot.own = map[string]any{"state": "ready"}
	robot.files["/20261225-183002/own.wpilog"] = "own"
	sender.queue.Again(id)
	comesToRest(t, sender)
	assert.Equal(t, []string{"field", "own", "pi"}, team.files())
	assert.Equal(t, "own", team.storage["own"])

	// Marked later: both logs once more. One that the FMS has deleted stays as it was sent.
	team.version = "marked"
	robot.files = map[string]string{"/20261225-183001/log.wpilog": "marked"}
	sender.queue.Again(id)
	comesToRest(t, sender)
	assert.Equal(t, []string{"marked", "own"}, []string{team.storage["field"], team.storage["own"]})
	assert.Equal(t, "registered", state().State)

	// What a page sees, and what it can ask for.
	var list struct {
		DogLog     DogLogSummary
		Recordings []struct{ Doglog DogLogState }
	}
	require.NoError(t, json.Unmarshal(bench.ask("GET", "/recordings.json", "127.0.0.1", "").Body.Bytes(), &list))
	assert.Equal(t, DogLogSummary{Connected: true, Storage: "Pretend"}, list.DogLog)
	assert.Equal(t, "registered", list.Recordings[0].Doglog.State)
	target := "/recordings/" + url.PathEscape(id)
	delete(team.storage, "pi")
	assert.Equal(t, 403, bench.ask("POST", target+"/doglog", "10.0.100.7", "{}").Code)
	assert.Equal(t, 404, bench.ask("POST", "/recordings/never/doglog", "127.0.0.1", "{}").Code)
	assert.Equal(t, 200, bench.ask("POST", target+"/doglog", "127.0.0.1", "{}").Code)
	comesToRest(t, sender)
	assert.Contains(t, team.storage, "pi")

	// The same after a new start of the program.
	bench.recorder.disk.flush()
	again, err := NewRecorder(bench.recorder.folder, 0)
	require.NoError(t, err)
	t.Cleanup(again.Close)
	require.NotNil(t, again.List().Recordings[0].DogLog)
	assert.Equal(t, "link to cloud", again.List().Recordings[0].DogLog.Link)

	assert.Equal(t, 200, bench.ask("POST", target+"/delete", "127.0.0.1", "{}").Code)
	comesToRest(t, sender)
	assert.Empty(t, team.storage)
	assert.Nil(t, team.record)
}

func TestADeletedFilmOfMakingRoomStaysInDogLog(t *testing.T) {
	bench := newReplayBench(t)
	team := &pretendTeam{storage: map[string]string{}, settings: dogsync.Settings{On: true, Since: bench.clock.now()}}
	sender := bench.sendsTo(team)
	id := bench.anEnable()
	require.NoError(t, bench.follower.askRobotValues(context.Background(), map[string]*emptyLog{}))
	comesToRest(t, sender)
	require.Len(t, team.storage, 2)
	assert.False(t, sender.isGone(id))
	bench.recorder.mutex.Lock()
	recording := bench.recorder.find(id)
	bench.recorder.mutex.Unlock()
	bench.recorder.disk.flush()
	require.NoError(t, bench.recorder.removeFiles(recording))
	bench.recorder.checkDisk()
	assert.Empty(t, bench.recorder.List().Recordings)
	assert.True(t, sender.isGone(id))
	comesToRest(t, sender)
	assert.Len(t, team.storage, 2)
	assert.NotNil(t, team.record)
}

func TestNothingGoesToDogLogInThisVersion(t *testing.T) {
	bench := newReplayBench(t)
	id := bench.anEnable()
	assert.Nil(t, bench.recorder.List().DogLog, "a program without it says nothing")
	assert.Equal(t, 409, bench.ask("POST", "/recordings/"+url.PathEscape(id)+"/doglog", "127.0.0.1", "{}").Code)
	sender, err := newDogLog(bench.recorder, bench.follower, newDogLogParts(bench.recorder))
	require.NoError(t, err)
	comesToRest(t, sender)
	list := bench.recorder.List()
	assert.Equal(t, &DogLogSummary{}, list.DogLog)
	assert.Nil(t, list.Recordings[0].DogLog)
	answer := bench.ask("POST", "/recordings/"+url.PathEscape(id)+"/doglog", "127.0.0.1", "{}")
	assert.Equal(t, 409, answer.Code)
	assert.Contains(t, answer.Body.String(), "not connected")
}

func TestAnFmsThatStopsInTheMiddleOfALog(t *testing.T) {
	bench := newReplayBench(t)
	id := bench.anEnable()
	require.NoError(t, bench.follower.askRobotValues(context.Background(), map[string]*emptyLog{}))
	team := &pretendTeam{storage: map[string]string{}, settings: dogsync.Settings{On: true, Since: bench.clock.now().Add(-time.Hour)}}
	sender := bench.sendsTo(team)
	bench.fms.robot.status = 503
	_, err := sender.logs(context.Background(), id, t.TempDir(), nil)
	assert.ErrorIs(t, err, dogsync.ErrNotYet)
	bench.fms.robot.status = 0
	// Deleted in the FMS to make room.
	bench.fms.robot.files = nil
	folder := t.TempDir()
	logs, err := sender.logs(context.Background(), id, folder, nil)
	require.NoError(t, err)
	assert.Empty(t, logs.Files)
	assert.True(t, strings.HasPrefix(logs.Problem, "There is no log"))
	left, _ := os.ReadDir(folder)
	assert.Empty(t, left)
}
