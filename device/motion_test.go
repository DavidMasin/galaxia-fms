package device

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func motor(id string) *Channel {
	return &Channel{ID: id, Dir: DirOut, Type: TypeRelay, Name: "Gate " + id, Moving: true}
}

func level(dev *VirtualDevice, channel string) float64 {
	if command := dev.Output(channel); command != nil && command.V != nil {
		return *command.V
	}
	return 0
}

// tick moves the clock and evaluates the outputs, as the arena does twenty times a second.
func (h *harness) tick(d time.Duration, phase string) {
	h.t.Helper()
	h.clock.Advance(d)
	h.m.SetMatch(MatchInfo{Running: phase != "", Phase: phase, Scoring: phase != ""})
	h.m.UpdateOutputs(h.snapshot(phase, 1))
}

const alwaysOpen = `
outputs:
  - { id: gate, device: gate, channel: open, when: "true" }
`

func TestMovingPartRepeatsWithATimeout(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"), output("lamp", TypeRelay))
	h.bind(alwaysOpen + `  - { id: lamp, device: gate, channel: lamp, when: "true" }`)
	for i := 0; i < 20; i++ {
		h.tick(50*time.Millisecond, "teleop")
	}
	var moves, lamps int
	for _, sent := range gate.History() {
		if sent.Channel == "lamp" {
			lamps++
			assert.Zero(t, sent.Command.TTL)
			continue
		}
		moves++
		assert.Equal(t, 1000, sent.Command.TTL)
		assert.True(t, sent.Command.Transient, "a broker must not keep it for a device that restarts")
	}
	assert.Equal(t, 1, lamps)
	assert.Equal(t, 4, moves, "told again every 250 ms")

	// A device that connects is not told to move.
	assert.NotContains(t, h.m.OutputsOf("gate"), "open")
	assert.Contains(t, h.m.OutputsOf("gate"), "lamp")
}

func TestMovingPartStops(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"), output("lamp", TypeRelay))
	h.bind(alwaysOpen + `  - { id: lamp, device: gate, channel: lamp, when: "true" }`)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(gate, "open"))

	// The stop acts at once, without waiting for the outputs to be evaluated, and only on what moves.
	h.m.SetMotionStop("the field stop is pressed")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Equal(t, 1.0, level(gate, "lamp"))
	assert.ErrorContains(t, h.m.AllowMotion(), "the field stop is pressed")
	assert.True(t, h.m.MotionLock().Active)

	// Letting go of the button does not start it again, and neither does allowing movement, though the binding still
	// asks for it: it has to be asked anew.
	h.m.SetMotionStop("")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	require.Nil(t, h.m.AllowMotion())
	assert.Nil(t, h.m.MotionLock())
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Contains(t, h.m.MovingParts()[0].Blocked, "when everything was stopped")

	ref := ChannelRef{Device: "gate", Channel: "open"}
	h.bind("outputs:\n  - { id: gate, device: gate, channel: open, when: \"phase == 'teleop'\" }")
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(gate, "open"))

	// The end of the match, and the field being marked safe to enter, stop it too.
	h.tick(50*time.Millisecond, "")
	assert.Equal(t, 0.0, level(gate, "open"))
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ref, During: MoveAnyTime}})
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "")
	assert.Equal(t, 1.0, level(gate, "open"))
	snapshot := h.snapshot("", 0)
	snapshot.FieldReset = true
	h.m.UpdateOutputs(snapshot)
	assert.Equal(t, 0.0, level(gate, "open"))
}

func TestMovingPartLimits(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"), motor("close"))
	open, shut := ChannelRef{Device: "gate", Channel: "open"}, ChannelRef{Device: "gate", Channel: "close"}
	h.m.SetMovingParts([]MovingPart{
		{ChannelRef: open, MaxOn: 2 * time.Second, MinOff: time.Second, NeverOne: []ChannelRef{shut}},
	})
	on := number(1)
	require.Nil(t, h.m.BorrowOutput(open, &Command{V: on}))
	require.Nil(t, h.m.BorrowOutput(shut, &Command{V: on}))
	assert.Equal(t, 1.0, level(gate, "open"))
	assert.Equal(t, 0.0, level(gate, "close"), "the two never move together")

	// It stops after its longest time, and stays still until it is let go of.
	h.tick(2100*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Equal(t, 1, len(h.eventsOf("motion.limit")))
	h.tick(5*time.Second, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	h.m.ReturnOutput(shut)
	h.m.ReturnOutput(open)
	require.Nil(t, h.m.BorrowOutput(open, &Command{V: on}))
	assert.Equal(t, 1.0, level(gate, "open"))

	// It rests between two movements.
	h.m.ReturnOutput(open)
	h.clock.Advance(500 * time.Millisecond)
	require.Nil(t, h.m.BorrowOutput(open, &Command{V: on}))
	assert.Equal(t, 0.0, level(gate, "open"))
	h.tick(600*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(gate, "open"))
}

func TestMovingPartDeviceGoesAway(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.bind(alwaysOpen)
	h.clock.Advance(approvalReconnectGrace)
	h.tick(50*time.Millisecond, "teleop")
	gate.Disconnect()
	h.tick(50*time.Millisecond, "teleop")
	gate = h.connect("gate", motor("open"))
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"), "it does not start by itself when its device comes back")
}

func TestHoldMoving(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"), output("lamp", TypeRelay))
	ref := ChannelRef{Device: "gate", Channel: "open"}
	h.tick(50*time.Millisecond, "")
	require.Nil(t, h.m.HoldMoving(ref, 1), "a person may move it between matches")
	assert.Equal(t, 1.0, level(gate, "open"))
	h.tick(300*time.Millisecond, "")
	assert.Equal(t, 1.0, level(gate, "open"))
	h.tick(500*time.Millisecond, "")
	assert.Equal(t, 0.0, level(gate, "open"), "no word from the button: it stops")

	require.Nil(t, h.m.HoldMoving(ref, 1))
	require.Nil(t, h.m.HoldMoving(ref, 0))
	assert.Equal(t, 0.0, level(gate, "open"))

	// Holding on through a stop does not start it again.
	require.Nil(t, h.m.HoldMoving(ref, 1))
	h.m.SetMotionStop("an emergency stop is pressed (R1)")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.ErrorContains(t, h.m.HoldMoving(ref, 1), "an emergency stop is pressed")
	h.m.SetMotionStop("")
	assert.ErrorContains(t, h.m.HoldMoving(ref, 1), "until somebody allows them")
	require.Nil(t, h.m.AllowMotion())
	assert.Error(t, h.m.HoldMoving(ref, 1))
	assert.Equal(t, 0.0, level(gate, "open"))
	require.Nil(t, h.m.HoldMoving(ref, 0))
	require.Nil(t, h.m.HoldMoving(ref, 1))

	assert.Error(t, h.m.HoldMoving(ChannelRef{Device: "gate", Channel: "lamp"}, 1))
	assert.ErrorContains(t, h.m.TestOutput(ref, &Command{V: number(1)}), "moving part")
}

// A servo has no safe zero: a stop freezes it where it is.
func TestMovingPartThatHolds(t *testing.T) {
	h := newHarness(t)
	arm := h.connect("arm", &Channel{ID: "servo", Dir: DirOut, Type: TypePWM, Moving: true})
	ref := ChannelRef{Device: "arm", Channel: "servo"}
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ref, OnStop: OnStopHold}})
	require.Nil(t, h.m.BorrowOutput(ref, &Command{V: number(0.7)}))
	assert.Equal(t, 0.7, level(arm, "servo"))
	h.m.SetMotionStop("the field stop is pressed")
	assert.Equal(t, 0.7, level(arm, "servo"))
	require.Nil(t, h.m.BorrowOutput(ref, &Command{V: number(0.1)}))
	assert.Equal(t, 0.7, level(arm, "servo"))
}

// Holding a relay where it is would keep its motor running, so that a stop turns it off whatever was chosen.
func TestMovingRelayNeverHolds(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	ref := ChannelRef{Device: "gate", Channel: "open"}
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ref, OnStop: OnStopHold}})
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(gate, "open"))
	h.m.SetMotionStop("the field stop is pressed")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Equal(t, OnStopOff, h.m.MovingParts()[0].OnStop)
}

func TestMotionLockNamesTheStopThatHolds(t *testing.T) {
	h := newHarness(t)
	h.m.StopMotion("Galaxia has just started")
	assert.False(t, h.m.MotionLock().Active)
	h.m.SetMotionStop("the field stop is pressed")
	assert.Equal(t, "the field stop is pressed", h.m.MotionLock().Reason)
	assert.True(t, h.m.MotionLock().Active)
	assert.NotNil(t, h.m.AllowMotion())
	h.m.SetMotionStop("")
	require.Nil(t, h.m.AllowMotion())
	assert.Nil(t, h.m.MotionLock())
}

// A board that does not turn a part off by itself when it loses the FMS moves it only in a person's hand.
func TestMovingPartWithoutTimeout(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", output("open", TypeRelay))
	ref := ChannelRef{Device: "gate", Channel: "open"}
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ref, Name: "Gate"}})
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Contains(t, h.m.MotionBlocked(ref), "only while a person holds")
	require.Nil(t, h.m.HoldMoving(ref, 1))
	assert.Equal(t, 1.0, level(gate, "open"))
}

func TestBorrowedOutputsAndAllOff(t *testing.T) {
	h := newHarness(t)
	lamp := h.connect("lamp", output("strip", TypeLEDStrip), output("horn", TypeSound), digital("button"))
	h.bind(`
outputs:
  - { id: strip, device: lamp, channel: strip, look: { p: solid, c: ["#0000ff"] } }
`)
	ref := ChannelRef{Device: "lamp", Channel: "strip"}
	h.tick(50*time.Millisecond, "teleop")
	require.Nil(t, h.m.BorrowOutput(ref, &Command{P: PatternSolid, C: []string{"#ffffff"}}))
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, []string{"#ffffff"}, lamp.Output("strip").C, "the binding goes on underneath")
	h.m.ReturnOutput(ref)
	assert.Equal(t, []string{"#0000ff"}, lamp.Output("strip").C)

	h.m.SetOutputsOff(true)
	assert.Nil(t, lamp.Output("strip"))
	h.tick(50*time.Millisecond, "teleop")
	assert.Nil(t, lamp.Output("strip"))
	before := len(lamp.History())
	require.Nil(t, h.m.BorrowOutput(ChannelRef{Device: "lamp", Channel: "horn"}, &Command{Play: "buzzer"}))
	assert.Equal(t, before, len(lamp.History()), "a sound is an output too")
	h.m.SetOutputsOff(false)
	assert.Equal(t, []string{"#0000ff"}, lamp.Output("strip").C)

	assert.Error(t, h.m.BorrowOutput(ChannelRef{Device: "lamp", Channel: "button"}, &Command{V: number(1)}))
}

// An output can follow any input directly.
func TestInputsInExpressions(t *testing.T) {
	h := newHarness(t)
	h.connect("lamp", output("light", TypeDigital))
	beam := h.connect("beam-1", digital("blocked"))
	h.bind(`
outputs:
  - { id: light, device: lamp, channel: light, when: "inputs['beam-1'].blocked == 1" }
`)
	lit := func() float64 {
		h.tick(50*time.Millisecond, "teleop")
		return *h.m.OutputsOf("lamp")["light"].V
	}
	assert.Equal(t, 0.0, lit())
	require.Nil(t, beam.SetInput("blocked", 1))
	assert.Equal(t, 1.0, lit())
	beam.Disconnect()
	assert.Equal(t, 0.0, lit(), "an offline device's input reads 0")
}

// What a person at the Programming page or robot code keeps an output at: over what drives it, never a moving part,
// and gone when a match is about to start.
func TestKeptOutputs(t *testing.T) {
	h := newHarness(t)
	lamp := h.connect("lamp", output("strip", TypeLEDStrip), output("horn", TypeSound), digital("button"), motor("open"))
	h.bind(`
outputs:
  - { id: strip, device: lamp, channel: strip, look: { p: solid, c: ["#0000ff"] } }
`)
	strip := ChannelRef{Device: "lamp", Channel: "strip"}
	solid := func(colour string) *Command { return &Command{P: PatternSolid, C: []string{colour}} }
	h.tick(50*time.Millisecond, "")
	require.Nil(t, h.m.KeepOutput(strip, solid("#ffffff")))
	h.tick(time.Hour, "")
	assert.Equal(t, []string{"#ffffff"}, lamp.Output("strip").C)
	require.Nil(t, h.m.BorrowOutput(strip, solid("#ff0000")))
	assert.Equal(t, []string{"#ff0000"}, lamp.Output("strip").C, "an automation shows its signal over it")
	h.m.ReturnOutput(strip)
	assert.Equal(t, []string{"#ffffff"}, lamp.Output("strip").C)

	h.m.SetOutputsOff(true)
	assert.Nil(t, lamp.Output("strip"), "every output off means this one too")
	before := len(lamp.History())
	require.Nil(t, h.m.KeepOutput(ChannelRef{Device: "lamp", Channel: "horn"}, &Command{Play: "buzzer"}))
	assert.Equal(t, before, len(lamp.History()))
	h.m.SetOutputsOff(false)
	assert.Equal(t, []string{"#ffffff"}, lamp.Output("strip").C)

	h.m.PrepareForMatch()
	assert.Equal(t, []string{"#0000ff"}, lamp.Output("strip").C)
	h.tick(50*time.Millisecond, "teleop")
	assert.ErrorIs(t, h.m.KeepOutput(strip, solid("#ffffff")), errMatchRunning)
	h.tick(50*time.Millisecond, "")
	assert.Equal(t, []string{"#0000ff"}, lamp.Output("strip").C)

	require.Nil(t, h.m.AllowMotion())
	for channel, command := range map[string]*Command{
		"open": {V: number(1)}, "button": {V: number(1)}, "nothing": {V: number(1)}, "strip": {Text: new(string)},
	} {
		assert.Error(t, h.m.KeepOutput(ChannelRef{Device: "lamp", Channel: channel}, command), channel)
	}
	assert.Error(t, h.m.KeepOutput(ChannelRef{Device: PlcDeviceID, Channel: "x"}, &Command{V: number(1)}))
	assert.Error(t, h.m.KeepOutput(ChannelRef{Device: "nobody", Channel: "x"}, &Command{V: number(1)}))
	assert.Zero(t, level(lamp, "open"))
}
