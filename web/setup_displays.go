// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for configuring the field displays.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"github.com/mitchellh/mapstructure"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
)

// wifiScreen is a display a TV, laptop or phone on the field Wi-Fi can open, offered with its address and a QR code.
type wifiScreen struct {
	Name   string
	Detail string
	Path   string
}

// wifiScreens are the displays offered for screens on the field Wi-Fi. The audience display is on black rather than
// the chroma-key green it has for a video overlay, since on the Wi-Fi it is usually a TV or a projector.
var wifiScreens = []wifiScreen{
	{"Audience display", "The match timer, live score and results, on black for a TV or projector.",
		"/displays/audience?background=%23000"},
	{"Any screen", "Shows its number until you choose what it shows in the table below, so a TV is set up once.",
		"/display"},
	{"Workshop", "The robot, its battery and code, and the practice clock, for the TV in the room.",
		"/displays/workshop"},
	{"Field monitor", "Each station's driver station, radio and robot.", "/displays/field_monitor"},
	{"Queueing", "The next matches, for the queue.", "/displays/queueing"},
	{"Standings", "The rankings.", "/displays/rankings"},
	{"Bracket", "The playoff bracket.", "/displays/bracket"},
	{"Phones and tablets", "Galaxia's home page: scoring and referee panels and every display.", "/"},
}

// tabletScreens are the referee and scoring panels offered for phones and tablets on the field Wi-Fi: the head
// referee's, a line referee's, and one per scoring panel of the game.
func (web *Web) tabletScreens() []wifiScreen {
	screens := []wifiScreen{
		{"Head referee", "Sees every foul and who called it, reviews the score, gives cards and commits the match.",
			"/panels/referee"},
		{"Line referee", "Calls fouls from a phone and says when it is done. Open one on each referee's phone.",
			"/panels/referee?hr=false"},
	}
	for _, panel := range web.arena.ScoringPanels() {
		screens = append(screens, wifiScreen{
			"Scoring: " + panel.Name, "The scoring panel for this position; it commits after the match.",
			"/panels/scoring/" + url.PathEscape(panel.ID),
		})
	}
	return screens
}

// fieldAddress is where a computer on the field network, the field Wi-Fi included, reaches Galaxia: the field
// address if this computer has it, as the page's own address says nothing when it was opened as localhost.
func fieldAddress(requestHost string, local []string) string {
	port := "8080"
	if _, requestPort, err := net.SplitHostPort(requestHost); err == nil && requestPort != "" {
		port = requestPort
	}
	host := deviceHostCandidates(requestHost, local)[0]
	return "http://" + net.JoinHostPort(host, port)
}

// Shows the displays configuration page.
func (web *Web) displaysGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermDisplays) {
		return
	}

	template, err := web.parseFiles("templates/setup_displays.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	var addresses []string
	web.arena.Unlocked(func() {
		addresses = localIpv4Addresses()
	})
	data := struct {
		*model.EventSettings
		DisplayTypeNames map[field.DisplayType]string
		FieldAddress     string
		Screens          []wifiScreen
		Tablets          []wifiScreen
		LoginsOn         bool
	}{
		web.arena.EventSettings, field.DisplayTypeNames, fieldAddress(r.Host, addresses), wifiScreens,
		web.tabletScreens(), web.authEnabled(),
	}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

// The websocket endpoint for the display configuration page to send control commands and receive status updates.
func (web *Web) displaysWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermDisplays) {
		return
	}

	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)

	// Subscribe the websocket to the notifiers whose messages will be passed on to the client, in a separate goroutine.
	go ws.HandleNotifiers(web.arena.DisplayConfigurationNotifier)

	// Loop, waiting for commands and responding to them, until the client closes the connection.
	for {
		messageType, data, err := ws.Read()
		if err != nil {
			if err == io.EOF {
				// Client has closed the connection; nothing to do here.
				return
			}
			log.Println(err)
			return
		}

		web.withArena(ws, func() {
			switch messageType {
			case "configureDisplay":
				var request struct {
					field.DisplayConfiguration `mapstructure:",squash"`
					RequestId                  string
				}
				err = mapstructure.Decode(data, &request)
				var revision uint64
				if err == nil {
					revision, err = web.arena.UpdateDisplay(request.DisplayConfiguration)
				}
				if request.RequestId != "" {
					result := struct {
						Id        string
						RequestId string
						Revision  uint64
						Error     string
					}{Id: request.Id, RequestId: request.RequestId, Revision: revision}
					if err != nil {
						result.Error = err.Error()
					}
					if err = ws.Write("displayConfigurationSaved", result); err != nil {
						return
					}
				} else if err != nil {
					writeWebsocketError(ws, err.Error())
				}
			case "reloadDisplay":
				displayId, ok := data.(string)
				if !ok {
					writeWebsocketError(ws, fmt.Sprintf("Failed to parse '%s' message.", messageType))
					return
				}
				web.arena.ReloadDisplaysNotifier.NotifyWithMessage(displayId)
			case "reloadAllDisplays":
				web.arena.ReloadDisplaysNotifier.Notify()
			default:
				writeWebsocketError(ws, fmt.Sprintf("Invalid message type '%s'.", messageType))
			}
		})
	}
}
