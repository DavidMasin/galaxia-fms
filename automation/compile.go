// Checking a configuration against the game and the devices, and compiling it.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/rules"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	maxSteps   = 60
	maxRepeat  = 100
	maxSeconds = 3600
)

var (
	idPattern    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	eventPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)
	soundPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// The inputs an expression reads: inputs["gate-1"].closed, or inputs.gate.closed.
	inputsPattern = regexp.MustCompile(
		`\binputs\s*(?:\?\.)?(?:\[\s*["']([^"']*)["']\s*\]|\.\s*(\w+))(?:\s*\??\.\s*(\w+)|\[\s*["']([^"']*)["']\s*\])?`,
	)
)

// Problem is something wrong with an automation, a moving part or a check. An error keeps it from working; a warning
// does not.
type Problem struct {
	Kind    string `json:"kind"` // "automation", "part" or "check".
	ID      string `json:"id"`
	Step    int    `json:"step,omitempty"` // From 1; 0 is not about a step.
	Message string `json:"message"`
	Warning bool   `json:"warning,omitempty"`
}

func (problem Problem) String() string {
	if problem.Step > 0 {
		return fmt.Sprintf("%s, step %d: %s", problem.ID, problem.Step, problem.Message)
	}
	return fmt.Sprintf("%s: %s", problem.ID, problem.Message)
}

// Problems is a list of problems.
type Problems []Problem

// Err returns nil if there are no errors among the problems, and otherwise one error listing them.
func (problems Problems) Err() error {
	var messages []string
	for _, problem := range problems {
		if !problem.Warning {
			messages = append(messages, problem.String())
		}
	}
	if len(messages) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(messages, "; "))
}

// Of returns the problems of one automation, part or check.
func (problems Problems) Of(kind, id string) Problems {
	var own Problems
	for _, problem := range problems {
		if problem.Kind == kind && problem.ID == id {
			own = append(own, problem)
		}
	}
	return own
}

// Environment is what a configuration is checked against.
type Environment struct {
	Game      *gamedef.Game
	Stations  []string
	Manifests map[string]*device.Manifest // As device.Environment has them.
	Sounds    []string                    // What the audience display can play; nil if not known.
}

// Validate checks a configuration and returns everything wrong with it.
func Validate(config *Config, env Environment) Problems {
	return compile(config, env).problems
}

// expression is a compiled condition or value, with the devices it reads.
type expression struct {
	program *rules.Program
	devices []string
}

type trigger struct {
	def     *Trigger
	event   string
	ref     device.ChannelRef
	hasRef  bool
	edges   bool        // The input is followed by its edges, not by its level.
	numeric bool        // Changes compares numbers when it can.
	expr    *expression // Becomes or Changes.
	hold    time.Duration
}

type step struct {
	def    *Step
	ref    device.ChannelRef
	show   *device.Show
	reads  []string // Devices what it shows reads.
	moving bool     // The output moves something: when it is refused, the automation ends.
	until  *expression
	length time.Duration
}

type rule struct {
	def     *Automation
	trigger trigger
	when    *expression // If.
	while   *expression
	steps   []*step
	groups  [][]*step // Steps done at the same time, in order.
}

type check struct {
	def  *Check
	that *expression // nil if the check has a mistake: then it fails, rather than being forgotten.
}

// program is a configuration ready to run: only what has no errors, and what was wrong with the rest.
type program struct {
	config   *Config
	game     *gamedef.Game
	rules    []*rule
	byID     map[string]*rule
	checks   []*check
	parts    []device.MovingPart
	watch    []device.ChannelRef
	problems Problems
}

type compiler struct {
	env    Environment
	prog   *program
	kind   string
	id     string
	step   int
	moving map[device.ChannelRef]time.Duration // The longest each moving part may move.
	failed bool
}

func compile(config *Config, env Environment) *program {
	c := &compiler{
		env: env, moving: make(map[device.ChannelRef]time.Duration),
		prog: &program{config: config, game: env.Game, byID: make(map[string]*rule), problems: Problems{}},
	}
	for id, manifest := range env.Manifests {
		if manifest == nil {
			continue
		}
		for _, channel := range manifest.Channels {
			if channel.Moving {
				c.moving[device.ChannelRef{Device: id, Channel: channel.ID}] = longest(
					time.Duration(channel.MaxOnMs) * time.Millisecond,
				)
			}
		}
	}
	c.parts(config.MovingParts)
	if env.Game == nil {
		return c.prog
	}
	ids := make(map[string]bool)
	for _, def := range config.Automations {
		c.begin("automation", def.ID)
		c.checkID(ids, def.ID)
		if compiled := c.rule(def); !c.failed {
			c.prog.rules = append(c.prog.rules, compiled)
			c.prog.byID[def.ID] = compiled
			if compiled.trigger.edges && !slices.Contains(c.prog.watch, compiled.trigger.ref) {
				c.prog.watch = append(c.prog.watch, compiled.trigger.ref)
			}
		}
	}
	ids = make(map[string]bool)
	for _, def := range config.Checks {
		c.begin("check", def.ID)
		c.checkID(ids, def.ID)
		if def.That == "" {
			c.fail("it does not say what must be true")
			c.prog.checks = append(c.prog.checks, &check{def: def})
			continue
		}
		that := c.expression("that", def.That, false)
		if c.failed {
			that = nil
		}
		c.prog.checks = append(c.prog.checks, &check{def: def, that: that})
	}
	return c.prog
}

func (c *compiler) begin(kind, id string) {
	c.kind, c.id, c.step, c.failed = kind, id, 0, false
}

func (c *compiler) fail(format string, args ...any) {
	c.failed = true
	c.add(false, format, args...)
}

func (c *compiler) warn(format string, args ...any) {
	c.add(true, format, args...)
}

func (c *compiler) add(warning bool, format string, args ...any) {
	c.prog.problems = append(c.prog.problems, Problem{
		Kind: c.kind, ID: c.id, Step: c.step, Message: fmt.Sprintf(format, args...), Warning: warning,
	})
}

func (c *compiler) checkID(ids map[string]bool, id string) {
	if !idPattern.MatchString(id) {
		c.fail("the id must be 1 to 64 letters, digits, dots, dashes and underscores")
	} else if ids[id] {
		c.fail("the id is used twice")
	}
	ids[id] = true
}

func (c *compiler) seconds(what string, value float64) time.Duration {
	if value < 0 || value > maxSeconds || value != value {
		c.fail("%s must be from 0 to %d seconds", what, maxSeconds)
		return 0
	}
	return time.Duration(value * float64(time.Second))
}

// channel finds a channel, warning if its device has not been seen and failing if the device has no such channel.
func (c *compiler) channel(text, dir string) (device.ChannelRef, *device.Channel) {
	ref, err := ParseRef(text)
	if err != nil {
		c.fail("%v", err)
		return ref, nil
	}
	manifest, known := c.env.Manifests[ref.Device]
	if manifest == nil {
		if known {
			c.warn("device %q has not said which channels it has yet", ref.Device)
		} else {
			c.warn("there is no device %q; it works once one connects and is approved", ref.Device)
		}
		return ref, nil
	}
	channel := manifest.Channel(ref.Channel)
	if channel == nil {
		c.fail("device %q has no channel %q", ref.Device, ref.Channel)
		return ref, nil
	}
	if channel.Dir != dir {
		what := map[string]string{device.DirIn: "an input", device.DirOut: "an output"}[dir]
		c.fail("%s is not %s", ref, what)
		return ref, nil
	}
	return ref, channel
}

func (c *compiler) expression(what, src string, perAlliance bool) *expression {
	if src == "" {
		return nil
	}
	roots := device.OutputRoots(c.env.Game, c.env.Stations, perAlliance)
	roots["stopped"] = rules.BoolShape // Whether any emergency stop or field stop is pressed.
	compiled, err := rules.Compile(src, roots, rules.Options{})
	if err != nil {
		c.fail("%s %q: %v", what, src, err)
		return nil
	}
	return &expression{program: compiled, devices: c.reads(src)}
}

// reads returns the devices whose inputs an expression reads, and warns about those that are not there.
func (c *compiler) reads(src string) []string {
	var devices []string
	for _, match := range inputsPattern.FindAllStringSubmatch(src, -1) {
		id, channelID := match[1]+match[2], match[3]+match[4]
		if !slices.Contains(devices, id) {
			devices = append(devices, id)
		}
		if manifest := c.env.Manifests[id]; manifest == nil {
			c.warn("there is no device %q, whose input is read; until there is, this counts as not true", id)
		} else if channel := manifest.Channel(channelID); channelID != "" &&
			(channel == nil || channel.Dir != device.DirIn) {
			c.fail("device %q has no input %q", id, channelID)
		}
	}
	return devices
}

func (c *compiler) parts(defs []*MovingPart) {
	seen := make(map[device.ChannelRef]bool)
	for _, def := range defs {
		c.begin("part", def.Output)
		ref, channel := c.channel(def.Output, device.DirOut)
		if channel != nil && channel.Type != device.TypeDigital && channel.Type != device.TypeRelay &&
			channel.Type != device.TypePWM {
			c.fail("a %s output moves nothing", channel.Type)
		}
		if seen[ref] {
			c.fail("it is listed twice")
		}
		seen[ref] = true
		if def.During != "" && def.During != device.MoveDuringMatch && def.During != device.MoveAnyTime {
			c.fail("during must be match or any, not %q", def.During)
		}
		if def.OnStop != "" && def.OnStop != device.OnStopOff && def.OnStop != device.OnStopHold {
			c.fail("on_stop must be off or hold, not %q", def.OnStop)
		}
		if def.OnStop == device.OnStopHold && channel != nil && channel.Type != device.TypePWM {
			c.fail("only a pwm output, such as a servo, can be held when everything is stopped")
		}
		part := device.MovingPart{
			ChannelRef: ref, Name: def.Name, During: def.During, OnStop: def.OnStop,
			MaxOn: c.seconds("max_on", def.MaxOn), MinOff: c.seconds("min_off", def.MinOff),
		}
		if part.MaxOn > device.MotionMaxOnLimit {
			c.fail("max_on can be at most %g seconds", device.MotionMaxOnLimit.Seconds())
		}
		for _, other := range def.NeverWith {
			otherRef, err := ParseRef(other)
			if err != nil || otherRef == ref {
				c.fail("never_with: %q is not another output", other)
				continue
			}
			part.NeverOne = append(part.NeverOne, otherRef)
		}
		if channel != nil && !channel.Moving {
			c.warn("its device does not say that it turns this off by itself when it loses the FMS, so it moves only " +
				"while a person holds its button")
		}
		if def.OnStop == device.OnStopHold && channel != nil && channel.Moving && channel.Offline != device.OfflineKeep {
			c.warn("its device turns this off when it loses the FMS, as for a motor, but at a stop it would go on. Choose " +
				"\"hold\" only for a servo")
		}
		// A part with a mistake in it is guarded all the same, with what can be made of it.
		if ref.Device != "" {
			if part.MaxOn > device.MotionMaxOnLimit {
				part.MaxOn = device.DefaultMotionMaxOn
			}
			c.moving[ref] = longest(part.MaxOn)
			c.prog.parts = append(c.prog.parts, part)
		}
	}
}

func (c *compiler) rule(def *Automation) *rule {
	compiled := &rule{def: def}
	if def.Alliance != "" && c.env.Game.Alliance(def.Alliance) == nil {
		c.fail("%q is not an alliance of game %q", def.Alliance, c.env.Game.ID)
	}
	for _, phase := range def.Phases {
		if c.env.Game.Phase(phase) == nil {
			c.fail("game %q has no phase %q", c.env.Game.ID, phase)
		}
	}
	if def.Again != "" && def.Again != AgainRestart && def.Again != AgainIgnore {
		c.fail("again must be restart or ignore, not %q", def.Again)
	}
	if def.Repeat < 0 || def.Repeat > maxRepeat {
		c.fail("repeat must be from 1 to %d", maxRepeat)
	}
	c.seconds("cooldown", def.Cooldown)
	perAlliance := def.Alliance != ""
	compiled.trigger = c.trigger(&def.When, perAlliance)
	compiled.when = c.expression("if", def.If, perAlliance)
	compiled.while = c.expression("while", def.While, perAlliance)
	if len(def.Steps) == 0 {
		c.fail("it has no steps")
	}
	if len(def.Steps) > maxSteps {
		c.fail("it has more than %d steps", maxSteps)
	}
	for i := range def.Steps {
		c.step = i + 1
		compiledStep := c.compileStep(def, i)
		compiled.steps = append(compiled.steps, compiledStep)
		if def.Steps[i].Together && i > 0 {
			last := len(compiled.groups) - 1
			for _, other := range compiled.groups[last] {
				if compiledStep.show != nil && other.show != nil && other.ref == compiledStep.ref {
					c.fail("%s is used by another step at the same time", compiledStep.ref)
				}
			}
			compiled.groups[last] = append(compiled.groups[last], compiledStep)
		} else {
			compiled.groups = append(compiled.groups, []*step{compiledStep})
		}
	}
	c.step = 0
	return compiled
}

func (c *compiler) trigger(def *Trigger, perAlliance bool) trigger {
	compiled := trigger{def: def, hold: c.seconds("for", def.For)}
	kinds := 0
	for _, given := range []bool{
		def.Event != "", def.Input != "", def.Becomes != "", def.Changes != "", def.Hand,
	} {
		if given {
			kinds++
		}
	}
	if kinds != 1 {
		c.fail("when needs one of event, input, becomes, changes and hand")
		return compiled
	}
	if def.For > 0 && (def.Event != "" || def.Changes != "" || def.Hand) {
		c.fail("for applies to an input or to becomes")
	}
	if def.Person && (def.Input == "" || (def.Is != IsPressed && def.Is != IsReleased)) {
		c.fail("person applies to an input that is pressed or released")
	}
	if def.Input == "" && (def.Is != "" || def.Than != nil || def.Margin != 0 || def.Text != "") {
		c.fail("is, than, margin and text apply to an input")
	}
	switch {
	case def.Event != "":
		compiled.event = def.Event
		switch def.Event {
		case EventMatchLoaded, EventFieldReset, EventVolunteers, EventFieldClosed, EventStopPressed,
			EventStopReleased:
		default:
			if err := device.CheckEvent(c.env.Game, def.Event); err != nil {
				c.fail("%v", err)
			}
		}
	case def.Becomes != "":
		compiled.expr = c.expression("becomes", def.Becomes, perAlliance)
	case def.Changes != "":
		compiled.expr = c.expression("changes", def.Changes, perAlliance)
		if def.To != "" && def.To != ChangesUp && def.To != ChangesDown && def.To != ChangesAny {
			c.fail("to must be up, down or any, not %q", def.To)
		}
	case def.Input != "":
		c.inputTrigger(def, &compiled)
	}
	return compiled
}

func (c *compiler) inputTrigger(def *Trigger, compiled *trigger) {
	ref, channel := c.channel(def.Input, device.DirIn)
	compiled.ref, compiled.hasRef = ref, true
	types := []string{}
	switch def.Is {
	case IsPressed, IsReleased:
		types = []string{device.TypeDigital}
		compiled.edges = compiled.hold == 0
	case IsCounted:
		types = []string{device.TypeCounter}
		compiled.edges = true
	case IsRead:
		types = []string{device.TypeText}
		compiled.edges = true
	case IsAbove, IsBelow:
		types = []string{device.TypeAnalog, device.TypeEncoder, device.TypeCounter}
		if def.Than == nil {
			c.fail("is %s needs than, the number to compare with", def.Is)
		}
	default:
		c.fail("is must be pressed, released, counted, read, above or below, not %q", def.Is)
		return
	}
	if compiled.hold > 0 && compiled.edges {
		c.fail("for does not apply to %s", def.Is)
	}
	if def.Margin < 0 {
		c.fail("margin cannot be negative")
	}
	if channel != nil && !slices.Contains(types, channel.Type) {
		c.fail("%s is a %s input, which cannot be %s", ref, channel.Type, def.Is)
	}
}

func (c *compiler) compileStep(rule *Automation, index int) *step {
	def := &rule.Steps[index]
	compiled := &step{def: def, length: c.seconds("for", def.For)}
	perAlliance := rule.Alliance != ""
	kinds := 0
	for _, given := range []bool{
		def.Output != "", def.Sound != "", def.Field != "", def.Say != "", def.Wait,
	} {
		if given {
			kinds++
		}
	}
	if kinds != 1 {
		c.fail("a step is one of output, sound, field, say and wait")
		return compiled
	}
	if def.Output == "" && (def.Level != "" || def.Look != nil || def.Text != "" || def.Play != "" || def.Stay) {
		c.fail("level, look, text, play and stay apply to an output")
	}
	if def.Together && index == 0 {
		c.fail("the first step has none before it to go together with")
	}
	if def.Late != "" && def.Late != LateStop && def.Late != LateGoOn {
		c.fail("late must be stop or go_on, not %q", def.Late)
	}
	compiled.until = c.expression("until", def.Until, perAlliance)
	timed := def.Wait || def.Output != ""
	if !timed && (def.For != 0 || def.Until != "") {
		c.fail("for and until apply to an output or a wait")
	}
	if timed && def.Until != "" && def.For == 0 {
		c.fail("until needs for: the longest it may take")
	}
	if def.Late != "" && def.Until == "" {
		c.fail("late applies to until")
	}
	if def.Wait && def.For == 0 {
		c.fail("a wait needs for, how many seconds")
	}
	switch {
	case def.Sound != "":
		if !soundPattern.MatchString(def.Sound) {
			c.fail("%q is not the name of a sound", def.Sound)
		} else if c.env.Sounds != nil && !slices.Contains(c.env.Sounds, def.Sound) {
			c.fail("there is no sound %q (static/audio)", def.Sound)
		}
	case def.Field != "":
		if !slices.Contains(FieldActions, def.Field) {
			c.fail(
				"an automation cannot do %q; it can do %s. Starting a match and committing a score stay with a person",
				def.Field, strings.Join(FieldActions, ", "),
			)
		}
	case def.Output != "":
		c.outputStep(rule, index, compiled)
	}
	return compiled
}

func (c *compiler) outputStep(rule *Automation, index int, compiled *step) {
	def := compiled.def
	ref, channel := c.channel(def.Output, device.DirOut)
	maxOn, moving := c.moving[ref]
	compiled.ref, compiled.moving = ref, moving
	channelType := ""
	if channel != nil {
		channelType = channel.Type
	}
	if ref.Device == device.PlcDeviceID {
		c.fail("the PLC's outputs are driven by the arena")
	}
	show, problems := device.CompileShow(
		channelType, device.ShowSpec{Level: def.Level, Look: def.Look, Text: def.Text, Play: def.Play}, c.env.Game,
		c.env.Stations, rule.Alliance,
	)
	for _, problem := range problems {
		c.fail("%s", problem)
	}
	compiled.show = show
	if show != nil {
		for _, source := range show.Sources() {
			compiled.reads = append(compiled.reads, c.reads(source)...)
		}
	}
	sound := channelType == device.TypeSound || def.Play != ""
	switch {
	case sound && (def.For != 0 || def.Until != "" || def.Stay):
		c.fail("a sound plays once: for, until and stay do not apply")
	case sound:
	case def.Stay && (def.For != 0 || def.Until != ""):
		c.fail("stay lasts until the automation ends: for and until do not apply")
	case def.Stay && compiled.moving:
		c.fail("a moving part needs for: how long it moves at most")
	case def.Stay:
		last := true
		for _, later := range rule.Steps[index+1:] {
			last = last && later.Together && later.For == 0
		}
		if last && rule.While == "" {
			c.fail("stay needs a while, or steps after it: the automation would end at once")
		}
	case def.For == 0:
		c.fail("an output needs for (how many seconds), or stay")
	case moving && compiled.length > maxOn && def.Level != "0":
		c.warn("this part may move for %g seconds at most (Moving parts), and stops then", maxOn.Seconds())
	}
}

// longest is how long a part may move, given what was chosen.
func longest(chosen time.Duration) time.Duration {
	if chosen <= 0 {
		return device.DefaultMotionMaxOn
	}
	return chosen
}
