// The outputs of a pretended board: when they obey the FMS, and when they switch themselves off. This follows
// sdk/arduino/src (GalaxiaGuard.h, and OutputChannel in Galaxia.cpp) step by step, so that what is seen here is what a
// real board does.

package pretend

import (
	"cmp"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"math"
	"slices"
)

// limits are the time limits of an output that moves something or may not stay on for long. Times are in milliseconds.
type limits struct {
	moving           bool
	holds            bool // A position, such as a servo's: without the FMS it stays where it is.
	maxOn, minOff    int64
	armed, on        bool
	spent, unrested  bool
	spends           bool // Whether the end of the time that runs uses up the longest time on.
	offAt            int64
	onSince, offFrom int64
	movement, ended  int64 // The FMS's movement (the command's "since"), and the last one that ran out of time.
	refused          bool  // The FMS goes on asking for the movement that ended.
}

// ask takes a command to be on or off, with the time it is good for (0: until the next one) and the movement it belongs
// to (0: not said), and returns whether the output is to be on.
func (l *limits) ask(on bool, ttl, movement, now int64) bool {
	if !on {
		if l.on {
			l.offFrom, l.unrested = now, true
		}
		l.on, l.spent, l.armed = false, false, false
		return false
	}
	if l.holds {
		ttl = 0
	}
	if l.spent {
		return false // Used up its time: the FMS has to switch it off once first.
	}
	if movement != 0 && movement == l.ended {
		l.refused = true
		return false // Repeated after a silence: nobody asked anew.
	}
	l.movement = movement
	if !l.on {
		if l.unrested && l.minOff > 0 && now-l.offFrom < l.minOff {
			return false
		}
		l.on, l.onSince = true, now
	}
	left := max(0, l.maxOn-(now-l.onSince))
	byCommand := ttl > 0 && (l.maxOn == 0 || ttl < left)
	if byCommand {
		left = ttl
	}
	l.offAt, l.spends, l.armed = now+left, !byCommand, l.maxOn > 0 || ttl > 0
	return true
}

func (l *limits) expired(now int64) bool { return l.armed && now >= l.offAt }

// cut returns true once, when the time is up: the output is off from now on.
func (l *limits) cut(now int64) bool {
	if !l.expired(now) {
		return false
	}
	l.armed, l.on, l.unrested, l.offFrom, l.spent = false, false, true, now, l.spends
	if !l.spends {
		l.ended, l.refused = l.movement, false
	}
	return true
}

func (l *limits) restless() bool { return l.moving || l.maxOn > 0 }

type command map[string]any

type scheduled struct {
	at      int64
	command command
}

const maxScheduled = 8

// output is one output channel of the board.
type output struct {
	part  kits.Part
	limit limits
	// allowed is asked before switching on and all the time while on (a part's until and never).
	allowed func() bool

	last        command // The last command of the FMS, or nil.
	safe        bool    // In its safe state because the FMS is gone.
	unconfirmed bool    // On a new connection, until the FMS has sent it again.
	queue       []scheduled

	level   float64 // What the program wants: 0 or 1, or a servo's position.
	held    bool    // The timer switched it off because it was not allowed any more.
	pin     float64 // What the pin does, which the timer can change while the program hangs.
	placed  bool    // A servo has had its first command.
	look    command // What a strip shows; nil for dark.
	offline bool    // The strip shows its "nobody tells me what to show" look.
	message string  // The FMS's text on a clock or sign.
}

func newOutput(part kits.Part) *output {
	o := &output{part: part}
	switch part.Type {
	case "relay":
		o.limit = limits{moving: part.Moving, maxOn: int64(part.Max), minOff: int64(part.Rest)}
	case "servo":
		o.limit = limits{moving: true, holds: true}
	case "strip":
		o.offline = true
	}
	return o
}

func number(value any) float64 {
	switch value := value.(type) {
	case float64:
		return value
	case bool:
		if value {
			return 1
		}
	}
	return 0
}

// receive takes a command from the FMS, now or at its time.
func (o *output) receive(message command, now, field int64, clock bool) {
	o.unconfirmed = false
	at, timed := message["at"].(float64)
	if !timed || !clock || int64(at) <= field {
		o.queue = nil
		o.use(message, now)
		return
	}
	// A new command replaces every one that waits for its own time or a later one.
	later := func(one scheduled, at int64) int { return cmp.Compare(one.at, at) }
	keep, _ := slices.BinarySearchFunc(o.queue, int64(at), later)
	o.queue = append(o.queue[:keep], scheduled{int64(at), message})
	if len(o.queue) > maxScheduled {
		o.queue = o.queue[1:]
	}
}

func (o *output) use(message command, now int64) {
	o.last, o.safe = message, false
	o.apply(message, now)
}

// apply makes the output do what a command says; nil is off. It may be a test's command as well as the FMS's.
func (o *output) apply(message command, now int64) {
	switch o.part.Type {
	case "lamp", "relay", "servo":
		o.settle(now)
		level := min(max(number(message["v"]), 0), 1)
		if o.part.Type != "servo" && number(message["v"]) != 0 {
			level = 1
		}
		ttl := int64(min(max(number(message["ttl"]), 0), 3600000))
		if !o.limit.ask(level > 0 && (o.allowed == nil || o.allowed()), ttl, int64(number(message["since"])), now) {
			level = 0
		}
		o.level, o.pin = level, level
		o.placed = o.placed || message != nil
	case "strip":
		o.look, o.offline = message, false
	case "matrix", "digits":
		o.message = ""
		switch text := message["text"].(type) {
		case string:
			o.message = text
		case nil:
			if value, ok := message["v"].(float64); ok {
				o.message = formatNumber(value)
			}
		}
	}
}

// settle takes note of what guard switched off, before anything else changes the output.
func (o *output) settle(now int64) {
	stop := o.level > 0 && (o.held || o.allowed != nil && !o.allowed())
	o.held = false
	if stop {
		o.limit.ask(false, 0, 0, now)
	}
	if o.limit.cut(now) || stop {
		o.level, o.pin = 0, 0
	}
}

// guard is what the board's timer does every 10 ms, also while its program hangs.
func (o *output) guard(now int64) {
	if o.level > 0 && o.allowed != nil && !o.allowed() {
		o.held = true
	}
	if o.held || o.limit.expired(now) {
		o.pin = 0
	}
}

func (o *output) tick(now, field int64, clock bool) {
	for len(o.queue) > 0 && (!clock || o.queue[0].at <= field) {
		due := o.queue[0].command
		o.queue = o.queue[1:]
		o.use(due, now)
	}
	if o.part.Type == "lamp" || o.part.Type == "relay" || o.part.Type == "servo" {
		o.settle(now)
	}
}

// clear is the FMS wanting nothing of this output any more.
func (o *output) clear(now int64) {
	o.queue, o.unconfirmed, o.last, o.safe = nil, false, nil, false
	if !o.limit.holds {
		o.apply(nil, now)
	}
}

func (o *output) applySafe(now int64) {
	o.apply(nil, now)
	o.offline = o.part.Type == "strip"
}

func (o *output) linkLost(now int64) {
	// What moves, or may not stay on for long, does not wait to see whether the connection comes back.
	if o.limit.holds || !o.limit.restless() {
		return
	}
	o.queue, o.last = nil, nil
	o.applySafe(now)
}

func (o *output) fmsGone(now int64) {
	if o.limit.holds {
		return
	}
	o.queue, o.safe = nil, true
	o.applySafe(now)
}

func (o *output) fmsBack(now int64) {
	// On a new connection the last command may be out of date, so it waits for the FMS to send it again.
	if !o.safe || o.unconfirmed {
		return
	}
	o.safe = false
	if o.limit.restless() {
		o.last = nil
	}
	o.apply(o.last, now)
}

func (o *output) dropUnconfirmed(now int64) {
	if o.unconfirmed {
		o.clear(now)
	}
}

// endAttempt ends a test: back to what the FMS wants, or off.
func (o *output) endAttempt(now int64) {
	switch {
	case o.limit.holds:
	case o.safe:
		o.applySafe(now)
	case o.limit.restless():
		o.apply(nil, now)
	default:
		o.apply(o.last, now)
	}
}

// value is what the board says of the output in its answer to "values"; nil where the firmware says nothing.
func (o *output) value() any {
	switch o.part.Type {
	case "lamp", "relay", "servo":
		return o.level
	}
	return nil
}

func formatNumber(value float64) string {
	if value == math.Trunc(value) && math.Abs(value) < 1e6 {
		data, _ := json.Marshal(int64(value))
		return string(data)
	}
	data, _ := json.Marshal(value)
	return string(data)
}
