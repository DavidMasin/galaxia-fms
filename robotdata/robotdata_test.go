package robotdata

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pretend is a robot program that the tests drive.
type pretend struct {
	*nt4.Server
	http *httptest.Server
}

func newPretend(t *testing.T) *pretend {
	server := nt4.NewServer()
	robot := &pretend{server, httptest.NewServer(server)}
	t.Cleanup(robot.http.Close)
	return robot
}

func (robot *pretend) address() string {
	return strings.TrimPrefix(robot.http.URL, "http://")
}

func (robot *pretend) enable(mode string) {
	word := int64(0)
	switch mode {
	case ModeAuto:
		word = oldEnabled | oldAuto
	case ModeTeleop:
		word = oldEnabled
	}
	robot.Set("/FMSInfo/FMSControlWord", "int", "", word)
}

func startRecorder(t *testing.T, folder string, robot *pretend) (*Recorder, *bus.Bus) {
	events := bus.New(5000)
	settings := defaultSettings()
	settings.Team, settings.Address = 5987, robot.address()
	require.NoError(t, saveFile(filepath.Join(folder, settingsFile), settings))
	recorder := New(folder, events)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		recorder.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return recorder, events
}

func eventually(t *testing.T, condition func() bool, what string) {
	require.Eventually(t, condition, 12*time.Second, 10*time.Millisecond, what)
}

func typesOf(events *bus.Bus) []string {
	list, _ := events.Since(0, []string{"robot"})
	types := []string{}
	for _, event := range list {
		types = append(types, event.Type)
	}
	return types
}

func TestRecordingOfAnEnabledRobot(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 12.6)
	robot.Set("/Robot/Metadata/GitSHA", "string", "", "0123456789abcdef")
	robot.Set("/Robot/Metadata/GitDirty", "string", "", "Uncommitted changes")
	robot.Set("/Robot/Arm/Temp", "double", "C", 40.0)
	pose := binary.LittleEndian.AppendUint64(nil, math.Float64bits(1.5))
	pose = binary.LittleEndian.AppendUint64(pose, math.Float64bits(2.5))
	pose = binary.LittleEndian.AppendUint64(pose, math.Float64bits(math.Pi/2))
	robot.Set("/Robot/Pose", "struct:Pose2d", "", pose)
	robot.Set("/.schema/struct:Pose2d", "structschema", "", []byte("Translation2d translation;Rotation2d rotation"))
	folder := t.TempDir()
	recorder, events := startRecorder(t, folder, robot)

	eventually(t, func() bool { status := recorder.Status(); return status.Enabled != nil && status.Battery != nil }, "status")
	status := recorder.Status()
	assert.True(t, status.Connected)
	assert.False(t, *status.Enabled)
	assert.Equal(t, 12.6, *status.Battery)
	assert.Equal(t, &Code{Version: "012345678", Changed: true, ChangedTold: true}, status.Code)
	assert.Less(t, *status.Age, 2.0)
	assert.Nil(t, status.Recording)
	_, _, err := recorder.AddMark("too early", "Dana", 0)
	assert.ErrorIs(t, err, ErrNothingRecorded)
	_, err = recorder.ChangeSettings(func(settings *Settings) {
		settings.Limits = []Limit{{Name: "Arm motor", Topic: "/Robot/Arm/Temp", Kind: Above, Value: 70}}
	})
	require.NoError(t, err)

	robot.enable(ModeAuto)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "a recording starts")
	robot.Set("/Robot/Arm/Temp", "double", "C", 75.0)
	robot.Set("/SmartDashboard/Alerts/errors", "string[]", "", []any{"Arm encoder is gone"})
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 9.8)
	eventually(t, func() bool { return recorder.Status().Limits[0].Over && len(recorder.Status().Alerts) == 1 }, "limit")
	robot.enable("") // For a moment, between two modes.
	time.Sleep(200 * time.Millisecond)
	robot.enable(ModeTeleop)
	eventually(t, func() bool { return recorder.Status().Mode == ModeTeleop }, "teleop")
	id, _, err := recorder.AddMark("it shook here", "Dana", 0)
	require.NoError(t, err)
	recorder.Field("goal/beam", 1.0)
	time.Sleep(time.Second)
	robot.enable("")
	eventually(t, func() bool { return slices.Contains(typesOf(events), "robot.recording_saved") }, "saved")

	list, used := recorder.Recordings(Query{Limit: 10})
	require.Len(t, list, 1)
	recording := list[0]
	assert.Equal(t, id, recording.Id)
	assert.Positive(t, used)
	assert.Equal(t, used, recording.Bytes)
	assert.Equal(t, EndDisabled, recording.End)
	assert.False(t, recording.GoingOn)
	assert.InDelta(t, 1.4, recording.Seconds, 0.6)
	modes := []string{}
	for _, change := range recording.Modes {
		modes = append(modes, change.Mode)
	}
	assert.Equal(t, []string{ModeAuto, "disabled", ModeTeleop, "disabled"}, modes)
	assert.Equal(t, 12.6, *recording.BatteryStart)
	assert.Equal(t, 9.8, *recording.BatteryLow)
	assert.Equal(t, "Arm encoder is gone", recording.Alerts[0].Text)
	assert.Equal(t, 75.0, recording.Limits[0].Worst)
	assert.Greater(t, recording.Limits[0].Seconds, 1.0)
	assert.Equal(t, "Dana", recording.Marks[0].By)
	assert.Equal(t, "012345678", recording.Code.Version)

	// It is whole by itself: also what never changed is in it, with the shape of its type for other programs.
	series, err := recorder.SeriesOf(id, []string{"/Robot/Arm/Temp", "/Robot/Pose#degrees", "/Field/goal/beam"}, 100, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, []any{40.0, 75.0}, series[0].Values)
	assert.Equal(t, 0.0, series[0].Times[0])
	assert.InDelta(t, 90.0, series[1].Values[0], 1e-9)
	assert.Equal(t, []any{1.0}, series[2].Values)
	late, err := recorder.SeriesOf(id, []string{"/Robot/Arm/Temp"}, 100, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, []any{75.0}, late[0].Values)
	assert.Equal(t, []float64{1}, late[0].Times)
	raw, err := os.ReadFile(filepath.Join(folder, recordingsFolder, id, logFile))
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(raw, []byte("WPILOG\x00\x01")))
	assert.Contains(t, string(raw), "NT:/.schema/struct:Pose2d")

	summary, err := recorder.Summary(id)
	require.NoError(t, err)
	temp := summary[slices.IndexFunc(summary, func(one ValueSummary) bool { return one.Name == "/Robot/Arm/Temp" })]
	assert.Equal(t, 40.0, *temp.Min)
	assert.Equal(t, 75.0, *temp.Max)
	assert.Equal(t, 1, temp.Changes)

	var table bytes.Buffer
	require.NoError(t, recorder.WriteCsv(id, []string{"/Robot/Arm/Temp"}, &table))
	rows, err := csv.NewReader(&table).ReadAll()
	require.NoError(t, err)
	assert.Equal(t, []string{"seconds", "/Robot/Arm/Temp"}, rows[0])
	assert.Equal(t, []string{"0.000", "40"}, rows[1])
	assert.Equal(t, "75", rows[2][1])

	// Another start of the program finds it again, with its notes.
	title := "First try"
	_, err = recorder.Annotate(id, Notes{Title: &title})
	require.NoError(t, err)
	recorder.write()
	again := New(folder, nil)
	again.loadRecordings()
	found, err := again.Recording(id)
	require.NoError(t, err)
	assert.Equal(t, "First try", found.Title)
	assert.Empty(t, robot.Writes(), "nothing may be written to a robot")
}

// Whatever is done with the recorder, it asks and never tells.
func TestNothingIsWrittenToTheRobot(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Connected }, "connected")
	_, err := recorder.ChangeSettings(func(settings *Settings) {
		settings.Pins = []string{"/FMSInfo/FMSControlWord", "/Robot/Not/There#x"}
		settings.Limits = []Limit{{Topic: "/FMSInfo/FMSControlWord", Kind: Above, Value: -1}}
	})
	require.NoError(t, err)
	require.NoError(t, recorder.Record(true))
	recorder.SetHolder("Dana", "tuning")
	_, _, err = recorder.AddMark("a mark", "Dana", 0)
	require.NoError(t, err)
	recorder.Field("lamp/red", 1.0)
	robot.enable(ModeTeleop)
	time.Sleep(700 * time.Millisecond)
	require.NoError(t, recorder.Record(false))
	recorder.SetResting(true)
	eventually(t, func() bool { return !recorder.Status().Connected }, "left alone")
	assert.Empty(t, robot.Writes())

	// The pretend robot does notice one that writes.
	client, err := nt4.Dial(context.Background(), robot.address(), "writer")
	require.NoError(t, err)
	defer client.Close()
	publisher, err := client.Publish("/Robot/Arm/Goal", "double")
	require.NoError(t, err)
	require.NoError(t, publisher.Set(1.0))
	eventually(t, func() bool { return len(robot.Writes()) == 2 }, "the writes are noticed")
}

func TestSilentRobotIsNotKnown(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable(ModeTeleop)
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Enabled != nil }, "enabled")
	recorder.mutex.Lock()
	recorder.now = func() time.Time { return time.Now().Add(2100 * time.Millisecond) }
	recorder.mutex.Unlock()
	status := recorder.Status()
	assert.Nil(t, status.Enabled)
	assert.Nil(t, status.Battery)
	assert.Empty(t, status.Mode)
	assert.Greater(t, *status.Age, 2.0)
	assert.Contains(t, status.Problem, "stopped answering")
}

func TestLostLinkAndNewProgram(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable(ModeTeleop)
	recorder, events := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "recording")
	time.Sleep(1200 * time.Millisecond)
	robot.DropAll()
	eventually(t, func() bool { return recorder.Status().Newest != nil }, "saved")
	assert.Equal(t, EndLost, recorder.Status().Newest.End)
	// The radio came back: the robot was enabled all along, which is a recording of its own.
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "again")
	assert.NotContains(t, typesOf(events), "robot.code_started")
}

// A robot that sends far too much must not hold up whoever asks how it is, and must not fill the disk.
func TestFlood(t *testing.T) {
	robot := newPretend(t)
	robot.enable(ModeTeleop)
	recorder, events := startRecorder(t, t.TempDir(), robot)
	_, err := recorder.ChangeSettings(func(settings *Settings) {
		settings.MostBytes = smallestShare
		settings.Limits = []Limit{{Topic: "/Flood/0", Kind: Above, Value: 0}}
	})
	require.NoError(t, err)
	stop := make(chan struct{})
	flooded := make(chan struct{})
	go func() {
		defer close(flooded)
		console := strings.Repeat("a line that says nothing at all\n", 32<<10) // A megabyte.
		for round := 0; ; round++ {
			select {
			case <-stop:
				return
			default:
			}
			for i := range 6000 {
				robot.Set(fmt.Sprintf("/Flood/%d", i), "double", "", math.Sin(float64(round+i)))
			}
			robot.Set("/Robot/Console", "string", "", fmt.Sprint(round)+console)
			robot.Set("/Robot/Alerts/errors", "string[]", "", []any{fmt.Sprintf("fault %d", round)})
			time.Sleep(10 * time.Millisecond)
		}
	}()
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "recording")
	slowest := time.Duration(0)
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		asked := time.Now()
		recorder.SetResting(false) // What the arena's loop does in every pass.
		slowest = max(slowest, time.Since(asked))
	}
	close(stop)
	<-flooded
	t.Logf("the arena's loop waited at most %v", slowest)
	recorder.mutex.Lock()
	assert.LessOrEqual(t, len(recorder.topics), mostTopics)
	assert.LessOrEqual(t, len(recorder.parts), mostParts4Robot)
	assert.LessOrEqual(t, len(recorder.console), mostConsoleLines)
	recorder.mutex.Unlock()
	assert.LessOrEqual(t, len(typesOf(events)), 5*mostTellsAMinute)
	assert.Less(t, slowest, 100*time.Millisecond)
}

func TestShareOfTheDisk(t *testing.T) {
	t.Parallel()
	recorder := New(t.TempDir(), nil)
	for i, bytes := range []int64{60 << 20, 50 << 20, 40 << 20, 30 << 20} {
		recording := &Recording{Id: fmt.Sprintf("20261229-10000%d", i), Started: time.Unix(int64(i), 0), Bytes: bytes,
			Starred: i == 0}
		require.NoError(t, saveFile(recorder.path(recording.Id, aboutFile), recording))
	}
	recorder.loadRecordings()
	recorder.settings.MostBytes = smallestShare
	recorder.makeRoom()
	list, used := recorder.Recordings(Query{Limit: 10})
	require.Len(t, list, 2)
	assert.Equal(t, "20261229-100003", list[0].Id)
	assert.Equal(t, "20261229-100000", list[1].Id, "a star keeps it")
	assert.Equal(t, int64(90<<20), used)
	assert.NoDirExists(t, filepath.Dir(recorder.path("20261229-100001", aboutFile)))

	recorder.free = func(string) (uint64, error) { return leastFreeBytes - 1, nil }
	recorder.write()
	assert.True(t, recorder.fullDisk)
}

// The power went off in the middle: what had been written is there.
func TestInterruptedRecording(t *testing.T) {
	recorder := New(t.TempDir(), nil)
	encoder := newLogEncoder()
	encoder.add("NT:/Robot/Speed", "double", 1_000_000, 1.0)
	encoder.add("NT:/Robot/Speed", "double", 5_000_000, 2.0)
	encoder.add("NT:/Robot/Speed", "double", 6_000_000, 3.0)
	const id = "20261229-100000"
	require.NoError(t, saveFile(recorder.path(id, aboutFile), &Recording{GoingOn: true, StartUs: 1_000_000}))
	require.NoError(t, os.WriteFile(recorder.path(id, logFile), encoder.buffer[:len(encoder.buffer)-3], 0o644))
	recorder.loadRecordings()
	recording, err := recorder.Recording(id)
	require.NoError(t, err)
	assert.Equal(t, EndInterrupted, recording.End)
	assert.Equal(t, 4.0, recording.Seconds)
	assert.False(t, recording.GoingOn)
}

func TestControlWords(t *testing.T) {
	word := func(value uint64) []byte { return binary.LittleEndian.AppendUint64(nil, value) }
	assert.Equal(t, controlState{known: true, enabled: true, mode: ModeAuto, fms: true},
		newControl(word(1<<newModeShift|newEnabled|newFms|0x1234)))
	assert.Equal(t, controlState{known: true, mode: ModeTest, eStop: true}, newControl(word(3<<newModeShift|newEStop)))
	assert.False(t, newControl([]byte{1}).known)
	assert.Equal(t, controlState{known: true, mode: ModeTeleop, eStop: true}, oldControl(oldEStop))
	assert.Equal(t, controlState{known: true, enabled: true, mode: ModeTest}, oldControl(oldEnabled|oldTest))

	var logged loggedControl
	assert.False(t, logged.state().known)
	assert.True(t, logged.take("/AdvantageKit/DriverStation/Enabled", true))
	assert.True(t, logged.take("/AdvantageKit/DriverStation/Autonomous", true))
	assert.False(t, logged.take("/Other/DriverStation/Enabled", false))
	assert.False(t, logged.take("/AdvantageKit/DriverStation/Joystick0", true))
	assert.Equal(t, controlState{known: true, enabled: true, mode: ModeAuto}, logged.state())
}

func TestLogRoundTrip(t *testing.T) {
	encoder := newLogEncoder()
	values := []struct {
		kind  string
		value any
	}{
		{"boolean", true}, {"int", int64(-7)}, {"double", 1.5}, {"float", 0.25}, {"string", "héllo"}, {"json", "{}"},
		{"boolean[]", []any{true, false}}, {"int[]", []any{int64(1), int64(2)}}, {"double[]", []any{1.0, 2.0}},
		{"float[]", []any{0.5}}, {"string[]", []any{"a", "", "c"}}, {"struct:Thing", []byte{1, 2, 3}},
	}
	for i, one := range values {
		encoder.add(one.kind, one.kind, int64(i)*1_000_000_000, one.value)
		encoder.add(one.kind, "raw", 0, []byte("another type than before"))
	}
	encoder.add("wrong", "double", 0, "text")
	got := []any{}
	require.NoError(t, readLog(bytes.NewReader(encoder.buffer), func(logEntry) bool { return true },
		func(_ logEntry, atUs int64, value any) {
			assert.Equal(t, int64(len(got))*1_000_000_000, atUs)
			got = append(got, value)
		}))
	for i, one := range values {
		assert.Equal(t, one.value, got[i], one.kind)
	}
	assert.Len(t, got, len(values))
	assert.ErrorIs(t, readLog(strings.NewReader("something else"), nil, nil), errNotALog)

	// The example of a record in WPILib's description of the format.
	example := &logEncoder{}
	example.record(1, 1_000_000, []byte{3, 0, 0, 0, 0, 0, 0, 0})
	assert.Equal(t, []byte{0x20, 1, 8, 0x40, 0x42, 0x0f, 3, 0, 0, 0, 0, 0, 0, 0}, example.buffer)
}

func TestThinKeepsPeaks(t *testing.T) {
	series := Series{Kind: "number"}
	for i := range 10000 {
		value := 0.0
		if i == 4321 {
			value = 99
		} else if i == 8765 {
			value = -99
		}
		series.Times, series.Values = append(series.Times, float64(i)/50), append(series.Values, value)
	}
	series.thin(400)
	assert.LessOrEqual(t, len(series.Times), 404)
	assert.Contains(t, series.Values, 99.0)
	assert.Contains(t, series.Values, -99.0)
	assert.True(t, slices.IsSorted(series.Times))
}

func TestSettings(t *testing.T) {
	recorder := New(t.TempDir(), nil)
	assert.Equal(t, "", recorder.Address())
	recorder.SetDefaultTeam(5987, FromTeamList)
	assert.Equal(t, "team_list", recorder.Status().TeamFrom)
	assert.Equal(t, "10.59.87.2", recorder.Address())
	assert.Equal(t, []string{"10.59.87.2:5810", "10.0.100.82:5810"}, recorder.addresses())
	for _, change := range []func(settings *Settings){
		func(settings *Settings) { settings.Team = -1 },
		func(settings *Settings) { settings.Address = "http://10.0.0.1/x" },
		func(settings *Settings) { settings.Address = "localhost:99999" },
		func(settings *Settings) { settings.Address = "robot.example.com" },
		func(settings *Settings) { settings.Address = "8.8.8.8:5810" },
		func(settings *Settings) { settings.Address = "169.254.169.254:80" },
		func(settings *Settings) { settings.MostBytes = 5 },
		func(settings *Settings) { settings.Pins = make([]string, mostPins+1) },
		func(settings *Settings) { settings.Limits = []Limit{{Topic: "x", Kind: "near"}} },
		func(settings *Settings) { settings.Limits = []Limit{{Kind: Above}} },
	} {
		_, err := recorder.ChangeSettings(change)
		assert.Error(t, err)
	}
	settings, err := recorder.ChangeSettings(func(settings *Settings) {
		settings.Team, settings.Address = 254, "localhost"
		settings.Limits = []Limit{{Topic: "/Robot/A", Kind: Above}, {Topic: "/Robot/B", Kind: Below}}
	})
	require.NoError(t, err)
	assert.Equal(t, "A", settings.Limits[0].Name)
	assert.NotEqual(t, settings.Limits[0].Id, settings.Limits[1].Id)
	assert.Equal(t, "localhost", recorder.Address())
	again := New(recorder.folder, nil)
	require.NoError(t, again.loadSettings())
	assert.Equal(t, settings, again.Settings())
}

func TestCellsAreNoFormulas(t *testing.T) {
	assert.Equal(t, "'=1+1", safeCell("=1+1"))
	assert.Equal(t, "-1.5", safeCell(-1.5))
	assert.Equal(t, "arm", safeCell("arm"))
}

func TestWhetherAProgramToldItsChanges(t *testing.T) {
	for value, expected := range map[any]Code{
		"0": {ChangedTold: true}, 0: {ChangedTold: true}, false: {ChangedTold: true}, "All changes committed": {ChangedTold: true},
		1: {Changed: true, ChangedTold: true}, true: {Changed: true, ChangedTold: true},
		"Uncomitted changes": {Changed: true, ChangedTold: true}, "Uncommitted changes": {Changed: true, ChangedTold: true},
		-1: {}, "Unknown": {}, "": {},
	} {
		code := Code{}
		assert.True(t, code.take("/Metadata/GitDirty", value))
		assert.Equal(t, expected, code, value)
	}
}
