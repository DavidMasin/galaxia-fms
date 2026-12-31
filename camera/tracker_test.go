package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const onePlace = `{"level": true, "cameras": {"pi": {"position": [0, 0, 3], "rotation": [[0, 0, 1], [-1, 0, 0], [0, -1, 0]],
	"focal": 800, "size": [1280, 720]}}}`

func trackerForTest(t *testing.T) (*Receiver, func(from, method, path, body string) *httptest.ResponseRecorder) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.Recorder, err = NewRecorder(t.TempDir(), 0)
	assert.Nil(t, err)
	receiver.Tracker = NewTracker(context.Background(), receiver, t.TempDir(), "8791")
	receiver.Tracker.port = "1" // Nothing answers there.
	return receiver, func(from, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		receiver.ServeHTTP(w, r)
		return w
	}
}

func TestTheFieldIn3dIsForThisComputerOnly(t *testing.T) {
	receiver, ask := trackerForTest(t)
	receiver.Viewers, _ = ParseViewers("10.0.100.5")
	for path, code := range map[string]int{"/field3d": 200, "/field3d/field3d.js": 200, "/field3d/scene.js": 200,
		"/field3d/three.js": 200, "/field3d/status.json": 200, "/field3d/state": http.StatusBadGateway, "/field3d/none.js": 404,
		"/field3d/robots/none.json": 404, "/field3d/robots/..%2fsettings.json": 404, "/field3d/%2e%2e/files.go": 404,
		"/field3dx": 404} {
		assert.Equal(t, code, ask("127.0.0.1", "GET", path, "").Code, path)
		assert.Equal(t, http.StatusForbidden, ask("10.0.100.5", "GET", path, "").Code, "a viewer: "+path)
	}
	assert.Equal(t, http.StatusForbidden, ask("10.0.100.5", "POST", "/field3d/do", `{"on": true}`).Code)
	assert.False(t, receiver.Tracker.settings.On)

	// Another web site's page cannot send this type without asking first.
	r := httptest.NewRequest("POST", "/field3d/do", bytes.NewReader([]byte(`{"on": true}`)))
	r.RemoteAddr, r.Host = "127.0.0.1:5000", "localhost:8791"
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, r)
	assert.Equal(t, http.StatusUnsupportedMediaType, w.Code)
}

func TestTheFieldIn3dRunsOnlyWhenItCan(t *testing.T) {
	receiver, ask := trackerForTest(t)
	one := receiver.Tracker
	assert.Nil(t, one.wanted(), "off at first")
	assert.Equal(t, 200, ask("127.0.0.1", "POST", "/field3d/do", `{"on": true}`).Code)
	assert.Nil(t, one.wanted(), "it is not set up")
	assert.Nil(t, os.WriteFile(filepath.Join(one.program, "ready"), []byte(wantedLibraries()), 0o644))
	assert.Nil(t, one.wanted(), "nobody knows where the cameras are")
	assert.Equal(t, 204, ask("127.0.0.1", "POST", "/api/aim", onePlace).Code)
	run := one.wanted()
	assert.NotNil(t, run)
	assert.Equal(t, "", run.drawing)

	// The program reads the places as positions/measure.py writes them.
	arguments, err := one.prepare(*run)
	assert.Nil(t, err)
	assert.Contains(t, arguments, one.gamePath("2026"))
	assert.NotContains(t, arguments, "--map")
	var said, given struct {
		Level   bool             `json:"level"`
		Cameras map[string]place `json:"cameras"`
	}
	data, err := os.ReadFile(filepath.Join(one.program, "positions.json"))
	assert.Nil(t, err)
	assert.Nil(t, json.Unmarshal(data, &said))
	assert.Nil(t, json.Unmarshal([]byte(onePlace), &given))
	assert.Equal(t, given, said)
	for _, name := range []string{"field_tracker.py", "view.py", "robot.py", "people.py", "games/2026.json"} {
		assert.FileExists(t, filepath.Join(one.program, "program", name))
	}
	assert.NoFileExists(t, filepath.Join(one.program, "program", "follow.py"), "what drives is not there")

	// It is still on after a restart.
	again := NewTracker(context.Background(), receiver, one.program, "8791")
	assert.Equal(t, run, again.wanted())
	assert.Equal(t, 200, ask("127.0.0.1", "POST", "/field3d/do", `{"on": false}`).Code)
	assert.Nil(t, one.wanted())
	assert.Equal(t, http.StatusConflict, ask("127.0.0.1", "POST", "/field3d/do", `{"recording": "../x"}`).Code)
	assert.Nil(t, one.wanted())
}

func TestTheGamesOfTheFieldIn3d(t *testing.T) {
	receiver, ask := trackerForTest(t)
	one := receiver.Tracker
	assert.Equal(t, "2026", one.status().Game)
	folder := filepath.Join(one.folder, "games")
	assert.Nil(t, os.MkdirAll(folder, 0o755))
	for _, name := range []string{"2027.json", "2026.json", "..json", "notes.txt"} {
		assert.Nil(t, os.WriteFile(filepath.Join(folder, name), []byte("{}"), 0o644))
	}
	status := one.status()
	assert.Equal(t, []string{"2026", "2027"}, status.Games)
	assert.Equal(t, "2027", status.Game, "the newest, until somebody chooses")
	assert.Equal(t, filepath.Join(folder, "2026.json"), one.gamePath("2026"), "one's own counts")
	assert.Equal(t, 200, ask("127.0.0.1", "POST", "/field3d/do", `{"game": "2026"}`).Code)
	assert.Equal(t, "2026", one.status().Game)
	assert.Equal(t, http.StatusConflict, ask("127.0.0.1", "POST", "/field3d/do", `{"game": "../2026"}`).Code)
}

func TestLastLine(t *testing.T) {
	heard := []string{}
	last := lastLine{news: func(line string) { heard = append(heard, line) }}
	for _, part := range []string{"one\r\ntw", "o\n\n", "three"} {
		_, _ = last.Write([]byte(part))
	}
	assert.Equal(t, []string{"one", "two"}, heard)
	assert.Equal(t, "three", last.text())
}
