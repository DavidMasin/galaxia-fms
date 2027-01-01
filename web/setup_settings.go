// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for configuring the event settings.

package web

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/partner"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const settingsLockedMessage = "Settings cannot be changed while a match is in progress or is uncommitted."

// settingsGame is one game definition as the settings page offers it for selection.
type settingsGame struct {
	Id          string
	Name        string
	Description string
	Selected    bool
	Selectable  bool
	Problem     string // Why the game cannot be selected, if it cannot.
	Countdown   string // What the game counts before a match starts, in words.
	Params      []settingsGameParam
}

// settingsGameParam is one parameter of a game that the event can override.
type settingsGameParam struct {
	Id      string
	Name    string
	Type    string
	Default string
	Value   string // The event's override, or empty to use the default.
	Min     string
	Max     string
}

// Shows the event settings editing page.
func (web *Web) settingsGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	web.renderSettings(w, r, "")
}

// Saves the event settings.
func (web *Web) settingsPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	activeSettingsTab := settingsTabFromRequest(r)
	// The form is read into a copy, so that a save refused part way through (a value out of range, say) leaves the
	// settings the arena is using as they were. The arena takes the saved settings from the database at the end.
	settingsCopy := *web.arena.EventSettings
	eventSettings := &settingsCopy

	// Validate the game selection before anything is changed, so that a selection that cannot be played is refused
	// as a whole.
	gameId, gameParams, err := web.readGameSelection(r)
	if err != nil {
		web.renderSettingsWithStatus(w, r, err.Error(), activeSettingsTab, http.StatusOK)
		return
	}
	gameSelectionChanged := gameId != eventSettings.GameId || !maps.Equal(gameParams, eventSettings.GameParams)

	if !settingsSaveAllowed(web.arena.MatchState) {
		// The game selection is the one thing that can be saved with a match on the field, because the arena does
		// not take it into use until that match is over. Everything else would reconfigure the field right now.
		message := settingsLockedMessage
		if gameSelectionChanged {
			liveSettings := *web.arena.EventSettings
			liveSettings.GameId, liveSettings.GameParams = gameId, gameParams
			if err = web.arena.Database.UpdateEventSettings(&liveSettings); err != nil {
				handleWebErr(w, err)
				return
			}
			// Shown as the selection from now on; the arena takes it into use once the match is over.
			web.arena.EventSettings.GameId, web.arena.EventSettings.GameParams = gameId, gameParams
			web.gameChangePending.Store(true)
			message = "The game selection was saved and will be used once the match on the field is over. No other " +
				"setting was changed: " + strings.ToLower(settingsLockedMessage[:1]) + settingsLockedMessage[1:]
		}
		web.renderSettingsWithStatus(w, r, message, activeSettingsTab, http.StatusOK)
		return
	}
	eventSettings.GameId, eventSettings.GameParams = gameId, gameParams

	previousEventName := eventSettings.Name
	eventSettings.Name = r.PostFormValue("name")
	if len(eventSettings.Name) < 1 && eventSettings.Name != previousEventName {
		eventSettings.Name = previousEventName
	}
	previousAdminPassword := eventSettings.AdminPassword
	// The admin password makes whoever has it an admin, so only who may manage accounts can see or change it.
	adminPassword := previousAdminPassword
	if web.mayManageAccounts(r) {
		adminPassword = r.PostFormValue("adminPassword")
	} else if given := r.PostFormValue("adminPassword"); given != "" && given != previousAdminPassword {
		web.renderSettingsWithStatus(
			w, r, "The admin password can only be set by an admin's account, or on the field's own computer at "+
				"http://localhost:8080.", activeSettingsTab, http.StatusOK,
		)
		return
	}

	// The device broker's ports. A port of 0 turns that listener off, so a form without the fields keeps them as they
	// are rather than turning the broker off. They are checked here, before the settings start to change.
	mqttPorts := [2]int{eventSettings.DeviceMqttPort, eventSettings.DeviceMqttWsPort}
	for i, field := range [2]string{"deviceMqttPort", "deviceMqttWsPort"} {
		if !r.PostForm.Has(field) {
			continue
		}
		value, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue(field)))
		if err != nil || value < 0 || value > 65535 {
			web.renderSettingsWithStatus(
				w, r, "Device MQTT ports must be numbers from 0 (off) to 65535.", activeSettingsTab, http.StatusOK,
			)
			return
		}
		mqttPorts[i] = value
	}
	// The countdown, likewise left alone by a form without the field.
	countdownMode := eventSettings.CountdownMode
	if r.PostForm.Has("countdownMode") {
		countdownMode = r.PostFormValue("countdownMode")
		if countdownMode != model.CountdownGame && countdownMode != model.CountdownQuick &&
			countdownMode != model.CountdownOff {
			web.renderSettingsWithStatus(
				w, r, "The countdown is played as the game says, quick, or not at all.", activeSettingsTab,
				http.StatusOK,
			)
			return
		}
	}
	// The pre-match check, likewise left alone by a form without it.
	preMatchMinBatteryVolts := eventSettings.PreMatchMinBatteryVolts
	preMatchApFirmware := eventSettings.PreMatchApFirmware
	preMatchCheckRequired := eventSettings.PreMatchCheckRequired
	if r.PostForm.Has("preMatchMinBatteryVolts") {
		raw := strings.TrimSpace(r.PostFormValue("preMatchMinBatteryVolts"))
		preMatchMinBatteryVolts = 0
		if raw != "" {
			value, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(value) || value < 0 || value > 20 {
				web.renderSettingsWithStatus(
					w, r, "The pre-match battery voltage must be a number of volts from 0 (not checked) to 20.",
					activeSettingsTab, http.StatusOK,
				)
				return
			}
			preMatchMinBatteryVolts = value
		}
		preMatchApFirmware = strings.TrimSpace(r.PostFormValue("preMatchApFirmware"))
		preMatchCheckRequired = r.PostFormValue("preMatchCheckRequired") == "on"
	}
	if mqttPorts[0] != 0 && mqttPorts[0] == mqttPorts[1] {
		web.renderSettingsWithStatus(
			w, r, "The device MQTT port and the MQTT over WebSocket port must differ.", activeSettingsTab,
			http.StatusOK,
		)
		return
	}
	// Without an admin password, an admin user must remain, or nobody could log in to change anything again.
	if adminPassword == "" && previousAdminPassword != "" {
		users, err := web.arena.Database.GetAllUsers()
		if err != nil {
			handleWebErr(w, err)
			return
		}
		if err = checkAdminRemains("", users); err != nil {
			web.renderSettingsWithStatus(
				w, r, "The admin password cannot be cleared: "+err.Error()+".", activeSettingsTab, http.StatusOK,
			)
			return
		}
	}
	// The field profile: the physical setup whose device bindings and lighting apply. A new name makes a new, empty
	// profile, which is created only once every other setting has been checked.
	fieldProfile := eventSettings.FieldProfile
	if r.PostForm.Has("fieldProfile") {
		fieldProfile = strings.TrimSpace(r.PostFormValue("fieldProfile"))
		if fieldProfile == "" {
			web.renderSettingsWithStatus(w, r, "The field profile needs a name.", activeSettingsTab, http.StatusOK)
			return
		}
	}

	// The per-team bandwidth limit: whether it is on, and how many megabits per second, which is kept while it is off.
	// A form without the limit leaves both as they are.
	teamBandwidthLimitEnabled := eventSettings.TeamBandwidthLimitEnabled
	teamBandwidthLimit := eventSettings.TeamBandwidthLimitMbps
	if r.PostForm.Has("teamBandwidthLimitMbps") {
		teamBandwidthLimitEnabled = r.PostFormValue("teamBandwidthLimitEnabled") == "on"
		if value := strings.TrimSpace(r.PostFormValue("teamBandwidthLimitMbps")); value != "" {
			limit, err := strconv.ParseFloat(value, 64)
			if err != nil || !(limit > 0 && limit <= 1000) {
				web.renderSettingsWithStatus(
					w, r, "The team bandwidth limit must be a number of Mbps above 0 and up to 1000.",
					activeSettingsTab, http.StatusOK,
				)
				return
			}
			teamBandwidthLimit = limit
		}
		if teamBandwidthLimitEnabled && teamBandwidthLimit <= 0 {
			teamBandwidthLimit = model.DefaultTeamBandwidthLimitMbps
		}
	}

	var playoffType model.PlayoffType
	numAlliances := 0
	playoffTypeValue := r.PostFormValue("playoffType")
	playoffTypeProvided := playoffTypeValue != ""
	if playoffTypeValue == "" && eventSettings.PlayoffType == model.SingleEliminationPlayoff {
		playoffTypeValue = "SingleEliminationPlayoff"
	}
	if playoffTypeValue == "SingleEliminationPlayoff" || playoffTypeValue == "single" {
		playoffType = model.SingleEliminationPlayoff
		if r.PostFormValue("numPlayoffAlliances") == "" {
			if playoffTypeProvided {
				numAlliances = 0
			} else {
				numAlliances = eventSettings.NumPlayoffAlliances
			}
		} else {
			numAlliances, _ = strconv.Atoi(r.PostFormValue("numPlayoffAlliances"))
		}
		if numAlliances < 2 || numAlliances > 16 {
			web.renderSettingsWithStatus(w, r, "Number of alliances must be between 2 and 16.", activeSettingsTab, http.StatusOK)
			return
		}
	} else {
		playoffType = model.DoubleEliminationPlayoff
		if r.PostFormValue("numPlayoffAlliances") == "" {
			if eventSettings.PlayoffType == model.DoubleEliminationPlayoff {
				numAlliances = eventSettings.NumPlayoffAlliances
			} else {
				numAlliances = 8
			}
		} else {
			numAlliances, _ = strconv.Atoi(r.PostFormValue("numPlayoffAlliances"))
		}
		if numAlliances != 4 && numAlliances != 8 {
			web.renderSettingsWithStatus(
				w, r, "Number of alliances for double elimination must be 4 or 8.", activeSettingsTab, http.StatusOK,
			)
			return
		}
	}
	if eventSettings.PlayoffType != playoffType || eventSettings.NumPlayoffAlliances != numAlliances {
		alliances, err := web.arena.Database.GetAllAlliances()
		if err != nil {
			handleWebErr(w, err)
			return
		}
		if len(alliances) > 0 {
			web.renderSettingsWithStatus(
				w, r, "Cannot change playoff type or size after alliance selection has been finalized.", activeSettingsTab,
				http.StatusOK,
			)
			return
		}
	}
	eventSettings.PlayoffType = playoffType

	eventSettings.NumPlayoffAlliances = numAlliances
	eventSettings.SelectionRound2Order = r.PostFormValue("selectionRound2Order")
	eventSettings.SelectionRound3Order = r.PostFormValue("selectionRound3Order")
	eventSettings.SelectionShowUnpickedTeams = r.PostFormValue("selectionShowUnpickedTeams") == "on"
	eventSettings.TbaDownloadEnabled = r.PostFormValue("tbaDownloadEnabled") == "on"
	eventSettings.TbaPublishingEnabled = r.PostFormValue("tbaPublishingEnabled") == "on"
	eventSettings.TbaEventCode = r.PostFormValue("tbaEventCode")
	eventSettings.TbaSecretId = r.PostFormValue("tbaSecretId")
	eventSettings.TbaSecret = r.PostFormValue("tbaSecret")
	eventSettings.AutoAudienceDisplayEnabled = r.PostFormValue("autoAudienceDisplayEnabled") == "on"
	eventSettings.NexusEnabled = r.PostFormValue("nexusEnabled") == "on"
	eventSettings.NexusAutoQueueEnabled = r.PostFormValue("nexusAutoQueueEnabled") == "on"
	eventSettings.NexusAutoQueueKey = r.PostFormValue("nexusAutoQueueKey")
	eventSettings.NetworkSecurityEnabled = r.PostFormValue("networkSecurityEnabled") == "on"
	eventSettings.SwitchManagementEnabled = r.PostFormValue("switchManagementEnabled") == "on"
	eventSettings.ApKeepTeams = r.PostFormValue("apKeepTeams") == "on"
	eventSettings.ApAddress = r.PostFormValue("apAddress")
	eventSettings.ApPassword = r.PostFormValue("apPassword")
	eventSettings.ApChannel, _ = strconv.Atoi(r.PostFormValue("apChannel"))
	eventSettings.TeamBandwidthLimitEnabled = teamBandwidthLimitEnabled
	eventSettings.TeamBandwidthLimitMbps = teamBandwidthLimit
	eventSettings.SwitchAddress = r.PostFormValue("switchAddress")
	eventSettings.SwitchPassword = r.PostFormValue("switchPassword")
	eventSettings.SCCManagementEnabled = r.PostFormValue("sccManagementEnabled") == "on"
	eventSettings.RedSCCAddress = r.PostFormValue("redSCCAddress")
	eventSettings.BlueSCCAddress = r.PostFormValue("blueSCCAddress")
	eventSettings.SCCUsername = r.PostFormValue("sccUsername")
	eventSettings.SCCPassword = r.PostFormValue("sccPassword")
	eventSettings.SCCUpCommands = r.PostFormValue("sccUpCommands")
	eventSettings.SCCDownCommands = r.PostFormValue("sccDownCommands")
	eventSettings.PlcAddress = r.PostFormValue("plcAddress")
	eventSettings.DeviceMqttPort, eventSettings.DeviceMqttWsPort = mqttPorts[0], mqttPorts[1]
	eventSettings.CountdownMode = countdownMode
	eventSettings.PreMatchMinBatteryVolts = preMatchMinBatteryVolts
	eventSettings.PreMatchApFirmware = preMatchApFirmware
	eventSettings.PreMatchCheckRequired = preMatchCheckRequired
	// A team sign is at 10.0.100.<id>; an empty box means there is none. A value that is not an address is refused
	// rather than quietly taken as no sign.
	for _, sign := range []struct {
		field string
		label string
		id    *int
	}{
		{"teamSignRed1Id", "Red 1", &eventSettings.TeamSignRed1Id},
		{"teamSignRed2Id", "Red 2", &eventSettings.TeamSignRed2Id},
		{"teamSignRed3Id", "Red 3", &eventSettings.TeamSignRed3Id},
		{"teamSignRedTimerId", "Red timer", &eventSettings.TeamSignRedTimerId},
		{"teamSignBlue1Id", "Blue 1", &eventSettings.TeamSignBlue1Id},
		{"teamSignBlue2Id", "Blue 2", &eventSettings.TeamSignBlue2Id},
		{"teamSignBlue3Id", "Blue 3", &eventSettings.TeamSignBlue3Id},
		{"teamSignBlueTimerId", "Blue timer", &eventSettings.TeamSignBlueTimerId},
	} {
		value := strings.TrimSpace(r.PostFormValue(sign.field))
		if value == "" {
			*sign.id = 0
			continue
		}
		id, err := strconv.Atoi(value)
		if err != nil || id < 1 || id > 254 {
			web.renderSettingsWithStatus(
				w, r, fmt.Sprintf("The %s team sign's ID must be a number from 1 to 254 (its address is 10.0.100.<ID>); %q "+
					"is not one.", sign.label, value), activeSettingsTab, http.StatusOK,
			)
			return
		}
		*sign.id = id
	}
	if fieldProfile != eventSettings.FieldProfile {
		profile, err := web.arena.Database.GetFieldProfileByName(fieldProfile)
		if err != nil {
			handleWebErr(w, err)
			return
		}
		if profile == nil {
			if err = web.arena.Database.CreateFieldProfile(&model.FieldProfile{Name: fieldProfile}); err != nil {
				web.renderSettingsWithStatus(w, r, err.Error(), activeSettingsTab, http.StatusOK)
				return
			}
		}
		eventSettings.FieldProfile = fieldProfile
	}
	eventSettings.AdminPassword = adminPassword
	eventSettings.UseLiteUdpPort = r.PostFormValue("useLiteUdpPort") == "on"
	eventSettings.DriverStationsInControl = r.PostFormValue("driverStationsInControl") == "on"
	eventSettings.StartGateEnabled = r.PostFormValue("startGateEnabled") == "on"
	eventSettings.BlackmagicAddresses = r.PostFormValue("blackmagicAddresses")
	eventSettings.CompanionAddress = r.PostFormValue("companionAddress")
	eventSettings.CompanionPort, _ = strconv.Atoi(r.PostFormValue("companionPort"))
	eventSettings.CompanionMatchPreviewPage, _ = strconv.Atoi(r.PostFormValue("companionMatchPreviewPage"))
	eventSettings.CompanionMatchPreviewRow, _ = strconv.Atoi(r.PostFormValue("companionMatchPreviewRow"))
	eventSettings.CompanionMatchPreviewColumn, _ = strconv.Atoi(r.PostFormValue("companionMatchPreviewColumn"))
	eventSettings.CompanionSetAudiencePage, _ = strconv.Atoi(r.PostFormValue("companionSetAudiencePage"))
	eventSettings.CompanionSetAudienceRow, _ = strconv.Atoi(r.PostFormValue("companionSetAudienceRow"))
	eventSettings.CompanionSetAudienceColumn, _ = strconv.Atoi(r.PostFormValue("companionSetAudienceColumn"))
	eventSettings.CompanionMatchStartPage, _ = strconv.Atoi(r.PostFormValue("companionMatchStartPage"))
	eventSettings.CompanionMatchStartRow, _ = strconv.Atoi(r.PostFormValue("companionMatchStartRow"))
	eventSettings.CompanionMatchStartColumn, _ = strconv.Atoi(r.PostFormValue("companionMatchStartColumn"))
	eventSettings.CompanionTeleopStartPage, _ = strconv.Atoi(r.PostFormValue("companionTeleopStartPage"))
	eventSettings.CompanionTeleopStartRow, _ = strconv.Atoi(r.PostFormValue("companionTeleopStartRow"))
	eventSettings.CompanionTeleopStartColumn, _ = strconv.Atoi(r.PostFormValue("companionTeleopStartColumn"))
	eventSettings.CompanionEndgameStartPage, _ = strconv.Atoi(r.PostFormValue("companionEndgameStartPage"))
	eventSettings.CompanionEndgameStartRow, _ = strconv.Atoi(r.PostFormValue("companionEndgameStartRow"))
	eventSettings.CompanionEndgameStartColumn, _ = strconv.Atoi(r.PostFormValue("companionEndgameStartColumn"))
	eventSettings.CompanionMatchEndPage, _ = strconv.Atoi(r.PostFormValue("companionMatchEndPage"))
	eventSettings.CompanionMatchEndRow, _ = strconv.Atoi(r.PostFormValue("companionMatchEndRow"))
	eventSettings.CompanionMatchEndColumn, _ = strconv.Atoi(r.PostFormValue("companionMatchEndColumn"))
	eventSettings.CompanionPostResultPage, _ = strconv.Atoi(r.PostFormValue("companionPostResultPage"))
	eventSettings.CompanionPostResultRow, _ = strconv.Atoi(r.PostFormValue("companionPostResultRow"))
	eventSettings.CompanionPostResultColumn, _ = strconv.Atoi(r.PostFormValue("companionPostResultColumn"))
	eventSettings.CompanionAllianceSelectionPage, _ = strconv.Atoi(r.PostFormValue("companionAllianceSelectionPage"))
	eventSettings.CompanionAllianceSelectionRow, _ = strconv.Atoi(r.PostFormValue("companionAllianceSelectionRow"))
	eventSettings.CompanionAllianceSelectionColumn, _ = strconv.Atoi(r.PostFormValue("companionAllianceSelectionColumn"))
	eventSettings.CompanionMatchAbortPage, _ = strconv.Atoi(r.PostFormValue("companionMatchAbortPage"))
	eventSettings.CompanionMatchAbortRow, _ = strconv.Atoi(r.PostFormValue("companionMatchAbortRow"))
	eventSettings.CompanionMatchAbortColumn, _ = strconv.Atoi(r.PostFormValue("companionMatchAbortColumn"))

	err = web.arena.Database.UpdateEventSettings(eventSettings)
	if err != nil {
		handleWebErr(w, err)
		return
	}

	// Refresh the arena in case any of the settings changed. If the selected game turns out not to be usable, the
	// arena has applied every other setting and kept the game it had; that is reported, not treated as a failure.
	web.gameChangePending.Store(false)
	loadErr := web.arena.LoadSettings()

	if eventSettings.AdminPassword != previousAdminPassword {
		// Delete any existing user sessions to force a logout.
		if err := web.arena.Database.TruncateUserSessions(); err != nil {
			handleWebErr(w, err)
			return
		}
		web.recheckConnections()
	}

	if loadErr != nil {
		web.renderSettingsWithStatus(w, r, "Settings saved, but: "+loadErr.Error(), activeSettingsTab, http.StatusOK)
		return
	}
	http.Redirect(w, r, "/setup/settings#"+activeSettingsTab, 303)
}

// readGameSelection reads the game the settings form selects and the form's overrides of that game's parameters,
// and checks that the game can be played on this field and that every override is a value its parameter accepts.
// A form that does not carry a game selection leaves the event's selection as it is.
func (web *Web) readGameSelection(r *http.Request) (string, map[string]float64, error) {
	eventSettings := web.arena.EventSettings
	gameId := r.PostFormValue("gameId")
	if gameId == "" {
		return eventSettings.GameId, eventSettings.GameParams, nil
	}

	g := web.arena.Games.Get(gameId)
	if g == nil {
		return "", nil, fmt.Errorf(
			"Game %q is missing or has errors; it has to load without errors before it can be selected.", gameId,
		)
	}
	if err := field.CheckGameSelectable(g); err != nil {
		return "", nil, fmt.Errorf("Game %q cannot be selected: %s.", gameId, err.Error())
	}

	// An empty input means "use the game's default", which is stored as the absence of an override.
	params := make(map[string]float64)
	for _, param := range g.Params {
		raw := strings.TrimSpace(r.PostFormValue(gameParamInputName(gameId, param.ID)))
		if raw == "" {
			continue
		}
		value, err := parseGameParam(param, raw)
		if err != nil {
			return "", nil, err
		}
		params[param.ID] = value
	}
	return gameId, params, nil
}

// gameParamInputName returns the name of the form input that holds the event's override of a game's parameter. The
// page carries the inputs of every game, so that switching the selection shows the right ones without a round trip.
func gameParamInputName(gameId, paramId string) string {
	return "gameParam." + gameId + "." + paramId
}

// parseGameParam turns what was typed for a game parameter into its value. Parameter values are stored as numbers;
// a boolean is 1 or 0.
func parseGameParam(param *gamedef.Param, raw string) (float64, error) {
	name := param.Name
	if name == "" {
		name = param.ID
	}
	if param.Type == "bool" {
		switch strings.ToLower(raw) {
		case "true", "1", "on", "yes":
			return 1, nil
		case "false", "0", "off", "no":
			return 0, nil
		}
		return 0, fmt.Errorf("%s must be on or off.", name)
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%s must be a number; %q is not one.", name, raw)
	}
	if param.Type == "int" && value != math.Trunc(value) {
		return 0, fmt.Errorf("%s must be a whole number.", name)
	}
	if param.Min != nil && value < *param.Min {
		return 0, fmt.Errorf("%s cannot be less than %s.", name, formatNumber(*param.Min))
	}
	if param.Max != nil && value > *param.Max {
		return 0, fmt.Errorf("%s cannot be more than %s.", name, formatNumber(*param.Max))
	}
	return value, nil
}

// describeCountdown says in words what a game counts before a match starts.
func describeCountdown(g *gamedef.Game) string {
	countdown := g.Match.Countdown
	if !countdown.Enabled || countdown.Beats <= 0 {
		return "This game starts its matches without a countdown."
	}
	count := func(beats int) string {
		if beats == 1 {
			return "one beat"
		}
		return fmt.Sprintf("%d beats", beats)
	}
	line := ""
	if countdown.Voice != "" {
		line = " after a spoken line"
	}
	return fmt.Sprintf(
		"This game counts %s%s before a match starts. Its quick countdown is %s.", count(countdown.Beats), line,
		count(countdown.QuickBeats),
	)
}

// buildSettingsGames lists every game definition for the settings page: which one is selected, which ones cannot be
// and why, and each game's parameters with the event's overrides of the selected one.
func (web *Web) buildSettingsGames() []settingsGame {
	eventSettings := web.arena.EventSettings
	var games []settingsGame
	for _, summary := range web.arena.Games.List() {
		listed := settingsGame{
			Id: summary.ID, Name: summary.Name, Description: summary.Description,
			Selected: summary.ID == eventSettings.GameId,
		}
		g := web.arena.Games.Get(summary.ID)
		switch {
		case g == nil:
			listed.Problem = "it has errors"
			for _, diagnostic := range summary.Diagnostics {
				if diagnostic.Severity == "error" {
					listed.Problem = "it has errors, the first being " + diagnostic.String()
					break
				}
			}
		case field.CheckGameSelectable(g) != nil:
			listed.Problem = field.CheckGameSelectable(g).Error()
		default:
			listed.Selectable = true
		}
		if g != nil {
			listed.Countdown = describeCountdown(g)
			for _, param := range g.Params {
				listedParam := settingsGameParam{Id: param.ID, Name: param.Name, Type: param.Type}
				if listedParam.Name == "" {
					listedParam.Name = param.ID
				}
				defaultValue := g.ParamDefaults()[param.ID]
				listedParam.Default = formatGameParam(param, defaultValue)
				if override, ok := eventSettings.GameParams[param.ID]; ok && listed.Selected {
					listedParam.Value = formatGameParam(param, override)
				}
				if param.Min != nil {
					listedParam.Min = formatNumber(*param.Min)
				}
				if param.Max != nil {
					listedParam.Max = formatNumber(*param.Max)
				}
				listed.Params = append(listed.Params, listedParam)
			}
		}
		games = append(games, listed)
	}
	return games
}

// formatGameParam formats the value of a game parameter the way its input on the settings page takes it.
func formatGameParam(param *gamedef.Param, value float64) string {
	if param.Type == "bool" {
		if value != 0 {
			return "true"
		}
		return "false"
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func settingsSaveAllowed(matchState field.MatchState) bool {
	return matchState == field.PreMatch || matchState == field.TimeoutActive || matchState == field.PostTimeout
}

func settingsTabFromRequest(r *http.Request) string {
	switch r.PostFormValue("activeSettingsTab") {
	case "event", "game", "field", "publishing", "automation":
		return r.PostFormValue("activeSettingsTab")
	default:
		return "event"
	}
}

// Sends a copy of the event database file to the client as a download.
func (web *Web) saveDbHandler(w http.ResponseWriter, r *http.Request) {
	// The database holds the accounts and the field's passwords.
	if web.hasLogin() && !web.userMayManageAccounts(w, r) || !web.userIsAdmin(w, r) {
		return
	}
	web.audit(r, "database.save", "", nil)

	filename := fmt.Sprintf(
		"%s-%s.db", strings.Replace(web.arena.EventSettings.Name, " ", "_", -1), time.Now().Format("20060102150405"),
	)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	// The copy is taken and sent without the arena's lock; the database gives a consistent one by itself.
	database := web.arena.Database
	w = streamResponse(w)
	if err := database.WriteBackup(w); err != nil {
		handleWebErr(w, err)
		return
	}
}

// Accepts an event database file as an upload and loads it. The upload can be larger than a handler is given in
// memory, so this handler is registered without the arena's lock: it reads and checks the file first, and takes the
// lock to put it in place.
func (web *Web) restoreDbHandler(w http.ResponseWriter, r *http.Request) {
	var databaseDir string
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if web.hasLogin() && !web.userMayManageAccounts(w, r) || !web.userIsAdmin(w, r) {
			return false
		}
		databaseDir = filepath.Dir(web.arena.Database.Path)
		return true
	}) {
		return
	}
	// What is wrong with the upload is told on the settings page, which is rendered from the arena.
	refuse := func(message string) {
		web.lockedPart(w, func(w http.ResponseWriter) bool {
			web.renderSettings(w, r, message)
			return false
		})
	}

	file, _, err := r.FormFile("databaseFile")
	if err != nil {
		refuse("No database backup file was specified.")
		return
	}
	defer file.Close()

	// Write the file to a temporary location on disk and verify that it can be opened as a database.
	tempFile, err := os.CreateTemp(databaseDir, "uploaded-db-")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	tempFilePath := tempFile.Name()
	defer func() {
		if tempFilePath == "" {
			return
		}
		if err := os.Remove(tempFilePath); err != nil {
			log.Printf("Failed to remove temporary uploaded database file %s: %v", tempFilePath, err)
		}
	}()
	_, err = io.Copy(tempFile, file)
	if err != nil {
		tempFile.Close()
		handleWebErr(w, err)
		return
	}
	if err = tempFile.Close(); err != nil {
		handleWebErr(w, err)
		return
	}
	tempDb, err := model.OpenDatabase(tempFilePath)
	if err != nil {
		refuse("Could not read uploaded database backup file. Please verify that it a valid database file.")
		return
	}
	if err = tempDb.Close(); err != nil {
		handleWebErr(w, err)
		return
	}

	web.lockedPart(w, func(w http.ResponseWriter) bool {
		tempFilePath = web.replaceDatabase(w, r, tempFilePath)
		return false
	})
}

// replaceDatabase puts the database file at tempFilePath in place of the event's, which is backed up first, and
// answers the request. It returns the path of the temporary file if it is still there to be removed.
func (web *Web) replaceDatabase(w http.ResponseWriter, r *http.Request, tempFilePath string) string {
	// Back up the current database.
	err := web.backupDatabase("pre_restore")
	if err != nil {
		handleWebErr(w, err)
		return tempFilePath
	}
	// Asked after the backup, which lets go of the arena's lock. The file may say that Galaxia holds the robots, and a
	// clock that runs was started without a check of them.
	if state := web.arena.MatchState; state == field.Countdown || state == field.InMatch {
		web.renderSettingsWithStatus(w, r, "A match or a clock is running: stop it before you load a database.",
			settingsTabFromRequest(r), http.StatusConflict)
		return tempFilePath
	}

	// The accounts are the field's and not the event's: they stay as they are, with the field's id and name.
	restored, err := model.OpenDatabase(tempFilePath)
	if err != nil {
		handleWebErr(w, err)
		return tempFilePath
	}
	err = web.keepAccounts(restored)
	if closeErr := restored.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		handleWebErr(w, err)
		return tempFilePath
	}

	swapped, err := web.swapDatabase(tempFilePath)
	if !swapped {
		handleWebErr(w, err)
		return tempFilePath
	}
	web.audit(r, "database.restore", "", err)
	web.recheckConnections()
	if err != nil {
		web.renderSettings(w, r, "The database was restored, but: "+err.Error())
		return ""
	}

	http.Redirect(w, r, "/setup/settings", 303)
	return ""
}

// swapDatabase puts the database file at path in place of the one in use and loads everything from it. It returns
// false, with the file still there, if it could not; true with an error means that the database is in use, but
// something in it could not be: a restored database may select a game that cannot be used here. The arena then keeps the
// game it has and has applied every other setting.
func (web *Web) swapDatabase(path string) (bool, error) {
	if err := web.arena.Database.Close(); err != nil {
		return false, err
	}
	inUse := web.arena.Database.Path
	// The old file is moved aside rather than deleted, so that there is a database whatever fails here.
	aside := inUse + ".replaced"
	err := os.Rename(inUse, aside)
	if err == nil {
		if err = os.Rename(path, inUse); err != nil {
			err = errors.Join(err, os.Rename(aside, inUse))
		}
	}
	database, openErr := model.OpenDatabase(inUse)
	if openErr != nil && err == nil {
		// Back to the one there was.
		err = errors.Join(openErr, os.Rename(inUse, path), os.Rename(aside, inUse))
		database, openErr = model.OpenDatabase(inUse)
	}
	if openErr != nil {
		return false, errors.Join(err, openErr)
	}
	web.arena.Database = database
	if err != nil {
		// The one there was, opened again.
		return false, errors.Join(err, web.arena.LoadSettings())
	}
	if err = os.Remove(aside); err != nil {
		log.Printf("Failed to remove the replaced database %s: %v", aside, err)
	}
	web.gameChangePending.Store(false)
	return true, web.arena.LoadSettings()
}

// Deletes all match data including and beyond the given tournament stage.
func (web *Web) clearDbHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	matchType, err := model.MatchTypeFromString(r.PathValue("type"))
	if err != nil || matchType == model.Test {
		web.renderSettings(w, r, "Invalid tournament stage to clear.")
		return

	}

	// Back up the database.
	err = web.backupDatabase("pre_clear")
	if err != nil {
		handleWebErr(w, err)
		return
	}

	switch matchType {
	case model.Practice:
		if err = web.deleteMatchDataForType(model.Practice); err != nil {
			handleWebErr(w, err)
			return
		}
		if err = web.arena.Database.TruncateQueueEntries(); err != nil {
			handleWebErr(w, err)
			return
		}
		web.arena.PracticeQueueNotifier.Notify()
		if err = web.arena.ForgetPracticeRuns(); err != nil {
			handleWebErr(w, err)
			return
		}
	case model.Qualification:
		if err = web.deleteMatchDataForType(model.Qualification); err != nil {
			handleWebErr(w, err)
			return
		}
		if err = web.arena.Database.TruncateRankings(); err != nil {
			handleWebErr(w, err)
			return
		}
	case model.Playoff:
		if err = web.deleteMatchDataForType(model.Playoff); err != nil {
			handleWebErr(w, err)
			return
		}
		if err = web.arena.Database.TruncateAlliances(); err != nil {
			handleWebErr(w, err)
			return
		}
		web.arena.AllianceSelectionAlliances = []model.Alliance{}
		web.arena.AllianceSelectionRankedTeams = []model.AllianceSelectionRankedTeam{}
		// The bracket in memory still holds the series that were played; start it again, empty.
		if err = web.arena.CreatePlayoffTournament(); err != nil {
			handleWebErr(w, err)
			return
		}
		web.arena.AllianceSelectionNotifier.Notify()
	}
	// The schedule, rankings and bracket displays show what was just cleared until they are told.
	web.arena.ScorePostedNotifier.Notify()

	http.Redirect(w, r, "/setup/settings", 303)
}

// Publishes the playoff alliances to the web.
func (web *Web) settingsPublishAlliancesHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	if web.arena.EventSettings.TbaPublishingEnabled {
		err := web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.PublishAlliances(database)
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to publish alliances: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
	} else {
		web.renderPublishingIsOff(w, r)
		return
	}

	http.Redirect(w, r, "/setup/settings#publishing", 303)
}

// Publishes the awards to the web.
func (web *Web) settingsPublishAwardsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	if web.arena.EventSettings.TbaPublishingEnabled {
		err := web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.PublishAwards(database)
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to publish awards: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
	} else {
		web.renderPublishingIsOff(w, r)
		return
	}

	http.Redirect(w, r, "/setup/settings#publishing", 303)
}

// Publishes the match schedule and results to the web.
func (web *Web) settingsPublishMatchesHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	if web.arena.EventSettings.TbaPublishingEnabled {
		err := web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.DeletePublishedMatches()
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to delete published matches: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
		err = web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.PublishMatches(database)
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to publish matches: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
	} else {
		web.renderPublishingIsOff(w, r)
		return
	}

	http.Redirect(w, r, "/setup/settings#publishing", 303)
}

// Publishes the standings to the web.
func (web *Web) settingsPublishRankingsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	if web.arena.EventSettings.TbaPublishingEnabled {
		game := web.arena.Game
		err := web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.PublishRankings(database, game)
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to publish rankings: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
	} else {
		web.renderPublishingIsOff(w, r)
		return
	}

	http.Redirect(w, r, "/setup/settings#publishing", 303)
}

// Publishes the team list to the web.
func (web *Web) settingsPublishTeamsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	if web.arena.EventSettings.TbaPublishingEnabled {
		err := web.withTba(func(client *partner.TbaClient, database *model.Database) error {
			return client.PublishTeams(database)
		})
		if err != nil {
			web.renderSettingsWithStatus(
				w, r, "Failed to publish teams: "+err.Error(), "publishing", http.StatusBadGateway,
			)
			return
		}
	} else {
		web.renderPublishingIsOff(w, r)
		return
	}

	http.Redirect(w, r, "/setup/settings#publishing", 303)
}

// renderPublishingIsOff answers a request to publish while that is turned off, which is a setting and not a fault.
func (web *Web) renderPublishingIsOff(w http.ResponseWriter, r *http.Request) {
	web.renderSettingsWithStatus(
		w, r, "Publishing to The Blue Alliance is turned off. Turn it on here and save, then publish.", "publishing",
		http.StatusConflict,
	)
}

func (web *Web) renderSettings(w http.ResponseWriter, r *http.Request, errorMessage string) {
	web.renderSettingsWithStatus(w, r, errorMessage, "event", http.StatusOK)
}

func (web *Web) renderSettingsWithStatus(
	w http.ResponseWriter, r *http.Request, errorMessage string, activeSettingsTab string, statusCode int,
) {
	template, err := web.parseFiles("templates/setup_settings.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	fieldProfiles, err := web.arena.Database.GetAllFieldProfiles()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	eventSettings := web.arena.EventSettings
	if !web.mayManageAccounts(r) {
		hidden := *eventSettings
		hidden.AdminPassword = ""
		eventSettings = &hidden
	}
	data := struct {
		*model.EventSettings
		ErrorMessage      string
		ActiveSettingsTab string
		NexusBaseUrl      string
		Games             []settingsGame
		ActiveGameId      string // The game the arena is playing, which lags the selection while a match is on.
		ActiveGameName    string
		MatchInProgress   bool
		FieldProfiles     []model.FieldProfile
	}{
		eventSettings, errorMessage, activeSettingsTab, web.arena.NexusClient.BaseUrl,
		web.buildSettingsGames(), web.arena.Game.ID, web.arena.Game.Name, !settingsSaveAllowed(web.arena.MatchState),
		fieldProfiles,
	}
	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

// Deletes all match data (matches, results, and scheduled breaks) for the given match type.
func (web *Web) deleteMatchDataForType(matchType model.MatchType) error {
	matches, err := web.arena.Database.GetMatchesByType(matchType, true)
	if err != nil {
		return err
	}
	for _, match := range matches {
		// Loop to delete all match results for the match before deleting the match itself.
		matchResult, err := web.arena.Database.GetMatchResultForMatch(match.Id)
		if err != nil {
			return err
		}
		for matchResult != nil {
			if err = web.arena.Database.DeleteMatchResult(matchResult.Id); err != nil {
				return err
			}
			matchResult, err = web.arena.Database.GetMatchResultForMatch(match.Id)
			if err != nil {
				return err
			}
		}

		if err = web.arena.Database.DeleteMatch(match.Id); err != nil {
			return err
		}
	}
	if err = web.arena.Database.DeleteScheduledBreaksByMatchType(matchType); err != nil {
		return err
	}
	return nil
}
