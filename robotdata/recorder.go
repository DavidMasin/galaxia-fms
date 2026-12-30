// Package robotdata reads what a robot program puts on NetworkTables: what the robot does now, and a recording of every
// time it was enabled, for the people who program it. It only ever reads. Nothing here may write to a robot, stop it or
// enable it, and nothing that moves may take what it says for proof that a robot stands still.
package robotdata

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/disk"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"log"
	"maps"
	"math"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	clientName = "galaxia-robot-page"
	robotPort  = "5810"
	// A SystemCore keeps its battery voltage on a server of its own.
	systemPort    = "6810"
	systemBattery = "/sys/battery"

	dialTimeout  = 2 * time.Second
	tryAgain     = 3 * time.Second
	everyValue   = 100 * time.Millisecond // How often a value is asked for, and
	pinnedValue  = 20 * time.Millisecond  // one that is pinned.
	askEvery     = 500 * time.Millisecond
	tickEvery    = 100 * time.Millisecond
	writeEvery   = 500 * time.Millisecond
	askBattery   = 3 * time.Second // How long to wait for the program to say the voltage before asking the SystemCore.
	knowCode     = 3 * time.Second // How long a program that starts takes to say which one it is.
	historyLasts = 60 * time.Second

	// Older than this, what the robot said is not known any more.
	Stale = 2 * time.Second
	// The robot is often disabled for a moment between two modes; that is one recording.
	afterDisabled = 3 * time.Second
	// A program that starts anew has a clock that starts anew.
	clockJump = 2 * time.Second

	mostTopics       = 5000
	fewTopics        = 5 // With fewer nothing can be told from their age.
	mostParts4Robot  = 8000
	mostPoints       = 3100
	leastFreeBytes   = 1 << 30
	holderLasts      = 3 * time.Hour
	markAfter        = 2 * time.Minute
	statusConsole    = 50
	limitToldEvery   = 5 * time.Second
	mostTellsAMinute = 60
)

type fieldValue struct {
	kind  string
	value any
}

// link is what is used of a connection to a robot. It has no way to write to one, and must not get one.
type link interface {
	AskTime() error
	Browse(prefix string, handle func(nt4.Topic)) error
	ClockWithin() time.Duration
	Close()
	Done() <-chan struct{}
	HeardAt() time.Time
	Hurry(names []string, period time.Duration) error
	LocalTime(timestampUs int64) time.Time
	ServerTimeUs() int64
	TakeRoundTrips() []time.Duration
	SubscribeAllEvery(prefix string, period time.Duration, handle func(nt4.Value)) error
}

type point struct {
	at    time.Time
	value float64
}

// known is the newest of one part of a value, with its last minute if it is a number.
type known struct {
	kind   string
	value  any
	at     time.Time // When the robot set it.
	came   time.Time // When it last came.
	points []point
}

type topicValue struct {
	kind  string
	atUs  int64
	value any
	// The time of the first value that came.
	firstUs int64
}

type limitState struct {
	Limit
	now     any
	over    bool
	since   time.Time
	worst   float64
	toldAt  time.Time
	counted time.Time // Up to when the time over the limit is in the recording.
}

// Holder is who has the robot now, as people say it here. It stops nobody from anything.
type Holder struct {
	Name  string    `json:"name"`
	Note  string    `json:"note"`
	Since time.Time `json:"since"`
}

// Recorder follows one robot. A Recorder that is not started knows nothing and answers so.
type Recorder struct {
	folder string
	bus    *bus.Bus
	// OnChange is called, without a lock held, when the status has changed or was not told for a while.
	OnChange func()
	now      func() time.Time
	free     func(folder string) (uint64, error)

	// What the arena asks for and says, without waiting for whoever has the mutex.
	resting    atomic.Bool
	teamNow    atomic.Int64
	addressNow atomic.Value

	changed chan struct{} // The settings or the match changed: look at the connection again.
	// Serializes what touches the files. Taken before mutex, never after it.
	files sync.Mutex

	mutex       sync.Mutex
	settings    Settings
	defaultTeam int
	teamFrom    string // Where defaultTeam comes from.
	holder      Holder

	client       link
	host         string // The one that answered last.
	connected    time.Time
	heardOnce    time.Time
	problem      string
	units        map[string]string
	topics       map[string]*topicValue
	parts        map[string]*known
	control      controlState
	direct       bool // The control state is WPILib's own, not a copy in a log.
	logged       loggedControl
	battery      float64
	batteryAt    time.Time
	batteryTopic string
	rank         int // How much the topic of the battery is to be believed.
	code         Code
	hasCode      bool
	alerts       alertBoard
	console      []ConsoleLine
	limits       []*limitState

	zeroAt      time.Time // When the robot's clock was zero.
	heardBefore time.Time // When the connection before was last heard, until it is known if the program started since.
	codeKnown   Code      // The program that was last told about.
	newCodeAt   time.Time // A program started; it is told about once it had time to say what it is.

	list       []*Recording          // Oldest first.
	session    *session              // The recording that goes on.
	field      map[string]fieldValue // What the field's devices last saw and did.
	run        string                // The practice run that goes on in the field, and
	driver     string                // who drives in it.
	ending     []*session            // Those whose last bytes are still to be written.
	fullDisk   bool
	statusKey  string
	vitals     vitals
	connection connection
	radio      *Radio // The newest, or nil.
	toldAt     time.Time
	told       map[string][]time.Time
	own        ownLogs // The logs on the robot itself; see ownlog.go.
}

// New makes a recorder that keeps its files in folder. It reads its settings, and nothing else happens until Run.
func New(folder string, events *bus.Bus) *Recorder {
	recorder := &Recorder{
		folder: folder, bus: events, now: time.Now, free: disk.Free, changed: make(chan struct{}, 1),
		settings: defaultSettings(), told: map[string][]time.Time{}, field: map[string]fieldValue{},
	}
	if err := recorder.loadSettings(); err != nil {
		log.Printf("The robot page starts with its first settings: %v", err)
	}
	recorder.loadOwnLogs()
	recorder.forget()
	recorder.publish()
	return recorder
}

// forget drops what was known from the connection. The mutex is held, or nobody else has the recorder yet.
func (recorder *Recorder) forget() {
	recorder.client = nil
	recorder.units, recorder.topics, recorder.parts = map[string]string{}, map[string]*topicValue{}, map[string]*known{}
	recorder.control, recorder.direct, recorder.logged = controlState{}, false, loggedControl{}
	recorder.battery, recorder.batteryAt, recorder.rank = 0, time.Time{}, 0
	recorder.batteryTopic = ""
	recorder.code, recorder.hasCode, recorder.alerts = Code{}, false, alertBoard{}
	recorder.newCodeAt = time.Time{}
	recorder.vitals.forget()
	recorder.setLimits()
}

func (recorder *Recorder) setLimits() {
	old := recorder.limits
	recorder.limits = nil
	for _, limit := range recorder.settings.Limits {
		state := &limitState{Limit: limit}
		for _, before := range old {
			if before.Limit == limit && recorder.client != nil {
				state = before
			}
		}
		if part := recorder.parts[limit.Topic]; state.now == nil && part != nil {
			state.now = part.value
		}
		recorder.limits = append(recorder.limits, state)
	}
}

// Run reads the recordings, and follows the robot until the context ends.
func (recorder *Recorder) Run(ctx context.Context) {
	recorder.files.Lock()
	recorder.loadRecordings()
	recorder.loadConnection()
	recorder.files.Unlock()

	written := make(chan struct{})
	go func() {
		defer close(written)
		ticker := time.NewTicker(writeEvery)
		defer ticker.Stop()
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-ticker.C:
			}
			recorder.write()
		}
	}()
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		recorder.collectOwn(ctx)
	}()
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				recorder.sample()
			}
		}
	}()
	for ctx.Err() == nil {
		for _, target := range recorder.targets() {
			if recorder.follow(ctx, target) || ctx.Err() != nil {
				break
			}
		}
		recorder.tick()
		select {
		case <-ctx.Done():
		case <-recorder.changed:
		case <-time.After(tryAgain):
		}
	}
	<-written
	<-sampled
	<-collected
	recorder.write()
	recorder.files.Lock()
	recorder.writeConnection(true)
	recorder.files.Unlock()
}

func (recorder *Recorder) wake() {
	select {
	case recorder.changed <- struct{}{}:
	default:
	}
}

// team is the robot's team. The mutex is held.
func (recorder *Recorder) team() int {
	if recorder.settings.Team > 0 {
		return recorder.settings.Team
	}
	return recorder.defaultTeam
}

// publish keeps what the arena asks for up to date. The mutex is held.
func (recorder *Recorder) publish() {
	recorder.teamNow.Store(int64(recorder.team()))
	recorder.addressNow.Store(recorder.address())
}

// Team is the team whose robot is read, or 0. It never waits.
func (recorder *Recorder) Team() int {
	return int(recorder.teamNow.Load())
}

// Address is the robot's address without a port: the one that answers or did last, or else the likeliest. It is empty
// while nobody said which team's robot it is. It never waits.
func (recorder *Recorder) Address() string {
	return recorder.addressNow.Load().(string)
}

// Resting reports whether robots are left alone, because a match of the schedule is on. It never waits.
func (recorder *Recorder) Resting() bool {
	return recorder.resting.Load()
}

// SetResting says whether robots are to be left alone. The arena's loop calls it all the time, so it never waits.
func (recorder *Recorder) SetResting(resting bool) {
	if recorder.resting.Swap(resting) != resting {
		recorder.wake()
	}
}

// Where the team comes from, unless somebody chose it.
const (
	FromTeamList = "team_list"
	FromFieldApp = "field_app"
	chosenTeam   = "chosen"
)

// SetDefaultTeam says which team it is as long as nobody chose one, and where that comes from; 0 for none.
func (recorder *Recorder) SetDefaultTeam(team int, from string) {
	recorder.mutex.Lock()
	moved := recorder.defaultTeam != team
	recorder.defaultTeam, recorder.teamFrom = team, from
	recorder.publish()
	recorder.mutex.Unlock()
	if moved {
		recorder.wake()
	}
}

// addresses are where the robot may be, the likeliest first. In normal mode a mock SystemCore has a second address on
// the field's own network, which this computer reaches without one on the team's. The mutex is held.
func (recorder *Recorder) addresses() []string {
	if recorder.settings.Address != "" {
		if host, port, err := splitAddress(recorder.settings.Address); err == nil {
			return []string{net.JoinHostPort(host, port)}
		}
		return nil
	}
	team := recorder.team()
	if team == 0 {
		return nil
	}
	return []string{
		fmt.Sprintf("10.%d.%d.2:%s", team/100, team%100, robotPort),
		fmt.Sprintf("10.0.100.%d:%s", 80+team%19, robotPort),
	}
}

func (recorder *Recorder) targets() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.resting.Load() {
		recorder.problem = ""
		return nil
	}
	return recorder.addresses()
}

// addressesNow are the hosts of addresses. The mutex is held.
func (recorder *Recorder) addressesNow() []string {
	hosts := []string{}
	for _, address := range recorder.addresses() {
		host, _, _ := net.SplitHostPort(address)
		hosts = append(hosts, host)
	}
	return hosts
}

// address is the one for Address. The mutex is held.
func (recorder *Recorder) address() string {
	hosts := recorder.addressesNow()
	if slices.Contains(hosts, recorder.host) {
		return recorder.host
	}
	if len(hosts) == 0 {
		return ""
	}
	return hosts[0]
}

// follow reads from the robot at target until the connection ends or is no longer wanted. It returns false if there was
// no robot.
func (recorder *Recorder) follow(ctx context.Context, target string) bool {
	dial, cancel := context.WithTimeout(ctx, dialTimeout)
	client, err := nt4.Dial(dial, target, clientName)
	cancel()
	if err != nil {
		recorder.mutex.Lock()
		if recorder.problem = "The robot does not answer at " + recorder.address() + "."; recorder.resting.Load() {
			recorder.problem = ""
		}
		recorder.mutex.Unlock()
		return false
	}
	defer client.Close()
	host, port, _ := net.SplitHostPort(target)
	recorder.begin(client, host)
	defer recorder.lost()
	if client.Browse("", recorder.announced) != nil ||
		client.SubscribeAllEvery("", everyValue, func(value nt4.Value) { recorder.received(client, value) }) != nil {
		return true
	}
	hurried := recorder.hurry(client, nil)

	if port == robotPort {
		side, stop := context.WithCancel(ctx)
		defer stop()
		go recorder.followBattery(side, client, net.JoinHostPort(host, systemPort))
	}
	ask, tick := time.NewTicker(askEvery), time.NewTicker(tickEvery)
	defer ask.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return true
		case <-client.Done():
			return true
		case <-ask.C:
			if client.AskTime() != nil {
				return true
			}
		case <-tick.C:
			recorder.tick()
		case <-recorder.changed:
			if !slices.Contains(recorder.targets(), target) {
				recorder.wake() // Somewhere else, at once.
				return true
			}
			hurried = recorder.hurry(client, hurried)
		}
	}
}

// hurry asks for the pinned values more often than for the rest. It returns those that were asked for by now.
func (recorder *Recorder) hurry(client link, before []string) []string {
	recorder.mutex.Lock()
	names := []string{}
	for _, pin := range recorder.settings.Pins {
		if topic := topicOf(pin); !slices.Contains(before, topic) && !slices.Contains(names, topic) {
			names = append(names, topic)
		}
	}
	recorder.mutex.Unlock()
	if len(names) > 0 {
		_ = client.Hurry(names, pinnedValue) // A connection that broke is noticed by its reader.
	}
	return append(before, names...)
}

// followBattery reads the voltage from the SystemCore when the robot program does not say it.
func (recorder *Recorder) followBattery(ctx context.Context, robot link, target string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(askBattery):
		}
		recorder.mutex.Lock()
		found := recorder.rank > 1
		recorder.mutex.Unlock()
		if found {
			return
		}
		dial, cancel := context.WithTimeout(ctx, dialTimeout)
		client, err := nt4.Dial(dial, target, clientName)
		cancel()
		if err != nil {
			continue
		}
		_ = client.SubscribeEvery([]string{systemBattery}, askEvery, func(value nt4.Value) {
			value.TimestampUs = robot.ServerTimeUs() // This server has a clock of its own.
			recorder.received(robot, value)
		})
		keep := time.NewTicker(askEvery)
		for open := true; open; {
			select {
			case <-ctx.Done():
				open = false
			case <-client.Done():
				open = false
			case <-keep.C:
				// Only changes are sent, so a steady voltage is as fresh as the connection.
				recorder.mutex.Lock()
				if recorder.client == robot && recorder.rank == 1 {
					recorder.batteryAt = client.HeardAt()
				}
				recorder.mutex.Unlock()
				open = client.AskTime() == nil
			}
		}
		keep.Stop()
		client.Close()
	}
}

func (recorder *Recorder) begin(client link, host string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.forget()
	if host != recorder.host {
		recorder.heardBefore = time.Time{} // Another robot.
	}
	recorder.client, recorder.host, recorder.problem = client, host, ""
	recorder.connected = recorder.now()
	recorder.publish()
	recorder.setLimits()
	zeroAt := client.LocalTime(0)
	if jump := zeroAt.Sub(recorder.zeroAt).Abs(); !recorder.zeroAt.IsZero() && jump > clockJump {
		recorder.codeStarted()
	}
	recorder.zeroAt = zeroAt
	recorder.tell("robot.connected", map[string]any{})
}

// codeStarted notes that the robot's program is another run of it than before. The mutex is held.
func (recorder *Recorder) codeStarted() {
	recorder.newCodeAt, recorder.heardBefore = recorder.connected, time.Time{}
	recorder.vitals.starts.add(1, recorder.connected)
	if point := recorder.connection.current; point != nil {
		point.Started = true
	}
	if recorder.session == nil && len(recorder.list) > 0 {
		// The recording before ended because the program did, not because the radio did.
		if last := recorder.list[len(recorder.list)-1]; last.End == EndLost && !last.GoingOn &&
			recorder.connected.Sub(last.endedAt()) < time.Minute {
			last.End = EndRestarted
			last.unsaved = true
		}
	}
}

// lookForStart finds a new run of the program where the clock does not start anew with it, as may be on a SystemCore:
// there everything that the robot says is newer than what it said before the connection broke. After a mere loss of the
// radio, what never changes is older. The mutex is held.
func (recorder *Recorder) lookForStart(now time.Time) {
	if recorder.heardBefore.IsZero() || recorder.client == nil || now.Sub(recorder.connected) <= knowCode {
		return
	}
	before := recorder.heardBefore
	recorder.heardBefore = time.Time{}
	if len(recorder.topics) < fewTopics {
		return
	}
	for name, topic := range recorder.topics {
		if name != systemBattery && !recorder.client.LocalTime(topic.firstUs).After(before) {
			return
		}
	}
	recorder.codeStarted()
}

func (recorder *Recorder) lost() {
	recorder.mutex.Lock()
	recorder.heardBefore = recorder.client.HeardAt()
	if recorder.control.enabled {
		recorder.tell("robot.disabled", map[string]any{"reason": EndLost, "at": recorder.now().UTC()})
	}
	recorder.stopSession(EndLost, recorder.now())
	if !recorder.resting.Load() && slices.Contains(recorder.addressesNow(), recorder.host) {
		recorder.connection.drops.add(1, recorder.now()) // And not because nobody wants to read it any more.
	}
	recorder.forget()
	recorder.tell("robot.disconnected", map[string]any{})
	recorder.mutex.Unlock()
	recorder.tick()
}

// tell puts an event on the bus, with the team. A robot that says a thing over and over does not fill the field's
// journal: beyond a number of events of a kind in a minute the rest is left out. The mutex is held.
func (recorder *Recorder) tell(kind string, data map[string]any) bus.Event {
	now := recorder.now()
	recent := slices.DeleteFunc(recorder.told[kind], func(at time.Time) bool { return now.Sub(at) > time.Minute })
	if recorder.told[kind] = recent; recorder.bus == nil || len(recent) >= mostTellsAMinute {
		return bus.Event{}
	}
	recorder.told[kind] = append(recent, now)
	data["team"] = recorder.team()
	return recorder.bus.Publish(kind, data)
}

func (recorder *Recorder) announced(topic nt4.Topic) {
	if topic.Unit == "" {
		return
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if len(recorder.units) < mostTopics {
		recorder.units[topic.Name] = short(topic.Unit, 20)
	}
}

// received takes one value of the robot. It runs for every one of them, so it only remembers.
func (recorder *Recorder) received(client link, value nt4.Value) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.client != client || strings.HasPrefix(value.Topic, "$") {
		return
	}
	now := recorder.now()
	atUs := value.TimestampUs
	if atUs <= 0 {
		atUs = client.ServerTimeUs() // Set before the program's clock ran.
	}
	at := client.LocalTime(atUs)
	if at.After(now) {
		at = now
	}
	topic := recorder.topics[value.Topic]
	if topic == nil {
		if len(recorder.topics) >= mostTopics {
			return
		}
		topic = &topicValue{firstUs: atUs}
		recorder.topics[value.Topic] = topic
	}
	topic.kind, topic.atUs, topic.value = value.Type, atUs, value.Value
	if recorder.session != nil {
		recorder.session.add(value.Topic, value.Type, atUs, value.Value)
	}
	if hidden(value.Topic) {
		return
	}
	for _, one := range partsOf(value.Topic, value.Type, value.Value) {
		recorder.takePart(one, at, now)
	}
	recorder.takeMeaning(value, atUs, at, now)
}

func (recorder *Recorder) takePart(one part, at, now time.Time) {
	entry := recorder.parts[one.name]
	if entry == nil {
		if len(recorder.parts) >= mostParts4Robot {
			return
		}
		entry = &known{}
		recorder.parts[one.name] = entry
	}
	if text, ok := one.value.(string); ok {
		one.value = short(text, longestLine)
	}
	entry.kind, entry.value, entry.at, entry.came = one.kind, one.value, at, now
	if number, ok := one.value.(float64); ok {
		oldest := now.Add(-historyLasts)
		// The last one before the minute is kept: a value holds until the next one.
		drop := 0
		for drop+1 < len(entry.points) && entry.points[drop+1].at.Before(oldest) {
			drop++
		}
		entry.points = append(entry.points[max(drop, len(entry.points)-mostPoints):], point{at, number})
	}
	for _, limit := range recorder.limits {
		if limit.Topic == one.name {
			recorder.takeLimited(limit, one.value, now)
		}
	}
}

func (recorder *Recorder) takeLimited(limit *limitState, value any, now time.Time) {
	limit.now = value
	over := limit.broken(value)
	number, _ := value.(float64)
	if math.IsInf(number, 0) {
		// Robot code that divides by zero says infinity. It is beyond the limit, but no number that can be kept or shown:
		// the worst stays the last real one, or the limit itself.
		if number = limit.worst; !limit.over {
			number = limit.Value
		}
	}
	if over && (!limit.over || limit.worse(number, limit.worst)) {
		limit.worst = number
	}
	if over != limit.over {
		limit.over, limit.since = over, now
		if over {
			limit.counted = now
		}
		if !over || now.Sub(limit.toldAt) > limitToldEvery {
			recorder.tell("robot.limit", map[string]any{
				"name": limit.Name, "topic": limit.Topic, "value": showable(value), "over": over,
			})
			limit.toldAt = now
		}
	}
	if over && recorder.session != nil {
		recorder.session.overLimit(limit, now)
	}
}

// controlNames are the topics of WPILib's control word: 2027's, that of its alphas, and the one up to 2026.
var controlNames = []string{"/DriverStation/ControlWord", "/FMSInfo/ControlWord", "/FMSInfo/FMSControlWord"}

// takeMeaning looks for what a value says about the robot as a whole.
func (recorder *Recorder) takeMeaning(value nt4.Value, atUs int64, at, now time.Time) {
	recorder.vitals.take(value.Topic, value.Value, at, now)
	switch typed := value.Value.(type) {
	case bool:
		if recorder.logged.take(value.Topic, typed) && !recorder.direct {
			recorder.setControl(recorder.logged.state(), atUs, at, now)
		}
	case []byte:
		if slices.Contains(controlNames, value.Topic) {
			recorder.direct = true
			recorder.setControl(newControl(typed), atUs, at, now)
		}
		return
	case int64, float64:
		if value.Topic == controlNames[2] {
			recorder.direct = true
			word, _ := asFloat(typed)
			recorder.setControl(oldControl(int64(word)), atUs, at, now)
			return
		}
	}
	if rank := batteryRank(value.Topic); rank > 0 && rank >= recorder.rank {
		if volts, ok := asFloat(value.Value); ok && volts > 0 && volts < 30 {
			recorder.rank, recorder.battery, recorder.batteryAt = rank, volts, now
			recorder.batteryTopic = value.Topic
			recorder.vitals.volted(volts, recorder.control, now)
			if recorder.session != nil {
				recorder.session.battery(volts)
				recorder.session.recording.BatteryTopic = value.Topic
			}
		}
	}
	if level := alertLevel(value.Topic, value.Type); level != "" {
		came, went := recorder.alerts.take(value.Topic, level, value.Value, now)
		for _, alert := range came {
			recorder.tell("robot.alert", map[string]any{"level": alert.Level, "text": alert.Text})
			if recorder.session != nil {
				recorder.session.alert(alert, now)
			}
		}
		for _, alert := range went {
			recorder.tell("robot.alert_cleared", map[string]any{"level": alert.Level, "text": alert.Text})
		}
		return
	}
	if lines := consoleLines(value.Topic, value.Value, at); lines != nil {
		recorder.console = append(recorder.console, lines...)
		if extra := len(recorder.console) - mostConsoleLines; extra > 0 {
			recorder.console = slices.Clone(recorder.console[extra:])
		}
		return
	}
	if recorder.code.take(value.Topic, value.Value) {
		recorder.hasCode = true
	}
}

// setControl takes what the robot says about being enabled.
func (recorder *Recorder) setControl(state controlState, atUs int64, at, now time.Time) {
	if !state.known {
		return
	}
	before := recorder.control
	recorder.control = state
	if state.enabled {
		recorder.vitals.disabledAt = time.Time{}
	} else if !before.known || before.enabled {
		recorder.vitals.disabledAt = now
	}
	switch {
	case state.enabled && (!before.enabled || before.mode != state.mode):
		event := recorder.tell("robot.enabled", map[string]any{"mode": state.mode, "at": at.UTC()})
		if recorder.session == nil && recorder.settings.Record {
			recorder.startSession(atUs, now, false)
		}
		if recorder.session != nil {
			recorder.session.mode(state.mode, atUs, event)
		}
	case !state.enabled && before.enabled:
		reason := EndDisabled
		if state.eStop {
			reason = EndEStop
		}
		event := recorder.tell("robot.disabled", map[string]any{"reason": reason, "at": at.UTC()})
		if recorder.session != nil {
			recorder.session.disabled(reason, atUs, now, event)
		}
	}
}

// tick does what goes by time.
func (recorder *Recorder) tick() {
	recorder.mutex.Lock()
	now := recorder.now()
	if session := recorder.session; session != nil {
		for _, limit := range recorder.limits {
			if limit.over {
				session.overLimit(limit, now)
			}
		}
		switch {
		case session.isOver(now):
			recorder.stopSession(session.recording.End, now)
		case session.isLong():
			byHand, enabled := session.recording.ByHand, recorder.control.enabled
			recorder.stopSession(EndSplit, now)
			if (byHand || enabled) && recorder.client != nil {
				atUs := recorder.client.ServerTimeUs()
				if recorder.startSession(atUs, now, byHand); enabled && recorder.session != nil {
					recorder.session.mode(recorder.control.mode, atUs, bus.Event{})
				}
			}
		}
	}
	recorder.lookForStart(now)
	if !recorder.newCodeAt.IsZero() && now.Sub(recorder.newCodeAt) > knowCode {
		recorder.newCodeAt = time.Time{}
		recorder.codeKnown = recorder.code
		recorder.tell("robot.code_started", map[string]any{"code": recorder.codeOrNil()})
	}
	if recorder.holder.Name != "" && now.Sub(recorder.holder.Since) > holderLasts {
		recorder.holder = Holder{}
	}
	key := recorder.key(now)
	since := now.Sub(recorder.toldAt)
	tell := since > 5*time.Second || since > askEvery && key != recorder.statusKey
	if tell {
		recorder.statusKey, recorder.toldAt = key, now
	}
	recorder.mutex.Unlock()
	if tell && recorder.OnChange != nil {
		recorder.OnChange()
	}
}

// key changes when something changes that people should be told at once.
func (recorder *Recorder) key(now time.Time) string {
	status := recorder.status(now)
	status.Age, status.BatteryAge, status.Console = nil, nil, nil // Those change all the time.
	if status.Battery != nil {
		tenths := float64(int(*status.Battery*5)) / 5
		status.Battery = &tenths
	}
	for i := range status.Limits {
		status.Limits[i].Now = nil
	}
	if status.Recording != nil {
		status.Recording.Seconds, status.Recording.Bytes, status.Recording.BatteryLow = 0, 0, nil
		status.Recording.Limits = nil
	}
	data, err := json.Marshal(status)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

// LimitStatus is a limit with its value now.
type LimitStatus struct {
	Limit
	Now  any  `json:"now"`
	Over bool `json:"over"`
}

// Status is the robot at a glance. What is not known is null.
type Status struct {
	Team       int           `json:"team"`
	TeamFrom   string        `json:"teamFrom"` // chosen, team_list, field_app, or empty without a team.
	Address    string        `json:"address"`
	Connected  bool          `json:"connected"`
	Age        *float64      `json:"age"` // Seconds since the robot last said anything.
	Problem    string        `json:"problem"`
	Resting    bool          `json:"resting"`
	Enabled    *bool         `json:"enabled"`
	Mode       string        `json:"mode"`
	EStop      bool          `json:"eStop"`
	Battery    *float64      `json:"battery"`
	BatteryAge *float64      `json:"batteryAge"`
	Code       *Code         `json:"code"`
	Alerts     []Alert       `json:"alerts"`
	Console    []ConsoleLine `json:"console,omitempty"`
	Limits     []LimitStatus `json:"limits,omitempty"`
	Pins       []string      `json:"pins,omitempty"`
	Recording  *Recording    `json:"recording"`
	Newest     *Recording    `json:"newest"`
	Holder     *Holder       `json:"holder"`
}

func (recorder *Recorder) codeOrNil() *Code {
	if !recorder.hasCode {
		return nil
	}
	code := recorder.code
	return &code
}

// Status says how the robot is now.
func (recorder *Recorder) Status() Status {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.status(recorder.now())
}

func (recorder *Recorder) status(now time.Time) Status {
	from := ""
	if recorder.settings.Team > 0 {
		from = chosenTeam
	} else if recorder.defaultTeam > 0 {
		from = recorder.teamFrom
	}
	status := Status{
		TeamFrom: from,
		Team:     recorder.team(), Address: recorder.address(), Connected: recorder.client != nil, Problem: recorder.problem,
		Resting: recorder.resting.Load(), Alerts: append([]Alert{}, recorder.alerts.now...),
		Limits: []LimitStatus{}, Pins: append([]string{}, recorder.settings.Pins...),
	}
	if recorder.client != nil {
		recorder.heardOnce = recorder.client.HeardAt()
	}
	if !recorder.heardOnce.IsZero() {
		age := seconds(now.Sub(recorder.heardOnce))
		status.Age = &age
	}
	fresh := recorder.client != nil && now.Sub(recorder.heardOnce) <= Stale
	if fresh {
		if recorder.control.known {
			enabled := recorder.control.enabled
			status.Enabled, status.Mode, status.EStop = &enabled, recorder.control.mode, recorder.control.eStop
		}
		if recorder.rank > 0 {
			battery, age := round(recorder.battery, 100), seconds(now.Sub(recorder.batteryAt))
			if recorder.rank > 1 {
				age = *status.Age // Only changes are sent: a steady voltage is as fresh as the connection.
			}
			status.Battery, status.BatteryAge = &battery, &age
		}
	}
	status.Code = recorder.codeOrNil()
	status.Console = append([]ConsoleLine{}, recorder.console[max(0, len(recorder.console)-statusConsole):]...)
	for _, limit := range recorder.limits {
		one := LimitStatus{Limit: limit.Limit}
		if fresh {
			one.Now, one.Over = showable(limit.now), limit.over
		}
		status.Limits = append(status.Limits, one)
	}
	if recorder.session != nil {
		recording := recorder.session.copy(now)
		status.Recording = &recording
	}
	for _, recording := range slices.Backward(recorder.list) {
		if !recording.GoingOn {
			newest := recording.clone()
			status.Newest = &newest
			break
		}
	}
	if recorder.holder.Name != "" {
		holder := recorder.holder
		status.Holder = &holder
	}
	switch {
	case status.Resting:
		status.Problem = "Robots are left alone during a match. The page goes on after it."
	case status.Team == 0 && recorder.settings.Address == "":
		status.Problem = "Choose the team whose robot this is."
	case recorder.client == nil && status.Problem == "":
		status.Problem = "Looking for the robot."
	case recorder.client != nil && !fresh:
		status.Problem = "The robot has stopped answering. What it did last is not what it does now."
	case recorder.client != nil && !recorder.control.known && now.Sub(recorder.connected) > knowCode:
		status.Problem = "The robot program does not say whether the robot is enabled, so recordings do not start by " +
			"themselves. Press Record."
	case recorder.client != nil && recorder.settings.Record && recorder.fullDisk:
		status.Problem = "The disk of the field's computer is almost full, so nothing is recorded."
	}
	return status
}

func round(number, parts float64) float64 {
	return math.Round(number*parts) / parts
}

func seconds(length time.Duration) float64 {
	return round(max(length, 0).Seconds(), 10)
}

// ValueNow is a value as the robot last gave it.
type ValueNow struct {
	Name  string  `json:"name"`
	Kind  string  `json:"kind"`
	Unit  string  `json:"unit"`
	Value any     `json:"value"`
	Age   float64 `json:"age"` // Seconds since the robot set it. A value that stands still is not sent again.
}

// Values gives the values whose names hold every word of search, or exactly those named, and how many there are.
func (recorder *Recorder) Values(search string, names []string, limit int) (values []ValueNow, total int) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	found := names
	if len(names) == 0 {
		words := strings.Fields(strings.ToLower(search))
		for name := range recorder.parts {
			if holdsAll(strings.ToLower(name), words) {
				found = append(found, name)
			}
		}
		slices.SortFunc(found, byTopic)
	}
	values = []ValueNow{}
	for _, name := range found {
		part := recorder.parts[name]
		if part == nil {
			continue
		}
		if total++; len(values) < limit {
			values = append(values, ValueNow{name, part.kind, recorder.unit(name), showable(part.value),
				seconds(now.Sub(part.at))})
		}
	}
	return values, total
}

func (recorder *Recorder) unit(name string) string {
	if strings.HasSuffix(name, "degrees") && strings.Contains(name, partMark) {
		return "°"
	}
	return recorder.units[topicOf(name)]
}

func holdsAll(text string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

// byTopic puts names in order, and the parts of a list by their number.
func byTopic(a, b string) int {
	topicA, partA, _ := strings.Cut(a, partMark)
	topicB, partB, _ := strings.Cut(b, partMark)
	if topicA != topicB {
		return strings.Compare(topicA, topicB)
	}
	if len(partA) != len(partB) && partA != "" && partB != "" && partA[0] <= '9' && partB[0] <= '9' {
		return len(partA) - len(partB)
	}
	return strings.Compare(partA, partB)
}

// Series is a value over time. Between two times it holds the first one's value.
type Series struct {
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Unit   string    `json:"unit"`
	Times  []float64 `json:"times"`
	Values []any     `json:"values"`
}

// History is the last seconds of the named numbers, by seconds before now.
func (recorder *Recorder) History(names []string, length time.Duration) (time.Time, []Series) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	length = min(max(length, time.Second), historyLasts)
	series := []Series{}
	for _, name := range names {
		one := Series{Name: name, Kind: "number", Unit: recorder.unit(name), Times: []float64{}, Values: []any{}}
		if part := recorder.parts[name]; part != nil {
			for i, point := range part.points {
				before := now.Sub(point.at)
				if before > length {
					if i+1 < len(part.points) && now.Sub(part.points[i+1].at) >= length {
						continue
					}
					before = length
				}
				one.Times = append(one.Times, -round(before.Seconds(), 1000))
				one.Values = append(one.Values, showable(point.value))
			}
		}
		series = append(series, one)
	}
	return now.UTC(), series
}

// Settings gives a copy of the settings.
func (recorder *Recorder) Settings() Settings {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.settings.clone()
}

// ChangeSettings lets change work on a copy of the settings, and takes and saves it if it is right.
func (recorder *Recorder) ChangeSettings(change func(settings *Settings)) (Settings, error) {
	recorder.files.Lock()
	defer recorder.files.Unlock()
	settings := recorder.Settings()
	change(&settings)
	if err := settings.check(); err != nil {
		return settings, err
	}
	if err := saveFile(recorder.settingsPath(), settings); err != nil {
		return settings, fmt.Errorf("the settings could not be saved: %w", err)
	}
	recorder.mutex.Lock()
	recorder.settings = settings.clone()
	recorder.publish()
	recorder.setLimits()
	recorder.mutex.Unlock()
	recorder.wake()
	return settings, nil
}

// SetHolder says who has the robot now; an empty name is nobody.
func (recorder *Recorder) SetHolder(name, note string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.holder = Holder{Name: short(strings.TrimSpace(name), 40), Note: short(strings.TrimSpace(note), 120),
		Since: recorder.now().UTC()}
	if recorder.holder.Name == "" {
		recorder.holder = Holder{}
	}
}

func sortedKeys[V any](from map[string]V) []string {
	return slices.Sorted(maps.Keys(from))
}
