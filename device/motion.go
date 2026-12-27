// Moving parts and borrowed outputs. A moving part is an output that moves something (a motor, a solenoid, a servo):
// whoever drives it, a binding, the Lighting page, an automation or a person's button, its command passes through
// guard, which holds it still whenever moving would not be safe. Nothing here depends on the automations running:
// the arena reports its stops to SetMotionStop on every pass of its loop, and the part's device turns it off by itself
// when the FMS stops repeating the command (Command.TTL).
//
// An output is borrowed when something shows on it for a moment on top of what normally drives it, which goes on
// underneath and is shown again afterwards.

package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/rules"
	"time"
)

const (
	// A moving output is told to move again this often, and turns itself off this long after the last time.
	MotionRepeat = 250 * time.Millisecond
	MotionTTL    = time.Second
	// HandHoldTime is how long a part goes on moving after the last message from the person holding its button.
	HandHoldTime = 700 * time.Millisecond
	// DefaultMotionMaxOn is how long a part may move without a break if nobody has said otherwise.
	DefaultMotionMaxOn = 10 * time.Second
	// MotionMaxOnLimit is the longest anyone may choose.
	MotionMaxOnLimit = 5 * time.Minute
)

// When a moving part may move by itself.
const (
	MoveDuringMatch = "match" // Only while a match is running.
	MoveAnyTime     = "any"   // Also between matches, but never while the field is marked safe to enter.
)

// What a moving part does when it must stop.
const (
	OnStopOff  = "off"  // It is turned off: a motor, a solenoid.
	OnStopHold = "hold" // It stays at the level it has: a servo, which would travel to its zero. Only for pwm.
)

// MovingPart says how one moving output is guarded. A channel whose manifest says "moving" is guarded with the
// defaults even if no MovingPart names it.
type MovingPart struct {
	ChannelRef
	Name     string
	During   string        // MoveDuringMatch (the default) or MoveAnyTime.
	MaxOn    time.Duration // How long it may move without a break; DefaultMotionMaxOn if zero.
	MinOff   time.Duration // How long it rests before it may move again.
	OnStop   string        // OnStopOff (the default) or OnStopHold.
	NeverOne []ChannelRef  // Moving parts that must be still while this one moves, and the reverse.
}

// MotionLock says why no part may move until a person allows it again.
type MotionLock struct {
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
	// Active is true while what caused the lock is still there, so that it cannot be lifted yet.
	Active bool `json:"active"`
}

// MovingPartStatus is a moving part as the pages show it.
type MovingPartStatus struct {
	Device  string  `json:"device"`
	Channel string  `json:"channel"`
	Name    string  `json:"name"`
	Type    string  `json:"type"`
	During  string  `json:"during"`
	OnStop  string  `json:"onStop"`
	MaxOnMs int64   `json:"maxOnMs"`
	Online  bool    `json:"online"`
	Moving  bool    `json:"moving"`
	Level   float64 `json:"level"`
	Held    bool    `json:"held"` // A person is holding its button.
	// Blocked is why it is kept still although something asks it to move.
	Blocked string `json:"blocked,omitempty"`
	// NoTimeout warns that its device has not said that it turns the part off by itself when the FMS goes silent.
	NoTimeout bool `json:"noTimeout"`
}

// motion is the manager's state of the moving parts and the borrowed outputs. Manager.mu guards it.
type motion struct {
	parts      map[ChannelRef]MovingPart
	state      map[ChannelRef]*partState
	lock       *MotionLock
	stop       string // What stops all movement right now, as the arena last reported.
	safe       bool   // The field is marked safe to enter.
	outputsOff bool   // Everything is switched off by hand.
	borrowed   map[ChannelRef]*Command
	held       map[ChannelRef]handHold
}

type handHold struct {
	level float64
	until time.Time
}

type partState struct {
	onSince  time.Time // Zero while still.
	offSince time.Time
	sentAt   time.Time // When it was last told to move.
	blocked  string
	// tripped keeps it still until nothing asks it to move any more: it moved for too long, or its device went away
	// in the middle of a movement. Without it, the same command would start it again.
	tripped string
}

func newMotion() motion {
	return motion{
		parts: make(map[ChannelRef]MovingPart), state: make(map[ChannelRef]*partState),
		borrowed: make(map[ChannelRef]*Command), held: make(map[ChannelRef]handHold),
	}
}

// movingPart returns how a channel is guarded, or false if it moves nothing. The caller holds mu.
func (m *Manager) movingPart(ref ChannelRef) (MovingPart, bool) {
	part, ok := m.motion.parts[ref]
	if !ok {
		dev := m.devices[ref.Device]
		if dev == nil || dev.builtIn {
			return part, false
		}
		channel := dev.manifest.Channel(ref.Channel)
		if channel == nil || channel.Dir != DirOut || !channel.Moving {
			return part, false
		}
		part = MovingPart{
			ChannelRef: ref, Name: channel.DisplayName(), MaxOn: time.Duration(channel.MaxOnMs) * time.Millisecond,
			MinOff: time.Duration(channel.MinOffMs) * time.Millisecond,
		}
	}
	if part.During == "" {
		part.During = MoveDuringMatch
	}
	if part.OnStop == "" || m.holdsPower(part) {
		part.OnStop = OnStopOff
	}
	if part.MaxOn <= 0 {
		part.MaxOn = DefaultMotionMaxOn
	}
	return part, true
}

// holdsPower reports whether holding a part where it is would keep it moving: a relay or a digital output that is on
// goes on powering its motor, whatever people chose for it. Only a pwm output can hold a position. The caller holds mu.
func (m *Manager) holdsPower(part MovingPart) bool {
	dev := m.devices[part.Device]
	if part.OnStop != OnStopHold || dev == nil {
		return false
	}
	channel := dev.manifest.Channel(part.Channel)
	return channel != nil && channel.Type != TypePWM
}

// partState returns the state of a moving part, making it if need be. The caller holds mu.
func (m *Manager) partState(ref ChannelRef) *partState {
	state := m.motion.state[ref]
	if state == nil {
		state = &partState{}
		m.motion.state[ref] = state
	}
	return state
}

// SetMovingParts replaces the list of moving parts that people have set up. Channels their devices declare as moving
// are guarded whether or not they are listed. A channel that becomes a moving part is stopped first.
func (m *Manager) SetMovingParts(parts []MovingPart) {
	m.mu.Lock()
	defer m.unlock()
	previous := m.motion.parts
	m.motion.parts = make(map[ChannelRef]MovingPart, len(parts))
	for _, part := range parts {
		m.motion.parts[part.ChannelRef] = part
	}
	for ref := range m.motion.parts {
		if _, was := previous[ref]; was {
			continue
		}
		if dev := m.devices[ref.Device]; dev != nil {
			if dev.outputs[ref.Channel] != nil {
				// What was sent before it was a moving part may be kept for it by the broker: clear that.
				delete(dev.outputs, ref.Channel)
				m.transmit(ref, nil)
			}
			m.applyOutput(ref)
		}
	}
	for ref := range previous {
		m.applyOutput(ref)
	}
}

// SetMotionStop reports, on every pass of the arena's loop, what stops all movement right now ("" for nothing). Every
// moving part stops at once, and stays still after the cause is gone until AllowMotion.
func (m *Manager) SetMotionStop(reason string) {
	m.mu.Lock()
	defer m.unlock()
	if reason == m.motion.stop {
		return
	}
	m.motion.stop = reason
	if reason != "" {
		m.lockMotion(reason)
	}
}

// StopMotion stops every moving part at once and keeps them still until AllowMotion.
func (m *Manager) StopMotion(reason string) {
	m.mu.Lock()
	defer m.unlock()
	m.lockMotion(reason)
}

// lockMotion keeps every moving part still. The caller holds mu.
func (m *Manager) lockMotion(reason string) {
	if m.motion.lock == nil {
		m.motion.lock = &MotionLock{Reason: reason, Since: m.now()}
		m.emit("motion.stopped", map[string]any{"reason": reason})
	}
	clear(m.motion.held)
	m.applyMotion()
}

// AllowMotion lets the parts move again after a stop, at a person's request. It is refused while the cause is there.
// A part that something still asks to move stays still until it is asked anew.
func (m *Manager) AllowMotion() error {
	m.mu.Lock()
	defer m.unlock()
	if m.motion.stop != "" {
		return fmt.Errorf("not yet: %s", m.motion.stop)
	}
	if m.motion.lock == nil {
		return nil
	}
	for _, ref := range m.movingRefs() {
		if isOn(m.wantedOutput(ref)) {
			m.partState(ref).tripped = "it was moving when everything was stopped"
		}
	}
	m.motion.lock = nil
	m.emit("motion.allowed", nil)
	m.applyMotion()
	return nil
}

// MotionLock returns why no part may move, or nil.
func (m *Manager) MotionLock() *MotionLock {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.motion.lock == nil {
		return nil
	}
	lock := *m.motion.lock
	if m.motion.stop != "" {
		lock.Active, lock.Reason = true, m.motion.stop
	}
	return &lock
}

// SetOutputsOff switches every output of every device off, and keeps them off, or gives them back to what drives them.
// Stops are inputs and go on working.
func (m *Manager) SetOutputsOff(off bool) {
	m.mu.Lock()
	defer m.unlock()
	if m.motion.outputsOff == off {
		return
	}
	m.motion.outputsOff = off
	clear(m.motion.held)
	for _, id := range sortedKeys(m.devices) {
		if m.devices[id].builtIn {
			continue
		}
		channels := make(map[string]bool)
		for channel := range m.devices[id].base {
			channels[channel] = true
		}
		for channel := range m.devices[id].outputs {
			channels[channel] = true
		}
		for _, channel := range sortedKeys(channels) {
			ref := ChannelRef{Device: id, Channel: channel}
			if _, moving := m.movingPart(ref); moving && !off && isOn(m.wantedOutput(ref)) {
				m.partState(ref).tripped = "it was moving when all outputs were switched off"
			}
			m.applyOutput(ref)
		}
	}
	m.emit("outputs.off", map[string]any{"off": off})
}

// OutputsOff reports whether every output is switched off by hand.
func (m *Manager) OutputsOff() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.motion.outputsOff
}

// BorrowOutput shows a command on a channel on top of whatever drives it, until ReturnOutput. A sound is played.
func (m *Manager) BorrowOutput(ref ChannelRef, command *Command) error {
	m.mu.Lock()
	defer m.unlock()
	dev := m.devices[ref.Device]
	switch {
	case dev == nil:
		return fmt.Errorf("there is no device %q", ref.Device)
	case dev.builtIn:
		return fmt.Errorf("the PLC's coils are driven by the arena")
	case !dev.approved():
		return fmt.Errorf("device %q is not approved", ref.Device)
	}
	channel := dev.manifest.Channel(ref.Channel)
	if channel == nil || channel.Dir != DirOut {
		return fmt.Errorf("device %q has no output channel %q", ref.Device, ref.Channel)
	}
	if err := checkTestCommand(channel, command); err != nil {
		return fmt.Errorf("output %s: %v", ref, err)
	}
	if channel.Type == TypeSound {
		if !m.motion.outputsOff {
			command = command.Clone()
			command.Transient = true
			m.transmit(ref, command)
		}
		return nil
	}
	m.motion.borrowed[ref] = command.Clone()
	m.applyOutput(ref)
	return nil
}

// ReturnOutput ends BorrowOutput: the channel shows again what normally drives it.
func (m *Manager) ReturnOutput(ref ChannelRef) {
	m.mu.Lock()
	defer m.unlock()
	if m.motion.borrowed[ref] != nil {
		delete(m.motion.borrowed, ref)
		m.applyOutput(ref)
	}
}

// HoldMoving moves a part while a person holds its button: it must be called again within HandHoldTime, or the part
// stops. A level of 0 lets go. A person who holds a button is looking, so the part may move between matches too; every
// other rule holds.
func (m *Manager) HoldMoving(ref ChannelRef, level float64) error {
	m.mu.Lock()
	defer m.unlock()
	part, ok := m.movingPart(ref)
	if !ok {
		return fmt.Errorf("output %s is not a moving part", ref)
	}
	if level <= 0 {
		delete(m.motion.held, ref)
		m.applyOutput(ref)
		return nil
	}
	dev := m.devices[ref.Device]
	if dev == nil || !dev.approved() || !dev.online() {
		return fmt.Errorf("%s: its device is offline", part.Name)
	}
	if channel := dev.manifest.Channel(ref.Channel); channel == nil || channel.Type != TypePWM || level > 1 {
		level = 1
	}
	m.motion.held[ref] = handHold{level: level, until: m.now().Add(HandHoldTime)}
	m.applyOutput(ref)
	if blocked := m.partState(ref).blocked; blocked != "" {
		// The hold is kept: forgetting it would let the next message of the same press start the part again.
		return fmt.Errorf("%s: %s", part.Name, blocked)
	}
	return nil
}

// MotionBlocked says why a moving part that is asked to move is kept still, or "" if it is not or moves nothing.
func (m *Manager) MotionBlocked(ref ChannelRef) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if state := m.motion.state[ref]; state != nil {
		return state.blocked
	}
	return ""
}

// MovingParts returns every moving part, ordered by device and channel.
func (m *Manager) MovingParts() []MovingPartStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	statuses := []MovingPartStatus{}
	for _, ref := range m.movingRefs() {
		part, _ := m.movingPart(ref)
		status := MovingPartStatus{
			Device: ref.Device, Channel: ref.Channel, Name: part.Name, During: part.During, OnStop: part.OnStop,
			MaxOnMs: part.MaxOn.Milliseconds(), NoTimeout: true,
		}
		if status.Name == "" {
			status.Name = ref.String()
		}
		if state := m.motion.state[ref]; state != nil {
			status.Blocked = state.blocked
			status.Moving = !state.onSince.IsZero()
		}
		_, status.Held = m.motion.held[ref]
		if dev := m.devices[ref.Device]; dev != nil {
			status.Online = dev.approved() && dev.online()
			if channel := dev.manifest.Channel(ref.Channel); channel != nil {
				status.Type, status.NoTimeout = channel.Type, !channel.Moving
			}
			if command := dev.outputs[ref.Channel]; command != nil && command.V != nil {
				status.Level = *command.V
			}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// movingRefs returns the channels of every moving part, in order. The caller holds mu.
func (m *Manager) movingRefs() []ChannelRef {
	names := make(map[string]ChannelRef)
	for ref := range m.motion.parts {
		names[ref.String()] = ref
	}
	for id, dev := range m.devices {
		if dev.builtIn || dev.manifest == nil {
			continue
		}
		for _, channel := range dev.manifest.Channels {
			if channel.Moving {
				ref := ChannelRef{Device: id, Channel: channel.ID}
				names[ref.String()] = ref
			}
		}
	}
	refs := make([]ChannelRef, 0, len(names))
	for _, name := range sortedKeys(names) {
		refs = append(refs, names[name])
	}
	return refs
}

// updateMotion runs what depends on time passing. The caller holds mu.
func (m *Manager) updateMotion(snapshot *Snapshot) {
	m.motion.safe = snapshot.FieldReset
	now := m.now()
	for ref, hold := range m.motion.held {
		if !now.Before(hold.until) {
			delete(m.motion.held, ref)
		}
	}
	m.applyMotion()
}

func (m *Manager) applyMotion() {
	for _, ref := range m.movingRefs() {
		m.applyOutput(ref)
	}
}

// tripMoving keeps the parts of a device that were moving still, because the device went away. The caller holds mu.
func (m *Manager) tripMoving(deviceID, reason string) {
	for _, ref := range m.movingRefs() {
		if ref.Device != deviceID {
			continue
		}
		delete(m.motion.held, ref)
		if state := m.motion.state[ref]; state != nil && !state.onSince.IsZero() {
			state.tripped = reason
		}
		m.applyOutput(ref)
	}
}

// isOn reports whether a command makes a digital, relay or pwm output do something.
func isOn(command *Command) bool {
	return command != nil && command.V != nil && *command.V != 0
}

// wantedOutput is what a channel is asked to show, before the guard: a person's hand first, then what borrowed it,
// then what drives it. The caller holds mu.
func (m *Manager) wantedOutput(ref ChannelRef) *Command {
	if hold, ok := m.motion.held[ref]; ok {
		return &Command{V: number(hold.level)}
	}
	if borrowed := m.motion.borrowed[ref]; borrowed != nil {
		return borrowed
	}
	if dev := m.devices[ref.Device]; dev != nil {
		return dev.base[ref.Channel]
	}
	return nil
}

// applyOutput works out what a channel shows now and sends it if it changed. The caller holds mu.
func (m *Manager) applyOutput(ref ChannelRef) {
	dev := m.devices[ref.Device]
	if dev == nil || dev.builtIn {
		return
	}
	command := m.wantedOutput(ref)
	part, moving := m.movingPart(ref)
	if !moving {
		delete(m.motion.state, ref)
		if m.motion.outputsOff {
			command = nil
		}
		if command.Equal(dev.outputs[ref.Channel]) {
			return
		}
		m.setInForce(dev, ref, command)
		m.transmit(ref, command)
		return
	}

	now := m.now()
	state := m.partState(ref)
	command = m.guard(part, state, dev, command, now)
	previous := dev.outputs[ref.Channel]
	changed := !command.Equal(previous)
	m.setInForce(dev, ref, command)
	switch {
	case part.OnStop == OnStopHold:
		// It has no safe zero to fall back to, so it is told once, and holds.
		if changed && command != nil {
			sent := command.Clone()
			sent.Transient = true
			m.transmit(ref, sent)
		}
	case isOn(command):
		if changed || now.Sub(state.sentAt) >= MotionRepeat {
			state.sentAt = now
			sent := command.Clone()
			sent.TTL = int(MotionTTL.Milliseconds())
			sent.Transient = true
			if changed {
				m.transmit(ref, sent)
			} else {
				m.broadcast(func(transport Transport) { transport.SendOutput(ref.Device, ref.Channel, sent.Clone()) })
			}
		}
	case changed && (previous != nil || command != nil):
		// Clearing it also clears what a broker might keep for it. A device turns a cleared output off.
		m.transmit(ref, nil)
	}
}

// guard returns the command a moving part gets instead of the one asked for, and keeps its state. The caller holds mu.
func (m *Manager) guard(
	part MovingPart, state *partState, dev *device, command *Command, now time.Time,
) *Command {
	if part.OnStop == OnStopHold {
		state.blocked = m.motionBlocked(part, dev)
		current := dev.outputs[part.Channel]
		if state.blocked != "" && command != nil && !command.Equal(current) {
			return current
		}
		state.blocked = ""
		return command
	}

	if !isOn(command) {
		state.tripped, state.blocked = "", ""
		if !state.onSince.IsZero() {
			state.onSince, state.offSince = time.Time{}, now
		}
		return command
	}
	blocked := m.motionBlocked(part, dev)
	if blocked == "" && !state.onSince.IsZero() && now.Sub(state.onSince) >= part.MaxOn {
		state.tripped = fmt.Sprintf("it moved for %g seconds, the longest it may", part.MaxOn.Seconds())
		m.emit("motion.limit", map[string]any{
			"id": part.Device, "channel": part.ChannelRef.Channel, "name": part.Name, "reason": state.tripped,
		})
	}
	switch {
	case blocked != "":
	case state.tripped != "":
		blocked = state.tripped
	case state.onSince.IsZero() && !state.offSince.IsZero() && now.Sub(state.offSince) < part.MinOff:
		blocked = fmt.Sprintf("it rests for %g seconds between movements", part.MinOff.Seconds())
	case state.onSince.IsZero():
		blocked = m.otherMoving(part)
	}
	state.blocked = blocked
	if blocked != "" {
		if !state.onSince.IsZero() {
			state.onSince, state.offSince = time.Time{}, now
		}
		return &Command{V: number(0)}
	}
	if state.onSince.IsZero() {
		state.onSince = now
	}
	return command
}

// motionBlocked says why a part may not move now, whatever asks it to. The caller holds mu.
func (m *Manager) motionBlocked(part MovingPart, dev *device) string {
	_, held := m.motion.held[part.ChannelRef]
	switch {
	case m.motion.stop != "":
		return m.motion.stop
	case m.motion.lock != nil:
		return "moving parts are kept still until somebody allows them to move on the Field control page (" +
			m.motion.lock.Reason + ")"
	case m.motion.outputsOff:
		return "all outputs are switched off"
	case !dev.approved() || !dev.online():
		return "its device is offline"
	case m.motion.safe:
		return "the field is marked safe to enter"
	case part.During == MoveDuringMatch && !held && !m.match.Running:
		return "it only moves during a match"
	}
	if channel := dev.manifest.Channel(part.ChannelRef.Channel); !held && (channel == nil || !channel.Moving) {
		return "its device does not turn it off by itself when it loses the FMS, so it moves only while a person holds " +
			"its button"
	}
	return ""
}

// otherMoving names a part that must be still before this one moves, and is not. The caller holds mu.
func (m *Manager) otherMoving(part MovingPart) string {
	conflict := func(ref ChannelRef) string {
		if state := m.motion.state[ref]; ref != part.ChannelRef && state != nil && !state.onSince.IsZero() {
			other, _ := m.movingPart(ref)
			name := other.Name
			if name == "" {
				name = ref.String()
			}
			return name + " is moving, and the two never move together"
		}
		return ""
	}
	for _, ref := range part.NeverOne {
		if reason := conflict(ref); reason != "" {
			return reason
		}
	}
	for ref, other := range m.motion.parts {
		for _, never := range other.NeverOne {
			if never == part.ChannelRef {
				if reason := conflict(ref); reason != "" {
					return reason
				}
			}
		}
	}
	return ""
}

// setInForce records the command a channel shows. The caller holds mu.
func (m *Manager) setInForce(dev *device, ref ChannelRef, command *Command) {
	if command == nil {
		delete(dev.outputs, ref.Channel)
	} else {
		dev.outputs[ref.Channel] = command.Clone()
	}
}

// transmit sends a command to every transport and publishes it. The caller holds mu.
func (m *Manager) transmit(ref ChannelRef, command *Command) {
	sent := command.Clone()
	m.emit("device.output", map[string]any{"id": ref.Device, "channel": ref.Channel, "command": sent})
	m.broadcast(func(transport Transport) { transport.SendOutput(ref.Device, ref.Channel, sent.Clone()) })
}

// clearOutputs clears every output of a device that is being forgotten. The caller holds mu.
func (m *Manager) clearOutputs(deviceID string) {
	dev := m.devices[deviceID]
	for ref := range m.motion.borrowed {
		if ref.Device == deviceID {
			delete(m.motion.borrowed, ref)
		}
	}
	for ref := range m.motion.held {
		if ref.Device == deviceID {
			delete(m.motion.held, ref)
		}
	}
	clear(dev.base)
	for _, channel := range sortedKeys(dev.outputs) {
		m.applyOutput(ChannelRef{Device: deviceID, Channel: channel})
	}
}

// replayable reports whether the command in force on a channel may be sent to a device that connects: a part never
// starts to move, or travels, because its device came back. The caller holds mu.
func (m *Manager) replayable(ref ChannelRef) bool {
	_, moving := m.movingPart(ref)
	return !moving
}

// inputRoots are the latest values of every device's inputs, for expressions: inputs["device"].channel. An input
// that has said nothing, or whose device is offline, reads 0, or "" for text. The caller holds mu.
func (m *Manager) inputRoots() map[string]any {
	devices := make(map[string]any, len(m.devices))
	for id, dev := range m.devices {
		if dev.manifest == nil {
			continue
		}
		values := make(map[string]any)
		live := dev.approved() && dev.online()
		for _, channel := range dev.manifest.Channels {
			if channel.Dir != DirIn {
				continue
			}
			switch last := dev.inputs[channel.ID]; {
			case live && last != nil:
				values[channel.ID] = last.Value
			case channel.Type == TypeText:
				values[channel.ID] = ""
			default:
				values[channel.ID] = 0.0
			}
		}
		devices[id] = values
	}
	return devices
}

// inputsShape is what the checker of expressions knows of inputs: nothing, because devices come and go.
var inputsShape = rules.OpenShape
