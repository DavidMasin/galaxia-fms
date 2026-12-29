package nt4

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TestServer is the part of a NetworkTables server that tests need, here and in the packages that use this
// client: it answers time requests, announces what is published and sends every value to every client that
// subscribed to its topic.
type TestServer struct {
	*httptest.Server
	lock    sync.Mutex
	ids     map[string]int64
	topics  map[string]map[string]any // What each topic was published with.
	clients map[*fakeConn]bool
	values  map[string]any
	// The time, kind and value of each topic as it was last set: a client that subscribes later is told, as by a robot.
	last map[string][3]any
	// What the last client asked for when it connected.
	path        string
	subprotocol string
}

type fakeConn struct {
	conn      *websocket.Conn
	writeLock sync.Mutex
	published map[int64]string
	wants     []string
}

const testServerTimeUs = 5_000_000_000

func NewTestServer(t testing.TB) *TestServer {
	server := &TestServer{ids: map[string]int64{}, topics: map[string]map[string]any{},
		clients: map[*fakeConn]bool{}, values: map[string]any{}, last: map[string][3]any{}}
	upgrader := websocket.Upgrader{Subprotocols: []string{"v4.1.networktables.first.wpi.edu"}}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		client := &fakeConn{conn: conn, published: map[int64]string{}}
		server.lock.Lock()
		server.path, server.subprotocol = r.URL.Path, conn.Subprotocol()
		server.clients[client] = true
		server.lock.Unlock()
		defer func() {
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
				if err := json.Unmarshal(data, &messages); err != nil {
					t.Errorf("the test server could not read a control message: %v", err)
					return
				}
				for _, m := range messages {
					server.control(client, m)
				}
				continue
			}
			frame, _, err := decodeValue(data)
			fields, ok := frame.([]any)
			if err != nil || !ok || len(fields) != 4 {
				t.Errorf("the test server could not read a value: %v", err)
				return
			}
			if fields[0].(int64) == -1 {
				client.sendValue(-1, testServerTimeUs, 2, fields[3])
				continue
			}
			server.lock.Lock()
			name := client.published[fields[0].(int64)]
			server.values[name] = fields[3]
			server.last[name] = [3]any{fields[1], fields[2], fields[3]}
			server.lock.Unlock()
			server.deliver(name, fields[1].(int64), fields[2].(int64), fields[3])
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func (client *fakeConn) sendValue(id int64, timestampUs int64, kind int64, value any) {
	data, _ := appendValue(appendInt(appendInt(appendInt([]byte{0x94}, id), timestampUs), kind), value)
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (client *fakeConn) announce(name string, id int64, published map[string]any) {
	data, _ := json.Marshal([]message{{Method: "announce", Params: map[string]any{"name": name, "id": id,
		"type": published["type"], "properties": published["properties"]}}})
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.WriteMessage(websocket.TextMessage, data)
}

func (server *TestServer) control(client *fakeConn, m message) {
	server.lock.Lock()
	defer server.lock.Unlock()
	switch m.Method {
	case "publish":
		name := m.Params["name"].(string)
		if _, ok := server.ids[name]; !ok {
			server.ids[name] = int64(len(server.ids) + 1)
			server.topics[name] = m.Params
		}
		client.published[int64(m.Params["pubuid"].(float64))] = name
		for other := range server.clients {
			if other.wantsTopic(name) {
				other.announce(name, server.ids[name], server.topics[name])
			}
		}
	case "subscribe":
		for _, name := range m.Params["topics"].([]any) {
			client.wants = append(client.wants, name.(string))
		}
		asked := []string{}
		for _, name := range m.Params["topics"].([]any) {
			asked = append(asked, name.(string))
		}
		for name, id := range server.ids {
			if !client.wantsTopic(name) {
				continue
			}
			client.announce(name, id, server.topics[name])
			// Only what this subscription asks for, so that nothing is told twice.
			if last, ok := server.last[name]; ok && (&fakeConn{wants: asked}).wantsTopic(name) {
				client.sendValue(id, last[0].(int64), last[1].(int64), last[2])
			}
		}
	}
}

func (client *fakeConn) wantsTopic(name string) bool {
	for _, wanted := range client.wants {
		if strings.HasPrefix(name, wanted) {
			return true
		}
	}
	return false
}

func (server *TestServer) deliver(name string, timestampUs int64, kind int64, value any) {
	server.lock.Lock()
	id := server.ids[name]
	var to []*fakeConn
	for client := range server.clients {
		if client.wantsTopic(name) {
			to = append(to, client)
		}
	}
	server.lock.Unlock()
	for _, client := range to {
		client.sendValue(id, timestampUs, kind, value)
	}
}

func (server *TestServer) Address() string {
	return strings.TrimPrefix(server.URL, "http://")
}

func (server *TestServer) Value(name string) any {
	server.lock.Lock()
	defer server.lock.Unlock()
	return server.values[name]
}
