// Watching inputs: what happened on the inputs that automations wait for, kept until they ask. Automations look about
// twenty times a second, and a beam broken for a hundredth of a second must not be missed in between.

package device

import (
	"time"
)

const (
	inputEdgeLimit = 500
	// A device reports the state of its inputs when it connects. What it says this soon after is taken as how things
	// are, not as something that happened.
	connectSettleTime = 2 * time.Second
)

// What can happen on a watched input.
const (
	InputPressed  = "pressed"  // A digital input became active; for a safety channel, its circuit opened.
	InputReleased = "released" // The reverse.
	InputCounted  = "counted"  // A counter went up.
	InputRead     = "read"     // A text input read something, the same text again included.
)

// InputEdge is something that happened on a watched input.
type InputEdge struct {
	ChannelRef
	Kind  string
	Value any // What a text input read, and by how much a counter went up.
	Time  time.Time
}

type inputWatch struct {
	watched map[ChannelRef]*watchedInput
	edges   []InputEdge
}

type watchedInput struct {
	known  bool
	active bool
}

// WatchInputs says which inputs TakeInputEdges reports on, in place of the ones before.
func (m *Manager) WatchInputs(refs []ChannelRef) {
	m.mu.Lock()
	defer m.mu.Unlock()
	watched := make(map[ChannelRef]*watchedInput, len(refs))
	for _, ref := range refs {
		if state := m.watch.watched[ref]; state != nil {
			watched[ref] = state
			continue
		}
		state := &watchedInput{}
		if dev := m.devices[ref.Device]; dev != nil && dev.online() {
			if channel, last := dev.manifest.Channel(ref.Channel), dev.inputs[ref.Channel]; channel != nil && last != nil {
				state.known, state.active = true, inputActive(channel, last.Value)
			}
		}
		watched[ref] = state
	}
	m.watch.watched = watched
}

// TakeInputEdges returns what happened on the watched inputs since the last call, oldest first.
func (m *Manager) TakeInputEdges() []InputEdge {
	m.mu.Lock()
	defer m.mu.Unlock()
	edges := m.watch.edges
	m.watch.edges = nil
	return edges
}

func inputActive(channel *Channel, value any) bool {
	number, _ := value.(float64)
	return (number != 0) != channel.Safety
}

// noteEdge records what a reading means for a watched input. The caller holds mu.
func (m *Manager) noteEdge(dev *device, channel *Channel, value any, delta float64, now time.Time) {
	ref := ChannelRef{Device: dev.record.DeviceId, Channel: channel.ID}
	state := m.watch.watched[ref]
	if state == nil {
		return
	}
	// While a person checks the device by hand, its buttons start nothing.
	if dev.check != nil {
		state.known = false
		return
	}
	edge := InputEdge{ChannelRef: ref, Time: now}
	switch channel.Type {
	case TypeDigital:
		active := inputActive(channel, value)
		first := !state.known
		if active == state.active && !first {
			return
		}
		state.known, state.active = true, active
		if first && (!active || dev.connectedWithin(connectSettleTime, now)) {
			return
		}
		edge.Kind = InputReleased
		if active {
			edge.Kind = InputPressed
		}
	case TypeCounter:
		if delta <= 0 {
			return
		}
		edge.Kind, edge.Value = InputCounted, delta
	case TypeText:
		edge.Kind, edge.Value = InputRead, value
	default:
		return
	}
	if len(m.watch.edges) >= inputEdgeLimit {
		m.watch.edges = m.watch.edges[1:]
	}
	m.watch.edges = append(m.watch.edges, edge)
}

func (dev *device) connectedWithin(d time.Duration, now time.Time) bool {
	for _, presence := range dev.presence {
		if now.Sub(presence.Since) < d {
			return true
		}
	}
	return false
}

// forgetWatched forgets the level of a device's watched inputs when it goes offline, without anything having happened.
// The caller holds mu.
func (m *Manager) forgetWatched(deviceID string) {
	for ref, state := range m.watch.watched {
		if ref.Device == deviceID {
			*state = watchedInput{}
		}
	}
}

// InputLevel returns the latest value of an input that is a number, and whether it is a safety channel. ok is false if
// its device is away, has only just connected, or has not said.
func (m *Manager) InputLevel(ref ChannelRef) (value float64, safety, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	dev := m.devices[ref.Device]
	if dev == nil || !dev.settled(m.now()) {
		return 0, false, false
	}
	channel, last := dev.manifest.Channel(ref.Channel), dev.inputs[ref.Channel]
	if channel == nil || channel.Dir != DirIn || last == nil {
		return 0, false, false
	}
	value, ok = last.Value.(float64)
	return value, channel.Safety, ok
}

// InputsKnown reports whether what a device last said about its inputs is how they are: it is approved, connected, and
// has been for long enough to have said so.
func (m *Manager) InputsKnown(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	dev := m.devices[id]
	return dev != nil && dev.settled(m.now())
}

func (dev *device) settled(now time.Time) bool {
	return dev.approved() && dev.online() && !dev.connectedWithin(connectSettleTime, now)
}
