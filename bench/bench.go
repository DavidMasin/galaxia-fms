// Package bench makes the field's electronics useful to the people who write robot code, while no match is played. It
// counts what the sensors see, measures times between two of them, keeps outputs switched on by hand, and shares all of
// it with the robot's own program over NetworkTables (link.go), which may switch lamps, LEDs, displays and sounds in
// turn.
//
// Nothing here moves anything or stops anything. A stop of the field works as ever, and the robot's program is told
// about it, but that is news for the program and not an emergency stop.
package bench

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	eventBuffer = 4096
	// HandTime is how long an output stays as a person switched it, if nobody switches it back.
	HandTime = 30 * time.Minute
	// WatchTime is how long it stays so with no page or phone open that shows it.
	WatchTime = 20 * time.Second
	// The pseudo devices of stopwatch triggers.
	RobotDevice = "robot"
	MarkDevice  = "mark"
)

// Options are what a bench is built with.
type Options struct {
	Devices  *device.Manager
	Database *model.Database // SetDatabase replaces it.
	Bus      *bus.Bus
	// Robot is asked from any goroutine.
	Robot Robot
	// Program says which program is on the robot now, and which recording of the robot goes on. May be nil.
	Program func() Program
	// Mark puts a moment into the robot's recording, with how far off it may be. May be nil.
	Mark func(text, source string, at time.Time, exact time.Duration)
	Now  func() time.Time
}

// Bench is the setup of the active field profile at work.
//
// Threading: mu guards what is below it. The bus events are handled on a goroutine of the bench's own, the output tick
// comes on the arena's, the robot link has its own, and pages call the rest. Under mu only the device manager is
// called, which never calls back. storeMu is taken before mu and guards the database.
type Bench struct {
	options Options
	devices *device.Manager
	now     func() time.Time

	storeMu sync.Mutex
	db      *model.Database

	mu       sync.Mutex
	set      model.BenchSet
	profile  string
	sensors  map[device.ChannelRef]*sensor
	watches  map[string]*watch
	hands    map[device.ChannelRef]hand
	asks     map[device.ChannelRef]*ask
	watched  time.Time // When somebody who may switch outputs last looked.
	inMatch  bool
	official bool // A match of a tournament is loaded or played: robots are left alone.
	stop     string
	link     link
	started  time.Time // When the program on the robot was first seen.
	problems []Problem

	// What is to be stored and told once mu is released; settle does it.
	ran     []any
	done    []model.BenchResult
	marks   []markNote
	pending chan struct{}

	settleMu  sync.Mutex // Taken before storeMu and mu.
	marksFrom time.Time  // The minute that marksIn counts the marks of. Guarded by settleMu.
	marksIn   int
}

type hand struct {
	command *device.Command
	until   time.Time
}

// ask is what the robot's program wants of an output.
type ask struct {
	value   any
	command *device.Command
	problem string
}

// Problem is something the robot's program asked for and did not get.
type Problem struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

// New builds a bench and hooks it to the manager's output ticks. Nothing is read before SetDatabase, and nothing
// listens or connects before Start.
func New(options Options) *Bench {
	b := &Bench{
		options: options, devices: options.Devices, now: options.Now, db: options.Database,
		sensors: map[device.ChannelRef]*sensor{}, watches: map[string]*watch{}, hands: map[device.ChannelRef]hand{},
		asks: map[device.ChannelRef]*ask{}, pending: make(chan struct{}, 1),
	}
	if b.now == nil {
		b.now = time.Now
	}
	if b.options.Robot == nil {
		b.options.Robot = &OnlyTeam{Teams: func() []int { return nil }}
	}
	b.link.init()
	b.devices.OnOutputTick(b.onOutputTick)
	return b
}

// Start listens to the devices and keeps the robot link, until the context ends.
func (b *Bench) Start(ctx context.Context) {
	events := b.options.Bus.Subscribe([]string{"device", "robot", "motion.stopped", "outputs.off"}, eventBuffer)
	go func() {
		defer events.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-events.C:
				b.handle(event)
				b.settle()
			case <-b.pending:
				b.settle()
			}
		}
	}()
	go b.runLink(ctx)
}

// SetDatabase takes a database into use, and with it the setup of the active field profile.
func (b *Bench) SetDatabase(db *model.Database) error {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	b.db = db
	return b.reload()
}

// reload reads the setup of the active field profile. The caller holds storeMu.
func (b *Bench) reload() error {
	profile := b.devices.Profile()
	set := &model.BenchSet{}
	record, err := b.db.GetFieldProfileByName(profile)
	if err == nil && record != nil {
		set, err = b.db.GetBenchSet(record.Id)
	}
	if err != nil {
		return fmt.Errorf("the setup of the Programming page could not be read: %w", err)
	}
	results, err := b.db.GetBenchResults(profile)
	if err != nil {
		return fmt.Errorf("the results of the Programming page could not be read: %w", err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.profile = profile
	b.use(*set)
	for _, watch := range b.watches {
		watch.results = nil
	}
	for _, result := range results {
		if watch := b.watches[result.Measurement]; watch != nil {
			watch.results = append(watch.results, result)
		}
	}
	return nil
}

// use puts a setup in force. Stopwatches that stay the same keep their runs. The caller holds mu.
func (b *Bench) use(set model.BenchSet) {
	watches := make(map[string]*watch, len(set.Stopwatches))
	for _, def := range set.Stopwatches {
		old := b.watches[def.Id]
		if old == nil || !measuresSame(old.def, def) {
			old = &watch{}
		}
		old.def = def
		watches[def.Id] = old
	}
	for id, old := range b.watches {
		if watches[id] != old {
			b.endTest(old, "")
		}
	}
	b.set, b.watches = set, watches
	for ref, asked := range b.asks {
		b.weigh(ref, asked)
	}
	b.applyAll()
	b.link.wake()
}

// change stores a changed setup of the active field profile and puts it in force.
func (b *Bench) change(change func(set *model.BenchSet) error) error {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	record, err := b.db.GetFieldProfileByName(b.devices.Profile())
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("there is no field profile %q", b.devices.Profile())
	}
	set, err := b.db.GetBenchSet(record.Id)
	if err != nil {
		return err
	}
	if err = change(set); err != nil {
		return err
	}
	if err = b.db.SaveBenchSet(set); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.use(*set)
	return nil
}

// SetRobotLink switches the connection to the robot's program on or off.
func (b *Bench) SetRobotLink(on bool) error {
	return b.change(func(set *model.BenchSet) error {
		set.RobotLink = on
		return nil
	})
}

// LetRobotSwitch says whether the robot's program may switch an output.
func (b *Bench) LetRobotSwitch(ref device.ChannelRef, may bool) error {
	if may {
		if _, err := b.output(ref); err != nil {
			return err
		}
	}
	return b.change(func(set *model.BenchSet) error {
		set.RobotOutputs = slices.DeleteFunc(set.RobotOutputs, func(name string) bool { return name == ref.String() })
		if may {
			set.RobotOutputs = append(set.RobotOutputs, ref.String())
			sort.Strings(set.RobotOutputs)
		}
		return nil
	})
}

// output returns an output that may be switched here: any of a known device that moves nothing.
func (b *Bench) output(ref device.ChannelRef) (*device.Channel, error) {
	info, ok := b.devices.Device(ref.Device)
	if !ok || info.Manifest == nil || info.BuiltIn {
		return nil, fmt.Errorf("there is no device %q", ref.Device)
	}
	channel := info.Manifest.Channel(ref.Channel)
	if channel == nil || channel.Dir != device.DirOut {
		return nil, fmt.Errorf("device %q has no output %q", ref.Device, ref.Channel)
	}
	for _, part := range b.devices.MovingParts() {
		if part.Device == ref.Device && part.Channel == ref.Channel {
			return nil, fmt.Errorf("%s moves something: move it with its button on the Field control page", part.Name)
		}
	}
	if device.CouldDrive(channel.Type) && !slices.Contains(info.NothingMoves, ref.Channel) {
		return nil, fmt.Errorf(
			"%s may be a motor: somebody who sets up devices says first, on the Programming page, that nothing moves on it",
			channel.DisplayName(),
		)
	}
	return channel, nil
}

// SetNothingMoves takes down what a person says about an output that could drive a motor. Until somebody is sure, it
// stays off here, for a hand and for robot code.
func (b *Bench) SetNothingMoves(ref device.ChannelRef, sure bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.devices.SetNothingMoves(ref, sure); err != nil {
		return err
	}
	if !sure {
		delete(b.hands, ref)
	}
	if asked := b.asks[ref]; asked != nil {
		b.weigh(ref, asked)
	}
	return b.apply(ref)
}

// Switch keeps an output as a person says until it is given nil, a match is about to start, or its time is over.
func (b *Bench) Switch(ref device.ChannelRef, command *device.Command) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if command == nil {
		delete(b.hands, ref)
		return b.apply(ref)
	}
	channel, err := b.output(ref)
	if err != nil {
		return err
	}
	if b.inMatch {
		return fmt.Errorf("not while a match is running")
	}
	b.watched = b.now()
	return b.show(ref, channel, command)
}

// show keeps an output at a command. The caller holds mu, and has asked output() about it.
func (b *Bench) show(ref device.ChannelRef, channel *device.Channel, command *device.Command) error {
	if err := b.devices.KeepOutput(ref, command); err != nil {
		return err
	}
	if channel.Type != device.TypeSound {
		b.hands[ref] = hand{command: command.Clone(), until: b.now().Add(HandTime)}
	}
	return nil
}

// apply gives an output what a person's hand says, or else what the robot's program asks, or else gives it back. The
// caller holds mu.
func (b *Bench) apply(ref device.ChannelRef) error {
	if b.inMatch {
		return nil // The manager has let go of it.
	}
	if hand, ok := b.hands[ref]; ok {
		return b.devices.KeepOutput(ref, hand.command)
	}
	if asked := b.asks[ref]; asked != nil && !b.official && asked.command != nil && asked.command.Play == "" {
		return b.devices.KeepOutput(ref, asked.command)
	}
	return b.devices.KeepOutput(ref, nil)
}

func (b *Bench) applyAll() {
	for ref := range b.asks {
		if err := b.apply(ref); err != nil {
			b.refuse(ref, err)
		}
	}
}

// onOutputTick follows the match and ends what a person left switched on.
func (b *Bench) onOutputTick(snapshot *device.Snapshot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	inMatch := snapshot.Clock.State == "countdown" || snapshot.Clock.State == "running"
	if inMatch != b.inMatch {
		b.inMatch = inMatch
		if inMatch {
			clear(b.hands)
		} else {
			b.applyAll()
		}
	}
	left := now.Sub(b.watched) > WatchTime
	for ref, hand := range b.hands {
		if left || !now.Before(hand.until) {
			delete(b.hands, ref)
			_ = b.apply(ref)
		}
	}
	for _, watch := range b.watches {
		b.expire(watch, now)
		b.tickTest(watch, now, left)
	}
	b.wakeSettle()
}

// Watched says that somebody who may switch outputs has the page or the app open. What they switched on goes off by
// itself when they are gone.
func (b *Bench) Watched() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.watched = b.now()
}

// SetField tells the bench which stop of the field is pressed, in words, or "" for none, and whether a match of a
// tournament is on the field, in which robots get nothing from here. The arena calls it on every pass of its loop.
func (b *Bench) SetField(stop string, official bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if stop != b.stop {
		b.stop = stop
		b.shareStop()
	}
	if official != b.official {
		b.official = official
		b.applyAll()
		b.link.wake()
	}
}

// MoveDevice makes the setup of every field profile name a new device in place of an old one.
func (b *Bench) MoveDevice(from, to string, channels map[string]string) error {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	sets, err := b.db.GetAllBenchSets()
	if err != nil {
		return err
	}
	moved := func(channel string) string {
		if channels[channel] != "" {
			return channels[channel]
		}
		return channel
	}
	for i := range sets {
		set := &sets[i]
		for j, name := range set.RobotOutputs {
			if id, channel, _ := strings.Cut(name, "/"); id == from {
				set.RobotOutputs[j] = to + "/" + moved(channel)
			}
		}
		for j := range set.Stopwatches {
			watch := &set.Stopwatches[j]
			for _, trigger := range []*model.BenchTrigger{&watch.Start, &watch.Stop} {
				if trigger.Device == from {
					trigger.Device, trigger.Channel = to, moved(trigger.Channel)
				}
			}
			if id, channel, _ := strings.Cut(watch.Lamp, "/"); id == from {
				watch.Lamp = to + "/" + moved(channel)
			}
		}
		if err = b.db.SaveBenchSet(set); err != nil {
			return err
		}
	}
	return b.reload()
}

// ChannelsOf returns the channels of a device that the setup of any field profile names.
func (b *Bench) ChannelsOf(deviceID string) ([]string, error) {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	sets, err := b.db.GetAllBenchSets()
	if err != nil {
		return nil, err
	}
	var channels []string
	add := func(id, channel string) {
		if id == deviceID && !slices.Contains(channels, channel) {
			channels = append(channels, channel)
		}
	}
	for _, set := range sets {
		for _, name := range set.RobotOutputs {
			id, channel, _ := strings.Cut(name, "/")
			add(id, channel)
		}
		for _, watch := range set.Stopwatches {
			add(watch.Start.Device, watch.Start.Channel)
			add(watch.Stop.Device, watch.Stop.Channel)
			if id, channel, isTest := strings.Cut(watch.Lamp, "/"); isTest {
				add(id, channel)
			}
		}
	}
	sort.Strings(channels)
	return channels, nil
}
