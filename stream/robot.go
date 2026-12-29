// The robot's data: values that the robot program puts on NetworkTables, as DogLog and other logging libraries do.
// This only ever reads.

package stream

import (
	"context"
	"encoding/binary"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	robotPeriod = 100 * time.Millisecond
	robotRetry  = 3 * time.Second
	// Robots have thousands of topics at most; more than this is not listed.
	maxTopics = 5000
	// A graph shows this many seconds.
	graphSec    = 20
	graphPoints = 100

	// DogLog puts everything under this name until 2026. Unless it is told otherwise it stops while an FMS is attached,
	// and the last values stay on NetworkTables as if they were still true.
	logPrefix = "/Robot/"
	// And under this one from 2027, with an FMS or without.
	newLogPrefix = "/Telemetry/"
	logSilent    = 3 * time.Second
	// WPILib's word about the match; the bit says that an FMS is attached. From 2027 it is a struct of eight bytes, which
	// had another name in the first versions.
	controlWord    = "/FMSInfo/FMSControlWord"
	fmsAttached    = 0x10
	newFmsAttached = 1 << 60
)

var newControlWords = []string{"/DriverStation/ControlWord", "/FMSInfo/ControlWord"}

// Values that DogLog writes fifty times a second and that never stand still on a real robot.
var logPulse = []string{"/Robot/SystemStats/BatteryVoltage", "/Robot/SystemStats/3v3Rail/Voltage",
	"/Robot/SystemStats/5vRail/Voltage", "/Robot/SystemStats/CANBus/Utilization"}

// topicInfo is a topic a person can choose from.
type topicInfo struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Unit  string `json:"unit"`
	Label string `json:"label"`
}

// reading is a tile with its value now.
type reading struct {
	Tile
	Kind  string     `json:"kind"` // number, flag, text, or empty before the first value.
	Value any        `json:"value"`
	Graph []*float64 `json:"graph,omitempty"`
}

type robot struct {
	name    string
	changed chan struct{}

	lock      sync.Mutex
	address   string
	tiles     []Tile
	connected bool
	problem   string
	topics    map[string]nt4.Topic
	values    map[string]any
	graphs    map[string][]*float64
	graphAt   time.Time
	logAt     time.Time // When something of the robot's log last came.
	inMatch   bool      // An FMS is attached to the robot.
}

func newRobot() *robot {
	return &robot{name: "galaxia-stream", changed: make(chan struct{}, 1), topics: map[string]nt4.Topic{},
		values: map[string]any{}, graphs: map[string][]*float64{}}
}

// configure sets where the robot is and what is read from it.
func (robot *robot) configure(config RobotConfig) {
	address, _ := robotAddress(config.Address)
	robot.lock.Lock()
	robot.address, robot.tiles = address, config.Tiles
	robot.lock.Unlock()
	select {
	case robot.changed <- struct{}{}:
	default:
	}
}

// run keeps a connection to the robot. A robot that is off is normal, so it goes on trying without a word.
func (robot *robot) run(ctx context.Context) {
	for ctx.Err() == nil {
		robot.lock.Lock()
		address := robot.address
		robot.lock.Unlock()
		if address != "" {
			robot.follow(ctx, address)
		}
		robot.lock.Lock()
		robot.connected, robot.topics, robot.values = false, map[string]nt4.Topic{}, map[string]any{}
		robot.graphs, robot.inMatch = map[string][]*float64{}, false
		robot.lock.Unlock()
		select {
		case <-ctx.Done():
		case <-robot.changed:
		case <-time.After(robotRetry):
		}
	}
}

// follow reads one connection until it ends or the settings change.
func (robot *robot) follow(ctx context.Context, address string) {
	dial, cancel := context.WithTimeout(ctx, 5*time.Second)
	client, err := nt4.Dial(dial, address, robot.name)
	cancel()
	robot.lock.Lock()
	robot.problem = ""
	if err != nil {
		robot.problem = "The robot does not answer at " + address + "."
	}
	robot.connected = err == nil
	robot.lock.Unlock()
	if err != nil {
		return
	}
	defer client.Close()
	err = client.SubscribeEvery(slices.Concat([]string{controlWord}, newControlWords, logPulse), time.Second, robot.received)
	if err != nil || client.Browse("", robot.announced) != nil || robot.subscribe(client) != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-client.Done():
			return
		case <-robot.changed:
			robot.lock.Lock()
			moved := robot.address != address
			robot.lock.Unlock()
			if moved || robot.subscribe(client) != nil {
				select {
				case robot.changed <- struct{}{}: // Connect again at once.
				default:
				}
				return
			}
		}
	}
}

// subscribe asks for the tiles' values. Values that are no longer shown keep coming until the next connection, which
// is less trouble than following what was asked for before.
func (robot *robot) subscribe(client *nt4.Client) error {
	robot.lock.Lock()
	names := []string{}
	for _, tile := range robot.tiles {
		names = append(names, tile.Topic)
	}
	robot.lock.Unlock()
	if len(names) == 0 {
		return nil
	}
	return client.SubscribeEvery(names, robotPeriod, robot.received)
}

func (robot *robot) received(value nt4.Value) {
	robot.lock.Lock()
	defer robot.lock.Unlock()
	robot.values[value.Topic] = value.Value
	if strings.HasPrefix(value.Topic, logPrefix) {
		robot.logAt = time.Now()
	}
	if word, ok := number(value.Value); ok && value.Topic == controlWord {
		robot.inMatch = int64(word)&fmsAttached != 0
	}
	if word, ok := value.Value.([]byte); ok && len(word) == 8 && slices.Contains(newControlWords, value.Topic) {
		robot.inMatch = binary.LittleEndian.Uint64(word)&newFmsAttached != 0
	}
}

// logStopped says that the robot's log no longer reaches NetworkTables because of the FMS. Without an FMS values that
// stand still are just that, as in a simulated robot. The lock is held.
func (robot *robot) logStopped(now time.Time) bool {
	return robot.connected && robot.inMatch && now.Sub(robot.logAt) > logSilent
}

func (robot *robot) announced(topic nt4.Topic) {
	robot.lock.Lock()
	defer robot.lock.Unlock()
	if len(robot.topics) < maxTopics {
		robot.topics[topic.Name] = topic
	}
}

func isLogged(topic string) bool {
	return strings.HasPrefix(topic, logPrefix) || strings.HasPrefix(topic, newLogPrefix)
}

// list gives the topics whose values can be shown, those of DogLog and other robot logs first.
func (robot *robot) list() []topicInfo {
	robot.lock.Lock()
	defer robot.lock.Unlock()
	topics := []topicInfo{}
	for _, topic := range robot.topics {
		switch topic.Type {
		case "double", "float", "int", "boolean", "string":
		default:
			continue
		}
		if strings.HasPrefix(topic.Name, "$") || strings.Contains(topic.Name, "/.") {
			continue // What the server says about itself, and what dashboards keep for themselves.
		}
		topics = append(topics, topicInfo{topic.Name, topic.Type, topic.Unit, labelFor(topic.Name)})
	}
	sort.Slice(topics, func(i, j int) bool {
		first, second := isLogged(topics[i].Name), isLogged(topics[j].Name)
		if first != second {
			return first
		}
		return topics[i].Name < topics[j].Name
	})
	return topics
}

// sample keeps a point of each graph. It is called ten times a second or less.
func (robot *robot) sample(now time.Time) {
	robot.lock.Lock()
	defer robot.lock.Unlock()
	if now.Sub(robot.graphAt) < graphSec*time.Second/graphPoints {
		return
	}
	robot.graphAt = now
	stopped := robot.logStopped(now)
	for _, tile := range robot.tiles {
		if tile.Style != "graph" {
			continue
		}
		var point *float64
		number, ok := number(robot.values[tile.Topic])
		if ok && !(stopped && strings.HasPrefix(tile.Topic, logPrefix)) {
			point = &number
		}
		graph := append(robot.graphs[tile.Topic], point)
		if len(graph) > graphPoints {
			graph = graph[len(graph)-graphPoints:]
		}
		robot.graphs[tile.Topic] = graph
	}
}

// readings gives the tiles with their values, and whether the robot is there.
func (robot *robot) readings() ([]reading, bool, string) {
	robot.lock.Lock()
	defer robot.lock.Unlock()
	readings := []reading{}
	stopped, problem := robot.logStopped(time.Now()), robot.problem
	for _, tile := range robot.tiles {
		one := reading{Tile: tile}
		if tile.Unit == "" {
			one.Unit = robot.topics[tile.Topic].Unit
		}
		latest := robot.values[tile.Topic]
		if stopped && strings.HasPrefix(tile.Topic, logPrefix) {
			latest = nil // Viewers would take an old value for the present one.
			problem = "The robot's log stopped because an FMS is connected. In the robot's code, give DogLog " +
				"(2026) withNtPublish(true) to see its values in matches."
		}
		switch value := latest.(type) {
		case nil:
		case bool:
			one.Kind, one.Value = "flag", value
		case string:
			one.Kind, one.Value = "text", short(value, 40)
		default:
			if number, ok := number(value); ok {
				one.Kind, one.Value = "number", number
				one.Graph = append([]*float64{}, robot.graphs[tile.Topic]...)
			}
		}
		readings = append(readings, one)
	}
	return readings, robot.connected, problem
}

// number reads a NetworkTables number. Not a number and infinity cannot be sent on as JSON.
func number(value any) (float64, bool) {
	var result float64
	switch value := value.(type) {
	case float64:
		result = value
	case float32:
		result = float64(value)
	case int64:
		result = float64(value)
	case uint64:
		result = float64(value)
	default:
		return 0, false
	}
	return result, !math.IsNaN(result) && !math.IsInf(result, 0)
}
