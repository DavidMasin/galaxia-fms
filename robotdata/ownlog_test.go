package robotdata

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/robotlog"
	"github.com/DavidMasin/galaxia-fms/robotlog/pretendrobot"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pretendFiles(t *testing.T, password string) (*pretendrobot.Server, int) {
	secrets.Base = t.TempDir()
	t.Cleanup(func() { secrets.Base = "" })
	server := &pretendrobot.Server{Logs: t.TempDir(), User: "systemcore", Password: password}
	address, err := server.Listen("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(address)
	number, _ := strconv.Atoi(port)
	return server, number
}

// ownLogAround is what WPILib writes on the robot: values the program does not publish, and the control word.
func ownLogAround(startUs int64, wall time.Time, values int) []byte {
	encoder := newLogEncoder()
	word := func(enabled bool) []byte {
		data := make([]byte, 8)
		if enabled {
			data[7] = newEnabled >> 56
		}
		return data
	}
	encoder.add("systemTime", "int", startUs-2e6, wall.UnixMicro()-2e6)
	encoder.add("NT:/DriverStation/ControlWord", "struct:ControlWord", startUs-1e6, word(false))
	encoder.add("NT:/Telemetry/Arm/Secret", "double", startUs-5e5, 1.5)
	encoder.add("NT:/DriverStation/ControlWord", "struct:ControlWord", startUs, word(true))
	for i := range values {
		encoder.add("NT:/Telemetry/Arm/Secret", "double", startUs+int64(i)*1000, float64(i))
	}
	encoder.add("NT:/DriverStation/ControlWord", "struct:ControlWord", startUs+3e6, word(false))
	return encoder.buffer
}

func newest(recorder *Recorder) *Recording {
	list, _ := recorder.Recordings(Query{Limit: 1})
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

func ownState(recorder *Recorder) OwnLog {
	if recording := newest(recorder); recording != nil && recording.OwnLog != nil {
		return *recording.OwnLog
	}
	return OwnLog{}
}

func pointTo[T any](value T) *T { return &value }

func TestOwnLogIsFetchedOnceTheRobotIsDisabled(t *testing.T) {
	server, port := pretendFiles(t, "systemcore")
	robot := newPretend(t)
	folder := t.TempDir()
	recorder, _ := startRecorder(t, folder, robot)
	robot.enable("")
	eventually(t, func() bool { return recorder.Status().Enabled != nil }, "connects")
	assert.False(t, recorder.OwnLogStatus().On)
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{On: pointTo(true), Port: &port}))

	robot.enable(ModeTeleop)
	eventually(t, func() bool { return newest(recorder) != nil }, "records")
	started := newest(recorder)
	path := filepath.Join(server.Logs, "WPILIB_20261229_200000.wpilog")
	require.NoError(t, os.WriteFile(path, ownLogAround(started.StartUs, started.Started, 20_000), 0o644))
	time.Sleep(1200 * time.Millisecond)
	assert.Equal(t, "the robot is enabled", recorder.OwnLogStatus().Holds)
	assert.Error(t, recorder.CheckOwnLogs(t.Context()))
	assert.Empty(t, server.Logins(), "nobody signs in while it is enabled")
	_, err := recorder.OwnLogPath(started.Id)
	assert.ErrorIs(t, err, ErrNoOwnLog)
	robot.enable("")

	eventually(t, func() bool { return ownState(recorder).State == OwnReady }, "fetches it")
	own := ownState(recorder)
	assert.True(t, own.Sure)
	path, err = recorder.OwnLogPath(started.Id)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, own.Bytes, int64(len(data)))
	first, values := int64(-1), 0
	require.NoError(t, readLog(bytes.NewReader(data), func(logEntry) bool { return true },
		func(entry logEntry, atUs int64, _ any) {
			if first < 0 {
				first = atUs
			}
			if entry.name == "NT:/Telemetry/Arm/Secret" {
				values++
			}
		}))
	assert.Equal(t, started.StartUs, first, "it begins when the recording does")
	assert.Greater(t, values, 1000)
	_, used := recorder.Recordings(Query{Limit: 1})
	assert.Greater(t, used, own.Bytes)

	// The recording is ready a moment before the whole round is over, which takes away what was wrong before it.
	eventually(t, func() bool { return recorder.OwnLogStatus().Problem == "" }, "forgets the problem")
	status := recorder.OwnLogStatus()
	assert.Equal(t, "systemcore", status.SignedInAs)
	assert.Len(t, status.Files, 1)

	// Another controller at the same address gets no login until somebody asks for it.
	server.Close()
	other := &pretendrobot.Server{Logs: server.Logs, User: "systemcore", Password: "systemcore"}
	_, err = other.Listen(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	require.NoError(t, err)
	defer other.Close()
	recorder.setOwn(started.Id, OwnLog{State: OwnNone})
	_, err = recorder.FetchOwnLog(started.Id)
	require.NoError(t, err)
	eventually(t, func() bool { return recorder.OwnLogStatus().Problem != "" }, "notices")
	assert.Contains(t, recorder.OwnLogStatus().Problem, "another robot controller")
	assert.Empty(t, other.Logins())
	require.NoError(t, recorder.CheckOwnLogs(t.Context()))
	assert.Equal(t, []string{"systemcore"}, other.Logins())
}

func TestOwnLogTransferBreaksOffWhenTheRobotIsEnabled(t *testing.T) {
	server, port := pretendFiles(t, "systemcore")
	robot := newPretend(t)
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{On: pointTo(true), Port: &port}))
	robot.enable(ModeTeleop)
	eventually(t, func() bool { return newest(recorder) != nil }, "records")
	started := newest(recorder)
	require.NoError(t, os.WriteFile(filepath.Join(server.Logs, "a.wpilog"),
		ownLogAround(started.StartUs, started.Started, 200_000), 0o644)) // Many seconds of it.
	time.Sleep(1100 * time.Millisecond)
	robot.enable("")
	eventually(t, func() bool { return server.Sent() > 200_000 }, "fetches")
	robot.enable(ModeTeleop)
	enabled := time.Now()
	last, at := server.Sent(), enabled
	for time.Since(enabled) < 700*time.Millisecond {
		if sent := server.Sent(); sent != last {
			last, at = sent, time.Now()
		}
		time.Sleep(time.Millisecond)
	}
	t.Logf("The last bytes went out %v after the robot was enabled", at.Sub(enabled))
	assert.Less(t, at.Sub(enabled), 400*time.Millisecond)
	eventually(t, func() bool {
		recording, err := recorder.Recording(started.Id)
		return err == nil && recording.OwnLog.State == OwnWaiting && recorder.OwnLogStatus().Problem == "the robot is enabled"
	}, "waits and says why")
}

func TestOwnLogRests(t *testing.T) {
	server, port := pretendFiles(t, "systemcore")
	robot := newPretend(t)
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{On: pointTo(true), Port: &port}))
	eventually(t, func() bool { return recorder.Status().Connected }, "connects")
	assert.ErrorContains(t, recorder.CheckOwnLogs(t.Context()), "not known whether")
	robot.enable("")
	eventually(t, func() bool { return recorder.mayFetch() == nil }, "may")
	recorder.SetScheduled(true)
	assert.ErrorContains(t, recorder.CheckOwnLogs(t.Context()), "qualification or playoff")
	recorder.SetScheduled(false)
	assert.Empty(t, server.Logins())
	require.NoError(t, recorder.CheckOwnLogs(t.Context()))
}

func TestOwnLogPasswordStaysInItsPlace(t *testing.T) {
	server, port := pretendFiles(t, "arm87-Secret")
	robot := newPretend(t)
	folder := t.TempDir()
	recorder, _ := startRecorder(t, folder, robot)
	robot.enable("")
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{On: pointTo(true), Port: &port}))
	eventually(t, func() bool { return recorder.mayFetch() == nil }, "may")
	assert.ErrorIs(t, recorder.CheckOwnLogs(t.Context()), robotlog.ErrLogin)
	// A key that was accepted by itself is not enough for a login of the team's own: somebody has to look first.
	recorder.own.mutex.Lock()
	recorder.own.settings.Keys["localhost"] = []string{"SHA256:any"}
	recorder.own.mutex.Unlock()
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{User: pointTo("systemcore"), Password: pointTo("arm87-Secret")}))
	before := len(server.Logins())
	_, err := recorder.dialRobot(t.Context(), false)
	assert.ErrorIs(t, err, errOwnLoginWaits)
	assert.Len(t, server.Logins(), before, "the password went nowhere")
	require.NoError(t, recorder.CheckOwnLogs(t.Context()))
	signedIn, err := recorder.dialRobot(t.Context(), false)
	require.NoError(t, err, "and after that it signs in by itself")
	signedIn.Close()
	status, _ := json.Marshal(recorder.OwnLogStatus())
	assert.NotContains(t, string(status), "arm87")
	assert.Contains(t, string(status), `"hasPassword":true`)
	require.NoError(t, filepath.WalkDir(folder, func(path string, entry os.DirEntry, _ error) error {
		if !entry.IsDir() {
			data, _ := os.ReadFile(path)
			assert.NotContains(t, string(data), "arm87", path)
		}
		return nil
	}))
	// The password was for that user only.
	require.NoError(t, recorder.ChangeOwnLogs(OwnLogChange{User: pointTo("lvuser")}))
	assert.Empty(t, recorder.password())
	assert.Error(t, recorder.ChangeOwnLogs(OwnLogChange{MostBytes: pointTo(int64(5))}))
	assert.Contains(t, server.Logins(), "systemcore")
}

func TestWhichLogARecordingIsIn(t *testing.T) {
	started := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	recording := Recording{Started: started, StartUs: 100e6, Seconds: 10}
	wall := func(off time.Duration) int64 { return started.Add(off).UnixMicro() }
	for name, one := range map[string]struct {
		part        robotlog.Part
		enabled     bool
		sure, found bool
	}{
		"enabled then":                 {robotlog.Part{Values: 5, EndUs: 111e6, WallUs: wall(time.Second)}, true, true, true},
		"clock never set":              {robotlog.Part{Values: 5, EndUs: 111e6}, true, false, true},
		"clocks half an hour apart":    {robotlog.Part{Values: 5, EndUs: 111e6, WallUs: wall(30 * time.Minute)}, true, false, true},
		"another day":                  {robotlog.Part{Values: 5, EndUs: 111e6, WallUs: wall(-24 * time.Hour)}, true, false, false},
		"by hand, the clocks agree":    {robotlog.Part{Values: 5, EndUs: 111e6, WallUs: wall(time.Second)}, false, false, true},
		"by hand, the log ends before": {robotlog.Part{Values: 5, EndUs: 105e6, WallUs: wall(time.Second)}, false, false, false},
		"not enabled, clocks apart":    {robotlog.Part{Values: 5, EndUs: 111e6, WallUs: wall(time.Hour)}, false, false, false},
		"began later":                  {robotlog.Part{Values: 5, BeginUs: 101e6, EndUs: 111e6}, true, false, false},
		"nothing from then":            {robotlog.Part{EndUs: 90e6}, false, false, false},
	} {
		sure, found := isIn(one.part, recording, 110e6, one.enabled)
		assert.Equal(t, one.sure, sure, name)
		assert.Equal(t, one.found, found, name)
	}

	files := []robotlog.File{
		{Name: "now", Modified: started.Add(5 * time.Hour)}, {Name: "that", Modified: started.Add(time.Minute)},
		{Name: "before", Modified: started.Add(-time.Hour)}, {Name: "long before", Modified: started.Add(-9 * time.Hour)},
		{Name: "older", Modified: started.Add(-99 * time.Hour)},
	}
	names := []string{}
	for _, file := range likely(files, recording) {
		names = append(names, file.Name)
	}
	assert.Equal(t, "that now before long before", strings.Join(names, " "))
}

// The file is one that DogLog 2027.6.0 wrote itself, in WPILib's simulation. It is that of tools/pretend-robot.
func TestCutOfALogByDogLog(t *testing.T) {
	log, err := os.ReadFile("testdata/doglog-2027.6.0.wpilog")
	require.NoError(t, err)
	const enabledUs, disabledUs = 386_295_870, 386_668_126
	var out bytes.Buffer
	watch := enableWatch{fromUs: enabledUs}
	part, err := robotlog.Cut(bytes.NewReader(log), &out, enabledUs, disabledUs,
		robotlog.Watch{Wants: watch.wants, Value: watch.value})
	require.NoError(t, err)
	assert.True(t, watch.found, "the robot was enabled then")
	assert.Zero(t, part.WallUs, "WPILib says the time of day every five seconds, and this log is shorter")
	var times []int64
	names := map[string]bool{}
	require.NoError(t, readLog(&out, func(logEntry) bool { return true }, func(entry logEntry, atUs int64, _ any) {
		times = append(times, atUs)
		names[entry.name] = true
	}))
	assert.EqualValues(t, enabledUs, slices.Min(times))
	assert.LessOrEqual(t, slices.Max(times), int64(disabledUs))
	assert.True(t, names["NT:/Telemetry/SystemStats/BatteryVoltage"], "what was set before is in it")

	watch = enableWatch{fromUs: disabledUs}
	_, err = robotlog.Cut(bytes.NewReader(log), &bytes.Buffer{}, disabledUs, disabledUs+1e6,
		robotlog.Watch{Wants: watch.wants, Value: watch.value})
	require.NoError(t, err)
	assert.False(t, watch.found, "it was disabled then")
}
