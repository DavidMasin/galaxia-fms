package studiolink

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/DavidMasin/galaxia-fms/studiolink/pretend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// This test program is the pretended doglog command too, when it is started as one.
func TestMain(m *testing.M) {
	if os.Getenv(pretend.Variable) != "" {
		os.Exit(pretend.Main())
	}
	os.Exit(m.Run())
}

// install puts the pretended command where Studio puts the real one, and gives the file with its state.
func install(t *testing.T, state pretend.State) (*Studio, string) {
	t.Helper()
	self, err := os.Executable()
	require.NoError(t, err)
	folder := filepath.Join(t.TempDir(), "DogLog Studio & 100%PATH%")
	bin := filepath.Join(folder, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	if runtime.GOOS == "windows" {
		data, err := os.ReadFile(self)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(folder, "doglog-studio.exe"), data, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(bin, "doglog.cmd"), []byte("exit /b 99\r\n"), 0o755))
		t.Setenv("LOCALAPPDATA", t.TempDir())
		t.Setenv("ProgramFiles", t.TempDir())
	} else {
		require.NoError(t, os.Symlink(self, filepath.Join(bin, "doglog")))
	}
	t.Setenv("PATH", bin)
	path := filepath.Join(t.TempDir(), "state.json")
	require.NoError(t, state.Write(path))
	t.Setenv(pretend.Variable, path)
	studio := New()
	studio.nap = func(context.Context, time.Duration) {}
	return studio, path
}

func read(t *testing.T, path string) pretend.State {
	t.Helper()
	state, err := pretend.Read(path)
	require.NoError(t, err)
	return state
}

// writeLog makes a log with a value at each of these seconds.
func writeLog(t *testing.T, path string, seconds ...float64) string {
	t.Helper()
	data := []byte("WPILOG\x00\x01\x00\x00\x00\x00")
	record := func(id byte, at float64, payload []byte) {
		data = append(data, 7<<4, id, byte(len(payload)))
		data = binary.LittleEndian.AppendUint64(data, uint64(at*1e6))
		data = append(data, payload...)
	}
	// Announced long before the first value, which must not count.
	record(0, 1, []byte("\x00\x01\x00\x00\x00\x01\x00\x00\x00a\x05\x00\x00\x00int64\x00\x00\x00\x00"))
	for _, at := range seconds {
		record(1, at, make([]byte, 8))
	}
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

func shownLogs(state pretend.State) (names []string) {
	for _, one := range state.Sources {
		names = append(names, one.FileName)
	}
	return names
}

// commands are the first two words of everything that was asked.
func commands(state pretend.State) (names []string) {
	for _, one := range state.Asked {
		names = append(names, strings.Join(one[:min(2, len(one))], " "))
	}
	return names
}

func TestOneRecordingAfterAnother(t *testing.T) {
	studio, path := install(t, pretend.State{Runs: []string{"jd7a", "jd7b"}, Unready: 3})
	assert.True(t, studio.Installed())
	assert.Equal(t, State{Installed: true}, studio.Check(t.Context()))
	assert.Equal(t, []string{"window list"}, commands(read(t, path)), "looking never starts Studio")

	moved, why, err := studio.Open(t.Context(), What{Key: "a", Run: "jd7a"}, 12.5)
	require.NoError(t, err, "a Studio that was just started has not got the runs yet")
	assert.True(t, moved, why)
	assert.Equal(t, 112.5, read(t, path).Time)
	key, after, err := studio.Cursor(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "a", key)
	assert.InDelta(t, 12.5, after, .001)

	// The same again only moves: Studio refuses to open a run twice.
	moved, _, err = studio.Open(t.Context(), What{Key: "a", Run: "jd7a"}, 3)
	require.NoError(t, err)
	assert.True(t, moved)
	assert.Equal(t, 103.0, read(t, path).Time)

	// Another one takes its place, as Studio goes by the clock of the first.
	folder := t.TempDir()
	name := `it's "a" log שלום & 100%PATH%.wpilog`
	if runtime.GOOS == "windows" {
		name = strings.ReplaceAll(name, `"`, "") // No file there can be called so.
	}
	file := writeLog(t, filepath.Join(folder, name), 502, 500, 560)
	moved, why, err = studio.Open(t.Context(), What{Key: "file", Path: file}, 7)
	require.NoError(t, err)
	assert.True(t, moved, why)
	state := read(t, path)
	assert.Equal(t, []string{filepath.Base(file)}, shownLogs(state))
	assert.Equal(t, 507.0, state.Time)
	assert.Contains(t, state.Asked, []string{"source", "update", "--path=" + file, "--window=0d8d6bca", "--json-output"},
		"one argument, as it is")
	signedIn := true
	assert.Equal(t, State{true, true, &signedIn}, studio.Check(t.Context()))
}

func TestWhatAPersonOpenedStays(t *testing.T) {
	theirs := pretend.Source{Id: "theirs", Type: "log", FileName: "theirs.wpilog", Start: 5, End: 50}
	studio, path := install(t, pretend.State{Window: "w1", Sources: []pretend.Source{theirs}, Runs: []string{"a", "b"}})
	for _, run := range []string{"a", "b"} {
		moved, why, err := studio.Open(t.Context(), What{Key: run, Run: run}, 1)
		require.NoError(t, err)
		assert.False(t, moved)
		assert.Contains(t, why, "another log")
	}
	state := read(t, path)
	assert.Equal(t, []string{"theirs.wpilog", "b-robot.wpilog"}, shownLogs(state), "only the one from here made room")
	assert.NotContains(t, commands(state), "timeline update", "it would be a wrong moment")
	_, _, err := studio.Cursor(t.Context())
	assert.ErrorIs(t, err, ErrNothingShown)

	state.Sources = []pretend.Source{{Id: "live", Type: "live", Start: 1, End: 9}}
	require.NoError(t, state.Write(path))
	_, why, err := studio.Open(t.Context(), What{Key: "a", Run: "a"}, 1)
	require.NoError(t, err)
	assert.Contains(t, why, "the robot itself")
	assert.Equal(t, "live", read(t, path).Sources[0].Id)
}

func TestOnlyOwnLogsAreClosed(t *testing.T) {
	studio, path := install(t, pretend.State{Window: "w1", Sources: []pretend.Source{{Id: "theirs"}, {Id: "live"}}})
	studio.opened["w1"] = map[string]string{"live": "a", "": "b", "--window": "c"}
	for _, id := range []string{"theirs", "live", "", "log9"} {
		assert.Error(t, studio.closeOwn(t.Context(), "w1", id), id)
	}
	studio.opened[""] = map[string]string{"log1": "a"}
	assert.Error(t, studio.closeOwn(t.Context(), "", "log1"))
	assert.Empty(t, read(t, path).Asked)
}

func TestWhatIsNotAnIdOrALog(t *testing.T) {
	studio, path := install(t, pretend.State{Window: "w1", Runs: []string{"a"}})
	folder := t.TempDir()
	good := writeLog(t, filepath.Join(folder, "a.wpilog"), 1)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.exe"), nil, 0o600))
	for _, what := range []What{
		{}, {Run: ""}, {Run: "--path=x"}, {Run: "a b"}, {Run: "a\n"}, {Run: `a"`}, {Run: "a&calc"}, {Run: "%PATH%"},
		{Run: "שלום"}, {Run: strings.Repeat("a", 101)}, {Run: "a", Path: good}, {Path: "a.wpilog"},
		{Path: filepath.Join(folder, "a.exe")}, {Path: filepath.Join(folder, "none.wpilog")},
		{Path: good + "\n"}, {Path: "--help"}, {Path: folder},
	} {
		_, _, err := studio.Open(t.Context(), what, 1)
		assert.Error(t, err, "%q", what)
	}
	assert.Empty(t, read(t, path).Asked, "without a run or a file Studio would connect to the robot")
}

// Everything that is ever run is one of these, whatever happens.
func TestNothingElseIsRun(t *testing.T) {
	allowed := []string{"window list", "source get", "source update", "source delete", "timeline get", "timeline update", "run list"}
	source, err := os.ReadFile("studiolink.go")
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(source), "studio.run("), "ask and closeOwn")
	for _, word := range []string{`"tunable"`, `"relay"`, `"settings"`, `"dashboard"`, `"robot"`, `"storage"`, `"url"`} {
		assert.NotContains(t, string(source), word)
	}
	studio, path := install(t, pretend.State{Runs: []string{"a", "b"}})
	for _, run := range []string{"a", "b", "none"} {
		_, _, _ = studio.Open(t.Context(), What{Key: run, Run: run}, 1)
		_, _, _ = studio.Cursor(t.Context())
		studio.Check(t.Context())
	}
	for _, asked := range commands(read(t, path)) {
		assert.True(t, slices.Contains(allowed, asked), asked)
	}
}

func TestStudioRefusesOrHangs(t *testing.T) {
	studio, path := install(t, pretend.State{Window: "w1"})
	_, _, err := studio.Open(t.Context(), What{Key: "a", Run: "a"}, 1)
	assert.ErrorContains(t, err, "signed in to Cloud", "Studio's own words say best what to do")
	signedIn := false
	assert.Equal(t, State{true, true, &signedIn}, studio.Check(t.Context()))

	state := read(t, path)
	state.Hang = "source update"
	require.NoError(t, state.Write(path))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	began, done := time.Now(), make(chan error, 1)
	go func() {
		_, _, err := studio.Open(ctx, What{Key: "a", Run: "a"}, 1)
		done <- err
	}()
	require.Eventually(t, func() bool { return !studio.busy.TryLock() || func() bool { studio.busy.Unlock(); return false }() },
		time.Second, time.Millisecond)
	_, _, err = studio.Open(t.Context(), What{Key: "b", Run: "b"}, 1)
	assert.ErrorIs(t, err, ErrBusy)
	assert.ErrorIs(t, <-done, errTooSlow)
	assert.Less(t, time.Since(began), 4*time.Second)
}

// On Windows a Studio that the command starts keeps the command's pipes, and reading to their end would never end.
func TestStudioKeepsThePipes(t *testing.T) {
	studio, _ := install(t, pretend.State{Window: "w1", HoldPipe: true})
	t.Cleanup(func() { time.Sleep(pretend.Holds) }) // Windows deletes no program that still runs.
	began := time.Now()
	_, err := studio.windows(t.Context())
	assert.NoError(t, err)
	assert.Less(t, time.Since(began), pretend.Holds-time.Second)
}

func TestNotInstalled(t *testing.T) {
	studio, path := install(t, pretend.State{})
	// One that lies where this program happens to run is not Studio's.
	folder := t.TempDir()
	for _, name := range []string{"doglog", "doglog.cmd", "doglog-studio.exe"} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte("#!/bin/sh\n"), 0o755))
	}
	t.Chdir(folder)
	t.Setenv("PATH", strings.Join([]string{".", "", "bin"}, string(os.PathListSeparator)))
	assert.False(t, studio.Installed())
	_, _, err := studio.Open(t.Context(), What{Key: "a", Run: "a"}, 1)
	assert.True(t, errors.Is(err, ErrNotInstalled))
	assert.Empty(t, read(t, path).Asked)
}
