package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestFirmwareForSharedRadioGoesToItsOwner(t *testing.T) {
	s := testServer(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "VH-109_AP_PRACTICE.img.enc")
	_, _ = part.Write([]byte("image"))
	_ = form.Close()
	r := httptest.NewRequest("POST", "/api/firmware/fms-ds", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.SetPathValue("mode", "fms-ds")
	w := httptest.NewRecorder()
	s.firmwareHandler(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "firmware/VH-109_AP_PRACTICE.img.enc", s.profile.Modes["fms"].Radio.Firmware)
	assert.Equal(t, s.profile.Modes["fms"].Radio.Firmware, s.profile.Modes["fms-ds"].Radio.Firmware)
	assert.Equal(t, "firmware/VH-109_AP_PRACTICE.img.enc", s.firmwareFiles()["fms-ds"])
}

func TestQuitIsOnlyOpenHere(t *testing.T) {
	quits := make(chan int, 1)
	quit = func(code int) { quits <- code }
	defer func() { quit = os.Exit }()
	handler := testServer(t).routes()
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/quit", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/quit", "127.0.0.1:5000", "localhost:8770",
		map[string]string{"Origin": "http://evil.example"}))
	assert.Equal(t, http.StatusOK, request(handler, "POST", "/api/quit", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, 0, <-quits)
}

func TestCloseQuestion(t *testing.T) {
	assert.Contains(t, closeQuestion(fieldctl.FieldState{}), "Close Galaxia Field?")
	running := fieldctl.FieldState{Change: &fieldctl.Change{State: "running"}}
	assert.Contains(t, closeQuestion(running), "still under way")
	done := fieldctl.FieldState{Change: &fieldctl.Change{State: "done"}}
	assert.NotContains(t, closeQuestion(done), "still under way")
}

// The steps of a change were planned from the profile as it was, so the setup is not saved under them.
func TestSetupIsNotSavedDuringAModeChange(t *testing.T) {
	s := testServer(t)
	handler := s.routes()
	// The simulated field takes several seconds over a change at its real speed.
	assert.Nil(t, s.controller.Start("fms"))
	assert.Equal(t, http.StatusConflict, request(handler, "POST", "/api/profile", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusConflict, request(handler, "POST", "/api/firmware/fms", "127.0.0.1:5000",
		"localhost:8770", nil))
	s.controller.Cancel()
}

// The simulated field keeps its own profile: saving its setup never writes the real field's galaxia-field.yaml.
func TestTheSimulatedSetupSavesToItsOwnFile(t *testing.T) {
	s := testServer(t)
	folder := t.TempDir()
	simulated := filepath.Join(folder, "galaxia-field-simulated.yaml")
	s.profile.SetPath(simulated)
	plain, err := json.Marshal(map[string]any{"profile": s.profile})
	assert.Nil(t, err)
	r := httptest.NewRequest("POST", "/api/profile", bytes.NewReader(plain))
	w := httptest.NewRecorder()
	s.profilePostHandler(w, r)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.FileExists(t, simulated)
	assert.NoFileExists(t, filepath.Join(folder, "galaxia-field.yaml"))
	assert.Equal(t, simulated, s.profile.Path())
}

func TestRadioTab(t *testing.T) {
	s := testServer(t)
	handler := s.routes()
	send := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "localhost:8770"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	// The robot's team and key are saved with the setup, and reach normal mode's access point.
	w := send("GET", "/api/profile", "")
	var view struct {
		Profile map[string]any `json:"profile"`
	}
	assert.Nil(t, json.Unmarshal(w.Body.Bytes(), &view))
	view.Profile["robot_radio"] = map[string]any{"team_number": 5987, "wpa_key_6ghz": "robotKey5987"}
	body, _ := json.Marshal(map[string]any{"profile": view.Profile})
	w = send("POST", "/api/profile", string(body))
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "robotKey5987", s.profile.RobotRadio.WpaKey6)
	assert.Equal(t, "robotKey5987", s.profile.Modes["normal"].Radio.TeamAccessPoint.WpaKey6)
	w = send("GET", "/api/profile", "")
	assert.Contains(t, w.Body.String(), `"wpa_key_6ghz":"robotKey5987"`)

	// A key the radio would refuse is not saved.
	view.Profile["robot_radio"] = map[string]any{"team_number": 5987, "wpa_key_6ghz": "bad-key!"}
	body, _ = json.Marshal(map[string]any{"profile": view.Profile})
	assert.Equal(t, http.StatusUnprocessableEntity, send("POST", "/api/profile", string(body)).Code)

	// In normal mode the field radio has the robot radio's address, and is not taken for one.
	w = send("POST", "/api/radio/robot/check", `{}`)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"kind":"access point"`)
	w = send("POST", "/api/radio/robot/program", `{}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Contains(t, w.Body.String(), "most likely the field radio")
	// A visiting team's key is checked before anything is sent.
	w = send("POST", "/api/radio/robot/program", `{"teamNumber":1690,"wpaKey6":"short"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Contains(t, w.Body.String(), "8 to 16 letters and digits")

	w = send("GET", "/api/radio", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"ssid":"5987"`)
	// Galaxia is not running in normal mode.
	assert.Equal(t, http.StatusBadGateway, send("POST", "/api/radio/galaxia", "").Code)
}

func TestRobotAccess(t *testing.T) {
	s := testServer(t)
	s.profile.RobotRadio.TeamNumber = 5987
	s.profile.RobotLogin.Password = "robotSecret"
	handler := s.routes()
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/robot-access", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "PUT", "/api/access/robot", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, request(handler, "PUT", "/api/access/robot", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/robot-access", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/robot-access", "127.0.0.1:5000", "localhost:8770", nil))

	// The robot's login is not sent to the setup page, and saving the setup keeps it.
	r := httptest.NewRequest("GET", "/api/profile", nil)
	w := httptest.NewRecorder()
	s.profileGetHandler(w, r)
	assert.NotContains(t, w.Body.String(), "robotSecret")
	plain, err := json.Marshal(map[string]any{"profile": s.profile})
	assert.Nil(t, err)
	w = httptest.NewRecorder()
	s.profilePostHandler(w, httptest.NewRequest("POST", "/api/profile", bytes.NewReader(plain)))
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "robotSecret", s.profile.RobotLogin.Password)
}

func TestChangingTheFieldFromAnotherComputerTakesASignIn(t *testing.T) {
	s := testServer(t)
	s.profile.Fms.Url = "http://127.0.0.1:1"
	handler := s.routes()
	const other = "10.0.100.20:5000"
	for _, path := range []string{"/api/mode", "/api/cancel", "/api/confirm", "/api/dismiss", "/api/undo", "/api/timer"} {
		assert.Equal(t, http.StatusForbidden, request(handler, "POST", path, other, "10.0.100.5:8770", nil), path)
		assert.Equal(t, http.StatusForbidden, request(handler, "POST", path, other, "localhost:8770", nil), path)
	}
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/mode", "127.0.0.1:5000", "localhost:8770", nil))
	for _, path := range []string{"/api/network", "/api/health", "/api/preflight/fms"} {
		assert.Equal(t, http.StatusForbidden, request(handler, "GET", path, other, "10.0.100.5:8770", nil), path)
	}
	// A stop panel joins, and every computer watches, without one.
	assert.NotEqual(t, http.StatusForbidden, request(handler, "POST", "/api/ds/join", other, "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/state", other, "10.0.100.5:8770", nil))
}

// Galaxia on this computer takes the setup for a backup and puts one back; nobody else can.
func TestBackupAndRestore(t *testing.T) {
	s := testServer(t)
	s.profile.FieldName, s.profile.Switch.Password = "Tent", "hush"
	assert.Nil(t, s.profile.Save())
	handler := s.routes()
	call := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "localhost:8770"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, path := range []string{"GET /api/backup", "POST /api/restore"} {
		method, path, _ := strings.Cut(path, " ")
		assert.Equal(t, 403, request(handler, method, path, "10.0.100.20:5000", "10.0.100.5:8770", nil))
		assert.Equal(t, 403, request(handler, method, path, "127.0.0.1:5000", "evil.example:8770", nil))
	}
	code, backup := call("GET", "/api/backup", "")
	assert.Equal(t, 200, code)

	s.profile.FieldName, s.profile.Switch.Password = "School", "other"
	assert.Nil(t, s.profile.Save())
	code, _ = call("POST", "/api/restore?check=true", backup)
	assert.Equal(t, 200, code)
	assert.Equal(t, "School", s.profile.FieldName)
	code, _ = call("POST", "/api/restore", `{"profile":"modes: {}"}`)
	assert.Equal(t, 422, code)
	assert.Equal(t, "School", s.profile.FieldName)

	code, body := call("POST", "/api/restore", backup)
	assert.Equal(t, 200, code, body)
	assert.Equal(t, "Tent", s.profile.FieldName)
	assert.Equal(t, "hush", s.profile.Switch.Password)
	copies, _ := filepath.Glob(strings.TrimSuffix(s.profile.Path(), ".yaml") + "-before-restore-*.yaml")
	if assert.Len(t, copies, 1) {
		kept, _ := os.ReadFile(copies[0])
		assert.Contains(t, string(kept), "School")
	}

	// Not under a mode change, whose steps were planned from the setup as it was.
	assert.Nil(t, s.controller.Start("fms"))
	code, _ = call("POST", "/api/restore", backup)
	assert.Equal(t, 409, code)
	s.controller.Cancel()
}

func TestGuardsMayAlwaysAsk(t *testing.T) {
	s := testServer(t)
	handler := s.routes()
	const outside = "10.0.100.20:5000"
	assert.NoError(t, s.profile.SetDeviceAccess("b8:af:67:00:00:12", &fieldctl.Access{FieldApp: "blocked"}))
	s.controller.RefreshNetwork(t.Context())
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/state", outside, "10.0.100.5:8770", nil))
	// The guard of a computer that is kept out of the app still gets its answer; this one's report does not read.
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/guard", outside, "10.0.100.5:8770", nil))
	// Who may open what, and letting a guard in, are the field computer's.
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/computers", outside, "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/computers/guard", outside, "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/computers/test", outside, "10.0.100.5:8770", nil))
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/computers", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/computers/guard", "127.0.0.1:5000", "localhost:8770", nil))
}

func TestRobotLinkIsOnlyForThisComputer(t *testing.T) {
	handler := testServer(t).routes()
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/robot-link", "127.0.0.1:5000", "localhost:8770", nil))
	assert.Equal(t, http.StatusForbidden, request(handler, "GET", "/api/robot-link", "10.0.100.20:5000", "10.0.100.5:8770", nil))
}

// A computer that is kept out by its address on the field's network has another one on the robot's.
func TestNoWayInFromTheRobotsNetwork(t *testing.T) {
	s := testServer(t)
	s.profile.RobotRadio.TeamNumber = 5987
	for at, code := range map[string]int{"10.0.100.5": http.StatusOK, "10.59.87.250": http.StatusForbidden} {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.RemoteAddr, r.Host = "10.59.87.40:5000", at+":8770"
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
			&net.TCPAddr{IP: net.ParseIP(at), Port: 8770})))
		assert.Equal(t, code, w.Code, at)
	}
}
