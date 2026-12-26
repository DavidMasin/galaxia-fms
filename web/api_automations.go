// What the field does by itself, for the Field control page and the phone app: how everything stands, starting and
// ending automations, pausing them, moving parts, field checks and the signals to people around the field. Setting
// automations up is in setup_automation.go.
//
// Whoever works at the field may stop things; letting things move or start needs somebody who runs matches, a referee or
// a field technician. Nothing here is a stop button: those work without any of this (device/motion.go, field/arena.go).

package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const (
	maxAutomationApiRequestBytes = 1 << 16
	automationLogLimit           = 500
)

// automationApiRoutes lists the operations. They are apart from apiRoutes because most of them change something, so
// each handler checks the role itself.
var automationApiRoutes = []apiRoute{
	{"GET", "/api/v1/automations", func(web *Web) http.HandlerFunc { return web.apiAutomationsHandler }},
	{"GET", "/api/v1/automations/log", func(web *Web) http.HandlerFunc { return web.apiAutomationLogHandler }},
	{"POST", "/api/v1/automations/pause", func(web *Web) http.HandlerFunc { return web.apiAutomationsPauseHandler }},
	{"POST", "/api/v1/automations/resume", func(web *Web) http.HandlerFunc { return web.apiAutomationsResumeHandler }},
	{"POST", "/api/v1/automations/{id}/run", func(web *Web) http.HandlerFunc { return web.apiAutomationRunHandler }},
	{"POST", "/api/v1/automations/{id}/end", func(web *Web) http.HandlerFunc { return web.apiAutomationEndHandler }},
	{
		"POST", "/api/v1/automations/{id}/on",
		func(web *Web) http.HandlerFunc { return web.apiAutomationSwitchHandler(false) },
	},
	{
		"POST", "/api/v1/automations/{id}/off",
		func(web *Web) http.HandlerFunc { return web.apiAutomationSwitchHandler(true) },
	},
	{"POST", "/api/v1/field_control/moving/stop", func(web *Web) http.HandlerFunc { return web.apiMovingStopHandler }},
	{"POST", "/api/v1/field_control/moving/allow", func(web *Web) http.HandlerFunc { return web.apiMovingAllowHandler }},
	{"POST", "/api/v1/field_control/moving/hold", func(web *Web) http.HandlerFunc { return web.apiMovingHoldHandler }},
	{"POST", "/api/v1/field_control/outputs", func(web *Web) http.HandlerFunc { return web.apiOutputsOffHandler }},
	{"POST", "/api/v1/field_control/signal", func(web *Web) http.HandlerFunc { return web.apiFieldSignalHandler }},
	{"POST", "/api/v1/field_control/dismiss", func(web *Web) http.HandlerFunc { return web.apiNoticeDismissHandler }},
	{
		"POST", "/api/v1/field_control/checks/{id}/ignore",
		func(web *Web) http.HandlerFunc { return web.apiCheckIgnoreHandler },
	},
}

func (web *Web) addAutomationApiRoutes(mux *routeMux) {
	for _, route := range automationApiRoutes {
		handler := route.handler(web)
		if route.method == "POST" {
			handler = web.jsonOnly(handler)
		}
		mux.HandleFunc(route.method+" "+route.path, handler)
	}
}

// jsonOnly refuses a request that does not say it is JSON. A page of another site, open in a browser at the field, can
// send this computer a form but not JSON, so it cannot move anything here.
func (web *Web) jsonOnly(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			if web.userCanRead(w, r) {
				writeJsonError(w, http.StatusUnsupportedMediaType, "send application/json")
			}
			return
		}
		handler(w, r)
	}
}

// fieldControlStatus is everything the Field control page and the app show.
type fieldControlStatus struct {
	automation.Status
	MatchState string `json:"matchState"`
	Match      string `json:"match"`
	// Signals to the people around the field.
	Volunteers  bool `json:"volunteers"`
	SafeToEnter bool `json:"safeToEnter"`
}

func (web *Web) fieldControlStatus() fieldControlStatus {
	status := fieldControlStatus{
		Status: web.arena.Automation.Status(), MatchState: matchStateName(web.arena.MatchState),
		Volunteers: web.arena.FieldVolunteers, SafeToEnter: web.arena.FieldReset,
	}
	if web.arena.CurrentMatch != nil {
		status.Match = web.arena.CurrentMatch.LongName
	}
	return status
}

// Who may start things on the field and let them move, who may stop them, which is more people, and who may change what
// happens by itself.
var (
	runFieldPermissions  = []model.Permission{model.PermRunMatches, model.PermReferee, model.PermDevices}
	stopFieldPermissions = append([]model.Permission{model.PermStop, model.PermScore}, runFieldPermissions...)
)

func (web *Web) mayRunField(w http.ResponseWriter, r *http.Request) bool {
	return web.userMay(w, r, runFieldPermissions...)
}

func (web *Web) mayStopField(w http.ResponseWriter, r *http.Request) bool {
	return web.userMay(w, r, stopFieldPermissions...)
}

func (web *Web) mayManageAutomation(w http.ResponseWriter, r *http.Request) bool {
	return web.userMay(w, r, model.PermDevices)
}

// requestName is who asked, for the log.
func (web *Web) requestName(r *http.Request) string {
	if who := web.requestIdentity(r); who != nil && who.Name != "" {
		return who.Name
	}
	return "Someone"
}

// readApiRequest decodes a JSON body, which may be missing if every field is optional. It answers a bad one itself.
func readApiRequest(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAutomationApiRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil && err != io.EOF {
		writeJsonError(w, http.StatusBadRequest, "the request is not valid: "+err.Error())
		return false
	}
	return true
}

// writeDone answers a request that did something, with how everything stands now or why it was refused, and writes it to
// the activity log.
func (web *Web) writeDone(w http.ResponseWriter, r *http.Request, action, detail string, err error) {
	web.audit(r, action, detail, err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.fieldControlStatus())
}

// notAudited keeps a request that changes nothing worth telling out of the activity log.
func (web *Web) notAudited(r *http.Request) {
	if note, ok := r.Context().Value(auditNoteKey{}).(*auditNote); ok {
		note.done = true
	}
}

func (web *Web) apiAutomationsHandler(w http.ResponseWriter, r *http.Request) {
	if web.userCanRead(w, r) {
		writeJson(w, http.StatusOK, web.fieldControlStatus())
	}
}

func (web *Web) apiAutomationLogHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userCanRead(w, r) {
		return
	}
	limit := 100
	if value := r.URL.Query().Get("limit"); value != "" {
		var err error
		if limit, err = strconv.Atoi(value); err != nil || limit < 1 || limit > automationLogLimit {
			writeJsonError(w, http.StatusBadRequest, fmt.Sprintf("limit must be between 1 and %d", automationLogLimit))
			return
		}
	}
	entries := web.arena.Automation.Log(limit)
	if entries == nil {
		entries = []automation.Entry{}
	}
	writeJson(w, http.StatusOK, map[string]any{"entries": entries})
}

func (web *Web) apiAutomationsPauseHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayStopField(w, r) {
		web.writeDone(w, r, "automation.pause", "", web.arena.Automation.SetPaused(web.arena.Game, true, web.requestName(r)))
	}
}

func (web *Web) apiAutomationsResumeHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayRunField(w, r) {
		web.writeDone(w, r, "automation.resume", "", web.arena.Automation.SetPaused(web.arena.Game, false, web.requestName(r)))
	}
}

func (web *Web) apiAutomationRunHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayRunField(w, r) {
		id := r.PathValue("id")
		web.writeDone(w, r, "automation.run", id, web.arena.Automation.Run(id, web.requestName(r)))
	}
}

func (web *Web) apiAutomationEndHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayStopField(w, r) {
		id := r.PathValue("id")
		web.writeDone(w, r, "automation.end", id, web.arena.Automation.Cancel(id, web.requestName(r)))
	}
}

// apiAutomationSwitchHandler switches one automation off, or on again.
func (web *Web) apiAutomationSwitchHandler(off bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if web.mayManageAutomation(w, r) {
			id, action := r.PathValue("id"), "automation.on"
			if off {
				action = "automation.off"
			}
			web.writeDone(w, r, action, id, web.arena.Automation.SetOff(
				web.arena.Game, web.arena.Devices.Profile(), id, off,
			))
		}
	}
}

func (web *Web) apiMovingStopHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayStopField(w, r) {
		by := web.requestName(r)
		web.arena.Devices.StopMotion(by + " stopped them")
		web.arena.Automation.NotePerson(by + " stopped every moving part")
		web.writeDone(w, r, "field_control.stop_moving", "", nil)
	}
}

func (web *Web) apiMovingAllowHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayRunField(w, r) {
		err := web.arena.Devices.AllowMotion()
		if err == nil {
			web.arena.Automation.NotePerson(web.requestName(r) + " let the moving parts move again")
		}
		web.writeDone(w, r, "field_control.allow_moving", "", err)
	}
}

// Moves a part while a person holds its button: sent again every quarter of a second, and with level 0 to let go.
// The part stops by itself when the messages stop, so a phone that loses the Wi-Fi leaves nothing moving.
func (web *Web) apiMovingHoldHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Output string  `json:"output"`
		Level  float64 `json:"level"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	// Letting go is stopping, which more people may do.
	if request.Level <= 0 && !web.mayStopField(w, r) || request.Level > 0 && !web.mayRunField(w, r) {
		return
	}
	ref, err := automation.ParseRef(request.Output)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	was := slices.ContainsFunc(web.arena.Devices.MovingParts(), func(part device.MovingPartStatus) bool {
		return part.Held && part.Device == ref.Device && part.Channel == ref.Channel
	})
	err = web.arena.Devices.HoldMoving(ref, request.Level)
	if was || request.Level <= 0 {
		web.notAudited(r) // The same press goes on, or ends.
	} else {
		web.audit(r, "field_control.move", request.Output, err)
	}
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"output": request.Output, "level": request.Level})
}

func (web *Web) apiOutputsOffHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Off *bool `json:"off"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	if request.Off == nil {
		writeJsonError(w, http.StatusBadRequest, "say whether the outputs are off: true or false")
		return
	}
	if *request.Off && !web.mayStopField(w, r) || !*request.Off && !web.mayRunField(w, r) {
		return
	}
	web.arena.Devices.SetOutputsOff(*request.Off)
	text := " switched every output off"
	if !*request.Off {
		text = " let the outputs work again"
	}
	web.arena.Automation.NotePerson(web.requestName(r) + text)
	web.writeDone(w, r, "field_control.outputs", strings.TrimSpace(text), nil)
}

// Tells people around the field that volunteers may enter, that it is safe for everyone, or that it is closed again.
func (web *Web) apiFieldSignalHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Signal string `json:"signal"`
	}
	if !web.mayRunField(w, r) || !readApiRequest(w, r, &request) {
		return
	}
	web.writeDone(w, r, "field_control.signal", request.Signal, web.arena.SignalField(request.Signal))
}

func (web *Web) apiNoticeDismissHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Seq int64 `json:"seq"`
	}
	if web.mayStopField(w, r) && readApiRequest(w, r, &request) {
		web.arena.Automation.DismissNotice(request.Seq)
		web.notAudited(r)
		writeJson(w, http.StatusOK, web.fieldControlStatus())
	}
}

func (web *Web) apiCheckIgnoreHandler(w http.ResponseWriter, r *http.Request) {
	request := struct {
		Ignore bool `json:"ignore"`
	}{Ignore: true}
	if web.mayRunField(w, r) && readApiRequest(w, r, &request) {
		id := r.PathValue("id")
		err := web.arena.Automation.IgnoreCheck(id, web.requestName(r), request.Ignore)
		web.writeDone(w, r, "field_control.ignore_check", fmt.Sprintf("%s: %t", id, request.Ignore), err)
	}
}
