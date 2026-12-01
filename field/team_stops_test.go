// Tests of the stops a team makes in software, from the team E-stop display. The match is the default example game's:
// 20 seconds of autonomous, a 3-second pause, then teleop.

package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

// The match times, in seconds, just after the autonomous phase ends and just after the teleop phases begin.
const (
	testPauseSec  = 20.05
	testTeleopSec = 23.05
)

// readyAllStations bypasses every station and marks its A-stop as reset, so that a match can start.
func readyAllStations(arena *Arena) {
	for _, allianceStation := range arena.AllianceStations {
		allianceStation.Bypass = true
		allianceStation.aStopReset = true
	}
}

// startAutoPhase starts the match and runs the arena into its autonomous phase.
func startAutoPhase(t *testing.T, arena *Arena) {
	readyAllStations(arena)
	require.Nil(t, arena.StartMatch())
	arena.Update()
	require.Equal(t, InMatch, arena.MatchState)
	require.True(t, arena.inAutoPhase())
}

func TestEStop(t *testing.T) {
	arena := setupTestArena(t)

	// An E-stop is accepted only while a match is starting or running.
	for _, state := range []MatchState{PreMatch, PostMatch, TimeoutActive, PostTimeout} {
		arena.MatchState = state
		err := arena.EStop("R1")
		if assert.NotNil(t, err, state) {
			assert.Contains(t, err.Error(), "when a match is not in progress")
		}
		assert.False(t, arena.AllianceStations["R1"].EStop)
	}
	arena.MatchState = PreMatch
	startAutoPhase(t, arena)
	assert.Nil(t, arena.EStop("R1"))
	assert.True(t, arena.AllianceStations["R1"].EStop)
	assert.False(t, arena.AllianceStations["R2"].EStop)
	assert.NotNil(t, arena.EStop("R4"))
}

func TestAStop(t *testing.T) {
	arena := setupTestArena(t)
	startAutoPhase(t, arena)

	// An A-stop is accepted during the autonomous phase.
	assert.Nil(t, arena.AStop("R1"))
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
	assert.False(t, arena.AllianceStations["R2"].AStop)
	assert.NotNil(t, arena.AStop("R4"))

	// It stays latched through the autonomous phase, cannot be released then, and is released afterwards.
	arena.handleTeamStop("R1", false, false)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.NotNil(t, arena.ReleaseAStop("R1"))
	assert.True(t, arena.AllianceStations["R1"].AStop)
	runMatchTo(arena, testPauseSec)
	assert.False(t, arena.inAutoPhase())
	assert.False(t, arena.AllianceStations["R1"].AStop)

	// After the autonomous phase, and after the match, it is refused.
	for _, matchTime := range []float64{testPauseSec, testTeleopSec} {
		runMatchTo(arena, matchTime)
		err := arena.AStop("R1")
		if assert.NotNil(t, err, matchTime) {
			assert.Contains(t, err.Error(), "cannot A-stop robot after")
		}
		assert.False(t, arena.AllianceStations["R1"].AStop)
	}
	arena.MatchState = PostMatch
	assert.NotNil(t, arena.AStop("R1"))
}

func TestPreMatchAStop(t *testing.T) {
	arena := setupTestArena(t)

	// An A-stop made before the match stays latched until the match starts, and can be released until then.
	assert.Equal(t, PreMatch, arena.MatchState)
	assert.Nil(t, arena.AStop("R1"))
	arena.handleTeamStop("R1", false, false)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.Nil(t, arena.ReleaseAStop("R1"))
	assert.False(t, arena.AllianceStations["R1"].AStop)
	arena.handleTeamStop("R1", false, false)
	assert.False(t, arena.AllianceStations["R1"].AStop)
	assert.NotNil(t, arena.ReleaseAStop("R4"))

	// A physical A-stop that is let go before the match is still released straight away.
	arena.handleTeamStop("R2", false, true)
	assert.True(t, arena.AllianceStations["R2"].AStop)
	arena.handleTeamStop("R2", false, false)
	assert.False(t, arena.AllianceStations["R2"].AStop)

	// A pre-match A-stop does not carry over to a different team, but stays if the same team is loaded again.
	arena.AllianceStations["R1"].Team = &model.Team{Id: 254}
	assert.Nil(t, arena.AStop("R1"))
	assert.Nil(t, arena.assignTeam(254, "R1"))
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.Nil(t, arena.assignTeam(1114, "R1"))
	assert.False(t, arena.AllianceStations["R1"].AStop)
	arena.handleTeamStop("R1", false, false)
	assert.False(t, arena.AllianceStations["R1"].AStop)
}

func TestPreMatchAStopLatchesThroughAuto(t *testing.T) {
	for _, plcEnabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("plcEnabled=%v", plcEnabled), func(t *testing.T) {
			arena := setupTestArena(t)
			arena.Plc = &FakePlc{isEnabled: plcEnabled, ftaReady: true}
			readyAllStations(arena)

			// A pre-match A-stop does not keep the match from starting, and stays latched through the autonomous
			// phase.
			assert.Nil(t, arena.AStop("R1"))
			arena.Update()
			assert.True(t, arena.AllianceStations["R1"].AStop)
			startAutoPhase(t, arena)
			assert.True(t, arena.AllianceStations["R1"].AStop)
			assert.NotNil(t, arena.ReleaseAStop("R1"))
			arena.Update()
			assert.True(t, arena.AllianceStations["R1"].AStop)
			arena.lastDsPacketTime = time.Unix(0, 0) // Force a DS packet.
			runMatchTo(arena, 19.5)
			assert.True(t, arena.AllianceStations["R1"].AStop)

			// It is released as soon as the autonomous phase ends.
			runMatchTo(arena, testPauseSec)
			assert.False(t, arena.AllianceStations["R1"].AStop)
			assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
		})
	}
}

func TestPreMatchAStopSurvivesTimeout(t *testing.T) {
	arena := setupTestArena(t)
	readyAllStations(arena)

	// A pre-match A-stop stays latched through a timeout and back to the pre-match state.
	assert.Nil(t, arena.AStop("R1"))
	timeoutDurationSec := 9
	assert.Nil(t, arena.StartTimeout("Break 1", timeoutDurationSec))
	arena.Update()
	assert.Equal(t, TimeoutActive, arena.MatchState)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	arena.MatchStartTime = time.Now().Add(-time.Duration(timeoutDurationSec) * time.Second)
	arena.Update()
	assert.Equal(t, PostTimeout, arena.MatchState)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	arena.MatchStartTime = time.Now().Add(-time.Duration(timeoutDurationSec+postTimeoutSec) * time.Second)
	arena.Update()
	assert.Equal(t, PreMatch, arena.MatchState)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.True(t, arena.AllianceStations["R1"].PreMatchAStop)

	// It then stays latched through the autonomous phase and is released at the end of it.
	startAutoPhase(t, arena)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	runMatchTo(arena, testPauseSec)
	assert.False(t, arena.AllianceStations["R1"].AStop)
	assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
}

func TestAStopDuringTimeout(t *testing.T) {
	for _, state := range []MatchState{TimeoutActive, PostTimeout} {
		t.Run(fmt.Sprintf("matchState=%d", state), func(t *testing.T) {
			arena := setupTestArena(t)
			arena.MatchState = state

			// A-stops can be made and released in software during and after a timeout.
			assert.Nil(t, arena.AStop("R1"))
			arena.handleTeamStop("R1", false, false)
			assert.True(t, arena.AllianceStations["R1"].AStop)
			assert.True(t, arena.AllianceStations["R1"].PreMatchAStop)
			assert.Nil(t, arena.ReleaseAStop("R1"))
			assert.False(t, arena.AllianceStations["R1"].AStop)
			assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
			arena.handleTeamStop("R1", false, false)
			assert.False(t, arena.AllianceStations["R1"].AStop)
		})
	}
}

func TestStopsDuringCountdown(t *testing.T) {
	arena := setupTestArena(t)
	useCountdown(arena, model.CountdownGame)
	readyAllStations(arena)
	require.Nil(t, arena.StartMatch())
	require.Equal(t, Countdown, arena.MatchState)

	// An A-stop made during the countdown is latched, cannot be released, and lasts through the autonomous phase.
	assert.Nil(t, arena.AStop("R1"))
	assert.True(t, arena.AllianceStations["R1"].PreMatchAStop)
	arena.handleTeamStop("R1", false, false)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	err := arena.ReleaseAStop("R1")
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "cannot release A-stop once the match has started")
	}
	arena.countdown.goAt = time.Now()
	arena.Update()
	require.Equal(t, InMatch, arena.MatchState)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	runMatchTo(arena, testPauseSec)
	assert.False(t, arena.AllianceStations["R1"].AStop)

	// An E-stop made during the countdown is kept until the countdown sees it, which calls the start off.
	assert.Nil(t, arena.AbortMatch())
	assert.Nil(t, arena.ResetMatch())
	arena.Update()
	readyAllStations(arena)
	require.Nil(t, arena.StartMatch())
	require.Equal(t, Countdown, arena.MatchState)
	assert.Nil(t, arena.EStop("B1"))
	arena.handlePlcInputOutput()
	assert.True(t, arena.AllianceStations["B1"].EStop)
	arena.Update()
	assert.Equal(t, PreMatch, arena.MatchState)
	assert.False(t, arena.AllianceStations["B1"].EStop, "released once the start has been called off")
}

func TestReleasePhysicalAStop(t *testing.T) {
	arena := setupTestArena(t)

	// An A-stop held by the physical button cannot be released in software.
	arena.handleTeamStop("R1", false, true)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	err := arena.ReleaseAStop("R1")
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "held by the physical button")
	}
	assert.True(t, arena.AllianceStations["R1"].AStop)

	// Releasing a station that is not A-stopped does nothing.
	assert.Nil(t, arena.ReleaseAStop("R2"))
	assert.False(t, arena.AllianceStations["R2"].AStop)
}

func TestReleaseAStopWhilePhysicalButtonHeld(t *testing.T) {
	for _, softwareFirst := range []bool{true, false} {
		arena := setupTestArena(t)

		// With both a software A-stop and the physical button active, in either order, the release is refused without
		// waiting for the next pass of the loop, and the A-stop stays on.
		if softwareFirst {
			assert.Nil(t, arena.AStop("R1"))
			arena.handleTeamStop("R1", false, true)
		} else {
			arena.handleTeamStop("R1", false, true)
			assert.Nil(t, arena.AStop("R1"))
		}
		err := arena.ReleaseAStop("R1")
		if assert.NotNil(t, err, softwareFirst) {
			assert.Contains(t, err.Error(), "held by the physical button", softwareFirst)
		}
		assert.True(t, arena.AllianceStations["R1"].AStop, softwareFirst)
		assert.True(t, arena.AllianceStations["R1"].PreMatchAStop, softwareFirst)

		// The physical button always wins, so letting go of it releases the software A-stop too.
		arena.handleTeamStop("R1", false, false)
		assert.False(t, arena.AllianceStations["R1"].AStop, softwareFirst)
		assert.False(t, arena.AllianceStations["R1"].PreMatchAStop, softwareFirst)
		assert.Nil(t, arena.ReleaseAStop("R1"), softwareFirst)

		// A software A-stop made after the button was let go stays latched until it is released in software.
		assert.Nil(t, arena.AStop("R1"))
		arena.handleTeamStop("R1", false, false)
		assert.True(t, arena.AllianceStations["R1"].AStop, softwareFirst)
		assert.Nil(t, arena.ReleaseAStop("R1"), softwareFirst)
		assert.False(t, arena.AllianceStations["R1"].AStop, softwareFirst)
	}
}

func TestPhysicalAStopReleasedDuringAuto(t *testing.T) {
	arena := setupTestArena(t)

	// With both a software A-stop and the physical button active going into the match, letting go of the button during
	// the autonomous phase keeps the A-stop latched until the phase is over, as for the physical button alone.
	assert.Nil(t, arena.AStop("R1"))
	arena.handleTeamStop("R1", false, true)
	startAutoPhase(t, arena)
	arena.handleTeamStop("R1", false, false)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
	runMatchTo(arena, testPauseSec)
	arena.handleTeamStop("R1", false, false)
	assert.False(t, arena.AllianceStations["R1"].AStop)
}

func TestAssignTeamKeepsHeldPhysicalAStop(t *testing.T) {
	arena := setupTestArena(t)
	arena.Database.CreateTeam(&model.Team{Id: 254})

	// A new team clears a software A-stop from before the match, but not one from a physical button that is still held.
	assert.Nil(t, arena.AStop("R1"))
	arena.handleTeamStop("R1", false, true)
	assert.Nil(t, arena.assignTeam(254, "R1"))
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.False(t, arena.AllianceStations["R1"].PreMatchAStop)
}

func TestSubstitutionDuringAutoKeepsAStop(t *testing.T) {
	arena := setupTestArena(t)
	arena.Database.CreateTeam(&model.Team{Id: 254})
	arena.Database.CreateTeam(&model.Team{Id: 1114})
	assert.Nil(t, arena.assignTeam(254, "R1"))
	assert.Nil(t, arena.assignTeam(254, "R2"))

	// A substitution during the autonomous phase does not release an A-stop, whether made before or during the match.
	assert.Nil(t, arena.AStop("R1"))
	startAutoPhase(t, arena)
	assert.Nil(t, arena.AStop("R2"))
	assert.Nil(t, arena.assignTeam(1114, "R1"))
	assert.Nil(t, arena.assignTeam(1114, "R2"))
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.True(t, arena.AllianceStations["R1"].PreMatchAStop)
	assert.True(t, arena.AllianceStations["R2"].AStop)
	arena.handleTeamStop("R1", false, false)
	arena.handleTeamStop("R2", false, false)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.True(t, arena.AllianceStations["R2"].AStop)
}

func TestHandleTeamStopAStop(t *testing.T) {
	// With the physical A-stop let go, a pre-match software A-stop is held before the match and during the countdown,
	// every A-stop is held during the autonomous phase, and all are released otherwise. The match times are those of
	// the default game's phases.
	testCases := []struct {
		name           string
		matchState     MatchState
		matchTimeSec   float64
		preMatchAStop  bool
		wantAStop      bool
		wantLatch      bool
		wantAStopReset bool
	}{
		{"PreMatch", PreMatch, 0, false, false, false, true},
		{"PreMatch", PreMatch, 0, true, true, true, true},
		{"Countdown", Countdown, 0, false, false, false, true},
		{"Countdown", Countdown, 0, true, true, true, true},
		{"Auto", InMatch, 1, false, true, false, false},
		{"Auto", InMatch, 1, true, true, true, false},
		{"Pause", InMatch, testPauseSec, false, false, false, true},
		{"Pause", InMatch, testPauseSec, true, false, false, true},
		{"Teleop", InMatch, testTeleopSec, false, false, false, true},
		{"Teleop", InMatch, testTeleopSec, true, false, false, true},
		{"PostMatch", PostMatch, 0, false, false, false, true},
		{"PostMatch", PostMatch, 0, true, false, false, true},
		{"TimeoutActive", TimeoutActive, 0, false, false, false, true},
		{"TimeoutActive", TimeoutActive, 0, true, true, true, true},
		{"PostTimeout", PostTimeout, 0, false, false, false, true},
		{"PostTimeout", PostTimeout, 0, true, true, true, true},
	}
	for _, physicalAStop := range []bool{false, true} {
		for _, testCase := range testCases {
			name := fmt.Sprintf("%s/preMatchAStop=%v/physical=%v", testCase.name, testCase.preMatchAStop, physicalAStop)
			t.Run(name, func(t *testing.T) {
				arena := setupTestArena(t)
				if testCase.matchState == InMatch {
					startAutoPhase(t, arena)
					setMatchTime(arena, testCase.matchTimeSec)
					arena.advancePhases(testCase.matchTimeSec)
				} else {
					arena.MatchState = testCase.matchState
				}
				allianceStation := arena.AllianceStations["R1"]
				allianceStation.AStop = true
				allianceStation.PreMatchAStop = testCase.preMatchAStop
				allianceStation.aStopReset = false

				arena.handleTeamStop("R1", false, physicalAStop)
				if physicalAStop {
					// A held physical A-stop always stops the robot and leaves the latch and reset state alone.
					assert.True(t, allianceStation.AStop)
					assert.Equal(t, testCase.preMatchAStop, allianceStation.PreMatchAStop)
					assert.False(t, allianceStation.aStopReset)
				} else {
					assert.Equal(t, testCase.wantAStop, allianceStation.AStop)
					assert.Equal(t, testCase.wantLatch, allianceStation.PreMatchAStop)
					assert.Equal(t, testCase.wantAStopReset, allianceStation.aStopReset)
				}
			})
		}
	}
}

func TestSoftwareStopsAreReleased(t *testing.T) {
	for _, plcEnabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("plcEnabled=%v", plcEnabled), func(t *testing.T) {
			arena := setupTestArena(t)
			arena.Plc = &FakePlc{isEnabled: plcEnabled, ftaReady: true}
			startAutoPhase(t, arena)

			// Both stops stay latched while the autonomous phase is running.
			assert.Nil(t, arena.AStop("R1"))
			assert.Nil(t, arena.EStop("B1"))
			arena.Update()
			assert.True(t, arena.AllianceStations["R1"].AStop)
			assert.True(t, arena.AllianceStations["B1"].EStop)

			// The A-stop is released as soon as the autonomous phase ends; the E-stop is not.
			runMatchTo(arena, testPauseSec)
			assert.False(t, arena.AllianceStations["R1"].AStop)
			assert.True(t, arena.AllianceStations["B1"].EStop)
			runMatchTo(arena, testTeleopSec)
			assert.False(t, arena.AllianceStations["R1"].AStop)
			assert.True(t, arena.AllianceStations["B1"].EStop)

			// The E-stop is released once the match is over.
			assert.Nil(t, arena.AbortMatch())
			arena.Update()
			assert.Equal(t, PostMatch, arena.MatchState)
			assert.False(t, arena.AllianceStations["B1"].EStop)
		})
	}
}

func TestPreMatchAStopThroughAPhaseBeforeAuto(t *testing.T) {
	arena := setupTestArena(t)
	dir := useScratchGames(t, arena)
	source := strings.Replace(
		string(model.TestGame("ball-count").Source),
		"  phases:\n",
		"  phases:\n    - { id: intro, name: Intro, duration: 5, robots: disabled }\n",
		1,
	)
	writeGame(t, arena, dir, "ball-count", source)
	selectGame(t, arena, "ball-count", nil)

	// A game may put a phase in which robots are disabled before its autonomous one. An A-stop made before the match
	// is held through it and through the autonomous phase, and one can still be made then.
	assert.Nil(t, arena.AStop("R1"))
	readyAllStations(arena)
	require.Nil(t, arena.StartMatch())
	arena.Update()
	require.Equal(t, "intro", arena.CurrentPhase().ID)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.Nil(t, arena.AStop("R2"))
	runMatchTo(arena, 6)
	require.Equal(t, "auto", arena.CurrentPhase().ID)
	assert.True(t, arena.AllianceStations["R1"].AStop)
	assert.True(t, arena.AllianceStations["R2"].AStop)

	// Both go when the autonomous phase is over.
	runMatchTo(arena, 20.05)
	require.Equal(t, "pause", arena.CurrentPhase().ID)
	assert.False(t, arena.AllianceStations["R1"].AStop)
	assert.False(t, arena.AllianceStations["R2"].AStop)
	assert.NotNil(t, arena.AStop("R1"))
}

func TestDeviceAStopButtonWins(t *testing.T) {
	// A field device's A-stop button is a physical button like the PLC's: it wins over the software A-stop.
	arena := setupTestArena(t)
	require.False(t, arena.Plc.IsEnabled())
	startDevices(t, arena, false)
	box, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "astop-box", Channels: []*device.Channel{
		{ID: "r1", Dir: device.DirIn, Type: device.TypeDigital},
	}})
	require.Nil(t, err)
	require.Nil(t, arena.Devices.Approve("astop-box"))
	bindDevices(t, arena, `
inputs:
  - { id: astop-r1, device: astop-box, channel: r1, action: { field: astop, station: R1 } }
`)
	r1 := arena.AllianceStations["R1"]

	// With the button pressed and a software A-stop, in either order, the software one cannot be released.
	for _, softwareFirst := range []bool{true, false} {
		if softwareFirst {
			assert.Nil(t, arena.AStop("R1"))
			require.Nil(t, box.SetInput("r1", 1))
			arena.Update()
		} else {
			require.Nil(t, box.SetInput("r1", 1))
			arena.Update()
			assert.Nil(t, arena.AStop("R1"))
		}
		err = arena.ReleaseAStop("R1")
		if assert.NotNil(t, err, softwareFirst) {
			assert.Contains(t, err.Error(), "held by the physical button", softwareFirst)
		}
		assert.True(t, r1.AStop, softwareFirst)
		assert.True(t, r1.PreMatchAStop, softwareFirst)

		// Letting go of the button lets go of the software A-stop too.
		require.Nil(t, box.SetInput("r1", 0))
		arena.Update()
		assert.False(t, r1.AStop, softwareFirst)
		assert.False(t, r1.PreMatchAStop, softwareFirst)
	}
}
