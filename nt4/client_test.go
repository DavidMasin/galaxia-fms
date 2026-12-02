package nt4

import (
	"context"
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer is the part of a NetworkTables server these tests need: it answers time requests, announces what
// is published and sends every value to every client that subscribed to its topic.
type fakeServer struct {
	*httptest.Server
	lock    sync.Mutex
	ids     map[string]int64
	clients map[*fakeConn]bool
	values  map[string]any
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

const fakeServerTimeUs = 5_000_000_000

func newFakeServer(t *testing.T) *fakeServer {
	server := &fakeServer{ids: map[string]int64{}, clients: map[*fakeConn]bool{}, values: map[string]any{}}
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
				require.NoError(t, json.Unmarshal(data, &messages))
				for _, m := range messages {
					server.control(client, m)
				}
				continue
			}
			frame, _, err := decodeValue(data)
			require.NoError(t, err)
			fields := frame.([]any)
			if fields[0].(int64) == -1 {
				client.sendValue(-1, fakeServerTimeUs, 2, fields[3])
				continue
			}
			server.lock.Lock()
			name := client.published[fields[0].(int64)]
			server.values[name] = fields[3]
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

func (client *fakeConn) announce(name string, id int64) {
	data, _ := json.Marshal([]message{{Method: "announce", Params: map[string]any{"name": name, "id": id,
		"type": "double", "properties": map[string]any{}}}})
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.WriteMessage(websocket.TextMessage, data)
}

func (server *fakeServer) control(client *fakeConn, m message) {
	server.lock.Lock()
	defer server.lock.Unlock()
	switch m.Method {
	case "publish":
		name := m.Params["name"].(string)
		if _, ok := server.ids[name]; !ok {
			server.ids[name] = int64(len(server.ids) + 1)
		}
		client.published[int64(m.Params["pubuid"].(float64))] = name
		for other := range server.clients {
			if other.wantsTopic(name) {
				other.announce(name, server.ids[name])
			}
		}
	case "subscribe":
		for _, name := range m.Params["topics"].([]any) {
			client.wants = append(client.wants, name.(string))
		}
		for name, id := range server.ids {
			if client.wantsTopic(name) {
				client.announce(name, id)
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

func (server *fakeServer) deliver(name string, timestampUs int64, kind int64, value any) {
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

func (server *fakeServer) address() string {
	return strings.TrimPrefix(server.URL, "http://")
}

func (server *fakeServer) value(name string) any {
	server.lock.Lock()
	defer server.lock.Unlock()
	return server.values[name]
}

func TestPublishedValueReachesASubscriber(t *testing.T) {
	server := newFakeServer(t)
	ctx := context.Background()

	reader, err := Dial(ctx, server.address(), "reader")
	require.NoError(t, err)
	defer reader.Close()
	received := make(chan Value, 10)
	require.NoError(t, reader.Subscribe([]string{"/sys/"}, true, func(value Value) { received <- value }))

	writer, err := Dial(ctx, server.address(), "writer")
	require.NoError(t, err)
	defer writer.Close()
	assert.Equal(t, "/nt/writer", server.path)
	assert.Equal(t, "v4.1.networktables.first.wpi.edu", server.subprotocol)
	battery, err := writer.Publish("/sys/battery", "double")
	require.NoError(t, err)
	// The subscriber has to hear of the topic before its values mean anything to it.
	require.Eventually(t, func() bool {
		reader.lock.Lock()
		defer reader.lock.Unlock()
		return len(reader.topics) == 1
	}, time.Second, 5*time.Millisecond)
	require.NoError(t, battery.Set(12.5))

	select {
	case value := <-received:
		assert.Equal(t, "/sys/battery", value.Topic)
		assert.Equal(t, "double", value.Type)
		assert.Equal(t, 12.5, value.Value)
		// Values carry the server's clock, not this computer's.
		assert.InDelta(t, fakeServerTimeUs, value.TimestampUs, 2_000_000)
	case <-time.After(2 * time.Second):
		t.Fatal("the value never arrived")
	}
	assert.Equal(t, 12.5, server.value("/sys/battery"))
}

func TestDialFailsWithoutAServer(t *testing.T) {
	server := newFakeServer(t)
	address := server.address()
	server.Close()
	_, err := Dial(context.Background(), address, "nobody")
	assert.Error(t, err)
}

func TestDoneClosesWhenTheServerGoesAway(t *testing.T) {
	server := newFakeServer(t)
	client, err := Dial(context.Background(), server.address(), "client")
	require.NoError(t, err)
	server.lock.Lock()
	for connected := range server.clients {
		connected.conn.Close()
	}
	server.lock.Unlock()
	select {
	case <-client.Done():
		assert.Error(t, client.Err())
	case <-time.After(2 * time.Second):
		t.Fatal("the client did not notice")
	}
}

func TestPublishRefusesAnUnknownType(t *testing.T) {
	server := newFakeServer(t)
	client, err := Dial(context.Background(), server.address(), "client")
	require.NoError(t, err)
	defer client.Close()
	_, err = client.Publish("/x", "elephant")
	assert.Error(t, err)
}

func TestMessagePackRoundTrip(t *testing.T) {
	values := []any{nil, true, false, int64(0), int64(127), int64(128), int64(-1), int64(-32), int64(-33),
		int64(70000), int64(-70000), int64(1) << 40, -(int64(1) << 40), 12.75, "battery", strings.Repeat("x", 300),
		[]byte{1, 2, 3}, make([]byte, 300), []any{int64(1), "two", 3.0}}
	for _, value := range values {
		data, err := appendValue(nil, value)
		require.NoError(t, err)
		decoded, rest, err := decodeValue(data)
		require.NoError(t, err)
		assert.Empty(t, rest)
		assert.Equal(t, value, decoded)
	}
	_, err := appendValue(nil, struct{}{})
	assert.Error(t, err)
}

func TestMessagePackReadsWhatNtcoreSends(t *testing.T) {
	// A double update as in the specification: topic 1, two minutes, type 1, value 0.5 as a float.
	value, rest, err := decodeValue([]byte{0x94, 0x01, 0xd2, 0x07, 0x27, 0x0e, 0x00, 0x01, 0xca, 0x3f, 0x00, 0x00, 0x00})
	require.NoError(t, err)
	assert.Empty(t, rest)
	assert.Equal(t, []any{int64(1), int64(120_000_000), int64(1), 0.5}, value)

	// A list of publishers: [{"client": "a@1", "pubuid": 3}].
	publishers := DecodeMessagePack([]byte{0x91, 0x82, 0xa6, 'c', 'l', 'i', 'e', 'n', 't', 0xa3, 'a', '@', '1',
		0xa6, 'p', 'u', 'b', 'u', 'i', 'd', 0x03})
	assert.Equal(t, []any{map[string]any{"client": "a@1", "pubuid": int64(3)}}, publishers)

	// Data that ends early is an error, not a crash.
	for _, short := range [][]byte{{}, {0x94, 0x01}, {0xcb, 0x01}, {0xa5, 'a'}, {0xc4, 0x05, 1}, {0xdc, 0x00}} {
		_, _, err := decodeValue(short)
		assert.Error(t, err)
	}
	assert.Nil(t, DecodeMessagePack([]byte{0xc1}))
}
