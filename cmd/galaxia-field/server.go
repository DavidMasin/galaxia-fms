// The field app's web server: its own page, a JSON API, and a stream of the field's state, used by the page and by
// driver station apps elsewhere on the network.

package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/DavidMasin/galaxia-fms/look"
	"github.com/DavidMasin/galaxia-fms/network"
	"github.com/DavidMasin/galaxia-fms/update"
	"go.yaml.in/yaml/v3"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui
var uiFiles embed.FS

// quit ends the app; the tests replace it.
var quit = os.Exit

var audioName = regexp.MustCompile(`^[a-z0-9_]+\.wav$`)

type server struct {
	controller *fieldctl.Controller
	profile    *fieldctl.Profile
	recipeDir  string
	mutex      sync.Mutex
	timer      fieldctl.Timer
	timerGames []fieldctl.TimerGame
	gamesOnce  sync.Once
	updater    *update.Updater
	others     update.Others // The driver station apps that ask this one.
	fmsVersion atomic.Pointer[string]
	join       joinPrograms
}

func (s *server) fms() *fieldctl.Fms {
	return fieldctl.NewFms(s.profile.FmsAccess())
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	ui, _ := fs.Sub(uiFiles, "ui")
	mux.Handle("GET /", http.FileServer(http.FS(ui)))
	mux.HandleFunc("GET /base.css", fieldctl.BaseCssHandler)
	look.Handle(mux, "/")
	mux.HandleFunc("GET /api/state", s.stateHandler)
	mux.HandleFunc("GET /api/events", s.eventsHandler)
	mux.HandleFunc("POST /api/mode", s.control(s.modeHandler))
	mux.HandleFunc("POST /api/cancel", s.control(s.cancelHandler))
	mux.HandleFunc("POST /api/confirm", s.control(s.confirmHandler))
	mux.HandleFunc("POST /api/dismiss", s.control(s.dismissHandler))
	mux.HandleFunc("GET /api/plan/{mode}", s.planHandler)
	mux.HandleFunc("GET /api/preflight/{mode}", s.control(s.preflightHandler))
	mux.HandleFunc("POST /api/fix/{mode}/{fix}", s.local(s.fixHandler))
	mux.HandleFunc("POST /api/lock", s.local(s.lockHandler))
	mux.HandleFunc("POST /api/problems/fix/{id}", s.local(s.problemFixHandler))
	mux.HandleFunc("POST /api/quit", s.local(s.quitHandler))
	mux.HandleFunc("POST /api/undo", s.control(s.undoHandler))
	mux.HandleFunc("GET /api/timer", s.timerGetHandler)
	mux.HandleFunc("POST /api/timer", s.control(s.timerPostHandler))
	mux.HandleFunc("GET /api/practice", s.practiceHandler)
	mux.HandleFunc("POST /api/practice/{command}", s.local(s.practicePressHandler))
	mux.HandleFunc("GET /audio/{name}", s.audioHandler)
	mux.HandleFunc("GET /api/profile", s.local(s.profileGetHandler))
	mux.HandleFunc("POST /api/profile", s.local(s.profilePostHandler))
	mux.HandleFunc("GET /api/backup", s.local(s.backupHandler))
	mux.HandleFunc("POST /api/restore", s.local(s.restoreHandler))
	mux.HandleFunc("POST /api/firmware/{mode}", s.local(s.firmwareHandler))
	mux.HandleFunc("POST /api/switch/identify", s.local(s.identifyHandler))
	mux.HandleFunc("GET /api/radio", s.local(s.radioSetupHandler))
	mux.HandleFunc("POST /api/radio/robot/check", s.local(s.robotRadioCheckHandler))
	mux.HandleFunc("POST /api/radio/robot/program", s.local(s.robotRadioProgramHandler))
	mux.HandleFunc("POST /api/radio/galaxia", s.local(s.radioGalaxiaHandler))
	mux.HandleFunc("POST /api/radio/field", s.local(s.radioFieldHandler))
	mux.HandleFunc("GET /api/automation", s.local(s.automationHandler))
	mux.HandleFunc("POST /api/automation/preview", s.local(s.automationPreviewHandler))
	mux.HandleFunc("POST /api/automation/add", s.local(s.automationAddHandler))
	mux.HandleFunc("POST /api/automation/remove", s.local(s.automationRemoveHandler))
	mux.HandleFunc("POST /api/ds/join", s.guard(s.dsJoinHandler))
	mux.HandleFunc("GET /api/network", s.control(s.networkHandler))
	mux.HandleFunc("GET /api/robot-link", s.local(s.robotLinkHandler))
	mux.HandleFunc("GET /api/health", s.control(s.healthHandler))
	mux.HandleFunc("POST /api/health/reset", s.local(s.healthResetHandler))
	mux.HandleFunc("PUT /api/network/port/{port}", s.local(s.networkPortHandler))
	mux.HandleFunc("PUT /api/network/device/{mac}", s.local(s.networkDeviceHandler))
	mux.HandleFunc("POST /api/network/apply", s.local(s.networkApplyHandler))
	mux.HandleFunc("POST /api/network/confirm", s.local(s.networkConfirmHandler))
	mux.HandleFunc("GET /api/internet/steps", s.local(s.internetStepsHandler))
	mux.HandleFunc("POST /api/internet/check", s.local(s.internetCheckHandler))
	mux.HandleFunc("POST /api/internet/fix/{fix}", s.local(s.internetFixHandler))
	mux.HandleFunc("POST /api/internet", s.local(s.internetHandler))
	mux.HandleFunc("GET /api/share", s.local(s.shareGetHandler))
	mux.HandleFunc("POST /api/share", s.local(s.sharePostHandler))
	mux.HandleFunc("POST /api/robot-address", s.local(s.robotAddressHandler))
	mux.HandleFunc("GET /api/robot-access", s.local(s.robotAccessHandler))
	mux.HandleFunc("POST /api/robot-access", s.local(s.robotAccessHandler))
	mux.HandleFunc("GET /api/access", s.local(s.accessHandler))
	mux.HandleFunc("POST /api/access", s.local(s.accessHandler))
	mux.HandleFunc("GET /api/access/overview", s.local(s.accessOverviewHandler))
	mux.HandleFunc("PUT /api/access/device/{mac}", s.local(s.accessDeviceHandler))
	mux.HandleFunc("PUT /api/access/robot", s.local(s.accessRobotHandler))
	mux.HandleFunc("PUT /api/access/asking/{key}", s.local(s.accessAskingHandler))
	mux.HandleFunc("GET /api/match", s.matchHandler)
	mux.HandleFunc("POST "+guard.Path, s.guardReportHandler)
	mux.HandleFunc("GET /api/computers", s.local(s.computersHandler))
	mux.HandleFunc("POST /api/computers/guard", s.local(s.computersGuardHandler))
	mux.HandleFunc("POST /api/computers/test", s.local(s.computersTestHandler))
	if s.updater != nil {
		s.updater.Register(mux, s.local)
	}
	s.registerJoining(mux)
	mux.HandleFunc("POST "+fieldctl.StationHelloPath, s.stationHelloHandler)
	mux.HandleFunc("GET /api/driver-stations", s.local(s.stationsHandler))
	mux.HandleFunc("POST /api/driver-stations", s.local(s.stationsChangeHandler))
	rules := s.addressRules(s.stationKeys(s.hear(mux)))
	return sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.URL.Path == guard.Path || r.URL.Path == join.Path) {
			// Keeping a computer out of this app must not leave it without its own list, or with an address on the robot's
			// network. Both have a key.
			mux.ServeHTTP(w, r)
			return
		}
		rules.ServeHTTP(w, r)
	}))
}

// sameOrigin refuses requests a browser makes for another site's page, so that a web page open on this computer
// cannot switch the field. The app's own page sends its own origin; the driver station app calls from its program,
// which sends none. A website whose name was made to lead to this computer (DNS rebinding) has the app's own origin, and
// is told by its name.
func sameOrigin(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if network.IsWebsiteName(r.Host) {
			writeError(w, http.StatusForbidden, "open this app by its address: "+r.Host+" is not a name of this field")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			writeError(w, http.StatusForbidden, "requests from other pages are refused")
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, http.StatusForbidden, "requests from other pages are refused")
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func isLocal(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// hear notes the version of each driver station app that asks for something.
func (s *server) hear(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.others.Heard(r, "Driver station")
		handler.ServeHTTP(w, r)
	})
}

// addressRules keeps out the computers the network map keeps out of this app, and whoever comes in from the robot's network,
// where a computer has another address than the one it is kept out by.
func (s *server) addressRules(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !isLocal(r) && s.controller.FieldAppAccess(host) == "blocked" {
			writeError(w, http.StatusForbidden, "the field has not let this computer into the field app")
			return
		}
		if at, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && !at.IP.IsLoopback() &&
			s.controller.IsRobotDoor(at.IP.String()) {
			writeError(w, http.StatusForbidden, "the field app is not open from the robot's network; use this computer's "+
				"address on the field's network")
			return
		}
		handler.ServeHTTP(w, r)
	})
}

// guard lets this computer through, a computer the network map lets control the field, and another one only with
// the field key when one is set.
func (s *server) guard(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := s.profile.Key
		host, _, _ := net.SplitHostPort(r.Host)
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		local := isLocal(r) && (host == "localhost" || host == "127.0.0.1") ||
			s.controller.FieldAppAccess(remote) == "control" || stationOf(r).In
		if !local && key != "" &&
			subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Field-Key")), []byte(key)) != 1 {
			writeError(w, http.StatusForbidden, s.letInFirst(r, "this field has a key: enter it in the driver station app"))
			return
		}
		handler(w, r)
	}
}

// control is guard for what changes the field, and for the lists of what is on its network. Without a field key it takes a sign-in: with an account that may change
// the field's mode, on that computer, unless the network map lets the computer or its driver station app was let in. Stop panels (ds/join) never need it.
func (s *server) control(handler http.HandlerFunc) http.HandlerFunc {
	return s.guard(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		// With a key, guard has asked for it.
		if s.profile.Key == "" && !(isLocal(r) && (host == "localhost" || host == "127.0.0.1")) &&
			s.controller.FieldAppAccess(remote) != "control" && !stationOf(r).In && !s.controller.Access.MayChangeField(r.Context(), remote,
			r.Header.Get("Cookie"), r.Header.Get("Authorization")) {
			writeError(w, http.StatusForbidden, s.letInFirst(r, "to change the field from this computer, sign in to Galaxia "+
				"on it with an account that may, or allow this computer on the field computer: field app, Access"))
			return
		}
		handler(w, r)
	})
}

// local keeps the setup, which holds passwords, to this computer.
func (s *server) local(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if !isLocal(r) || host != "localhost" && host != "127.0.0.1" {
			writeError(w, http.StatusForbidden, "setup is only open on the field computer")
			return
		}
		handler(w, r)
	}
}

func writeJson(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJson(w, status, map[string]string{"error": message})
}

func readJson(r *http.Request, value any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(value)
}

// quitHandler closes the app, for a start of the app on the other field (real or simulated), which offers to close
// the one running when it finds the port taken.
func (s *server) quitHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("Closing, to make way for another start of the app")
	s.controller.SaveHealth()
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		time.Sleep(200 * time.Millisecond)
		s.controller.Close()
		quit(0)
	}()
}

func (s *server) stateHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, s.controller.State())
}

// eventsHandler streams the field's state as server-sent events, each a whole state.
func (s *server) eventsHandler(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	states, cancel := s.controller.Subscribe()
	defer cancel()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	var last []byte
	for {
		select {
		case <-r.Context().Done():
			return
		case state := <-states:
			data, _ := json.Marshal(state)
			if string(data) == string(last) {
				continue
			}
			last = data
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

func (s *server) modeHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Mode string `json:"mode"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	log.Printf("Mode change to %s asked for by %s%s", request.Mode, r.RemoteAddr, s.stationName(r))
	if err := s.controller.Start(request.Mode); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, fieldctl.ErrBusy) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"started": true})
}

func (s *server) preflightHandler(w http.ResponseWriter, r *http.Request) {
	preflight, err := s.controller.Preflight(r.Context(), r.PathValue("mode"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJson(w, http.StatusOK, preflight)
}

func (s *server) fixHandler(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.Fix(r.Context(), r.PathValue("mode"), r.PathValue("fix")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

// problemFixHandler presses a problem's button on the Field tab.
func (s *server) problemFixHandler(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.FixProblem(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

// lockHandler sets Galaxia's admin password; the field app keeps the admin token Galaxia gives it.
func (s *server) lockHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Password string `json:"password"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	if err := s.controller.Lock(r.Context(), request.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	log.Printf("Galaxia's admin password was set from the field app")
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) undoHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("Undo of the last mode change asked for by %s", r.RemoteAddr)
	if err := s.controller.Undo(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"started": true})
}

func (s *server) games() []fieldctl.TimerGame {
	s.gamesOnce.Do(func() { s.timerGames = s.profile.TimerGames() })
	return s.timerGames
}

func (s *server) timerGetHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, map[string]any{"games": s.games(), "state": s.timer.State(), "now": time.Now()})
}

func (s *server) timerPostHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Action string `json:"action"`
		Game   string `json:"game"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	state, err := s.timer.Do(request.Action, request.Game, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"state": state, "now": time.Now()})
}

// audioHandler serves Galaxia's match sounds from its static/audio folder beside the app, for the practice timer.
func (s *server) audioHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !audioName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, s.profile.ProgramFile(filepath.Join("static", "audio", name)))
}

func (s *server) cancelHandler(w http.ResponseWriter, r *http.Request) {
	s.controller.Cancel()
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) confirmHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Step string `json:"step"`
	}
	_ = readJson(r, &request)
	s.controller.ConfirmManual(request.Step)
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) dismissHandler(w http.ResponseWriter, r *http.Request) {
	s.controller.DismissChange()
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

// planHandler shows what a mode change would send to the switch, before anything is sent.
func (s *server) planHandler(w http.ResponseWriter, r *http.Request) {
	mode := r.PathValue("mode")
	if s.profile.Modes[mode] == nil {
		writeError(w, http.StatusNotFound, "there is no such mode")
		return
	}
	writeJson(w, http.StatusOK, map[string]any{
		"vlans":    fieldctl.PlanVlans(s.profile, mode),
		"commands": s.controller.Hardware.Switch().Commands(mode),
		"ports":    s.profile.Switch.Ports,
		"notes":    s.controller.SwitchNotes(r.Context(), mode),
	})
}

// profileView is the profile as Setup edits it: secrets are never sent back, only whether they are set.
type profileView struct {
	// The profile with the file's own names, without its secrets.
	Profile  map[string]any  `json:"profile"`
	Secrets  map[string]bool `json:"secrets"`
	Adapters []string        `json:"adapters"`
	// Each adapter's cable, in a word or two for the list, and the one the field's cable seems to be in ("" when
	// it is not clear).
	AdapterNotes     map[string]string `json:"adapterNotes"`
	SuggestedAdapter string            `json:"suggestedAdapter"`
	Path             string            `json:"path"`
	// For each mode, the firmware file the app would flash, found by name in the firmware folder when none is
	// chosen; empty when there is none.
	Firmware map[string]string `json:"firmware"`
	// The field's cables as the profile has them, for Setup and the first-run guide.
	Wiring fieldctl.Wiring `json:"wiring"`
}

func (s *server) profileGetHandler(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	data, _ := yaml.Marshal(s.profile)
	plain := map[string]any{}
	_ = yaml.Unmarshal(data, &plain)
	delete(plain, "key")
	// The shared folder, with its passwords, is the Network tab's.
	delete(plain, "share")
	delete(plain, "robot_login")
	for _, section := range []string{"radio", "switch", "fms"} {
		if values, ok := plain[section].(map[string]any); ok {
			for _, secret := range []string{"password", "enable", "token"} {
				delete(values, secret)
			}
		}
	}
	notes, suggested := fieldctl.DescribeAdapters(s.controller.Profile, s.controller.Hardware.AdapterStates())
	writeJson(w, http.StatusOK, profileView{
		Profile: plain, AdapterNotes: notes, SuggestedAdapter: suggested,
		Secrets: map[string]bool{
			"radioPassword":  s.profile.Radio.Password != "",
			"switchPassword": s.profile.Switch.Password != "",
			"switchEnable":   s.profile.Switch.Enable != "",
			"fmsToken":       s.profile.Fms.Token != "",
			"key":            s.profile.Key != "",
		},
		Adapters: s.controller.Hardware.Adapters(),
		Path:     s.profile.Path(),
		Firmware: s.firmwareFiles(),
		Wiring:   s.profile.Wiring(),
	})
}

// firmwareFiles names, for each mode, the firmware image it would flash, relative to the profile's folder.
func (s *server) firmwareFiles() map[string]string {
	files := map[string]string{}
	for id := range s.profile.Modes {
		// Named even when its checksum is unknown: the radio check says what is missing.
		path, _, _ := s.profile.Firmware(id)
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if relative, err := filepath.Rel(s.profile.Resolve("."), path); err == nil {
			path = relative
		}
		files[id] = filepath.ToSlash(path)
	}
	return files
}

// profilePostHandler takes the whole profile as YAML-compatible JSON, plus any secrets that are to change.
func (s *server) profilePostHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Profile json.RawMessage   `json:"profile"`
		Secrets map[string]string `json:"secrets"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the setup does not read")
		return
	}
	if s.controller.Busy() {
		// The steps of the change under way were planned from the profile as it was.
		writeError(w, http.StatusConflict, "a mode change is under way: save the setup once it has finished")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	// JSON is YAML, and the YAML tags are what the profile file uses; the page sends those names.
	updated := &fieldctl.Profile{}
	if err := yaml.Unmarshal(request.Profile, updated); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated.Key, updated.Radio.Password = s.profile.Key, s.profile.Radio.Password
	updated.Switch.Password, updated.Switch.Enable = s.profile.Switch.Password, s.profile.Switch.Enable
	updated.Fms.Token = s.profile.Fms.Token
	// The network rules are the Network tab's, not the setup's.
	updated.Network = s.profile.NetworkRules()
	updated.Share = s.profile.ShareSettings()
	updated.RobotLogin = s.profile.RobotLoginSettings()
	updated.Access = s.profile.AccessSettings()
	for name, value := range request.Secrets {
		switch name {
		case "radioPassword":
			updated.Radio.Password = value
		case "switchPassword":
			updated.Switch.Password = value
		case "switchEnable":
			updated.Switch.Enable = value
		case "fmsToken":
			updated.Fms.Token = value
		case "key":
			updated.Key = value
		}
	}
	if updated.Switch.Driver == "hp1700" && s.profile.Switch.Driver != "hp1700" {
		// Choosing the 1700 moves the field network to VLAN 1, where its own address is.
		updated.UseHP1700()
	}
	if err := updated.ValidateEdit(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	// Change the profile in place, so that the controller and every handler see it.
	path := s.profile.Path()
	*s.profile = *updated
	s.profile.SetPath(path)
	s.profile.SetPrograms(programsFolder())
	if err := s.profile.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.controller.Refresh(context.Background())
	writeJson(w, http.StatusOK, map[string]bool{"saved": true})
}

// backupHandler gives Galaxia, on this computer, the app's part of a field backup, passwords included: Galaxia locks
// them or leaves them out. ?whole=true is for the copy Galaxia keeps on this computer before it restores one.
func (s *server) backupHandler(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	backup, err := s.profile.Backup(r.URL.Query().Get("whole") == "true")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusOK, backup)
}

// restoreHandler puts the app's part of a field backup in place of the setup, whose file is copied first. It changes
// nothing on the radio or the switch: the next change of mode does. ?check=true only says what would be wrong.
func (s *server) restoreHandler(w http.ResponseWriter, r *http.Request) {
	var backup fieldctl.ProfileBackup
	if err := readJson(r, &backup); err != nil {
		writeError(w, http.StatusBadRequest, "the backup does not read")
		return
	}
	if s.controller.Busy() {
		writeError(w, http.StatusConflict, "a mode change is under way: restore the backup once it has finished")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	restored, err := s.profile.FromBackup(&backup, r.URL.Query().Get("whole") == "true")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	answer := map[string]any{"fieldName": restored.FieldName, "missingFirmware": restored.MissingFirmware()}
	if r.URL.Query().Get("check") == "true" {
		writeJson(w, http.StatusOK, answer)
		return
	}
	if _, err = s.profile.SaveCopy(time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, "the setup could not be copied first: "+err.Error())
		return
	}
	// Written first, so that a disk that refuses it leaves the app as it was.
	if err = restored.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// In place, so that the controller and every handler see it.
	*s.profile = *restored
	go s.controller.Refresh(context.Background())
	writeJson(w, http.StatusOK, answer)
}

// firmwareHandler keeps an uploaded firmware image in the firmware folder and points the mode at it.
func (s *server) firmwareHandler(w http.ResponseWriter, r *http.Request) {
	modeId := r.PathValue("mode")
	if s.controller.Busy() {
		writeError(w, http.StatusConflict, "a mode change is under way: add the firmware once it has finished")
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "the firmware did not arrive")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "no firmware file")
		return
	}
	defer file.Close()
	name := filepath.Base(header.Filename)
	relative := filepath.Join("firmware", name)
	target := s.profile.Resolve(relative)
	if err = os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := os.Create(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err = io.Copy(out, file); err != nil {
		out.Close()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out.Close()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	// A mode that shares another's radio shares its firmware too: the file goes to that mode.
	mode := s.profile.Modes[s.profile.RadioOwner(modeId)]
	if mode == nil {
		writeError(w, http.StatusNotFound, "there is no such mode")
		return
	}
	mode.Radio.Firmware = filepath.ToSlash(relative)
	if checksum := strings.TrimSpace(r.FormValue("checksum")); checksum != "" {
		mode.Radio.Checksum = checksum
	}
	if err = s.profile.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err = s.profile.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.controller.Refresh(context.Background())
	writeJson(w, http.StatusOK, map[string]string{"firmware": mode.Radio.Firmware})
}

// radioSetupHandler is the Radio tab's look at where the robot's network is kept: the field radio and Galaxia.
func (s *server) radioSetupHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	writeJson(w, http.StatusOK, s.controller.RadioSetup(ctx))
}

// robotRadioRequest names the robot radio to check or program: its address (the saved one when empty) and its API
// password, which robot radios rarely have and which is not kept.
type robotRadioRequest struct {
	Address  string `json:"address"`
	Password string `json:"password"`
	// Another team's radio (a visiting robot) is programmed with its own team number and Galaxia's key for it,
	// which are not saved; zero and empty use the saved ones.
	TeamNumber int    `json:"teamNumber"`
	WpaKey6    string `json:"wpaKey6"`
}

func (s *server) robotRadio(w http.ResponseWriter, r *http.Request) (robotRadioRequest, fieldctl.RobotRadioSettings,
	bool) {
	var request robotRadioRequest
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return request, fieldctl.RobotRadioSettings{}, false
	}
	s.mutex.Lock()
	settings := s.profile.RobotRadio
	s.mutex.Unlock()
	if request.TeamNumber > 0 && request.TeamNumber != settings.TeamNumber {
		settings = fieldctl.RobotRadioSettings{TeamNumber: request.TeamNumber, Address: settings.Address}
	}
	if key := strings.TrimSpace(request.WpaKey6); key != "" && key != settings.WpaKey6 {
		settings.WpaKey6, settings.WpaKey24 = key, ""
	}
	if err := settings.Check(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return request, settings, false
	}
	request.Address = strings.TrimSpace(request.Address)
	if request.Address == "" {
		request.Address = settings.Address
	}
	if request.Address == "" {
		request.Address = fieldctl.DefaultRobotRadioAddress
	}
	return request, settings, true
}

func (s *server) robotRadioCheckHandler(w http.ResponseWriter, r *http.Request) {
	request, settings, ok := s.robotRadio(w, r)
	if !ok {
		return
	}
	writeJson(w, http.StatusOK, fieldctl.CheckRobotRadio(r.Context(), s.controller.Hardware, request.Address,
		request.Password, settings))
}

func (s *server) robotRadioProgramHandler(w http.ResponseWriter, r *http.Request) {
	request, settings, ok := s.robotRadio(w, r)
	if !ok {
		return
	}
	if s.controller.Busy() {
		writeError(w, http.StatusConflict, "a mode change is under way: program the robot radio once it has finished")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	report, err := fieldctl.ProgramRobotRadio(ctx, s.controller.Hardware, request.Address, request.Password,
		settings)
	if err != nil {
		writeJson(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "report": report})
		return
	}
	writeJson(w, http.StatusOK, report)
}

func (s *server) radioGalaxiaHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.controller.SyncGalaxiaKey(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJson(w, http.StatusOK, s.controller.RadioSetup(ctx))
}

func (s *server) radioFieldHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if err := s.controller.ApplyFieldRadio(ctx); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	go s.controller.Refresh(context.Background())
	writeJson(w, http.StatusOK, s.controller.RadioSetup(ctx))
}

func (s *server) identifyHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	identity, err := s.controller.Hardware.Switch().Identify(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if identity.Model != "" || identity.ProductCode != "" {
		s.mutex.Lock()
		s.profile.Switch.Model = strings.TrimSpace("HP " + strings.TrimPrefix(identity.Model, "HP ") + " " +
			identity.ProductCode)
		_ = s.profile.Save()
		s.mutex.Unlock()
		go s.controller.Refresh(context.Background())
	}
	writeJson(w, http.StatusOK, identity)
}

func (s *server) recipes() ([]*fieldctl.Recipe, []string) {
	recipes, problems := fieldctl.LoadRecipes(s.recipeDir)
	var messages []string
	for _, problem := range problems {
		messages = append(messages, problem.Error())
	}
	return recipes, messages
}

func (s *server) automationHandler(w http.ResponseWriter, r *http.Request) {
	recipes, problems := s.recipes()
	response := map[string]any{"recipes": recipes, "problems": problems, "folder": s.recipeDir}
	options, _, err := fieldctl.LoadAutomationOptions(r.Context(), s.fms())
	response["options"] = options
	if err != nil {
		response["fmsError"] = err.Error()
	}
	writeJson(w, http.StatusOK, response)
}

type automationRequest struct {
	Recipe  string         `json:"recipe"`
	Answers map[string]any `json:"answers"`
}

func (s *server) renderAutomation(r *http.Request) ([]*device.InputBinding, []byte, error) {
	var request automationRequest
	if err := readJson(r, &request); err != nil {
		return nil, nil, err
	}
	recipes, _ := s.recipes()
	var recipe *fieldctl.Recipe
	for _, candidate := range recipes {
		if candidate.Id == request.Recipe {
			recipe = candidate
		}
	}
	if recipe == nil {
		return nil, nil, fmt.Errorf("there is no recipe %q", request.Recipe)
	}
	_, game, err := fieldctl.LoadAutomationOptions(r.Context(), s.fms())
	if err != nil {
		return nil, nil, err
	}
	bindings, err := recipe.Render(request.Answers, game)
	if err != nil {
		return nil, nil, err
	}
	text, _ := yaml.Marshal(map[string]any{"inputs": bindings})
	return bindings, text, nil
}

func (s *server) automationPreviewHandler(w http.ResponseWriter, r *http.Request) {
	_, text, err := s.renderAutomation(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]string{"yaml": string(text)})
}

func (s *server) automationAddHandler(w http.ResponseWriter, r *http.Request) {
	bindings, _, err := s.renderAutomation(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err = s.fms().AddBindings(r.Context(), bindings); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"added": true})
}

func (s *server) automationRemoveHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Id string `json:"id"`
	}
	if err := readJson(r, &request); err != nil || request.Id == "" {
		writeError(w, http.StatusBadRequest, "which binding?")
		return
	}
	if err := s.fms().RemoveBindings(r.Context(), []string{request.Id}); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"removed": true})
}

func (s *server) dsJoinHandler(w http.ResponseWriter, r *http.Request) {
	var panel fieldctl.StopPanel
	if err := readJson(r, &panel); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	s.others.Joined(r, "Driver station", panel.DeviceId)
	if err := fieldctl.JoinStopPanel(r.Context(), s.fms(), panel); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	log.Printf("Stop panel %s bound to %s", panel.DeviceId, panel.Station)
	others, _ := fieldctl.OtherStopPanels(r.Context(), s.fms(), panel)
	writeJson(w, http.StatusOK, map[string]any{"joined": true, "sharedWith": others})
}

func (s *server) networkHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJson(w, http.StatusOK, s.controller.NetworkMap(ctx))
}

// healthHandler is the field hardware's health over the event so far, for the Health tab.
func (s *server) healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, s.controller.HealthReport())
}

// healthResetHandler starts a new event: the history so far is cleared.
func (s *server) healthResetHandler(w http.ResponseWriter, r *http.Request) {
	s.controller.ResetHealth()
	writeJson(w, http.StatusOK, s.controller.HealthReport())
}

// networkPortHandler sets one port's rule: {"network": "station", "station": "red1", "galaxia": "read-only",
// "fieldApp": "", "name": "Pit display"}. It is saved at once; the switch changes when Apply is pressed.
func (s *server) networkPortHandler(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "not a port number")
		return
	}
	var rule fieldctl.PortAccess
	if err = readJson(r, &rule); err != nil {
		writeError(w, http.StatusBadRequest, "the rule does not read")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err = s.profile.SetPortAccess(port, &rule); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.saveNetwork(w, r)
}

// networkDeviceHandler sets one device's rule by its MAC address: {"name": "...", "galaxia": "...",
// "fieldApp": "..."}.
func (s *server) networkDeviceHandler(w http.ResponseWriter, r *http.Request) {
	var rule fieldctl.Access
	if err := readJson(r, &rule); err != nil {
		writeError(w, http.StatusBadRequest, "the rule does not read")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if before := s.profile.NetworkRules().Devices[fieldctl.NormalizeMac(r.PathValue("mac"))]; before != nil {
		rule.Until = before.Until // The map does not know ends; Galaxia's page of who can reach what does.
	}
	if err := s.profile.SetDeviceAccess(r.PathValue("mac"), &rule); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.saveNetwork(w, r)
}

// accessOverviewHandler is what every device reaches, for Galaxia's Access page on this computer. With ?robot=1 the
// robot is asked for its own list too, for the next time.
func (s *server) accessOverviewHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if r.URL.Query().Get("robot") != "" {
		s.controller.LookAtRobot()
	}
	writeJson(w, http.StatusOK, s.controller.AccessOverview(ctx))
}

// accessDeviceHandler changes what one device may do, and says what changed, for Galaxia's activity log.
func (s *server) accessDeviceHandler(w http.ResponseWriter, r *http.Request) {
	var change fieldctl.AccessChange
	if err := readJson(r, &change); err != nil {
		writeError(w, http.StatusBadRequest, "the change does not read")
		return
	}
	if change.ForRobot() {
		// Without the lock: a robot that does not answer would hold up every other change.
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		overview, said, err := s.controller.ChangeRobotDevice(ctx, r.PathValue("mac"), change)
		answerAccessChange(w, overview, said, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	overview, said, err := s.controller.ChangeAccess(ctx, r.PathValue("mac"), change)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"overview": overview, "said": said})
}

// accessRobotHandler sets the robot up for its list, or switches the list on or off: {"action": "on"}.
func (s *server) accessRobotHandler(w http.ResponseWriter, r *http.Request) {
	var request fieldctl.RobotListRequest
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the change does not read")
		return
	}
	// Longer than the robot's one-minute trial of the list.
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	overview, said, err := s.controller.ChangeRobotList(ctx, request)
	answerAccessChange(w, overview, said, err)
}

func answerAccessChange(w http.ResponseWriter, overview *fieldctl.AccessOverview, said string, err error) {
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"overview": overview, "said": said})
}

func (s *server) saveNetwork(w http.ResponseWriter, r *http.Request) {
	if err := s.profile.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJson(w, http.StatusOK, s.controller.RefreshNetwork(ctx))
}

// accessAskingHandler lets the guard of another computer in, or takes it off the list.
func (s *server) accessAskingHandler(w http.ResponseWriter, r *http.Request) {
	var request struct{ LetIn bool }
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	overview, said, err := s.controller.AnswerAsking(ctx, r.PathValue("key"), request.LetIn)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"overview": overview, "said": said})
}

// guardReportHandler answers the guard of another computer (package guard), which signs what it says.
func (s *server) guardReportHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var signed guard.Signed
	if err := readJson(r, &signed); err != nil {
		writeError(w, http.StatusBadRequest, "the report does not read")
		return
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	answer, err := s.controller.Guard(signed, address)
	if errors.Is(err, fieldctl.ErrGuardReport) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJson(w, http.StatusOK, answer)
}

// computersHandler is which computers may open which, by MAC address, and how sure that is.
func (s *server) computersHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJson(w, http.StatusOK, s.controller.RefreshComputers(ctx))
}

// computersGuardHandler lets a guard in, or takes it off the list: {"action": "accept"|"remove", "key": "..."}.
func (s *server) computersGuardHandler(w http.ResponseWriter, r *http.Request) {
	var request struct{ Action, Key string }
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	change := map[string]func(string) error{"accept": s.controller.LetGuardIn, "remove": s.controller.RemoveGuard}[request.Action]
	if change == nil {
		writeError(w, http.StatusBadRequest, "the action is accept or remove")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := change(request.Key); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.computersHandler(w, r)
}

// computersTestHandler tries whether one computer can open another now, by MAC address: {"from": "...", "to": "..."}.
// No from is this computer. It can take half a minute.
func (s *server) computersTestHandler(w http.ResponseWriter, r *http.Request) {
	var request struct{ From, To string }
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	result, err := s.controller.TestComputers(ctx, fieldctl.NormalizeMac(request.From), fieldctl.NormalizeMac(request.To))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, result)
}

func (s *server) networkApplyHandler(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.ApplyNetwork("Applied from the map."); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"started": true})
}

func (s *server) networkConfirmHandler(w http.ResponseWriter, r *http.Request) {
	s.controller.ConfirmNetworkByHand()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJson(w, http.StatusOK, s.controller.RefreshNetwork(ctx))
}

// internetStepsHandler is how to set the internet up, for Setup.
func (s *server) internetStepsHandler(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	steps := fieldctl.InternetSteps(s.profile)
	s.mutex.Unlock()
	writeJson(w, http.StatusOK, map[string][]string{"steps": steps})
}

// internetCheckHandler tests the internet's setup without changing anything: the guide's lines, in order.
func (s *server) internetCheckHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, s.controller.InternetGuide(r.Context()))
}

// internetFixHandler does what a line of the internet's guide offers: the usual settings, the switch's ports, or
// turning the internet on.
func (s *server) internetFixHandler(w http.ResponseWriter, r *http.Request) {
	fix := r.PathValue("fix")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if fix != fieldctl.InternetFixDefaults {
		if err := s.controller.InternetFix(ctx, fix); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("The internet's guide: %s", fix)
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if s.controller.Busy() {
		writeError(w, http.StatusConflict, "a mode change is under way: set the internet up once it has finished")
		return
	}
	s.mutex.Lock()
	err := s.profile.UseDefaultInternet()
	if err == nil {
		err = s.profile.Save()
	}
	s.mutex.Unlock()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	log.Printf("The internet was set up the usual way from its guide")
	// The switch's two ports straight away, where the app sets the switch; the guide's next line says how it went.
	_ = s.controller.InternetFix(ctx, fieldctl.InternetFixSwitch)
	go s.controller.Refresh(context.Background())
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

// internetHandler turns the internet on or off: on this computer, and for the phones the Wi-Fi lets have it.
func (s *server) internetHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		On bool `json:"on"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.controller.SetInternet(ctx, request.On); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	log.Printf("The internet was turned %s from the field app", map[bool]string{true: "on", false: "off"}[request.On])
	writeJson(w, http.StatusOK, map[string]bool{"on": request.On})
}

// saveRobotLogin keeps what the app learned of the robot, whoever asked.
func (s *server) saveRobotLogin() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.profile.Save(); err != nil {
		log.Printf("Could not save the robot's login: %v", err)
	}
}

// robotAccessHandler reads which devices can reach the robot, and with a POST changes it first:
// {"action": "add", "name": "Davids-laptop", "mac": "..."}; see fieldctl.RobotAccessRequest.
func (s *server) robotAccessHandler(w http.ResponseWriter, r *http.Request) {
	var request fieldctl.RobotAccessRequest
	if r.Method == http.MethodPost {
		if err := readJson(r, &request); err != nil || request.Action == "" {
			writeError(w, http.StatusBadRequest, "the request does not read")
			return
		}
	}
	// Longer than the robot's one-minute trial of the list.
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	view, err := s.controller.RobotAccess(ctx, request)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if request.Action != "" {
		log.Printf("Who can reach the robot: %s %s %s", request.Action, request.Name, request.Mac)
	}
	writeJson(w, http.StatusOK, view)
}

// shareGetHandler is the shared folder's settings with its accounts' passwords, for this computer's own window.
func (s *server) shareGetHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, s.shareView())
}

func (s *server) shareView() map[string]any {
	settings := s.profile.ShareSettings()
	return map[string]any{"settings": settings, "readUser": fieldctl.ShareReadUser,
		"writeUser": fieldctl.ShareWriteUser, "defaultFolder": fieldctl.DefaultShareFolder,
		"defaultName": fieldctl.DefaultShareName}
}

// sharePostHandler shares the folder or stops sharing it: {"on": true, "folder": "C:\\Galaxia shared",
// "name": "Galaxia", "newPasswords": false}.
func (s *server) sharePostHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		fieldctl.ShareSettings
		NewPasswords bool `json:"newPasswords"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.controller.SetShare(ctx, request.ShareSettings, request.NewPasswords); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.profile.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("The shared folder was turned %s from the field app", map[bool]string{true: "on", false: "off"}[request.On])
	go s.controller.RefreshNetwork(context.Background())
	writeJson(w, http.StatusOK, s.shareView())
}
