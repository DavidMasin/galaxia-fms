package main

import (
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testServer(t *testing.T) *server {
	profile := fieldctl.DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	hardware := fieldctl.NewSimulatedHardware(profile, "normal")
	return &server{controller: fieldctl.NewController(profile, hardware, true), profile: profile}
}

func request(handler http.Handler, method, path, remote, host string, headers map[string]string) int {
	r := httptest.NewRequest(method, path, strings.NewReader(`{"mode":"nope"}`))
	r.RemoteAddr, r.Host = remote, host
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Code
}

func TestSetupIsOnlyOpenHere(t *testing.T) {
	handler := testServer(t).routes()
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/profile", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/profile", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	// A page elsewhere that has a name pointed at this computer is not this computer.
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/profile", "127.0.0.1:5000", "evil.example:8770", nil))
}

func TestOtherPagesCannotSwitchTheField(t *testing.T) {
	handler := testServer(t).routes()
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/mode", "127.0.0.1:5000", "localhost:8770",
		map[string]string{"Origin": "https://evil.example"}))
	// The app's own page reaches the handler (which refuses the unknown mode).
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/mode", "127.0.0.1:5000", "localhost:8770",
		map[string]string{"Origin": "http://localhost:8770"}))
}

func TestFieldKey(t *testing.T) {
	s := testServer(t)
	s.profile.Key = "letmein"
	handler := s.routes()
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/mode", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/mode", "10.0.100.20:5000", "10.0.100.5:8770",
		map[string]string{"X-Field-Key": "letmein"}))
}
