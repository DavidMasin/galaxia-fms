package field

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestStartGate(t *testing.T) {
	arena := setupTestArena(t)
	bypassAll(arena)
	// No device is bound here, so the condition says where to bind one (see TestStartGateDevices for the bound case).
	gateCondition := "the start button is required (Settings > Field), but no device input is bound to start_gate " +
		"or start_match (Setup > Bindings)"

	// Off by default: nothing to press, and a press is refused.
	assert.NotContains(t, arena.getStartMatchConditions(), gateCondition)
	assert.EqualError(t, arena.PressStartGate(), "the start button is not turned on (Settings > Field)")

	// On: the match waits for the button.
	arena.EventSettings.StartGateEnabled = true
	assert.Contains(t, arena.getStartMatchConditions(), gateCondition)
	assert.NotNil(t, arena.StartMatch())
	assert.Equal(t, PreMatch, arena.MatchState)

	// A press lets it start, and loading another match takes the press back.
	require.Nil(t, arena.PressStartGate())
	assert.Empty(t, arena.getStartMatchConditions())
	require.Nil(t, arena.LoadTestMatch())
	assert.Contains(t, arena.getStartMatchConditions(), gateCondition)

	// A press is used up by the start, and does not count during the match.
	require.Nil(t, arena.PressStartGate())
	require.Nil(t, arena.StartMatch())
	assert.False(t, arena.StartGatePressed)
	arena.Update()
	assert.Equal(t, InMatch, arena.MatchState)
	assert.EqualError(t, arena.PressStartGate(), "the start button counts only before a match")
	require.Nil(t, arena.AbortMatch())
	arena.Update()
	require.Nil(t, arena.ResetMatch())
	assert.Contains(t, arena.getStartMatchConditions(), gateCondition)

	// A press before a reset does not outlast it.
	require.Nil(t, arena.PressStartGate())
	require.Nil(t, arena.ResetMatch())
	assert.False(t, arena.StartGatePressed)
}

func TestStartGateDevices(t *testing.T) {
	arena := setupTestArena(t)
	startDevices(t, arena, false)
	box, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "table", Channels: []*device.Channel{
		{ID: "gate", Dir: device.DirIn, Type: device.TypeDigital},
		{ID: "start", Dir: device.DirIn, Type: device.TypeDigital},
		{ID: "lamp", Dir: device.DirOut, Type: device.TypeDigital},
	}})
	require.Nil(t, err)
	require.Nil(t, arena.Devices.Approve("table"))
	bindDevices(t, arena, `
inputs:
  - { id: gate, device: table, channel: gate, action: { field: start_gate } }
  - { id: start, device: table, channel: start, action: { field: start_match } }
outputs:
  - { id: lamp, device: table, channel: lamp, when: "start_gate.on && !start_gate.pressed" }
`)
	press := func(channel string) {
		require.Nil(t, box.SetInput(channel, 1))
		require.Nil(t, box.SetInput(channel, 0))
	}
	update := func() {
		for i := 0; i < deviceOutputTicks; i++ {
			arena.Update()
		}
	}
	lampOn := func() bool {
		command := box.Output("lamp")
		return command != nil && command.V != nil && *command.V == 1
	}
	bypassAll(arena)
	arena.EventSettings.StartGateEnabled = true
	update()
	assert.True(t, lampOn(), "the lamp shows the button is waited on")
	assert.Contains(t, arena.getStartMatchConditions(), "the start button on the field has not been pressed")

	// The gate input arms the match without starting it; the operator still starts it.
	press("gate")
	arena.Update()
	assert.True(t, arena.StartGatePressed)
	assert.Equal(t, PreMatch, arena.MatchState)
	update()
	assert.False(t, lampOn())
	require.Nil(t, arena.StartMatch())
	arena.Update()
	assert.Equal(t, InMatch, arena.MatchState)
	require.Nil(t, arena.AbortMatch())
	arena.Update()
	require.Nil(t, arena.ResetMatch())
	bypassAll(arena)

	// A start button on the field counts as a press of the gate and starts the match.
	press("start")
	arena.Update()
	arena.Update()
	assert.Equal(t, InMatch, arena.MatchState)
}
