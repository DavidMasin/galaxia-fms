// The test: a lamp goes on, a sensor answers, so many times. It switches only what the Programming page may switch, and
// starts nothing on a robot: whoever drives, or the robot's own program, reacts to the lamp.

package bench

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"math/rand/v2"
	"strings"
	"time"
)

const (
	mostTimes    = 100
	longestPause = 60.0
)

// lampTest is a test that goes on.
type lampTest struct {
	ref     device.ChannelRef
	command *device.Command
	left    int
	next    time.Time // When the lamp goes on.
	done    int
	missed  int
}

// TestStatus is a test that goes on.
type TestStatus struct {
	Left   int  `json:"left"` // How many times are still to come, with the one that goes on.
	Done   int  `json:"done"`
	Missed int  `json:"missed"`
	LampOn bool `json:"lampOn"`
}

func lampOf(def model.BenchStopwatch) device.ChannelRef {
	id, channel, _ := strings.Cut(def.Lamp, "/")
	return device.ChannelRef{Device: id, Channel: channel}
}

// showOf is what the lamp of a test shows.
func showOf(def model.BenchStopwatch, channel *device.Channel) (*device.Command, error) {
	var value any = def.Show
	switch channel.Type {
	case device.TypeDigital, device.TypeRelay, device.TypePWM:
		value = true
	case device.TypeSound:
		if def.Show == "" {
			return nil, fmt.Errorf("say which sound it plays")
		}
	case device.TypeLEDStrip:
		if def.Show == "" {
			value = "green"
		}
	case device.TypeDisplay:
		if def.Show == "" {
			value = "GO"
		}
	}
	return CommandFor(channel.Type, value)
}

// StartTest starts a test. One goes on at a time.
func (b *Bench) StartTest(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	watch := b.watches[id]
	if watch == nil || watch.def.Kind != model.BenchTest {
		return fmt.Errorf("there is no test %q", id)
	}
	for _, other := range b.watches {
		if other.test != nil {
			return fmt.Errorf("the test %s goes on already", other.def.Name)
		}
	}
	if b.inMatch || b.official {
		return fmt.Errorf("not while a match is on the field")
	}
	if b.stop != "" {
		return fmt.Errorf("%s", b.stop)
	}
	ref := lampOf(watch.def)
	channel, err := b.output(ref)
	if err != nil {
		return err
	}
	command, err := showOf(watch.def, channel)
	if err != nil {
		return err
	}
	if away := b.awayFrom(watch.def); away != "" {
		return fmt.Errorf("%s is not connected", away)
	}
	b.watched = b.now()
	watch.note = ""
	watch.test = &lampTest{ref: ref, command: command, left: watch.def.Times}
	watch.test.wait(watch.def, b.now())
	return nil
}

// awayFrom names a device that a test needs and that is not connected, or "".
func (b *Bench) awayFrom(def model.BenchStopwatch) string {
	for _, id := range []string{lampOf(def).Device, def.Stop.Device} {
		if id == RobotDevice || id == MarkDevice {
			continue
		}
		if info, ok := b.devices.Device(id); !ok {
			return id
		} else if !info.Online {
			return info.Name
		}
	}
	return ""
}

// wait sets when the lamp goes on next. Nobody can know it to the second and start early.
func (test *lampTest) wait(def model.BenchStopwatch, now time.Time) {
	pause := def.PauseSec * (2.0 + 2.0*rand.Float64()) / 3
	test.next = now.Add(time.Duration(pause * float64(time.Second)))
}

// StopTest ends a test before its time.
func (b *Bench) StopTest(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	watch := b.watches[id]
	if watch == nil {
		return fmt.Errorf("there is no test %q", id)
	}
	b.endTest(watch, "")
	return nil
}

// endTest ends a test if one goes on, and gives its lamp back. The caller holds mu.
func (b *Bench) endTest(watch *watch, note string) {
	if watch.test == nil {
		return
	}
	b.lampOff(watch)
	watch.test, watch.note = nil, note
}

func (b *Bench) lampOff(watch *watch) {
	watch.running = false
	delete(b.hands, watch.test.ref)
	_ = b.apply(watch.test.ref)
}

// answered takes one time of a test, and goes on to the next.
func (b *Bench) answered(watch *watch, value, exact float64, missed bool, at time.Time) {
	b.lampOff(watch)
	b.result(watch, value, exact, missed, at)
	test := watch.test
	if test.done++; missed {
		test.missed++
	}
	if test.left--; test.left == 0 {
		watch.test = nil
		return
	}
	test.wait(watch.def, b.now())
}

// tickTest moves a test on. left means that nobody has the page open any more. The caller holds mu.
func (b *Bench) tickTest(watch *watch, now time.Time, left bool) {
	test := watch.test
	if test == nil {
		return
	}
	longest := time.Duration(watch.def.LongestSec * float64(time.Second))
	switch {
	case left:
		b.endTest(watch, "The test ended: nobody had the page open.")
	case b.inMatch || b.official:
		b.endTest(watch, "The test ended: a match is on the field.")
	case b.stop != "":
		b.endTest(watch, "The test ended: "+b.stop+".")
	case watch.running:
		// A little later than the limit, for an answer that is still on its way.
		if now.Sub(watch.started.at) > longest+lateByNetwork {
			b.answered(watch, watch.def.LongestSec, 0, true, now)
		}
	case now.Before(test.next):
	case b.holdsAlready(watch.def.Stop):
		if now.Sub(test.next) > longest {
			b.endTest(watch, "The test ended: its sensor stayed as it should only become after the lamp.")
		}
	default:
		channel, err := b.output(test.ref)
		if err == nil {
			err = b.show(test.ref, channel, test.command)
		}
		if err != nil {
			b.endTest(watch, "The test ended: "+err.Error()+".")
			return
		}
		// The lamp is on a little after it is told to be.
		watch.running, watch.started = true, moment{now, 0, lateByNetwork}
		b.note("Lamp on: "+watch.def.Name, test.ref.String(), watch.started)
	}
}

// holdsAlready reports whether a switch is already as a trigger waits for it to become, so that it cannot.
func (b *Bench) holdsAlready(trigger model.BenchTrigger) bool {
	ref := device.ChannelRef{Device: trigger.Device, Channel: trigger.Channel}
	info, ok := b.devices.Device(ref.Device)
	if !ok || info.Manifest == nil {
		return false
	}
	channel, seen := info.Manifest.Channel(ref.Channel), b.sensors[ref]
	return channel != nil && channel.Type == device.TypeDigital && seen != nil && seen.known &&
		(seen.value != 0.0) == !trigger.Off
}
