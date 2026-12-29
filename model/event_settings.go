// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Model and datastore read/write methods for event-level configuration.

package model

import (
	"slices"
	"strings"
)

// DefaultGameId is the game a new event starts with.
const DefaultGameId = "rebuilt-style"

// What an event does with the countdown its game describes: play it, play the short one, or start matches at once.
const (
	CountdownGame  = ""
	CountdownQuick = "quick"
	CountdownOff   = "off"
)

// What the field is used for, which decides what is shown first. Nothing is taken away for it. Empty until somebody
// chooses.
const (
	UseProgramming = "programming"
	UsePractice    = "practice"
	UseEvent       = "event"
)

// Where OBS is looked for, and how long a match's recording goes on after the match, unless the settings say
// otherwise.
const (
	DefaultObsAddress        = "localhost:4455"
	DefaultObsRecordAfterSec = 15
)

// The ports field devices reach the MQTT broker on, unless the settings say otherwise.
const (
	DefaultDeviceMqttPort   = 1883
	DefaultDeviceMqttWsPort = 8083
)

type PlayoffType int

const (
	DoubleEliminationPlayoff PlayoffType = iota
	SingleEliminationPlayoff
)

// Configured here to avoid circular import dependencies.
var (
	sccDefaultUpCommands = []string{
		"configure terminal",
		"interface range gigabitEthernet 1/2-4",
		"no shutdown",
		"exit",
		"exit",
		"exit",
	}
	sccDefaultDownCommands = []string{
		"configure terminal",
		"interface range gigabitEthernet 1/2-4",
		"shutdown",
		"exit",
		"exit",
		"exit",
	}
)

type EventSettings struct {
	Id                               int `db:"id"`
	Name                             string
	PlayoffType                      PlayoffType
	NumPlayoffAlliances              int
	SelectionRound2Order             string
	SelectionRound3Order             string
	SelectionShowUnpickedTeams       bool
	TbaDownloadEnabled               bool
	TbaPublishingEnabled             bool
	TbaEventCode                     string
	TbaSecretId                      string
	TbaSecret                        string
	AutoAudienceDisplayEnabled       bool
	NexusEnabled                     bool
	NexusAutoQueueEnabled            bool
	NexusAutoQueueKey                string
	NetworkSecurityEnabled           bool // The access point is configured for each match. The name is upstream's.
	SwitchManagementEnabled          bool // The Layer 3 switch is configured for each match. Off for a Layer 2 one.
	RadioOnlyNetwork                 bool // Only read, from a record written before the two settings above were split.
	NetworkSettingsSplit             bool // False in such a record, whose SwitchManagementEnabled is worked out on load.
	ApKeepTeams                      bool
	ApAddress                        string
	ApPassword                       string
	ApChannel                        int
	SwitchAddress                    string
	SwitchPassword                   string
	SCCManagementEnabled             bool
	RedSCCAddress                    string
	BlueSCCAddress                   string
	SCCUsername                      string
	SCCPassword                      string
	SCCUpCommands                    string
	SCCDownCommands                  string
	PlcAddress                       string
	AdminPassword                    string
	TeamSignRed1Id                   int
	TeamSignRed2Id                   int
	TeamSignRed3Id                   int
	TeamSignRedTimerId               int
	TeamSignBlue1Id                  int
	TeamSignBlue2Id                  int
	TeamSignBlue3Id                  int
	TeamSignBlueTimerId              int
	UseLiteUdpPort                   bool
	DriverStationsInControl          bool // Driver stations are turned away, so each one enables its own robot.
	BlackmagicAddresses              string
	CompanionAddress                 string
	CompanionPort                    int
	CompanionMatchPreviewPage        int
	CompanionMatchPreviewRow         int
	CompanionMatchPreviewColumn      int
	CompanionSetAudiencePage         int
	CompanionSetAudienceRow          int
	CompanionSetAudienceColumn       int
	CompanionMatchStartPage          int
	CompanionMatchStartRow           int
	CompanionMatchStartColumn        int
	CompanionTeleopStartPage         int
	CompanionTeleopStartRow          int
	CompanionTeleopStartColumn       int
	CompanionEndgameStartPage        int
	CompanionEndgameStartRow         int
	CompanionEndgameStartColumn      int
	CompanionMatchEndPage            int
	CompanionMatchEndRow             int
	CompanionMatchEndColumn          int
	CompanionPostResultPage          int
	CompanionPostResultRow           int
	CompanionPostResultColumn        int
	CompanionAllianceSelectionPage   int
	CompanionAllianceSelectionRow    int
	CompanionAllianceSelectionColumn int
	CompanionMatchAbortPage          int
	CompanionMatchAbortRow           int
	CompanionMatchAbortColumn        int
	GameId                           string             // The game definition the event is played with.
	GameParams                       map[string]float64 // Overrides of that game's parameter defaults.
	FieldProfile                     string             // The physical setup whose device bindings are in use.
	DeviceMqttPort                   int                // TCP port of the device MQTT broker; 0 turns it off.
	DeviceMqttWsPort                 int                // Port of MQTT over WebSocket for devices; 0 turns it off.
	DeviceSerialPorts                string             // Ports devices are plugged into, comma-separated.
	CountdownMode                    string             // CountdownGame, CountdownQuick or CountdownOff.
	PreMatchMinBatteryVolts          float64            // The pre-match check's lowest battery; 0 leaves it out.
	PreMatchApFirmware               string             // Text the access point's firmware version must hold.
	PreMatchCheckRequired            bool               // A station failing the pre-match check stops the start.
	PreMatchCheckSaved               bool               // False in a record written before the check existed.
	QueueAutoLoad                    bool               // The practice queue makes and loads the next match itself.
	QueueAutoTeams                   int                // How many teams it takes for it; 0 is a full match.
	QueueRejoin                      bool               // Teams go to the back of the queue instead of out of it.
	FieldUse                         string             // UseProgramming, UsePractice or UseEvent; empty until somebody chooses.
	PracticeTeams                    map[string]int     // Driver practice: the team at each station.
	PracticePart                     string             // Which part of a match is practised (see field/practice.go).
	PracticeDriver                   string
	PracticeFreeMinutes              int    // How long free driving lasts; 0 is the default.
	PracticeLoaded                   bool   // Practice was on the field last, so a restart puts it back.
	StartGateEnabled                 bool   // A start button on the field must be pressed before each match.
	ObsEnabled                       bool   // The FMS drives OBS Studio through obs-websocket.
	ObsAddress                       string // host:port of obs-websocket; never stored empty.
	ObsPassword                      string
	ObsRecordMatches                 bool // Each match is recorded to a file named after it.
	ObsRecordAfterSec                int  // How long a match's recording goes on after it ends.
	ObsPreMatchScene                 string
	ObsMatchScene                    string
	ObsResultsScene                  string
	// Whether each team's robot is held to TeamBandwidthLimitMbps: the traffic it may use, in megabits per second,
	// sent and received together as the access point measures it. Nothing on the field can hold a team to it, so a
	// team over it is shown and recorded. Off unless turned on.
	TeamBandwidthLimitEnabled bool
	TeamBandwidthLimitMbps    float64
	TeamBandwidthLimitSet     bool // False in a record written before the limit existed, which gets the default on load.
}

const (
	// The pre-match check's defaults: a battery that reads under 12 V at rest is not one to start a match on, and
	// the access point runs Vivid-Hosting's practice variant (VH-109_AP_PRACTICE_x.y.z) in FMS mode.
	DefaultPreMatchMinBatteryVolts = 12.0
	DefaultPreMatchApFirmware      = "AP_PRACTICE"
)

// DefaultTeamBandwidthLimitMbps is the per-team limit a new event starts with, the figure FRC fields have used.
const DefaultTeamBandwidthLimitMbps = 4

// SerialPorts returns the serial ports field devices are plugged into, which the FMS keeps open: none unless some
// were chosen.
func (eventSettings *EventSettings) SerialPorts() []string {
	return cleanSerialPorts(strings.Split(eventSettings.DeviceSerialPorts, ","))
}

// SetSerialPorts chooses the serial ports field devices are plugged into. A port name cannot hold a comma, which is
// what separates them.
func (eventSettings *EventSettings) SetSerialPorts(ports []string) {
	eventSettings.DeviceSerialPorts = strings.Join(cleanSerialPorts(ports), ",")
}

// cleanSerialPorts drops blank and repeated port names.
func cleanSerialPorts(ports []string) []string {
	var clean []string
	for _, port := range ports {
		if port = strings.TrimSpace(port); port != "" && !slices.Contains(clean, port) {
			clean = append(clean, port)
		}
	}
	return clean
}

func (database *Database) GetEventSettings() (*EventSettings, error) {
	allEventSettings, err := database.eventSettingsTable.getAll()
	if err != nil {
		return nil, err
	}
	if len(allEventSettings) == 1 {
		eventSettings := allEventSettings[0]
		if eventSettings.GameId == "" {
			// A record written before games were selectable.
			eventSettings.GameId = DefaultGameId
		}
		if eventSettings.GameParams == nil {
			eventSettings.GameParams = make(map[string]float64)
		}
		if !eventSettings.NetworkSettingsSplit {
			// A record written while one setting stood for both: with network security on, the switch was
			// configured too, unless the field was radio-only.
			eventSettings.SwitchManagementEnabled =
				eventSettings.NetworkSecurityEnabled && !eventSettings.RadioOnlyNetwork
			eventSettings.RadioOnlyNetwork = false
			eventSettings.NetworkSettingsSplit = true
		}
		if eventSettings.FieldProfile == "" {
			// A record written before field devices existed. The profile is never stored empty, which is what tells
			// these zero ports apart from ports turned off on purpose.
			eventSettings.FieldProfile = DefaultFieldProfile
			eventSettings.DeviceMqttPort = DefaultDeviceMqttPort
			eventSettings.DeviceMqttWsPort = DefaultDeviceMqttWsPort
		}
		if !eventSettings.TeamBandwidthLimitSet {
			eventSettings.TeamBandwidthLimitMbps = DefaultTeamBandwidthLimitMbps
			eventSettings.TeamBandwidthLimitSet = true
		}
		if !eventSettings.PreMatchCheckSaved {
			// A record written before the pre-match check: its zero battery voltage is not a choice to leave it out.
			eventSettings.PreMatchMinBatteryVolts = DefaultPreMatchMinBatteryVolts
			eventSettings.PreMatchApFirmware = DefaultPreMatchApFirmware
			eventSettings.PreMatchCheckSaved = true
		}
		if eventSettings.ObsAddress == "" {
			// A record written before OBS could be driven; the address is never stored empty.
			eventSettings.setObsDefaults()
		}
		return &eventSettings, nil
	}

	// Database record doesn't exist yet; create it now.
	eventSettings := EventSettings{
		Name:                       "Untitled Event",
		PlayoffType:                DoubleEliminationPlayoff,
		NumPlayoffAlliances:        8,
		SelectionRound2Order:       "L",
		SelectionRound3Order:       "",
		SelectionShowUnpickedTeams: true,
		TbaDownloadEnabled:         true,
		ApChannel:                  36,
		SCCUpCommands:              strings.Join(sccDefaultUpCommands, "\n"),
		SCCDownCommands:            strings.Join(sccDefaultDownCommands, "\n"),
		CompanionAddress:           "",
		GameId:                     DefaultGameId,
		GameParams:                 make(map[string]float64),
		FieldProfile:               DefaultFieldProfile,
		DeviceMqttPort:             DefaultDeviceMqttPort,
		DeviceMqttWsPort:           DefaultDeviceMqttWsPort,
		NetworkSettingsSplit:       true,
		PreMatchMinBatteryVolts:    DefaultPreMatchMinBatteryVolts,
		PreMatchApFirmware:         DefaultPreMatchApFirmware,
		PreMatchCheckSaved:         true,
		TeamBandwidthLimitMbps:     DefaultTeamBandwidthLimitMbps,
		TeamBandwidthLimitSet:      true,
	}
	eventSettings.setObsDefaults()

	if err := database.eventSettingsTable.create(&eventSettings); err != nil {
		return nil, err
	}
	return &eventSettings, nil
}

// setObsDefaults gives OBS the settings it starts with: off, looked for on this computer, recording each match.
func (eventSettings *EventSettings) setObsDefaults() {
	eventSettings.ObsAddress = DefaultObsAddress
	eventSettings.ObsRecordMatches = true
	eventSettings.ObsRecordAfterSec = DefaultObsRecordAfterSec
}

func (database *Database) UpdateEventSettings(eventSettings *EventSettings) error {
	// What is stored now says in SwitchManagementEnabled whether the switch is configured.
	eventSettings.RadioOnlyNetwork = false
	eventSettings.NetworkSettingsSplit = true
	eventSettings.PreMatchCheckSaved = true
	eventSettings.TeamBandwidthLimitSet = true
	return database.eventSettingsTable.update(eventSettings)
}
