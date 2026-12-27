// Every output ends in its safe state by itself, and nothing starts again by itself. Each test names the gap of the
// safety review of 2026-12-26 (S1 to S5) it guards.

package device

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func horn(id string) *Channel {
	return &Channel{ID: id, Dir: DirOut, Type: TypeRelay, Name: "Horn", MaxOnMs: 3000, MinOffMs: 500}
}

const openInTeleop = `
outputs:
  - { id: gate, device: gate, channel: open, when: "phase == 'teleop'" }
`

// S1: a part that was asked to move while its board was away stays still when the board comes back.
func TestS1NothingStartsBecauseItsDeviceConnects(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.bind(openInTeleop)
	h.clock.Advance(approvalReconnectGrace)
	h.tick(50*time.Millisecond, "auto")
	gate.Disconnect()
	h.tick(50*time.Millisecond, "teleop")
	gate = h.connect("gate", motor("open"))
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"), "it does not start because its device came back")
	assert.Contains(t, h.m.MovingParts()[0].Blocked, "asked anew")

	// Asked anew, it moves.
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(gate, "open"))
}

// S1: a person holding the button may move what a binding asked for while the board was away.
func TestS1APersonMayMoveWhatWaits(t *testing.T) {
	h := newHarness(t)
	h.connect("gate", motor("open")).Disconnect()
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "teleop")
	gate := h.connect("gate", motor("open"))
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 0.0, level(gate, "open"))
	ref := ChannelRef{Device: "gate", Channel: "open"}
	require.Nil(t, h.m.HoldMoving(ref, 1))
	assert.Equal(t, 1.0, level(gate, "open"))
	require.Nil(t, h.m.HoldMoving(ref, 0))
	assert.Equal(t, 0.0, level(gate, "open"))

	// Starting a match is asking anew: a person did that.
	h.tick(50*time.Millisecond, "")
	h.tick(50*time.Millisecond, "auto")
	assert.Equal(t, 1.0, level(gate, "open"))
}

// S1: closing the FMS switches every output off, for the boards whose program would keep them on.
func TestS1ClosingSwitchesEverythingOff(t *testing.T) {
	h := newHarness(t)
	old := h.connect("old", output("lamp", TypeRelay), output("strip", TypeLEDStrip), motor("open"))
	h.bind(`
outputs:
  - { id: lamp, device: old, channel: lamp, when: "true" }
  - { id: strip, device: old, channel: strip, look: { p: solid, c: ["#00ff00"] } }
  - { id: open, device: old, channel: open, when: "true" }
`)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(old, "lamp"))
	require.Equal(t, 1.0, level(old, "open"))
	h.m.SwitchOffToClose()
	h.tick(50*time.Millisecond, "teleop")
	assert.Nil(t, old.Output("lamp"))
	assert.Nil(t, old.Output("strip"))
	assert.Equal(t, 0.0, level(old, "open"))
}

// S2: until it is known which outputs people marked as moving parts, none that could be one is switched on.
func TestS2NothingIsSwitchedOnBeforeTheMovingPartsAreKnown(t *testing.T) {
	h := newHarness(t)
	h.m.AwaitMovingParts()
	old := h.connect("old", output("open", TypeRelay), output("lamp", TypeRelay), output("strip", TypeLEDStrip))
	h.bind(`
outputs:
  - { id: open, device: old, channel: open, when: "true" }
  - { id: lamp, device: old, channel: lamp, when: "true" }
  - { id: strip, device: old, channel: strip, look: { p: solid, c: ["#00ff00"] } }
`)
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(old, "open"))
	assert.Equal(t, 0.0, level(old, "lamp"))
	assert.NotNil(t, old.Output("strip"), "a strip moves nothing")

	h.m.SetMovingParts([]MovingPart{{ChannelRef: ChannelRef{Device: "old", Channel: "open"}}})
	assert.Equal(t, 0.0, level(old, "open"), "this board does not turn it off by itself")
	assert.Equal(t, 1.0, level(old, "lamp"), "the lamp is lit as soon as it is known to be one")

	// The next field profile may have marked other outputs.
	h.bind("outputs: []")
	h.tick(50*time.Millisecond, "teleop")
	h.m.SetProfile("gym")
	require.Nil(t, h.m.BorrowOutput(ChannelRef{Device: "old", Channel: "lamp"}, &Command{V: number(1)}))
	assert.Equal(t, 0.0, level(old, "lamp"))
	h.m.SetMovingParts(nil)
	assert.Equal(t, 1.0, level(old, "lamp"))
}

// S2: a servo that holds its place does not travel because a stop is lifted.
func TestS2AServoStaysWhereItIsAfterAStop(t *testing.T) {
	h := newHarness(t)
	arm := h.connect("arm", &Channel{ID: "servo", Dir: DirOut, Type: TypePWM, Moving: true, Offline: OfflineKeep})
	ref := ChannelRef{Device: "arm", Channel: "servo"}
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ref, OnStop: OnStopHold}})
	h.bind(`
outputs:
  - { id: servo, device: arm, channel: servo, value: "phase == 'teleop' ? 1 : 0.2" }
`)
	h.tick(50*time.Millisecond, "auto")
	require.Equal(t, 0.2, level(arm, "servo"))
	h.m.SetMotionStop("the field stop is pressed")
	h.tick(50*time.Millisecond, "teleop")
	h.m.SetMotionStop("")
	require.Nil(t, h.m.AllowMotion())
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.2, level(arm, "servo"), "it has to be asked anew")
	assert.Contains(t, h.m.MovingParts()[0].Blocked, "asked anew")

	// Another command is asking anew, and so is the start of a match.
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(arm, "servo"))
	h.m.StopMotion("the match was aborted")
	h.tick(50*time.Millisecond, "auto")
	require.Nil(t, h.m.AllowMotion())
	h.tick(50*time.Millisecond, "auto")
	require.Equal(t, 1.0, level(arm, "servo"))
	h.tick(50*time.Millisecond, "")
	h.tick(50*time.Millisecond, "auto")
	assert.Equal(t, 0.2, level(arm, "servo"))
}

// S2: a station's A-stop stops what moves at that station, and only there.
func TestS2AnAStopStopsWhatMovesAtItsStation(t *testing.T) {
	h := newHarness(t)
	manifest := func(id, place string) *VirtualDevice {
		h.connect(id, motor("open")).Disconnect()
		dev, err := h.virtual.Connect(&Manifest{Proto: 1, ID: id, Place: place, Channels: []*Channel{motor("open")}})
		require.Nil(t, err)
		return dev
	}
	near, far, named := manifest("near", "R1"), manifest("far", "B2"), manifest("named", "")
	require.Nil(t, h.m.SetPlace("named", "Station R1"))
	h.bind(`
outputs:
  - { id: near, device: near, channel: open, when: "true" }
  - { id: far, device: far, channel: open, when: "true" }
  - { id: named, device: named, channel: open, when: "true" }
`)
	h.tick(50*time.Millisecond, "auto")
	for _, dev := range []*VirtualDevice{near, far, named} {
		require.Equal(t, 1.0, level(dev, "open"))
	}
	snapshot := h.snapshot("auto", 1)
	station := snapshot.Stations["R1"]
	station.AStop = true
	snapshot.Stations["R1"] = station
	h.m.UpdateOutputs(snapshot)
	assert.Equal(t, 0.0, level(near, "open"))
	assert.Equal(t, 0.0, level(named, "open"))
	assert.Equal(t, 1.0, level(far, "open"))
	h.tick(50*time.Millisecond, "auto")
	assert.Equal(t, 0.0, level(near, "open"), "it does not start again because the button was let go")
}

// S1: a silence too short for the FMS to see its device go away ends the movement too. The device tells the repeats of a
// movement from a new one by Command.Since, and says when it ended one by itself.
func TestS1ASilenceEndsTheMovement(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.bind(openInTeleop)
	since := func() int64 { return gate.Output("open").Since }
	h.tick(50*time.Millisecond, "teleop")
	first := since()
	require.NotZero(t, first)
	h.tick(MotionRepeat, "teleop")
	assert.Equal(t, first, since(), "a repeat is the same movement")
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	second := since()
	assert.NotEqual(t, first, second, "asked anew, it is another one")

	gate.SendStatus(Status{Stopped: map[string]float64{"open": float64(first), "nothing": 1}})
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(gate, "open"), "word of an earlier movement changes nothing")
	gate.SendStatus(Status{Stopped: map[string]float64{"open": float64(second)}})
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.False(t, h.m.MovingParts()[0].Moving)
	assert.Contains(t, h.m.MovingParts()[0].Blocked, "heard nothing")
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(gate, "open"))
}

// S1: an FMS that was held up for longer than its devices wait does not start again what they stopped.
func TestS1AnFmsThatWasHeldUpStartsNothing(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "teleop")
	h.tick(MotionTTL-50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(gate, "open"))
	h.tick(MotionTTL, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
	assert.Contains(t, h.m.MovingParts()[0].Blocked, "held up")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(gate, "open"))
}

// S2: nothing starts because the field is no longer marked safe to enter: the arena takes that mark away by itself.
func TestS2NothingStartsBecauseTheFieldCloses(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.m.SetMovingParts([]MovingPart{{ChannelRef: ChannelRef{Device: "gate", Channel: "open"}, During: MoveAnyTime}})
	h.bind(alwaysOpen)
	h.tick(50*time.Millisecond, "")
	require.Equal(t, 1.0, level(gate, "open"))
	snapshot := h.snapshot("", 0)
	snapshot.FieldReset = true
	h.m.UpdateOutputs(snapshot)
	require.Equal(t, 0.0, level(gate, "open"))
	h.tick(50*time.Millisecond, "")
	assert.Equal(t, 0.0, level(gate, "open"))
	h.tick(50*time.Millisecond, "auto")
	assert.Equal(t, 1.0, level(gate, "open"), "a person started a match")
}

// S3: a hand test of an output ends by itself, and is refused in a match.
func TestS3AHandTestEnds(t *testing.T) {
	h := newHarness(t)
	old := h.connect("old", output("relay", TypeRelay))
	ref := ChannelRef{Device: "old", Channel: "relay"}
	assert.ErrorIs(t, h.m.TestOutput(ref, &Command{V: number(1)}), errMatchRunning)
	h.m.SetMatch(MatchInfo{})
	require.Nil(t, h.m.TestOutput(ref, &Command{V: number(1)}))
	require.Equal(t, 1.0, level(old, "relay"))
	h.m.Tick(h.clock.Advance(manualTestTime + time.Second))
	assert.Equal(t, 0.0, level(old, "relay"))
}

// S4: the page says so when a stop is on an input whose broken wire looks like a button nobody presses.
func TestS4AStopOnAPlainInputIsAProblem(t *testing.T) {
	h := newHarness(t)
	h.connect("box", digital("button"), safety("stop"))
	h.bind(`
inputs:
  - { id: plain, device: box, channel: button, action: { field: field_stop } }
  - { id: proper, device: box, channel: stop, action: { field: field_stop } }
`)
	info, _ := h.m.Device("box")
	var texts []string
	for _, item := range info.Health.Items {
		if item.Code == "plain_stop" {
			assert.Equal(t, HealthWarning, item.Level)
			texts = append(texts, item.Text)
		}
	}
	require.Len(t, texts, 1)
	assert.Contains(t, texts[0], "button")
}

// S5: the FMS keeps an output's longest time and its rest too, for a board that says them and forgets them.
func TestS5AHornEnds(t *testing.T) {
	h := newHarness(t)
	board := h.connect("horn", horn("horn"))
	h.bind(`
outputs:
  - { id: horn, device: horn, channel: horn, when: "phase == 'teleop'" }
`)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(board, "horn"))
	last := board.History()[len(board.History())-1].Command
	assert.True(t, last.Transient, "a broker must not keep it for a board that restarts")
	h.tick(3100*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(board, "horn"))
	h.tick(time.Minute, "teleop")
	assert.Equal(t, 0.0, level(board, "horn"), "it waits to be let go of")

	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(board, "horn"))
	h.tick(50*time.Millisecond, "auto")
	h.tick(50*time.Millisecond, "teleop")
	assert.Equal(t, 0.0, level(board, "horn"), "it rests")
	h.tick(500*time.Millisecond, "teleop")
	assert.Equal(t, 1.0, level(board, "horn"))
}

// S5: a horn does not sound again because its board came back.
func TestS5AHornDoesNotSoundAgainWhenItsBoardReturns(t *testing.T) {
	h := newHarness(t)
	board := h.connect("horn", horn("horn"))
	h.bind(`
outputs:
  - { id: horn, device: horn, channel: horn, when: "true" }
`)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(board, "horn"))
	board.Disconnect()
	h.tick(50*time.Millisecond, "teleop")
	board = h.connect("horn", horn("horn"))
	h.tick(time.Second, "teleop")
	assert.Equal(t, 0.0, level(board, "horn"))
}

// S1: a command to go off that waits behind one to go on is sent after it, not in its place before it.
func TestS1OffAfterOnStaysTheLast(t *testing.T) {
	box := newOutbox()
	off, on := outputMessage("gate", "open", nil), outputMessage("gate", "open", &Command{V: number(1), Transient: true})
	box.put(off)
	box.put(on)
	box.put(off)
	entries := box.take()
	require.NotEmpty(t, entries)
	assert.Empty(t, entries[len(entries)-1].payload)
}

// S2: the dark half of a blink is not letting go: a part told to blink does not start again after a stop.
func TestS2ABlinkingPartStaysStillAfterAStop(t *testing.T) {
	h := newHarness(t)
	gate := h.connect("gate", motor("open"))
	h.bind(`
outputs:
  - { id: gate, device: gate, channel: open, when: "phase == 'teleop'", look: { p: blink, ms: 200 } }
`)
	h.tick(50*time.Millisecond, "teleop")
	require.Equal(t, 1.0, level(gate, "open"))
	moved := func() bool {
		for i := 0; i < 12; i++ {
			h.tick(50*time.Millisecond, "teleop")
			if level(gate, "open") != 0 {
				return true
			}
		}
		return false
	}
	h.m.StopMotion("somebody stopped all moving parts")
	assert.False(t, moved())
	require.Nil(t, h.m.AllowMotion())
	assert.False(t, moved())
	for i := 0; i < 4; i++ {
		// Whichever half it is let go of in, it is asked anew afterwards.
		h.tick(time.Duration(50*(i+1))*time.Millisecond, "teleop")
		h.m.StopMotion("somebody stopped all moving parts")
		require.Nil(t, h.m.AllowMotion())
		h.tick(50*time.Millisecond, "auto")
		assert.True(t, moved())
	}
}

// A person can read which outputs are held and why, whatever holds them.
func TestHeldOutputsAreNamedWithTheReason(t *testing.T) {
	h := newHarness(t)
	h.m.AwaitMovingParts()
	h.connect("gate", motor("open"))
	board := h.connect("board", horn("horn"), output("lamp", TypeDigital), output("dark", TypeDigital))
	h.bind(alwaysOpen + `
  - { id: horn, device: board, channel: horn, when: "true" }
  - { id: lamp, device: board, channel: lamp, when: "true" }
  - { id: dark, device: board, channel: dark, when: "false" }
`)
	reasons := func() map[string]string {
		found := map[string]string{}
		for _, one := range h.m.HeldOutputs() {
			found[one.Device+"/"+one.Channel] = one.Reason
		}
		return found
	}
	h.tick(50*time.Millisecond, "auto")
	found := reasons()
	assert.Contains(t, found["board/lamp"], "does not know yet")
	assert.NotContains(t, found, "board/dark", "nothing asks for it")
	h.m.SetMovingParts(nil)
	h.tick(50*time.Millisecond, "auto")
	assert.Equal(t, 1.0, level(board, "lamp"))
	assert.Empty(t, reasons())

	for range 40 {
		h.tick(100*time.Millisecond, "auto")
	}
	found = reasons()
	require.Len(t, found, 1)
	assert.Contains(t, found["board/horn"], "it was on for 3 seconds")
	assert.Equal(t, "Horn", h.m.HeldOutputs()[0].Name)

	h.m.StopMotion("somebody pressed Stop moving parts")
	assert.Contains(t, reasons()["gate/open"], "somebody pressed")

	h.m.SetOutputsOff(true)
	found = reasons()
	assert.Len(t, found, 3)
	for ref, reason := range found {
		if ref != "gate/open" {
			assert.Equal(t, "all outputs are switched off", reason, ref)
		}
	}
	h.m.SetOutputsOff(false)
}

func TestShows(t *testing.T) {
	text, red, black := "GO", []string{"#ff0000"}, []string{"#000000"}
	for _, command := range []*Command{
		{V: number(0.2)}, {P: "solid", C: red}, {P: "rainbow"}, {Text: &text}, {Play: "horn"},
		{Seg: []Segment{{P: "solid", C: black}, {P: "solid", C: red}}},
	} {
		assert.True(t, shows(command), "%+v", command)
	}
	for _, command := range []*Command{nil, {}, {V: number(0)}, {P: "solid", C: black},
		{Seg: []Segment{{P: "solid", C: black}}}} {
		assert.False(t, shows(command), "%+v", command)
	}
}
