package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// automate connects a box with a button, a gate switch, a lamp and a motor, and puts automations in force.
func automate(t *testing.T, arena *Arena, config string) *device.VirtualDevice {
	t.Helper()
	selectGame(t, arena, "ball-count", nil)
	startDevices(t, arena, false)
	box, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "box", Channels: []*device.Channel{
		{ID: "button", Dir: device.DirIn, Type: device.TypeDigital},
		{ID: "gate", Dir: device.DirIn, Type: device.TypeDigital},
		{ID: "lamp", Dir: device.DirOut, Type: device.TypeDigital},
		{ID: "motor", Dir: device.DirOut, Type: device.TypeRelay, Moving: true},
	}})
	require.Nil(t, err)
	require.Nil(t, arena.Devices.Approve("box"))
	require.Nil(t, arena.Devices.AllowMotion())
	// A device says how its inputs are when it connects.
	require.Nil(t, box.SetInput("button", 0))
	problems, err := arena.Automation.Import(arena.Game, "default", []byte(config))
	require.Nil(t, err, "%v", problems)
	passes(arena)
	return box
}

// passes runs the loop until the outputs have been evaluated.
func passes(arena *Arena) {
	for i := 0; i < deviceOutputTicks; i++ {
		arena.Update()
	}
}

func lit(box *device.VirtualDevice, channel string) bool {
	command := box.Output(channel)
	return command != nil && command.V != nil && *command.V == 1
}

func TestAutomationsInAMatch(t *testing.T) {
	arena := setupTestArena(t)
	box := automate(t, arena, `
automations:
  - { id: lamp, when: { event: match.start }, while: "match_state == 'running'",
      steps: [{ output: box/lamp, level: "1", stay: true }] }
  - { id: press, when: { input: box/button, is: pressed }, steps: [{ output: box/motor, level: "1", for: 5 }] }
  - { id: after, when: { event: match.end }, steps: [{ field: volunteers }] }
  - { id: sound, when: { hand: true }, steps: [{ sound: pick_clock }, { field: field_closed }] }
`)
	assert.Contains(t, arena.MatchSounds(), "pick_clock")
	bypassAll(arena)
	require.Nil(t, arena.StartMatch())
	arena.Update()
	passes(arena)
	assert.True(t, lit(box, "lamp"))

	// A press shorter than the time between two looks at the outputs still counts.
	require.Nil(t, box.SetInput("button", 1))
	require.Nil(t, box.SetInput("button", 0))
	passes(arena)
	assert.True(t, lit(box, "motor"))

	runMatchTo(arena, 10000)
	passes(arena)
	assert.False(t, lit(box, "lamp"))
	assert.False(t, lit(box, "motor"))
	passes(arena)
	assert.True(t, arena.FieldVolunteers)

	require.Nil(t, arena.Automation.Run("sound", "David"))
	passes(arena)
	passes(arena)
	assert.False(t, arena.FieldVolunteers)
	assert.Equal(t, automation.LogDone, arena.Automation.Log(1)[0].Kind)
}

func TestFieldCheckKeepsAMatchFromStarting(t *testing.T) {
	arena := setupTestArena(t)
	box := automate(t, arena, `
checks:
  - { id: gate, name: Field gate, that: "inputs['box'].gate == 1", say: the field gate is open }
  - { id: lamp, that: "inputs['box'].button == 1", only_warn: true }
`)
	bypassAll(arena)
	require.Nil(t, box.SetInput("gate", 1))
	passes(arena)
	// What a device says counts once it has been connected for a moment.
	err := arena.StartMatch()
	require.NotNil(t, err)
	assert.Contains(t, err.Error(), "field check: Field gate: device \"box\" is offline or has only just connected")
	time.Sleep(2100 * time.Millisecond)
	passes(arena)
	assert.Nil(t, arena.checkCanStartMatch())

	require.Nil(t, box.SetInput("gate", 0))
	passes(arena)
	assert.EqualError(t, arena.checkCanStartMatch(), "cannot start match: field check: the field gate is open")
	require.Nil(t, arena.Automation.IgnoreCheck("gate", "David", true))
	passes(arena)
	assert.Nil(t, arena.checkCanStartMatch())

	// It counts again for the next match.
	require.Nil(t, arena.LoadTestMatch())
	passes(arena)
	bypassAll(arena)
	assert.NotNil(t, arena.checkCanStartMatch())
}

func TestNextMatchIsReported(t *testing.T) {
	arena := setupTestArena(t)
	automate(t, arena, `
automations:
  - { id: next, name: Next, when: { hand: true }, steps: [{ field: next_match }] }
`)
	require.Nil(t, arena.SetFieldActionHandler(device.ActionNextMatch, func() error { return fmt.Errorf("not now") }))
	require.Nil(t, arena.Automation.Run("next", "David"))
	waitUntil(t, func() bool {
		passes(arena)
		notices := arena.Automation.Status().Notices
		return len(notices) == 1 && notices[0].Text == `"Next" stopped: it could not load the next match: not now`
	}, "the refusal to be told")
}

func TestRehearsalEnablesNoRobot(t *testing.T) {
	arena := setupTestArena(t)
	automate(t, arena, "")
	require.Nil(t, arena.StartRehearsal())
	arena.Update()
	assert.Equal(t, InMatch, arena.MatchState)
	for id, station := range arena.AllianceStations {
		assert.True(t, station.Bypass, id)
	}
	for id, station := range arena.AllianceStations {
		assert.ErrorContains(t, arena.ToggleBypass(id), "rehearsal without robots")
		assert.True(t, station.Bypass, id)
	}
	assert.NotNil(t, arena.StartRehearsal(), "not in the middle of a match")
}

// A rehearsal that was refused can be started once a person did what was missing: trying again forgets nothing.
func TestRehearsalKeepsWhatWasDoneForIt(t *testing.T) {
	arena := setupTestArena(t)
	automate(t, arena, `
checks: [{ id: gate, name: Field gate, that: "inputs['box'].gate == 1", say: the field gate is open }]
`)
	arena.EventSettings.StartGateEnabled = true
	passes(arena)
	require.ErrorContains(t, arena.StartRehearsal(), "start button")
	passes(arena)
	require.Nil(t, arena.PressStartGate())
	require.ErrorContains(t, arena.StartRehearsal(), "field check: ")
	passes(arena)
	require.Nil(t, arena.Automation.IgnoreCheck("gate", "David", true))
	require.Nil(t, arena.StartRehearsal())
	assert.True(t, arena.rehearsing)
	for id, station := range arena.AllianceStations {
		assert.True(t, station.Bypass, id)
	}
}

// The guide for a new field counts a rehearsal that was played to its end, and no other match.
func TestRehearsalPlayedToItsEnd(t *testing.T) {
	arena := setupTestArena(t)
	automate(t, arena, "")
	rehearsed := func() bool {
		info, err := arena.Database.GetFieldInfo()
		require.Nil(t, err)
		return info.Guide.Rehearsed
	}
	require.Nil(t, arena.StartRehearsal())
	arena.Update()
	assert.True(t, arena.Rehearsing())
	require.Nil(t, arena.AbortMatch())
	assert.False(t, arena.Rehearsing())
	assert.False(t, rehearsed(), "it was aborted")

	require.Nil(t, arena.ResetMatch())
	require.Nil(t, arena.StartRehearsal())
	arena.Update()
	arena.MatchStartTime = time.Now().Add(-time.Hour)
	for range 20 {
		arena.Update()
	}
	require.Equal(t, PostMatch, arena.MatchState)
	assert.True(t, rehearsed())
}
