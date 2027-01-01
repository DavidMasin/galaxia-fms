// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Functions for controlling the arena and match play.

package field

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/battery"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/disk"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/games"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/network"
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/DavidMasin/galaxia-fms/obs"
	"github.com/DavidMasin/galaxia-fms/partner"
	"github.com/DavidMasin/galaxia-fms/playoff"
	"github.com/DavidMasin/galaxia-fms/plc"
	"github.com/DavidMasin/galaxia-fms/push"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"log"
	"net"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	arenaLoopPeriodMs        = 10
	busRingSize              = 5000
	gamesDir                 = "games"
	noticesFile              = "notices.json" // Beside the database file.
	phonesFile               = "phones.json"  // The same. It can hold a key, so nothing else reads or copies it.
	gamesPollPeriodSec       = 2
	arenaLoopWarningMs       = 5
	dsPacketPeriodMs         = 500
	dsPacketWarningMs        = 550
	dsPacketRepeatMs         = 50 // How soon a new order to the robots is repeated, and
	dsPacketRepeats          = 2  // how many times, before the usual period: a packet may be lost on the way.
	teamLogPeriodMs          = 500
	periodicTaskPeriodSec    = 15
	matchEndScoreDwellSec    = 3
	postTimeoutSec           = 4
	preLoadNextMatchDelaySec = 5
	earlyLateThresholdMin    = 2.5
	MaxMatchGapMin           = 20
)

// scheduledBreakDelaySec is how long after the match before a scheduled break is loaded the break starts. A variable
// only so that tests need not wait.
var scheduledBreakDelaySec = 5

// Progression of match states. What happens inside a match is the business of the game being played: while the
// state is InMatch, Arena.PhaseIndex says which of the game's phases is running.
type MatchState int

const (
	PreMatch      MatchState = iota // A match is loaded and has not started.
	Countdown                       // Start was pressed and the match is about to begin; see countdown.go.
	InMatch                         // A phase is running.
	PostMatch                       // The match ended or was aborted; scores are pending.
	TimeoutActive                   // A timeout or break is counting down.
	PostTimeout                     // Brief dwell after a timeout.
)

type Arena struct {
	Bus                   *bus.Bus
	unknownDsLogged       logLimiter            // When the log last said a team's status packets had no Driver Station to go to.
	waitingDriverStations waitingDriverStations // Driver Stations told to wait until their team is on the field.
	Games                 *gamedef.Registry
	Game                  *gamedef.Game // The active game. Only refreshGame replaces it, and only in PreMatch.
	Database              *model.Database
	EventSettings         *model.EventSettings
	accessPoint           network.AccessPoint
	networkSwitch         *network.Switch
	redSCC                *network.SCCSwitch
	blueSCC               *network.SCCSwitch
	Plc                   plc.Plc
	TbaClient             *partner.TbaClient
	NexusClient           *partner.NexusClient
	BlackmagicClient      *partner.BlackmagicClient
	CompanionClient       *partner.CompanionClient
	Obs                   *obs.Director
	Robot                 *robotdata.Recorder // Reads what the robot says of itself; see arena_robot.go.
	Batteries             *battery.Keeper     // Which battery is in the robot, and how tired each is; see arena_batteries.go.
	Notices               *notices.Feed       // What somebody at the field should know now.
	Phones                *push.Sender        // Tells locked phones of it, once somebody set that up.
	AskFieldAppTeam       func() (int, error) // The team that the field app has for normal mode; set before Run.
	// What the field's radio says of a team's robot, asked of the field app; set before Run.
	AskRobotRadio    func(team int) (*robotdata.Radio, error)
	AllianceStations map[string]*AllianceStation
	Displays         map[string]*Display
	displayRevision  uint64
	TeamSigns        *TeamSigns
	ScoringPanelRegistry
	ArenaNotifiers
	arenaAutomation
	Bench *bench.Bench // The devices at work for programmers; see arena_bench.go.
	arenaLighting
	arenaWebhooks
	arenaJournal
	MatchState
	lastMatchState                    MatchState
	PhaseIndex                        int // Index into Game.Match.Phases while InMatch; -1 otherwise.
	lastPhaseIndex                    int
	CurrentMatch                      *model.Match
	MatchStartTime                    time.Time
	countdown                         matchCountdown // The countdown last started; see countdown.go.
	matchStartedLate                  time.Duration  // How long after its moment the last match started.
	LastMatchTimeSec                  float64
	TimeoutDurationSec                int
	Score                             *MatchScore // Guarded by scoreMutex.
	scoreMutex                        sync.Mutex
	foulsCommitted                    map[string]bool // By alliance id. Guarded by scoreMutex.
	scoreNotifyPending                bool            // Browsers are owed the score. Guarded by scoreMutex.
	gameParams                        map[string]float64
	gameRefreshPending                atomic.Bool
	cuesFired                         map[*gamedef.Cue]bool
	endPhaseIndex                     int     // The phase that was running when the match stopped.
	matchEndTimeSec                   float64 // The match time at which the match stopped.
	liveErrorLogged                   bool
	expressionErrorsLogged            map[*gamedef.Expr]bool
	lastStationStatuses               map[string]stationStatus
	lastDsPacketTime                  time.Time
	dsRepeatsLeft                     int // How often the last new order to the robots is still to be repeated soon.
	lastTeamLogTime                   time.Time
	lastPeriodicTaskTime              time.Time
	EventStatus                       EventStatus
	DiskWarning                       string // What to tell people about a disk that is almost full, or empty.
	FieldVolunteers                   bool
	FieldReset                        bool
	StartGatePressed                  bool // The start button was pressed for the loaded match (see start_gate.go).
	AudienceDisplayMode               string
	SavedMatch                        *model.Match
	SavedMatchResult                  *model.MatchResult
	SavedRankings                     []model.Ranking
	AllianceStationDisplayMode        string
	AllianceSelectionAlliances        []model.Alliance
	AllianceSelectionRankedTeams      []model.AllianceSelectionRankedTeam
	AllianceSelectionShowTimer        bool
	AllianceSelectionTimeRemainingSec int
	PlayoffTournament                 *playoff.PlayoffTournament
	LowerThird                        *model.LowerThird
	ShowLowerThird                    bool
	MuteMatchSounds                   bool
	matchAborted                      bool
	matchStopTime                     time.Time
	breakDescription                  string
	breakNextMatchName                string
	lastPlayed                        *playedMatch
	practice                          *practiceRun // What driver practice has loaded; see practice.go.
	practiceLooked                    time.Time    // When the practice message was last compared with what was sent.
	practiceSent                      practiceLook
	drills                            []model.Drill // What LoadSettings and the drills page read; see practice_drill.go.
	preloadedTeams                    *[6]*model.Team
	DriverStationUdpSocket            *net.UDPConn
	Devices                           *device.Manager               // Field devices: registry, bindings, safety.
	DeviceMqtt                        *device.MqttTransport         // The broker devices connect to.
	DeviceVirtual                     *device.VirtualTransport      // Devices that live inside the FMS.
	deviceTicks                       int                           // Passes of the loop since outputs were evaluated.
	deviceEvents                      []string                      // Match events for the next output evaluation.
	deviceEventsMutex                 sync.Mutex                    // Guards deviceEvents.
	fieldActionHandlers               map[string]FieldActionHandler // Guarded by fieldActionMutex.
	fieldActionQueue                  chan device.FieldAction       // Guarded by fieldActionMutex.
	fieldActionMutex                  sync.Mutex
	// The arena's lock and what goes with it; see arena_lock.go.
	mutex          sync.Mutex
	closing        bool                           // Set by PrepareToClose. Guarded by the lock.
	lockHeld       atomic.Bool                    // Whether the lock is held, for Unlocked.
	lockedAt       time.Time                      // When the lock was last taken. Guarded by the lock.
	lockHolder     string                         // What holds the lock, if it said. Guarded by the lock.
	lockWarnedAt   time.Time                      // When a long hold was last logged. Guarded by the lock.
	sharedDatabase atomic.Pointer[model.Database] // Database, for readers that do not hold the lock.
	busMatch       atomic.Value                   // The match events belong to, as a string; see refreshBusContext.
	busRun         atomic.Value                   // The practice run they belong to, likewise.
	// What the access point last reported about each station's radio link. The access point writes these, under its
	// own lock, on its own goroutine; the arena reads them only through its Snapshot, in readAccessPoint.
	apWifiStatuses [6]network.TeamWifiStatus
	apRevision     uint64
	// When checkBandwidth last ran, to count the time each team spends over the bandwidth limit.
	lastBandwidthCheck time.Time
}

// The stations in the order the access point reports them.
var accessPointStationIds = [6]string{"R1", "R2", "R3", "B1", "B2", "B3"}

// stationStatus is what the event bus is told about a station; an event is published when any of it changes.
type stationStatus struct {
	driverStation bool
	robot         bool
	radio         bool
	eStop         bool
	aStop         bool
	bypass        bool
}

type AllianceStation struct {
	DsConn       *DriverStationConnection
	TeamMatchLog *TeamMatchLog
	Ethernet     bool
	AStop        bool
	EStop        bool
	Bypass       bool
	Team         *model.Team
	WifiStatus   network.TeamWifiStatus
	Bandwidth    BandwidthStatus
	aStopReset   bool
	// Whether a physical A-stop (the PLC's button or a field device) was held on the last pass of the arena loop.
	physicalAStop bool
	// Set while the A-stop is one made in software before the match (or as it starts), which stays latched until the
	// autonomous phases are over and can be released by the team until the match starts.
	PreMatchAStop bool
	GameData      string
}

// Creates the arena and sets it to its initial state.
func NewArena(dbPath string) (*Arena, error) {
	arena := new(Arena)
	arena.Bus = bus.New(busRingSize)
	arena.Bus.SetContext(arena.busContext)
	arena.configureNotifiers()

	// Load the game definitions, first copying the built-in examples into place if there are none yet.
	arena.Games = gamedef.NewRegistry(model.DataPath(gamesDir))
	seed := arena.Games.Seed
	if model.DataDir != "" {
		// Installed, the games folder stays while the program around it is updated.
		seed = arena.Games.SeedUpdates
	}
	if err := seed(games.FS); err != nil {
		return nil, fmt.Errorf("failed to create the games directory: %w", err)
	}
	if err := arena.Games.Load(); err != nil {
		return nil, fmt.Errorf("failed to load games: %w", err)
	}
	arena.Plc = new(plc.ModbusPlc)

	arena.AllianceStations = make(map[string]*AllianceStation)
	arena.lastStationStatuses = make(map[string]stationStatus)
	for _, stationIds := range fieldStationIds {
		for _, stationId := range stationIds {
			arena.AllianceStations[stationId] = new(AllianceStation)
			arena.lastStationStatuses[stationId] = stationStatus{}
		}
	}
	arena.expressionErrorsLogged = make(map[*gamedef.Expr]bool)

	arena.Displays = make(map[string]*Display)

	arena.TeamSigns = NewTeamSigns()

	var err error
	arena.Database, err = model.OpenDatabase(dbPath)
	if errors.Is(err, model.ErrDamagedDatabase) {
		return nil, damagedDatabaseError(err, dbPath)
	}
	if err != nil {
		return nil, err
	}
	arena.fieldActionHandlers = make(map[string]FieldActionHandler)
	if err = arena.newDevices(); err != nil {
		arena.Database.Close()
		return nil, err
	}
	arena.newLighting()
	arena.newAutomation()
	arena.newBench()
	arena.newWebhooks()
	arena.Obs = obs.NewDirector(arena.Bus)
	arena.newJournal()
	arena.newRobot()
	arena.newBatteries()
	arena.Notices = notices.New(filepath.Join(filepath.Dir(arena.Database.Path), noticesFile))
	arena.Phones = push.New(filepath.Join(filepath.Dir(arena.Database.Path), phonesFile))
	err = arena.LoadSettings()
	if err != nil {
		// Without a game to play there is no arena; do not leave the database locked behind it.
		arena.Database.Close()
		return nil, err
	}

	arena.ScoringPanelRegistry.initialize()

	// Load empty match as current.
	arena.MatchState = PreMatch
	arena.PhaseIndex = -1
	arena.endPhaseIndex = -1
	arena.LoadTestMatch()
	arena.closePracticeRecord()
	arena.LastMatchTimeSec = 0
	arena.lastMatchState = -1
	arena.lastPhaseIndex = -1

	// Initialize display parameters. Until a match is committed, the final score screen shows an empty result,
	// which like any result needs its game stored to be computed.
	arena.AudienceDisplayMode = "blank"
	arena.SavedMatch = &model.Match{}
	arena.SavedMatchResult = model.NewMatchResult(arena.Game)
	if err = arena.Database.SaveGameSnapshot(arena.Game); err != nil {
		arena.Database.Close()
		return nil, err
	}
	arena.AllianceStationDisplayMode = "match"

	return arena, nil
}

// damagedDatabaseError adds to the error what to do about it.
func damagedDatabaseError(err error, dbPath string) error {
	advice := "There is no copy of it. Rename the file to start with an empty event."
	if backup := model.NewestBackup(); backup != "" {
		advice = fmt.Sprintf(
			"Rename the file, copy %s to %s and start again: it is the newest copy, made after a match or before a change.",
			backup, dbPath,
		)
	}
	return fmt.Errorf("%w\n%s", err, advice)
}

// Loads or reloads the event settings upon initial setup or change.
func (arena *Arena) LoadSettings() error {
	settings, err := arena.Database.GetEventSettings()
	if err != nil {
		return err
	}
	arena.EventSettings = settings
	if settings.DriverStationsInControl {
		arena.dropDriverStations()
	}

	// Initialize the components that depend on settings.
	arena.TeamSigns.Red1.SetId(settings.TeamSignRed1Id)
	arena.TeamSigns.Red2.SetId(settings.TeamSignRed2Id)
	arena.TeamSigns.Red3.SetId(settings.TeamSignRed3Id)
	arena.TeamSigns.RedTimer.SetId(settings.TeamSignRedTimerId)
	arena.TeamSigns.Blue1.SetId(settings.TeamSignBlue1Id)
	arena.TeamSigns.Blue2.SetId(settings.TeamSignBlue2Id)
	arena.TeamSigns.Blue3.SetId(settings.TeamSignBlue3Id)
	arena.TeamSigns.BlueTimer.SetId(settings.TeamSignBlueTimerId)
	var accessPointWifiStatuses [6]*network.TeamWifiStatus
	for i := range arena.apWifiStatuses {
		accessPointWifiStatuses[i] = &arena.apWifiStatuses[i]
	}
	arena.accessPoint.SetSettings(
		settings.ApAddress,
		settings.ApPassword,
		settings.ApChannel,
		settings.NetworkSecurityEnabled,
		settings.ApKeepTeams,
		accessPointWifiStatuses,
	)
	if network.SimulatedAccessPoint != nil {
		network.SimulatedAccessPoint.SetBursts(settings.TeamBandwidthLimitEnabled)
	}
	// Nothing has been reported under these settings yet; the stations keep what they have until something is.
	_, arena.apRevision = arena.accessPoint.Snapshot()
	arena.networkSwitch = network.NewSwitch(settings.SwitchAddress, settings.SwitchPassword)
	sccUpCommands := strings.Split(settings.SCCUpCommands, "\n")
	sccDownCommands := strings.Split(settings.SCCDownCommands, "\n")
	arena.redSCC = network.NewSCCSwitch(
		settings.RedSCCAddress,
		settings.SCCUsername,
		settings.SCCPassword,
		sccUpCommands,
		sccDownCommands,
	)
	arena.blueSCC = network.NewSCCSwitch(
		settings.BlueSCCAddress,
		settings.SCCUsername,
		settings.SCCPassword,
		sccUpCommands,
		sccDownCommands,
	)
	arena.Plc.SetAddress(settings.PlcAddress)
	arena.TbaClient = partner.NewTbaClient(settings.TbaEventCode, settings.TbaSecretId, settings.TbaSecret)
	arena.NexusClient = partner.NewNexusClient(settings.TbaEventCode, settings.NexusAutoQueueKey)
	arena.BlackmagicClient = partner.NewBlackmagicClient(settings.BlackmagicAddresses)
	arena.Obs.Configure(ObsSettings(settings))

	// Initialize Companion client with event configurations
	companionEventConfigs := map[partner.CompanionEvent]partner.CompanionEventConfig{
		partner.EventMatchPreview: {
			Page:   settings.CompanionMatchPreviewPage,
			Row:    settings.CompanionMatchPreviewRow,
			Column: settings.CompanionMatchPreviewColumn,
		},
		partner.EventShowOverlay: {
			Page:   settings.CompanionSetAudiencePage,
			Row:    settings.CompanionSetAudienceRow,
			Column: settings.CompanionSetAudienceColumn,
		},
		partner.EventMatchStart: {
			Page:   settings.CompanionMatchStartPage,
			Row:    settings.CompanionMatchStartRow,
			Column: settings.CompanionMatchStartColumn,
		},
		partner.EventTeleopStart: {
			Page:   settings.CompanionTeleopStartPage,
			Row:    settings.CompanionTeleopStartRow,
			Column: settings.CompanionTeleopStartColumn,
		},
		partner.EventEndgameStart: {
			Page:   settings.CompanionEndgameStartPage,
			Row:    settings.CompanionEndgameStartRow,
			Column: settings.CompanionEndgameStartColumn,
		},
		partner.EventMatchEnd: {
			Page:   settings.CompanionMatchEndPage,
			Row:    settings.CompanionMatchEndRow,
			Column: settings.CompanionMatchEndColumn,
		},
		partner.EventShowFinalScore: {
			Page:   settings.CompanionPostResultPage,
			Row:    settings.CompanionPostResultRow,
			Column: settings.CompanionPostResultColumn,
		},
		partner.EventAllianceSelection: {
			Page:   settings.CompanionAllianceSelectionPage,
			Row:    settings.CompanionAllianceSelectionRow,
			Column: settings.CompanionAllianceSelectionColumn,
		},
		partner.EventMatchAbort: {
			Page:   settings.CompanionMatchAbortPage,
			Row:    settings.CompanionMatchAbortRow,
			Column: settings.CompanionMatchAbortColumn,
		},
	}
	arena.CompanionClient = partner.NewCompanionClient(
		settings.CompanionAddress,
		settings.CompanionPort,
		companionEventConfigs,
	)

	// Take the selected game and its parameters into use, or note that it has to wait for the match in progress.
	// A selection that cannot be used is reported only after everything else is set up, so that the rest of the
	// settings still take effect; the arena keeps the game it has.
	gameErr := arena.refreshGame()
	if gameErr != nil && arena.Game == nil {
		return gameErr
	}

	// The devices and the lighting come after the game: they are given the database, the profile and the game
	// together, and the lighting is compiled against the devices. A database they cannot be read from is reported
	// like a game that cannot be used, after everything else is set up.
	storeErr := errors.Join(
		arena.applyDeviceSettings(), arena.applyLightingDatabase(), arena.applyAutomationDatabase(),
		arena.Bench.SetDatabase(arena.Database), arena.readDrills(),
	)

	// Reconstruct the playoff tournament in memory.
	if err = arena.CreatePlayoffTournament(); err != nil {
		return err
	}
	if err = arena.UpdatePlayoffTournament(); err != nil {
		return err
	}

	return errors.Join(gameErr, storeErr)
}

// Constructs an empty playoff tournament in memory, based only on the number of alliances.
func (arena *Arena) CreatePlayoffTournament() error {
	var err error
	arena.PlayoffTournament, err = playoff.NewPlayoffTournament(
		arena.EventSettings.PlayoffType, arena.EventSettings.NumPlayoffAlliances,
	)
	return err
}

// Performs the one-time creation of all matches for the playoff tournament.
func (arena *Arena) CreatePlayoffMatches(startTime time.Time) error {
	return arena.PlayoffTournament.CreateMatchesAndBreaks(arena.Database, startTime)
}

// Traverses the playoff tournament rounds to assess winners and populate subsequent matches.
func (arena *Arena) UpdatePlayoffTournament() error {
	alliances, err := arena.Database.GetAllAlliances()
	if err != nil {
		return err
	}
	if len(alliances) > 0 {
		return arena.PlayoffTournament.UpdateMatches(arena.Database)
	}
	return nil
}

// Sets up the arena for the given match.
func (arena *Arena) LoadMatch(match *model.Match) error {
	if arena.MatchState != PreMatch && arena.MatchState != TimeoutActive {
		return fmt.Errorf("cannot load match while there is a match still in progress or with results pending")
	}

	// Attempt to get the match lineup from Nexus for FRC. That waits on the network, so the arena is let go
	// meanwhile, and it is done before anything is changed: whatever runs in that time finds the field as it was,
	// with the previous match still whole. If a match was started in that time, this load gives way to it.
	var lineup *[6]int
	var err error
	askNexus := match.ShouldAllowNexusSubstitution() && arena.EventSettings.NexusEnabled
	if askNexus {
		nexusClient := arena.NexusClient
		matchKey := match.TbaMatchKey
		arena.Unlocked(func() {
			lineup, err = nexusClient.GetLineup(matchKey)
		})
		if arena.MatchState != PreMatch && arena.MatchState != TimeoutActive {
			return fmt.Errorf("cannot load match %s: a match was started while its lineup was fetched", match.ShortName)
		}
	}

	if arena.MatchState == PreMatch {
		arena.applyPendingGame()
	}

	arena.leavePractice(match)
	arena.CurrentMatch = match
	arena.refreshBusContext()

	loadedByNexus := false
	if askNexus {
		if err != nil {
			log.Printf("Failed to load lineup from Nexus: %s", err.Error())
		} else {
			err = arena.SubstituteTeams(lineup[0], lineup[1], lineup[2], lineup[3], lineup[4], lineup[5])
			if err != nil {
				log.Printf("Failed to substitute teams using Nexus lineup; loading match normally: %s", err.Error())
			} else {
				log.Printf(
					"Successfully loaded lineup for match %s from Nexus: %v", match.TbaMatchKey.String(), *lineup,
				)
				loadedByNexus = true
			}
		}
	}

	if !loadedByNexus {
		err := arena.assignTeam(match.Red1, "R1")
		if err != nil {
			return err
		}
		err = arena.assignTeam(match.Red2, "R2")
		if err != nil {
			return err
		}
		err = arena.assignTeam(match.Red3, "R3")
		if err != nil {
			return err
		}
		err = arena.assignTeam(match.Blue1, "B1")
		if err != nil {
			return err
		}
		err = arena.assignTeam(match.Blue2, "B2")
		if err != nil {
			return err
		}
		err = arena.assignTeam(match.Blue3, "B3")
		if err != nil {
			return err
		}

		arena.setupNetwork(
			[6]*model.Team{
				arena.AllianceStations["R1"].Team,
				arena.AllianceStations["R2"].Team,
				arena.AllianceStations["R3"].Team,
				arena.AllianceStations["B1"].Team,
				arena.AllianceStations["B2"].Team,
				arena.AllianceStations["B3"].Team,
			},
			false,
		)
	}

	// Reset the arena state and realtime scores.
	arena.clearStartGate()
	arena.resetScore()
	arena.ScoringPanelRegistry.resetScoreCommitted()
	arena.Plc.ResetMatch()

	// Notify any listeners about the new match.
	arena.publishMatchLoaded()
	arena.MatchLoadNotifier.Notify()
	arena.RealtimeScoreNotifier.Notify()
	arena.AllianceStationDisplayMode = "match"
	arena.AllianceStationDisplayModeNotifier.Notify()
	arena.ScoringStatusNotifier.Notify()

	return nil
}

// Sets a new test match containing no teams as the current match.
func (arena *Arena) LoadTestMatch() error {
	return arena.LoadMatch(&model.Match{Type: model.Test, ShortName: "T", LongName: "Test Match"})
}

// Loads the first unplayed match of the current match type.
func (arena *Arena) LoadNextMatch(startScheduledBreak bool) error {
	if arena.PracticeLoaded() {
		return arena.loadPractice()
	}
	nextMatch, err := arena.getNextMatch(false)
	if err != nil {
		return err
	}
	if nextMatch == nil {
		if canPlayAgain(arena.CurrentMatch.Type) {
			if loaded, err := arena.loadMatchFromQueue(); loaded {
				return err
			} else if err != nil {
				log.Printf("Failed to make a match from the practice queue: %v", err)
			}
		}
		return arena.LoadTestMatch()
	}
	err = arena.LoadMatch(nextMatch)
	if err != nil {
		return err
	}

	// Start the timeout timer if there is a scheduled break before this match.
	if startScheduledBreak {
		scheduledBreak, err := arena.Database.GetScheduledBreakByMatchTypeOrder(nextMatch.Type, nextMatch.TypeOrder)
		if err != nil {
			return err
		}
		if scheduledBreak != nil {
			arena.later(scheduledBreakDelaySec, func() {
				if arena.CurrentMatch == nil || arena.CurrentMatch.Id != nextMatch.Id {
					// Another match (a test match, say) was loaded meanwhile: the break belongs to the one before it.
					return
				}
				if err := arena.StartTimeout(scheduledBreak.Description, scheduledBreak.DurationSec); err != nil {
					log.Printf("Failed to start scheduled break timeout before match %d: %v", nextMatch.Id, err)
				}
			})
		}
	}

	return nil
}

// Assigns the given team to the given station, also substituting it into the match record.
func (arena *Arena) SubstituteTeams(red1, red2, red3, blue1, blue2, blue3 int) error {
	if !arena.CurrentMatch.ShouldAllowSubstitution() {
		return fmt.Errorf("Can't substitute teams for qualification matches.")
	}

	if err := arena.validateTeams(red1, red2, red3, blue1, blue2, blue3); err != nil {
		return err
	}
	// A station that was bypassed for being empty is not left bypassed when a team is put there before a match: its
	// robot would stand still for no reason anybody sees.
	if arena.MatchState == PreMatch && !arena.Rehearsing() {
		for i, team := range [6]int{red1, red2, red3, blue1, blue2, blue3} {
			if station := arena.AllianceStations[accessPointStationIds[i]]; station.Team == nil && team != 0 {
				station.Bypass = false
			}
		}
	}
	if err := arena.assignTeam(red1, "R1"); err != nil {
		return err
	}
	if err := arena.assignTeam(red2, "R2"); err != nil {
		return err
	}
	if err := arena.assignTeam(red3, "R3"); err != nil {
		return err
	}
	if err := arena.assignTeam(blue1, "B1"); err != nil {
		return err
	}
	if err := arena.assignTeam(blue2, "B2"); err != nil {
		return err
	}
	if err := arena.assignTeam(blue3, "B3"); err != nil {
		return err
	}

	arena.CurrentMatch.Red1 = red1
	arena.CurrentMatch.Red2 = red2
	arena.CurrentMatch.Red3 = red3
	arena.CurrentMatch.Blue1 = blue1
	arena.CurrentMatch.Blue2 = blue2
	arena.CurrentMatch.Blue3 = blue3
	arena.setupNetwork(
		[6]*model.Team{
			arena.AllianceStations["R1"].Team,
			arena.AllianceStations["R2"].Team,
			arena.AllianceStations["R3"].Team,
			arena.AllianceStations["B1"].Team,
			arena.AllianceStations["B2"].Team,
			arena.AllianceStations["B3"].Team,
		},
		false,
	)
	arena.publishMatchLoaded()
	arena.MatchLoadNotifier.Notify()

	if arena.CurrentMatch.Type != model.Test {
		if err := arena.Database.UpdateMatch(arena.CurrentMatch); err != nil {
			log.Printf("Could not save match %s: %v", arena.CurrentMatch.ShortName, err)
		}
	}
	return nil
}

// publishMatchLoaded announces on the event bus which match is on the field and who plays in it.
func (arena *Arena) publishMatchLoaded() {
	arena.recordDeviceEvent(automation.EventMatchLoaded)
	teams := make(map[string]int, len(arena.AllianceStations))
	for stationId, allianceStation := range arena.AllianceStations {
		if allianceStation.Team != nil {
			teams[stationId] = allianceStation.Team.Id
		} else {
			teams[stationId] = 0
		}
	}
	arena.Bus.Publish(
		"match.loaded",
		map[string]any{
			"id": arena.CurrentMatch.Id, "type": arena.CurrentMatch.Type.String(),
			"shortName": arena.CurrentMatch.ShortName, "teams": teams,
		},
	)
}

// Starts the countdown to the match if all conditions are met. The match itself starts when the countdown ends, in
// the arena loop; a game or an event without a countdown starts on the loop's next pass.
func (arena *Arena) StartMatch() error {
	if arena.PracticeLoaded() && arena.MatchState == PostMatch {
		// The run before is recorded, so one press is enough, also of a start button on the field.
		if err := arena.NextPractice(); err != nil {
			return err
		}
	}
	err := arena.checkCanStartMatch()
	if err == nil {
		arena.rehearsing = false
		arena.startCountdown()
	}
	return err
}

// openMatchRecords does the bookkeeping of a match that has just started. It runs in the pass of the arena loop that
// starts the match, after the robots have been enabled, so that none of it delays them.
func (arena *Arena) openMatchRecords() {
	arena.rememberPlayedMatch()
	arena.openPracticeRun()
	arena.recordBypassedStations()
	arena.resetBandwidthRecords()
	arena.updateCycleTime(arena.CurrentMatch.StartedAt)
	for _, allianceStation := range arena.AllianceStations {
		if allianceStation.Team != nil {
			if err := allianceStation.startTeamMatchLog(arena.CurrentMatch); err != nil {
				log.Println(err)
			}
		}
		if allianceStation.DsConn != nil {
			allianceStation.DsConn.MissedPacketCount = 0
		}
	}
	arena.lastTeamLogTime = time.Time{}
	if arena.EventSettings.NexusAutoQueueEnabled && arena.CurrentMatch.Type != model.Test {
		go arena.NexusClient.MatchStarted(arena.CurrentMatch.LongName, arena.CurrentMatch.TypeOrder)
	}
}

// Kills the current match or timeout if it is underway, or calls off the countdown to a match.
func (arena *Arena) AbortMatch() error {
	if arena.MatchState == PreMatch || arena.MatchState == PostMatch || arena.MatchState == PostTimeout {
		return fmt.Errorf("cannot abort match when it is not in progress")
	}

	if arena.MatchState == Countdown {
		reason := arena.countdownStopReason()
		if reason == "" {
			reason = "the start was aborted"
		}
		arena.cancelCountdown(reason)
		return nil
	}

	if arena.MatchState == TimeoutActive {
		// Handle by advancing the timeout clock to the end and letting the regular logic deal with it.
		arena.MatchStartTime = time.Now().Add(-time.Second * time.Duration(arena.TimeoutDurationSec))
		return nil
	}

	arena.PlaySound("abort")
	arena.endMatch(true)
	arena.SetAudienceDisplayMode("blank")
	go arena.BlackmagicClient.StopRecording()
	go arena.CompanionClient.SendEvent(partner.EventMatchAbort)
	return nil
}

// handleFieldStop ends the match or the countdown to it while a field stop is pressed. A timeout goes on: its robots are
// disabled already, and a stop that is still pressed, or whose device has a fault, would end every break as it starts.
func (arena *Arena) handleFieldStop(pressed bool) {
	if pressed && !arena.matchAborted && arena.MatchState != TimeoutActive {
		arena.AbortMatch()
	}
}

// Clears out the match and resets the arena state unless there is a match underway.
func (arena *Arena) ResetMatch() error {
	if arena.MatchState != PostMatch && arena.MatchState != PreMatch && arena.MatchState != TimeoutActive {
		return fmt.Errorf("cannot reset match while it is in progress")
	}
	if arena.MatchState != TimeoutActive {
		arena.MatchState = PreMatch
	}
	arena.refreshBusContext()
	arena.closeTeamMatchLogs()
	arena.matchAborted = false
	arena.clearStartGate()
	for _, allianceStation := range arena.AllianceStations {
		allianceStation.Bypass = false
	}
	arena.MuteMatchSounds = false
	return nil
}

// Starts a timeout of the given duration.
func (arena *Arena) StartTimeout(description string, durationSec int) error {
	return arena.startTimeout(description, arena.currentMatchDisplayName(), durationSec)
}

// Starts an ad-hoc timeout of the given duration.
func (arena *Arena) StartAdHocTimeout(description string, nextMatchName string, durationSec int) error {
	return arena.startTimeout(description, nextMatchName, durationSec)
}

// Sets the text shown on timeout displays.
func (arena *Arena) SetTimeoutDisplay(description string, nextMatchName string) {
	arena.breakDescription = description
	arena.breakNextMatchName = nextMatchName
	arena.MatchLoadNotifier.Notify()
}

func (arena *Arena) startTimeout(description string, nextMatchName string, durationSec int) error {
	if arena.MatchState != PreMatch {
		return fmt.Errorf("cannot start timeout while there is a match still in progress or with results pending")
	}

	arena.TimeoutDurationSec = durationSec
	arena.breakDescription = description
	arena.breakNextMatchName = nextMatchName
	arena.MatchLoadNotifier.Notify()
	arena.MatchState = TimeoutActive
	arena.refreshBusContext()
	arena.MatchStartTime = time.Now()
	arena.LastMatchTimeSec = -1
	arena.AllianceStationDisplayMode = "timeout"
	arena.AllianceStationDisplayModeNotifier.Notify()

	if arena.EventSettings.NexusAutoQueueEnabled {
		go arena.NexusClient.BreakStarted(durationSec)
	}

	return nil
}

func (arena *Arena) currentMatchDisplayName() string {
	if arena.CurrentMatch == nil {
		return ""
	}
	name := arena.CurrentMatch.LongName
	if arena.CurrentMatch.NameDetail != "" {
		name += " - " + arena.CurrentMatch.NameDetail
	}
	return name
}

// Updates the audience display screen.
func (arena *Arena) SetAudienceDisplayMode(mode string) {
	if arena.AudienceDisplayMode != mode {
		arena.AudienceDisplayMode = mode
		arena.AudienceDisplayModeNotifier.Notify()
		arena.Obs.AudienceModeChanged(mode)
		if mode == "score" {
			arena.PlaySound("match_result")
			go arena.CompanionClient.SendEvent(partner.EventShowFinalScore)
		} else if mode == "allianceSelection" {
			go arena.CompanionClient.SendEvent(partner.EventAllianceSelection)
		} else if mode == "intro" {
			go arena.CompanionClient.SendEvent(partner.EventMatchPreview)
		} else if mode == "match" {
			go arena.CompanionClient.SendEvent(partner.EventShowOverlay)
		}
	}
}

// Updates the alliance station display screen.
func (arena *Arena) SetAllianceStationDisplayMode(mode string) {
	if arena.AllianceStationDisplayMode != mode {
		arena.AllianceStationDisplayMode = mode
		arena.AllianceStationDisplayModeNotifier.Notify()
	}
}

// Performs a single iteration of checking inputs and timers and setting outputs accordingly to control the
// flow of a match. This is the arena loop's turn with the arena's state: it takes the arena's lock for the pass, so
// unlike the arena's other methods it must be called without it.
func (arena *Arena) Update() {
	arena.LockAs("a pass of the arena loop")
	defer arena.Unlock()
	arena.update()
}

func (arena *Arena) update() {
	arena.readAccessPoint()
	arena.checkBandwidth(time.Now())
	if arena.MatchState == PreMatch {
		arena.applyPendingGame()
	}

	// Work out where in the match we are.
	sendDsPacket := false
	matchStarted := false
	matchTimeSec := arena.MatchTimeSec()
	switch arena.MatchState {
	case Countdown:
		// A stop pressed during the countdown calls the start off: whatever it is about, nobody should be surprised
		// by robots that move. The field stops do the same through AbortMatch, further down.
		if reason := arena.countdownStopReason(); reason != "" {
			arena.cancelCountdown(reason)
			break
		}
		if !arena.advanceCountdown(time.Now()) {
			break
		}
		go arena.CompanionClient.SendEvent(partner.EventMatchStart)
		arena.beginMatch(arena.finishCountdown())
		matchTimeSec = arena.MatchTimeSec()
		sendDsPacket = true
		matchStarted = true
	case InMatch:
		if arena.advancePhases(matchTimeSec) {
			sendDsPacket = true
		}
		if arena.MatchState == PostMatch {
			go arena.BlackmagicClient.StopRecording()
			go arena.CompanionClient.SendEvent(partner.EventMatchEnd)
			// Leave the scores on the screen briefly at the end of the match.
			arena.later(matchEndScoreDwellSec, func() {
				arena.SetAudienceDisplayMode("blank")
			})
			// Configure the network in advance for the next match after a delay.
			arena.later(preLoadNextMatchDelaySec, arena.preLoadNextMatch)
		}
	case TimeoutActive:
		if matchTimeSec >= float64(arena.TimeoutDurationSec) {
			arena.MatchState = PostTimeout

			if arena.EventSettings.NexusAutoQueueEnabled {
				go arena.NexusClient.BreakEnded()
			}

			// Leave the timer on the screen briefly at the end of the timeout period.
			arena.later(matchEndScoreDwellSec, func() {
				arena.SetAudienceDisplayMode("intro")
				arena.SetAllianceStationDisplayMode("match")
			})
		}
	case PostTimeout:
		if matchTimeSec >= float64(arena.TimeoutDurationSec+postTimeoutSec) {
			arena.MatchState = PreMatch
		}
	}

	arena.refreshBusContext()

	// Send a match tick notification if passing an integer second threshold or if the match state or phase changed.
	if int(matchTimeSec) != int(arena.LastMatchTimeSec) || arena.MatchState != arena.lastMatchState ||
		arena.PhaseIndex != arena.lastPhaseIndex {
		arena.MatchTimeNotifier.Notify()
	}

	// Send a packet if at a period transition point or if it's been long enough since the last one.
	msSinceLastDsPacket := int(time.Since(arena.lastDsPacketTime).Seconds() * 1000)
	if sendDsPacket {
		arena.dsRepeatsLeft = dsPacketRepeats
	} else if arena.dsRepeatsLeft > 0 && msSinceLastDsPacket >= dsPacketRepeatMs {
		arena.dsRepeatsLeft--
		sendDsPacket = true
	}
	if sendDsPacket || msSinceLastDsPacket >= dsPacketPeriodMs {
		if msSinceLastDsPacket >= dsPacketWarningMs && arena.lastDsPacketTime.After(time.Time{}) {
			log.Printf("Warning: Long time since last driver station packet: %dms", msSinceLastDsPacket)
		}
		auto, enabled := arena.robotMode()
		arena.sendDsPacket(auto, enabled)
		arena.ArenaStatusNotifier.Notify()
	}
	if matchStarted {
		arena.openMatchRecords()
	}

	// Field devices: their timers and the field actions they asked for, before the stops so that a device stop is
	// handled in the same cycle.
	arena.updateDevices()

	// Handle field sensors/lights/actuators.
	arena.handlePlcInputOutput()

	// A stop, an abort or a bypass reaches the robots now, and not when the next packet happens to be due.
	arena.sendChangedOrders()

	// Every stop also stops what moves on the field, in the same cycle and whatever else is going on.
	arena.updateMotionStop()
	arena.updateBench()

	// Log after PLC input so each sample includes the latest physical DS Ethernet state.
	arena.logTeamSnapshots()

	// Let the game's clock-dependent values catch up, after the PLC so that a field e-stop abort is reflected in the
	// same cycle.
	arena.updateLiveValues()

	// Device outputs read the live values just computed.
	arena.updateDeviceOutputs()

	arena.publishStationStatuses()

	arena.updatePractice(time.Now())

	// Handle the team number / timer displays.
	arena.TeamSigns.Update(arena)

	arena.LastMatchTimeSec = matchTimeSec
	arena.lastMatchState = arena.MatchState
	arena.lastPhaseIndex = arena.PhaseIndex
}

// publishStationStatuses tells the event bus about each station whose driver station, robot or radio link, stops
// or bypass changed since the last time around.
func (arena *Arena) publishStationStatuses() {
	for _, stationIds := range fieldStationIds {
		for _, stationId := range stationIds {
			allianceStation := arena.AllianceStations[stationId]
			status := stationStatus{
				eStop: allianceStation.EStop, aStop: allianceStation.AStop, bypass: allianceStation.Bypass,
			}
			if dsConn := allianceStation.DsConn; dsConn != nil {
				status.driverStation, status.robot = dsConn.DsLinked, dsConn.RobotLinked
				status.radio = dsConn.RadioLinked
			} else if arena.EventSettings.DriverStationsInControl {
				// The driver stations run their robots themselves: the field sees only the robot's radio.
				status.robot = arena.robotConnected(allianceStation)
				status.radio = allianceStation.WifiStatus.RadioLinked
			}
			last := arena.lastStationStatuses[stationId]
			if status == last {
				continue
			}
			arena.lastStationStatuses[stationId] = status

			var changed []string
			for _, field := range []struct {
				name     string
				old, new bool
			}{
				{"driverStation", last.driverStation, status.driverStation},
				{"robot", last.robot, status.robot},
				{"radio", last.radio, status.radio},
				{"eStop", last.eStop, status.eStop},
				{"aStop", last.aStop, status.aStop},
				{"bypass", last.bypass, status.bypass},
			} {
				if field.old != field.new {
					changed = append(changed, field.name)
				}
			}
			team := 0
			if allianceStation.Team != nil {
				team = allianceStation.Team.Id
			}
			arena.Bus.Publish(
				"station.status",
				map[string]any{
					"station": stationId, "team": team, "changed": changed, "driverStation": status.driverStation,
					"robot": status.robot, "radio": status.radio, "eStop": status.eStop, "aStop": status.aStop,
					"bypass": status.bypass,
				},
			)
		}
	}
}

// logTeamSnapshots records one row per station-owned team log at the configured cadence while a match is active.
func (arena *Arena) logTeamSnapshots() {
	matchTimeSec := arena.MatchTimeSec()
	if matchTimeSec <= 0 {
		return
	}

	msSinceLastTeamLog := int(time.Since(arena.lastTeamLogTime).Seconds() * 1000)
	if arena.lastTeamLogTime.After(time.Time{}) && msSinceLastTeamLog < teamLogPeriodMs {
		return
	}

	// Logs are owned by stations, not DS TCP connections, so disconnected stations still get outage rows.
	for stationId, allianceStation := range arena.AllianceStations {
		if allianceStation.TeamMatchLog != nil {
			allianceStation.TeamMatchLog.LogStationSnapshot(matchTimeSec, allianceStation, stationId)
		}
	}
	arena.lastTeamLogTime = time.Now()
}

// readAccessPoint copies what the access point reports about each station's radio link into the stations, when it
// has reported something new.
func (arena *Arena) readAccessPoint() {
	statuses, revision := arena.accessPoint.Snapshot()
	if revision == arena.apRevision {
		return
	}
	arena.apRevision = revision
	for i, stationId := range accessPointStationIds {
		arena.AllianceStations[stationId].WifiStatus = statuses[i]
	}
}

// Loops indefinitely to track and update the arena components.
func (arena *Arena) Run() {
	// Bind the shared driver station UDP socket before any loop sends control packets from it.
	arena.initializeUdpListener()

	// Start other loops in goroutines.
	go arena.listenForDriverStations()
	go arena.listenForDsUdpPackets()
	go arena.accessPoint.Run()
	go arena.Plc.Run()
	go arena.watchGames()

	// A transport that cannot start (a port in use) is reported on the Devices page; the field runs without it.
	if err := arena.Devices.Start(); err != nil {
		log.Printf("%v", err)
	}
	arena.startJournal()
	arena.startWebhooks()
	arena.Bench.Start(context.Background())
	arena.Obs.Start()
	go arena.Robot.Run(context.Background())
	go arena.Batteries.Run(context.Background())
	go arena.noteFieldForRobot()
	go arena.watchRobotLink()
	go arena.watchRobotCheck()

	for {
		// The warning is about the pass's own work. Time spent waiting for the arena's lock is someone else's, and
		// whoever holds it for long is named in the log when it lets go (see Unlock).
		arena.LockAs("a pass of the arena loop")
		loopStartTime := time.Now()
		arena.update()
		arena.letRobotRest()
		loopDuration := time.Since(loopStartTime)
		delay := arena.passDelay()
		arena.Unlock()
		if loopDuration.Milliseconds() > arenaLoopWarningMs {
			log.Printf("Warning: Arena loop iteration took a long time: %dms", loopDuration.Milliseconds())
		}
		if time.Since(arena.lastPeriodicTaskTime).Seconds() >= periodicTaskPeriodSec {
			arena.lastPeriodicTaskTime = time.Now()
			go arena.runPeriodicTasks()
		}

		time.Sleep(delay)
	}
}

// Checks that the given teams are present in the database, allowing team ID 0 which indicates an empty spot.
func (arena *Arena) validateTeams(teamIds ...int) error {
	var missing []int
	for _, teamId := range teamIds {
		if teamId == 0 || slices.Contains(missing, teamId) {
			continue
		}
		team, err := arena.Database.GetTeamById(teamId)
		if err != nil {
			return err
		}
		if team == nil {
			missing = append(missing, teamId)
		}
	}
	if len(missing) > 0 {
		return &TeamsNotListedError{Teams: missing}
	}
	return nil
}

// startTeamMatchLog opens a fresh persisted log for the station's assigned team at match start.
func (allianceStation *AllianceStation) startTeamMatchLog(match *model.Match) error {
	if allianceStation.TeamMatchLog != nil {
		// A previous log can exist after an aborted start or replay; close it before replacing the handle.
		allianceStation.TeamMatchLog.Close()
		allianceStation.TeamMatchLog = nil
	}
	if allianceStation.Team == nil {
		return nil
	}

	teamMatchLog, err := NewTeamMatchLog(allianceStation.Team.Id, match, &allianceStation.WifiStatus)
	if err != nil {
		return err
	}
	allianceStation.TeamMatchLog = teamMatchLog
	return nil
}

// closeTeamMatchLog closes the station-owned match log, if one is active.
func (allianceStation *AllianceStation) closeTeamMatchLog() {
	if allianceStation.TeamMatchLog != nil {
		allianceStation.TeamMatchLog.Close()
		allianceStation.TeamMatchLog = nil
	}
}

// closeTeamMatchLogs closes all station-owned match logs when match ownership is ending.
func (arena *Arena) closeTeamMatchLogs() {
	for _, allianceStation := range arena.AllianceStations {
		allianceStation.closeTeamMatchLog()
	}
}

// Loads a team into an alliance station, cleaning up the previous team there if there is one.
func (arena *Arena) assignTeam(teamId int, station string) error {
	// Reject invalid station values.
	if _, ok := arena.AllianceStations[station]; !ok {
		return fmt.Errorf("Invalid alliance station '%s'.", station)
	}

	// Force the A-stop to be reset by the new team if it is already pressed (if the PLC is enabled).
	arena.AllianceStations[station].aStopReset = !arena.Plc.IsEnabled()

	// An A-stop made before the match belongs to the team that made it, so it does not carry over to a different team.
	// A substitution during the match keeps the A-stop, so that it is not released during the autonomous phases.
	if currentTeam := arena.AllianceStations[station].Team; isBeforeMatch(arena.MatchState) &&
		(currentTeam == nil || currentTeam.Id != teamId) {
		// A physical button that is still held keeps the A-stop.
		arena.AllianceStations[station].AStop = arena.AllianceStations[station].physicalAStop
		arena.AllianceStations[station].PreMatchAStop = false
	}

	// Do nothing if the station is already assigned to the requested team.
	dsConn := arena.AllianceStations[station].DsConn
	if dsConn != nil && dsConn.TeamId == teamId {
		return nil
	}
	if dsConn != nil {
		dsConn.close()
		arena.AllianceStations[station].Team = nil
		arena.AllianceStations[station].DsConn = nil
	}
	arena.AllianceStations[station].closeTeamMatchLog()

	// Leave the station empty if the team number is zero.
	if teamId == 0 {
		arena.AllianceStations[station].Team = nil
		return nil
	}

	// A Driver Station of the team that connected before its match was loaded was told to wait; it is let go now, so
	// that it connects again and is taken into this station.
	arena.waitingDriverStations.release(teamId)

	// Load the team model. If it doesn't exist, enable anonymous operation.
	team, err := arena.Database.GetTeamById(teamId)
	if err != nil {
		return err
	}
	if team == nil {
		team = &model.Team{Id: teamId}
	}

	arena.AllianceStations[station].Team = team
	return nil
}

// Returns the next match of the same type that is currently loaded, or nil if there are no more matches.
func (arena *Arena) getNextMatch(excludeCurrent bool) (*model.Match, error) {
	if arena.CurrentMatch.Type == model.Test {
		return nil, nil
	}

	matches, err := arena.Database.GetMatchesByType(arena.CurrentMatch.Type, false)
	if err != nil {
		return nil, err
	}
	for _, match := range matches {
		if !match.IsComplete() && !(excludeCurrent && match.Id == arena.CurrentMatch.Id) {
			return &match, nil
		}
	}

	// There are no matches left of the same type.
	return nil, nil
}

// Configures the field network for the next match in advance of the current match being scored and committed.
func (arena *Arena) preLoadNextMatch() {
	if arena.MatchState != PostMatch {
		// The next match has already been loaded; no need to do anything.
		return
	}

	nextMatch, err := arena.getNextMatch(true)
	if err != nil {
		log.Printf("Failed to pre-load next match: %s", err.Error())
	}
	if nextMatch == nil {
		return
	}

	teamIds := [6]int{nextMatch.Red1, nextMatch.Red2, nextMatch.Red3, nextMatch.Blue1, nextMatch.Blue2, nextMatch.Blue3}
	if nextMatch.ShouldAllowNexusSubstitution() && arena.EventSettings.NexusEnabled {
		// Attempt to get the match lineup from Nexus for FRC, without holding the arena up while it answers.
		var lineup *[6]int
		nexusClient := arena.NexusClient
		arena.Unlocked(func() {
			lineup, err = nexusClient.GetLineup(nextMatch.TbaMatchKey)
		})
		if arena.MatchState != PostMatch {
			// The next match was loaded while Nexus was answering.
			return
		}
		if err != nil {
			log.Printf("Failed to load lineup from Nexus: %s", err.Error())
		} else {
			teamIds = *lineup
		}
	}

	var teams [6]*model.Team
	for i, teamId := range teamIds {
		if teamId == 0 {
			continue
		}
		if teams[i], err = arena.Database.GetTeamById(teamId); err != nil {
			log.Printf("Failed to get model for Team %d while pre-loading next match: %s", teamId, err.Error())
		}
	}
	arena.setupNetwork(teams, true)
	arena.TeamSigns.SetNextMatchTeams(teamIds)
}

// Enable or disable the team ethernet ports on both SCCs. This talks to the switches, and so runs off the arena's
// lock with what it needs handed to it.
func setSCCEthernetEnabled(managed bool, redSCC, blueSCC *network.SCCSwitch, enabled bool) {
	if managed {
		var wg sync.WaitGroup
		wg.Add(2)

		configureSCC := func(scc *network.SCCSwitch, name string) {
			defer wg.Done()
			err := scc.SetTeamEthernetEnabled(enabled)
			if err != nil {
				log.Printf("Failed to set %s SCC enabled state to %t: %s", name, enabled, err.Error())
			}
		}
		go configureSCC(redSCC, "red")
		go configureSCC(blueSCC, "blue")
		wg.Wait()
	}
}

// Asynchronously reconfigures the networking hardware for the new set of teams.
func (arena *Arena) setupNetwork(teams [6]*model.Team, isPreload bool) {
	if isPreload {
		arena.preloadedTeams = &teams
	} else if arena.preloadedTeams != nil {
		preloadedTeams := *arena.preloadedTeams
		arena.preloadedTeams = nil
		if reflect.DeepEqual(teams, preloadedTeams) {
			// Skip configuring the network; this is the same set of teams that was preloaded.
			return
		}
	}

	// Both talk to hardware and can take seconds. They run on goroutines of their own, with what they need handed to
	// them, so that neither the arena loop nor whoever loaded the match waits for the network. The access point and
	// the switch are configured independently: with a Layer 2 switch the access point routes and gives out the
	// teams' addresses, and nothing configures the switch (see docs/field-network.md).
	if arena.EventSettings.NetworkSecurityEnabled || network.SimulatedAccessPoint != nil {
		accessPoint := &arena.accessPoint
		go func() {
			if err := accessPoint.ConfigureTeamWifi(teams); err != nil {
				log.Printf("Failed to configure team WiFi: %s", err.Error())
			}
		}()
	}
	if switchManaged, sccManaged := arena.EventSettings.SwitchManagementEnabled,
		arena.EventSettings.SCCManagementEnabled; switchManaged || sccManaged {
		networkSwitch, redSCC, blueSCC := arena.networkSwitch, arena.redSCC, arena.blueSCC
		go func() {
			// The station ports are turned off while the switch is reconfigured, and on again afterwards.
			setSCCEthernetEnabled(sccManaged, redSCC, blueSCC, false)
			if switchManaged {
				if err := networkSwitch.ConfigureTeamEthernet(teams); err != nil {
					log.Printf("Failed to configure team Ethernet: %s", err.Error())
				}
			}
			setSCCEthernetEnabled(sccManaged, redSCC, blueSCC, true)
		}()
	}
}

// Returns true if a driver station's address is taken to tell which station it is plugged into. The Layer 3 switch
// gives each station's network the addresses of the team assigned to it, so there it does. Upstream also checks
// when only the access point is configured; here that stays off, as it was for a radio-only field: an access point
// that routes may give out per-team addresses too, but that has not been seen on a field, and a field that works
// without the check should not start telling driver stations they are in the wrong place.
func (arena *Arena) stationCheckEnabled() bool {
	return arena.EventSettings.SwitchManagementEnabled
}

// Returns nil if the match can be started, and an error otherwise.
func (arena *Arena) checkCanStartMatch() error {
	conditions := arena.getStartMatchConditions()
	if len(conditions) > 0 {
		return fmt.Errorf("cannot start match: %s", strings.Join(conditions, "; "))
	}
	return nil
}

// Returns descriptions of all conditions preventing the match from being started.
func (arena *Arena) getStartMatchConditions() []string {
	var conditions []string
	if arena.MatchState != PreMatch {
		conditions = append(
			conditions,
			"a match is still in progress or has results pending",
		)
	}
	if arena.closing {
		conditions = append(conditions, "Galaxia FMS is closing for an update")
	}

	return append(conditions, arena.getReadyConditions()...)
}

// getReadyConditions returns what the field still lacks for a start, whatever is on it now.
func (arena *Arena) getReadyConditions() []string {
	conditions := arena.getAllianceStationStartConditions(arena.activeStationIds()...)
	conditions = append(conditions, arena.preMatchCheckConditions()...)
	conditions = append(conditions, arena.startGateConditions()...)

	if arena.Plc.IsEnabled() {
		if !arena.Plc.IsHealthy() {
			// A PLC address left set on a field without one would block every match: say where it is set.
			conditions = append(conditions, "PLC is not healthy: it does not answer (Settings > PLC > PLC Address; "+
				"leave it empty if this field has no PLC)")
		}
		if arena.Plc.GetFieldEStop() {
			conditions = append(conditions, "field emergency stop is active")
		}
		if !arena.Plc.IsFtaReady() {
			conditions = append(conditions, "FTA ready switch is not active")
		}
		var disconnectedArmorBlocks []string
		for name, status := range arena.Plc.GetArmorBlockStatuses() {
			if !status {
				disconnectedArmorBlocks = append(disconnectedArmorBlocks, name)
			}
		}
		sort.Strings(disconnectedArmorBlocks)
		for _, name := range disconnectedArmorBlocks {
			conditions = append(
				conditions,
				fmt.Sprintf("PLC ArmorBlock %q is not connected", name),
			)
		}
	}

	// Field devices: a stop device that is offline or faulted, a required device that is offline, a field stop.
	// Where the driver stations enable the robots, their own stop panels have left and are not waited for.
	if arena.EventSettings.DriverStationsInControl {
		conditions = append(conditions, arena.Devices.StartConditionsWithoutRobots()...)
	} else {
		conditions = append(conditions, arena.Devices.StartConditions()...)
	}
	conditions = append(conditions, arena.Automation.StartConditions()...)

	return conditions
}

func (arena *Arena) checkAllianceStationsReady(stations ...string) error {
	conditions := arena.getAllianceStationStartConditions(stations...)
	if len(conditions) > 0 {
		return fmt.Errorf("cannot start match: %s", strings.Join(conditions, "; "))
	}
	return nil
}

func (arena *Arena) getAllianceStationStartConditions(stations ...string) []string {
	var eStoppedStations, aStopNotResetStations, disconnectedStations, emptyStations []string
	for _, station := range stations {
		allianceStation := arena.AllianceStations[station]
		if allianceStation.EStop {
			eStoppedStations = append(eStoppedStations, station)
		}
		if !allianceStation.aStopReset {
			aStopNotResetStations = append(aStopNotResetStations, station)
		}
		if !allianceStation.Bypass && !arena.practiceWithoutRobots() && !arena.robotConnected(allianceStation) {
			if allianceStation.Team == nil {
				emptyStations = append(emptyStations, station)
			} else {
				disconnectedStations = append(disconnectedStations, arena.describeMissingRobot(station))
			}
		}
	}

	var conditions []string
	if len(eStoppedStations) > 0 {
		conditions = append(
			conditions,
			fmt.Sprintf("an emergency stop is active (%s)", strings.Join(eStoppedStations, ", ")),
		)
	}
	if len(aStopNotResetStations) > 0 {
		conditions = append(
			conditions,
			fmt.Sprintf(
				"an autonomous stop has not been reset since the previous match (%s)",
				strings.Join(aStopNotResetStations, ", "),
			),
		)
	}
	if len(disconnectedStations) > 0 {
		conditions = append(
			conditions,
			fmt.Sprintf(
				"not all robots are connected or bypassed (%s)",
				strings.Join(disconnectedStations, ", "),
			),
		)
	}
	if len(emptyStations) > 0 {
		conditions = append(
			conditions,
			fmt.Sprintf("stations without a team are not bypassed (%s)", strings.Join(emptyStations, ", ")),
		)
	}
	return conditions
}

// describeMissingRobot says which team's robot is not there and the first thing it lacks, such as "5987 in R1: driver
// station not connected".
func (arena *Arena) describeMissingRobot(stationId string) string {
	text := fmt.Sprintf("%d in %s", arena.AllianceStations[stationId].Team.Id, stationId)
	for _, item := range arena.stationCheck(stationId).Items {
		if !item.Ok {
			return fmt.Sprintf("%s: %s %s", text, strings.ToLower(item.Name), item.Detail)
		}
	}
	return text
}

// robotConnected says whether a station's robot is there for a match. With the driver stations in control Galaxia
// turns them away on purpose, so it can never see the robot through its driver station: the robot counts once the
// access point Galaxia sets up says its radio is linked, or, without that access point, once a team is in the station.
func (arena *Arena) robotConnected(station *AllianceStation) bool {
	if arena.EventSettings.DriverStationsInControl {
		if station.Team == nil {
			return false
		}
		return !arena.EventSettings.NetworkSecurityEnabled || station.WifiStatus.RadioLinked
	}
	return station.DsConn != nil && station.DsConn.RobotLinked
}

// robotOrder is what a driver station is told to do with its robot.
type robotOrder struct {
	auto, enabled, eStop, aStop bool
}

// orderFor returns what the driver station of the given station is to be told, while the field is in the given mode.
func (allianceStation *AllianceStation) orderFor(auto, enabled bool) robotOrder {
	return robotOrder{
		auto: auto,
		enabled: enabled && !allianceStation.EStop && !(auto && allianceStation.AStop) &&
			!allianceStation.Bypass,
		eStop: allianceStation.EStop,
		aStop: allianceStation.AStop,
	}
}

// sendChangedOrders sends the driver stations a packet if any of them was last told something else than what holds
// now, and has it repeated soon.
func (arena *Arena) sendChangedOrders() {
	auto, enabled := arena.robotMode()
	for _, allianceStation := range arena.AllianceStations {
		dsConn := allianceStation.DsConn
		if dsConn == nil {
			continue
		}
		told := robotOrder{auto: dsConn.Auto, enabled: dsConn.Enabled, eStop: dsConn.EStop, aStop: dsConn.AStop}
		if told != allianceStation.orderFor(auto, enabled) {
			arena.sendDsPacket(auto, enabled)
			arena.dsRepeatsLeft = dsPacketRepeats
			arena.ArenaStatusNotifier.Notify()
			return
		}
	}
}

func (arena *Arena) sendDsPacket(auto bool, enabled bool) {
	for stationId, allianceStation := range arena.AllianceStations {
		allianceStation.GameData = arena.stationGameData(stationId)
		dsConn := allianceStation.DsConn
		if dsConn != nil {
			order := allianceStation.orderFor(auto, enabled)
			dsConn.Auto, dsConn.Enabled, dsConn.EStop, dsConn.AStop = order.auto, order.enabled, order.eStop, order.aStop
			err := dsConn.update(arena, allianceStation.GameData)
			if err != nil {
				log.Printf("Unable to send driver station packet for team %d.", allianceStation.Team.Id)
			}
		}
	}
	arena.lastDsPacketTime = time.Now()
}

// Returns the alliance station identifier for the given team, or the empty string if the team is not present
// in the current match.
func (arena *Arena) getAssignedAllianceStation(teamId int) string {
	for station, allianceStation := range arena.AllianceStations {
		if allianceStation.Team != nil && allianceStation.Team.Id == teamId {
			return station
		}
	}

	return ""
}

// stationGameData returns the game-specific string for the driver station at the given station: whatever the
// game's ds_game_data expression gives for it right now, or nothing if the game has none.
func (arena *Arena) stationGameData(stationId string) string {
	expression := arena.Game.Match.DSGameData
	allianceIndex, position, ok := arena.stationPlace(stationId)
	if expression == nil || !ok {
		return ""
	}
	alliance := arena.Game.Alliances.List[allianceIndex]
	team := 0
	if allianceStation := arena.AllianceStations[stationId]; allianceStation.Team != nil {
		team = allianceStation.Team.Id
	}
	// The expression sees the station under the name the game gives it, which is built from the alliance's short
	// code and need not be the name of the physical station.
	station := map[string]any{
		"id": alliance.Short + strconv.Itoa(position), "alliance": alliance.ID, "position": position, "team": team,
	}
	value, err := arena.evalLive(expression, alliance.ID, map[string]any{"station": station})
	if err != nil {
		arena.logExpressionError(expression, "driver station game data", err)
		return ""
	}
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	default:
		return fmt.Sprint(value)
	}
}

// logExpressionError reports an expression of the game that failed, once: the arena evaluates the same ones many
// times a second.
func (arena *Arena) logExpressionError(expression *gamedef.Expr, what string, err error) {
	if !arena.expressionErrorsLogged[expression] {
		arena.expressionErrorsLogged[expression] = true
		log.Printf("Failed to evaluate the %s of game %q (line %d): %v", what, arena.Game.ID, expression.Line, err)
	}
}

// Updates the score given new input information from the field PLC, and actuates PLC outputs accordingly. The stops
// of field devices are handled here too: a station is stopped if the PLC or a device stops it, and either's field
// stop aborts the match.
func (arena *Arena) handlePlcInputOutput() {
	deviceStops := arena.Devices.Stops()
	if arena.EventSettings.DriverStationsInControl {
		deviceStops = arena.Devices.StopsWithoutRobots()
	}
	if !arena.Plc.IsEnabled() {
		// Without a PLC the only physical stops are those of field devices. Stops can still be made in software (the
		// team E-stop displays), so every station's stops are latched and released at the same points as with a PLC.
		arena.handleFieldStop(deviceStops.FieldStop)
		for stationId := range arena.AllianceStations {
			stop := deviceStops.Stations[stationId]
			arena.handleTeamStop(stationId, stop.EStop, stop.AStop)
		}
		return
	}

	// Handle PLC functions that are always active.
	arena.handleFieldStop(arena.Plc.GetFieldEStop() || deviceStops.FieldStop)
	redEStops, blueEStops := arena.Plc.GetTeamEStops()
	redAStops, blueAStops := arena.Plc.GetTeamAStops()
	redEthernets, blueEthernets := arena.Plc.GetEthernetConnected()
	eStops := [fieldAllianceCount][3]bool{redEStops, blueEStops}
	aStops := [fieldAllianceCount][3]bool{redAStops, blueAStops}
	ethernets := [fieldAllianceCount][3]bool{redEthernets, blueEthernets}
	for allianceIndex, stationIds := range fieldStationIds {
		for i, stationId := range stationIds {
			deviceStop := deviceStops.Stations[stationId]
			arena.handleTeamStop(
				stationId, eStops[allianceIndex][i] || deviceStop.EStop, aStops[allianceIndex][i] || deviceStop.AStop,
			)
			arena.AllianceStations[stationId].Ethernet = ethernets[allianceIndex][i]
		}
	}
	arena.Plc.SetAwardsModeLight(arena.AllianceStationDisplayMode == "logo")

	// Handle in-match PLC functions. The stack lights have one lamp for each side of the field.
	redAllianceReady := arena.checkAllianceStationsReady(arena.AllianceStationIds(0)...) == nil
	blueAllianceReady := arena.checkAllianceStationsReady(arena.AllianceStationIds(1)...) == nil

	// Handle the evergreen PLC functions: stack lights, stack buzzer, and field reset light.
	switch arena.MatchState {
	case PreMatch:
		fallthrough
	case TimeoutActive:
		fallthrough
	case PostTimeout:
		// Set the stack light state -- solid alliance color(s) if robots are not connected, solid orange if scores are
		// not input, or blinking green if ready.
		greenStackLight := redAllianceReady && blueAllianceReady && arena.Plc.GetCycleState(2, 0, 2)
		arena.Plc.SetStackLights(!redAllianceReady, !blueAllianceReady, false, greenStackLight)
		arena.Plc.SetStackBuzzer(redAllianceReady && blueAllianceReady)

		// Turn off lights if all teams become ready.
		if redAllianceReady && blueAllianceReady {
			arena.FieldVolunteers = false
			arena.FieldReset = false
			arena.Plc.SetFieldResetLight(false)
			if arena.CurrentMatch.FieldReadyAt.IsZero() {
				arena.CurrentMatch.FieldReadyAt = time.Now()
			}
		}
	case PostMatch:
		if arena.FieldReset {
			arena.Plc.SetFieldResetLight(true)
		}
		scoreReady := arena.RefereeScoreReady() && arena.scoringPanelsReady()
		arena.Plc.SetStackLights(false, false, !scoreReady, false)
	case Countdown, InMatch:
		arena.Plc.SetStackBuzzer(false)
		arena.Plc.SetStackLights(!redAllianceReady, !blueAllianceReady, false, true)
	}
}

func (arena *Arena) ToggleBypass(station string) error {
	if _, ok := arena.AllianceStations[station]; !ok {
		return fmt.Errorf("Invalid alliance station '%s'.", station)
	}
	if arena.Rehearsing() {
		return fmt.Errorf("this is a rehearsal without robots: abort it to use a robot")
	}
	arena.AllianceStations[station].Bypass = !arena.AllianceStations[station].Bypass
	arena.ArenaStatusNotifier.Notify()
	return nil
}

// EStop latches the emergency stop of the given station, as its E-stop button would, while a match is starting or
// running. It stays latched until the match is over.
func (arena *Arena) EStop(station string) error {
	if arena.MatchState != Countdown && arena.MatchState != InMatch {
		return fmt.Errorf("cannot E-stop robot when a match is not in progress")
	}
	if _, ok := arena.AllianceStations[station]; !ok {
		return fmt.Errorf("Invalid alliance station '%s'.", station)
	}
	arena.AllianceStations[station].EStop = true
	arena.ArenaStatusNotifier.Notify()
	return nil
}

// isBeforeMatch reports whether the given match state is before the match (including during and after a timeout),
// when a team can latch or release an A-stop in software.
func isBeforeMatch(state MatchState) bool {
	return state == PreMatch || state == TimeoutActive || state == PostTimeout
}

// autonomousEndIndex returns the index of the last phase of the match's first stretch of autonomous phases, or -1 if
// the game has no autonomous phase.
func (arena *Arena) autonomousEndIndex() int {
	end := -1
	for i, phase := range arena.Game.Match.Phases {
		if phase.Robots == gamedef.RobotsAuto {
			end = i
		} else if end >= 0 {
			break
		}
	}
	return end
}

// autonomousAhead reports whether the match has not yet finished its first stretch of autonomous phases: it has not
// started, it is counting down, or the phase running is one of those phases or one that comes before them. A game
// may put a phase in which robots are disabled before its autonomous one; a robot A-stopped before the match must
// still sit out autonomous.
func (arena *Arena) autonomousAhead() bool {
	if isBeforeMatch(arena.MatchState) || arena.MatchState == Countdown {
		return true
	}
	return arena.MatchState == InMatch && arena.PhaseIndex <= arena.autonomousEndIndex()
}

// AStop latches the autonomous stop of the given station before the match, during the countdown, during a phase that
// comes before the autonomous ones, or during an autonomous phase. One made before the autonomous phases keeps the
// robot disabled for the whole of them: handleTeamStop releases it once they are over.
func (arena *Arena) AStop(station string) error {
	if _, ok := arena.AllianceStations[station]; !ok {
		return fmt.Errorf("Invalid alliance station '%s'.", station)
	}
	inAuto := arena.inAutoPhase()
	if !arena.autonomousAhead() && !inAuto {
		return fmt.Errorf("cannot A-stop robot after the autonomous period")
	}
	allianceStation := arena.AllianceStations[station]
	if !inAuto {
		allianceStation.PreMatchAStop = true
	}
	allianceStation.AStop = true
	arena.ArenaStatusNotifier.Notify()
	return nil
}

// ReleaseAStop releases an A-stop made in software before the match, so that a team can undo it until the match
// starts. An A-stop held by a physical button cannot be released this way.
func (arena *Arena) ReleaseAStop(station string) error {
	if _, ok := arena.AllianceStations[station]; !ok {
		return fmt.Errorf("Invalid alliance station '%s'.", station)
	}
	if !isBeforeMatch(arena.MatchState) {
		return fmt.Errorf("cannot release A-stop once the match has started")
	}
	allianceStation := arena.AllianceStations[station]
	// The physical button and the software latch can both be active at once. Releasing the latch while the button is
	// held would clear the A-stop until the next pass of the arena loop, during which the match could start.
	if allianceStation.physicalAStop || (!allianceStation.PreMatchAStop && allianceStation.AStop) {
		return fmt.Errorf("cannot release an A-stop that is held by the physical button")
	}
	if !allianceStation.PreMatchAStop {
		// Nothing to release.
		return nil
	}
	allianceStation.AStop = false
	allianceStation.PreMatchAStop = false
	arena.ArenaStatusNotifier.Notify()
	return nil
}

func (arena *Arena) handleTeamStop(station string, eStopState, aStopState bool) {
	allianceStation := arena.AllianceStations[station]
	if eStopState {
		allianceStation.EStop = true
	} else if arena.MatchState != InMatch && arena.MatchState != Countdown {
		// Keep the E-stop latched until the match is over. This asks the state rather than the clock: right after
		// the start the clock can still read zero, and a robot stopped then must stay stopped. One made during the
		// countdown is kept until the countdown sees it and calls the start off.
		allianceStation.EStop = false
	}
	if allianceStation.physicalAStop && !aStopState {
		// The physical button always wins over the software A-stop, so letting go of it also releases one made in
		// software before the match. During an autonomous phase the A-stop still stays latched until the phase is over.
		allianceStation.PreMatchAStop = false
	}
	allianceStation.physicalAStop = aStopState
	if aStopState {
		allianceStation.AStop = true
	} else if !arena.inAutoPhase() {
		// Keep the A-stop latched until the autonomous period is over, including one made in software before the
		// match, which is also kept through any phase that comes before the autonomous ones.
		allianceStation.aStopReset = true
		holdPreMatchAStop := allianceStation.PreMatchAStop && arena.autonomousAhead()
		if !holdPreMatchAStop {
			allianceStation.AStop = false
			allianceStation.PreMatchAStop = false
		}
	}
}

// Set the field lights and team signs to purple, if not in a match.
func (arena *Arena) SignalVolunteers() {
	if arena.MatchState != PostMatch && arena.MatchState != PreMatch && arena.MatchState != TimeoutActive {
		// Don't signal volunteers during matches.
		return
	}
	arena.FieldVolunteers = true
	arena.FieldReset = false
	arena.AllianceStationDisplayMode = "signalCount"
	arena.AllianceStationDisplayModeNotifier.Notify()
	arena.Plc.SetFieldResetLight(false)
	arena.Bus.Publish("field.volunteers", nil)
}

// Set the field lights and team signs to green, if not in a match.
func (arena *Arena) SignalReset() {
	if arena.MatchState != PostMatch && arena.MatchState != PreMatch && arena.MatchState != TimeoutActive {
		// Don't signal reset during matches.
		return
	}
	if !arena.FieldReset {
		// Play the audio cue once, even if reset is signaled multiple times.
		arena.PlaySound("field_reset")
	}
	arena.FieldVolunteers = false
	arena.FieldReset = true
	arena.AllianceStationDisplayMode = "fieldReset"
	arena.AllianceStationDisplayModeNotifier.Notify()
	arena.Plc.SetFieldResetLight(true)
	arena.Bus.Publish("field.reset", nil)
}

func (arena *Arena) PlaySound(name string) {
	if !arena.MuteMatchSounds {
		arena.PlaySoundNotifier.NotifyWithMessage(name)
	}
}

func (arena *Arena) positionPostMatchScoreReady(position string) bool {
	numPanels := arena.ScoringPanelRegistry.GetNumPanels(position)
	return numPanels > 0 && arena.ScoringPanelRegistry.GetNumScoreCommitted(position) >= numPanels
}

// scoringPanelsReady reports whether every scoring panel position of the game is staffed and has committed.
func (arena *Arena) scoringPanelsReady() bool {
	for _, panel := range arena.ScoringPanels() {
		if !arena.positionPostMatchScoreReady(panel.ID) {
			return false
		}
	}
	return true
}

func (arena *Arena) checkForUpdatedNexusLineup() {
	if !(arena.EventSettings.NexusEnabled && arena.CurrentMatch.ShouldAllowNexusSubstitution()) {
		return
	}

	if arena.MatchState != PreMatch {
		// Only check for an updated lineup pre-match.
		return
	}

	// Nexus is asked without holding the arena up; if the field moved on meanwhile, its answer is dropped.
	match := arena.CurrentMatch
	var lineup *[6]int
	var err error
	nexusClient := arena.NexusClient
	arena.Unlocked(func() {
		lineup, err = nexusClient.GetLineup(match.TbaMatchKey)
	})
	if arena.CurrentMatch != match || arena.MatchState != PreMatch {
		return
	}
	if err != nil {
		log.Printf("Failed to load lineup from Nexus: %s", err.Error())
		return
	}

	if !arena.CurrentMatch.IsLineupEqual(lineup[0], lineup[1], lineup[2], lineup[3], lineup[4], lineup[5]) {
		log.Printf("Got updated lineup from Nexus, substituting")
		err = arena.SubstituteTeams(lineup[0], lineup[1], lineup[2], lineup[3], lineup[4], lineup[5])
		if err != nil {
			log.Printf("Failed to substitute teams using Nexus lineup: %s", err.Error())
			return
		}
		log.Printf(
			"Successfully updated lineup for match %s from Nexus: %v", arena.CurrentMatch.TbaMatchKey.String(), *lineup,
		)
	}
}

// Performs any actions that need to run at the interval specified by periodicTaskPeriodSec. It runs on a goroutine
// of its own, so it takes the arena's lock.
func (arena *Arena) runPeriodicTasks() {
	// Asked before the lock is taken: a disk that is a shared folder may be slow to answer.
	diskWarning := disk.Warning(model.DataPath("."))
	if database := arena.sharedDatabase.Load(); database != nil {
		arena.findRobotTeam(database)
	}
	arena.Lock()
	defer arena.Unlock()
	arena.setDiskWarning(diskWarning)
	arena.updateEarlyLateMessage()
	arena.purgeDisconnectedDisplays()
	arena.checkForUpdatedNexusLineup()
}

// setDiskWarning keeps what is to be said about the disk, and tells the pages when that changes.
func (arena *Arena) setDiskWarning(warning string) {
	if warning == arena.DiskWarning {
		return
	}
	if warning != "" && arena.DiskWarning == "" {
		log.Print(warning)
	}
	arena.DiskWarning = warning
	arena.ArenaStatusNotifier.Notify()
}

// Handles audience display automation from after score post to next match intro. It runs for a minute or more on a
// goroutine of its own, called without the arena's lock: it sleeps between steps and takes the lock for each one.
// postedMatchName is the long name of the match whose score was posted.
func (arena *Arena) AutomateAudienceDisplay(postedMatchName string) {
	// stillShowing reports whether the audience display is still on the given screen: if someone changed it by
	// hand, the automation stops.
	stillShowing := func(mode string) (showing bool) {
		arena.Do(func() {
			showing = arena.AudienceDisplayMode == mode
		})
		return
	}

	// Show the score for 20 seconds before moving on.
	time.Sleep(20 * time.Second)
	if !stillShowing("score") {
		return
	}

	var isPlayoff bool
	arena.Do(func() {
		isPlayoff = arena.CurrentMatch.Type == model.Playoff
	})
	if isPlayoff {
		time.Sleep(10 * time.Second)
		isFinals := strings.Contains(postedMatchName, "Final") || strings.Contains(postedMatchName, "Overtime")
		if !isFinals {
			arena.Do(func() {
				arena.SetAudienceDisplayMode("bracket")
			})
			time.Sleep(20 * time.Second)
			if !stillShowing("bracket") {
				return
			}
		}
	}

	var noNextMatch, done bool
	arena.Do(func() {
		if arena.MatchState == TimeoutActive {
			arena.SetAudienceDisplayMode("timeout")
			arena.SetAllianceStationDisplayMode("timeout")
			done = true
			return
		}
		noNextMatch = arena.CurrentMatch.Type == model.Test
		if !noNextMatch {
			arena.SetAudienceDisplayMode("intro")
			done = true
		}
	})
	if done {
		return
	}

	// No next match loaded, show the score for longer and then go into awards mode.
	time.Sleep(40 * time.Second)
	arena.Do(func() {
		if arena.AudienceDisplayMode == "score" {
			arena.SetAudienceDisplayMode("logoLuma")
			arena.SetAllianceStationDisplayMode("logo")
		}
	})
}
