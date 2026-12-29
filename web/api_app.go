// What the phone app needs from the FMS that nobody else asks for: everything about the match over one websocket,
// Match Play's commands with an answer to each, the stop, and the team list. See docs/app.md.

package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
)

// appApiRoute is one operation of the app's part of the version 1 API, with the permissions of which it takes one.
type appApiRoute struct {
	apiRoute
	permissions []model.Permission
}

var appApiRoutes = []appApiRoute{
	{
		apiRoute{"GET", "/api/v1/app/live", func(web *Web) http.HandlerFunc { return web.appLiveHandler }},
		[]model.Permission{model.PermView},
	},
	{
		// The handler asks again, once it knows whose robot is to be stopped.
		apiRoute{"POST", "/api/v1/stop", func(web *Web) http.HandlerFunc { return web.appStopHandler }},
		[]model.Permission{model.PermStop, model.PermStopOwn},
	},
	{
		// The handler asks again, because someone who only runs the displays may not start a match.
		apiRoute{"POST", "/api/v1/match/{command}", func(web *Web) http.HandlerFunc { return web.appMatchHandler }},
		[]model.Permission{model.PermRunMatches, model.PermDisplays},
	},
	{
		apiRoute{"POST", "/api/v1/teams", func(web *Web) http.HandlerFunc { return web.appTeamCreateHandler }},
		[]model.Permission{model.PermSettings},
	},
	{
		apiRoute{"PATCH", "/api/v1/teams/{id}", func(web *Web) http.HandlerFunc { return web.appTeamUpdateHandler }},
		[]model.Permission{model.PermSettings},
	},
	{
		apiRoute{"DELETE", "/api/v1/teams/{id}", func(web *Web) http.HandlerFunc { return web.appTeamDeleteHandler }},
		[]model.Permission{model.PermSettings},
	},
	{
		apiRoute{"POST", "/api/v1/backup", func(web *Web) http.HandlerFunc { return web.appBackupHandler }},
		[]model.Permission{model.PermSettings},
	},
	{
		// People are on the pictures, so they are for the field's crew and not for everybody who may watch.
		apiRoute{
			"GET", "/api/v1/cameras/{address}/{name}/picture",
			func(web *Web) http.HandlerFunc { return web.cameraPictureHandler },
		},
		[]model.Permission{model.PermFieldMode},
	},
}

func (web *Web) addAppApiRoutes(mux *routeMux) {
	web.addPermittedRoutes(mux, appApiRoutes)
}

// addPermittedRoutes adds API routes that each take one of the permissions named with them.
func (web *Web) addPermittedRoutes(mux *routeMux, routes []appApiRoute) {
	for _, route := range routes {
		handler, permissions := route.handler(web), route.permissions
		mux.HandleFunc(route.method+" "+route.path, func(w http.ResponseWriter, r *http.Request) {
			if web.userMay(w, r, permissions...) {
				handler(w, r)
			}
		})
	}
}

// readAppRequest reads the JSON body of a request into target, answering the request itself if it cannot. A request
// without a body leaves target as it is.
func readAppRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil && !errors.Is(err, io.EOF) {
		writeJsonError(w, http.StatusBadRequest, "the request is not the JSON that was expected: "+err.Error())
		return false
	}
	return true
}

// appLiveHandler streams all there is to know about the match, in the same messages that the pages get. It only
// tells: what the app wants done, it asks for in a request, which has an answer.
func (web *Web) appLiveHandler(w http.ResponseWriter, r *http.Request) {
	// While the arena's lock is still held.
	letsIn, phone := web.mayGive(r, web.requestIdentity(r)), web.phoneOf(r)
	practice := web.practiceNotifier(r)
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		log.Printf("The app's websocket could not be opened: %v", err)
		return
	}
	defer closeWebsocket(ws)
	seesRobot := false
	web.arena.Do(func() { seesRobot = web.seesRobotLive(r) })
	if seesRobot {
		go ws.HandleNotifiers(web.arena.RobotNotifier)
	}
	go ws.HandleNotifiers(
		web.arena.GameNotifier,
		web.arena.AllianceStationDisplayModeNotifier,
		web.arena.ArenaStatusNotifier,
		web.arena.AudienceDisplayModeNotifier,
		web.arena.EventStatusNotifier,
		web.arena.MatchLoadNotifier,
		web.arena.MatchTimeNotifier,
		web.arena.PracticeQueueNotifier,
		web.arena.RealtimeScoreNotifier,
		web.arena.ScorePostedNotifier,
		web.arena.ScoringStatusNotifier,
		practice,
	)
	deviceEvents := web.arena.Bus.Subscribe([]string{"device.fault", "device.fault_cleared"}, 64)
	defer deviceEvents.Close()
	go web.sendDeviceFaults(ws, deviceEvents)
	done := make(chan struct{})
	defer close(done)
	go web.sendNotices(ws, r, done)
	if letsIn {
		go web.sendWaitingComputers(ws, done)
	}

	for {
		messageType, _, err := ws.Read()
		if err != nil {
			if err != io.EOF {
				log.Println(err)
			}
			return
		}
		if messageType == "ping" {
			web.phones.open(phone)
			// The app measures with it whether the field still hears it.
			if ws.Write("pong", nil) != nil {
				return
			}
		}
	}
}

// appMatchCommands are Match Play's commands as the API names them.
var appMatchCommands = map[string]string{
	"load": "loadMatch", "start": "startMatch", "abort": "abortMatch", "commit": "commitAndPost",
	"discard": "discardResults", "bypass": "toggleBypass", "teams": "substituteTeams", "timeout": "startTimeout",
	"timeout_text": "setTimeoutDisplay", "signal_volunteers": "signalVolunteers", "signal_reset": "signalReset",
	"clear_faults": "clearDeviceFaults", "show_result": "showResult", "audience_display": "setAudienceDisplay",
	"station_display": "setAllianceStationDisplay", "test_name": "setTestMatchName",
	"bypass_empty": "bypassEmptyStations", "same_teams": "loadSameTeams", "commit_again": "commitAndPlayAgain",
}

// appDisplayCommands are the match commands that only change what the displays show.
var appDisplayCommands = []string{"show_result", "audience_display", "station_display"}

// appMatchRequest is the body of a match command. Data is what Match Play sends with the command. OnMatch, if it is
// there, is the match that the person was looking at: the command is refused when another one is on the field by now.
type appMatchRequest struct {
	Data    any  `json:"data"`
	OnMatch *int `json:"onMatch"`
}

func (web *Web) appMatchHandler(w http.ResponseWriter, r *http.Request) {
	command, ok := appMatchCommands[r.PathValue("command")]
	if !ok {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no match command %q", r.PathValue("command")))
		return
	}
	if !slices.Contains(appDisplayCommands, r.PathValue("command")) && !web.userMay(w, r, model.PermRunMatches) {
		return
	}
	var request appMatchRequest
	if !readAppRequest(w, r, &request) {
		return
	}
	if request.OnMatch != nil && *request.OnMatch != web.arena.CurrentMatch.Id {
		writeJsonError(
			w, http.StatusConflict, fmt.Sprintf("%s is on the field now; look again", web.arena.CurrentMatch.LongName),
		)
		return
	}
	err := web.matchPlayCommand(command, request.Data)
	detail := ""
	if request.Data != nil {
		detail = fmt.Sprint(request.Data)
	}
	web.audit(r, "match."+command, detail, err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{
		"state": matchStateName(web.arena.MatchState), "matchId": web.arena.CurrentMatch.Id,
	})
}

// appStopRequest asks for a stop: of the match, or of the robot at one station. Kind is "estop", which is what an
// empty one means, "astop" for the autonomous period only, or "astop_release", which undoes one made before a match.
type appStopRequest struct {
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

// appStopHandler stops the match or a robot, and says from the arena's own state whether that is so. Stopping what is
// stopped already is no error, so that the app can send it again when it does not know whether it arrived.
func (web *Web) appStopHandler(w http.ResponseWriter, r *http.Request) {
	var request appStopRequest
	if !readAppRequest(w, r, &request) {
		return
	}
	if request.Kind == "" {
		request.Kind = "estop"
	}
	arena := web.arena
	if request.Target != "match" && !web.isTeamStation(request.Target) {
		writeJsonError(w, http.StatusBadRequest, "the target is \"match\" or a station, such as R1")
		return
	}
	if request.Kind != "estop" && (request.Target == "match" || teamEStopCommandByName(request.Kind) == "") {
		writeJsonError(w, http.StatusBadRequest, "the kind is estop, or for a station also astop or astop_release")
		return
	}
	if !web.canTeamEStop(r, request.Target) {
		web.refuse(w, r, web.requestIdentity(r), model.PermStop)
		return
	}
	running := func() bool { return arena.MatchState == field.Countdown || arena.MatchState == field.InMatch }

	var err error
	switch {
	case request.Kind == "astop":
		err = arena.AStop(request.Target)
	case request.Kind == "astop_release":
		err = arena.ReleaseAStop(request.Target)
	case !running():
		// Galaxia enables no robot outside a match.
	case request.Target == "match":
		err = arena.AbortMatch()
	default:
		err = arena.EStop(request.Target)
	}
	web.publishTeamEStopCommand(
		teamEStopCommandByName(request.Kind), request.Target,
		field.DisplayConfiguration{Id: "app", Nickname: r.UserAgent()}, r, err,
	)
	web.audit(r, "stop."+request.Kind, request.Target, err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}

	stopped := !running()
	if station := arena.AllianceStations[request.Target]; station != nil && !stopped {
		stopped = station.EStop || station.AStop
	}
	writeJson(w, http.StatusOK, map[string]any{
		"stopped": stopped && !arena.EventSettings.DriverStationsInControl,
		"state":   matchStateName(arena.MatchState),
		// Galaxia turns the driver stations away then, and its stops reach no robot.
		"driverStationsInControl": arena.EventSettings.DriverStationsInControl,
	})
}

// teamEStopCommandByName returns the command that the station.stop_command event calls by the given name.
func teamEStopCommandByName(name string) string {
	for command, commandName := range teamEStopCommandNames {
		if commandName == name {
			return command
		}
	}
	return ""
}

// appTeam is what the app may change of a team. What is left out stays as it is.
type appTeam struct {
	Id         int     `json:"id"`
	Nickname   *string `json:"nickname"`
	Name       *string `json:"name"`
	City       *string `json:"city"`
	StateProv  *string `json:"stateProv"`
	Country    *string `json:"country"`
	SchoolName *string `json:"schoolName"`
	RobotName  *string `json:"robotName"`
	RookieYear *int    `json:"rookieYear"`
}

func (change *appTeam) apply(team *model.Team) {
	for _, text := range []struct{ to, from *string }{
		{&team.Nickname, change.Nickname}, {&team.Name, change.Name}, {&team.City, change.City},
		{&team.StateProv, change.StateProv}, {&team.Country, change.Country},
		{&team.SchoolName, change.SchoolName}, {&team.RobotName, change.RobotName},
	} {
		if text.from != nil {
			*text.to = *text.from
		}
	}
	if change.RookieYear != nil {
		team.RookieYear = *change.RookieYear
	}
}

// teamListClosed answers the request and returns true once the schedule is made: its matches name the teams.
func (web *Web) teamListClosed(w http.ResponseWriter) bool {
	if web.canModifyTeamList() {
		return false
	}
	writeJsonError(
		w, http.StatusConflict, "teams cannot be added or removed once there is a qualification schedule",
	)
	return true
}

func (web *Web) appTeamCreateHandler(w http.ResponseWriter, r *http.Request) {
	var change appTeam
	if !readAppRequest(w, r, &change) || web.teamListClosed(w) {
		return
	}
	if change.Id <= 0 {
		writeJsonError(w, http.StatusBadRequest, "a team needs a number")
		return
	}
	existing, err := web.arena.Database.GetTeamById(change.Id)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing != nil {
		writeJsonError(w, http.StatusConflict, fmt.Sprintf("team %d is on the list already", change.Id))
		return
	}
	team := model.Team{Id: change.Id}
	change.apply(&team)
	if err = web.arena.Database.CreateTeam(&team); err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.audit(r, "teams.create", strconv.Itoa(team.Id), nil)
	writeJson(w, http.StatusCreated, map[string]any{"id": team.Id})
}

func (web *Web) appTeamUpdateHandler(w http.ResponseWriter, r *http.Request) {
	var change appTeam
	if !readAppRequest(w, r, &change) {
		return
	}
	team := web.appTeamOf(w, r)
	if team == nil {
		return
	}
	change.apply(team)
	if err := web.arena.Database.UpdateTeam(team); err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.audit(r, "teams.change", strconv.Itoa(team.Id), nil)
	writeJson(w, http.StatusOK, map[string]any{"id": team.Id})
}

func (web *Web) appTeamDeleteHandler(w http.ResponseWriter, r *http.Request) {
	team := web.appTeamOf(w, r)
	if team == nil || web.teamListClosed(w) {
		return
	}
	if err := web.arena.Database.DeleteTeam(team.Id); err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.audit(r, "teams.delete", strconv.Itoa(team.Id), nil)
	w.WriteHeader(http.StatusNoContent)
}

// appTeamOf returns the team that the request's address names, or answers the request itself and returns nil.
func (web *Web) appTeamOf(w http.ResponseWriter, r *http.Request) *model.Team {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "a team is named by its number")
		return nil
	}
	team, err := web.arena.Database.GetTeamById(id)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	if team == nil {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no team %d", id))
		return nil
	}
	return team
}

// appBackupHandler saves a copy of the database beside it and says where. The copy, which holds the accounts and the
// field's passwords, is not sent: it stays on the field's computer.
func (web *Web) appBackupHandler(w http.ResponseWriter, r *http.Request) {
	database, eventName := web.arena.Database, web.arena.EventSettings.Name
	var path string
	var err error
	web.arena.Unlocked(func() {
		path, err = database.Backup(eventName, "by_hand")
	})
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, "the copy could not be saved: "+err.Error())
		return
	}
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	web.audit(r, "database.backup", filepath.Base(path), nil)
	writeJson(w, http.StatusOK, map[string]string{"path": path})
}
