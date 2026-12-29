// What the field app on the FMS computer reads and sets in Galaxia: driver station control, the field network
// settings its modes need, and turning logins on without locking the field app out.

package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"strconv"
	"strings"
)

// addFieldRoutes registers the field app's routes.
func (web *Web) addFieldRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/field/driver_station_control", web.driverStationControlGetHandler)
	mux.HandleFunc("POST /setup/field/driver_station_control", web.driverStationControlPostHandler)
	mux.HandleFunc("GET /setup/field/status", web.fieldStatusHandler)
	mux.HandleFunc("POST /setup/field/close", web.fieldClosePostHandler)
	mux.HandleFunc("POST /setup/field/network", web.fieldNetworkPostHandler)
	mux.HandleFunc("POST /setup/field/lock", web.fieldLockPostHandler)
	mux.HandleFunc("GET /setup/field/stations", web.fieldStationsHandler)
	mux.HandleFunc("GET /setup/field/clients", web.fieldClientsHandler)
	mux.HandleFunc("GET /setup/field/access", web.addressAccessGetHandler)
	mux.HandleFunc("PUT /setup/field/access", web.addressAccessPutHandler)
	mux.HandleFunc("GET /setup/field/team_wpa_key/{team}", web.teamWpaKeyGetHandler)
	mux.HandleFunc("PUT /setup/field/team_wpa_key/{team}", web.teamWpaKeyPutHandler)
}

// teamWpaKey is a team's WPA key, which the field app keeps the same as its robot radio's so that the robot links in
// FMS mode without reprogramming its radio.
type teamWpaKey struct {
	Team   int    `json:"team"`
	Exists bool   `json:"exists"`
	WpaKey string `json:"wpaKey"`
}

func (web *Web) teamWpaKeyGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	teamId, err := strconv.Atoi(r.PathValue("team"))
	if err != nil || teamId < 1 {
		writeJsonError(w, http.StatusBadRequest, "not a team number")
		return
	}
	team, err := web.arena.Database.GetTeamById(teamId)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	answer := teamWpaKey{Team: teamId}
	if team != nil {
		answer.Exists, answer.WpaKey = true, team.WpaKey
	}
	writeJson(w, http.StatusOK, answer)
}

// teamWpaKeyPutHandler sets a team's WPA key, adding the team (with only its number) when it is not in the team list
// and the list can still change. {"wpaKey": "..."}.
func (web *Web) teamWpaKeyPutHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	teamId, err := strconv.Atoi(r.PathValue("team"))
	if err != nil || teamId < 1 {
		writeJsonError(w, http.StatusBadRequest, "not a team number")
		return
	}
	var request struct {
		WpaKey string `json:"wpaKey"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil ||
		len(request.WpaKey) < 8 || len(request.WpaKey) > 63 {
		writeJsonError(w, http.StatusBadRequest, "send a WPA key of 8 to 63 characters")
		return
	}
	team, err := web.arena.Database.GetTeamById(teamId)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if team == nil {
		if !web.canModifyTeamList() {
			writeJsonError(w, http.StatusConflict, fmt.Sprintf("team %d is not in the team list, which is locked "+
				"once qualification matches exist", teamId))
			return
		}
		err = web.arena.Database.CreateTeam(&model.Team{Id: teamId, WpaKey: request.WpaKey})
	} else {
		team.WpaKey = request.WpaKey
		err = web.arena.Database.UpdateTeam(team)
	}
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, teamWpaKey{Team: teamId, Exists: true, WpaKey: request.WpaKey})
}

// stationHealth is one station's link to its driver station and robot, for the driver station app.
type stationHealth struct {
	Station        string  `json:"station"`
	Team           int     `json:"team"`
	DriverStation  bool    `json:"driverStation"`
	RadioLinked    bool    `json:"radioLinked"`
	RobotLinked    bool    `json:"robotLinked"`
	Battery        float64 `json:"battery"`
	TripTimeMs     int     `json:"tripTimeMs"`
	MissedPackets  int     `json:"missedPackets"`
	SignalNoise    int     `json:"signalNoise"`
	Bypassed       bool    `json:"bypassed"`
	EStop          bool    `json:"eStop"`
	AStop          bool    `json:"aStop"`
	SecondsSinceUp float64 `json:"secondsSinceRobotLink"`
}

func (web *Web) fieldStationsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	stations := []stationHealth{}
	for _, id := range []string{"R1", "R2", "R3", "B1", "B2", "B3"} {
		station := web.arena.AllianceStations[id]
		if station == nil {
			continue
		}
		health := stationHealth{Station: id, Bypassed: station.Bypass, EStop: station.EStop, AStop: station.AStop,
			// The access point knows of the robot's radio before a driver station does, and without one.
			RadioLinked: station.WifiStatus.RadioLinked, SignalNoise: station.WifiStatus.SignalNoiseRatio}
		if station.Team != nil {
			health.Team = station.Team.Id
		}
		if ds := station.DsConn; ds != nil {
			health.DriverStation = true
			health.RadioLinked, health.RobotLinked = health.RadioLinked || ds.RadioLinked, ds.RobotLinked
			health.Battery, health.TripTimeMs, health.MissedPackets = ds.BatteryVoltage, ds.DsRobotTripTimeMs,
				ds.MissedPacketCount
			health.SecondsSinceUp = ds.SecondsSinceLastRobotLink
		}
		stations = append(stations, health)
	}
	writeJson(w, http.StatusOK, stations)
}

// fieldStatus is what the field app's checks read.
type fieldStatus struct {
	DriverStationsInControl bool `json:"driverStationsInControl"`
	// Logins are needed (an admin password or a user exists), and whether there is an admin password.
	LoginsRequired   bool `json:"loginsRequired"`
	AdminPasswordSet bool `json:"adminPasswordSet"`
	// The access point is configured for every match, at this address, with a password.
	AccessPointConfigured  bool   `json:"accessPointConfigured"`
	AccessPointAddress     string `json:"accessPointAddress"`
	AccessPointPasswordSet bool   `json:"accessPointPasswordSet"`
	// The Layer 3 (Cisco) switch is configured for every match.
	SwitchManaged bool `json:"switchManaged"`
	// A match is under way, so the field app must not switch the field's mode.
	MatchRunning bool `json:"matchRunning"`
}

func (web *Web) fieldStatusHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	settings := web.arena.EventSettings
	writeJson(w, http.StatusOK, fieldStatus{
		DriverStationsInControl: settings.DriverStationsInControl,
		LoginsRequired:          web.authEnabled(),
		AdminPasswordSet:        settings.AdminPassword != "",
		AccessPointConfigured:   settings.NetworkSecurityEnabled,
		AccessPointAddress:      settings.ApAddress,
		AccessPointPasswordSet:  settings.ApPassword != "",
		SwitchManaged:           settings.SwitchManagementEnabled,
		MatchRunning:            web.arena.MatchState == field.Countdown || web.arena.MatchState == field.InMatch,
	})
}

// fieldNetworkPostHandler sets up the field network the field app's FMS mode uses: the access point configured for
// every match (it routes and gives out addresses), and the switch left alone (its VLANs are set once per mode).
// {"accessPointAddress": "10.0.100.2", "accessPointPassword": "..."}; an empty password keeps the one there is.
func (web *Web) fieldNetworkPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	var request struct {
		AccessPointAddress  string `json:"accessPointAddress"`
		AccessPointPassword string `json:"accessPointPassword"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil ||
		strings.TrimSpace(request.AccessPointAddress) == "" {
		writeJsonError(w, http.StatusBadRequest, "send the access point's address")
		return
	}
	settings := *web.arena.EventSettings
	settings.NetworkSecurityEnabled = true
	settings.ApAddress = strings.TrimSpace(request.AccessPointAddress)
	if request.AccessPointPassword != "" {
		settings.ApPassword = request.AccessPointPassword
	}
	settings.SwitchManagementEnabled = false
	if err := web.saveFieldSettings(&settings); err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	web.fieldStatusHandler(w, r)
}

// fieldLockPostHandler turns logins on without locking the field app out: it makes an admin API token for the
// field app, then sets the admin password, and answers with the token (shown this once).
// {"adminPassword": "...", "tokenName": "field app"}.
func (web *Web) fieldLockPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	var request struct {
		AdminPassword string `json:"adminPassword"`
		TokenName     string `json:"tokenName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "send the admin password")
		return
	}
	if len(request.AdminPassword) < 6 {
		writeJsonError(w, http.StatusBadRequest, "the admin password needs at least 6 characters")
		return
	}
	name := strings.TrimSpace(request.TokenName)
	if name == "" {
		name = "field app"
	}
	if web.arena.MatchState != field.PreMatch && web.arena.MatchState != field.PostMatch {
		writeJsonError(w, http.StatusConflict, "a match is running: wait for it to end")
		return
	}
	record, token, err := web.arena.Database.CreateApiToken(name, model.RoleAdmin)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	settings := *web.arena.EventSettings
	changed := settings.AdminPassword != request.AdminPassword
	settings.AdminPassword = request.AdminPassword
	if err = web.saveFieldSettings(&settings); err != nil {
		_ = web.arena.Database.DeleteApiToken(record.Id)
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	if changed {
		// As on the Settings page: a new admin password logs everyone out.
		_ = web.arena.Database.TruncateUserSessions()
	}
	web.audit(r, "accounts.admin_password", "", nil)
	web.recheckConnections()
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusOK, map[string]string{"token": token})
}

// saveFieldSettings stores changed event settings and applies them.
func (web *Web) saveFieldSettings(settings *model.EventSettings) error {
	if web.arena.MatchState != field.PreMatch && web.arena.MatchState != field.PostMatch {
		return errors.New("a match is running: wait for it to end")
	}
	if err := web.arena.Database.UpdateEventSettings(settings); err != nil {
		return err
	}
	return web.arena.LoadSettings()
}

type driverStationControl struct {
	Enabled bool `json:"enabled"`
}

func (web *Web) driverStationControlGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	writeJson(w, http.StatusOK, driverStationControl{Enabled: web.arena.EventSettings.DriverStationsInControl})
}

// driverStationControlPostHandler turns driver station control on or off: {"enabled": true}.
func (web *Web) driverStationControlPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	var request driverStationControl
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "send {\"enabled\": true} or {\"enabled\": false}")
		return
	}
	if err := web.arena.SetDriverStationsInControl(request.Enabled); err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, request)
}
