// The robot as it says it is, and the recordings of what it did: the version 1 API of the robot page (robot_page.go) and
// the phone. Package robotdata reads the robot; nothing here can change, stop or enable it.
//
// The robot's data has nothing to do with the arena, and a recording takes a while to read. So these handlers run
// without the arena's lock and take it only to ask who is there and to write the activity log.

package web

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// robotRequest is who asks for the robot's data, as far as the handlers need it once the arena's lock is released.
type robotRequest struct {
	name string // Of the account, for marks.
	team int    // The only team the account may see, or 0 for any.
	// May change the settings and delete recordings.
	manage bool
}

// robotAnswer is the status with the lists that the live message leaves out, which are there also when they are empty.
type robotAnswer struct {
	robotdata.Status
	Console []robotdata.ConsoleLine `json:"console"`
	Limits  []robotdata.LimitStatus `json:"limits"`
	Pins    []string                `json:"pins"`
	Manage  bool                    `json:"manage"` // Whoever asks may choose the robot and delete recordings.
}

type robotHandler func(web *Web, w http.ResponseWriter, r *http.Request, who robotRequest)

// robotRoutes are the operations, and what each takes. An operation with manage changes what others go by.
var robotRoutes = []struct {
	pattern string
	handler robotHandler
	manage  bool
}{
	{"GET /api/v1/robot", (*Web).apiRobotHandler, false},
	{"GET /api/v1/robot/values", (*Web).apiRobotValuesHandler, false},
	{"GET /api/v1/robot/history", (*Web).apiRobotHistoryHandler, false},
	{"POST /api/v1/robot/marks", (*Web).apiRobotMarkHandler, false},
	{"POST /api/v1/robot/record", (*Web).apiRobotRecordHandler, false},
	{"POST /api/v1/robot/holder", (*Web).apiRobotHolderHandler, false},
	{"GET /api/v1/robot/recordings", (*Web).apiRecordingsHandler, false},
	{"GET /api/v1/robot/recordings/{id}", (*Web).apiRecordingHandler, false},
	{"PATCH /api/v1/robot/recordings/{id}", (*Web).apiRecordingPatchHandler, false},
	{"DELETE /api/v1/robot/recordings/{id}", (*Web).apiRecordingDeleteHandler, true},
	{"GET /api/v1/robot/recordings/{id}/values", (*Web).apiRecordingValuesHandler, false},
	{"GET /api/v1/robot/recordings/{id}/series", (*Web).apiRecordingSeriesHandler, false},
	{"GET /api/v1/robot/recordings/{id}/log.wpilog", (*Web).apiRecordingLogHandler, false},
	{"GET /api/v1/robot/recordings/{id}/log.csv", (*Web).apiRecordingCsvHandler, false},
	{"GET /api/v1/robot/settings", (*Web).apiRobotSettingsHandler, false},
	{"PATCH /api/v1/robot/settings", (*Web).apiRobotSettingsPatchHandler, false},
}

func (web *Web) addRobotRoutes(mux *routeMux) {
	mux.HandleFunc("GET /robot", web.robotPageHandler)
	mux.HandleFunc("GET /robot/recordings/{id}", web.robotPageHandler)
	for _, route := range robotRoutes {
		web.handleRobot(mux, route.pattern, route.handler, route.manage)
	}
	web.addRobotCheckRoutes(mux)
	web.addRobotOwnLogRoutes(mux)
}

func (web *Web) handleRobot(mux *routeMux, pattern string, handler robotHandler, manage bool) {
	mux.HandleUnlocked(pattern, func(w http.ResponseWriter, r *http.Request) {
		var who robotRequest
		if web.lockedPart(w, func(w http.ResponseWriter) bool {
			var may bool
			who, may = web.mayReadRobot(w, r)
			return may && (!manage || web.userMay(w, r, model.PermRobotCode))
		}) {
			handler(web, w, r, who)
		}
	})
}

// mayReadRobot lets a request through if it may see the robot that is read, and otherwise answers it. A team's account
// may see its own team's. The arena's lock is held.
func (web *Web) mayReadRobot(w http.ResponseWriter, r *http.Request) (robotRequest, bool) {
	if !web.userMay(w, r, model.PermRobot) {
		return robotRequest{}, false
	}
	who := web.robotReader(r)
	if who.team != 0 && who.team != web.arena.Robot.Team() {
		writeJsonError(w, http.StatusForbidden, fmt.Sprintf("the robot here is not team %d's", who.team))
		return who, false
	}
	return who, true
}

// robotReader says who a request is from, for one that has the permission. The arena's lock is held.
func (web *Web) robotReader(r *http.Request) robotRequest {
	who := robotRequest{manage: web.requestMay(r, model.PermRobotCode)}
	if identity := web.requestIdentity(r); identity != nil {
		if who.name = identity.Name; identity.user != nil {
			who.name = identity.user.DisplayName()
			if identity.user.Role == model.RoleTeam {
				// An account of a team without a number sees nobody's.
				if who.team = identity.user.Team; who.team == 0 {
					who.team = -1
				}
			}
		}
	}
	return who
}

// seesRobotLive reports whether the phone's live connection is told about the robot. The arena's lock is held.
func (web *Web) seesRobotLive(r *http.Request) bool {
	if !web.requestMay(r, model.PermRobot) {
		return false
	}
	// The robot's team can change while the connection stays, so a team's account asks instead.
	return web.robotReader(r).team == 0
}

func (web *Web) auditRobot(r *http.Request, action, detail string, err error) {
	web.arena.Do(func() { web.audit(r, action, detail, err) })
}

// writeRobotError answers with what went wrong, in the status that fits it.
func writeRobotError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, robotdata.ErrNoRecording), errors.Is(err, os.ErrNotExist):
		status, err = http.StatusNotFound, robotdata.ErrNoRecording
	case errors.Is(err, robotdata.ErrNothingRecorded), errors.Is(err, robotdata.ErrNotConnected),
		errors.Is(err, robotdata.ErrGoingOn):
		status = http.StatusConflict
	}
	writeJsonError(w, status, err.Error())
}

func (web *Web) apiRobotHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	status := web.arena.Robot.Status()
	writeJson(w, http.StatusOK, robotAnswer{
		Status: status, Console: status.Console, Limits: status.Limits, Pins: status.Pins, Manage: who.manage,
	})
}

func queryNumber(r *http.Request, name string, usual, most int) int {
	number, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || number < 1 {
		return usual
	}
	return min(number, most)
}

func (web *Web) apiRobotValuesHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	values, total := web.arena.Robot.Values(
		r.URL.Query().Get("search"), r.URL.Query()["name"], queryNumber(r, "limit", 200, 2000),
	)
	writeJson(w, http.StatusOK, map[string]any{"total": total, "values": values})
}

func (web *Web) apiRobotHistoryHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	names := r.URL.Query()["name"]
	if len(names) > 12 {
		writeJsonError(w, http.StatusBadRequest, "at most 12 values at once")
		return
	}
	now, series := web.arena.Robot.History(names, time.Duration(queryNumber(r, "seconds", 30, 60))*time.Second)
	writeJson(w, http.StatusOK, map[string]any{"now": now, "series": series})
}

func (web *Web) apiRobotMarkHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		Text string  `json:"text"`
		Ago  float64 `json:"ago"` // Seconds.
	}
	if !readApiJson(w, r, &request) {
		return
	}
	ago := time.Duration(min(max(request.Ago, 0), 3600) * float64(time.Second))
	id, at, err := web.arena.Robot.AddMark(request.Text, who.name, ago)
	web.auditRobot(r, "robot.mark", strings.TrimSpace(id+" "+request.Text), err)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"recording": id, "at": at})
}

func (web *Web) apiRobotRecordHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		On *bool `json:"on"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if request.On == nil {
		writeJsonError(w, http.StatusBadRequest, "on must be true or false")
		return
	}
	err := web.arena.Robot.Record(*request.On)
	web.auditRobot(r, "robot.record", map[bool]string{true: "on", false: "off"}[*request.On], err)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	web.apiRobotHandler(w, r, who)
}

func (web *Web) apiRobotHolderHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		Name string `json:"name"`
		Note string `json:"note"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	web.arena.Robot.SetHolder(request.Name, request.Note)
	web.auditRobot(r, "robot.holder", strings.TrimSpace(request.Name), nil)
	web.apiRobotHandler(w, r, who)
}

func (web *Web) apiRecordingsHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	query := r.URL.Query()
	list, used := web.arena.Robot.Recordings(robotdata.Query{
		Team: who.team, Before: query.Get("before"), Starred: query.Get("starred") == "1", Search: query.Get("search"),
		Run: query.Get("run"), Limit: queryNumber(r, "limit", 50, 500),
	})
	writeJson(w, http.StatusOK, map[string]any{
		"recordings": list, "usedBytes": used, "mostBytes": web.arena.Robot.Settings().MostBytes,
	})
}

// recordingFor gives the recording that a request names if its sender may see it, and otherwise answers the request.
func (web *Web) recordingFor(w http.ResponseWriter, r *http.Request, who robotRequest) (string, bool) {
	recording, err := web.arena.Robot.Recording(r.PathValue("id"))
	if err == nil && who.team != 0 && recording.Team != who.team {
		err = robotdata.ErrNoRecording
	}
	if err != nil {
		writeRobotError(w, err)
		return "", false
	}
	return recording.Id, true
}

func (web *Web) apiRecordingHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	recording, err := web.arena.Robot.Recording(id)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, recording)
}

func (web *Web) apiRecordingPatchHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var notes robotdata.Notes
	id, ok := web.recordingFor(w, r, who)
	if !ok || !readApiJson(w, r, &notes) {
		return
	}
	recording, err := web.arena.Robot.Annotate(id, notes)
	web.auditRobot(r, "robot.recording.notes", id, err)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, recording)
}

func (web *Web) apiRecordingDeleteHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	err := web.arena.Robot.Delete(id)
	web.auditRobot(r, "robot.recording.delete", id, err)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (web *Web) apiRecordingValuesHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	values, err := web.arena.Robot.Summary(id)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"values": values})
}

func (web *Web) apiRecordingSeriesHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	query := r.URL.Query()
	from, _ := strconv.ParseFloat(query.Get("from"), 64) // Without one it is the start, and
	to, _ := strconv.ParseFloat(query.Get("to"), 64)     // the end.
	series, err := web.arena.Robot.SeriesOf(id, query["name"], queryNumber(r, "points", 1000, 5000), from, to)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"series": series})
}

func (web *Web) apiRecordingLogHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	path, err := web.arena.Robot.LogPath(id)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	if _, err = os.Stat(path); err != nil {
		writeRobotError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"robot-%s.wpilog\"", id))
	http.ServeFile(w, r, path)
}

func (web *Web) apiRecordingCsvHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"robot-%s.csv\"", id))
	if err := web.arena.Robot.WriteCsv(id, r.URL.Query()["name"], w); err != nil {
		w.Header().Del("Content-Disposition")
		writeRobotError(w, err)
	}
}

func (web *Web) apiRobotSettingsHandler(w http.ResponseWriter, _ *http.Request, _ robotRequest) {
	writeJson(w, http.StatusOK, web.arena.Robot.Settings())
}

// robotSettingsChange has what is to change; what is left out stays. Pins and limits are part of the daily work, the
// rest says which robot is read and what is kept.
type robotSettingsChange struct {
	Team      *int               `json:"team"`
	Address   *string            `json:"address"`
	Record    *bool              `json:"record"`
	MostBytes *int64             `json:"mostBytes"`
	Pins      *[]string          `json:"pins"`
	Limits    *[]robotdata.Limit `json:"limits"`
}

func (web *Web) apiRobotSettingsPatchHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var change robotSettingsChange
	if !readApiJson(w, r, &change) {
		return
	}
	if !who.manage && (change.Team != nil || change.Address != nil || change.Record != nil || change.MostBytes != nil) {
		web.lockedPart(w, func(w http.ResponseWriter) bool {
			web.refuse(w, r, web.requestIdentity(r), model.PermRobotCode)
			return false
		})
		return
	}
	settings, err := web.arena.Robot.ChangeSettings(func(settings *robotdata.Settings) {
		if change.Team != nil {
			settings.Team = *change.Team
		}
		if change.Address != nil {
			settings.Address = *change.Address
		}
		if change.Record != nil {
			settings.Record = *change.Record
		}
		if change.MostBytes != nil {
			settings.MostBytes = *change.MostBytes
		}
		if change.Pins != nil {
			settings.Pins = *change.Pins
		}
		if change.Limits != nil {
			settings.Limits = *change.Limits
		}
	})
	if change.Pins == nil || change.Limits != nil {
		web.auditRobot(r, "robot.settings", "", err)
	}
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, settings)
}

// askFieldAppTeam asks the field app which team normal mode is for. A field without one, or with an older one, has none.
func askFieldAppTeam() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var access struct {
		RobotTeam int `json:"robotTeam"`
	}
	err := askFieldApp(ctx, http.MethodGet, "/api/access", nil, &access)
	return access.RobotTeam, err
}
