package bench

import (
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"time"
)

// sensor is what the bench has seen of one input.
type sensor struct {
	known bool
	value any
	// since is when it last changed.
	since time.Time
	total int64   // How often it came on, or what it counted, since the FMS started.
	zero  int64   // The total when a person last set the counts to zero.
	raw   float64 // A counter's own total, to work out what is new.
	// lastOn is how long it was last on, for a digital input.
	lastOn time.Duration
}

// handle takes in one event of the bus.
func (b *Bench) handle(event bus.Event) {
	data, ok := event.Data.(map[string]any)
	if !ok {
		return
	}
	id, _ := data["id"].(string)
	switch event.Type {
	case "device.input":
		channel, _ := data["channel"].(string)
		b.input(device.ChannelRef{Device: id, Channel: channel}, data["value"], event.Time)
	case "device.offline", "device.online", "device.manifest":
		b.presence(id)
	case "robot.enabled":
		mode, _ := data["mode"].(string)
		at := eventTime(data, event.Time)
		b.trigger(RobotDevice, "enabled", true, at)
		if mode == "auto" || mode == "teleop" {
			b.trigger(RobotDevice, mode, true, at)
		}
	case "robot.disabled":
		b.trigger(RobotDevice, "disabled", true, eventTime(data, event.Time))
	}
}

// eventTime is when something happened on the robot, if the event says so, and not when it was heard of.
func eventTime(data map[string]any, heard time.Time) time.Time {
	switch at := data["at"].(type) {
	case time.Time:
		return at
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, at); err == nil {
			return parsed
		}
	}
	return heard
}

// input takes in one reading.
func (b *Bench) input(ref device.ChannelRef, value any, at time.Time) {
	info, ok := b.devices.Device(ref.Device)
	if !ok || info.Manifest == nil {
		return
	}
	channel := info.Manifest.Channel(ref.Channel)
	if channel == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := b.sensors[ref]
	first := seen == nil
	if first {
		seen = &sensor{}
		b.sensors[ref] = seen
	}
	changed := !seen.known || seen.value != value
	previous, was := seen.value, seen.known
	if changed {
		if on, _ := previous.(float64); channel.Type == device.TypeDigital && was && on != 0 {
			seen.lastOn = at.Sub(seen.since)
		}
		seen.value, seen.known, seen.since = value, true, at
	}
	switch channel.Type {
	case device.TypeDigital:
		// An input rests at off, so the very first reading is news if it is on. The first one after its device was away
		// only says how it stands: nobody saw it change.
		if on := value != 0.0; changed && (was || (first && on)) {
			if on {
				seen.total++
			}
			b.fire(ref.Device, ref.Channel, on, at)
		}
	case device.TypeCounter:
		total, _ := value.(float64)
		added := total - seen.raw
		if added < 0 {
			added = total // The device started again.
		}
		seen.raw = total
		if was && added > 0 {
			seen.total += int64(added)
			b.fire(ref.Device, ref.Channel, true, at)
		}
	}
	if changed {
		b.shareSensor(ref, channel, seen)
	}
}

// presence takes in that a device came or went. What a sensor said before it went is no longer known, so that a change
// nobody saw does not start a stopwatch.
func (b *Bench) presence(id string) {
	info, ok := b.devices.Device(id)
	online := ok && info.Online && info.State == model.DeviceApproved
	b.mu.Lock()
	defer b.mu.Unlock()
	if !online {
		for ref, seen := range b.sensors {
			if ref.Device == id && !b.isCounter(info, ref.Channel) {
				seen.known = false
			}
		}
		for _, watch := range b.watches {
			if watch.running && (watch.def.Start.Device == id || watch.def.Stop.Device == id) {
				watch.running, watch.note = false, "A sensor of it lost its connection."
			}
		}
	}
	b.sharePresence(id, online)
}

// isCounter reports whether an input counts: its total goes on where it was when its device comes back.
func (b *Bench) isCounter(info device.Info, id string) bool {
	if info.Manifest == nil {
		return false
	}
	channel := info.Manifest.Channel(id)
	return channel != nil && channel.Type == device.TypeCounter
}

// ZeroCounts sets the counts on the page to zero. The robot's program goes on seeing the whole count.
func (b *Bench) ZeroCounts() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, seen := range b.sensors {
		seen.zero = seen.total
	}
}
