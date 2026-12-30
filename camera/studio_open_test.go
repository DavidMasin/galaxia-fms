package camera

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/studiolink/pretend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// installStudio builds the pretended doglog command and puts it where Studio's is.
func installStudio(t *testing.T, state pretend.State) (statePath string) {
	t.Helper()
	folder := t.TempDir()
	bin, program := filepath.Join(folder, "bin"), filepath.Join(folder, "bin", "doglog")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	if runtime.GOOS == "windows" {
		program = filepath.Join(folder, "doglog-studio.exe")
		require.NoError(t, os.WriteFile(filepath.Join(bin, "doglog.cmd"), nil, 0o755))
	}
	output, err := exec.Command("go", "build", "-o", program, "../tools/pretend-studio").CombinedOutput()
	require.NoError(t, err, string(output))
	// Only now, as the build looks for its cache there.
	t.Setenv("LOCALAPPDATA", folder)
	t.Setenv("ProgramFiles", folder)
	t.Setenv("PATH", bin)
	statePath = filepath.Join(folder, "state.json")
	require.NoError(t, state.Write(statePath))
	t.Setenv(pretend.Variable, statePath)
	return statePath
}

func TestOpenInStudio(t *testing.T) {
	statePath := installStudio(t, pretend.State{Runs: []string{"jd7a"}})
	folder := t.TempDir()
	const id = "2026-12-29 20-14-03 Noa's test"
	started := time.Date(2026, 12, 29, 20, 14, 3, 0, time.UTC)
	add := func(id, more string) {
		require.NoError(t, os.MkdirAll(filepath.Join(folder, id), 0o755))
		data, err := json.Marshal(map[string]any{"id": id, "kind": KindEnable, "started": started, "seconds": 60,
			"cameras": []any{}, "robot_data": more != ""})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(folder, id, recordingFile), data, 0o600))
		if more != "" {
			require.NoError(t, os.WriteFile(filepath.Join(folder, id, robotValuesFile), []byte(more), 0o600))
		}
	}
	add(id, `{"recordings":[{"id":"r 1","starts_at":0.5},{"id":"r2","starts_at":30}]}`)
	add("bare", "")
	recorder, _ := newTestRecorder(t, folder, 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder = recorder

	var asked []string
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.EscapedPath()+" "+r.Header.Get("Authorization"))
		data := []byte("WPILOG\x00\x01\x00\x00\x00\x00")
		for _, at := range []uint64{700e6, 760e6} {
			data = append(data, 0x70, 1, 1)
			for i := range 8 {
				data = append(data, byte(at>>(8*i)))
			}
			data = append(data, 1)
		}
		_, _ = w.Write(data)
	}))
	defer fms.Close()
	follower, err := NewFmsFollower(fms.URL, "secret", receiver, recorder, true)
	require.NoError(t, err)

	request := func(method, path, kind, body, from, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = from+":5000", host
		r.Header.Set("Content-Type", kind)
		answer := httptest.NewRecorder()
		receiver.ServeHTTP(answer, r)
		return answer
	}
	open := func(what map[string]any) (answer studioAnswer) {
		body, _ := json.Marshal(what)
		response := request("POST", "/recordings/studio", "application/json", string(body), "127.0.0.1", "localhost:8791")
		require.Equal(t, 200, response.Code, response.Body)
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &answer))
		return answer
	}
	cursor := func() (answer map[string]any) {
		recorder.opener.asked = time.Time{}
		response := request("GET", "/recordings/studio/cursor", "", "", "127.0.0.1", "localhost:8791")
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &answer))
		return answer
	}
	state := func() pretend.State {
		state, err := pretend.Read(statePath)
		require.NoError(t, err)
		return state
	}

	// A page of another site, another computer, and a form cannot do it.
	receiver.Viewers = []netip.Prefix{netip.MustParsePrefix("10.0.100.8/32")}
	assert.Equal(t, 403, request("POST", "/recordings/studio", "application/json", `{}`, "10.0.100.8", "10.0.100.20:8791").Code)
	assert.Equal(t, 403, request("POST", "/recordings/studio", "application/json", `{}`, "127.0.0.1", "evil.example:8791").Code)
	assert.Equal(t, 415, request("POST", "/recordings/studio", "text/plain", `{}`, "127.0.0.1", "localhost:8791").Code)
	assert.Equal(t, 400, request("POST", "/recordings/studio", "application/json", `x`, "127.0.0.1", "localhost:8791").Code)
	assert.JSONEq(t, `{"command":true}`, request("GET", "/recordings/studio.json", "", "", "127.0.0.1", "localhost:8791").Body.String())
	assert.Contains(t, open(map[string]any{"recording": "nothing"}).Why, "not on this computer")
	assert.Contains(t, open(map[string]any{"recording": "bare"}).Why, "no log of the robot")
	assert.Contains(t, open(map[string]any{"run": "unknown"}).Why, "not on this computer")
	assert.Empty(t, state().Asked)
	assert.Empty(t, asked)

	// Not in DogLog: the log of the robot's recording at that moment, from the FMS.
	answer := open(map[string]any{"recording": id, "at": 42.5})
	assert.Equal(t, studioAnswer{Opened: true, Moved: true, By: "file"}, answer)
	assert.Equal(t, []string{"/api/v1/robot/recordings/r2/log.wpilog Bearer secret"}, asked)
	assert.Equal(t, 712.5, state().Time)
	assert.Equal(t, map[string]any{"recording": id, "at": 42.5, "about": false}, cursor())
	assert.NotContains(t, state().Sources[0].FileName, "Noa")
	for _, one := range state().Asked {
		if one[1] == "update" && one[0] == "source" {
			assert.NoFileExists(t, strings.TrimPrefix(one[2], "--path="), "nothing stays behind")
		}
	}
	open(map[string]any{"recording": id, "at": 2})
	assert.Equal(t, 701.5, state().Time)
	assert.Equal(t, 2.0, cursor()["at"])

	// In DogLog. By either name, and the log of the whole run begins before the recording.
	recorder.opener.run = func(recording Recording) (string, string) {
		if recording.Id == id {
			return "jd7a", "https://doglog.studio/runs/jd7a"
		}
		return "", ""
	}
	answer = open(map[string]any{"recording": id, "at": 10})
	assert.Equal(t, studioAnswer{Opened: true, Moved: true, About: true, By: "run", Link: "https://doglog.studio/runs/jd7a"}, answer)
	assert.Equal(t, 113.0, state().Time)
	recorder.opener.zero = func(string) (float64, bool, error) { return -5, true, nil }
	assert.False(t, open(map[string]any{"run": "jd7a", "at": 10}).About)
	assert.Equal(t, 115.0, state().Time)
	assert.Equal(t, 10.0, cursor()["at"])
	assert.Len(t, asked, 2, "the FMS is not needed for it")

	// While something is recorded nobody asks Studio, and a match is not disturbed for a log.
	count := len(state().Asked)
	recorder.sessions = append(recorder.sessions, &session{Recording: &Recording{}})
	assert.Contains(t, cursor()["why"], "being recorded")
	assert.Len(t, state().Asked, count)
	recorder.sessions = nil
	follower.match = &fmsMatch{State: "in_match"}
	assert.ErrorContains(t, follower.askLog(context.Background(), "r2", nil), "match is running")
	follower.match = nil

	// Without Studio the browser opens it, and without a run there it is said what to do.
	t.Setenv("PATH", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("ProgramFiles", "")
	answer = open(map[string]any{"recording": id, "at": 10})
	assert.False(t, answer.Opened)
	assert.Equal(t, "https://doglog.studio/runs/jd7a", answer.Link)
	recorder.opener.run = nil
	assert.Contains(t, open(map[string]any{"recording": id}).Why, "Get it from doglog.dev")

	recorder.opener.zero = func(string) (float64, bool, error) { return 0, true, errors.New("no clock") }
	begins, about := recorder.runBegins(Recording{})
	assert.Equal(t, runBegins, begins)
	assert.True(t, about, "a guess is called one")
	begins, _ = recorder.runBegins(Recording{Kind: KindClip})
	assert.Zero(t, begins)
}

func TestTheRunComesFromTheRecording(t *testing.T) {
	id, link := readRun([]byte(`{"doglog":{"state":"registered","id":"jd7a","link":"https://doglog.studio/runs/jd7a"}}`))
	assert.Equal(t, []string{"jd7a", "https://doglog.studio/runs/jd7a"}, []string{id, link})
	_, link = readRun([]byte(`{"doglog":{"id":"a","link":"javascript:alert(1)"}}`))
	assert.Empty(t, link)
	id, _ = runOf(Recording{})
	assert.Empty(t, id)
}
