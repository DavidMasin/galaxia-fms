// The team E-stop display: a touch screen at each alliance station with buttons that let the team E-stop or A-stop
// its own robot.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

// teamEStopSessionDuration is how long a login made from a team E-stop display lasts: long enough for a full day of
// matches across browser restarts, short enough that the password is needed again each morning. Other logins are not
// affected.
const teamEStopSessionDuration = 16 * time.Hour

// teamEStopAuthorizationCheckPeriod is how often a connected display's login is checked, so that it shows a banner
// soon after the login stops being valid.
var teamEStopAuthorizationCheckPeriod = time.Second

// teamEStopAuthorization tells a team E-stop display whether its login lets it stop robots.
type teamEStopAuthorization struct {
	Authorized bool
}

// Renders the team E-stop display. A display set up for a station that does not exist, or one that is not logged in,
// still gets the page, so that it can be reconfigured remotely and shows what is wrong, but its stop commands are
// rejected.
func (web *Web) teamEStopDisplayHandler(w http.ResponseWriter, r *http.Request) {
	if !web.enforceDisplayConfiguration(w, r, map[string]string{"station": "R1"}) {
		return
	}

	template, err := web.parseFiles("templates/team_estop_display.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}

	station := r.URL.Query().Get("station")
	data := struct {
		*model.EventSettings
		Station      string
		StationValid bool
		Authorized   bool
		LoginUrl     string
	}{
		web.arena.EventSettings, station, web.isTeamStation(station), web.canTeamEStop(r, station),
		"/login?redirect=" + url.QueryEscape(r.URL.RequestURI()),
	}
	err = template.ExecuteTemplate(w, "team_estop_display.html", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

// The websocket endpoint for the team E-stop display to receive status updates and send stop commands.
func (web *Web) teamEStopDisplayWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	display, err := web.registerDisplay(r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer web.arena.MarkDisplayDisconnected(display.DisplayConfiguration.Id)

	// The station is read once, from the query the display registered with, and not from the shared display registry
	// on every message: a duplicate display id or an edit of the configuration could otherwise make this display stop
	// a different station from the one it shows. An edit reloads the display, which reconnects with its new station.
	station := r.URL.Query().Get("station")
	stationValid := web.isTeamStation(station)
	authorized := web.canTeamEStop(r, station)

	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	// This page checks the login of each command itself, and tells the display when it changes: a stop that is refused
	// must be answered and logged, and not dropped with the connection.
	web.forgetConnection(ws.NetConn())

	// The display is told whether it may stop robots before anything else, and again whenever that changes (the
	// session expires, the password changes), so that it shows a banner before anyone presses a button.
	if err = ws.Write("authorization", teamEStopAuthorization{authorized}); err != nil {
		log.Println(err)
		return
	}
	done := make(chan struct{})
	defer close(done)
	go web.watchTeamEStopAuthorization(ws, r, station, authorized, done)

	// Subscribe the websocket to the notifiers whose messages will be passed on to the client, in a separate goroutine.
	go ws.HandleNotifiers(
		display.Notifier,
		web.arena.GameNotifier,
		web.arena.ArenaStatusNotifier,
		web.arena.MatchLoadNotifier,
		web.arena.MatchTimeNotifier,
		web.arena.ReloadDisplaysNotifier,
	)

	// Loop, waiting for stop commands and carrying them out, until the client closes the connection. The station is
	// always the one this display connected with, so a display can only stop its own station.
	for {
		messageType, _, err := ws.Read()
		if err != nil {
			if err == io.EOF {
				// Client has closed the connection; nothing to do here.
				return
			}
			log.Println(err)
			return
		}

		web.withArena(ws, func() {
			var err error
			switch messageType {
			case "eStop", "aStop", "aStopRelease":
				if !stationValid {
					err = fmt.Errorf("This display is not configured for a valid alliance station ('%s').", station)
				} else if !web.canTeamEStop(r, station) {
					// Checked on every command, so that an expired session or a changed password takes effect
					// without the display reconnecting.
					err = fmt.Errorf("This display must be logged in with an account that may stop robots.")
				} else if messageType == "eStop" {
					err = web.arena.EStop(station)
				} else if messageType == "aStop" {
					err = web.arena.AStop(station)
				} else {
					err = web.arena.ReleaseAStop(station)
				}
				// Every stop command is logged, accepted or not, so that there is a trace of which display stopped a
				// team.
				result := "accepted"
				if err != nil {
					result = "rejected: " + err.Error()
				}
				log.Printf(
					"Team E-stop display %s (nickname %q, address %s, station %s) sent %s: %s",
					display.DisplayConfiguration.Id, display.DisplayConfiguration.Nickname, r.RemoteAddr, station,
					messageType, result,
				)
				web.publishTeamEStopCommand(messageType, station, display.DisplayConfiguration, r, err)
			default:
				err = fmt.Errorf("Invalid message type '%s'.", messageType)
			}
			if err != nil {
				writeWebsocketError(ws, err.Error())
			}
		})
	}
}

// The commands a team E-stop display sends, as the station.stop_command event names them.
var teamEStopCommandNames = map[string]string{"eStop": "estop", "aStop": "astop", "aStopRelease": "astop_release"}

// publishTeamEStopCommand puts a stop command from a team E-stop display on the event bus, carried out or refused, so
// that the journal keeps a record of which display and which login stopped a team: the log is not kept.
func (web *Web) publishTeamEStopCommand(
	messageType, station string, display field.DisplayConfiguration, r *http.Request, err error,
) {
	user := ""
	if who := web.requestIdentity(r); who != nil {
		user = who.Name
	}
	data := map[string]any{
		"station": station, "command": teamEStopCommandNames[messageType], "accepted": err == nil,
		"display": display.Id, "nickname": display.Nickname, "address": clientAddress(r), "user": user,
	}
	if err != nil {
		data["reason"] = err.Error()
	}
	web.arena.Bus.Publish("station.stop_command", data)
}

// watchTeamEStopAuthorization checks the display's login periodically until done is closed, and tells the display
// whenever its authorization changes from the given one. It runs on a goroutine of its own, without the arena's lock.
func (web *Web) watchTeamEStopAuthorization(
	ws *websocket.Websocket, r *http.Request, station string, authorized bool, done <-chan struct{},
) {
	ticker := time.NewTicker(teamEStopAuthorizationCheckPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			var nowAuthorized bool
			web.arena.Do(func() {
				nowAuthorized = web.canTeamEStop(r, station)
			})
			if nowAuthorized != authorized {
				authorized = nowAuthorized
				if err := ws.Write("authorization", teamEStopAuthorization{authorized}); err != nil {
					return
				}
			}
		}
	}
}

// canTeamEStop reports whether the request may stop the robot of a station: always while logins are off, as for every
// other page, and otherwise for an account that may stop robots, or a team account while its team is at the station.
func (web *Web) canTeamEStop(r *http.Request, stationId string) bool {
	who := web.requestIdentity(r)
	if web.identityMay(r, who, model.PermStop) {
		return true
	}
	if who == nil || !who.can(model.PermStopOwn) {
		return false
	}
	station := web.arena.AllianceStations[stationId]
	return station != nil && station.Team != nil && who.team() != 0 && station.Team.Id == who.team()
}

// isTeamStation reports whether the given station is one of the field's alliance stations.
func (web *Web) isTeamStation(station string) bool {
	_, ok := web.arena.AllianceStations[station]
	return ok
}
