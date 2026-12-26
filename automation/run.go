// One tick of the engine: which automations start, and how far the running ones have got.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/rules"
	"reflect"
	"slices"
	"time"
)

const (
	// Groups of steps one automation may go through in one tick: a list of steps that take no time is done at once,
	// but never without end.
	groupsPerTick = maxSteps
	// How long an automation waits for a field action, such as loading the next match, to be carried out.
	actionTimeout = 15 * time.Second
)

// ruleState is what the engine remembers of an automation.
type ruleState struct {
	rule *rule
	run  *run
	// How its trigger stood at the last tick. A trigger that has just been loaded, or whose device was away, only
	// takes note of how things are: nothing starts because the FMS did, or because a device came back.
	known     bool
	active    bool
	since     time.Time
	fired     bool
	value     any
	lastStart time.Time
	lastText  string
	failed    bool
	count     int
	skipped   string
}

// run is an automation that is running.
type run struct {
	rule    *rule
	person  bool // A person started it.
	started time.Time
	pass    int
	group   int
	steps   []*stepRun // Of the current group.
	borrows []*borrow  // Every output it has.
}

type stepRun struct {
	step    *step
	started time.Time
	done    bool
	borrow  *borrow
	pending bool // A field action is being carried out.
	result  error
}

// borrow is an output an automation shows something on.
type borrow struct {
	ref     device.ChannelRef
	step    *step
	since   time.Time
	command *device.Command
	shown   *device.Command // What the device manager was last given for it.
	err     error
	noted   bool
}

// at returns the step the run is at, from 1.
func (r *run) at() int {
	step := 1
	for i := 0; i < r.group && i < len(r.rule.groups); i++ {
		step += len(r.rule.groups[i])
	}
	return min(step, len(r.rule.steps))
}

type tick struct {
	engine   *Engine
	snapshot *device.Snapshot
	now      time.Time
	info     FieldInfo
	roots    map[string]any
	offline  map[string]bool
	edges    map[device.ChannelRef][]device.InputEdge
	events   []string
}

func (t *tick) run() {
	e := t.engine
	t.roots = e.devices.OutputExtraRoots(t.snapshot)
	t.roots["stopped"] = t.info.Stop != ""
	t.offline = make(map[string]bool)
	t.edges = make(map[device.ChannelRef][]device.InputEdge)
	for _, edge := range e.devices.TakeInputEdges() {
		t.edges[edge.ChannelRef] = append(t.edges[edge.ChannelRef], edge)
	}
	t.takeFieldEvents()

	lock := ""
	if state := e.devices.MotionLock(); state != nil {
		lock = state.Reason
	}
	if lock != e.lastLock && len(e.devices.MovingParts()) > 0 {
		if lock != "" {
			e.note(LogPerson, nil, "Every moving part is kept still: "+lock, t.snapshot)
		} else {
			e.note(LogPerson, nil, "The moving parts may move again", t.snapshot)
		}
	}
	e.lastLock = lock

	aborted := slices.Contains(t.events, device.EventMatchAbort)
	if t.info.Stop != "" || aborted || e.paused {
		reason := t.info.Stop
		switch {
		case reason != "":
		case aborted:
			reason = "the match was aborted"
		default:
			reason = "the automations were paused"
		}
		for _, compiled := range e.program.rules {
			state := e.rules[compiled.def.ID]
			if state.run != nil && (!compiled.def.DuringStop || e.paused) {
				e.end(state, LogEnded, reason)
			}
		}
	}

	for _, compiled := range e.program.rules {
		state := e.rules[compiled.def.ID]
		if cause := t.triggered(state); cause != "" {
			t.start(state, cause, state.rule.def.When.Person, false)
		}
	}
	requests := e.requests
	e.requests = nil
	for _, request := range requests {
		if state := e.rules[request.id]; state != nil {
			t.start(state, request.by+" pressed the button", true, true)
		}
	}
	for _, compiled := range e.program.rules {
		t.advance(e.rules[compiled.def.ID])
	}
	e.flush(t.now)
	t.runChecks()
}

// takeFieldEvents collects the match events, and works out the ones about the field itself.
func (t *tick) takeFieldEvents() {
	e := t.engine
	t.events = append(t.events, t.snapshot.Events...)
	add := func(happened bool, event string) {
		if happened && e.started {
			t.events = append(t.events, event)
		}
	}
	add(t.info.Stop != "" && e.stop == "", EventStopPressed)
	add(t.info.Stop == "" && e.stop != "", EventStopReleased)
	add(t.snapshot.FieldReset && !e.fieldReset, EventFieldReset)
	add(t.snapshot.Volunteers && !e.volunteers, EventVolunteers)
	add(
		(e.fieldReset || e.volunteers) && !t.snapshot.FieldReset && !t.snapshot.Volunteers, EventFieldClosed,
	)
	e.started, e.stop = true, t.info.Stop
	e.fieldReset, e.volunteers = t.snapshot.FieldReset, t.snapshot.Volunteers
	if newMatch(t.events) {
		clear(e.ignored)
	}
}

func (t *tick) isOffline(id string) bool {
	offline, known := t.offline[id]
	if !known {
		offline = !t.engine.devices.InputsKnown(id)
		t.offline[id] = offline
	}
	return offline
}

// eval evaluates an expression. known is false if it cannot be answered: a device whose input it reads is away, or it
// failed. An answer that is not known starts nothing and counts as not true.
func (t *tick) eval(expr *expression, own string) (value any, known bool, err error) {
	for _, id := range expr.devices {
		if t.isOffline(id) {
			return nil, false, fmt.Errorf("device %q is offline or has only just connected", id)
		}
	}
	value, err = t.snapshot.Eval(expr.program, own, t.roots)
	return value, err == nil, err
}

func (t *tick) isTrue(expr *expression, own string) bool {
	value, known, _ := t.eval(expr, own)
	return known && rules.Truthy(value)
}

// whyNot says why a condition is not true: that it is false, or that it cannot be answered now.
func (t *tick) whyNot(expr *expression, own, text string) string {
	if _, known, err := t.eval(expr, own); !known && err != nil {
		return err.Error()
	}
	return "this is not true: " + t.engine.words.Expression(text)
}

// triggered reports why an automation starts now, or "".
func (t *tick) triggered(state *ruleState) string {
	trigger := &state.rule.trigger
	def, own := trigger.def, state.rule.def.Alliance
	switch {
	case def.Hand:
		return ""
	case trigger.event != "":
		if slices.Contains(t.events, trigger.event) {
			return t.engine.words.Event(trigger.event)
		}
		return ""
	case trigger.edges:
		for _, edge := range t.edges[trigger.ref] {
			if edge.Kind != def.Is {
				continue
			}
			if def.Is == IsRead {
				if def.Text != "" && edge.Value != any(def.Text) {
					continue
				}
				return fmt.Sprintf("%s read %q", trigger.ref, edge.Value)
			}
			return fmt.Sprintf("%s was %s", trigger.ref, def.Is)
		}
		return ""
	case def.Changes != "":
		value, known, _ := t.eval(trigger.expr, own)
		if !known {
			state.known = false
			return ""
		}
		previous, wasKnown := state.value, state.known
		state.value, state.known = value, true
		if !wasKnown || reflect.DeepEqual(previous, value) {
			return ""
		}
		before, isNumber := rules.ToNumber(previous)
		after, stillNumber := rules.ToNumber(value)
		if isNumber && stillNumber && (def.To == ChangesUp && after < before || def.To == ChangesDown && after > before) {
			return ""
		}
		return fmt.Sprintf("%s went from %v to %v", t.engine.words.Expression(def.Changes), previous, value)
	}

	// What is left is something that is so or is not, perhaps for some time.
	var active, known bool
	if trigger.hasRef {
		active, known = t.inputLevel(state)
	} else {
		var value any
		value, known, _ = t.eval(trigger.expr, own)
		active = known && rules.Truthy(value)
	}
	if !known {
		state.known = false
		return ""
	}
	if !state.known {
		state.known, state.active, state.fired = true, active, active
		return ""
	}
	if !active {
		state.active, state.fired = false, false
		return ""
	}
	if !state.active {
		state.active, state.since = true, t.now
	}
	if state.fired || t.now.Sub(state.since) < trigger.hold {
		return ""
	}
	state.fired = true
	if trigger.hasRef {
		return fmt.Sprintf("%s is %s", t.engine.words.Channel(def.Input), def.Is)
	}
	return t.engine.words.Expression(def.Becomes)
}

// inputLevel reports whether an input is as its trigger says.
func (t *tick) inputLevel(state *ruleState) (active, known bool) {
	trigger := &state.rule.trigger
	value, safety, ok := t.engine.devices.InputLevel(trigger.ref)
	if !ok {
		return false, false
	}
	def := trigger.def
	margin := 0.0
	if state.known && state.active {
		margin = def.Margin
	}
	switch def.Is {
	case IsPressed:
		return (value != 0) != safety, true
	case IsReleased:
		return (value != 0) == safety, true
	case IsAbove:
		return value > *def.Than-margin, true
	case IsBelow:
		return value < *def.Than+margin, true
	}
	return false, false
}

// start starts an automation unless something keeps it from starting. person says that a person started it, and asked
// that they did it on a page and wait to see it start.
func (t *tick) start(state *ruleState, cause string, person, asked bool) {
	e, def := t.engine, state.rule.def
	refuse := func(reason string) {
		text := cause + ", but " + reason
		if asked {
			e.notify(fmt.Sprintf("%s did not start: %s", def.Title(), reason), true)
		}
		// A trigger that keeps coming would fill the log with the same line.
		if asked || state.skipped != reason {
			state.skipped = reason
			e.note(LogSkipped, def, text, t.snapshot)
		}
	}
	switch {
	case def.Off:
		return
	case e.paused:
		refuse("the automations are paused")
	case t.info.Stop != "" && !def.DuringStop:
		refuse(t.info.Stop)
	case len(def.Phases) > 0 && !slices.Contains(def.Phases, t.snapshot.Clock.Phase):
		refuse("it only runs during " + t.engine.words.phase(def.Phases[0]) + more(def.Phases))
	case def.Cooldown > 0 && !state.lastStart.IsZero() &&
		t.now.Sub(state.lastStart) < time.Duration(def.Cooldown*float64(time.Second)):
		refuse("it started less than " + seconds(def.Cooldown) + " ago")
	case state.run != nil && def.Again == AgainIgnore:
		refuse("it is still running")
	case state.rule.when != nil && !t.isTrue(state.rule.when, def.Alliance):
		refuse(t.whyNot(state.rule.when, def.Alliance, def.If))
	case state.rule.while != nil && !t.isTrue(state.rule.while, def.Alliance):
		refuse(t.whyNot(state.rule.while, def.Alliance, def.While))
	default:
		if state.run != nil {
			e.end(state, LogEnded, "it was started again")
		}
		state.run = &run{rule: state.rule, person: person, started: t.now}
		state.lastStart, state.lastText, state.failed, state.skipped = t.now, cause, false, ""
		state.count++
		e.note(LogStarted, def, cause, t.snapshot)
	}
}

func more(phases []string) string {
	if len(phases) > 1 {
		return " and other phases"
	}
	return ""
}

// advance moves a running automation along.
func (t *tick) advance(state *ruleState) {
	e := t.engine
	if state.run != nil {
		for _, held := range slices.Clone(state.run.borrows) {
			t.refresh(state.run, held)
		}
	}
	for i := 0; i < groupsPerTick; i++ {
		r := state.run
		if r == nil {
			return
		}
		def := r.rule.def
		if r.rule.while != nil && !t.isTrue(r.rule.while, def.Alliance) {
			e.end(state, LogDone, "no longer true: "+def.While)
			return
		}
		if r.group >= len(r.rule.groups) {
			// Everything is done; what stays, stays until the while ends it.
			if r.rule.while == nil || len(r.borrows) == 0 {
				e.end(state, LogDone, "all steps are done")
			}
			return
		}
		if r.steps == nil {
			for _, step := range r.rule.groups[r.group] {
				begun := &stepRun{step: step, started: t.now}
				r.steps = append(r.steps, begun)
				t.begin(r, begun)
			}
		}
		finished := true
		for _, current := range r.steps {
			if current.done {
				continue
			}
			if failure := t.follow(r, current); failure != "" {
				e.notify(fmt.Sprintf("%q stopped: %s", def.Title(), failure), true)
				e.end(state, LogFailed, failure)
				return
			}
			finished = finished && current.done
		}
		if !finished {
			return
		}
		r.steps = nil
		r.group++
		if r.group == len(r.rule.groups) && r.pass+1 < def.Repeat {
			// The next round starts at the next tick, so that steps that take no time do not all happen at once.
			r.pass, r.group = r.pass+1, 0
			return
		}
	}
}

// begin starts a step.
func (t *tick) begin(r *run, current *stepRun) {
	e, def := t.engine, current.step.def
	e.note(LogStep, r.rule.def, e.words.Step(def), t.snapshot)
	switch {
	case def.Sound != "":
		if play := e.options.PlaySound; play != nil {
			sound := def.Sound
			e.after = append(e.after, func() { play(sound) })
		}
		current.done = true
	case def.Say != "":
		e.notify(def.Say, false)
		current.done = true
	case def.Field != "":
		current.pending = true
		do, action := e.options.Do, def.Field
		if do == nil {
			current.pending = false
			return
		}
		e.after = append(e.after, func() {
			do(action, func(err error) {
				e.mu.Lock()
				defer e.mu.Unlock()
				current.pending, current.result = false, err
			})
		})
	case def.Output != "":
		current.borrow = &borrow{ref: current.step.ref, step: current.step, since: t.now}
		if def.Play != "" {
			t.refresh(r, current.borrow)
			current.done = true
			return
		}
		r.borrows = append(r.borrows, current.borrow)
		if current.step.moving && t.mayNotMove(r) {
			return
		}
		t.refresh(r, current.borrow)
		e.borrows[current.step.ref] = append(e.borrows[current.step.ref], current.borrow)
		e.dirty[current.step.ref] = true
	}
}

// follow works out how a step stands. It returns why the automation cannot go on, or "".
func (t *tick) follow(r *run, current *stepRun) string {
	e, def := t.engine, current.step.def
	elapsed := t.now.Sub(current.started)
	switch {
	case def.Field != "":
		if current.pending && elapsed < actionTimeout {
			return ""
		}
		current.done = true
		if current.pending {
			return FieldActionWords(def.Field) + ": nothing came of it"
		}
		if current.result != nil {
			return fmt.Sprintf("it could not %s: %v", FieldActionWords(def.Field), current.result)
		}
		return ""
	case def.Output != "":
		if current.step.moving {
			if failure := t.stuck(r, current.borrow); failure != "" {
				return failure
			}
		}
		if def.Stay {
			current.done = true
			return ""
		}
	}

	if current.step.until != nil && t.isTrue(current.step.until, r.rule.def.Alliance) {
		current.done = true
	} else if elapsed >= current.step.length {
		current.done = true
		if current.step.until != nil {
			late := fmt.Sprintf("after %s this was still not true: %s", seconds(def.For), def.Until)
			if def.Late != LateGoOn {
				return late
			}
			e.note(LogStep, r.rule.def, late+"; it went on", t.snapshot)
		}
	}
	if current.done && current.borrow != nil {
		e.giveBack(r, current.borrow)
	}
	return ""
}

// stuck says why a moving part may not do what its step says, or "". That ends the automation: going on with the steps
// after it, as if it had moved, could do harm.
func (t *tick) stuck(r *run, held *borrow) string {
	if t.mayNotMove(r) {
		return fmt.Sprintf(
			"%s may not move: between matches a part moves only when a person starts it",
			t.engine.words.Channel(held.step.def.Output),
		)
	}
	if held.err != nil {
		return held.err.Error()
	}
	if held.shown != nil && top(t.engine.borrows[held.ref]) == held {
		if blocked := t.engine.devices.MotionBlocked(held.ref); blocked != "" {
			return fmt.Sprintf("%s may not move: %s", t.engine.words.Channel(held.step.def.Output), blocked)
		}
	}
	return ""
}

// mayNotMove reports whether a run may move nothing now: nobody should be surprised, between matches, by a part that
// moves because a sensor or the clock said so.
func (t *tick) mayNotMove(r *run) bool {
	return !r.person && t.snapshot.Clock.State != "running"
}

// refresh works out what an output shows now.
func (t *tick) refresh(r *run, held *borrow) {
	e := t.engine
	var err error
	for _, id := range held.step.reads {
		if t.isOffline(id) {
			err = fmt.Errorf("device %q is offline", id)
		}
	}
	var command *device.Command
	if err == nil {
		command, err = held.step.show.Command(func(program *rules.Program) (any, error) {
			return t.snapshot.Eval(program, r.rule.def.Alliance, t.roots)
		}, t.now.Sub(held.since))
	}
	switch {
	case err != nil:
	case held.step.def.Play != "":
		err = e.devices.BorrowOutput(held.ref, command)
	case !command.Equal(held.command):
		held.command, held.err = command, nil
		e.dirty[held.ref] = true
	default:
		err = held.err
	}
	if err == nil {
		return
	}
	held.err = err
	// A lamp that cannot be lit is no reason to leave the rest undone; a moving part is, see stuck.
	if !held.step.moving && !held.noted {
		held.noted = true
		e.note(LogStep, r.rule.def, fmt.Sprintf("%s shows nothing: %v", held.ref, err), t.snapshot)
	}
}

func top(stack []*borrow) *borrow {
	if len(stack) == 0 {
		return nil
	}
	return stack[len(stack)-1]
}

// giveBack ends one output of a run. The caller holds mu.
func (e *Engine) giveBack(r *run, held *borrow) {
	r.borrows = slices.DeleteFunc(r.borrows, func(other *borrow) bool { return other == held })
	e.borrows[held.ref] = slices.DeleteFunc(
		e.borrows[held.ref], func(other *borrow) bool { return other == held },
	)
	e.dirty[held.ref] = true
}

// end ends a run and gives back every output it has. The caller holds mu.
func (e *Engine) end(state *ruleState, kind, text string) {
	r := state.run
	state.run = nil
	for _, held := range slices.Clone(r.borrows) {
		e.giveBack(r, held)
	}
	if kind == LogFailed {
		state.failed, state.lastText = true, text
	}
	e.note(kind, r.rule.def, text, nil)
}

// flush tells the device manager what changed on the borrowed outputs, once per tick, so that a step that takes over
// an output from the one before it does not let through what normally drives it. Outputs are given back first: a part
// that waits for another to be still can then move.
func (e *Engine) flush(now time.Time) {
	for ref := range e.dirty {
		if len(e.borrows[ref]) == 0 {
			delete(e.borrows, ref)
			delete(e.dirty, ref)
			e.devices.ReturnOutput(ref)
		}
	}
	for ref := range e.dirty {
		held := top(e.borrows[ref])
		if held.command == nil {
			continue
		}
		held.err = e.devices.BorrowOutput(ref, held.command)
		held.shown = held.command
		if held.err != nil {
			e.devices.ReturnOutput(ref)
		}
	}
	clear(e.dirty)
}

// runChecks works out the field checks, while no match is running.
func (t *tick) runChecks() {
	e := t.engine
	if t.snapshot.Clock.State == "running" {
		return
	}
	checks := make([]CheckStatus, 0, len(e.program.checks))
	for _, compiled := range e.program.checks {
		def := compiled.def
		if def.Off {
			continue
		}
		status := CheckStatus{ID: def.ID, Name: def.Title(), OnlyWarn: def.OnlyWarn, Ignored: e.ignored[def.ID]}
		if compiled.that == nil {
			status.Problem = def.Title() + ": this check has a mistake to correct (Setup > Automation)"
			checks = append(checks, status)
			continue
		}
		value, known, err := t.eval(compiled.that, "")
		status.OK = known && rules.Truthy(value)
		if !status.OK {
			status.Problem = def.Say
			if status.Problem == "" {
				status.Problem = def.Title()
			}
			if !known {
				status.Problem = fmt.Sprintf("%s: %v", def.Title(), err)
			}
		}
		checks = append(checks, status)
	}
	e.checks = append(checks, e.lostChecks()...)
}
