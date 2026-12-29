package nt4

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server is a small NetworkTables server for a pretend robot: it announces what the program publishes and sends each
// client the values it subscribed to, as often as it asked. Clients cannot change a value; those that try are counted.
type Server struct {
	lock    sync.Mutex
	started time.Time
	topics  []*serverTopic
	byName  map[string]*serverTopic
	clients map[*serverClient]bool
	writes  []string
}

type serverTopic struct {
	id       int64
	name     string
	kind     string
	unit     string
	value    any
	atUs     int64
	revision int64
}

type serverClient struct {
	conn          *websocket.Conn
	writeLock     sync.Mutex
	subscriptions []serverSubscription
	announced     map[int64]bool
	sent          map[int64]int64 // The revision of each topic that the client has, and
	sentAt        map[int64]time.Time
}

type serverSubscription struct {
	names      []string
	prefix     bool
	topicsOnly bool
	period     time.Duration
}

// NewServer makes a server whose clock starts now, as a robot program's did up to 2026.
func NewServer() *Server {
	return NewServerAt(0)
}

// NewServerAt makes a server whose clock stands at this time already. On a SystemCore it is the time since the robot was
// turned on, and it goes on when the program starts again.
func NewServerAt(clock time.Duration) *Server {
	return &Server{started: time.Now().Add(-clock), byName: map[string]*serverTopic{}, clients: map[*serverClient]bool{}}
}

func (server *Server) timeUs() int64 {
	return time.Since(server.started).Microseconds() + 1
}

// TimeUs is the server's clock now, in microseconds.
func (server *Server) TimeUs() int64 {
	return server.timeUs()
}

// Set publishes a value; the first time, also the topic. kind is the NetworkTables type. It gives the time that the value
// has now, by the server's clock in microseconds.
func (server *Server) Set(name, kind, unit string, value any) (atUs int64) {
	server.lock.Lock()
	defer server.lock.Unlock()
	topic := server.byName[name]
	if topic == nil {
		topic = &serverTopic{id: int64(len(server.topics)), name: name, kind: kind, unit: unit}
		server.topics = append(server.topics, topic)
		server.byName[name] = topic
	}
	topic.value, topic.atUs = value, server.timeUs()
	topic.revision++
	return topic.atUs
}

// Writes lists what clients tried to publish or to set.
func (server *Server) Writes() []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	return slices.Clone(server.writes)
}

// DropAll ends every connection, as when the radio is out of reach.
func (server *Server) DropAll() {
	server.lock.Lock()
	defer server.lock.Unlock()
	for client := range server.clients {
		client.conn.Close()
	}
}

func (server *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{Subprotocols: []string{"v4.1.networktables.first.wpi.edu"},
		CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &serverClient{conn: conn, announced: map[int64]bool{}, sent: map[int64]int64{},
		sentAt: map[int64]time.Time{}}
	server.lock.Lock()
	server.clients[client] = true
	server.lock.Unlock()
	done := make(chan struct{})
	go server.feed(client, done)
	defer func() {
		close(done)
		server.lock.Lock()
		delete(server.clients, client)
		server.lock.Unlock()
		conn.Close()
	}()
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.TextMessage {
			var messages []message
			if json.Unmarshal(data, &messages) != nil {
				return
			}
			for _, m := range messages {
				server.control(client, m)
			}
			continue
		}
		for len(data) > 0 {
			var frame any
			if frame, data, err = decodeValue(data); err != nil {
				return
			}
			fields, ok := frame.([]any)
			if !ok || len(fields) != 4 {
				return
			}
			if fields[0] != int64(-1) {
				server.noteWrite("a value")
				continue
			}
			answer := appendInt(appendInt(appendInt([]byte{0x94}, -1), server.timeUs()), typeCodes["int"])
			answer, _ = appendValue(answer, fields[3])
			if client.write(websocket.BinaryMessage, answer) != nil {
				return
			}
		}
	}
}

func (server *Server) noteWrite(what string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.writes = append(server.writes, what)
}

func (server *Server) control(client *serverClient, m message) {
	switch m.Method {
	case "subscribe":
		options, _ := m.Params["options"].(map[string]any)
		one := serverSubscription{period: 100 * time.Millisecond}
		one.prefix, _ = options["prefix"].(bool)
		one.topicsOnly, _ = options["topicsonly"].(bool)
		if period, ok := options["periodic"].(float64); ok {
			one.period = time.Duration(period * float64(time.Second))
		}
		names, _ := m.Params["topics"].([]any)
		for _, name := range names {
			text, _ := name.(string)
			one.names = append(one.names, text)
		}
		server.lock.Lock()
		client.subscriptions = append(client.subscriptions, one)
		server.lock.Unlock()
	case "unsubscribe":
	default:
		server.noteWrite(m.Method)
	}
}

// period is how often the client wants the topic; wanted is false if it does not.
func (client *serverClient) period(name string) (period time.Duration, wanted, values bool) {
	period = math.MaxInt64
	for _, one := range client.subscriptions {
		for _, asked := range one.names {
			if name == asked || one.prefix && strings.HasPrefix(name, asked) {
				if wanted = true; !one.topicsOnly {
					values, period = true, min(period, one.period)
				}
			}
		}
	}
	return period, wanted, values
}

// feed sends the client what is new for it.
func (server *Server) feed(client *serverClient, done chan struct{}) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
		}
		now := time.Now()
		announces, values := []message{}, []byte{}
		server.lock.Lock()
		for _, topic := range server.topics {
			period, wanted, wantsValues := client.period(topic.name)
			if !wanted {
				continue
			}
			if !client.announced[topic.id] {
				client.announced[topic.id] = true
				properties := map[string]any{}
				if topic.unit != "" {
					properties["unit"] = topic.unit
				}
				announces = append(announces, message{Method: "announce", Params: map[string]any{
					"name": topic.name, "id": topic.id, "type": topic.kind, "properties": properties,
				}})
			}
			if !wantsValues || client.sent[topic.id] == topic.revision || now.Sub(client.sentAt[topic.id]) < period {
				continue
			}
			client.sent[topic.id], client.sentAt[topic.id] = topic.revision, now
			code, known := typeCodes[topic.kind]
			if !known {
				code = typeCodes["raw"]
			}
			frame := appendInt(appendInt(appendInt([]byte{0x94}, topic.id), topic.atUs), code)
			if frame, err := appendValue(frame, topic.value); err == nil {
				values = append(values, frame...)
			}
		}
		server.lock.Unlock()
		if len(announces) > 0 {
			data, _ := json.Marshal(announces)
			if client.write(websocket.TextMessage, data) != nil {
				return
			}
		}
		if len(values) > 0 && client.write(websocket.BinaryMessage, values) != nil {
			return
		}
	}
}

func (client *serverClient) write(kind int, data []byte) error {
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return client.conn.WriteMessage(kind, data)
}
