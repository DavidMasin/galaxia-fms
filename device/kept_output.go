// Outputs kept at something while no match is played: a person at the Programming page switches a lamp on, or the
// robot's program asks for it. What is kept lies over what normally drives the output and under an automation that
// shows something for a moment. It never moves anything: an output that may drive a motor waits until a person says
// that nothing moves on it. And the countdown to a match ends it.

package device

import (
	"fmt"
	"slices"
)

// CouldDrive says whether a motor may hang on an output of a type, so that only a person can tell.
func CouldDrive(channelType string) bool {
	return channelType == TypeDigital || channelType == TypeRelay || channelType == TypePWM
}

// SetNothingMoves stores what a person says about an output of such a type: that it is a lamp or the like, or that it
// may move something after all.
func (m *Manager) SetNothingMoves(ref ChannelRef, sure bool) error {
	m.mu.Lock()
	defer m.unlock()
	dev, err := m.editable(ref.Device)
	if err != nil {
		return err
	}
	channel := dev.manifest.Channel(ref.Channel)
	if channel == nil || channel.Dir != DirOut || !CouldDrive(channel.Type) {
		return fmt.Errorf("device %q has no output %q that could move something", ref.Device, ref.Channel)
	}
	if _, moving := m.movingPart(ref); moving && sure {
		return fmt.Errorf("output %s is marked as a moving part", ref)
	}
	record := &dev.record
	record.NothingMoves = slices.DeleteFunc(slices.Clone(record.NothingMoves), func(id string) bool {
		return id == ref.Channel
	})
	if sure {
		record.NothingMoves = append(record.NothingMoves, ref.Channel)
		slices.Sort(record.NothingMoves)
	}
	m.persist(ref.Device)
	m.applyOutput(ref) // What was kept there ends at once when it may be a motor.
	return nil
}

// KeepOutput shows a command on a channel until it is given another one, until it is given nil, or until a match is
// about to start. A sound is played. A moving part is refused: only a person's hand, a binding or an automation moves
// one, each under its own rules.
func (m *Manager) KeepOutput(ref ChannelRef, command *Command) error {
	m.mu.Lock()
	defer m.unlock()
	if command == nil {
		if m.motion.kept[ref] != nil {
			delete(m.motion.kept, ref)
			m.applyOutput(ref)
		}
		return nil
	}
	if m.match.Running {
		return errMatchRunning
	}
	dev := m.devices[ref.Device]
	switch {
	case ref.Device == PlcDeviceID:
		return fmt.Errorf("the PLC's coils are driven by the arena")
	case dev == nil:
		return fmt.Errorf("there is no device %q", ref.Device)
	case !dev.approved():
		return fmt.Errorf("device %q is not approved", ref.Device)
	}
	channel := dev.manifest.Channel(ref.Channel)
	if channel == nil || channel.Dir != DirOut {
		return fmt.Errorf("device %q has no output channel %q", ref.Device, ref.Channel)
	}
	if _, moving := m.movingPart(ref); moving {
		return fmt.Errorf("output %s moves something: move it with its button on the Field control page", ref)
	}
	if CouldDrive(channel.Type) && !slices.Contains(dev.record.NothingMoves, ref.Channel) {
		return fmt.Errorf("output %s may be a motor: nobody has said yet that nothing moves on it", ref)
	}
	if err := checkTestCommand(channel, command); err != nil {
		return fmt.Errorf("output %s: %v", ref, err)
	}
	command = command.Clone()
	if channel.Type == TypeSound {
		if !m.motion.outputsOff && !m.motion.closing {
			command.Transient = true
			m.transmit(ref, command)
		}
		return nil
	}
	m.motion.kept[ref] = command
	m.applyOutput(ref)
	return nil
}

// keptOutput is what a channel is kept at, or nil. An output that has become a moving part since is no longer kept.
// The caller holds mu.
func (m *Manager) keptOutput(ref ChannelRef) *Command {
	kept := m.motion.kept[ref]
	if kept == nil || m.match.Running {
		return nil
	}
	if _, moving := m.movingPart(ref); moving {
		return nil
	}
	if dev := m.devices[ref.Device]; dev != nil && dev.manifest != nil {
		if channel := dev.manifest.Channel(ref.Channel); channel != nil && CouldDrive(channel.Type) &&
			!slices.Contains(dev.record.NothingMoves, ref.Channel) {
			return nil
		}
	}
	return kept
}

// releaseKept lets go of every kept output. The caller holds mu.
func (m *Manager) releaseKept() {
	for ref := range m.motion.kept {
		delete(m.motion.kept, ref)
		m.applyOutput(ref)
	}
}
