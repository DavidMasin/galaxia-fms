// The engine: it keeps the configuration of the active game and field profile compiled, and on every output tick works
// out which automations start and moves the running ones along.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"reflect"
	"runtime/debug"
	"slices"
	"sync"
	"time"
)

const (
	logLimit    = 300
	noticeLimit = 8
	// NoticeTime is how long a message stays on the pages if nobody dismisses it.
	NoticeTime  = 2 * time.Minute
	eventBuffer = 64
)

// FieldInfo is what the engine needs to know about the field beside the device snapshot.
type FieldInfo struct {
	Stop string // Which stop is pressed right now, in words; empty for none.
}

// Options are what an engine is built with.
type Options struct {
	Devices  *device.Manager
	Database *model.Database // Where the configuration is stored. SetDatabase replaces it.
	Bus      *bus.Bus        // Where starts, ends and failures are published. May be nil.
	Now      func() time.Time
	Field    func() FieldInfo // Called on the arena goroutine on every output tick.
	Sounds   func() []string  // What the audience display can play. May be nil.
	// PlaySound plays a sound on the audience display. Called on the arena goroutine, like Do.
	PlaySound func(sound string)
	// Do carries out a field action and calls report once, from any goroutine, with how it went.
	Do func(action string, report func(error))
}

// Engine runs the automations of the active field profile.
//
// Threading: the output tick runs on the arena goroutine with the arena's lock held. mu guards everything the tick
// shares with the pages, and is held for the whole tick; under it the engine calls only the device manager and the
// snapshot's evaluator, neither of which calls back. What an automation asks of the arena is collected and carried out
// after mu is released, because the arena asks the engine for its start conditions. storeMu serialises reloads and
// changes to the stored configuration; it is taken before mu, and the tick never takes it.
type Engine struct {
	options Options
	devices *device.Manager
	now     func() time.Time
	events  *bus.Subscription

	storeMu sync.Mutex
	db      *model.Database // Guarded by storeMu.

	mu          sync.Mutex
	program     *program
	words       Describer
	requested   configKey
	pendingGame *gamedef.Game
	reloading   bool
	reloadAgain bool
	loadError   string
	revision    int
	lastLock    string // Why moving parts were kept still at the last tick.
	paused      bool
	broken      string
	rules       map[string]*ruleState
	borrows     map[device.ChannelRef][]*borrow // The last one is shown.
	dirty       map[device.ChannelRef]bool
	requests    []request
	checks      []CheckStatus
	ignored     map[string]bool // Checks a person set aside for this match.
	started     bool            // Whether a tick has been seen since the program was loaded.
	stop        string
	fieldReset  bool
	volunteers  bool
	log         []Entry
	logSeq      int64
	notices     []Notice
	after       []func() // What the arena is asked for, once mu is released.
}

type configKey struct {
	game    *gamedef.Game
	profile string
}

type request struct {
	id string
	by string
}

// Entry is one line of the log: an automation started, ended, was refused or failed.
type Entry struct {
	Seq        int64     `json:"seq"`
	Time       time.Time `json:"time"`
	Kind       string    `json:"kind"`
	Automation string    `json:"automation,omitempty"`
	Name       string    `json:"name,omitempty"`
	Text       string    `json:"text"`
	Phase      string    `json:"phase,omitempty"`
	MatchTime  float64   `json:"matchTime,omitempty"`
}

// Kinds of log entries.
const (
	LogStarted = "started"
	LogStep    = "step"
	LogDone    = "done"
	LogEnded   = "ended"   // Before all steps were done: started again, no longer wanted, a stop.
	LogFailed  = "failed"  // A step was refused or did not finish in time.
	LogSkipped = "skipped" // Its trigger came, but a condition kept it from starting.
	LogPerson  = "person"  // Someone paused, allowed, ignored.
)

// Notice is a message for the people running the field.
type Notice struct {
	Seq     int64     `json:"seq"`
	Time    time.Time `json:"time"`
	Text    string    `json:"text"`
	Warning bool      `json:"warning"`
}

// CheckStatus is how one field check stands.
type CheckStatus struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Problem  string `json:"problem,omitempty"`
	OnlyWarn bool   `json:"onlyWarn"`
	Ignored  bool   `json:"ignored"`
}

// RuleStatus is how one automation stands.
type RuleStatus struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Off      bool       `json:"off"`
	Button   bool       `json:"button"`
	Broken   bool       `json:"broken"` // It has mistakes and does not run.
	Running  bool       `json:"running"`
	Step     int        `json:"step,omitempty"` // The step it is at, from 1.
	Steps    int        `json:"steps"`
	Count    int        `json:"count"` // How many times it started since the FMS did.
	LastTime *time.Time `json:"lastTime,omitempty"`
	LastText string     `json:"lastText,omitempty"` // Why it last started, or why it failed.
	Failed   bool       `json:"failed"`
	// In words, for whoever shows it: when it starts, what else must be so, and its steps.
	When       string   `json:"when"`
	Conditions []string `json:"conditions"`
	Does       []string `json:"does"`
	Moves      bool     `json:"moves"` // One of its steps moves something.
}

// Status is everything the pages show live.
type Status struct {
	Game        string                    `json:"game"`
	Profile     string                    `json:"profile"`
	Revision    int                       `json:"revision"`
	Paused      bool                      `json:"paused"`
	Broken      string                    `json:"broken,omitempty"`
	LoadError   string                    `json:"loadError,omitempty"`
	Stop        string                    `json:"stop,omitempty"`
	Lock        *device.MotionLock        `json:"lock"`
	OutputsOff  bool                      `json:"outputsOff"`
	MovingParts []device.MovingPartStatus `json:"movingParts"`
	HeldOutputs []device.HeldOutput       `json:"heldOutputs"`
	Automations []RuleStatus              `json:"automations"`
	Checks      []CheckStatus             `json:"checks"`
	Notices     []Notice                  `json:"notices"`
}

// NewEngine builds an engine and hooks it to the manager's output ticks. Nothing is loaded until the first tick says
// which game is active, or Reload is called.
func NewEngine(options Options) *Engine {
	e := &Engine{
		options: options, devices: options.Devices, db: options.Database, now: options.Now,
		rules: map[string]*ruleState{}, borrows: map[device.ChannelRef][]*borrow{},
		dirty: map[device.ChannelRef]bool{}, ignored: map[string]bool{},
	}
	if e.now == nil {
		e.now = time.Now
	}
	if options.Bus != nil {
		e.events = options.Bus.Subscribe([]string{"device.manifest"}, eventBuffer)
	}
	e.devices.AwaitMovingParts()
	e.devices.OnOutputTick(e.onOutputTick)
	return e
}

// Reload reads the configuration of the active profile for the given game and puts it in force. The pages call it
// after every change; the engine calls it by itself, in the background, when the game, the profile or a device's
// manifest changes.
func (e *Engine) Reload(game *gamedef.Game) error {
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	return e.reload(game)
}

// SetDatabase makes db the database the configuration is read from and stored in. With another one than before,
// because a backup was restored, what it holds is in force when this returns.
func (e *Engine) SetDatabase(db *model.Database, game *gamedef.Game) error {
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	if db == e.db && e.loaded() {
		return nil
	}
	e.db = db
	return e.reload(game)
}

func (e *Engine) loaded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.program != nil
}

// reload does what Reload says. The caller holds storeMu.
func (e *Engine) reload(game *gamedef.Game) error {
	profile := e.devices.Profile()
	config, loadErr := &Config{}, error(nil)
	if game != nil && e.db != nil {
		config, loadErr = e.read(game, profile)
	}
	if loadErr != nil {
		loadErr = fmt.Errorf("the automations of field profile %q could not be read: %v", profile, loadErr)
	}
	if loadErr != nil {
		if e.devices.AwaitsMovingParts() {
			// Whatever else cannot be read, what moves must be known before a relay is switched on.
			if parts, err := e.readParts(profile); err == nil {
				e.devices.SetMovingPartsOf(profile, compile(&Config{MovingParts: parts}, e.environment(game)).parts)
			} else {
				loadErr = fmt.Errorf("%v. Relays and other switched outputs stay off, because nothing says which of "+
					"them move something", loadErr)
			}
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		e.loadError = loadErr.Error()
		// What is in force stays, the guards of the moving parts above all.
		e.requested = configKey{game: game, profile: profile}
		if e.program == nil {
			e.checks = e.lostChecks()
		}
		return loadErr
	}
	e.use(config, configKey{game: game, profile: profile})
	return nil
}

// use puts a configuration in force. Automations that did not change go on if they are running.
func (e *Engine) use(config *Config, key configKey) {
	environment := e.environment(key.game)
	prog := compile(config, environment)
	words := e.Words(key.game)
	e.devices.SetMovingPartsOf(key.profile, prog.parts)
	e.devices.WatchInputs(prog.watch)

	e.mu.Lock()
	defer e.mu.Unlock()
	previous := e.program
	e.program, e.words, e.requested, e.pendingGame = prog, words, key, key.game
	e.paused, e.broken, e.loadError = config.Paused, "", ""
	for id, state := range e.rules {
		current := prog.byID[id]
		if current != nil && previous != nil && previous.game == prog.game && previous.byID[id] != nil &&
			reflect.DeepEqual(previous.byID[id].def, current.def) {
			// The compiled steps are new; a run in progress keeps the old ones, which say the same.
			state.rule = current
			continue
		}
		if state.run != nil {
			e.end(state, LogEnded, "it was changed")
		}
		delete(e.rules, id)
	}
	for _, compiled := range prog.rules {
		if e.rules[compiled.def.ID] == nil {
			e.rules[compiled.def.ID] = &ruleState{rule: compiled}
		}
	}
	e.checks = e.unlookedChecks(previous)
	e.revision++
}

// unlookedChecks are the checks of a program that has just been put in force. Until the next tick works them out, a
// check that did not change keeps its answer and any other counts as not in order: a match must not start in between as
// if there were none. The caller holds mu.
func (e *Engine) unlookedChecks(previous *program) []CheckStatus {
	checks := make([]CheckStatus, 0, len(e.program.checks))
	for _, current := range e.program.checks {
		def := current.def
		if def.Off {
			continue
		}
		status := CheckStatus{
			ID: def.ID, Name: def.Title(), Problem: def.Title() + ": not looked at yet", OnlyWarn: def.OnlyWarn,
			Ignored: e.ignored[def.ID],
		}
		if previous != nil && slices.ContainsFunc(previous.checks, func(one *check) bool {
			return reflect.DeepEqual(one.def, def)
		}) {
			if i := slices.IndexFunc(e.checks, func(one CheckStatus) bool { return one.ID == def.ID }); i >= 0 {
				status = e.checks[i]
			}
		}
		checks = append(checks, status)
	}
	return checks
}

func (e *Engine) environment(game *gamedef.Game) Environment {
	env := e.devices.Environment()
	environment := Environment{Game: game, Stations: env.Stations, Manifests: env.Manifests}
	if e.options.Sounds != nil {
		environment.Sounds = e.options.Sounds()
	}
	return environment
}

// requestReloadLocked asks for a reload in the background. The caller holds mu.
func (e *Engine) requestReloadLocked() {
	if e.pendingGame == nil {
		return
	}
	if e.reloading {
		e.reloadAgain = true
		return
	}
	e.reloading = true
	go func() {
		for {
			e.mu.Lock()
			game := e.pendingGame
			e.mu.Unlock()
			if err := e.Reload(game); err != nil {
				log.Printf("Automations: %v", err)
			}
			e.mu.Lock()
			if !e.reloadAgain {
				e.reloading = false
				e.mu.Unlock()
				return
			}
			e.reloadAgain = false
			e.mu.Unlock()
		}
	}()
}

func (e *Engine) onOutputTick(snapshot *device.Snapshot) {
	var info FieldInfo
	if e.options.Field != nil {
		info = e.options.Field()
	}
	for _, action := range e.update(snapshot, info) {
		action()
	}
}

// update runs one tick and returns what the arena is to be asked for. A mistake in this package must not take the
// field down with it: it is caught, every borrowed output goes back to what normally drives it, and the automations
// stay off until they are loaded again. Stops do not pass through here.
func (e *Engine) update(snapshot *device.Snapshot, info FieldInfo) (after []func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if failure := recover(); failure != nil {
			log.Printf("The automations stopped because of a mistake in the FMS: %v\n%s", failure, debug.Stack())
			e.broken = fmt.Sprintf("the automations stopped because of a mistake in the FMS: %v", failure)
			for _, state := range e.rules {
				state.run = nil
			}
			for ref := range e.borrows {
				e.devices.ReturnOutput(ref)
			}
			clear(e.borrows)
			clear(e.dirty)
			e.checks, e.after = e.lostChecks(), nil
			after = nil
		}
	}()

	profile := e.devices.Profile()
	if key := (configKey{game: snapshot.Game, profile: profile}); snapshot.Game != nil && key != e.requested {
		e.requested, e.pendingGame = key, snapshot.Game
		e.requestReloadLocked()
	}
	e.takeEventsLocked()
	if e.broken != "" {
		if newMatch(snapshot.Events) {
			clear(e.ignored)
		}
		e.checks = e.lostChecks()
		return nil
	}
	if e.program == nil || e.program.game != snapshot.Game || e.program.game == nil {
		// Not loaded yet, or the game just changed: nothing of the old game goes on.
		for _, state := range e.rules {
			if state.run != nil {
				e.end(state, LogEnded, "the game changed")
			}
		}
		e.flush(snapshot.Time)
		if newMatch(snapshot.Events) {
			clear(e.ignored)
		}
		// The last answers stay until the program for this game is there: the checks belong to the field.
		if lost := e.lostChecks(); lost != nil {
			e.checks = lost
		}
		return e.takeAfter()
	}
	t := &tick{engine: e, snapshot: snapshot, now: snapshot.Time, info: info}
	t.run()
	return e.takeAfter()
}

func (e *Engine) takeAfter() []func() {
	after := e.after
	e.after = nil
	return after
}

func (e *Engine) takeEventsLocked() {
	if e.events == nil {
		return
	}
	for {
		select {
		case _, ok := <-e.events.C:
			if !ok {
				e.events = nil
				return
			}
			e.requestReloadLocked()
		default:
			return
		}
	}
}

// note adds a line to the log and publishes it. The caller holds mu.
func (e *Engine) note(kind string, rule *Automation, text string, clock *device.Snapshot) {
	e.logSeq++
	entry := Entry{Seq: e.logSeq, Time: e.now(), Kind: kind, Text: text}
	if clock != nil {
		entry.Phase = clock.Clock.Phase
		if clock.Clock.State == "running" {
			entry.MatchTime = clock.Clock.MatchTime
		}
	}
	if rule != nil {
		entry.Automation, entry.Name = rule.ID, rule.Title()
	}
	e.log = append(e.log, entry)
	if len(e.log) > logLimit {
		e.log = append([]Entry(nil), e.log[len(e.log)-logLimit:]...)
	}
	if e.options.Bus != nil {
		eventBus := e.options.Bus
		e.after = append(e.after, func() { eventBus.Publish("automation."+kind, entry) })
	}
}

func (e *Engine) notify(text string, warning bool) {
	// The same message again takes the place of the old one: a button pressed ten times is one thing to read.
	e.notices = slices.DeleteFunc(slices.Clone(e.notices), func(notice Notice) bool { return notice.Text == text })
	e.logSeq++
	e.notices = append(e.notices, Notice{Seq: e.logSeq, Time: e.now(), Text: text, Warning: warning})
	if len(e.notices) > noticeLimit {
		e.notices = append([]Notice(nil), e.notices[len(e.notices)-noticeLimit:]...)
	}
}

// Run starts an automation because a person asked for it. It starts at the next tick.
func (e *Engine) Run(id, by string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := e.rules[id]
	switch {
	case e.broken != "":
		return fmt.Errorf("%s", e.broken)
	case state == nil && e.program != nil && e.program.config.Automation(id) != nil:
		return fmt.Errorf("it has mistakes to correct first (Setup > Automation)")
	case state == nil:
		return fmt.Errorf("there is no automation %q", id)
	case state.rule.def.Off:
		return fmt.Errorf("%s is switched off", state.rule.def.Title())
	case e.paused:
		return fmt.Errorf("the automations are paused")
	case e.stop != "" && !state.rule.def.DuringStop:
		return fmt.Errorf("not while %s", e.stop)
	}
	e.requests = append(e.requests, request{id: id, by: by})
	return nil
}

// Cancel ends an automation that is running.
func (e *Engine) Cancel(id, by string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := e.rules[id]
	if state == nil || state.run == nil {
		return fmt.Errorf("it is not running")
	}
	e.end(state, LogEnded, by+" ended it")
	return nil
}

// IgnoreCheck sets a failing field check aside until another match is loaded or this one ends.
func (e *Engine) IgnoreCheck(id, by string, ignore bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.checks {
		if check := &e.checks[i]; check.ID == id {
			check.Ignored = ignore
			if ignore {
				e.ignored[id] = true
				e.note(LogPerson, nil, fmt.Sprintf("%s ignored the check %q for this match", by, check.Name), nil)
			} else {
				delete(e.ignored, id)
			}
			return nil
		}
	}
	return fmt.Errorf("there is no field check %q", id)
}

// DismissNotice removes a message from the pages; 0 removes all of them.
func (e *Engine) DismissNotice(seq int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := e.notices[:0:0]
	for _, notice := range e.notices {
		if seq != 0 && notice.Seq != seq {
			kept = append(kept, notice)
		}
	}
	e.notices = kept
}

// NotePerson logs something a person did to the field's outputs.
func (e *Engine) NotePerson(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note(LogPerson, nil, text, nil)
}

// lostChecksID is the check that stands for all the others when they cannot be worked out. No check of a person's own
// can have this id.
const lostChecksID = "~checks"

// lostChecks is what stands in for the field checks when they do not run: nobody would know that the gate is open. A
// person can set it aside for one match, like any check, so that a mistake in the FMS does not end the event. There is
// none if no check that keeps a match from starting was set up. The caller holds mu.
func (e *Engine) lostChecks() []CheckStatus {
	reason := ""
	switch {
	case e.loadError != "":
		reason = "they could not be read"
	case e.broken != "" && e.program != nil && slices.ContainsFunc(e.program.checks, func(one *check) bool {
		return !one.def.Off && !one.def.OnlyWarn
	}):
		reason = "the automations stopped working"
	default:
		return nil
	}
	return []CheckStatus{{
		ID: lostChecksID, Name: "Field checks", Problem: "the field checks are not running: " + reason,
		Ignored: e.ignored[lostChecksID],
	}}
}

// newMatch reports whether what was ignored for a match counts again.
func newMatch(events []string) bool {
	return slices.ContainsFunc(events, func(event string) bool {
		return event == EventMatchLoaded || event == device.EventMatchEnd || event == device.EventMatchAbort
	})
}

// StartConditions are the field checks that keep a match from starting.
func (e *Engine) StartConditions() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var conditions []string
	for _, check := range e.checks {
		if !check.OK && !check.OnlyWarn && !check.Ignored {
			conditions = append(conditions, "field check: "+check.Problem)
		}
	}
	return conditions
}

// Sounds returns the sounds the automations play on the audience display, so that it can load them beforehand.
func (e *Engine) Sounds() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var sounds []string
	if e.program != nil {
		for _, compiled := range e.program.rules {
			for _, step := range compiled.steps {
				if step.def.Sound != "" {
					sounds = append(sounds, step.def.Sound)
				}
			}
		}
	}
	return sounds
}

// Log returns the log, newest first, at most limit entries.
func (e *Engine) Log(limit int) []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	entries := []Entry{}
	for i := len(e.log) - 1; i >= 0 && len(entries) < limit; i-- {
		entries = append(entries, e.log[i])
	}
	return entries
}

// Status returns how everything stands.
func (e *Engine) Status() Status {
	status := Status{
		Profile: e.devices.Profile(), Lock: e.devices.MotionLock(), OutputsOff: e.devices.OutputsOff(),
		MovingParts: e.devices.MovingParts(), HeldOutputs: e.devices.HeldOutputs(), Automations: []RuleStatus{},
		Checks: []CheckStatus{}, Notices: []Notice{},
	}
	moving := make(map[string]bool)
	for _, part := range status.MovingParts {
		moving[part.Device+"/"+part.Channel] = true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	status.Revision, status.Paused, status.Broken, status.LoadError = e.revision, e.paused, e.broken, e.loadError
	status.Stop = e.stop
	status.Checks = append(status.Checks, e.checks...)
	now := e.now()
	for _, notice := range e.notices {
		if now.Sub(notice.Time) < NoticeTime {
			status.Notices = append(status.Notices, notice)
		}
	}
	if e.program == nil {
		return status
	}
	if e.program.game != nil {
		status.Game = e.program.game.ID
	}
	for _, def := range e.program.config.Automations {
		own := RuleStatus{
			ID: def.ID, Name: def.Title(), Off: def.Off, Button: def.Button || def.When.Hand, Broken: true,
			Steps: len(def.Steps), When: e.words.Trigger(&def.When), Conditions: e.words.Conditions(def),
			Does: make([]string, len(def.Steps)),
		}
		for i := range def.Steps {
			own.Does[i] = e.words.Step(&def.Steps[i])
			own.Moves = own.Moves || moving[def.Steps[i].Output]
		}
		if state := e.rules[def.ID]; state != nil && e.program.byID[def.ID] != nil {
			own.Broken, own.Count, own.LastText, own.Failed = false, state.count, state.lastText, state.failed
			if !state.lastStart.IsZero() {
				last := state.lastStart
				own.LastTime = &last
			}
			if state.run != nil {
				own.Running, own.Step = true, state.run.at()
			}
		}
		status.Automations = append(status.Automations, own)
	}
	return status
}
