package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func said(name string, timesAndTexts ...any) textSeries {
	series := textSeries{Name: name, Kind: "text"}
	for i := 0; i < len(timesAndTexts); i += 2 {
		series.Times = append(series.Times, timesAndTexts[i].(float64))
		series.Values = append(series.Values, timesAndTexts[i+1])
	}
	return series
}

func TestWhichAutonomousItWas(t *testing.T) {
	chooser := func(active string) textSeries { return said("/SmartDashboard/Auto Mode/active", 0.0, active) }
	for name, one := range map[string]struct {
		texts      []textSeries
		name, sure string
	}{
		"nothing says it": {nil, "", ""},
		"the op mode that runs, before all others, and not the one of driving": {
			[]textSeries{chooser("Chosen"), said(opModeValue, 0.0, "", 10.02, "Two piece", 11.2, "Drive")}, "Two piece", sureSure},
		"the program's own word before the dashboard's": {
			[]textSeries{chooser("Chosen"), said("/Telemetry/Auto", 0.0, "Old one", 10.1, "New one")}, "New one", sureLikely},
		"what the robot took before what was asked for": {
			[]textSeries{said("/SmartDashboard/Auto Mode/selected", 0.0, "Asked"), chooser("Taken")}, "Taken", sureLikely},
		"a chooser that was changed after the start": {
			[]textSeries{said("/SmartDashboard/Auto Mode/active", 0.0, "Ran", 10.2, "The next one")}, "Ran", sureLikely},
		"two choosers for it": {
			[]textSeries{chooser("One"), said("/SmartDashboard/Auto Delay/active", 0.0, "None")}, "None", sureGuess},
		"a chooser of something": {[]textSeries{said("/SmartDashboard/Start/active", 0.0, "Left")}, "Left", sureGuess},
		"two choosers of something": {[]textSeries{said("/SmartDashboard/Start/active", 0.0, "Left"),
			said("/SmartDashboard/Driver/active", 0.0, "Sam")}, "", ""},
		"the command that began with it": {
			[]textSeries{said("/SmartDashboard/Scheduler/Names", 0.0, "Idle Drive\nLeds", 10.02, "Leds\nCenter Three")}, "Center Three", sureGuess},
		"two commands began with it": {
			[]textSeries{said("/SmartDashboard/Scheduler/Names", 0.0, "Leds", 10.02, "Leds\nOne\nTwo")}, "", ""},
		"a text of many lines": {[]textSeries{said("/Robot/AutoName", 0.0, " Two\n  piece "+strings.Repeat("x", 200))},
			"Two piece " + strings.Repeat("x", mostNameLetters-10), sureLikely},
	} {
		got, sure, why := nameAuto(one.texts, 10, 1)
		assert.Equal(t, one.name, got, name)
		assert.Equal(t, one.sure, sure, name)
		assert.NotEmpty(t, why, name)
	}
	for name, wanted := range map[string]bool{
		"/AdvantageKit/NetworkInputs/SmartDashboard/Auto Choices": true, "/Telemetry/SelectedAuto": true, "/Robot/autonomousCommand": true,
		"/Robot/AutoState": false, "/Robot/Automatic": false, "/Robot/AutoAlign": false, "/Robot/Drive/Command": false,
	} {
		assert.Equal(t, wanted, mayName(name) > 0, name)
	}
	assert.True(t, autoWord.MatchString("AutoMode"))
	assert.True(t, autoWord.MatchString("Autonomous"))
	assert.False(t, autoWord.MatchString("Automatic lights"))
}

// autoBench has a stand-in for the FMS's code journal and its texts beside what replayBench has.
type autoBench struct {
	*replayBench
	entries []any
	texts   map[string][]any // By recording of the robot: a list of series.
	refuse  int
	asked   int
}

func newAutoBench(t *testing.T) *autoBench {
	bench := &autoBench{replayBench: newReplayBench(t), texts: map[string][]any{}}
	bench.follower.patient = &http.Client{Transport: bench}
	return bench
}

// RoundTrip answers what pretendRobot does not.
func (bench *autoBench) RoundTrip(r *http.Request) (*http.Response, error) {
	answer := func(status int, what any) (*http.Response, error) {
		reader, writer, _ := os.Pipe()
		go func() { _ = json.NewEncoder(writer).Encode(what); _ = writer.Close() }()
		return &http.Response{StatusCode: status, Status: fmt.Sprint(status), Body: reader, Header: http.Header{}}, nil
	}
	bench.asked++
	if bench.refuse != 0 {
		return answer(bench.refuse, nil)
	}
	id, isValues := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/robot/recordings/"), "/values")
	switch {
	case r.URL.Path == "/api/v1/robot/code/journal":
		return answer(200, map[string]any{"entries": bench.entries, "more": false})
	case isValues:
		values := []any{map[string]any{"name": "/Robot/Console", "kind": "text"}}
		for _, one := range bench.texts[id] {
			values = append(values, map[string]any{"name": one.(textSeries).Name, "kind": "text"})
		}
		return answer(200, map[string]any{"values": values})
	case strings.HasSuffix(r.URL.Path, "/series"):
		if strings.Contains(r.URL.RawQuery, "Console") {
			bench.t.Error("asked for a text that says nothing of autonomous")
		}
		return answer(200, map[string]any{"series": bench.texts[strings.Split(r.URL.Path, "/")[5]]})
	}
	return answer(404, nil)
}

type madeUp struct {
	name    string // Of the autonomous.
	version string
	changed bool
	built   string
	entry   string
	minutes int // Since the evening began.
	kind    string
	modes   []any
	silent  bool // The program says nothing of its code.
	untold  bool // It does not say whether it had changes that were not committed.
	robot   string
}

// record puts a finished recording of a robot into the folder, as an earlier evening left it.
func (bench *autoBench) record(one madeUp) (recording, robot string) {
	started := bench.clock.now().Add(time.Duration(one.minutes) * time.Minute)
	if one.kind == "" {
		one.kind = KindEnable
	}
	recording = started.Format("2006-01-02 15-04-05 ") + one.kind
	if robot = one.robot; robot == "" {
		robot = started.Format("20060102-150405")
	}
	if one.modes == nil {
		one.modes = []any{map[string]any{"mode": "auto", "at": 0}, map[string]any{"mode": "disabled", "at": 15}}
	}
	about := map[string]any{"id": robot, "team": 5987, "seconds": 15, "modes": one.modes, "started": started,
		"code": map[string]any{"version": one.version, "branch": "main", "changed": one.changed, "built": one.built,
			"changedTold": !one.untold}}
	if one.silent {
		about["code"] = nil
	}
	raw, _ := json.Marshal(about)
	times, values := []float64{}, []any{}
	for i := range 3000 {
		times, values = append(times, float64(i)*0.005), append(values, float64(i%100))
	}
	values[1500] = 900.0
	kept := robotValues{Recordings: []keptRobot{{Id: robot, StartsAt: 3, About: raw,
		Names: []valueName{{"/Arm/Angle", "number"}, {"/BatteryVoltage", "number"}},
		Series: []keptSeries{{Name: "/Arm/Angle", Kind: "number", Times: times, Values: values},
			{Name: "/BatteryVoltage", Kind: "number", Times: []float64{0, 1}, Values: []any{12.46, 9.0}}}}}}
	bench.recorder.mutex.Lock()
	made := &Recording{Id: recording, Kind: one.kind, Match: "Robot enabled", Started: started, Seconds: 25,
		Alliances: []RecordedAlliance{}, Cameras: []*RecordedCamera{}, Marks: []Mark{}}
	require.NoError(bench.t, os.MkdirAll(filepath.Join(bench.folder, recording), 0o755))
	bench.recorder.list = append(bench.recorder.list, made)
	bench.recorder.mutex.Unlock()
	require.NoError(bench.t, bench.recorder.keepRobotValues(recording, kept))
	if one.name != "" {
		bench.texts[robot] = []any{said("/SmartDashboard/Auto Mode/active", 0.0, one.name)}
	}
	if one.entry != "" {
		entry := map[string]any{"id": one.entry, "team": 5987, "at": started.Add(-time.Minute), "version": one.version, "changed": one.changed,
			"built": one.built, "branch": "main", "message": "Message of " + one.entry, "note": "Note of " + one.entry, "builtBy": "Noa",
			"recordings": []any{map[string]any{"id": robot, "result": ""}}}
		if len(bench.entries) > 0 && bench.entries[0].(map[string]any)["id"] == one.entry {
			first := bench.entries[0].(map[string]any)
			first["recordings"] = append(first["recordings"].([]any), map[string]any{"id": robot})
		} else {
			bench.entries = append([]any{entry}, bench.entries...)
		}
	}
	return recording, robot
}

func (bench *autoBench) look() {
	bench.follow()
	later := map[string]time.Time{}
	for found := true; found; {
		var err error
		found, err = bench.follower.askAutos(context.Background(), later)
		require.NoError(bench.t, err)
	}
	bench.recorder.autos.journalAt = time.Time{}
}

func (bench *autoBench) compare(query string) (result autoComparison) {
	answer := bench.ask("GET", "/recordings/compare.json?"+query, "127.0.0.1", "")
	require.Equal(bench.t, 200, answer.Code)
	require.NoError(bench.t, json.Unmarshal(answer.Body.Bytes(), &result))
	return result
}

func (bench *autoBench) mark(robot, body string) int {
	return bench.ask("POST", "/recordings/compare/mark", "127.0.0.1", fmt.Sprintf(`{"run": "%s@0", %s}`, robot, body)).Code
}

func TestOneRowForEachCode(t *testing.T) {
	bench := newAutoBench(t)
	bench.record(madeUp{name: "Two piece", version: "aaaa", entry: "e1", minutes: 0})
	bench.record(madeUp{name: "Two piece", version: "aaaa", entry: "e1", minutes: 5})
	bench.record(madeUp{name: "Two piece", version: "aaaa", changed: true, built: "18:41", entry: "e2", minutes: 10})
	bench.record(madeUp{name: "Two piece", version: "aaaa", changed: true, built: "18:46", entry: "e3", minutes: 15})
	bench.record(madeUp{name: "Two piece", version: "aaaa", changed: true, entry: "e4", minutes: 20})
	bench.record(madeUp{name: "Two piece", version: "aaaa", changed: true, minutes: 22})
	bench.record(madeUp{name: "Two piece", version: "aaaa", entry: "e5", minutes: 25})
	bench.record(madeUp{name: "Two piece", silent: true, entry: "e6", minutes: 30})
	bench.record(madeUp{name: "Two piece", silent: true, entry: "e7", minutes: 35})
	bench.record(madeUp{name: "Left", version: "aaaa", entry: "e8", minutes: 40})
	bench.look()

	all := bench.compare("")
	require.Len(t, all.Autos, 2)
	assert.Equal(t, "5987:Left", all.Auto, "the one that ran last")
	one := bench.compare(url.Values{"auto": {"5987:Two piece"}}.Encode())
	rows := []string{}
	for _, row := range one.Codes {
		rows = append(rows, fmt.Sprintf("%s %v %d", row.Runs[0].Code.Entry, row.Known, len(row.Runs)))
	}
	assert.Equal(t, []string{"e7 false 1", "e6 false 1", "e1 true 3", " false 1", "e4 false 1", "e3 true 1", "e2 true 1"}, rows)
	assert.Equal(t, "Message of e5", one.Codes[2].Message)
	assert.Equal(t, "Not known which code", one.Codes[0].Words)
	assert.Nil(t, one.Break)
	assert.Equal(t, 12.46, *one.Codes[0].Runs[0].Battery)
	assert.InDelta(t, 3, one.Codes[0].Runs[0].At, 0)

	// Nothing of a person is kept beside the film.
	for _, recording := range bench.recorder.List().Recordings {
		data, err := os.ReadFile(filepath.Join(bench.folder, recording.Id, autoFileName))
		require.NoError(t, err)
		for _, word := range []string{"Noa", "Message", "Note"} {
			assert.NotContains(t, string(data), word)
		}
	}
	// It goes with the recording.
	id := one.Codes[0].Runs[0].Recording
	require.NoError(t, bench.recorder.Delete(id))
	assert.NoDirExists(t, filepath.Join(bench.folder, id))
	assert.Len(t, bench.compare(url.Values{"auto": {"5987:Two piece"}}.Encode()).Codes, 6)
}

func TestTheLastThatWorkedAndTheFirstThatDidNot(t *testing.T) {
	bench := newAutoBench(t)
	robots := []string{}
	for i, one := range []madeUp{
		{version: "aaaa", entry: "e1"}, {version: "aaaa", entry: "e1"}, {version: "bbbb", entry: "e2"},
		{version: "cccc", changed: true, built: "now", entry: "e3"}, {version: "cccc", changed: true, built: "now", entry: "e3"},
	} {
		one.name, one.minutes = "Two piece", i*5
		_, robot := bench.record(one)
		robots = append(robots, robot)
	}
	bench.look()
	assert.Nil(t, bench.compare("").Break, "nobody said anything")
	require.Equal(t, 200, bench.mark(robots[4], `"worked": "no"`))
	assert.Nil(t, bench.compare("").Break, "nothing worked before")
	require.Equal(t, 200, bench.mark(robots[0], `"worked": "yes"`))

	found := bench.compare("").Break
	require.NotNil(t, found)
	assert.Equal(t, []string{robots[0] + "@0", robots[4] + "@0"}, []string{found.Good, found.Bad})
	assert.Len(t, found.Unmarked, 3)
	assert.Equal(t, "no", found.Same)
	assert.Contains(t, found.Words[0], "aaaa on main")
	assert.Contains(t, found.Words[0], "cccc on main, with changes that were not committed")
	require.Len(t, found.Codes, 2)
	assert.Equal(t, "Note of e2", found.Codes[0].Note)
	assert.Equal(t, "Message of e3", found.Codes[1].Message)

	// Each mark between the two brings them closer.
	bench.mark(robots[3], `"worked": "no"`)
	bench.mark(robots[1], `"worked": "yes"`)
	found = bench.compare("").Break
	assert.Equal(t, []string{robots[1] + "@0", robots[3] + "@0"}, []string{found.Good, found.Bad})
	assert.Equal(t, []string{robots[2] + "@0"}, found.Unmarked)

	// With the same code it was something else.
	bench.mark(robots[1], `"worked": "no"`)
	found = bench.compare("").Break
	assert.Equal(t, "yes", found.Same)
	assert.Empty(t, found.Codes)
	assert.Contains(t, strings.Join(found.Words, " "), "12.5 V")
	bench.mark(robots[4], `"worked": "yes"`)
	assert.True(t, bench.compare("").Break.WorksAgain)

	// Marks and names are there after a new start.
	require.Equal(t, 200, bench.mark(robots[0], `"name": "Three piece"`))
	again, err := NewRecorder(bench.folder, 0)
	require.NoError(t, err)
	defer again.Close()
	autos, known := again.AutosOf(bench.recorder.List().Recordings[4].Id)
	require.True(t, known)
	assert.Equal(t, []string{"Three piece", surePerson, "yes"}, []string{autos[0].Name, autos[0].Sure, autos[0].Worked})

	assert.Equal(t, 404, bench.mark("nothing", `"worked": "no"`))
	assert.Equal(t, 400, bench.mark(robots[0], `"worked": "perhaps"`))
	assert.Equal(t, 403, bench.ask("POST", "/recordings/compare/mark", "10.0.0.5", `{}`).Code)
	assert.Equal(t, 403, bench.ask("GET", "/recordings/compare.json", "10.0.0.5", ``).Code)
}

func TestAFilmWithTwoAutonomousAndOneInTwoFilms(t *testing.T) {
	bench := newAutoBench(t)
	twice := []any{map[string]any{"mode": "auto", "at": 1.5}, map[string]any{"mode": "disabled", "at": 4}, map[string]any{"mode": "auto", "at": 6},
		map[string]any{"mode": "teleop", "at": 9}, map[string]any{"mode": "disabled", "at": 14}}
	recording, robot := bench.record(madeUp{name: "Two piece", version: "aaaa", modes: twice})
	byHand, _ := bench.record(madeUp{name: "Two piece", version: "aaaa", modes: twice, kind: KindHand, robot: robot})
	bench.record(madeUp{name: "Two piece", minutes: 5, modes: []any{map[string]any{"mode": "teleop", "at": 0}}})
	bench.look()
	runs := bench.compare("").Codes[0].Runs
	require.Len(t, runs, 2)
	assert.Equal(t, []float64{4.5, 9}, []float64{runs[0].At, runs[1].At})
	assert.Equal(t, []float64{2.5, 3}, []float64{runs[0].Seconds, runs[1].Seconds})
	assert.Equal(t, recording, runs[0].Recording)
	assert.Equal(t, 200, bench.ask("POST", "/recordings/compare/mark", "127.0.0.1", `{"run": "`+runs[1].Id+`", "worked": "no"}`).Code)
	require.NoError(t, bench.recorder.Delete(recording))
	runs = bench.compare("").Codes[0].Runs
	require.Len(t, runs, 2)
	assert.Equal(t, []string{byHand, "", "no"}, []string{runs[1].Recording, runs[0].Worked, runs[1].Worked})
}

// A team that deploys without a commit has other code on the robot under the same commit.
func TestAProgramThatDoesNotTellItsChanges(t *testing.T) {
	bench := newAutoBench(t)
	robots := []string{}
	for i, built := range []string{"18:41", "18:41", "18:46", "", ""} {
		// The journal takes them all for one code.
		_, robot := bench.record(madeUp{name: "Two piece", version: "aaaa", untold: true, built: built, entry: "e1", minutes: i * 5})
		robots = append(robots, robot)
	}
	bench.look()
	rows := []string{}
	for _, row := range bench.compare("").Codes {
		rows = append(rows, fmt.Sprintf("%s %v %d", row.Built, row.Known, len(row.Runs)))
	}
	assert.Equal(t, []string{" false 2", "18:46 true 1", "18:41 true 2"}, rows)

	same := func(good, bad int) (string, string) {
		for i, robot := range robots {
			bench.mark(robot, fmt.Sprintf(`"worked": "%s"`, map[int]string{good: "yes", bad: "no"}[i]))
		}
		found := bench.compare("").Break
		require.NotNil(t, found)
		return found.Same, strings.Join(found.Words, " ")
	}
	answer, _ := same(0, 1)
	assert.Equal(t, "yes", answer, "one build")
	answer, words := same(1, 2)
	assert.Equal(t, "unknown", answer)
	assert.Contains(t, words, "as far as the program tells")
	assert.Contains(t, words, "two builds: 18:41 and 18:46")
	answer, _ = same(3, 4)
	assert.Equal(t, "unknown", answer)
}

func TestCurvesBeginWithAutonomous(t *testing.T) {
	bench := newAutoBench(t)
	_, robot := bench.record(madeUp{name: "Two piece", version: "aaaa",
		modes: []any{map[string]any{"mode": "auto", "at": 2.5}, map[string]any{"mode": "disabled", "at": 9}}})
	bench.look()
	var curves runCurves
	answer := bench.ask("GET", "/recordings/compare/curves.json?run="+url.QueryEscape(robot+"@2500"), "127.0.0.1", "")
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &curves))
	assert.Equal(t, "/Arm/Angle", curves.Name)
	require.Len(t, curves.Curves, 1)
	curve := curves.Curves[0]
	assert.InDelta(t, -1, curve.Times[0], 0.001)
	assert.LessOrEqual(t, len(curve.Times), curvePoints+1)
	assert.LessOrEqual(t, curve.Times[len(curve.Times)-1], 7.5)
	at := 0
	for i, value := range curve.Values {
		if value.(float64) == 900 {
			at = i
		}
	}
	assert.InDelta(t, 5, curve.Times[at], 0.001, "a short jump stays")
}

func TestAnFmsThatDoesNotKnowTheJournal(t *testing.T) {
	bench := newAutoBench(t)
	bench.record(madeUp{name: "Two piece", version: "aaaa"})
	bench.refuse = 404
	bench.look()
	result := bench.compare("")
	require.Len(t, result.Codes, 1)
	assert.Equal(t, "aaaa on main", result.Codes[0].Words, "the recording says it itself")
	assert.Equal(t, "", result.Autos[0].Name)
	assert.Contains(t, result.Problem, "older")
}

func TestFiveHundredRecordings(t *testing.T) {
	bench := newAutoBench(t)
	autos := []AutoRun{}
	bench.recorder.loadAutos()
	for i := range 500 {
		started := bench.clock.now().Add(time.Duration(i) * time.Minute)
		id := started.Format("2006-01-02 15-04-05 ") + "x"
		bench.recorder.list = append(bench.recorder.list, &Recording{Id: id, Kind: KindEnable, Started: started, Seconds: 25, RobotData: true})
		bench.recorder.autos.known[id] = append(autos, AutoRun{Robot: id, Name: "Two piece", Code: autoCode{Version: fmt.Sprint(i / 5)}})
	}
	began := time.Now()
	result := bench.compare("")
	t.Logf("500 recordings: %v", time.Since(began))
	assert.Equal(t, 100, result.Older)
	assert.Less(t, time.Since(began), time.Second)
}
