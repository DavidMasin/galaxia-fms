package web

import (
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestFieldClose(t *testing.T) {
	web := setupTestWeb(t)
	closed := make(chan bool, 1)
	original := closeProgram
	closeProgram = func() { closed <- true }
	t.Cleanup(func() { closeProgram = original })
	origin := ""
	ask := func(remote string) int {
		request := httptest.NewRequest("POST", "http://localhost:8080/setup/field/close", nil)
		request.RemoteAddr = remote
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		recorder := httptest.NewRecorder()
		web.newHandler().ServeHTTP(recorder, request)
		return recorder.Code
	}
	assert.Equal(t, http.StatusForbidden, ask("10.0.100.20:5000"))
	web.arena.MatchState = field.InMatch
	assert.Equal(t, http.StatusConflict, ask("127.0.0.1:5000"))
	web.arena.MatchState = field.PostMatch
	assert.Equal(t, http.StatusConflict, ask("127.0.0.1:5000"))
	web.arena.MatchState = field.PreMatch
	origin = "http://evil.example"
	assert.Equal(t, http.StatusForbidden, ask("127.0.0.1:5000"), "another site's page in this computer's browser")
	origin = ""
	assert.Equal(t, http.StatusOK, ask("127.0.0.1:5000"))
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("it did not close")
	}
}

func TestStaticFilesFromTheDataFolder(t *testing.T) {
	model.DataDir = t.TempDir()
	t.Cleanup(func() { model.DataDir = "" })
	assert.NoError(t, os.MkdirAll(model.DataPath("static", "img", "sponsors"), 0755))
	assert.NoError(t, os.WriteFile(model.DataPath("static", "img", "sponsors", "ours.png"), []byte("ours"), 0644))
	handler := http.FileServer(staticFiles())
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest("GET", "http://10.0.100.5:8080"+path, nil))
		return recorder
	}
	assert.Equal(t, "ours", get("/img/sponsors/ours.png").Body.String())
	assert.Equal(t, http.StatusOK, get("/img/game-logo.png").Code, "the program's own")
	assert.Equal(t, http.StatusNotFound, get("/img/none.png").Code)
}
