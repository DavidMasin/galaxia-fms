// Package nt4 is a small NetworkTables 4.1 client: enough to publish and read values on a robot, where the
// WPILib libraries are not at hand. The protocol is described in ntcore/doc/networktables4.adoc of WPILib.
package nt4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

const (
	syncInterval = 2 * time.Second
	readTimeout  = 3 * syncInterval
	// More than this nobody took; then nobody asks for them.
	mostRoundTrips = 200
	writeTimeout   = 2 * time.Second

	mostMessageBytes = 32 << 20
	// The clocks of two computers drift apart by far less than this between two comparisons.
	clockJumpUs = 500_000
	// Two computers' clocks drift apart by up to one part in this many: 6 ms in a minute, 0.36 s in an hour.
	clocksDrift = 10_000
)

// Wire codes of the value types. Types without a code of their own (json, msgpack, struct and protobuf types)
// travel as raw bytes.
var typeCodes = map[string]int64{
	"boolean": 0, "double": 1, "int": 2, "float": 3, "string": 4, "json": 4, "raw": 5,
	"boolean[]": 16, "double[]": 17, "int[]": 18, "float[]": 19, "string[]": 20,
}

// Value is one update of a topic.
type Value struct {
	Topic string
	Type  string
	Value any
	// Server time of the update, in microseconds.
	TimestampUs int64
}

// Client is one connection to a NetworkTables server. It does not reconnect: when Done closes, dial again.
type Client struct {
	conn      *websocket.Conn
	writeLock sync.Mutex

	lock        sync.Mutex
	offsetUs    int64 // Server time minus this computer's time.
	bestRttUs   int64
	comparedAt  time.Time // When the answer came that offsetUs is from.
	synced      chan struct{}
	syncedOnce  sync.Once
	topics      map[int64]topic
	subscribers []subscriber
	announced   []func(Topic)
	nextUid     int
	heardAt     time.Time
	roundTrips  []time.Duration // Not taken yet.
	err         error
	done        chan struct{}
	closeOnce   sync.Once
}

// Topic is what the server says about a topic when it announces it.
type Topic struct {
	Name string
	Type string
	// The unit that the robot program gave, if any.
	Unit string
}

type topic struct {
	name string
	kind string
}

type subscriber struct {
	names  []string
	prefix bool
	handle func(Value)
}

type message struct {
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

// Dial connects to the server at address ("host:port") under the given client name and waits for the clocks to
// be compared, so that values published afterwards carry the server's time.
func Dial(ctx context.Context, address string, name string) (*Client, error) {
	dialer := websocket.Dialer{
		Subprotocols:     []string{"v4.1.networktables.first.wpi.edu", "networktables.first.wpi.edu"},
		HandshakeTimeout: 3 * time.Second,
	}
	target := url.URL{Scheme: "ws", Host: address, Path: "/nt/" + name}
	conn, _, err := dialer.DialContext(ctx, target.String(), http.Header{})
	if err != nil {
		return nil, err
	}
	// A robot's largest values are pictures and logs of a few megabytes. Nothing larger is held in memory for it.
	conn.SetReadLimit(mostMessageBytes)
	client := &Client{conn: conn, topics: map[int64]topic{}, synced: make(chan struct{}), done: make(chan struct{}),
		bestRttUs: -1}
	go client.read()
	go client.keepTime()
	select {
	case <-client.synced:
		return client, nil
	case <-client.done:
		return nil, client.Err()
	case <-ctx.Done():
		client.Close()
		return nil, ctx.Err()
	case <-time.After(3 * time.Second):
		client.Close()
		return nil, errors.New("nt4: the server did not answer the time request")
	}
}

// Done closes when the connection has ended, for any reason.
func (client *Client) Done() <-chan struct{} {
	return client.done
}

// Err says why the connection ended.
func (client *Client) Err() error {
	client.lock.Lock()
	defer client.lock.Unlock()
	return client.err
}

// Close ends the connection.
func (client *Client) Close() {
	client.fail(errors.New("nt4: closed"))
}

func (client *Client) fail(err error) {
	client.closeOnce.Do(func() {
		client.lock.Lock()
		client.err = err
		client.lock.Unlock()
		close(client.done)
		client.conn.Close()
	})
}

// clockShiftUs is how far the tests have moved this computer's clock.
var clockShiftUs atomic.Int64

func nowUs() int64 {
	return time.Now().UnixMicro() + clockShiftUs.Load()
}

// ServerTimeUs is the server's clock now, in microseconds.
func (client *Client) ServerTimeUs() int64 {
	client.lock.Lock()
	defer client.lock.Unlock()
	return nowUs() + client.offsetUs
}

// LocalTime is the moment by this computer's clock at which the server's clock showed timestampUs.
func (client *Client) LocalTime(timestampUs int64) time.Time {
	client.lock.Lock()
	defer client.lock.Unlock()
	return time.UnixMicro(timestampUs - client.offsetUs)
}

// ClockWithin is how far off LocalTime can be: half of what the best answer took, and what the clocks can have drifted
// apart since. Between two parts of an answer's way the client cannot tell.
func (client *Client) ClockWithin() time.Duration {
	client.lock.Lock()
	defer client.lock.Unlock()
	return client.clockWithin()
}

func (client *Client) clockWithin() time.Duration {
	return time.Duration(client.bestRttUs/2)*time.Microsecond + time.Since(client.comparedAt)/clocksDrift
}

// HeardAt is when the server last said anything.
func (client *Client) HeardAt() time.Time {
	client.lock.Lock()
	defer client.lock.Unlock()
	return client.heardAt
}

// TakeRoundTrips gives how long the server took to answer each question for its time since the last call: to it, through
// its program, and back.
func (client *Client) TakeRoundTrips() []time.Duration {
	client.lock.Lock()
	defer client.lock.Unlock()
	taken := client.roundTrips
	client.roundTrips = nil
	return taken
}

// AskTime asks the server for its time out of turn. The answer shows that it is still there; see HeardAt.
func (client *Client) AskTime() error {
	return client.sendValue(-1, 0, typeCodes["int"], nowUs())
}

func (client *Client) write(kind int, data []byte) error {
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err := client.conn.WriteMessage(kind, data); err != nil {
		client.fail(err)
		return err
	}
	return nil
}

func (client *Client) send(method string, params map[string]any) error {
	data, err := json.Marshal([]message{{Method: method, Params: params}})
	if err != nil {
		return err
	}
	return client.write(websocket.TextMessage, data)
}

func (client *Client) sendValue(id int64, timestampUs int64, kind int64, value any) error {
	data := appendInt(appendInt(appendInt([]byte{0x94}, id), timestampUs), kind)
	data, err := appendValue(data, value)
	if err != nil {
		return err
	}
	return client.write(websocket.BinaryMessage, data)
}

// keepTime asks the server for its time now and then. The answers also show that the connection is alive.
func (client *Client) keepTime() {
	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()
	for {
		if client.sendValue(-1, 0, typeCodes["int"], nowUs()) != nil {
			return
		}
		select {
		case <-ticker.C:
		case <-client.done:
			return
		}
	}
}

func (client *Client) read() {
	for {
		client.conn.SetReadDeadline(time.Now().Add(readTimeout))
		kind, data, err := client.conn.ReadMessage()
		if err != nil {
			client.fail(err)
			return
		}
		client.lock.Lock()
		client.heardAt = time.Now()
		client.lock.Unlock()
		if kind == websocket.TextMessage {
			var messages []message
			if err := json.Unmarshal(data, &messages); err != nil {
				client.fail(fmt.Errorf("nt4: unreadable message from the server: %w", err))
				return
			}
			for _, m := range messages {
				client.handleControl(m)
			}
			continue
		}
		for len(data) > 0 {
			var frame any
			if frame, data, err = decodeValue(data); err != nil {
				client.fail(err)
				return
			}
			client.handleValue(frame)
		}
	}
}

func (client *Client) handleControl(m message) {
	id, _ := m.Params["id"].(float64)
	switch m.Method {
	case "announce":
		name, _ := m.Params["name"].(string)
		kind, _ := m.Params["type"].(string)
		properties, _ := m.Params["properties"].(map[string]any)
		unit, _ := properties["unit"].(string)
		client.lock.Lock()
		client.topics[int64(id)] = topic{name: name, kind: kind}
		handlers := append([]func(Topic){}, client.announced...)
		client.lock.Unlock()
		for _, handle := range handlers {
			handle(Topic{Name: name, Type: kind, Unit: unit})
		}
	case "unannounce":
		client.lock.Lock()
		delete(client.topics, int64(id))
		client.lock.Unlock()
	}
}

func (client *Client) handleValue(frame any) {
	fields, ok := frame.([]any)
	if !ok || len(fields) != 4 {
		return
	}
	id, _ := fields[0].(int64)
	timestampUs, _ := fields[1].(int64)
	if id == -1 {
		// The answer to a time request: the server's time, and our own time when we asked.
		sentUs, _ := fields[3].(int64)
		now := nowUs()
		rtt := now - sentUs
		if rtt < 0 || rtt > readTimeout.Microseconds() {
			// This computer's clock was set between the question and the answer: the next answer tells.
			return
		}
		offset := timestampUs + rtt/2 - now
		client.lock.Lock()
		if len(client.roundTrips) < mostRoundTrips && rtt >= 0 {
			client.roundTrips = append(client.roundTrips, time.Duration(rtt)*time.Microsecond)
		}
		// The answer that came back fastest compares the clocks best. But when this computer's clock is set anew, as
		// Windows does once it has found the time, every older comparison is wrong by that much, and no faster answer
		// would ever put it right.
		jumped := client.bestRttUs >= 0 && max(offset-client.offsetUs, client.offsetUs-offset) > clockJumpUs+rtt
		// No two clocks are equally fast. After an hour the best answer is off by more than a slower one of now.
		if client.bestRttUs < 0 || time.Duration(rtt/2)*time.Microsecond <= client.clockWithin() || jumped {
			client.bestRttUs, client.comparedAt = rtt, time.Now()
			client.offsetUs = offset
		}
		client.lock.Unlock()
		client.syncedOnce.Do(func() { close(client.synced) })
		return
	}

	client.lock.Lock()
	known, ok := client.topics[id]
	var handlers []func(Value)
	for _, sub := range client.subscribers {
		if sub.matches(known.name) {
			handlers = append(handlers, sub.handle)
		}
	}
	client.lock.Unlock()
	if !ok {
		return
	}
	for _, handle := range handlers {
		handle(Value{Topic: known.name, Type: known.kind, Value: fields[3], TimestampUs: timestampUs})
	}
}

func (sub subscriber) matches(name string) bool {
	for _, wanted := range sub.names {
		if name == wanted || sub.prefix && len(name) >= len(wanted) && name[:len(wanted)] == wanted {
			return true
		}
	}
	return false
}

// Subscribe asks for every update of the named topics, or of every topic that starts with one of the names when
// prefix is set. handle runs on the connection's reading goroutine, so it must not block.
func (client *Client) Subscribe(names []string, prefix bool, handle func(Value)) error {
	return client.subscribe(names, handle, map[string]any{"prefix": prefix, "all": true})
}

// SubscribeEvery asks for the newest value of each named topic, at most once in every period. It takes less of the
// robot's network than Subscribe. handle runs on the connection's reading goroutine, so it must not block.
func (client *Client) SubscribeEvery(names []string, period time.Duration, handle func(Value)) error {
	return client.subscribe(names, handle, map[string]any{"periodic": period.Seconds()})
}

// SubscribeAllEvery is SubscribeEvery for every topic whose name starts with prefix, also those that come later.
func (client *Client) SubscribeAllEvery(prefix string, period time.Duration, handle func(Value)) error {
	return client.subscribe([]string{prefix}, handle, map[string]any{"prefix": true, "periodic": period.Seconds()})
}

// Hurry asks for every change of the named topics, for one that another subscription hands on already but slower.
func (client *Client) Hurry(names []string, period time.Duration) error {
	client.lock.Lock()
	client.nextUid++
	uid := client.nextUid
	client.lock.Unlock()
	return client.send("subscribe", map[string]any{
		"topics": names, "subuid": uid, "options": map[string]any{"all": true, "periodic": period.Seconds()},
	})
}

// Browse tells handle which topics the server has whose names start with prefix, now and as they come, without their
// values. handle runs on the connection's reading goroutine, so it must not block.
func (client *Client) Browse(prefix string, handle func(Topic)) error {
	client.lock.Lock()
	client.nextUid++
	uid := client.nextUid
	client.announced = append(client.announced, handle)
	client.lock.Unlock()
	return client.send("subscribe", map[string]any{
		"topics": []string{prefix}, "subuid": uid, "options": map[string]any{"prefix": true, "topicsonly": true},
	})
}

func (client *Client) subscribe(names []string, handle func(Value), options map[string]any) error {
	prefix, _ := options["prefix"].(bool)
	client.lock.Lock()
	client.nextUid++
	uid := client.nextUid
	client.subscribers = append(client.subscribers, subscriber{names: names, prefix: prefix, handle: handle})
	client.lock.Unlock()
	return client.send("subscribe", map[string]any{
		"topics": names, "subuid": uid, "options": options,
	})
}

// Publisher sends values of one topic.
type Publisher struct {
	client *Client
	uid    int64
	kind   int64

	mu   sync.Mutex
	last int64 // The time of the last value, in microseconds of the server.
}

// Publish announces that this client will send values of a topic. kind is the NetworkTables type name, such as
// "double".
func (client *Client) Publish(name string, kind string) (*Publisher, error) {
	code, ok := typeCodes[kind]
	if !ok {
		return nil, fmt.Errorf("nt4: cannot publish the type %q", kind)
	}
	client.lock.Lock()
	client.nextUid++
	uid := client.nextUid
	client.lock.Unlock()
	err := client.send("publish", map[string]any{"name": name, "pubuid": uid, "type": kind,
		"properties": map[string]any{}})
	if err != nil {
		return nil, err
	}
	return &Publisher{client: client, uid: int64(uid), kind: code}, nil
}

// Set sends a new value, stamped with the server's time now.
func (publisher *Publisher) Set(value any) error {
	return publisher.SetAt(value, time.Now())
}

// SetAt is Set for something that happened a moment ago, by this computer's clock. It never goes back behind the value
// sent before: NetworkTables would throw the new one away.
func (publisher *Publisher) SetAt(value any, at time.Time) error {
	ago := max(time.Since(at), 0)
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	publisher.last = max(publisher.client.ServerTimeUs()-ago.Microseconds(), publisher.last+1)
	return publisher.client.sendValue(publisher.uid, publisher.last, publisher.kind, value)
}
