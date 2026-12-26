// The MQTT broker library (mochi-mqtt) behind the broker interface. Nothing else in the FMS uses the library, so it
// can be replaced by writing another file like this one.

package device

import (
	"errors"
	"fmt"
	"github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"log"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	// Sessions a device left without a clean start are forgotten after this long; devices are meant to connect clean.
	mochiSessionExpirySec = 60
	// The library publishes statistics under $SYS, which no device may read; rarely is often enough.
	mochiSysTopicPeriodSec = 3600
)

type mochiBroker struct {
	server    *mqtt.Server
	listeners []listeners.Listener
	handler   brokerHandler
	arrivals  mochiArrivals
}

// mochiArrivals counts connections in from the moment they are accepted. The library counts one only once its own
// goroutine runs, which can be while Close is already waiting for the count to reach zero: a data race, and Close can
// return with that connection still being served. Counting it earlier, and none once the broker closes, avoids both.
type mochiArrivals struct {
	mutex  sync.Mutex
	closed bool
}

// admit counts a connection in, unless the broker is closing.
func (arrivals *mochiArrivals) admit(connections *sync.WaitGroup) bool {
	arrivals.mutex.Lock()
	defer arrivals.mutex.Unlock()
	if arrivals.closed {
		return false
	}
	connections.Add(1)
	return true
}

func (arrivals *mochiArrivals) close() {
	arrivals.mutex.Lock()
	defer arrivals.mutex.Unlock()
	arrivals.closed = true
}

// countedListener is a listener whose connections go through mochiArrivals, and that closes without the library's hang.
type countedListener struct {
	listeners.Listener
	broker *mochiBroker
}

func (listener countedListener) Serve(establish listeners.EstablishFn) {
	connections := &listener.broker.server.Listeners.ClientsWg
	listener.Listener.Serve(func(id string, conn net.Conn) error {
		if !listener.broker.arrivals.admit(connections) {
			return conn.Close()
		}
		defer connections.Done()
		return establish(id, conn)
	})
}

// Close closes the listener and disconnects its clients. It does not use the function the library gives for that: it
// takes the lock of the list of clients twice, and hangs for good when a client leaves the list in between.
func (listener countedListener) Close(listeners.CloseFn) {
	server := listener.broker.server
	listener.Listener.Close(func(id string) {
		for _, client := range server.Clients.GetAll() {
			if client.Net.Listener == id && !client.Closed() {
				_ = server.DisconnectClient(client, packets.ErrServerShuttingDown)
			}
		}
	})
}

// mochiConn is a client of the library. It is a comparable value, so that two of them are equal exactly when they
// hold the same client.
type mochiConn struct {
	client *mqtt.Client
}

func (conn mochiConn) ClientID() string { return conn.client.ID }
func (conn mochiConn) Remote() string   { return conn.client.Net.Remote }

// mqttPacketLimit is the largest packet the broker reads from a device: room for the 64 KB the WebSocket and HTTP
// transports take, with its MQTT header and topic.
const mqttPacketLimit = 128 * 1024

func startMochiBroker(config MqttConfig, handler brokerHandler) (broker, error) {
	capabilities := mqtt.NewDefaultServerCapabilities()
	capabilities.MaximumSessionExpiryInterval = mochiSessionExpirySec
	// Without a limit a client could announce a packet of up to 256 MB, before it has even logged in, and the broker
	// would set out to read it. A device's packets are small, as on the other transports.
	capabilities.MaximumPacketSize = mqttPacketLimit
	server := mqtt.New(&mqtt.Options{
		InlineClient: true, Capabilities: capabilities, SysTopicResendInterval: mochiSysTopicPeriodSec,
		Logger: slog.New(slog.NewTextHandler(logWriter{}, &slog.HandlerOptions{Level: slog.LevelError})),
	})
	b := &mochiBroker{server: server, handler: handler}
	if err := server.AddHook(&mochiHook{handler: handler, server: server}, nil); err != nil {
		return nil, err
	}
	if config.TCPAddress != "" {
		b.listeners = append(b.listeners, listeners.NewTCP(listeners.Config{ID: "tcp", Address: config.TCPAddress}))
	}
	if config.WSAddress != "" {
		b.listeners = append(b.listeners, newWebsocketListener("ws", config.WSAddress))
	}
	for _, listener := range b.listeners {
		if err := server.AddListener(countedListener{listener, b}); err != nil {
			_ = server.Close()
			return nil, fmt.Errorf("cannot listen on %s for MQTT: %w", listener.Address(), err)
		}
	}

	// Inline subscriptions hand what devices publish straight to the handler, on the publishing client's own
	// goroutine, so that the messages of one device are handled in the order it sent them.
	deliver := func(_ *mqtt.Client, _ packets.Subscription, pk packets.Packet) {
		handler.message(pk.Origin, pk.TopicName, pk.Payload)
	}
	for i, filter := range []string{"dev/+/manifest", "dev/+/status", "dev/+/in/+", "dev/+/hb"} {
		if err := server.Subscribe(TopicPrefix+filter, i+1, deliver); err != nil {
			_ = server.Close()
			return nil, err
		}
	}
	if err := server.Serve(); err != nil {
		_ = server.Close()
		return nil, err
	}
	return b, nil
}

func (b *mochiBroker) Addresses() []string {
	addresses := make([]string, len(b.listeners))
	for i, listener := range b.listeners {
		addresses[i] = listener.Protocol() + "://" + listener.Address()
	}
	return addresses
}

func (b *mochiBroker) Publish(topic string, payload []byte, retain bool) error {
	return b.server.Publish(topic, payload, retain, 0)
}

func (b *mochiBroker) Disconnect(conn brokerConn) {
	client := conn.(mochiConn).client
	if client.Properties.ProtocolVersion == 5 {
		_ = b.server.DisconnectClient(client, packets.ErrAdministrativeAction)
		return
	}
	// MQTT 3.1.1 has no disconnect from the server: the connection is just closed.
	client.Stop(packets.ErrAdministrativeAction)
}

// Repair works around a race in the library's session takeover: when a device reconnects at the moment its old
// connection is being torn down, the old connection's clean-up can remove the new one from the client list, or its
// subscriptions from the topic index (both are keyed by client id), after which nothing published reaches it. The
// library tells the transport the old connection is gone before that clean-up, so a device that is quick to come
// back, as one does right after it is approved, can lose this way. A connection that is still open gets back what
// it lost, and, for a subscription it had lost, the retained messages it matches: the device's outputs are retained
// and sent only when they change, so one published while the subscription was missing would otherwise not arrive
// until the output changed again.
func (b *mochiBroker) Repair(conns []brokerConn) {
	for _, conn := range conns {
		client := conn.(mochiConn).client
		if client.Closed() {
			continue
		}
		// While the client is missing from the list, nothing is delivered to it whatever its subscriptions.
		lost := false
		if listed, ok := b.server.Clients.Get(client.ID); !ok || listed != client {
			b.server.Clients.Add(client)
			lost = true
		}
		for _, subscription := range client.State.Subscriptions.GetAll() {
			if b.server.Topics.Subscribe(client.ID, subscription) || lost {
				b.resendRetained(client, subscription)
			}
		}
	}
}

// resendRetained sends a client the retained messages a subscription of its matches, as the library does when the
// client subscribes. Everything the FMS publishes is QoS 0.
func (b *mochiBroker) resendRetained(client *mqtt.Client, subscription packets.Subscription) {
	for _, message := range b.server.Topics.Messages(subscription.Filter) {
		if b.handler == nil || !b.handler.allowed(client.ID, message.TopicName, false) {
			continue
		}
		out := message.Copy(false)
		out.FixedHeader.Retain = true
		out.FixedHeader.Qos = 0
		if err := client.WritePacket(out); err != nil {
			log.Printf("MQTT broker: could not send %s again to %s: %v", message.TopicName, client.ID, err)
		}
	}
}

func (b *mochiBroker) Close() {
	b.arrivals.close()
	_ = b.server.Close()
}

// mochiHook is how the library asks the transport about clients.
type mochiHook struct {
	mqtt.HookBase
	handler brokerHandler
	server  *mqtt.Server
}

// mochiCleanupWait is the longest a connection waits for the clean-up of an earlier one with the same client id.
const mochiCleanupWait = 250 * time.Millisecond

// awaitCleanup waits, briefly, for an earlier connection with the client's id that has closed to be cleaned up. The
// library tells the transport that a connection is gone before it cleans up after it, and the clean-up removes the
// client from its list by id: a device that connects again in that moment, as one does right after it is approved,
// would be removed with it and hear nothing until the housekeeping repaired it, losing whatever was published
// meanwhile. A session kept for a device that did not connect clean stays listed, closed, until it expires; the wait
// simply runs out for it, and the library takes the session over as usual.
func (h *mochiHook) awaitCleanup(clientID string) {
	if h.server == nil {
		return
	}
	deadline := time.Now().Add(mochiCleanupWait)
	for time.Now().Before(deadline) {
		existing, ok := h.server.Clients.Get(clientID)
		if !ok || !existing.Closed() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (h *mochiHook) ID() string {
	return "galaxia-devices"
}

func (h *mochiHook) Provides(b byte) bool {
	switch b {
	case mqtt.OnConnect, mqtt.OnConnectAuthenticate, mqtt.OnACLCheck, mqtt.OnSessionEstablished, mqtt.OnDisconnect:
		return true
	}
	return false
}

// OnConnect decides whether a client may connect. It is used rather than OnConnectAuthenticate because it can refuse
// with the right reason: the library answers every refused authentication with the same code.
func (h *mochiHook) OnConnect(client *mqtt.Client, pk packets.Packet) error {
	err := ErrReservedID
	if client.ID != mqtt.InlineClientId {
		err = h.handler.authenticate(client.ID, string(client.Properties.Username), pk.Connect.Password)
	}
	if err == nil {
		h.awaitCleanup(client.ID)
		return nil
	}
	code := connackCode(err, client.Properties.ProtocolVersion)
	_ = client.WritePacket(packets.Packet{FixedHeader: packets.FixedHeader{Type: packets.Connack}, ReasonCode: code})
	return fmt.Errorf("refused device %q: %w", client.ID, err)
}

// connackCode is the CONNACK return code (MQTT 3.1.1) or reason code (MQTT 5) for a refusal.
func connackCode(err error, protocolVersion byte) byte {
	v5 := protocolVersion == 5
	switch {
	case errors.Is(err, ErrBadToken):
		if v5 {
			return packets.ErrBadUsernameOrPassword.Code
		}
		return packets.ErrMalformedUsernameOrPassword.Code // 0x04, "bad user name or password" in 3.1.1.
	case errors.Is(err, ErrInvalidID), errors.Is(err, ErrReservedID):
		if v5 {
			return packets.ErrClientIdentifierNotValid.Code
		}
		return packets.Err3ClientIdentifierNotValid.Code
	}
	if v5 {
		return packets.ErrNotAuthorized.Code
	}
	return packets.Err3NotAuthorized.Code
}

func (h *mochiHook) OnConnectAuthenticate(client *mqtt.Client, pk packets.Packet) bool {
	// OnConnect has already refused any client that may not connect.
	return true
}

func (h *mochiHook) OnACLCheck(client *mqtt.Client, topic string, write bool) bool {
	return h.handler.allowed(client.ID, topic, write)
}

func (h *mochiHook) OnSessionEstablished(client *mqtt.Client, pk packets.Packet) {
	h.handler.connected(mochiConn{client: client})
}

// OnDisconnect follows every disconnection, including one that sends the client's Last Will, so presence is taken
// from here rather than from the will.
func (h *mochiHook) OnDisconnect(client *mqtt.Client, err error, expire bool) {
	h.handler.disconnected(mochiConn{client: client})
}

// logWriter sends the library's log lines to the FMS log.
type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	log.Printf("MQTT broker: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}
