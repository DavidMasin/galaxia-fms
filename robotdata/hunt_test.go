package robotdata

import (
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Robot code divides by zero now and then. What it says then must not take the Robot page and the list of recordings
// away from everybody: JSON has no infinity and no "not a number".
func TestARobotThatSaysInfinityIsStillShown(t *testing.T) {
	t.Parallel()
	for name, odd := range map[string]float64{"infinity": math.Inf(1), "minus infinity": math.Inf(-1), "not a number": math.NaN()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			robot := newPretend(t)
			robot.enable("")
			robot.Set("/Robot/Arm/Temp", "double", "C", 40.0)
			recorder, events := startRecorder(t, t.TempDir(), robot)
			_, err := recorder.ChangeSettings(func(settings *Settings) {
				settings.Limits = []Limit{
					{Name: "Hot", Topic: "/Robot/Arm/Temp", Kind: Above, Value: 70},
					{Name: "Cold", Topic: "/Robot/Arm/Temp", Kind: Below, Value: 5},
					{Name: "Current", Topic: "/Robot/Currents/1", Kind: Above, Value: 5},
				}
				settings.Pins = []string{"/Robot/Arm/Temp"}
			})
			require.NoError(t, err)
			eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connected")
			robot.enable(ModeTeleop)
			eventually(t, func() bool { return recorder.Status().Recording != nil }, "a recording starts")
			robot.Set("/Robot/Arm/Temp", "double", "C", odd)
			robot.Set("/Robot/Currents", "double[]", "A", []float64{1, odd})
			robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", odd)
			robot.Set("/Robot/Float", "float", "", float32(odd))
			time.Sleep(400 * time.Millisecond)
			_, _, err = recorder.AddMark("odd", "Dana", 0) // Keeps a recording that is this short.
			require.NoError(t, err)

			marshals := func(what string, value any) {
				_, err := json.Marshal(value)
				assert.NoError(t, err, what)
			}
			status := recorder.Status()
			marshals("status", status)
			recorder.sample()
			recorder.mutex.Lock()
			recorder.endPoint(time.Now())
			recorder.mutex.Unlock()
			points := recorder.Connection(time.Hour)
			require.NotEmpty(t, points)
			marshals("connection", points)
			values, _ := recorder.Values("", nil, 500)
			marshals("values", values)
			_, history := recorder.History([]string{"/Robot/Arm/Temp", "/Robot/Currents/1", "/Robot/Float"}, time.Minute)
			marshals("history", history)
			list, _ := recorder.Recordings(Query{Limit: 50})
			marshals("recordings", list)
			all, _ := events.Since(0, nil)
			marshals("events", all)

			robot.enable("")
			eventually(t, func() bool {
				list, _ := recorder.Recordings(Query{Limit: 50})
				return len(list) == 1 && !list[0].GoingOn
			},
				"the recording ends")
			list, _ = recorder.Recordings(Query{Limit: 50})
			marshals("the recording", list)
			id := list[0].Id
			summary, err := recorder.Summary(id)
			require.NoError(t, err)
			marshals("summary", summary)
			series, err := recorder.SeriesOf(id, []string{"/Robot/Arm/Temp", "/Robot/Currents/1", "/Robot/Float"}, 100, 0, 0)
			require.NoError(t, err)
			marshals("series", series)
			series, err = recorder.SeriesOf(id, []string{"/Robot/Arm/Temp"}, 100, math.NaN(), math.Inf(1))
			require.NoError(t, err)
			marshals("series of an odd time", series)
			// And it is kept: its notes are a file of JSON too.
			eventually(t, func() bool { return assert.FileExists(new(testing.T), recorder.path(id, aboutFile)) }, "about")
			again := New(recorder.folder, nil)
			again.loadRecordings()
			kept, _ := again.Recordings(Query{Limit: 50})
			require.Len(t, kept, 1)
			assert.False(t, kept[0].GoingOn, "the end of the recording is on the disk")
		})
	}
}

// Whatever a robot program publishes, the connection to it stays: a value that is not what its kind says, very long, or
// has an odd name must not make the Robot page look for the robot again.
func TestOddValuesKeepTheConnection(t *testing.T) {
	t.Parallel()
	odd := []struct {
		name, kind string
		value      any
	}{
		{"/Robot/Console", "string", strings.Repeat("a very long line ", 20000)},
		{"/Robot/Odd/" + strings.Repeat("deep/", 80) + "value", "double", 1.0},
		{"/Robot/Odd/<script>alert(1)</script>", "string", "\x00\xff\xfe not text"},
		{"/Robot/Odd/Mismatch", "double[]", "text"},
		{"/SmartDashboard/Alerts/errors", "string[]", []any{"Alert", int64(4), nil}},
		{"/Robot/Odd/Raw", "raw", make([]byte, 200000)},
		{"/Robot/Odd/Many", "double[]", make([]float64, 20000)},
		{"/Robot/Drive/Pose", "struct:Pose2d", []byte{1, 2, 3}},
		{"/Robot/Odd/Nothing", "string", nil},
		{"", "double", 1.0},
		{"/Robot/Odd/Topic", "int", int64(math.MinInt64)},
		{"/Robot/SystemStats/BatteryVoltage", "double", []any{}},
	}
	for i, one := range odd {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			robot := newPretend(t)
			robot.enable("")
			recorder, _ := startRecorder(t, t.TempDir(), robot)
			eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connected")
			recorder.mutex.Lock()
			since := recorder.connected
			recorder.mutex.Unlock()
			robot.enable(ModeTeleop)
			robot.Set(one.name, one.kind, "", one.value)
			time.Sleep(700 * time.Millisecond)
			recorder.mutex.Lock()
			assert.Equal(t, since, recorder.connected, one.name)
			assert.NotNil(t, recorder.client, one.name)
			recorder.mutex.Unlock()
		})
	}
}

// cutPower gives the recorder's folder as a power cut would leave it: a copy of the files of this moment.
func cutPower(t *testing.T, recorder *Recorder) string {
	recorder.files.Lock()
	defer recorder.files.Unlock()
	folder := t.TempDir()
	require.NoError(t, os.CopyFS(folder, os.DirFS(recorder.folder)))
	return folder
}

// A power cut ends a recording. What was marked and noted in it up to a moment before is still there.
func TestAPowerCutKeepsTheMarksOfTheRecording(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 12.6)
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connected")
	robot.enable(ModeAuto)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "a recording starts")
	time.Sleep(time.Second) // The first second is on the disk.
	robot.enable(ModeTeleop)
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 9.5)
	_, _, err := recorder.AddMark("the arm hit the frame", "Dana", 0)
	require.NoError(t, err)
	time.Sleep(notesEvery + 2*writeEvery)

	after := New(cutPower(t, recorder), nil)
	after.loadRecordings()
	list, _ := after.Recordings(Query{Limit: 50})
	require.Len(t, list, 1)
	assert.Equal(t, EndInterrupted, list[0].End)
	assert.False(t, list[0].GoingOn)
	require.Len(t, list[0].Marks, 1)
	assert.Equal(t, "the arm hit the frame", list[0].Marks[0].Text)
	assert.Len(t, list[0].Modes, 2)
	require.NotNil(t, list[0].BatteryLow)
	assert.Equal(t, 9.5, *list[0].BatteryLow)
}

// The notes of a recording are the last file written, and a power cut can leave them empty. The recording is then kept
// with what its log tells, and not left on the disk where nobody finds or deletes it.
func TestARecordingWhoseNotesWereLostIsKept(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connected")
	robot.enable(ModeTeleop)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "a recording starts")
	id := recorder.Status().Recording.Id
	for i := range 20 {
		robot.Set("/Robot/Arm/Angle", "double", "deg", float64(i))
		time.Sleep(100 * time.Millisecond)
	}
	folder := cutPower(t, recorder)
	require.NoError(t, os.Truncate(filepath.Join(folder, recordingsFolder, id, aboutFile), 0))
	// Of another one nothing is left at all.
	require.NoError(t, os.MkdirAll(filepath.Join(folder, recordingsFolder, "20200101-100000"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(folder, recordingsFolder, "20200101-100000", aboutFile), nil, 0o644))

	// Of a third one the notes cannot be read now, which says nothing about them.
	kept := filepath.Join(folder, recordingsFolder, "20200101-110000")
	require.NoError(t, os.MkdirAll(filepath.Join(kept, aboutFile), 0o755))
	// And the log of a fourth one is spoiled, but there.
	spoiled := filepath.Join(folder, recordingsFolder, "20200101-120000")
	require.NoError(t, os.MkdirAll(spoiled, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(spoiled, logFile), []byte("no log"), 0o644))

	after := New(folder, nil)
	after.loadRecordings()
	assert.DirExists(t, kept)
	assert.DirExists(t, spoiled)
	list, _ := after.Recordings(Query{Limit: 50})
	require.Len(t, list, 1)
	assert.Equal(t, id, list[0].Id)
	assert.Equal(t, EndInterrupted, list[0].End)
	assert.True(t, list[0].Incomplete)
	assert.Greater(t, list[0].Seconds, 1.0)
	assert.Zero(t, list[0].Team, "the log does not say whose robot it was")
	assert.WithinDuration(t, time.Now(), list[0].Started, time.Minute)
	assert.Positive(t, list[0].Bytes)
	series, err := after.SeriesOf(id, []string{"/Robot/Arm/Angle"}, 100, 0, 0)
	require.NoError(t, err)
	require.Len(t, series, 1)
	assert.NotEmpty(t, series[0].Values)
	assert.NoDirExists(t, filepath.Join(folder, recordingsFolder, "20200101-100000"))
	// It is in the list for good: the notes are written anew.
	after.saveChanged()
	again := New(folder, nil)
	again.loadRecordings()
	list, _ = again.Recordings(Query{Limit: 50})
	require.Len(t, list, 1)
}

// The cameras film a touch of the button too, and the log belongs beside that film.
func TestAShortTouchIsKept(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connected")
	robot.enable(ModeTeleop)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "a recording starts")
	time.Sleep(200 * time.Millisecond)
	robot.enable("")
	eventually(t, func() bool {
		list, _ := recorder.Recordings(Query{Limit: 50})
		return len(list) == 1 && !list[0].GoingOn
	}, "it ends")
	time.Sleep(200 * time.Millisecond) // It would be deleted now.
	list, _ := recorder.Recordings(Query{Limit: 50})
	require.Len(t, list, 1)
	assert.Less(t, list[0].Seconds, 1.0)
}
