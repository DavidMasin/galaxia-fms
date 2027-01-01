package field

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
	"time"
)

// practiceArena returns an arena with practice of the part set up for team 254, whose robot is connected.
func practiceArena(t *testing.T, part string) *Arena {
	arena := setupTestArena(t)
	addTeams(t, arena, 254)
	arena.EventSettings.CountdownMode = model.CountdownOff
	minutes := 12
	require.Nil(t, arena.SetUpPractice(
		PracticeSetup{Teams: map[string]int{"B2": 254, "R1": 0}, Part: &part, FreeMinutes: &minutes},
	))
	connectRobot(arena, "B2")
	return arena
}

func connectRobot(arena *Arena, station string) {
	arena.AllianceStations[station].DsConn = &DriverStationConnection{
		TeamId: 254, DsLinked: true, RobotLinked: true, BatteryVoltage: 12.4,
		lastPacketTime: time.Now().Add(time.Hour),
	}
}

func startPractice(t *testing.T, arena *Arena) {
	require.Nil(t, arena.StartPractice())
	arena.Update()
	require.Equal(t, InMatch, arena.MatchState)
}

// skipTo moves the clock of the run to so many seconds after its start.
func skipTo(arena *Arena, seconds float64) {
	runMatchTo(arena, arena.phaseStartSec(arena.firstPhase())+seconds)
}

func phaseIndex(arena *Arena, robots string) int {
	for i, phase := range arena.Game.Match.Phases {
		if phase.Robots == robots {
			return i
		}
	}
	return -1
}

func TestPracticeWaitsForItsRobotOnly(t *testing.T) {
	arena := setupTestArena(t)
	assert.Equal(t, "idle", arena.Practice().State)
	assert.ErrorContains(t, arena.StartPractice(), "type the number of the team")
	assert.ErrorContains(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"X9": 254}}), "no station")
	assert.ErrorContains(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"R1": 254, "B1": 254}}),
		"in both B1 and R1")
	part := "nothing"
	assert.ErrorContains(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"R1": 254}, Part: &part}),
		"no part")
	assert.False(t, arena.PracticeLoaded())

	addTeams(t, arena, 254)
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"B2": 254}}))
	assert.Equal(t, []string{"R1", "R2", "R3", "B1", "B3"}, bypassed(arena))
	practice := arena.Practice()
	assert.Equal(t, "waiting", practice.State)
	assert.True(t, practice.RobotsHeld)
	assert.Contains(t, practice.WaitingFor[0], "254 in B2")
	assert.ErrorContains(t, arena.StartPractice(), "254 in B2")

	connectRobot(arena, "B2")
	assert.Equal(t, "ready", arena.Practice().State)
}

func TestPracticeKeepsWhatIsChosenBeforeTheTeam(t *testing.T) {
	arena := setupTestArena(t)
	addTeams(t, arena, 254)
	part, driver := PracticeDriving, "Noa"
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Part: &part}))
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Driver: &driver}))
	practice := arena.Practice()
	assert.Equal(t, "idle", practice.State, "nothing goes on the field without a team")
	assert.Equal(t, part, practice.Part)
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"R1": 254}}))
	practice = arena.Practice()
	assert.Equal(t, "waiting", practice.State)
	assert.Equal(t, [2]string{part, driver}, [2]string{practice.Part, practice.Driver})
	assert.ErrorContains(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{}}), "type the number of the team")
}

func TestPracticeOfOnePart(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	first := phaseIndex(arena, gamedef.RobotsTeleop)
	auto, enabled := arena.robotMode()
	assert.False(t, auto, "the robot is told before the start which mode comes")
	assert.False(t, enabled)
	driving := arena.loadedPart().Seconds
	assert.Equal(t, int(driving), arena.dsSecondsRemaining())
	assert.Equal(t, int(driving), *arena.MatchTimeSnapshot().RemainingSec)

	startPractice(t, arena)
	assert.Equal(t, first, arena.PhaseIndex)
	auto, enabled = arena.robotMode()
	assert.False(t, auto)
	assert.True(t, enabled)
	assert.InDelta(t, driving, arena.modeRemainingSec(), 1)
	assert.InDelta(t, 0, time.Since(arena.CurrentMatch.StartedAt).Seconds(), 1)
	practice := arena.Practice()
	assert.Equal(t, "running", practice.State)
	assert.InDelta(t, 0, practice.ElapsedSec, 1)
	assert.InDelta(t, 0, time.Since(*practice.StartedAt).Seconds(), 1)
	assert.Positive(t, practice.RunId)

	arena.AllianceStations["B2"].DsConn.BatteryVoltage = 10.25
	skipTo(arena, 5)
	require.Nil(t, arena.MarkPractice())
	require.Nil(t, arena.MarkPractice())
	require.Nil(t, arena.UnmarkPractice())
	skipTo(arena, driving+0.1)
	assert.Equal(t, PostMatch, arena.MatchState)
	practice = arena.Practice()
	assert.Equal(t, "over", practice.State)
	require.NotNil(t, practice.LastRun)
	assert.InDelta(t, driving, practice.LastRun.Seconds, 0.2)
	assert.False(t, practice.LastRun.Stopped)
	assert.Equal(t, 10.25, practice.LastRun.MinBattery)
	require.Len(t, practice.LastRun.Marks, 1)
	assert.InDelta(t, 5, practice.LastRun.Marks[0], 0.3)
	assert.ErrorContains(t, arena.MarkPractice(), "no run")
}

func TestEventsDuringARunNameIt(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	events := arena.Bus.Subscribe([]string{"practice.", "test."}, 10)
	startPractice(t, arena)
	run := strconv.Itoa(arena.practice.record.Id)
	arena.Bus.Publish("test.during", nil)
	arena.Do(func() { require.Nil(t, arena.StopPractice()) })
	arena.Bus.Publish("test.after", nil)
	for _, expected := range [][2]string{
		{"practice.started", run}, {"test.during", run}, {"practice.ended", run}, {"test.after", ""},
	} {
		event := <-events.C
		assert.Equal(t, expected, [2]string{event.Type, event.Run})
	}
}

func TestPracticeOfAutonomousEndsWithIt(t *testing.T) {
	arena := practiceArena(t, PracticeAutonomous)
	auto, _ := arena.robotMode()
	assert.True(t, auto)
	startPractice(t, arena)
	auto, enabled := arena.robotMode()
	assert.True(t, auto)
	assert.True(t, enabled)
	skipTo(arena, arena.loadedPart().Seconds+0.1)
	assert.Equal(t, PostMatch, arena.MatchState)
	_, enabled = arena.robotMode()
	assert.False(t, enabled)
}

func TestPracticeOfEveryPhase(t *testing.T) {
	arena := setupTestArena(t)
	for _, part := range arena.PracticeParts(10) {
		t.Run(part.Id, func(t *testing.T) {
			arena := practiceArena(t, part.Id)
			seconds := arena.loadedPart().Seconds
			startPractice(t, arena)
			assert.Equal(t, part.first, arena.PhaseIndex)
			skipTo(arena, seconds-1)
			assert.Equal(t, InMatch, arena.MatchState)
			assert.Equal(t, part.last, arena.PhaseIndex)
			assert.InDelta(t, 1, arena.Practice().RunSec, 0.3)
			skipTo(arena, seconds+0.1)
			assert.Equal(t, PostMatch, arena.MatchState)
		})
	}
}

func TestFreeDrivingEndsByItself(t *testing.T) {
	arena := practiceArena(t, PracticeFree)
	startPractice(t, arena)
	skipTo(arena, 11*60)
	_, enabled := arena.robotMode()
	assert.True(t, enabled)
	assert.InDelta(t, 60, arena.modeRemainingSec(), 1)
	assert.InDelta(t, 60, arena.clock().MatchRemaining, 1)
	skipTo(arena, 12*60+0.1)
	_, enabled = arena.robotMode()
	assert.False(t, enabled)
	assert.Equal(t, PostMatch, arena.MatchState)

	for _, minutes := range []int{0, MaxPracticeFreeMinutes + 1} {
		assert.ErrorContains(t, arena.SetUpPractice(PracticeSetup{FreeMinutes: &minutes}), "from 1 to 15")
	}
}

func TestPracticeAgainWithOnePress(t *testing.T) {
	arena := practiceArena(t, PracticeWholeMatch)
	startPractice(t, arena)
	assert.Equal(t, 0, arena.PhaseIndex)
	assert.Nil(t, arena.MatchTimeSnapshot().RemainingSec, "a whole match goes by the game's own clock")
	driver := "Noa"
	assert.ErrorIs(t, arena.SetUpPractice(PracticeSetup{Driver: &driver}), ErrPracticeRunning)
	assert.ErrorIs(t, arena.NextPractice(), ErrPracticeRunning)
	skipTo(arena, 3)
	require.Nil(t, arena.StopPractice())
	run := arena.Practice().LastRun
	assert.True(t, run.Stopped)
	assert.InDelta(t, 3, run.Seconds, 0.3)

	// What is still counted after the end belongs to the run, and the robot stays connected.
	arena.Score.Result.Alliances[arena.AllianceId(1)].Score = 7
	conn := arena.AllianceStations["B2"].DsConn
	startPractice(t, arena)
	assert.Same(t, conn, arena.AllianceStations["B2"].DsConn)
	runs, err := arena.Database.GetPracticeRuns(254, 0)
	require.Nil(t, err)
	require.Len(t, runs, 2)
	assert.True(t, runs[0].Running)
	assert.Equal(t, 7.0, runs[1].Score[arena.AllianceId(1)])
	assert.Zero(t, arena.practiceScore()[arena.AllianceId(1)])

	// Start is refused for the same reasons as a match's.
	require.Nil(t, arena.StopPractice())
	arena.AllianceStations["B2"].DsConn.RobotLinked = false
	assert.ErrorContains(t, arena.StartPractice(), "254 in B2")
	assert.Equal(t, PreMatch, arena.MatchState)
}

func TestPracticeMakesTheNextRunReadyButDoesNotStartIt(t *testing.T) {
	arena := practiceArena(t, PracticeAutonomous)
	startPractice(t, arena)
	require.Nil(t, arena.StopPractice())
	arena.Update()
	assert.Equal(t, PostMatch, arena.MatchState)
	arena.practice.overAt = time.Now().Add(-practiceOverSec * time.Second)
	arena.Update()
	assert.Equal(t, PreMatch, arena.MatchState)
	assert.True(t, arena.PracticeLoaded())
	arena.Update()
	assert.Equal(t, PreMatch, arena.MatchState)
}

func TestPracticeEndsWhenItsRobotIsStopped(t *testing.T) {
	arena := practiceArena(t, PracticeFree)
	startPractice(t, arena)
	require.Nil(t, arena.EStop("B2"))
	arena.Update()
	assert.Equal(t, PostMatch, arena.MatchState)
	assert.True(t, arena.Practice().LastRun.Stopped)
}

func TestPracticeWithDriverStationsInControlIsAClock(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	arena.AllianceStations["B2"].DsConn = nil
	arena.EventSettings.DriverStationsInControl = true
	arena.EventSettings.NetworkSecurityEnabled = true
	arena.EventSettings.PreMatchCheckRequired = true
	practice := arena.Practice()
	assert.False(t, practice.RobotsHeld)
	assert.Equal(t, "ready", practice.State)
	assert.False(t, practice.Robots[0].Connected)
	startPractice(t, arena)
	skipTo(arena, 4)
	require.Nil(t, arena.StopPractice())
	run := arena.Practice().LastRun
	assert.False(t, run.RobotsHeld)
	assert.Zero(t, run.LinkLostSec)
	assert.Zero(t, run.MinBattery)

	// An ordinary match still waits for the robot's radio.
	require.Nil(t, arena.ResetMatch())
	require.Nil(t, arena.LoadMatch(&model.Match{Type: model.Test, Blue2: 254}))
	assert.ErrorContains(t, arena.StartMatch(), "254 in B2")
}

func TestAnotherMatchTakesPracticeOffTheField(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	match := &model.Match{Type: model.Qualification, ShortName: "Q1", LongName: "Qualification 1", Red1: 254}
	require.Nil(t, arena.Database.CreateMatch(match))
	require.Nil(t, arena.LoadMatch(match))
	assert.False(t, arena.PracticeLoaded())
	assert.Equal(t, 0, arena.firstPhase())
	assert.Equal(t, len(arena.Game.Match.Phases)-1, arena.lastPhase())
	assert.Equal(t, "busy", arena.Practice().State)
	assert.Error(t, arena.StopPractice())

	// Its result is not thrown away for a practice.
	arena.MatchState = PostMatch
	assert.ErrorContains(t, arena.NextPractice(), "not committed")
	arena.MatchState = PreMatch
	require.Nil(t, arena.NextPractice())
	assert.True(t, arena.PracticeLoaded())
	assert.Equal(t, "driving", arena.Practice().Part)
}

func TestPracticeAfterARestartWaitsForAPress(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	startPractice(t, arena)
	path := arena.Database.Path
	require.Nil(t, arena.Database.Close())

	again, err := NewArena(path)
	require.Nil(t, err)
	defer again.Database.Close()
	assert.False(t, again.PracticeLoaded(), "loading would set up the access point")
	assert.Equal(t, "idle", again.Practice().State)
	assert.Equal(t, map[string]int{"B2": 254}, again.Practice().Teams)
	assert.Equal(t, PracticeDriving, again.Practice().Part)
	runs, err := again.Database.GetPracticeRuns(0, 0)
	require.Nil(t, err)
	assert.False(t, runs[0].Running)
	assert.True(t, runs[0].Stopped)
}

func TestScoreInPracticeCountsForThePhase(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	startPractice(t, arena)
	assert.Equal(t, arena.Game.Match.Phases[arena.firstPhase()].ID, arena.clock().Phase)
	assert.Equal(t, scoring.ClockAt(arena.Game, arena.CurrentPhase().ID, 0).MatchTime, arena.phaseStartSec(arena.PhaseIndex))
	assert.Nil(t, arena.gracePhase(), "the phase before was not played, so nothing can still belong to it")
}

func TestPracticeRunCorrections(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	startPractice(t, arena)
	id := arena.practice.record.Id
	driver, note := "  Noa  Levi ", "late\nstart"
	run, err := arena.ChangePracticeRun(id, &driver, &note)
	require.Nil(t, err)
	assert.Equal(t, "Noa Levi", run.Driver)
	assert.Equal(t, "late start", run.Note)
	assert.ErrorIs(t, arena.DeletePracticeRun(id), ErrPracticeRunning)
	assert.ErrorIs(t, arena.ForgetPracticeRuns(), ErrPracticeRunning)
	require.Nil(t, arena.StopPractice())
	assert.Equal(t, "Noa Levi", arena.Practice().LastRun.Driver)
	assert.Equal(t, []string{"Noa Levi"}, arena.Practice().Drivers)
	run, err = arena.ChangePracticeRun(99, &driver, nil)
	assert.Nil(t, run)
	assert.Nil(t, err)
	require.Nil(t, arena.DeletePracticeRun(id))
	assert.Nil(t, arena.Practice().LastRun)
	require.Nil(t, arena.ForgetPracticeRuns())
}

// Start after a run loads the next one first. What keeps a match from starting keeps that start back as well.
func TestStartAfterARunKeepsEveryCheck(t *testing.T) {
	for name, test := range map[string]struct {
		hold func(arena *Arena)
		says string
	}{
		"station E-stop held": {func(arena *Arena) { arena.Plc.(*FakePlc).blueEStops[1] = true }, "emergency stop"},
		"field E-stop held":   {func(arena *Arena) { arena.Plc.(*FakePlc).fieldEStop = true }, "field emergency stop"},
		"A-stop held":         {func(arena *Arena) { arena.Plc.(*FakePlc).blueAStops[1] = true }, "autonomous stop"},
		"start gate":          {func(arena *Arena) { arena.EventSettings.StartGateEnabled = true }, "gate"},
		"closing":             {func(arena *Arena) { arena.closing = true }, "closing for an update"},
		"pre-match check": {func(arena *Arena) {
			arena.EventSettings.PreMatchCheckRequired = true
			arena.AllianceStations["B2"].DsConn.BatteryVoltage = 10
		}, "pre-match check"},
		"robot gone": {
			func(arena *Arena) { arena.AllianceStations["B2"].DsConn.RobotLinked = false }, "254 in B2",
		},
	} {
		t.Run(name, func(t *testing.T) {
			arena := practiceArena(t, PracticeDriving)
			startPractice(t, arena)
			require.Nil(t, arena.StopPractice())
			arena.Plc = &FakePlc{isEnabled: true, ftaReady: true}
			arena.Update()
			test.hold(arena)
			arena.Update()
			require.Equal(t, PostMatch, arena.MatchState)
			assert.ErrorContains(t, arena.StartPractice(), test.says)
			arena.Update()
			assert.Equal(t, PreMatch, arena.MatchState)
		})
	}
}

func TestTheNextRunIsNotMadeReadyWhileAStopIsPressed(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	startPractice(t, arena)
	require.Nil(t, arena.StopPractice())
	arena.Plc = &FakePlc{isEnabled: true, ftaReady: true, blueEStops: [3]bool{false, true}}
	arena.practice.overAt = time.Now().Add(-time.Minute)
	arena.Update()
	arena.Update()
	assert.Equal(t, PostMatch, arena.MatchState)
	arena.Plc.(*FakePlc).blueEStops[1] = false
	arena.Update()
	arena.Update()
	assert.Equal(t, PreMatch, arena.MatchState)
	for station, state := range arena.AllianceStations {
		assert.Equal(t, station != "B2", state.Bypass, station)
	}
}

// A clock was started without a check of any robot, so Galaxia must not come to hold the robots in the middle of it.
func TestGalaxiaDoesNotTakeControlDuringAClock(t *testing.T) {
	arena := practiceArena(t, PracticeDriving)
	arena.EventSettings.CountdownMode = model.CountdownQuick
	require.Nil(t, arena.SetDriverStationsInControl(true))
	require.Nil(t, arena.StartPractice())
	require.Equal(t, Countdown, arena.MatchState)
	assert.ErrorContains(t, arena.SetDriverStationsInControl(false), "stop it first")
	arena.EventSettings.CountdownMode = model.CountdownOff
	require.Nil(t, arena.StopPractice())
	startPractice(t, arena)
	assert.ErrorContains(t, arena.SetDriverStationsInControl(false), "stop it first")
	assert.False(t, arena.Practice().RobotsHeld)
	require.Nil(t, arena.StopPractice())
	require.Nil(t, arena.SetDriverStationsInControl(false))
}

// The next run is made ready by a clock, and nothing on the field may start to move because of that.
func TestMakingTheNextRunReadyMovesNothing(t *testing.T) {
	arena := setupTestArena(t)
	box := automate(t, arena, `
moving_parts: [{ output: box/motor, name: Lift, max_on: 10, during: any }]
automations:
  - { id: raise, when: { event: match.loaded }, steps: [{ output: box/motor, level: "1", for: 5 }] }
`)
	addTeams(t, arena, 254)
	arena.EventSettings.CountdownMode = model.CountdownOff
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Teams: map[string]int{"B2": 254}}))
	connectRobot(arena, "B2")
	startPractice(t, arena)
	require.Nil(t, arena.StopPractice())
	passes(arena)
	require.NotNil(t, arena.Devices.MotionLock())
	before := arena.Automation.Status().Automations[0].Count
	arena.practice.overAt = time.Now().Add(-time.Minute)
	passes(arena)
	passes(arena)
	require.Equal(t, PreMatch, arena.MatchState)
	assert.NotNil(t, arena.Devices.MotionLock())
	assert.False(t, lit(box, "motor"))
	raise := arena.Automation.Status().Automations[0]
	assert.Equal(t, before+1, raise.Count, "the load asked for it")
	assert.Contains(t, raise.LastText, "may not move")
}

// stopPanelArena is a field ready for practice at B2 with the stop panel of the driver station app there.
func stopPanelArena(t *testing.T) (*Arena, func() *device.VirtualDevice) {
	arena := practiceArena(t, PracticeDriving)
	startDevices(t, arena, false)
	connect := func() *device.VirtualDevice {
		panel, err := arena.DeviceVirtual.Connect(&device.Manifest{
			Proto: 1, ID: "ds-galaxia", Name: "Driver station stop panel", Firmware: device.DriverStationPanelFirmware,
			Channels: []*device.Channel{
				{ID: "estop", Dir: device.DirIn, Type: device.TypeDigital},
				{ID: "astop", Dir: device.DirIn, Type: device.TypeDigital},
			},
		})
		require.Nil(t, err)
		return panel
	}
	// Known beforehand: a panel let in only now may drop its connection for a few seconds without a fault.
	_, err := arena.Devices.CreateDevice("ds-galaxia", "Driver station stop panel")
	require.Nil(t, err)
	panel := connect()
	bindDevices(t, arena, `
inputs:
  - { id: ds-galaxia-estop, device: ds-galaxia, channel: estop, action: { field: estop, station: B2 } }
  - { id: ds-galaxia-astop, device: ds-galaxia, channel: astop, action: { field: astop, station: B2 } }
`)
	require.Nil(t, arena.Devices.SetRequired("ds-galaxia", true))
	arena.Update()
	require.Empty(t, arena.getReadyConditions())
	panel.Disconnect()
	arena.Update()
	return arena, connect
}

// In normal mode the driver station app takes its stop panel out of Galaxia, so the clock must not wait for it.
func TestAClockDoesNotWaitForTheStopPanelThatLeft(t *testing.T) {
	arena, connect := stopPanelArena(t)
	arena.EventSettings.CountdownMode = model.CountdownQuick
	require.Nil(t, arena.SetDriverStationsInControl(true))
	arena.Update()
	assert.Equal(t, "ready", arena.Practice().State, "%v", arena.Practice().WaitingFor)
	require.Nil(t, arena.StartPractice())
	arena.Update()
	assert.Equal(t, Countdown, arena.MatchState, "the panel's fault does not call the countdown off either")
	require.Nil(t, arena.StopPractice())

	arena.EventSettings.CountdownMode = model.CountdownOff
	startPractice(t, arena)
	assert.False(t, arena.AllianceStations["B2"].EStop)
	require.Nil(t, arena.StopPractice())
	require.Nil(t, arena.NextPractice())

	// A panel that is there after all, and pressed, is a stop like any other.
	panel := connect()
	require.Nil(t, panel.SetInput("estop", 1))
	arena.Update()
	assert.ErrorContains(t, arena.StartPractice(), "an emergency stop is active (B2)")
}

// Where Galaxia holds the robots a start waits for the stop panel, whatever a clock did before.
func TestAStartWaitsForTheStopPanelWhereGalaxiaHoldsTheRobots(t *testing.T) {
	arena, connect := stopPanelArena(t)
	blocked := func() {
		t.Helper()
		err := arena.StartPractice()
		assert.ErrorContains(t, err, "is offline")
		assert.ErrorContains(t, err, "has a fault (it disconnected)")
		assert.ErrorContains(t, err, "required device ds-galaxia")
		assert.Equal(t, PreMatch, arena.MatchState)
	}
	blocked()

	// Neither a clock that is being counted down to nor one that runs is carried over.
	require.Nil(t, arena.SetDriverStationsInControl(true))
	arena.Update()
	startPractice(t, arena)
	assert.ErrorContains(t, arena.SetDriverStationsInControl(false), "stop it first")
	require.Nil(t, arena.StopPractice())
	require.Nil(t, arena.NextPractice())
	arena.EventSettings.CountdownMode = model.CountdownQuick
	require.Nil(t, arena.StartPractice())
	assert.ErrorContains(t, arena.SetDriverStationsInControl(false), "stop it first")
	require.Nil(t, arena.StopPractice())

	// A clock that was ready to start is not ready any more, before and after the next pass of the loop.
	require.Nil(t, arena.SetDriverStationsInControl(false))
	blocked()
	arena.Update()
	blocked()
	assert.True(t, arena.AllianceStations["B2"].EStop)

	// An ordinary match waits as well, and the panel's return alone does not clear its fault.
	require.Nil(t, arena.LoadMatch(&model.Match{Type: model.Test, Blue2: 254}))
	assert.ErrorContains(t, arena.StartMatch(), "is offline")
	require.Nil(t, arena.NextPractice())
	connect()
	arena.Update()
	assert.ErrorContains(t, arena.StartPractice(), "has a fault (it disconnected)")
	require.Nil(t, arena.Devices.ClearFaults("ds-galaxia"))
	connectRobot(arena, "B2")
	arena.Update()
	assert.Empty(t, arena.getReadyConditions())
}
