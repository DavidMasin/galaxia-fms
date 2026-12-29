// The robot link: a NetworkTables connection to the robot, on which the field's sensors appear to the robot's program,
// to dashboards and to the robot's own log. The topics are described in docs/programming.md.

package bench

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"math"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	robotPort     = "5810"
	linkRetry     = 3 * time.Second
	linkDial      = 3 * time.Second
	heartbeatTime = 500 * time.Millisecond
	queueLimit    = 5000
	problemLimit  = 10

	topicRoot = "/Galaxia/"
	askRoot   = topicRoot + "Ask/"
	markRoot  = topicRoot + "Mark/"
	usesRoot  = topicRoot + "Uses/"

	usesLimit = 200
)

var errQueueFull = errors.New("the robot did not take the field's values fast enough")

type update struct {
	topic string
	kind  string
	value any
	at    time.Time // When it happened, or zero for now.
}

// link is the state of the connection. Bench.mu guards it.
type link struct {
	connected bool
	address   string
	problem   string
	overrun   bool
	queue     []update
	marks     map[string]bool
	uses      map[string]string // What the program says it reads and asks for, by "device/channel".
	signal    chan struct{}     // Something to send, or the setup changed.
}

func (l *link) init() {
	l.signal, l.marks, l.uses = make(chan struct{}, 1), map[string]bool{}, map[string]string{}
}

func (l *link) wake() {
	select {
	case l.signal <- struct{}{}:
	default:
	}
}

// send queues a value for the robot, if it is connected. The caller holds mu.
func (l *link) send(topic, kind string, value any) {
	l.sendAt(topic, kind, value, time.Time{})
}

func (l *link) sendAt(topic, kind string, value any, at time.Time) {
	if !l.connected {
		return
	}
	if len(l.queue) >= queueLimit {
		l.overrun = true
	} else {
		l.queue = append(l.queue, update{topic: topicRoot + topic, kind: kind, value: value, at: at})
	}
	l.wake()
}

func (b *Bench) shareSensor(ref device.ChannelRef, channel *device.Channel, seen *sensor, at time.Time) {
	kind, value := "double", seen.value
	switch channel.Type {
	case device.TypeDigital:
		kind, value = "boolean", seen.value != 0.0
		b.link.sendAt("Count/"+ref.String(), "int", seen.total, at)
	case device.TypeText:
		kind = "string"
	}
	b.link.sendAt("Field/"+ref.String(), kind, value, at)
}

func (b *Bench) sharePresence(id string, online bool) {
	b.link.send("Field/"+id+"/Online", "boolean", online)
}

func (b *Bench) shareStop() {
	b.link.send("Stopped", "boolean", b.stop != "")
	b.link.send("StopReason", "string", b.stop)
}

func (b *Bench) shareRun(id string, run Run) {
	b.link.send("Stopwatch/"+id, "double", run.Seconds)
}

// shareAll tells a robot that has just connected everything as it stands.
func (b *Bench) shareAll() {
	infos := b.devices.Devices()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shareStop()
	for _, info := range infos {
		if info.State != model.DeviceApproved || info.Manifest == nil {
			continue
		}
		b.sharePresence(info.ID, info.Online)
		for _, channel := range info.Manifest.Channels {
			ref := device.ChannelRef{Device: info.ID, Channel: channel.ID}
			if channel.Dir != device.DirIn {
				continue
			}
			if seen := b.sensors[ref]; seen != nil && seen.known {
				b.shareSensor(ref, channel, seen, time.Time{})
			} else if value, ok := info.Inputs[channel.ID]; ok && info.Online {
				b.shareSensor(ref, channel, &sensor{value: value.Value}, time.Time{})
			}
		}
	}
	for id, watch := range b.watches {
		if len(watch.runs) > 0 {
			b.shareRun(id, watch.runs[len(watch.runs)-1])
		}
		if len(watch.results) > 0 {
			b.link.send("Measure/"+id, "double", watch.results[len(watch.results)-1].Value)
		}
	}
}

// target is where to connect to now, or "" and why not.
func (b *Bench) target() (address, problem string) {
	b.mu.Lock()
	on, official := b.set.RobotLink, b.official
	b.mu.Unlock()
	if !on {
		return "", ""
	}
	if official {
		return "", "The robots are left alone while a match of a tournament is on the field."
	}
	host := b.options.Robot.Address()
	if host == "" {
		return "", "Galaxia does not know which robot it is: choose its team on Run, Robot, Settings."
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host, ""
	}
	return net.JoinHostPort(host, robotPort), ""
}

// runLink keeps a connection to the robot while the link is on. A robot that is off is normal, so it tries again
// without a word.
func (b *Bench) runLink(ctx context.Context) {
	for ctx.Err() == nil {
		address, problem := b.target()
		if address != "" {
			err := b.follow(ctx, address)
			problem = "The robot does not answer at " + address + "."
			if errors.Is(err, errQueueFull) {
				problem = "Connecting again: " + err.Error() + "."
			}
		}
		b.mu.Lock()
		b.link.address, b.link.problem = address, problem
		b.mu.Unlock()
		timer := time.NewTimer(linkRetry)
		select {
		case <-ctx.Done():
		case <-b.link.signal:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// follow holds one connection until it ends or the link is to go elsewhere.
func (b *Bench) follow(ctx context.Context, address string) error {
	dial, cancel := context.WithTimeout(ctx, linkDial)
	client, err := nt4.Dial(dial, address, "galaxia-field")
	cancel()
	if finder, ok := b.options.Robot.(interface{ Tried(string, bool) }); ok {
		host, _, _ := net.SplitHostPort(address)
		finder.Tried(host, err == nil)
	}
	if err != nil {
		return err
	}
	defer client.Close()
	b.mu.Lock()
	b.link.connected, b.link.address, b.link.problem = true, address, ""
	b.link.overrun, b.link.queue = false, nil
	clear(b.link.marks)
	clear(b.link.uses)
	b.mu.Unlock()
	defer b.unlink()
	b.shareAll()
	if err = client.Subscribe([]string{askRoot, markRoot, usesRoot}, true, func(value nt4.Value) {
		b.fromRobot(value, client.LocalTime(value.TimestampUs))
	}); err != nil {
		return err
	}

	publishers := map[string]*nt4.Publisher{}
	set := func(value update) error {
		// A channel whose type changed with its board's program becomes another topic of the same name.
		key := value.kind + " " + value.topic
		if publishers[key] == nil {
			publisher, err := client.Publish(value.topic, value.kind)
			if err != nil {
				return err
			}
			publishers[key] = publisher
		}
		if value.at.IsZero() {
			return publishers[key].Set(value.value)
		}
		return publishers[key].SetAt(value.value, value.at)
	}
	beat := time.NewTicker(heartbeatTime)
	defer beat.Stop()
	for beats := int64(0); ; {
		b.mu.Lock()
		queue, overrun := b.link.queue, b.link.overrun
		b.link.queue = nil
		b.mu.Unlock()
		if overrun {
			return errQueueFull
		}
		for _, value := range queue {
			if err = set(value); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-client.Done():
			return client.Err()
		case <-b.link.signal:
			if now, _ := b.target(); now != address {
				b.link.wake()
				return nil
			}
		case <-beat.C:
			beats++
			if err = set(update{topic: topicRoot + "Heartbeat", kind: "int", value: beats}); err != nil {
				return err
			}
		}
	}
}

// unlink ends everything the robot's program asked for: it cannot take it back any more.
func (b *Bench) unlink() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.link.connected, b.link.queue = false, nil
	asks := b.asks
	b.asks = map[device.ChannelRef]*ask{}
	for ref := range asks {
		_ = b.apply(ref)
	}
}

// fromRobot takes in one value of the robot's program, and when it was set by this computer's clock. It runs on the
// connection's reading goroutine.
func (b *Bench) fromRobot(value nt4.Value, set time.Time) {
	if name, ok := strings.CutPrefix(value.Topic, usesRoot); ok {
		what, _ := value.Value.(string)
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, known := b.link.uses[name]; known || len(b.link.uses) < usesLimit {
			b.link.uses[name] = what
		}
		return
	}
	if name, ok := strings.CutPrefix(value.Topic, markRoot); ok {
		on, isFlag := value.Value.(bool)
		b.mu.Lock()
		defer b.mu.Unlock()
		if !isFlag {
			b.report(fmt.Sprintf("The mark %s is not a boolean.", name))
			return
		}
		// The first value only says how it stands, unless it is on: a program that starts sets a mark by turning it on.
		was, known := b.link.marks[name]
		if !known && len(b.link.marks) >= usesLimit {
			return // More names than any person gives.
		}
		b.link.marks[name] = on
		if was != on && (known || on) {
			when := robotMoment(b.now(), set, value.TimestampUs)
			if on && validMark(name) {
				b.note("Robot code: "+name, "mark/"+name, when)
			}
			b.fire(MarkDevice, name, on, 1, when)
			b.wakeSettle()
		}
		return
	}
	id, channel, ok := strings.Cut(strings.TrimPrefix(value.Topic, askRoot), "/")
	if !ok {
		return
	}
	ref := device.ChannelRef{Device: id, Channel: channel}
	b.mu.Lock()
	defer b.mu.Unlock()
	asked := &ask{value: value.Value}
	b.asks[ref] = asked
	b.weigh(ref, asked)
	if asked.command != nil && asked.command.Play != "" {
		if !b.inMatch && !b.official {
			if err := b.devices.KeepOutput(ref, asked.command); err != nil {
				b.refuse(ref, err)
			}
		}
		return
	}
	if err := b.apply(ref); err != nil {
		b.refuse(ref, err)
	}
}

// weigh works out what an ask comes to under the setup in force. The caller holds mu.
func (b *Bench) weigh(ref device.ChannelRef, asked *ask) {
	asked.command, asked.problem = nil, ""
	channel, err := b.output(ref)
	if err == nil && !slices.Contains(b.set.RobotOutputs, ref.String()) {
		err = fmt.Errorf("the robot may not switch it: allow that on the Programming page")
	}
	if err == nil {
		asked.command, err = CommandFor(channel.Type, asked.value)
	}
	if err != nil {
		b.refuse(ref, err)
	}
}

// refuse notes why the robot's program did not get what it asked for. The caller holds mu.
func (b *Bench) refuse(ref device.ChannelRef, err error) {
	if asked := b.asks[ref]; asked != nil {
		asked.command, asked.problem = nil, err.Error()
	}
	b.report(ref.String() + ": " + err.Error())
}

func (b *Bench) report(text string) {
	if n := len(b.problems); n > 0 && b.problems[n-1].Text == text {
		b.problems[n-1].Time = b.now()
		return
	}
	if b.problems = append(b.problems, Problem{Time: b.now(), Text: text}); len(b.problems) > problemLimit {
		b.problems = b.problems[1:]
	}
	b.link.send("Problem", "string", text)
}

var colours = map[string]string{
	"red": "#ff0000", "green": "#00ff00", "blue": "#0000ff", "yellow": "#ffc800", "orange": "#ff6000",
	"purple": "#a000ff", "white": "#ffffff", "black": "#000000",
}

var colourPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// CommandFor turns a value as robot code writes it into what an output of a type is told: true or false for a lamp or a
// relay, 0 to 1 for a level, a text or a number for a display, the name of a sound, and for LEDs words such as "green",
// "blink #ff0000 200", "progress green 0.5" or "off". An empty text gives the output back (nil).
func CommandFor(channelType string, value any) (*device.Command, error) {
	if value == "" {
		return nil, nil
	}
	number := math.NaN()
	switch v := value.(type) {
	case bool:
		number = 0
		if v {
			number = 1
		}
	case int64:
		number = float64(v)
	case float64:
		number = v
	}
	text, isText := value.(string)
	switch channelType {
	case device.TypeDigital, device.TypeRelay:
		if math.IsNaN(number) {
			return nil, fmt.Errorf("it takes true or false")
		}
		if number != 0 {
			number = 1
		}
		return &device.Command{V: &number}, nil
	case device.TypePWM:
		if math.IsNaN(number) {
			return nil, fmt.Errorf("it takes a number from 0 to 1")
		}
		number = max(0, min(1, number))
		return &device.Command{V: &number}, nil
	case device.TypeDisplay:
		if isText {
			return &device.Command{Text: &text}, nil
		}
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("it takes a text or a number")
		}
		return &device.Command{V: &number}, nil
	case device.TypeSound:
		if !isText {
			return nil, fmt.Errorf("it takes the name of a sound")
		}
		return &device.Command{Play: text}, nil
	case device.TypeLEDStrip:
		if !isText {
			return nil, fmt.Errorf(`it takes words such as "green" or "blink red"`)
		}
		return stripCommand(text)
	}
	return nil, fmt.Errorf("it is not an output that can be switched")
}

func stripCommand(text string) (*device.Command, error) {
	command := &device.Command{}
	for i, word := range strings.Fields(strings.ToLower(text)) {
		if named := colours[word]; named != "" {
			word = named
		}
		number, err := strconv.ParseFloat(word, 64)
		switch {
		case colourPattern.MatchString(word):
			if len(command.C) == 2 {
				return nil, fmt.Errorf("%q has more than two colours", text)
			}
			command.C = append(command.C, word)
		case err == nil && command.P == device.PatternProgress && number >= 0 && number <= 1:
			command.V = &number
		case err == nil && command.P != device.PatternProgress && number >= 20 && number <= 60000:
			command.Ms = int(number)
		case i == 0 && slices.Contains(patterns, word):
			command.P = word
		default:
			return nil, fmt.Errorf("%q: %q is not a pattern, a colour or a time in ms", text, word)
		}
	}
	if command.P == "" {
		command.P = device.PatternSolid
	}
	if len(command.C) == 0 && command.P != device.PatternOff && command.P != device.PatternRainbow {
		return nil, fmt.Errorf("%q needs a colour", text)
	}
	return command, nil
}

var patterns = []string{
	device.PatternOff, device.PatternSolid, device.PatternBlink, device.PatternPulse, device.PatternChase,
	device.PatternRainbow, device.PatternProgress,
}
