package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	topicRoot     = "/Galaxia/"
	heartbeatTime = 500 * time.Millisecond
	retryTime     = time.Second
	// pulseTime is how long a sensor stays on for one click, as when a game piece passes a beam.
	pulseTime = 150 * time.Millisecond
	most      = 100 // Sensors, lamps, marks or stopwatches.
)

// The kinds of a sensor.
const (
	Switch  = "switch" // On or off, such as a beam or a button.
	Counter = "counter"
	Number  = "number"
	Text    = "text"
)

// Sensor is a pretended input of a field device. Its name is the device and the channel, such as "goal/beam".
type Sensor struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// After makes it come on by itself some time after robot code set a mark, as a ball reaches the goal after a shot.
	After *After `json:"after,omitempty"`

	on     bool
	number float64
	text   string
	count  int64
	// turn tells a click's pulse whether somebody switched the sensor since.
	turn int
}

// After is what a sensor does by itself: it comes on Seconds after Mark, Percent of the times.
type After struct {
	Mark    string  `json:"mark"`
	Seconds float64 `json:"seconds"`
	Percent float64 `json:"percent"`
}

// Stopwatch goes from one moment to another: "goal/beam" when the sensor comes on, or "mark/shot".
type Stopwatch struct {
	Id    string `json:"id"`
	Start string `json:"start"`
	Stop  string `json:"stop"`

	started time.Time
	last    float64
	count   int
}

type lamp struct {
	value any
	at    time.Time
	sound bool
}

type mark struct {
	on    bool
	count int
	at    time.Time
}

type update struct {
	topic string // Without the root.
	kind  string
	value any
}

// Field is the pretended field: what its sensors say, and what the robot code asked for.
type Field struct {
	file string

	mu        sync.Mutex
	sensors   []*Sensor
	watches   []*Stopwatch
	away      map[string]bool // Devices that lost their connection.
	silent    bool            // As with no field there.
	stopped   bool
	connected bool
	// generation counts the connections, so that a value of an old one is not taken for the new one's. Raising it ends
	// the connection and makes another at once.
	generation int
	problem    string
	queue      []update
	signal     chan struct{}
	// What the robot code said on this connection.
	uses  map[string]string
	lamps map[string]*lamp
	marks map[string]*mark
	code  map[string]string
}

type saved struct {
	Sensors     []*Sensor    `json:"sensors"`
	Stopwatches []*Stopwatch `json:"stopwatches"`
}

// NewField reads the sensors and stopwatches of the last time from a file, if it is there.
func NewField(file string) (*Field, error) {
	field := &Field{file: file, away: map[string]bool{}, signal: make(chan struct{}, 1)}
	field.forgetCode()
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return field, nil
	} else if err != nil {
		return nil, err
	}
	var kept saved
	if err = json.Unmarshal(data, &kept); err != nil {
		return nil, fmt.Errorf("%s cannot be read; correct it or move it away: %w", file, err)
	}
	for _, sensor := range kept.Sensors {
		if err = field.addSensor(sensor); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	for _, watch := range kept.Stopwatches {
		if err = field.addStopwatch(watch); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return field, nil
}

// save keeps the sensors and stopwatches. The caller holds mu.
func (field *Field) save() error {
	data, err := json.MarshalIndent(saved{Sensors: field.sensors, Stopwatches: field.watches}, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(field.file), 0o755); err == nil {
		err = os.WriteFile(field.file+".new", append(data, '\n'), 0o644)
	}
	if err == nil {
		err = os.Rename(field.file+".new", field.file)
	}
	if err != nil {
		return fmt.Errorf("it works now, but could not be kept for the next time: %w", err)
	}
	return nil
}

func (field *Field) forgetCode() {
	field.uses, field.lamps = map[string]string{}, map[string]*lamp{}
	field.marks, field.code = map[string]*mark{}, map[string]string{}
}

// The names of real devices and channels.
var namePattern = regexp.MustCompile(`^[a-z0-9-]{1,40}/[a-z0-9_]{1,40}$`)

func (field *Field) sensor(name string) *Sensor {
	i := slices.IndexFunc(field.sensors, func(sensor *Sensor) bool { return sensor.Name == name })
	if i < 0 {
		return nil
	}
	return field.sensors[i]
}

func checkAfter(after *After) error {
	if after == nil {
		return nil
	}
	if after.Mark == "" {
		return errors.New("which mark does it wait for?")
	}
	if !(after.Seconds >= 0 && after.Seconds <= 60 && after.Percent >= 0 && after.Percent <= 100) {
		return errors.New("it comes on 0 to 60 seconds after the mark, 0 to 100 percent of the times")
	}
	return nil
}

func (field *Field) addSensor(sensor *Sensor) error {
	if sensor == nil || !namePattern.MatchString(sensor.Name) {
		return errors.New(`a sensor's name is that of its device and its channel, such as "goal/beam"`)
	}
	if !slices.Contains([]string{Switch, Counter, Number, Text}, sensor.Kind) {
		return fmt.Errorf("%s: there is no kind of sensor %q", sensor.Name, sensor.Kind)
	}
	if err := checkAfter(sensor.After); err != nil {
		return fmt.Errorf("%s: %w", sensor.Name, err)
	}
	if field.sensor(sensor.Name) != nil {
		return fmt.Errorf("there is a sensor %s already", sensor.Name)
	}
	if len(field.sensors) >= most {
		return errors.New("there are too many sensors")
	}
	field.sensors = append(field.sensors, sensor)
	slices.SortFunc(field.sensors, func(a, b *Sensor) int { return strings.Compare(a.Name, b.Name) })
	return nil
}

func (field *Field) addStopwatch(watch *Stopwatch) error {
	if watch == nil || !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`).MatchString(watch.Id) {
		return errors.New(`a stopwatch has an id of small letters, digits and dashes, such as "line-to-goal"`)
	}
	if watch.Start == "" || watch.Stop == "" {
		return errors.New("a stopwatch goes from one moment to another")
	}
	if slices.ContainsFunc(field.watches, func(other *Stopwatch) bool { return other.Id == watch.Id }) {
		return fmt.Errorf("there is a stopwatch %s already", watch.Id)
	}
	if len(field.watches) >= most {
		return errors.New("there are too many stopwatches")
	}
	field.watches = append(field.watches, watch)
	return nil
}

func (field *Field) send(topic, kind string, value any) {
	if !field.connected {
		return
	}
	field.queue = append(field.queue, update{topic: topic, kind: kind, value: value})
	field.wake()
}

func (field *Field) wake() {
	select {
	case field.signal <- struct{}{}:
	default:
	}
}

// share tells the robot code what a sensor says, with the topics and types of package bench.
func (field *Field) share(sensor *Sensor) {
	switch sensor.Kind {
	case Switch:
		field.send("Count/"+sensor.Name, "int", sensor.count)
		field.send("Field/"+sensor.Name, "boolean", sensor.on)
	case Counter, Number:
		field.send("Field/"+sensor.Name, "double", sensor.number)
	case Text:
		field.send("Field/"+sensor.Name, "string", sensor.text)
	}
}

func deviceOf(name string) string {
	id, _, _ := strings.Cut(name, "/")
	return id
}

func (field *Field) shareStop() {
	reason := ""
	if field.stopped {
		reason = "the field stop is pressed"
	}
	field.send("Stopped", "boolean", field.stopped)
	field.send("StopReason", "string", reason)
}

func (field *Field) shareAll() {
	field.shareStop()
	for _, sensor := range field.sensors {
		field.send("Field/"+deviceOf(sensor.Name)+"/Online", "boolean", !field.away[deviceOf(sensor.Name)])
		field.share(sensor)
	}
	for _, watch := range field.watches {
		if watch.count > 0 {
			field.shareRun(watch)
		}
	}
}

func (field *Field) shareRun(watch *Stopwatch) {
	field.send("Stopwatch/"+watch.Id, "double", watch.last)
	field.send("Measure/"+watch.Id, "double", watch.last)
}

// set switches a sensor on or off. The caller holds mu.
func (field *Field) set(sensor *Sensor, on bool) {
	sensor.turn++
	if field.away[deviceOf(sensor.Name)] || sensor.on == on {
		return
	}
	sensor.on = on
	if on {
		sensor.count++
	}
	field.share(sensor)
	if on {
		field.moment(sensor.Name)
	}
}

// pass is something going by: a switch comes on for a moment, and a counter counts one. The caller holds mu.
func (field *Field) pass(sensor *Sensor) {
	switch {
	case field.away[deviceOf(sensor.Name)]:
	case sensor.Kind == Counter:
		sensor.number++
		field.share(sensor)
		field.moment(sensor.Name)
	case sensor.Kind == Switch:
		field.set(sensor, false)
		field.set(sensor, true)
		turn := sensor.turn
		time.AfterFunc(pulseTime, func() {
			field.mu.Lock()
			defer field.mu.Unlock()
			if sensor.turn == turn {
				field.set(sensor, false)
			}
		})
	}
}

// moment starts and stops the stopwatches that go by it. The caller holds mu.
func (field *Field) moment(name string) {
	now := time.Now()
	for _, watch := range field.watches {
		if watch.Stop == name && !watch.started.IsZero() {
			watch.last = math.Round(now.Sub(watch.started).Seconds()*1e6) / 1e6
			watch.count++
			watch.started = time.Time{}
			field.shareRun(watch)
		}
		if watch.Start == name {
			watch.started = now
		}
	}
}

// Run keeps a connection to the robot program until the context ends.
func (field *Field) Run(ctx context.Context, address string) {
	for ctx.Err() == nil {
		field.mu.Lock()
		silent := field.silent
		field.mu.Unlock()
		if !silent {
			err := field.follow(ctx, address)
			field.mu.Lock()
			if field.problem = ""; err != nil && !errors.Is(err, errRenew) {
				field.problem = err.Error()
			}
			field.mu.Unlock()
			if errors.Is(err, errRenew) {
				continue
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryTime):
		case <-field.signal:
		}
	}
}

var errRenew = errors.New("a new connection is wanted")

func (field *Field) follow(ctx context.Context, address string) error {
	dial, cancel := context.WithTimeout(ctx, 3*time.Second)
	client, err := nt4.Dial(dial, address, "galaxia-pretend-field")
	cancel()
	if err != nil {
		return err
	}
	defer client.Close()
	field.mu.Lock()
	field.generation++
	generation := field.generation
	field.connected, field.queue = true, nil
	field.forgetCode()
	field.shareAll()
	field.mu.Unlock()
	defer func() {
		field.mu.Lock()
		field.connected, field.queue = false, nil
		field.mu.Unlock()
	}()
	// Every folder by itself: the field's own topics need not come back.
	names := []string{topicRoot + "Ask/", topicRoot + "Mark/", topicRoot + "Uses/", topicRoot + "Code/"}
	err = client.Subscribe(names, true, func(value nt4.Value) {
		field.mu.Lock()
		defer field.mu.Unlock()
		if field.generation == generation {
			field.hear(value)
		}
	})
	if err != nil {
		return err
	}
	publishers := map[string]*nt4.Publisher{}
	set := func(value update) error {
		key := value.kind + " " + value.topic
		if publishers[key] == nil {
			publisher, err := client.Publish(topicRoot+value.topic, value.kind)
			if err != nil {
				return err
			}
			publishers[key] = publisher
		}
		return publishers[key].Set(value.value)
	}
	beat := time.NewTicker(heartbeatTime)
	defer beat.Stop()
	for beats := int64(0); ; {
		field.mu.Lock()
		queue, silent, renew := field.queue, field.silent, field.generation != generation
		field.queue = nil
		field.mu.Unlock()
		if silent {
			return nil
		} else if renew {
			return errRenew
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
		case <-field.signal:
		case <-beat.C:
			beats++
			if err = set(update{topic: "Heartbeat", kind: "int", value: beats}); err != nil {
				return err
			}
		}
	}
}

// hear takes in one value of the robot code. The caller holds mu.
func (field *Field) hear(value nt4.Value) {
	folder, name, _ := strings.Cut(strings.TrimPrefix(value.Topic, topicRoot), "/")
	switch folder {
	case "Uses":
		if as, ok := value.Value.(string); ok && len(field.uses) < most {
			field.uses[name] = as
			field.offer(name, as)
		}
	case "Code":
		if text, ok := value.Value.(string); ok && len(field.code) < most {
			field.code[name] = text
		}
	case "Mark":
		on, ok := value.Value.(bool)
		known := field.marks[name]
		if !ok || known == nil && len(field.marks) >= most {
			return
		}
		if known == nil {
			known = &mark{}
			field.marks[name] = known
		}
		if on && !known.on {
			known.count, known.at = known.count+1, time.Now()
			field.moment("mark/" + name)
			field.answer(name)
		}
		known.on = on
	case "Ask":
		// A sound comes with an empty text behind it, which only takes it off the topic.
		if known := field.lamps[name]; known != nil || len(field.lamps) < most {
			if field.uses[name] == "sound" && value.Value == "" {
				return
			}
			field.lamps[name] = &lamp{value: value.Value, at: time.Now(), sound: field.uses[name] == "sound"}
		}
	}
}

// offer adds a sensor that the robot code reads and nobody has made yet, so that there is something to click.
func (field *Field) offer(name, as string) {
	kind := map[string]string{"switch": Switch, "count": Switch, "number": Number, "text": Text}[as]
	if kind == "" || field.sensor(name) != nil {
		return
	}
	// A wrong name stays on the page as one that the code uses.
	if sensor := (&Sensor{Name: name, Kind: kind}); field.addSensor(sensor) == nil {
		field.send("Field/"+deviceOf(name)+"/Online", "boolean", !field.away[deviceOf(name)])
		field.share(sensor)
		_ = field.save()
	}
}

// answer lets the sensors that wait for a mark come on by themselves. The caller holds mu.
func (field *Field) answer(name string) {
	for _, sensor := range field.sensors {
		after := sensor.After
		if after == nil || after.Mark != name || rand.Float64()*100 >= after.Percent {
			continue
		}
		time.AfterFunc(time.Duration(after.Seconds*float64(time.Second)), func() {
			field.mu.Lock()
			defer field.mu.Unlock()
			if field.sensor(sensor.Name) == sensor {
				field.pass(sensor)
			}
		})
	}
}

// Shown is what an output would show.
type Shown struct {
	Name    string          `json:"name"`
	Text    string          `json:"text"`
	Command *device.Command `json:"command"` // Lights as a strip would show them.
	Sound   bool            `json:"sound"`
	Ago     float64         `json:"ago"`
}

func show(name string, asked *lamp) Shown {
	shown := Shown{Name: name, Sound: asked.sound, Ago: time.Since(asked.at).Seconds()}
	switch value := asked.value.(type) {
	case bool:
		shown.Text = map[bool]string{true: "On", false: "Off"}[value]
	case string:
		if shown.Text = value; value == "" {
			shown.Text = "Given back to the field"
		} else if !asked.sound {
			shown.Command, _ = bench.CommandFor(device.TypeLEDStrip, value)
		}
	default:
		shown.Text = fmt.Sprint(value)
	}
	return shown
}
