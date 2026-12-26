package field

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

// Every way to stop the field stops what moves on it, in the same pass of the loop.
func TestStopsStopMovingParts(t *testing.T) {
	for _, stop := range []string{"field stop", "station stop", "abort", "stop box lost", "match over"} {
		t.Run(stop, func(t *testing.T) {
			arena := setupTestArena(t)
			selectGame(t, arena, "ball-count", nil)
			startDevices(t, arena, false)
			gate, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "gate", Channels: []*device.Channel{
				{ID: "motor", Dir: device.DirOut, Type: device.TypeRelay, Moving: true},
			}})
			require.Nil(t, err)
			box, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "box", Channels: []*device.Channel{
				{ID: "field", Dir: device.DirIn, Type: device.TypeDigital},
				{ID: "station", Dir: device.DirIn, Type: device.TypeDigital},
			}})
			require.Nil(t, err)
			require.Nil(t, arena.Devices.Approve("gate"))
			require.Nil(t, arena.Devices.Approve("box"))
			bindDevices(t, arena, `
inputs:
  - { id: field, device: box, channel: field, action: { field: field_stop } }
  - { id: station, device: box, channel: station, action: { field: estop, station: B2 } }
`)
			ref := device.ChannelRef{Device: "gate", Channel: "motor"}
			moving := func() bool {
				command := gate.Output("motor")
				return command != nil && command.V != nil && *command.V == 1
			}
			on := 1.0
			bypassAll(arena)
			require.Nil(t, arena.StartMatch())
			arena.Update()
			runMatchTo(arena, 20)
			require.Nil(t, arena.Devices.BorrowOutput(ref, &device.Command{V: &on}))
			assert.False(t, moving(), "nothing moves after a start until a person allows it")
			arena.Devices.ReturnOutput(ref)
			require.Nil(t, arena.Devices.AllowMotion())
			require.Nil(t, arena.Devices.BorrowOutput(ref, &device.Command{V: &on}))
			require.True(t, moving())

			switch stop {
			case "field stop":
				require.Nil(t, box.SetInput("field", 1))
			case "station stop":
				require.Nil(t, box.SetInput("station", 1))
			case "abort":
				require.Nil(t, arena.AbortMatch())
				assert.False(t, moving())
			case "stop box lost":
				require.Nil(t, arena.Devices.Block("box"))
			case "match over":
				runMatchTo(arena, 10000)
				for i := 0; i < deviceOutputTicks+1; i++ {
					arena.Update()
				}
				assert.False(t, moving())
				return
			}
			arena.Update()
			assert.False(t, moving())
			assert.NotNil(t, arena.Devices.MotionLock())
		})
	}
}
