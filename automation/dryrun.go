// The dry run: a whole match in a moment, on pretend copies of the field's devices, to see what every output does and
// when, without hardware, without robots and without touching the field. It runs the real bindings, lighting,
// automations and guards of the moving parts on a clock of its own.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/lighting"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/rules"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	dryTick       = 50 * time.Millisecond // As often as the arena evaluates outputs.
	dryBefore     = 8.0                   // Seconds before the match.
	dryAfter      = 25.0                  // Seconds after it.
	dryPosted     = 8.0                   // When the score is posted, after the end of the match.
	dryLoaded     = 12.0                  // When the next match is loaded, after the end of the match.
	dryPress      = 0.3                   // How long a pretend button is pressed, in seconds.
	dryEventLimit = 3000
	dryLength     = 3600.0 // The longest match it plays, in seconds.
)

// DryRun is what a dry run is made with.
type DryRun struct {
	Game      *gamedef.Game
	Params    map[string]float64
	Stations  []string
	Manifests map[string]*device.Manifest
	Names     map[string]string // By device id.
	Bindings  *device.BindingSet
	Lighting  *lighting.Config
	Config    *Config
	Sounds    []string
	Script    []ScriptItem
	// Resting are the digital inputs, as device/channel, that are on while nobody touches them.
	Resting map[string]bool
	// PressAll presses every button, breaks every beam and counts on every counter once during the match, except the
	// stops.
	PressAll bool
}

// ScriptItem is something that happens during a dry run, At seconds after the start of the match (negative for before
// it). Exactly one of the rest is given.
type ScriptItem struct {
	At     float64 `json:"at"`
	Input  string  `json:"input,omitempty"` // device/channel, which takes Value; with no Value it is pressed briefly.
	Value  any     `json:"value,omitempty"`
	Button string  `json:"button,omitempty"` // The id of an automation whose button a person presses.
	// Field is something about the field: stop, release, abort, reset (safe to enter), closed, or allow, which lets
	// moving parts move again.
	Field   string `json:"field,omitempty"`
	Offline string `json:"offline,omitempty"` // A device that loses its connection.
	Online  string `json:"online,omitempty"`  // A device that comes back.
}

// DryResult is what happened.
type DryResult struct {
	From     float64    `json:"from"`
	To       float64    `json:"to"`
	Phases   []DrySpan  `json:"phases"`
	Outputs  []DryTrack `json:"outputs"`
	Events   []DryEvent `json:"events"`
	Problems []string   `json:"problems"`
	// Scores is each alliance's score at the end.
	Scores map[string]float64 `json:"scores"`
	// Unused are the automations that never started.
	Unused []string `json:"unused"`
}

// DrySpan is a stretch of time.
type DrySpan struct {
	From    float64         `json:"from"`
	To      float64         `json:"to"`
	Name    string          `json:"name,omitempty"`
	Command *device.Command `json:"command,omitempty"`
	On      bool            `json:"on"`
}

// DryTrack is everything one output showed.
type DryTrack struct {
	Output string    `json:"output"`
	Name   string    `json:"name"`
	Type   string    `json:"type"`
	Moving bool      `json:"moving"`
	Spans  []DrySpan `json:"spans"`
}

// DryEvent is something that happened during a dry run.
type DryEvent struct {
	At   float64 `json:"at"`
	Kind string  `json:"kind"` // match, input, automation, sound, field, notice, score or problem.
	Name string  `json:"name,omitempty"`
	Text string  `json:"text"`
}

type dryRun struct {
	in       DryRun
	start    time.Time
	now      time.Time
	devices  *device.Manager
	virtual  *device.VirtualTransport
	sent     *bus.Subscription
	connect  map[string]*device.VirtualDevice
	engine   *Engine
	score    *scoring.State
	computed *scoring.Result
	result   *DryResult
	tracks   map[string]*DryTrack
	state    string
	clock    scoring.Clock
	events   []string
	stopped  bool
	reset    bool
	call     bool
	ended    float64 // When the match ended.
	aborted  bool
	lastLog  int64
	lastNote int64
	counters map[device.ChannelRef]float64
	words    Describer
}

// Run plays the match.
func (in DryRun) Run() (*DryResult, error) {
	if in.Game == nil {
		return nil, fmt.Errorf("there is no active game")
	}
	if duration := in.Game.Duration(); duration > dryLength || duration <= 0 {
		return nil, fmt.Errorf("the match of this game cannot be tried: it lasts %g seconds", duration)
	}
	d := &dryRun{
		in: in, start: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), connect: map[string]*device.VirtualDevice{},
		score: scoring.NewState(in.Game), tracks: map[string]*DryTrack{}, state: "idle",
		counters: map[device.ChannelRef]float64{},
		words:    Describer{Game: in.Game, Manifests: in.Manifests, DeviceNames: in.Names},
		result: &DryResult{
			From: -dryBefore, To: in.Game.Duration() + dryAfter, Phases: []DrySpan{}, Outputs: []DryTrack{},
			Events: []DryEvent{}, Problems: []string{}, Unused: []string{},
		},
	}
	d.now = d.at(-dryBefore - 5)
	if err := d.setUp(); err != nil {
		return nil, err
	}
	defer d.devices.Stop()
	d.play()
	return d.finish(), nil
}

func (d *dryRun) at(seconds float64) time.Time {
	return d.start.Add(time.Duration(seconds * float64(time.Second)))
}

// matchTime is the time since the start of the match, in seconds.
func (d *dryRun) matchTime() float64 {
	return math.Round(d.now.Sub(d.start).Seconds()*100) / 100
}

func (d *dryRun) add(kind, name, text string) {
	if len(d.result.Events) < dryEventLimit {
		d.result.Events = append(d.result.Events, DryEvent{At: d.matchTime(), Kind: kind, Name: name, Text: text})
	}
}

func (d *dryRun) problem(format string, args ...any) {
	d.result.Problems = append(d.result.Problems, fmt.Sprintf(format, args...))
}

func (d *dryRun) setUp() error {
	var err error
	now := func() time.Time { return d.now }
	events := bus.New(1)
	d.sent = events.Subscribe([]string{"device.output"}, 1000)
	d.devices, err = device.NewManager(device.Options{Scorer: d, Now: now, Bus: events})
	if err != nil {
		return err
	}
	d.virtual = device.NewVirtualTransport()
	if err = d.devices.AddTransport(d.virtual); err != nil {
		return err
	}
	if err = d.devices.Start(); err != nil {
		return err
	}
	d.devices.SetGame(d.in.Game, d.in.Stations)
	d.compute()
	for _, id := range sortedKeys(d.in.Manifests) {
		if d.in.Manifests[id] == nil {
			d.problem("device %q has never connected, so it is not in the dry run", id)
			continue
		}
		if id == device.PlcDeviceID {
			continue
		}
		if _, err = d.devices.AuthenticateLocal(device.VirtualTransportName, id); err != nil {
			return err
		}
		if err = d.devices.Approve(id); err != nil {
			return err
		}
		d.online(id)
	}
	d.useBindings()
	if d.in.Lighting != nil {
		light := lighting.NewEngine(lighting.Options{
			Devices: d.devices, Now: now, Fixed: d.in.Lighting,
			Field: func() lighting.FieldInfo { return lighting.FieldInfo{FieldStop: d.stopped} },
		})
		if err = light.Reload(d.in.Game); err != nil {
			return err
		}
	}
	d.engine = NewEngine(Options{
		Devices: d.devices, Now: now, Sounds: func() []string { return d.in.Sounds },
		Field:     func() FieldInfo { return FieldInfo{Stop: d.stopReason()} },
		PlaySound: func(sound string) { d.add("sound", "", sound) },
		Do:        func(action string, report func(error)) { report(d.do(action)) },
	})
	config := d.in.Config
	if config == nil {
		config = &Config{}
	}
	d.engine.use(config, configKey{game: d.in.Game, profile: d.devices.Profile()})
	for _, problem := range d.engine.program.problems {
		if !problem.Warning {
			d.problem("%s", problem)
		}
	}
	if d.in.PressAll {
		d.pressEverything()
	}
	sort.SliceStable(d.in.Script, func(i, j int) bool { return d.in.Script[i].At < d.in.Script[j].At })
	return nil
}

// useBindings puts the bindings in force, without those that have errors.
func (d *dryRun) useBindings() {
	if d.in.Bindings == nil {
		return
	}
	set := d.in.Bindings.Clone()
	bad := make(map[string]bool)
	for _, problem := range d.devices.ValidateBindings(set).Errors() {
		bad[problem.Binding] = true
		d.problem("binding %s", problem)
	}
	set.Inputs = slices.DeleteFunc(set.Inputs, func(input *device.InputBinding) bool { return bad[input.ID] })
	set.Outputs = slices.DeleteFunc(set.Outputs, func(output *device.OutputBinding) bool { return bad[output.ID] })
	if _, err := d.devices.SaveBindings(set); err != nil {
		d.problem("the bindings are not in the dry run: %v", err)
	}
}

func (d *dryRun) online(id string) {
	connected, err := d.virtual.Connect(d.in.Manifests[id])
	if err != nil {
		d.problem("device %q is not in the dry run: %v", id, err)
		return
	}
	d.connect[id] = connected
	for _, channel := range d.in.Manifests[id].Channels {
		if channel.Dir != device.DirIn {
			continue
		}
		var rest any = 0.0
		switch {
		case channel.Type == device.TypeDigital:
			rest = d.rest(device.ChannelRef{Device: id, Channel: channel.ID}, channel)
		case channel.Type == device.TypeText:
			continue
		case channel.Type == device.TypeCounter:
			rest = d.counters[device.ChannelRef{Device: id, Channel: channel.ID}]
		case channel.Min != nil:
			rest = *channel.Min
		}
		_ = connected.SetInput(channel.ID, rest)
	}
}

// rest is what a digital input reads while nobody touches it: a stop circuit is closed, a gate switch perhaps too.
func (d *dryRun) rest(ref device.ChannelRef, channel *device.Channel) float64 {
	if channel.Safety || d.in.Resting[ref.String()] {
		return 1
	}
	return 0
}

// pressEverything adds a press of every input to the script, spread over the match. Stops are left alone: pressing one
// would end the try-out, and there is a way to try that by itself.
func (d *dryRun) pressEverything() {
	stops := make(map[string]bool)
	if d.in.Bindings != nil {
		for _, input := range d.in.Bindings.Inputs {
			switch input.Action.Field {
			case device.ActionEStop, device.ActionAStop, device.ActionFieldStop, device.ActionAbortMatch:
				stops[input.Device+"/"+input.Channel] = true
			}
		}
	}
	var items []ScriptItem
	for _, id := range sortedKeys(d.in.Manifests) {
		if d.connect[id] == nil {
			continue
		}
		for _, channel := range d.in.Manifests[id].Channels {
			ref := id + "/" + channel.ID
			if channel.Dir != device.DirIn || channel.Safety || stops[ref] {
				continue
			}
			item := ScriptItem{Input: ref}
			switch channel.Type {
			case device.TypeAnalog, device.TypeEncoder:
				if channel.Max == nil {
					continue
				}
				item.Value = *channel.Max
			case device.TypeText:
				item.Value = "test"
			}
			items = append(items, item)
		}
	}
	spacing := d.in.Game.Duration() / float64(len(items)+1)
	for i := range items {
		items[i].At = math.Round(spacing*float64(i+1)*10) / 10
	}
	d.in.Script = append(d.in.Script, items...)
}

func (d *dryRun) stopReason() string {
	if d.stopped || d.devices.Stops().FieldStop {
		return "the field stop is pressed"
	}
	for station, stop := range d.devices.Stops().Stations {
		if stop.EStop {
			return "an emergency stop is pressed (" + station + ")"
		}
	}
	if d.devices.Faulted() {
		return "a stop button's device has a fault"
	}
	return ""
}

// play runs the clock from before the match until after it.
func (d *dryRun) play() {
	phases := d.in.Game.Match.Phases
	duration := d.in.Game.Duration()
	current, entered, posted, loaded := -1, 0.0, false, false
	beats, counted := 0, 0
	if countdown := d.in.Game.Match.Countdown; countdown.Enabled {
		beats = countdown.Beats
	}
	fired := make(map[*gamedef.Cue]bool)
	announced, script := false, 0
	event := func(name string) {
		d.events = append(d.events, name)
		if !strings.HasPrefix(name, "countdown.beat") {
			text := d.words.Event(name)
			d.add("match", "", strings.ToUpper(text[:1])+text[1:])
		}
	}
	for tick := 0; ; tick++ {
		at := d.matchTime()
		if at > d.result.To {
			return
		}
		if at >= -dryBefore && !announced {
			announced = true
			event(EventMatchLoaded)
		}

		// The match.
		switch d.state {
		case "idle", "countdown":
			if loaded {
				break
			}
			if beats > 0 && at >= -float64(beats) && at < 0 {
				if d.state == "idle" {
					d.state = "countdown"
					event(device.EventCountdownStart)
				}
				if beat := int(at) + beats; beat >= counted {
					counted++
					event(device.EventCountdownBeat)
				}
			}
			if at >= 0 && !d.aborted {
				if reason := d.stopReason(); reason != "" {
					d.problem("the match did not start: %s", reason)
					d.aborted, d.state, d.ended = true, "post", at
					break
				}
				if d.state == "countdown" {
					event(device.EventCountdownGo)
				}
				d.state, d.reset, d.call = "running", false, false
				event(device.EventMatchStart)
				current, entered = 0, 0
				event("phase." + phases[0].ID + ".start")
			}
		case "running":
			if d.stopped {
				d.abort()
				event(device.EventMatchAbort)
				d.result.Phases = append(d.result.Phases, DrySpan{From: entered, To: at, Name: name(phases[current])})
				break
			}
			for at-entered >= phases[current].Duration {
				d.fireCues(phases[current], phases[current].Duration, fired, event)
				event("phase." + phases[current].ID + ".end")
				end := entered + phases[current].Duration
				d.result.Phases = append(
					d.result.Phases, DrySpan{From: entered, To: end, Name: name(phases[current])},
				)
				entered = end
				current++
				if current >= len(phases) {
					d.state, d.ended = "post", at
					event(device.EventMatchEnd)
					break
				}
				event("phase." + phases[current].ID + ".start")
			}
		case "post":
			if at-d.ended >= dryPosted && !posted {
				posted = true
				event(device.EventScorePosted)
			}
			if at-d.ended >= dryLoaded {
				d.load(event)
				loaded = true
			}
		}
		d.clock = scoring.Clock{State: d.state, MatchRemaining: duration}
		if d.state == "running" {
			d.fireCues(phases[current], at-entered, fired, event)
			d.clock = scoring.ClockAt(d.in.Game, phases[current].ID, at-entered)
		} else if d.state == "post" {
			d.clock.MatchTime, d.clock.MatchRemaining = d.ended, 0
		}

		// What people and sensors do.
		for script < len(d.in.Script) && d.in.Script[script].At <= at {
			if at >= -dryBefore {
				d.happen(d.in.Script[script], &script)
			}
			script++
		}
		if tick%4 == 0 {
			for _, id := range sortedKeys(d.connect) {
				if d.connect[id].Connected() {
					_ = d.connect[id].Heartbeat()
				}
			}
		}
		d.tick()
		d.now = d.now.Add(dryTick)
	}
}

func name(phase *gamedef.Phase) string {
	if phase.Name != "" {
		return phase.Name
	}
	return phase.ID
}

func (d *dryRun) fireCues(phase *gamedef.Phase, elapsed float64, fired map[*gamedef.Cue]bool, event func(string)) {
	for _, cue := range phase.Cues {
		if fired[cue] || elapsed < cue.Offset(phase.Duration) {
			continue
		}
		fired[cue] = true
		if cue.Sound != "" {
			d.add("sound", "", cue.Sound+" (the game's own)")
		}
		if cue.ID != "" {
			event("cue." + cue.ID)
		}
	}
}

func (d *dryRun) abort() {
	d.state, d.ended, d.aborted = "post", d.matchTime(), true
	d.devices.StopMotion("the match was aborted")
}

func (d *dryRun) load(event func(string)) {
	d.state, d.reset, d.call = "idle", false, false
	d.score = scoring.NewState(d.in.Game)
	d.result.Scores = d.scores()
	d.compute()
	event(EventMatchLoaded)
}

// happen does one item of the script. A press lasts a moment: its release is put into the script where it belongs.
func (d *dryRun) happen(item ScriptItem, position *int) {
	switch {
	case item.Input != "":
		ref, err := ParseRef(item.Input)
		connected := d.connect[ref.Device]
		channel := d.in.Manifests[ref.Device].Channel(ref.Channel)
		if err != nil || connected == nil || channel == nil || channel.Dir != device.DirIn {
			d.problem("there is no input %s to try", item.Input)
			return
		}
		value := item.Value
		if value == nil {
			switch channel.Type {
			case device.TypeCounter:
				d.counters[ref]++
				value = d.counters[ref]
			case device.TypeDigital:
				rest := d.rest(ref, channel)
				value = 1 - rest
				release := ScriptItem{At: item.At + dryPress, Input: item.Input, Value: rest}
				index := *position + 1
				for index < len(d.in.Script) && d.in.Script[index].At <= release.At {
					index++
				}
				d.in.Script = slices.Insert(d.in.Script, index, release)
			default:
				d.problem("%s needs a value to try", item.Input)
				return
			}
		}
		if err = connected.SetInput(ref.Channel, value); err != nil {
			d.problem("%s: %v", item.Input, err)
			return
		}
		d.add("input", d.words.Channel(item.Input), fmt.Sprintf("%v", value))
	case item.Button != "":
		if err := d.engine.Run(item.Button, "a person"); err != nil {
			d.add("problem", item.Button, err.Error())
		}
	case item.Offline != "":
		if connected := d.connect[item.Offline]; connected != nil {
			connected.Disconnect()
			d.add("input", item.Offline, "loses its connection")
		}
	case item.Online != "":
		if connected := d.connect[item.Online]; connected != nil && !connected.Connected() {
			d.online(item.Online)
			d.add("input", item.Online, "is back")
		}
	case item.Field == "stop":
		d.stopped = true
		d.add("field", "", "The field stop is pressed")
	case item.Field == "release":
		d.stopped = false
		d.add("field", "", "The field stop is released")
		_ = d.devices.ClearAllFaults()
	case item.Field == "allow":
		d.devices.SetMotionStop(d.stopReason())
		if err := d.devices.AllowMotion(); err != nil {
			d.add("problem", "", "Moving parts are not allowed yet: "+err.Error())
		} else {
			d.add("field", "", "A person allows the moving parts again")
		}
	case item.Field == "abort":
		if d.state == "running" {
			d.abort()
			d.events = append(d.events, device.EventMatchAbort)
			d.add("match", "", "The match is aborted")
		}
	case item.Field == "reset":
		d.reset, d.call = true, false
		d.add("field", "", "The field is marked safe to enter")
	case item.Field == "closed":
		d.reset, d.call = false, false
	}
}

// do is the pretend field carrying out a field action of an automation or a binding.
func (d *dryRun) do(action string) error {
	between := d.state == "idle" || d.state == "post"
	switch action {
	case DoFieldReset, DoVolunteers:
		if !between {
			return fmt.Errorf("not while a match is in progress")
		}
		d.reset, d.call = action == DoFieldReset, action == DoVolunteers
	case DoFieldClosed:
		d.reset, d.call = false, false
	case DoAbortMatch:
		if d.state != "running" {
			return fmt.Errorf("no match is in progress")
		}
		d.abort()
		d.events = append(d.events, device.EventMatchAbort)
	case DoStopMoving:
		d.devices.StopMotion("an automation stopped them")
	case DoNextMatch:
		if d.state == "post" {
			return fmt.Errorf("the match on the field has not been committed; commit it, or discard it on Match Play")
		}
	default:
		d.add("field", "", "A device asks for "+action+"; the dry run leaves that out")
		return nil
	}
	words := FieldActionWords(action)
	d.add("field", "", strings.ToUpper(words[:1])+words[1:])
	return nil
}

func (d *dryRun) tick() {
	info := device.MatchInfo{}
	if d.state == "running" {
		info = device.MatchInfo{Running: true, Scoring: true, Phase: d.clock.Phase}
	}
	d.devices.SetMatch(info)
	d.devices.Tick(d.now)
	d.devices.SetMotionStop(d.stopReason())
	for _, action := range d.devices.TakeFieldActions() {
		d.devices.ReportFieldAction(action, d.do(action.Action))
	}
	stations := make(map[string]device.StationState)
	for i, id := range d.in.Stations {
		stop := d.devices.Stops().Stations[id]
		stations[id] = device.StationState{Team: i + 1, Connected: true, Ready: true, EStop: stop.EStop, AStop: stop.AStop}
	}
	events := d.events
	d.events = nil
	_, _ = d.computed.Live(d.clock)
	clock := d.clock
	d.devices.UpdateOutputs(&device.Snapshot{
		Time: d.now, Game: d.in.Game, Clock: clock, Scores: d.scores(), Stations: stations, FieldReset: d.reset,
		Volunteers: d.call, Events: events, StartGatePressed: true,
		Eval: func(program *rules.Program, own string, extra map[string]any) (any, error) {
			return d.computed.Eval(program, own, clock, extra)
		},
	})
	d.record()
}

func (d *dryRun) scores() map[string]float64 {
	scores := make(map[string]float64)
	for id, alliance := range d.computed.Alliances {
		scores[id] = alliance.Score
	}
	return scores
}

func (d *dryRun) compute() {
	computed, err := scoring.Compute(d.in.Game, d.score, scoring.Options{Params: d.in.Params})
	if err != nil {
		log.Printf("Dry run: %v", err)
		return
	}
	d.computed = computed
	_, _ = d.computed.Live(d.clock)
}

// ApplyScoreChange makes the dry run the scorer of its devices.
func (d *dryRun) ApplyScoreChange(change scoring.Change) (scoring.Change, error) {
	if d.state != "running" {
		return change, fmt.Errorf("no match is running")
	}
	change.Phase = d.clock.Phase
	if err := d.score.Apply(d.in.Game, &change); err != nil {
		return change, err
	}
	before := d.scores()
	d.compute()
	after := d.scores()
	text := change.Element
	for _, id := range d.in.Game.AllianceIDs() {
		if before[id] != after[id] {
			text += fmt.Sprintf(", %s %+g points", id, after[id]-before[id])
		}
	}
	d.add("score", change.Element, text)
	return change, nil
}

// record notes what the outputs show, and what the engine said, since the last tick.
func (d *dryRun) record() {
	at := d.matchTime()
	for heard := true; heard; {
		select {
		case event := <-d.sent.C:
			// Sounds are heard, not shown.
			sent := event.Data.(map[string]any)
			if command := sent["command"].(*device.Command); command != nil && command.Play != "" {
				d.add("sound", d.words.Channel(fmt.Sprintf("%s/%s", sent["id"], sent["channel"])), command.Play)
			}
		default:
			heard = false
		}
	}
	for _, info := range d.devices.Devices() {
		for _, channel := range d.in.Manifests[info.ID].Channels {
			if channel.Dir != device.DirOut {
				continue
			}
			output := info.ID + "/" + channel.ID
			track := d.tracks[output]
			if track == nil {
				track = &DryTrack{Output: output, Name: d.words.Channel(output), Type: channel.Type, Spans: []DrySpan{}}
				d.tracks[output] = track
			}
			if channel.Type == device.TypeSound {
				continue
			}
			command := info.Outputs[channel.ID]
			last := len(track.Spans) - 1
			if last >= 0 && track.Spans[last].Command.Equal(command) {
				track.Spans[last].To = at
				continue
			}
			if last >= 0 {
				track.Spans[last].To = at
			}
			track.Spans = append(track.Spans, DrySpan{From: at, To: at, Command: command, On: shows(command)})
		}
	}
	entries := d.engine.Log(logLimit)
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if entry.Seq <= d.lastLog {
			continue
		}
		d.lastLog = entry.Seq
		if entry.Kind == LogStarted {
			d.add("automation", entry.Name, "starts: "+entry.Text)
		} else if entry.Kind != LogDone {
			d.add("automation", entry.Name, entry.Text)
		}
	}
	for _, notice := range d.engine.Status().Notices {
		if notice.Seq > d.lastNote {
			d.lastNote = notice.Seq
			d.add("notice", "", notice.Text)
		}
	}
}

// shows reports whether a command makes an output show or do something.
func shows(command *device.Command) bool {
	if command == nil {
		return false
	}
	if command.Text != nil {
		return *command.Text != ""
	}
	if command.P != "" || len(command.Seg) > 0 {
		if command.P != device.PatternOff && command.P != "" {
			return true
		}
		for _, segment := range command.Seg {
			if segment.P != device.PatternOff {
				return true
			}
		}
		return false
	}
	return command.V != nil && *command.V != 0
}

func (d *dryRun) finish() *DryResult {
	sort.SliceStable(d.result.Events, func(i, j int) bool { return d.result.Events[i].At < d.result.Events[j].At })
	for _, part := range d.devices.MovingParts() {
		if track := d.tracks[part.Device+"/"+part.Channel]; track != nil {
			track.Moving = true
		}
	}
	for _, output := range sortedKeys(d.tracks) {
		d.result.Outputs = append(d.result.Outputs, *d.tracks[output])
	}
	if d.result.Scores == nil {
		d.result.Scores = d.scores()
	}
	for _, status := range d.engine.Status().Automations {
		if !status.Broken && !status.Off && status.Count == 0 {
			d.result.Unused = append(d.result.Unused, status.Name)
		}
	}
	if d.engine.broken != "" {
		d.problem("%s", d.engine.broken)
	}
	return d.result
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// DryRunOf collects a dry run of the profile in force from the live device manager, which it only reads.
func DryRunOf(
	devices *device.Manager, light *lighting.Engine, game *gamedef.Game, stations []string, config *Config,
) (DryRun, error) {
	run := DryRun{
		Game: game, Stations: stations, Manifests: map[string]*device.Manifest{}, Names: map[string]string{},
		Bindings: devices.Bindings().Set, Config: config, Resting: map[string]bool{},
	}
	for _, info := range devices.Devices() {
		if info.State != model.DeviceApproved || info.BuiltIn {
			continue
		}
		run.Manifests[info.ID], run.Names[info.ID] = info.Manifest, info.Name
		if info.Manifest == nil {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			// The field is taken to be at rest now. A device that is not connected is taken to have everything off.
			ref := device.ChannelRef{Device: info.ID, Channel: channel.ID}
			if value, _, ok := devices.InputLevel(ref); ok && value == 1 && channel.Type == device.TypeDigital {
				run.Resting[ref.String()] = true
			}
		}
	}
	if light != nil && game != nil {
		config, _, err := light.Load(game, devices.Profile())
		if err != nil {
			return run, err
		}
		run.Lighting = config
	}
	return run, nil
}
