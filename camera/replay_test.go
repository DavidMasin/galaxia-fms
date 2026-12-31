package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pretendRobot answers what the FMS answers about the robot.
type pretendRobot struct {
	status     int // Not 0: every answer is this refusal.
	enabled    *bool
	mode       string
	more       map[string]any   // Else that it answers about the robot now.
	recordings []map[string]any // The newest first.
	flood      string           // A value that changes too often for one answer.
	asked      []string
	files      map[string]string // Logs, by their address after the recordings'.
	own        any               // What a recording says of the robot's own log.
}

func (robot *pretendRobot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	robot.asked = append(robot.asked, r.URL.Path)
	path, isRecording := strings.CutPrefix(r.URL.Path, "/api/v1/robot/recordings")
	switch {
	case robot.status != 0:
		w.WriteHeader(robot.status)
	case r.URL.Path == "/api/v1/robot":
		answer := map[string]any{"enabled": robot.enabled, "mode": robot.mode, "pins": []string{"/Arm/Angle"}}
		maps.Copy(answer, robot.more)
		answerJson(w, 200, answer)
	case isRecording && path == "":
		answerJson(w, 200, map[string]any{"recordings": robot.recordings})
	case strings.HasSuffix(path, "/values"):
		values := []any{}
		for _, name := range []string{"/Drive/Speed", "/Arm/Angle", "/SmartDashboard/BatteryVoltage", "/Field/gate/beam"} {
			values = append(values, map[string]any{"name": name, "kind": map[bool]string{true: "flag", false: "number"}[strings.HasPrefix(name, "/Field/")]})
		}
		values = append(values, map[string]any{"name": "/Text", "kind": "text"})
		answerJson(w, 200, map[string]any{"values": values})
	case strings.HasSuffix(path, "/series"):
		series := []any{}
		for _, name := range r.URL.Query()["name"] {
			if name == robot.flood {
				_, _ = w.Write([]byte(`{"series":[`)) // Broken off, as an answer that is too long is.
				return
			}
			if strings.HasPrefix(name, "/Field/") {
				series = append(series, map[string]any{"name": name, "kind": "flag", "times": []float64{0, 1, 2, 3},
					"values": []bool{false, true, true, false}})
			} else {
				series = append(series, map[string]any{"name": name, "kind": "number", "times": []float64{0, 1}, "values": []any{1.5, nil}})
			}
		}
		answerJson(w, 200, map[string]any{"series": series})
	case robot.files[path] != "":
		_, _ = w.Write([]byte(robot.files[path]))
	case isRecording && strings.Count(path, "/") == 1:
		answerJson(w, 200, map[string]any{"id": path[1:], "ownLog": robot.own})
	default:
		http.NotFound(w, r)
	}
}

type replayBench struct {
	t        *testing.T
	folder   string
	recorder *Recorder
	clock    *testClock
	fms      *pretendFms
	follower *FmsFollower
	receiver *Receiver
}

func newReplayBench(t *testing.T) *replayBench {
	bench := &replayBench{t: t, folder: t.TempDir()}
	bench.recorder, bench.clock = newTestRecorder(t, bench.folder, 0)
	var err error
	bench.receiver, err = NewReceiver(t.TempDir())
	require.NoError(t, err)
	bench.receiver.Recorder = bench.recorder
	bench.fms = &pretendFms{clock: bench.clock, state: "pre_match", ahead: 42 * time.Second, robot: &pretendRobot{}, runs: []any{}}
	server := httptest.NewServer(bench.fms)
	t.Cleanup(server.Close)
	bench.follower, err = NewFmsFollower(server.URL, "", bench.receiver, bench.recorder, true)
	require.NoError(t, err)
	bench.follower.now = bench.clock.now
	return bench
}

func (bench *replayBench) follow() {
	require.NoError(bench.t, bench.follower.ask(context.Background()))
	bench.tick()
}

func (bench *replayBench) tick() {
	bench.recorder.mutex.Lock()
	defer bench.recorder.mutex.Unlock()
	bench.recorder.tick(bench.clock.now())
}

func (bench *replayBench) ask(method, target, from, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
	r.Header.Set("Content-Type", "application/json")
	answer := httptest.NewRecorder()
	bench.receiver.ServeHTTP(answer, r)
	return answer
}

func TestARunHasTheRobotsValuesBesideItsFilm(t *testing.T) {
	bench := newReplayBench(t)
	camera := plugIn(t, bench.recorder, bench.clock, "pi")
	bench.fms.happen("in_match", "one")
	began := bench.clock.now().Add(bench.fms.ahead)
	bench.follow()
	camera.send(40)
	bench.fms.runs = []any{
		map[string]any{"id": 8, "startedAt": began.Add(time.Hour)},
		map[string]any{"id": 7, "startedAt": began.Add(500 * time.Millisecond), "driver": "Noa", "partName": "Driving", "marks": []float64{1.5}},
	}
	bench.fms.robot.recordings = []map[string]any{
		{"id": "20261225-183500", "started": began.Add(time.Hour), "seconds": 9},
		{"id": "20261225-183001", "started": began.Add(time.Second), "seconds": 1, "goingOn": true, "team": 5951},
		{"id": "20261225-180000", "started": began.Add(-time.Hour), "seconds": 60},
	}
	bench.fms.happen("post_match", "")
	bench.follow()
	bench.clock.add(recordAfterEnd + time.Second)
	bench.follow()
	bench.recorder.finishing.Wait()

	empty := map[string]*emptyLog{}
	fill := func() Recording {
		require.NoError(t, bench.follower.askRobotValues(context.Background(), empty))
		return bench.recorder.List().Recordings[0]
	}
	recording := fill()
	require.NotNil(t, recording.Run)
	assert.Equal(t, []any{7, "Noa", "Driving", []float64{1.5}},
		[]any{recording.Run.Id, recording.Run.Driver, recording.Run.Part, recording.Run.Marks})
	assert.InDelta(t, 3.5, recording.Run.StartsAt, 0.01)
	assert.False(t, recording.RobotData, "the robot's recording still goes on")
	bench.fms.robot.recordings[1]["goingOn"] = false
	bench.clock.add(askEmptyAgain + time.Second)
	// One value too many for an answer does not take the others with it.
	bench.fms.robot.flood = "/Arm/Angle"
	recording = fill()
	require.True(t, recording.RobotData)
	assert.Equal(t, []string{"20261225-183001"}, recording.Robots)

	target := "/recordings/" + url.PathEscape(recording.Id)
	read := func() (values robotValues) {
		require.NoError(t, json.Unmarshal(bench.ask("GET", target+"/robot.json", "127.0.0.1", "").Body.Bytes(), &values))
		return values
	}
	values := read()
	require.Len(t, values.Recordings, 1)
	assert.InDelta(t, 4, values.Recordings[0].StartsAt, 0.01)
	assert.Len(t, values.Recordings[0].Names, 4, "no texts")
	names := []string{}
	for _, series := range values.Recordings[0].Series {
		names = append(names, series.Name)
	}
	assert.Equal(t, []string{"/SmartDashboard/BatteryVoltage", "/Field/gate/beam"}, names)
	assert.Equal(t, []float64{0, 1, 3}, values.Recordings[0].Series[1].Times, "only the changes")

	// Another value is asked for once, and kept.
	bench.fms.robot.flood = ""
	value := target + "/value?robot=20261225-183001&name=" + url.QueryEscape("/Drive/Speed")
	assert.Equal(t, 200, bench.ask("GET", value, "127.0.0.1", "").Code)
	assert.Len(t, read().Recordings[0].Series, 3)
	count := len(bench.fms.robot.asked)
	assert.Equal(t, 200, bench.ask("GET", value, "127.0.0.1", "").Code)
	assert.Len(t, bench.fms.robot.asked, count)
	for _, wrong := range []string{"?robot=20261225-183001&name=/Nothing", "?robot=../secret&name=/Drive/Speed", ""} {
		assert.Equal(t, 404, bench.ask("GET", target+"/value"+wrong, "127.0.0.1", "").Code, wrong)
	}
	assert.Len(t, bench.fms.robot.asked, count)
	// Without the FMS, what is kept is still there.
	bench.fms.robot.status = 500
	assert.Equal(t, 200, bench.ask("GET", value, "127.0.0.1", "").Code)
	answer := bench.ask("GET", strings.Replace(value, "Drive%2FSpeed", "Arm%2FAngle", 1), "127.0.0.1", "")
	assert.Equal(t, 502, answer.Code)
	assert.Contains(t, answer.Body.String(), "does not answer")

	// The films and all that belongs to them stay on this computer, also for those who may see the live pictures.
	bench.receiver.Viewers, _ = ParseViewers("10.0.100.9")
	for _, path := range []string{target + "/robot.json", value, "/recordings/review", "/recordings/replay.js"} {
		assert.Equal(t, 403, bench.ask("GET", path, "10.0.100.9", "").Code, path)
	}
	for _, path := range []string{"/keep", "/clip"} {
		assert.Equal(t, 403, bench.ask("POST", target+path, "10.0.100.9", "{}").Code, path)
	}
	assert.Equal(t, 403, bench.ask("POST", "/recordings/choices", "10.0.100.9", "{}").Code)

	bench.follower.reported = time.Time{}
	bench.follow()
	told := bench.fms.report.Recordings[0]
	assert.Equal(t, []any{7, true, false, []string{"20261225-183001"}}, []any{told.Run, told.RobotData, told.Kept, told.Robots})
	data, _ := json.Marshal(told)
	assert.NotContains(t, string(data), "Noa", "whoever may look at the cameras need not know who drove")
}

func TestAnFmsThatTellsNothingAboutTheRobot(t *testing.T) {
	for status, says := range map[int]string{404: "1.3.0", 403: "API token"} {
		bench := newReplayBench(t)
		bench.follow()
		plugIn(t, bench.recorder, bench.clock, "pi").send(20)
		_, err := bench.recorder.StartByHand("Test")
		require.NoError(t, err)
		require.NoError(t, bench.recorder.StopByHand())
		bench.recorder.finishing.Wait()
		bench.fms.robot.status = status
		empty := map[string]*emptyLog{}
		assert.Error(t, bench.follower.askRobotValues(context.Background(), empty))
		assert.Contains(t, bench.recorder.List().ValuesProblem, says)
		// Once it does, it is filled in.
		bench.fms.robot.status = 0
		bench.fms.robot.recordings = []map[string]any{{"id": "20261225-183001", "started": bench.clock.now().Add(bench.fms.ahead - time.Second), "seconds": 5}}
		bench.clock.add(askLogsLater + time.Second)
		require.NoError(t, bench.follower.askRobotValues(context.Background(), empty))
		assert.True(t, bench.recorder.List().Recordings[0].RobotData)
		assert.Empty(t, bench.recorder.List().ValuesProblem)
	}
}

// Without a camera there is still what the robot said; and with neither there is nothing to keep.
func TestARunWithoutACamera(t *testing.T) {
	for _, hasRobot := range []bool{true, false} {
		bench := newReplayBench(t)
		bench.fms.happen("in_match", "one")
		bench.follow()
		if hasRobot {
			bench.fms.robot.recordings = []map[string]any{{"id": "20261225-183001", "started": bench.clock.now().Add(bench.fms.ahead), "seconds": 5}}
		}
		bench.clock.add(20 * time.Second)
		bench.fms.happen("post_match", "")
		bench.follow()
		bench.clock.add(recordAfterEnd + time.Second)
		bench.follow()
		bench.recorder.finishing.Wait()
		require.Len(t, bench.recorder.List().Recordings, 1)
		id := bench.recorder.List().Recordings[0].Id
		empty := map[string]*emptyLog{}
		for range 100 {
			require.NoError(t, bench.follower.askRobotValues(context.Background(), empty))
			bench.clock.add(askLogsEvery)
		}
		if hasRobot {
			assert.True(t, bench.recorder.List().Recordings[0].RobotData)
			_, err := bench.recorder.Cut(id, 0, 5, "")
			assert.ErrorContains(t, err, "no camera")
		} else {
			assert.Empty(t, bench.recorder.List().Recordings)
			assert.NoDirExists(t, filepath.Join(bench.folder, id))
		}
	}
}

func TestEveryEnableIsRecorded(t *testing.T) {
	bench := newReplayBench(t)
	enables := NewEnableFollower(bench.follower, bench.recorder)
	camera := plugIn(t, bench.recorder, bench.clock, "pi")
	camera.send(5)
	yes, no := true, false
	_, err := bench.recorder.choose(choicesChange{Enables: &no})
	require.NoError(t, err)
	pass := func(enabled *bool, mode string, length time.Duration) {
		for until := bench.clock.now().Add(length); bench.clock.now().Before(until); {
			enables.follow(robotState{Enabled: enabled, Mode: mode})
			bench.tick()
			bench.clock.add(100 * time.Millisecond)
		}
	}
	count := func() int { return len(bench.recorder.List().Recordings) }
	pass(&yes, "auto", 3*time.Second)
	assert.Zero(t, count(), "somebody turned it off")
	_, err = bench.recorder.choose(choicesChange{Enables: &yes})
	require.NoError(t, err)

	// Autonomous and driving with a short pause are one.
	pass(&yes, "auto", 3*time.Second)
	pass(&no, "disabled", 2*time.Second)
	pass(&yes, "teleop", 4*time.Second)
	pass(&no, "disabled", recordAfterEnable+time.Second)
	assert.False(t, bench.recorder.Recording())
	bench.recorder.finishing.Wait()
	require.Equal(t, 1, count())
	recording := bench.recorder.List().Recordings[0]
	assert.Equal(t, KindEnable, recording.Kind)
	marks := []string{}
	for _, mark := range recording.Marks {
		marks = append(marks, mark.Text)
	}
	assert.Equal(t, []string{"Autonomous", "Disabled", "Driving", "Disabled"}, marks)

	// A touch is not kept.
	pass(&no, "", time.Minute)
	pass(&yes, "teleop", 500*time.Millisecond)
	pass(&no, "", time.Minute)
	assert.Equal(t, 1, count())

	// One that flickers ten times a second for a minute is one film.
	for range 300 {
		pass(&yes, "teleop", 100*time.Millisecond)
		pass(&no, "", 100*time.Millisecond)
	}
	pass(&no, "", time.Minute)
	assert.Equal(t, 2, count())

	// One and a half hours enabled are five films, each from a little before the end of the one before.
	pass(&yes, "teleop", 90*time.Minute)
	pass(&no, "", time.Minute)
	assert.Equal(t, 7, count())
	parts := bench.recorder.List().Recordings[:5]
	assert.Equal(t, "Robot enabled, part 5", parts[0].Match)
	assert.Equal(t, enableName, parts[4].Match)
	assert.Empty(t, parts[4].Follows)
	for i, part := range parts[:4] {
		assert.Equal(t, parts[i+1].Id, part.Follows)
		assert.Equal(t, part.Id, parts[i+1].GoesOnIn)
		assert.False(t, part.Started.After(parts[i+1].ended()))
		assert.Equal(t, "Driving", part.Marks[0].Text)
	}
	assert.Equal(t, 1, bench.recorder.List().Touches)

	// Nobody knows any more: it ends by itself.
	pass(&yes, "teleop", 3*time.Second)
	pass(nil, "", recordRobotGone+time.Second)
	assert.False(t, bench.recorder.Recording())
	assert.Equal(t, 8, count())

	// What somebody records by hand can go on all evening: each enable has its own film beside it.
	camera.send(5)
	_, err = bench.recorder.StartByHand("Evening")
	require.NoError(t, err)
	pass(&yes, "teleop", 3*time.Second)
	assert.Len(t, bench.recorder.sessions, 2)
	pass(&no, "", 10*time.Second)
	require.NoError(t, bench.recorder.StopByHand())
	assert.Equal(t, 10, count())

	// A match has its own film, and only that.
	pass(&yes, "teleop", 3*time.Second)
	assert.Equal(t, 11, count())
	bench.fms.happen("in_match", "one")
	bench.follow()
	pass(&yes, "teleop", 3*time.Second)
	assert.Len(t, bench.recorder.sessions, 1)
	assert.Equal(t, KindMatch, bench.recorder.sessions[0].Kind)
	assert.Equal(t, 12, count())
	bench.recorder.finishing.Wait()
}

func TestAskWhetherTheRobotIsEnabled(t *testing.T) {
	bench := newReplayBench(t)
	enables := NewEnableFollower(bench.follower, bench.recorder)
	yes := true
	_, err := bench.recorder.choose(choicesChange{Enables: &yes})
	require.NoError(t, err)
	bench.fms.robot.status = 403
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { enables.Run(ctx); close(done) }()
	assert.Eventually(t, func() bool {
		return strings.Contains(bench.recorder.List().EnablesProblem, "API token")
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-done
	assert.False(t, bench.recorder.Recording())
}

func TestAClipOfARecording(t *testing.T) {
	bench := newReplayBench(t)
	camera := plugIn(t, bench.recorder, bench.clock, "pi")
	_, err := bench.recorder.StartByHand("Drive")
	require.NoError(t, err)
	camera.send(55) // 3.6 seconds, with a whole picture every second.
	bench.recorder.mutex.Lock()
	bench.recorder.sessions[0].Marks = []Mark{{At: 3.5, Text: "early"}, {At: 5, Text: "here"}}
	bench.recorder.mutex.Unlock()
	require.NoError(t, bench.recorder.StopByHand())
	bench.recorder.finishing.Wait()
	source := bench.recorder.List().Recordings[0]
	require.NoError(t, bench.recorder.keepRobotValues(source.Id, robotValues{Recordings: []keptRobot{{Id: "a", StartsAt: 3.25, About: []byte("{}")}}}))

	for _, wrong := range [][2]float64{{4, 4.5}, {6, 4}, {0, 0}} {
		_, err = bench.recorder.Cut(source.Id, wrong[0], wrong[1], "")
		assert.Error(t, err, wrong)
	}
	_, err = bench.recorder.Cut("no such", 0, 2, "")
	assert.ErrorIs(t, err, os.ErrNotExist)
	// What a person types is a name, and never a path.
	body := `{"from":4.5,"to":6,"name":"../../a <b> \\ c:\u0000"}`
	answer := bench.ask("POST", "/recordings/"+url.PathEscape(source.Id)+"/clip", "127.0.0.1", body)
	require.Equal(t, 200, answer.Code, answer.Body.String())
	bench.recorder.finishing.Wait()
	clip := bench.recorder.List().Recordings[0]
	require.Equal(t, KindClip, clip.Kind)
	assert.Regexp(t, `^2026-12-25 18-30-\d\d -a -b- - c-$`, clip.Id)
	entries, err := os.ReadDir(bench.folder)
	require.NoError(t, err)
	assert.Len(t, entries, 2)
	assert.Equal(t, 1.5, clip.Seconds)
	assert.Equal(t, []Mark{{At: 0.5, Text: "here"}}, clip.Marks)
	require.Len(t, clip.Cameras, 1)
	film := clip.Cameras[0]
	assert.Empty(t, film.Problem)
	assert.LessOrEqual(t, film.StartsAt, 0.0, "it begins at a whole picture, so a little earlier")
	assert.Greater(t, film.StartsAt, -1.05)
	assert.InDelta(t, 1.5, film.StartsAt+film.Seconds, 0.07)
	assert.InDelta(t, film.Seconds, checkVideo(t, filepath.Join(bench.folder, clip.Id, "pi.mp4")), 0.001)
	data, err := os.ReadFile(filepath.Join(bench.folder, clip.Id, robotValuesFile))
	require.NoError(t, err)
	var values robotValues
	require.NoError(t, json.Unmarshal(data, &values))
	assert.Equal(t, -1.25, values.Recordings[0].StartsAt)

	// A clip of the whole is the whole, and one of a clip works too.
	again, err := bench.recorder.Cut(clip.Id, 0, 1.5, "")
	require.NoError(t, err)
	bench.recorder.finishing.Wait()
	assert.Equal(t, "Clip of "+clip.Match, again.Match)
	assert.Empty(t, bench.recorder.List().Recordings[0].Cameras[0].Problem)
}

func TestWhatIsMarkedStays(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	// The other start below goes by the real clock: "new" has to be younger than two days there.
	clock.add(time.Since(clock.now()) - 4*24*time.Hour)
	record := func(kind, name string) string {
		recorder.mutex.Lock()
		session, err := recorder.startNow(kind, name)
		recorder.mutex.Unlock()
		require.NoError(t, err)
		plugIn(t, recorder, clock, "pi").send(40)
		recorder.mutex.Lock()
		recorder.stop(session)
		recorder.mutex.Unlock()
		recorder.finishing.Wait()
		return session.Id
	}
	names := func() (names []string) {
		for _, recording := range recorder.List().Recordings {
			names = append(names, recording.Match)
		}
		return names
	}
	marked := record(KindMatch, "marked")
	require.NoError(t, recorder.Keep(marked, true))
	assert.ErrorIs(t, recorder.Keep("no such", true), os.ErrNotExist)
	record(KindEnable, "enable")
	record(KindMatch, "old")
	record(KindHand, "by hand")
	clock.add(3 * 24 * time.Hour)
	record(KindMatch, "new")
	record(KindEnable, "newest")
	list := recorder.List()
	require.NotNil(t, list.RoomSeconds)
	assert.Positive(t, *list.RoomSeconds)
	assert.Positive(t, list.KeptBytes)

	days, wrong, gb := 2, -1, int64(7)
	_, err := recorder.choose(choicesChange{KeepDays: &wrong})
	assert.Error(t, err)
	assert.Len(t, names(), 6)
	_, err = recorder.choose(choicesChange{KeepDays: &days, KeepGb: &gb})
	require.NoError(t, err)
	recorder.disk.flush()
	assert.Equal(t, []string{"newest", "new", "by hand", "marked"}, names())

	// Without room an enable goes before a run that is older than it.
	recorder.mutex.Lock()
	sizes := map[*Recording]int64{}
	for _, recording := range recorder.list {
		sizes[recording] = 10
	}
	run, enable := *recorder.list[0], *recorder.list[0]
	run.Kind, run.Kept, enable.Kind, enable.Kept = KindMatch, false, KindEnable, false
	run.Started, enable.Started = clock.now(), clock.now()
	list2, used, most := recorder.list, recorder.usedBytes, recorder.keepBytes
	recorder.list = []*Recording{&run, &enable, list2[len(list2)-1]}
	sizes[&run], sizes[&enable] = 10, 10
	recorder.usedBytes, recorder.keepBytes = 30, 20
	assert.Equal(t, []*Recording{&enable}, recorder.tooOld(clock.now(), sizes))
	recorder.keepBytes = 1
	assert.Equal(t, []*Recording{&enable, &run}, recorder.tooOld(clock.now(), sizes))
	recorder.list, recorder.usedBytes, recorder.keepBytes = list2, used, most
	recorder.mutex.Unlock()

	// Another start of the program knows what was chosen, and that wins over the option.
	other, err := NewRecorder(folder, 50<<30)
	require.NoError(t, err)
	assert.Equal(t, int64(7<<30), other.keepBytes)
	assert.Equal(t, 2, other.choices.KeepDays)
	assert.True(t, other.List().Recordings[3].Kept)

	// The marked ones alone are too much: they stay, and so does what was made last.
	recorder.mutex.Lock()
	recorder.keepBytes = 1
	recorder.mutex.Unlock()
	recorder.checkDisk()
	assert.Equal(t, []string{"newest", "by hand", "marked"}, names())
	assert.Contains(t, recorder.List().Problem, "only the newest")

	// Nobody knows what was chosen: then nothing is deleted.
	require.NoError(t, os.WriteFile(filepath.Join(folder, choicesFile), []byte(`{"keep_gb":-4}`), 0o644))
	other, err = NewRecorder(folder, 1)
	require.NoError(t, err)
	assert.Zero(t, other.keepBytes)
	assert.Len(t, other.List().Recordings, 3)
	assert.NotEmpty(t, fmt.Sprint(other.choices))
}
