// When things happened, and how sure that is. Whoever compares two programs by a hundredth of a second has to know
// whether the field can see a hundredth of a second.

package bench

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"math"
	"time"
)

const (
	// Without the device's own time, an event counts as happening when it arrives. How much earlier it may have been:
	// a board waits 20 ms for a contact to settle, and Wi-Fi mostly takes a few milliseconds and at times tens of them.
	// These are estimates and not measured on the field.
	lateByNetwork = 50 * time.Millisecond
	lateByCable   = 25 * time.Millisecond
	lateVirtual   = 2 * time.Millisecond
	// A clock that is kept over the network, a device's or the robot's, is off by about half of what a message takes.
	clockOff = 10 * time.Millisecond

	// A device's time further from when its message arrived is that of a clock that is not set.
	clockBelieved = 2 * time.Second
)

// moment is when something happened: at, or up to early before it or late after it.
type moment struct {
	at          time.Time
	early, late time.Duration
}

func (m moment) exact() time.Duration {
	return max(m.early, m.late)
}

// between is the seconds from one moment to another, and how far off they may be. Two events that both arrive late are
// off by the difference only.
func between(start, stop moment) (seconds, exact float64) {
	// In whole microseconds, which is finer than any sensor of the field.
	seconds = math.Round(stop.at.Sub(start.at).Seconds()*1e6) / 1e6
	return seconds, max(stop.early+start.late, stop.late+start.early).Seconds()
}

// MomentOf is when the thing happened that an event tells of, by this computer's clock, and how far off that may be.
func MomentOf(event bus.Event) (at time.Time, exact time.Duration) {
	when := momentOf(event)
	return when.at, when.exact()
}

func momentOf(event bus.Event) moment {
	data, _ := event.Data.(map[string]any)
	switch at := data["at"].(type) { // The robot says when.
	case time.Time:
		return moment{at, clockOff, clockOff}
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, at); err == nil {
			return moment{parsed, clockOff, clockOff}
		}
	}
	if ts, ok := data["ts"].(int64); ok {
		at := time.UnixMilli(ts)
		if at.Sub(event.Time).Abs() < clockBelieved {
			if at.After(event.Time) {
				at = event.Time
			}
			return moment{at, clockOff, clockOff}
		}
	}
	switch data["via"] {
	case device.VirtualTransportName:
		return moment{event.Time, lateVirtual, 0}
	case device.SerialTransportName:
		return moment{event.Time, lateByCable, 0}
	}
	return moment{event.Time, lateByNetwork, 0}
}

// robotMoment is when robot code set a value: by the robot's clock if it has one yet, or else now.
func robotMoment(now, set time.Time, timestampUs int64) moment {
	ago := time.Since(set)
	if timestampUs <= 0 || ago > clockBelieved || ago < -clockBelieved {
		return moment{now, lateByNetwork, 0}
	}
	if ago < 0 {
		set = set.Add(ago)
	}
	return moment{set, clockOff, clockOff}
}

// markNote is a moment for the robot's recording.
type markNote struct {
	text, source string
	when         moment
}

// note puts a moment into the robot's recording, once mu is released. The caller holds mu.
func (b *Bench) note(text, source string, when moment) {
	if b.options.Mark != nil {
		b.marks = append(b.marks, markNote{text, source, when})
	}
}

// describe says what an input did.
func describe(info device.Info, channel *device.Channel, on bool, value any) string {
	name := triggerName(info, channel)
	switch {
	case channel.Type == device.TypeCounter:
		return fmt.Sprintf("%s counted %v", name, value)
	case channel.Type == device.TypeText:
		return fmt.Sprintf("%s read %q", name, value)
	case channel.Safety && on:
		return name + " is safe again"
	case channel.Safety:
		return name + ": STOP pressed"
	case on:
		return name + " turned on"
	}
	return name + " turned off"
}
