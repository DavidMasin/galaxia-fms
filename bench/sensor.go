package bench

import (
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"strings"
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
	points []point // The last minute, for the scope.
}

// handle takes in one event of the bus.
func (b *Bench) handle(event bus.Event) {
	if event.Type == "motion.stopped" || event.Type == "outputs.off" {
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, watch := range b.watches {
			b.endTest(watch, "The test ended: somebody stopped the field.")
		}
		return
	}
	data, ok := event.Data.(map[string]any)
	if !ok {
		return
	}
	id, _ := data["id"].(string)
	switch event.Type {
	case "device.input":
		channel, _ := data["channel"].(string)
		b.input(device.ChannelRef{Device: id, Channel: channel}, data["value"], momentOf(event))
	case "device.offline", "device.online", "device.manifest":
		b.presence(id)
	case "robot.enabled":
		mode, _ := data["mode"].(string)
		b.trigger(RobotDevice, "enabled", momentOf(event))
		if mode == "auto" || mode == "teleop" {
			b.trigger(RobotDevice, mode, momentOf(event))
		}
	case "robot.disabled":
		b.trigger(RobotDevice, "disabled", momentOf(event))
	case "robot.connected", "robot.code_started":
		b.mu.Lock()
		if event.Type == "robot.code_started" || b.started.IsZero() {
			b.started = event.Time
		}
		b.mu.Unlock()
	}
}

// input takes in one reading.
func (b *Bench) input(ref device.ChannelRef, value any, when moment) {
	at := when.at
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
	seen.keep(channel, value, at)
	switch channel.Type {
	case device.TypeDigital:
		// An input rests at off, so the very first reading is news if it is on. The first one after its device was away
		// only says how it stands: nobody saw it change.
		if on := value != 0.0; changed && (was || (first && on)) {
			if on {
				seen.total++
			}
			b.note(describe(info, channel, on, value), ref.String(), when)
			b.fire(ref.Device, ref.Channel, on, 1, when)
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
			b.note(describe(info, channel, true, added), ref.String(), when)
			b.fire(ref.Device, ref.Channel, true, int64(added), when)
		}
	case device.TypeText:
		b.note(describe(info, channel, true, value), ref.String(), when)
	}
	if changed {
		b.shareSensor(ref, channel, seen, at)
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
				seen.gap(b.now())
			}
		}
		for _, watch := range b.watches {
			lamp, _, _ := strings.Cut(watch.def.Lamp, "/")
			switch gone := watch.def.Start.Device == id || watch.def.Stop.Device == id || lamp == id; {
			case gone && watch.test != nil:
				b.endTest(watch, "The test ended: its sensor or its lamp lost its connection.")
			case gone && watch.running:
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
