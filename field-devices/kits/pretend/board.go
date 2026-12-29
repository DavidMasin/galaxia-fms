// Package pretend is a ready-made device without the hardware: a board that connects to a real FMS over MQTT, answers
// the same questions as the kits' firmware (firmware/src/setup.cpp) and keeps the same safety rules, and whose buttons,
// cables and power are switched from a page. It is a second version of the firmware's logic, not the firmware itself:
// firmware/test runs that one on a simulated chip.
package pretend

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device/mqttclient"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Firmware is the version a pretended board says it has.
const Firmware = "1.0.1"

const topicPrefix = "galaxia/v1/"

// Timing of the firmware and its SDK, in milliseconds. They are variables so that tests can run faster.
var (
	lostMs         int64 = 1000 // Without a connection for this long, the FMS is gone.
	silentMs       int64 = 2500 // Connected, but silent for this long, it is gone too.
	deadMs         int64 = 8000 // And then for this long, the connection is dropped and made again.
	confirmMs      int64 = 1500 // How long the FMS has to send an output again on a new connection.
	statusMs       int64 = 5000
	heartbeatMs    int64 = 200
	recoverMs      int64 = 50 // How long a stop button has to read safe before it counts as safe.
	buttonMs       int64 = 20
	refusedRetryMs int64 = 30000
	firstBackoffMs int64 = 1000
	maxBackoffMs   int64 = 30000
	bootMs         int64 = 1500
	restartMs      int64 = 500
	watchdogMs     int64 = 10000 // A program that hangs this long is restarted by the chip.
	testMs         int64 = 3000
	testMovingMs   int64 = 600
	identifyMs     int64 = 5000
)

const (
	tick          = 10 * time.Millisecond
	keepAlive     = 15 * time.Second
	subscribeWait = 5 * time.Second
)

// input is one input channel of the board.
type input struct {
	part      kits.Part
	value     any // What the program holds: nil until it has read something.
	candidate any
	since     int64
	sent      any
	lastSent  int64
}

type outgoing struct {
	topic   string
	payload []byte
	retain  bool
}

// attempt is the result of trying to connect, or of asking for the outputs on a connection.
type attempt struct {
	client   *mqttclient.Client
	err      error
	asked    bool // Whether it is the answer to asking for the outputs.
	approved bool
}

// Board is one pretended board. Its methods may be called from any goroutine.
type Board struct {
	// Token is the device's password to the FMS. A real board makes one on its first start and keeps it.
	Token string

	mu      sync.Mutex
	started time.Time
	boardID string
	config  kits.Config
	fresh   bool // Without settings.
	stop    chan struct{}
	stopped sync.WaitGroup

	// The world around the board: it stays when the board loses its power.
	physical  map[string]any
	power     bool
	unplugged bool
	hanging   bool
	hungAt    int64
	ghosts    []*mqttclient.Client // Connections the FMS does not know to be dead yet.

	// What the running program knows. boot makes it all new.
	running     bool
	bootAt      int64
	bootedAt    int64
	reset       string
	inputs      []*input
	outputs     []*output
	tests       map[string]int64
	restartAt   int64
	client      *mqttclient.Client
	attempts    chan attempt
	connecting  bool
	nextAttempt int64
	backoff     int64
	refusal     byte
	probe       bool // Ask for the outputs on the next connection.
	approved    bool
	gone        bool // The FMS is not there.
	lost        bool // There is no connection.
	lostAt      int64
	heardAt     int64
	confirming  bool
	confirmAt   int64
	nextStatus  int64
	nextBeat    int64
	nextPing    int64
	seq, beats  int64
	update      string
	identify    int64
	clock       fieldClock
	field       fieldState
	waiting     []outgoing // Sent while the cable was out; TCP delivers it if the cable comes back in time.
}

// New starts a board with these settings. An empty token makes a new board; with the token of an earlier one it is that
// board again.
func New(config kits.Config, token string) *Board {
	if token == "" {
		made := make([]byte, 16)
		_, _ = rand.Read(made)
		token = hex.EncodeToString(made)
	}
	number := sha256.Sum256([]byte(token))
	b := &Board{
		Token: token, started: time.Now(), boardID: hex.EncodeToString(number[:3]), stop: make(chan struct{}),
		physical: make(map[string]any), power: true,
	}
	b.mu.Lock()
	b.setConfig(config)
	b.boot("power")
	b.mu.Unlock()
	b.stopped.Add(1)
	go b.run()
	return b
}

// Close switches the board off for good. It says goodbye, so that the FMS shows it as offline at once.
func (b *Board) Close() {
	close(b.stop)
	b.stopped.Wait()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.goodbye()
	b.dropGhosts()
	b.forgetAttempts()
}

func (b *Board) now() int64 { return time.Since(b.started).Milliseconds() }

func (b *Board) fieldTime(now int64) int64 { return now + b.clock.offset }

func (b *Board) setConfig(config kits.Config) {
	if config.ID == "" {
		config.ID = config.Kind + "-" + b.boardID
		config.ID = config.ID[:min(len(config.ID), 40)]
	}
	if config.Name == "" {
		config.Name = config.ID
	}
	if config.Port == 0 {
		config.Port = 1883
	}
	b.config, b.fresh = config, false
	// What the sensors see at first: nothing pressed, every stop button safe.
	physical := make(map[string]any)
	for _, part := range config.Parts {
		first := map[string]any{"stop": 1.0, "button": 0.0, "scale": 0.0, "distance": 1000.0}[part.Type]
		if old, ok := b.physical[part.ID]; ok {
			first = old
		}
		if first != nil {
			physical[part.ID] = first
		}
	}
	b.physical = physical
}

// boot starts the program afresh, as after a loss of power.
func (b *Board) boot(reason string) {
	now := b.now()
	b.running, b.hanging, b.bootedAt, b.reset = true, false, now, reason
	b.inputs, b.outputs, b.tests = nil, nil, make(map[string]int64)
	b.restartAt, b.client, b.connecting, b.waiting = 0, nil, false, nil
	b.attempts = make(chan attempt, 4)
	b.nextAttempt, b.backoff, b.refusal, b.probe, b.approved = now, firstBackoffMs, 0, true, false
	b.gone, b.lost, b.lostAt, b.confirming = true, true, now, false
	b.seq, b.beats, b.update, b.identify = 0, 0, "", 0
	b.clock, b.field = fieldClock{}, fieldState{}
	if b.fresh {
		return
	}
	for _, part := range b.config.Parts {
		switch part.Type {
		case "stop":
			b.inputs = append(b.inputs, &input{part: part, value: 0.0})
		case "button", "scale", "distance":
			b.inputs = append(b.inputs, &input{part: part})
		case "counter":
			b.inputs = append(b.inputs, &input{part: part, value: 0.0})
		case "tag":
			b.inputs = append(b.inputs, &input{part: part, value: ""})
		case "battery":
		default:
			b.outputs = append(b.outputs, newOutput(part))
		}
	}
	for _, o := range b.outputs {
		o.allowed = b.permission(o.part)
	}
}

// permission is the part's until and never as one question, or nil.
func (b *Board) permission(part kits.Part) func() bool {
	if part.Until == "" && part.Never == "" {
		return nil
	}
	return func() bool {
		if part.Until != "" && b.contactOpen(part.Until) {
			return false
		}
		other := b.output(part.Never)
		return other == nil || other.pin == 0
	}
}

// contactOpen is whether the pin of a button part reads high. The firmware looks at the pin itself.
func (b *Board) contactOpen(id string) bool {
	for _, in := range b.inputs {
		if in.part.ID == id {
			return (number(b.physical[id]) != 0) == in.part.Open
		}
	}
	return true
}

func (b *Board) output(id string) *output {
	for _, o := range b.outputs {
		if o.part.ID == id {
			return o
		}
	}
	return nil
}

func (b *Board) input(id string) *input {
	for _, in := range b.inputs {
		if in.part.ID == id {
			return in
		}
	}
	return nil
}

func (b *Board) run() {
	defer b.stopped.Done()
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-ticker.C:
			b.mu.Lock()
			b.step(b.now())
			b.mu.Unlock()
		}
	}
}

func (b *Board) step(now int64) {
	if !b.running {
		if b.power && now >= b.bootAt {
			b.boot(b.reset)
		}
		return
	}
	for _, o := range b.outputs {
		o.guard(now)
	}
	if b.hanging {
		if now-b.hungAt >= watchdogMs {
			b.halt("watchdog", now+bootMs)
		}
		return
	}
	if b.fresh {
		b.restartIfAsked(now)
		return
	}
	for _, in := range b.inputs {
		b.read(in, now)
	}
	for _, o := range b.outputs {
		o.tick(now, b.fieldTime(now), b.clock.valid())
	}
	b.watchFms(now)
	b.connection(now)
	if slices.ContainsFunc(b.outputs, func(o *output) bool { return o.limit.refused }) {
		b.sendStatus(now) // So that the FMS does not show as moving what is still.
	}
	for id, end := range b.tests {
		if now >= end {
			if o := b.output(id); o != nil {
				o.endAttempt(now)
			}
			delete(b.tests, id)
		}
	}
	b.restartIfAsked(now)
}

func (b *Board) restartIfAsked(now int64) {
	if b.restartAt != 0 && now >= b.restartAt {
		b.goodbye()
		b.halt("software", now+bootMs)
	}
}

// halt stops the program without a word to the FMS. The board starts again at bootAt if it has power.
func (b *Board) halt(reason string, bootAt int64) {
	b.abandon()
	b.forgetAttempts()
	b.running, b.hanging, b.reset, b.bootAt = false, false, reason, bootAt
	for _, o := range b.outputs {
		// A servo without power stays where it is; everything else is off.
		if o.part.Type != "servo" {
			o.apply(nil, b.now())
		}
	}
}

// goodbye ends the connection in the polite way, as far as the FMS can hear it.
func (b *Board) goodbye() {
	if b.client == nil {
		return
	}
	if b.unplugged {
		b.abandon()
		return
	}
	b.send("status", map[string]any{"online": false}, true)
	b.client.Disconnect()
	b.client = nil
}

// abandon forgets the connection but leaves it open: nothing tells the FMS that a board without power is gone. It ends
// when the board is back, or when the FMS has had enough of the silence.
func (b *Board) abandon() {
	if b.client != nil {
		b.ghosts = append(b.ghosts, b.client)
		b.client = nil
	}
	b.waiting = nil
}

// forgetAttempts lets a connection that is still being made end by itself: the program that wanted it is gone.
func (b *Board) forgetAttempts() {
	if !b.connecting {
		return
	}
	b.connecting = false
	go func(results chan attempt) {
		for result := range results {
			if !result.asked {
				if result.client != nil {
					result.client.Close(errors.New("the board has restarted"))
				}
				return
			}
		}
	}(b.attempts)
}

func (b *Board) dropGhosts() {
	for _, ghost := range b.ghosts {
		ghost.Close(errors.New("the board is gone"))
	}
	b.ghosts = nil
}

// Inputs

// read takes over what the physical input does, with the firmware's debouncing.
func (b *Board) read(in *input, now int64) {
	physical := b.physical[in.part.ID]
	switch in.part.Type {
	case "stop":
		if number(physical) == 0 {
			in.candidate = nil
			if in.value != 0.0 {
				b.report(in, 0.0, now)
				b.heartbeat(now)
			}
		} else if in.value != 1.0 && b.settled(in, 1.0, recoverMs, now) {
			b.report(in, 1.0, now)
			b.heartbeat(now)
		}
	case "button":
		wait := buttonMs
		if in.part.Ms > 0 {
			wait = int64(in.part.Ms)
		}
		if settled := b.settled(in, number(physical), wait, now); settled && in.value != in.candidate {
			b.report(in, in.candidate, now)
		}
	case "scale", "distance":
		deadband, every := 50.0, int64(200)
		if in.part.Type == "distance" {
			deadband, every = 5, 50
			physical = min(number(physical), 2000)
		}
		value := number(physical)
		if in.value == nil || math.Abs(value-number(in.value)) > deadband && now-in.lastSent >= every {
			b.report(in, value, now)
		}
	}
}

func (b *Board) settled(in *input, value any, wait, now int64) bool {
	if in.candidate != value {
		in.candidate, in.since = value, now
	}
	return now-in.since >= wait
}

func (b *Board) report(in *input, value any, now int64) {
	in.value, in.lastSent = value, now
	b.sendInput(in)
}

func (b *Board) sendInput(in *input) {
	// Nothing is kept for later: a button pressed during an outage must not start a match when the FMS is back.
	if b.client == nil || in.value == nil {
		return
	}
	b.seq++
	b.send("in/"+in.part.ID, map[string]any{"v": in.value, "seq": b.seq}, false)
}

func (b *Board) heartbeat(now int64) {
	stops := make(map[string]any)
	for _, in := range b.inputs {
		if in.part.Type == "stop" {
			stops[in.part.ID] = in.value
		}
	}
	if len(stops) == 0 || b.client == nil {
		return
	}
	b.beats++
	b.send("hb", map[string]any{"seq": b.beats, "ch": stops}, false)
	b.nextBeat = now + heartbeatMs
}

// The connection

func (b *Board) send(topic string, message any, retain bool) {
	payload, err := json.Marshal(message)
	if err == nil {
		b.sendRaw(outgoing{topicPrefix + "dev/" + b.config.ID + "/" + topic, payload, retain})
	}
}

func (b *Board) sendRaw(message outgoing) {
	switch {
	case b.client == nil:
	case b.unplugged:
		b.waiting = append(b.waiting, message)
	default:
		_ = b.client.Publish(message.topic, message.payload, message.retain)
	}
}

// watchFms notices that the FMS is gone, and that it is back. A connection stays open for many seconds after the FMS
// computer went to sleep or a cable was pulled, so what counts is whether the FMS still tells the time.
func (b *Board) watchFms(now int64) {
	up := b.client != nil
	if !up && !b.lost {
		b.lost, b.lostAt, b.confirming = true, now, false
		for _, o := range b.outputs {
			o.linkLost(now)
			if b.gone {
				o.fmsGone(now) // Again, for what came in after a silence.
			}
		}
	} else if up && b.lost {
		b.lost, b.heardAt = false, now
	}
	gone := b.gone || now-b.lostAt >= lostMs
	if up {
		// A board that waits for approval is sent no outputs, so for them there is no FMS yet.
		gone = now-b.heardAt > silentMs || !b.approved
	}
	if gone != b.gone {
		b.gone = gone
		for _, o := range b.outputs {
			if gone {
				o.fmsGone(now)
			} else {
				o.fmsBack(now)
			}
		}
	}
	if b.confirming && !b.gone && now >= b.confirmAt {
		b.confirming = false
		for _, o := range b.outputs {
			o.dropUnconfirmed(now)
		}
	}
}

func (b *Board) connection(now int64) {
	for more := true; more; {
		select {
		case result := <-b.attempts:
			b.attempted(result, now)
		default:
			more = false
		}
	}
	if b.client == nil {
		if !b.connecting && b.config.FMS != "" && now >= b.nextAttempt {
			b.connecting = true
			go b.connect(b.attempts, b.config, b.Token, b.unplugged)
		}
		return
	}
	for !b.unplugged {
		select {
		case message := <-b.client.Messages():
			b.received(message, now)
			continue
		case <-b.client.Done():
			b.disconnected(now)
			return
		default:
		}
		break
	}
	if now-b.heardAt > deadMs {
		// Nobody is at the other end any more, so start again.
		if b.unplugged {
			b.abandon()
		} else {
			b.client.Close(errors.New("nothing heard from the FMS"))
		}
		b.disconnected(now)
		return
	}
	if now >= b.nextStatus {
		b.sendStatus(now)
	}
	if now >= b.nextBeat {
		b.heartbeat(now)
	}
	if now >= b.nextPing {
		b.nextPing = now + (keepAlive / 3).Milliseconds()
		if !b.unplugged {
			_ = b.client.Ping()
		}
	}
}

func (b *Board) disconnected(now int64) {
	// The FMS also ends the connection when it approves the board, so ask for the outputs again straight away.
	b.client, b.waiting, b.approved, b.probe, b.nextAttempt = nil, nil, false, true, now
}

// connect runs on a goroutine of its own, because the FMS may take seconds to answer.
func (b *Board) connect(results chan attempt, config kits.Config, token string, unplugged bool) {
	if unplugged {
		results <- attempt{err: errors.New("the network cable is out")}
		return
	}
	client, err := mqttclient.Dial(net.JoinHostPort(config.FMS, strconv.Itoa(config.Port)), mqttclient.Options{
		ClientID: config.ID, Username: config.ID, Password: token, KeepAlive: keepAlive,
		WillTopic: topicPrefix + "dev/" + config.ID + "/status", WillPayload: []byte(`{"online":false}`), WillRetain: true,
	})
	results <- attempt{client: client, err: err}
}

func (b *Board) attempted(result attempt, now int64) {
	if result.asked {
		if result.client != b.client {
			return // The answer to a connection that is gone.
		}
		if result.err == nil && result.approved {
			b.approved = true
		}
		return
	}
	b.connecting = false
	if result.err != nil {
		var refused mqttclient.Refused
		if errors.As(result.err, &refused) {
			// This changes only when somebody acts on the Devices page, so try again slowly.
			b.refusal, b.nextAttempt = refused.Code, now+refusedRetryMs
			return
		}
		b.nextAttempt = now + b.backoff
		b.backoff = min(2*b.backoff, maxBackoffMs)
		return
	}
	if b.unplugged {
		b.ghosts = append(b.ghosts, result.client)
		return
	}
	b.dropGhosts()
	b.client, b.backoff, b.refusal, b.heardAt = result.client, firstBackoffMs, 0, now
	b.announce(now)
	go subscribe(result.client, b.attempts, b.config.ID, b.probe)
	b.probe = false
}

// announce introduces the board on a new connection: the manifest first, then where every input stands, so that the FMS
// counts from there.
func (b *Board) announce(now int64) {
	b.sendRaw(outgoing{topicPrefix + "dev/" + b.config.ID + "/manifest", b.config.Manifest(Firmware), true})
	b.sendStatus(now)
	for _, in := range b.inputs {
		if in.part.Type != "tag" { // A tag is an event and not a state, so it is not sent again.
			b.sendInput(in)
		}
	}
	b.nextBeat, b.nextPing = now, now+(keepAlive/3).Milliseconds()
	for _, o := range b.outputs {
		o.unconfirmed = true
	}
	b.confirming, b.confirmAt = true, now+confirmMs
}

// subscribe asks for the field's news and the board's outputs. The FMS refuses the outputs of a board that waits for
// approval, and drops the connection once it is approved.
func subscribe(client *mqttclient.Client, results chan attempt, id string, probe bool) {
	granted, err := client.Subscribe(topicPrefix+"field/#", subscribeWait)
	if err != nil || !probe {
		return
	}
	for _, topic := range []string{"out/+", "cmd"} {
		if granted, err = client.Subscribe(topicPrefix+"dev/"+id+"/"+topic, subscribeWait); err != nil || !granted {
			break
		}
	}
	results <- attempt{client: client, err: err, asked: true, approved: granted}
}

func (b *Board) sendStatus(now int64) {
	b.nextStatus = now + statusMs
	status := map[string]any{
		"online": true, "up": (now - b.bootedAt) / 1000, "heap": 180000, "ip": "127.0.0.1", "reset": b.reset,
	}
	if b.config.Net == kits.NetWifi {
		status["rssi"] = -50
	}
	if b.update != "" {
		status["update"] = b.update
	}
	for _, part := range b.config.Parts {
		if part.Type == "battery" {
			status["batt"] = 80
		}
	}
	stopped := make(map[string]int64)
	for _, o := range b.outputs {
		if o.limit.refused {
			o.limit.refused = false
			stopped[o.part.ID] = o.limit.ended
		}
	}
	if len(stopped) > 0 {
		status["stopped"] = stopped
	}
	b.send("status", status, true)
}

func (b *Board) received(message mqttclient.Message, now int64) {
	rest, ok := strings.CutPrefix(message.Topic, topicPrefix)
	if !ok {
		return
	}
	if name, ok := strings.CutPrefix(rest, "field/"); ok {
		b.heardAt = now
		switch name {
		case "clock":
			var clock struct {
				T *int64 `json:"t"`
			}
			if json.Unmarshal(message.Payload, &clock) == nil && clock.T != nil {
				b.clock.sample(*clock.T - now)
			}
		case "state":
			var state fieldState
			if json.Unmarshal(message.Payload, &state) == nil {
				state.received, state.valid = now, true
				b.field = state
			}
		}
		return
	}
	rest, ok = strings.CutPrefix(rest, "dev/"+b.config.ID+"/")
	if !ok {
		return
	}
	var payload command
	if len(message.Payload) > 0 && json.Unmarshal(message.Payload, &payload) != nil {
		return
	}
	if id, ok := strings.CutPrefix(rest, "out/"); ok {
		o := b.output(id)
		switch {
		case o == nil:
		case payload == nil:
			o.clear(now)
		default:
			o.receive(payload, now, b.fieldTime(now), b.clock.valid())
		}
		return
	}
	if rest == "cmd" {
		switch payload["do"] {
		case "identify":
			b.identify = now + identifyMs
		case "reboot":
			b.restartAt = max(now, 1)
		case "update":
			b.update, b.nextStatus = "failed: a pretended board has no firmware to update", now
		}
	}
}

// state is one word for how far the board has got, as connectionState in the firmware.
func (b *Board) state() string {
	switch {
	case b.fresh:
		return "new"
	case b.client == nil:
		switch b.refusal {
		case mqttclient.IdentifierRefused:
			return "refused_id"
		case mqttclient.BadCredentials:
			return "refused_token"
		case mqttclient.NotAuthorized:
			return "blocked"
		}
		return "fms"
	case !b.approved:
		return "pending"
	case b.gone:
		return "silent"
	}
	return "ready"
}

func (b *Board) matchRunning() bool {
	return b.client != nil && (b.field.State == "running" || b.field.State == "countdown")
}

func problem(format string, args ...any) error { return fmt.Errorf(format, args...) }
