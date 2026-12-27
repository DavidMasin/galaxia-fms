package automation

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

var motorOn, lampOn = 1.0, 1.0

// oldMotor connects a board whose program does not say that its motor moves anything.
func (h *harness) oldMotor() func() bool {
	h.t.Helper()
	manifest := testManifest()
	for _, channel := range manifest.Channels {
		channel.Moving = false
	}
	h.box.Disconnect()
	virtual := device.NewVirtualTransport()
	require.Nil(h.t, h.devices.AddTransport(virtual))
	box, err := virtual.Connect(manifest)
	require.Nil(h.t, err)
	h.box = box
	return func() bool { return h.on("motor") }
}

func (h *harness) ask() {
	require.Nil(h.t, h.devices.BorrowOutput(
		device.ChannelRef{Device: "box", Channel: "motor"}, &device.Command{V: &motorOn}))
	require.Nil(h.t, h.devices.BorrowOutput(
		device.ChannelRef{Device: "box", Channel: "lamp"}, &device.Command{V: &lampOn}))
}

// A relay that a person marked as a moving part is one from the first moment after the FMS starts, before the
// automations have been read, and also when what else is stored with it cannot be read.
func TestS2MarkedPartsAreGuardedFromTheStart(t *testing.T) {
	for name, stored := range map[string]string{
		"readable":             "moving_parts: [{ output: box/motor }]",
		"from a newer Galaxia": "moving_parts: [{ output: box/motor, newer: 1 }]\nsomething_newer: 5",
		"not readable at all":  "moving_parts: 5",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			moving := h.oldMotor()
			require.Nil(t, h.db.SaveAutomationSet(everyGame, 1, stored))
			h.ask()
			assert.False(t, moving(), "not read yet")
			assert.False(t, h.on("lamp"), "it may be a moving part too")

			err := h.engine.Reload(h.game)
			h.tick()
			assert.False(t, moving(), "a board that does not turn it off by itself moves it only by hand")
			switch name {
			case "readable":
				require.Nil(t, err)
				assert.True(t, h.on("lamp"))
			case "from a newer Galaxia":
				require.NotNil(t, err)
				assert.True(t, h.on("lamp"), "what moves is known, so that the lamps work")
			default:
				require.ErrorContains(t, err, "stay off")
				assert.False(t, h.on("lamp"))
				assert.NotEmpty(t, h.engine.StartConditions())
			}
		})
	}
}

// The parts of another field profile are known before one of its relays is switched on.
func TestS2MarkedPartsOfAnotherProfile(t *testing.T) {
	h := newHarness(t)
	moving := h.oldMotor()
	h.load("moving_parts: []")
	profile := model.FieldProfile{Name: "gym"}
	require.Nil(t, h.db.CreateFieldProfile(&profile))
	require.Nil(t, h.db.SaveAutomationSet(everyGame, profile.Id, "moving_parts: [{ output: box/motor }]"))
	h.devices.SetProfile("gym")
	h.ask()
	assert.False(t, moving())
	h.tick()
	assert.Eventually(t, func() bool { return h.on("lamp") }, 2*time.Second, 5*time.Millisecond)
	h.tick()
	assert.False(t, moving())
}

func TestHoldingAMotorIsWarnedAbout(t *testing.T) {
	warned := func(offline string) bool {
		manifest := &device.Manifest{Proto: 1, ID: "arm", Channels: []*device.Channel{
			{ID: "out", Dir: device.DirOut, Type: device.TypePWM, Moving: true, Offline: offline},
		}}
		prog := compile(&Config{MovingParts: []*MovingPart{{Output: "arm/out", OnStop: device.OnStopHold}}},
			Environment{Manifests: map[string]*device.Manifest{"arm": manifest}})
		return len(prog.problems) > 0
	}
	assert.True(t, warned(""), "a motor on a pwm output would run on")
	assert.False(t, warned(device.OfflineKeep), "a servo")
}
