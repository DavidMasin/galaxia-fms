// The outputs that something asks to be on and that the FMS keeps off or still, with the reason in words: what a person
// at the field sees when a light, a horn or a motor does not do what they expect.

package device

import "strings"

// HeldOutput is an output that is kept from doing what it is asked to do.
type HeldOutput struct {
	Device     string `json:"device"`
	DeviceName string `json:"deviceName"`
	Channel    string `json:"channel"`
	Name       string `json:"name"`
	Reason     string `json:"reason"`
}

// HeldOutputs returns every output that is asked to do something and may not, ordered by device and channel.
func (m *Manager) HeldOutputs() []HeldOutput {
	m.mu.Lock()
	defer m.mu.Unlock()
	held := []HeldOutput{}
	for _, id := range sortedKeys(m.devices) {
		dev := m.devices[id]
		if dev.builtIn || !dev.approved() || dev.manifest == nil {
			continue
		}
		for _, channel := range dev.manifest.Channels {
			if channel.Dir != DirOut {
				continue
			}
			ref := ChannelRef{Device: id, Channel: channel.ID}
			if reason := m.heldBecause(ref, channel); reason != "" {
				part, _ := m.movingPart(ref)
				name := part.Name
				if name == "" {
					name = channel.DisplayName()
				}
				held = append(held, HeldOutput{
					Device: id, DeviceName: dev.name(), Channel: channel.ID, Name: name, Reason: reason,
				})
			}
		}
	}
	return held
}

// heldBecause returns why an output does not do what it is asked to, or "" if it does. The caller holds mu.
func (m *Manager) heldBecause(ref ChannelRef, channel *Channel) string {
	_, moving := m.movingPart(ref)
	wanted := m.wantedOutput(ref)
	switch {
	case moving:
	case !shows(wanted) && !asked(wanted):
		return ""
	case m.motion.outputsOff:
		return "all outputs are switched off"
	case m.motion.unread && movable(channel.Type):
		return "the FMS does not know yet which outputs move something"
	}
	if state := m.motion.state[ref]; state != nil && m.guarded(ref) {
		return state.blocked
	}
	return ""
}

// shows reports whether a command makes an output of any type do something that people notice.
func shows(command *Command) bool {
	if command == nil {
		return false
	}
	lit := func(pattern string, colours []string) bool {
		for _, colour := range colours {
			if strings.Trim(colour, "#0") != "" {
				return true
			}
		}
		return pattern != "" && len(colours) == 0
	}
	for _, segment := range command.Seg {
		if lit(segment.P, segment.C) {
			return true
		}
	}
	if command.P != "" {
		return lit(command.P, command.C)
	}
	return isOn(command) || command.Play != "" || (command.Text != nil && *command.Text != "")
}
