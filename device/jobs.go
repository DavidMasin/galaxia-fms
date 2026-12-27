// Jobs: what a channel of a device can be used for, in the words of a person setting up a field. A job asks a few
// questions and turns the answers into ordinary bindings (binding.go), so that nobody has to write one; the Bindings
// page shows and edits what comes out. Which jobs there are to choose from follows from the kind of channel and from
// the active game. The one job that is not a binding, lights, puts the channel on the Lighting page.

package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Jobs that are not field actions; those have the id of their action.
const (
	JobCount      = "count"
	JobMark       = "mark"
	JobFollow     = "follow"
	JobToggle     = "toggle"
	JobChoose     = "choose"
	JobTimer      = "timer"
	JobMeasure    = "measure"
	JobReadOption = "read_option"
	JobLights     = "lights"
	JobLamp       = "lamp"
	JobPulse      = "pulse"
	JobClock      = "clock"
	JobScore      = "score"
	JobTeam       = "team"
	JobSound      = "sound"
	// JobCustom stands for bindings no job makes: they were written on the Bindings page.
	JobCustom = "custom"
)

// Groups the jobs are shown in.
const (
	jobGroupScore = "score"
	jobGroupMatch = "match"
	jobGroupStop  = "stop"
	jobGroupShow  = "show"
)

// Kinds of question.
const (
	questionChoice    = "choice"    // One of the options.
	questionMany      = "many"      // Any number of the options.
	questionNumber    = "number"    // A number.
	questionText      = "text"      // A word.
	questionYesNo     = "yes_no"    // true or false.
	questionCalibrate = "calibrate" // The answers scale and offset, worked out from two readings.
)

// Job is one thing a channel can do.
type Job struct {
	ID        string        `json:"id"`
	Group     string        `json:"group"`
	Icon      string        `json:"icon"` // A Bootstrap icon.
	Title     string        `json:"title"`
	About     string        `json:"about"`
	Warning   string        `json:"warning,omitempty"`
	Suggested bool          `json:"suggested"` // The device says that the channel is made for it.
	Questions []JobQuestion `json:"questions"`
}

// JobQuestion is one thing a job has to know.
type JobQuestion struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Label    string      `json:"label"`
	Help     string      `json:"help,omitempty"`
	Options  []JobOption `json:"options,omitempty"`
	Optional bool        `json:"optional,omitempty"`
	Default  any         `json:"default,omitempty"`
	// Asked only when an option chosen in another question needs it.
	OnDemand bool `json:"onDemand,omitempty"`
}

// JobOption is one answer to choose.
type JobOption struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Needs []string `json:"needs,omitempty"` // The questions this answer makes necessary.
}

// JobAnswers are the answers to a job's questions, by question id.
type JobAnswers map[string]any

// InstalledJob is the job a channel has now.
type InstalledJob struct {
	Channel  string     `json:"channel"`
	Job      string     `json:"job"`
	Text     string     `json:"text"`     // What it does, as a sentence.
	Answers  JobAnswers `json:"answers"`  // The answers that make it, to start from when it is changed.
	Bindings []string   `json:"bindings"` // The bindings it consists of.
	// Problems are why it does not work, if it does not: the game or the device changed since it was given.
	Problems []string `json:"problems,omitempty"`
}

// lampCondition is something a lamp can show.
type lampCondition struct {
	id, name, when string // In when, {station} stands for the station chosen.
	needs          []string
}

var lampConditions = []lampCondition{
	{id: "running", name: "a match is running", when: "match_state == 'running'"},
	{id: "before", name: "the field is waiting for the next match", when: "match_state == 'idle'"},
	{id: "countdown", name: "the countdown to a match runs", when: "match_state == 'countdown'"},
	{id: "field_reset", name: "the field is safe to enter", when: "field_reset or volunteers"},
	{id: "fault", name: "a stop device has a fault", when: "fault"},
	{
		id: "start_gate", name: "the match waits for the start button",
		when: "start_gate.on and not start_gate.pressed",
	},
	{id: "ready", name: "a station is ready", when: "stations.{station}.ready", needs: []string{"station"}},
	{
		id: "connected", name: "a station's robot is connected", when: "stations.{station}.connected",
		needs: []string{"station"},
	},
	{
		id: "stopped", name: "a station is stopped", when: "stations.{station}.estop or stations.{station}.astop",
		needs: []string{"station"},
	},
}

// fieldActionJobs are the jobs that make the field do something, in the order they are shown.
var fieldActionJobs = []struct{ id, group, icon, title, about string }{
	{
		ActionStartMatch, jobGroupMatch, "play-fill", "Start the match",
		"Starts the loaded match, if everything is ready for it.",
	},
	{
		ActionStartGate, jobGroupMatch, "check2-circle", "Allow the match to start",
		"Has to be pressed before each match, when Settings > Field requires the start button. It starts nothing " +
			"by itself.",
	},
	{ActionAbortMatch, jobGroupMatch, "x-octagon", "Abort the match", "Ends the match that is running."},
	{
		ActionFieldReset, jobGroupMatch, "arrow-counterclockwise", "Signal field reset",
		"Turns on the lights that say the field is safe to enter.",
	},
	{ActionVolunteers, jobGroupMatch, "people", "Call the volunteers", "Signals the volunteers to the field."},
	{ActionCommit, jobGroupMatch, "check-lg", "Commit and post the score", "Does what Commit & Post does."},
	{ActionNextMatch, jobGroupMatch, "skip-end", "Load the next match", "Loads the next match, once the score is in."},
	{
		ActionEStop, jobGroupStop, "exclamation-octagon", "Emergency stop of one station",
		"Stops that station's robot until the match is over.",
	},
	{
		ActionAStop, jobGroupStop, "pause-circle", "Autonomous stop of one station",
		"Stops that station's robot for the rest of the autonomous period.",
	},
	{
		ActionFieldStop, jobGroupStop, "sign-stop", "Stop the whole field",
		"Aborts the match and keeps every robot disabled.",
	},
}

// jobBuilder offers and builds jobs for one channel.
type jobBuilder struct {
	env      Environment
	game     *gamedef.Game
	manifest *Manifest
	channel  *Channel
}

// JobsFor lists the jobs a channel of a device can have in the active game, the one it is made for first.
func JobsFor(manifest *Manifest, channelID string, env Environment) ([]Job, error) {
	channel := manifest.Channel(channelID)
	if channel == nil {
		return nil, fmt.Errorf("the device has no channel %q", channelID)
	}
	if env.Game == nil {
		return nil, fmt.Errorf("there is no active game")
	}
	builder := &jobBuilder{env: env, game: env.Game, manifest: manifest, channel: channel}
	var jobs []Job
	if channel.Dir == DirIn {
		jobs = builder.inputJobs()
	} else {
		jobs = builder.outputJobs()
	}
	for i := range jobs {
		jobs[i].Suggested = channel.Job != "" && jobs[i].ID == channel.Job
		if jobs[i].Questions == nil {
			jobs[i].Questions = []JobQuestion{}
		}
	}
	slices.SortStableFunc(jobs, func(a, b Job) int {
		switch {
		case a.Suggested == b.Suggested:
			return 0
		case a.Suggested:
			return -1
		}
		return 1
	})
	return jobs, nil
}

func (b *jobBuilder) inputJobs() []Job {
	var jobs []Job
	add := func(id, icon, title, about string, elements []JobOption, more ...JobQuestion) {
		if len(elements) == 0 {
			return
		}
		questions := []JobQuestion{{ID: "element", Kind: questionChoice, Label: "What", Options: elements}}
		if len(elements) == 1 {
			questions[0].Default = elements[0].ID
		}
		questions = append(questions, b.whoQuestions()...)
		if analogKind(b.channel.Type) && id != JobMeasure {
			questions = append(questions, JobQuestion{
				ID: "threshold", Kind: questionNumber, Label: "Counts as on from this reading",
				Help: "Watch the reading change and choose a value in the middle.",
			})
		}
		questions = append(questions, more...)
		questions = append(questions, b.phasesQuestion())
		jobs = append(jobs, Job{
			ID: id, Group: jobGroupScore, Icon: icon, Title: title, About: about, Questions: questions,
		})
	}
	digital := b.channel.Type == TypeDigital || analogKind(b.channel.Type)
	if !b.channel.Safety {
		if b.channel.Type == TypeCounter || digital {
			var amount []JobQuestion
			if digital {
				amount = []JobQuestion{{
					ID: "amount", Kind: questionNumber, Label: "Add this much each time", Default: 1.0, Optional: true,
				}}
			}
			add(
				JobCount, "123", "Count game pieces", "Adds to the score for every piece the sensor sees.",
				b.elements(gamedef.TypeCounter, gamedef.TypeNumber), amount...,
			)
		}
		if digital {
			add(
				JobMark, "check2-square", "Mark it done", "Marks a yes/no task as done, and leaves it done.",
				b.elements(gamedef.TypeBoolean),
			)
			add(
				JobFollow, "toggles", "Yes while it is on", "A yes/no task that is done for as long as the switch is on.",
				b.elements(gamedef.TypeBoolean),
			)
			if b.channel.Type == TypeDigital {
				add(
					JobToggle, "arrow-left-right", "Change yes to no and back", "Each press changes a yes/no task.",
					b.elements(gamedef.TypeBoolean),
				)
			}
			add(
				JobChoose, "list-check", "Set a result", "Sets a task with several results to the one you choose here.",
				b.enumOptions(),
			)
			add(
				JobTimer, "stopwatch", "Measure how long", "A timer runs for as long as the switch or sensor is on.",
				b.elements(gamedef.TypeTimer),
			)
		}
		if analogKind(b.channel.Type) {
			add(
				JobMeasure, "speedometer2", "Measure a value", "Puts the reading, such as a weight, into the score.",
				b.elements(gamedef.TypeNumber),
				JobQuestion{
					ID: "calibrate", Kind: questionCalibrate, Label: "Calibration", Optional: true,
					Help: "Take a reading with nothing on it, then one with something you know the value of.",
				},
			)
		}
		if b.channel.Type == TypeText {
			add(
				JobReadOption, "upc-scan", "Set a result from what it reads",
				"The tag or code must be the id of one of the results.", b.elements(gamedef.TypeEnum),
			)
		}
	}
	if b.channel.Type != TypeDigital {
		return jobs
	}
	phone := b.manifest.SDK == PhoneSDK
	for _, action := range fieldActionJobs {
		stop := action.group == jobGroupStop
		if (b.channel.Safety && !stop) || (phone && (stop || action.id == ActionStartMatch)) {
			continue
		}
		job := Job{ID: action.id, Group: action.group, Icon: action.icon, Title: action.title, About: action.about}
		if action.id == ActionEStop || action.id == ActionAStop {
			question := b.stationQuestion()
			question.OnDemand = false
			job.Questions = []JobQuestion{question}
		}
		if stop {
			job.Warning = "Never the only stop: the driver station's own and the wired field stop come first."
			if !b.channel.Safety {
				job.Warning = "This is an ordinary button, not a stop circuit: with a broken wire or a flat battery it " +
					"reads as not pressed. Use a stop box with a safety channel. " + job.Warning
			}
		}
		jobs = append(jobs, job)
	}
	return jobs
}

func (b *jobBuilder) outputJobs() []Job {
	var jobs []Job
	side := JobQuestion{
		ID: "alliance", Kind: questionChoice, Label: "Whose light is it", Optional: true, Options: b.alliances(),
		Default: b.placeAlliance(), Help: "Its colour follows this alliance. Leave it empty for the whole field.",
	}
	switch b.channel.Type {
	case TypeLEDStrip, TypeDigital, TypeRelay, TypePWM:
		job := Job{
			ID: JobLights, Group: jobGroupShow, Icon: "lightbulb", Title: "Field lights",
			About: "Follows the match by itself: countdown, start, each period, safe to enter, stops. The Lighting " +
				"page changes how it looks.",
			Questions: []JobQuestion{side},
		}
		if b.channel.Moving {
			job.Warning = "This output moves something. Lights would switch it on and off all day."
		}
		jobs = append(jobs, job)
	}
	switch b.channel.Type {
	case TypeDigital, TypeRelay:
		jobs = append(jobs, Job{
			ID: JobLamp, Group: jobGroupShow, Icon: "lamp", Title: "On while something is true",
			About: "A lamp or a sign that is on for as long as one thing is true.",
			Questions: []JobQuestion{
				{ID: "when", Kind: questionChoice, Label: "On while", Options: b.conditions()},
				b.stationQuestion(), b.allianceQuestion(),
				{ID: "blink", Kind: questionYesNo, Label: "Blink", Default: false, Optional: true},
			},
		}, Job{
			ID: JobPulse, Group: jobGroupShow, Icon: "megaphone", Title: "Horn, or a short signal",
			About: "Goes on for a moment when something happens.",
			Questions: []JobQuestion{
				b.eventQuestion(),
				{
					ID: "seconds", Kind: questionNumber, Label: "For how many seconds", Default: 1.0,
					Help: "At most 10.",
				},
			},
		})
	case TypeDisplay:
		jobs = append(jobs, Job{
			ID: JobClock, Group: jobGroupShow, Icon: "clock", Title: "Match clock", About: "Counts down the match.",
			Questions: []JobQuestion{{
				ID: "clock", Kind: questionChoice, Label: "Shows", Default: "match", Options: []JobOption{
					{ID: "match", Name: "the time left in the match"}, {ID: "phase", Name: "the time left in the period"},
				},
			}, {
				ID: "style", Kind: questionChoice, Label: "Written as", Default: "clock", Options: []JobOption{
					{ID: "clock", Name: "minutes and seconds (1:32)"}, {ID: "seconds", Name: "seconds (92)"},
				},
			}},
		}, Job{
			ID: JobScore, Group: jobGroupShow, Icon: "trophy", Title: "Score", About: "Shows an alliance's score, live.",
			Questions: []JobQuestion{b.always(b.allianceQuestion())},
		}, Job{
			ID: JobTeam, Group: jobGroupShow, Icon: "hash", Title: "Team number",
			About: "Shows which team is at a station.", Questions: []JobQuestion{b.always(b.stationQuestion())},
		})
	case TypeSound:
		jobs = append(jobs, Job{
			ID: JobSound, Group: jobGroupShow, Icon: "volume-up", Title: "Play a sound",
			About: "Plays one of the device's sounds when something happens.",
			Questions: []JobQuestion{
				b.eventQuestion(), {ID: "sound", Kind: questionText, Label: "Name of the sound", Default: "buzzer"},
			},
		})
	}
	return jobs
}

// always turns a question that is asked on demand into one that is always asked.
func (b *jobBuilder) always(question JobQuestion) JobQuestion {
	question.OnDemand = false
	return question
}

// scopeNeeds are the questions that say who an element is scored for.
func scopeNeeds(element *gamedef.Element) []string {
	switch element.Scope {
	case gamedef.ScopeField:
		return nil
	case gamedef.ScopeRobot:
		return []string{"alliance", "robot"}
	}
	return []string{"alliance"}
}

// elements are the elements of the given types that the game lets devices change.
func (b *jobBuilder) elements(types ...string) []JobOption {
	var options []JobOption
	for _, element := range b.game.Elements {
		if slices.Contains(types, element.Type) && element.EditableBy(scoring.SourceDevice) {
			options = append(options, JobOption{
				ID: element.ID, Name: nameOr(element.Name, element.ID), Needs: scopeNeeds(element),
			})
		}
	}
	return options
}

// enumOptions are the results of every element with several, as element:option.
func (b *jobBuilder) enumOptions() []JobOption {
	var options []JobOption
	for _, element := range b.game.Elements {
		if element.Type != gamedef.TypeEnum || !element.EditableBy(scoring.SourceDevice) {
			continue
		}
		for _, option := range element.Options {
			options = append(options, JobOption{
				ID:    element.ID + ":" + option.ID,
				Name:  nameOr(element.Name, element.ID) + ": " + nameOr(option.Name, option.ID),
				Needs: scopeNeeds(element),
			})
		}
	}
	return options
}

func nameOr(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

func (b *jobBuilder) alliances() []JobOption {
	var options []JobOption
	for _, alliance := range b.game.Alliances.List {
		options = append(options, JobOption{ID: alliance.ID, Name: nameOr(alliance.Name, alliance.ID)})
	}
	return options
}

// placeAlliance is the alliance the device says it is for, or nil.
func (b *jobBuilder) placeAlliance() any {
	place := b.manifest.Place
	if b.game.Alliance(place) != nil {
		return place
	}
	if index := slices.Index(b.env.Stations, place); index >= 0 && len(b.game.Alliances.List) > 0 {
		if alliance := index * len(b.game.Alliances.List) / len(b.env.Stations); alliance < len(b.game.Alliances.List) {
			return b.game.Alliances.List[alliance].ID
		}
	}
	return nil
}

func (b *jobBuilder) allianceQuestion() JobQuestion {
	return JobQuestion{
		ID: "alliance", Kind: questionChoice, Label: "Alliance", Options: b.alliances(), Default: b.placeAlliance(),
		OnDemand: true,
	}
}

func (b *jobBuilder) stationQuestion() JobQuestion {
	question := JobQuestion{ID: "station", Kind: questionChoice, Label: "Station", OnDemand: true}
	for _, station := range b.env.Stations {
		question.Options = append(question.Options, JobOption{ID: station, Name: station})
		if station == b.manifest.Place {
			question.Default = station
		}
	}
	return question
}

func (b *jobBuilder) whoQuestions() []JobQuestion {
	robot := JobQuestion{ID: "robot", Kind: questionChoice, Label: "Robot", OnDemand: true}
	for i := 1; i <= b.game.Alliances.Size; i++ {
		robot.Options = append(robot.Options, JobOption{ID: strconv.Itoa(i), Name: strconv.Itoa(i)})
	}
	return []JobQuestion{b.allianceQuestion(), robot}
}

func (b *jobBuilder) phasesQuestion() JobQuestion {
	question := JobQuestion{
		ID: "phases", Kind: questionMany, Label: "Only during", Optional: true, Help: "None chosen means any time.",
	}
	for _, phase := range b.game.Match.Phases {
		question.Options = append(question.Options, JobOption{ID: phase.ID, Name: nameOr(phase.Name, phase.ID)})
	}
	return question
}

// conditions are what a lamp can show: the field's own conditions, each period, and the yes/no values the game shows
// live.
func (b *jobBuilder) conditions() []JobOption {
	var options []JobOption
	for _, condition := range lampConditions {
		options = append(options, JobOption{ID: condition.id, Name: condition.name, Needs: condition.needs})
	}
	for _, phase := range b.game.Match.Phases {
		options = append(options, JobOption{ID: "phase:" + phase.ID, Name: "it is " + nameOr(phase.Name, phase.ID)})
	}
	for _, live := range b.game.Live {
		option := JobOption{ID: "live:" + live.ID, Name: nameOr(live.Name, live.ID)}
		if live.Scope != gamedef.ScopeField {
			option.Needs = []string{"alliance"}
		}
		options = append(options, option)
	}
	return options
}

// condition returns the expression of a lamp's condition.
func (b *jobBuilder) condition(id, station string) (string, bool) {
	for _, condition := range lampConditions {
		if condition.id == id {
			return strings.ReplaceAll(condition.when, "{station}", station), true
		}
	}
	if phase, ok := strings.CutPrefix(id, "phase:"); ok && b.game.Phase(phase) != nil {
		return fmt.Sprintf("phase == '%s'", phase), true
	}
	if name, ok := strings.CutPrefix(id, "live:"); ok {
		for _, live := range b.game.Live {
			if live.ID == name && live.Scope == gamedef.ScopeField {
				return "field." + name, true
			} else if live.ID == name {
				return "own." + name, true
			}
		}
	}
	return "", false
}

func (b *jobBuilder) eventQuestion() JobQuestion {
	question := JobQuestion{ID: "event", Kind: questionChoice, Label: "When", Default: EventMatchStart, Options: []JobOption{
		{ID: EventMatchStart, Name: "a match starts"}, {ID: EventMatchEnd, Name: "a match ends"},
		{ID: EventMatchAbort, Name: "a match is aborted"}, {ID: EventCountdownBeat, Name: "each beat of the countdown"},
		{ID: EventScorePosted, Name: "a score is posted"},
	}}
	for _, phase := range b.game.Match.Phases {
		name := nameOr(phase.Name, phase.ID)
		question.Options = append(
			question.Options, JobOption{ID: "phase." + phase.ID + ".start", Name: name + " starts"},
			JobOption{ID: "phase." + phase.ID + ".end", Name: name + " ends"},
		)
	}
	for _, phase := range b.game.Match.Phases {
		for _, cue := range phase.Cues {
			if cue.ID != "" {
				question.Options = append(question.Options, JobOption{
					ID: "cue." + cue.ID, Name: strings.ReplaceAll(cue.ID, "_", " ") + " (a cue of the game)",
				})
			}
		}
	}
	return question
}

// text returns an answer as text; a number is written out, so that a robot may be 2 or "2".
func (answers JobAnswers) text(id string) string {
	switch value := answers[id].(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

// number returns an answer as a number, or nil if it was not given.
func (answers JobAnswers) number(id string) (*float64, error) {
	value, given := answers[id]
	if !given || value == nil || value == "" {
		return nil, nil
	}
	if number, ok := toNumber(value); ok {
		return &number, nil
	}
	number, err := strconv.ParseFloat(fmt.Sprint(value), 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, fmt.Errorf("%v is not a number", value)
	}
	return &number, nil
}

func (answers JobAnswers) list(id string) []string {
	var list []string
	switch value := answers[id].(type) {
	case []string:
		list = append(list, value...)
	case []any:
		for _, item := range value {
			list = append(list, fmt.Sprint(item))
		}
	case string:
		if value != "" {
			list = append(list, value)
		}
	}
	return list
}

// buildJob turns the answers to a job's questions into bindings. Everything the bindings themselves are checked for
// (that the game has the element, that the channel suits the operation) is left to compile. The ids are filled in by
// the caller.
func (b *jobBuilder) build(jobID string, answers JobAnswers) ([]*InputBinding, []*OutputBinding, error) {
	jobs, err := JobsFor(b.manifest, b.channel.ID, b.env)
	if err != nil {
		return nil, nil, err
	}
	index := slices.IndexFunc(jobs, func(job Job) bool { return job.ID == jobID })
	if index < 0 {
		return nil, nil, fmt.Errorf("%q cannot do the job %q in this game", b.channel.DisplayName(), jobID)
	}
	if err = checkAnswers(&jobs[index], answers); err != nil {
		return nil, nil, err
	}
	if b.channel.Dir == DirOut {
		output, err := b.buildOutput(jobID, answers)
		if err != nil {
			return nil, nil, err
		}
		return nil, []*OutputBinding{output}, nil
	}
	inputs, err := b.buildInput(jobID, answers)
	return inputs, nil, err
}

// checkAnswers checks that every question that has to be answered is, with one of its options if it has any.
func checkAnswers(job *Job, answers JobAnswers) error {
	needed := make(map[string]bool)
	for _, question := range job.Questions {
		for _, option := range question.Options {
			if option.ID == answers.text(question.ID) {
				for _, need := range option.Needs {
					needed[need] = true
				}
			}
		}
	}
	for _, question := range job.Questions {
		if question.OnDemand && !needed[question.ID] {
			delete(answers, question.ID)
			continue
		}
		if question.Kind == questionCalibrate {
			continue
		}
		given := answers.text(question.ID) != ""
		if !given && !question.Optional {
			return fmt.Errorf("choose an answer to %q", question.Label)
		}
		if !given || (question.Kind != questionChoice && question.Kind != questionMany) {
			continue
		}
		chosen := []string{answers.text(question.ID)}
		if question.Kind == questionMany {
			chosen = answers.list(question.ID)
		}
		for _, id := range chosen {
			if !slices.ContainsFunc(question.Options, func(option JobOption) bool { return option.ID == id }) {
				return fmt.Errorf("%q is not an answer to %q", id, question.Label)
			}
		}
	}
	return nil
}

func (b *jobBuilder) buildInput(jobID string, answers JobAnswers) ([]*InputBinding, error) {
	binding := &InputBinding{Channel: b.channel.ID, Phases: answers.list("phases")}
	if b.channel.Type == TypeDigital && !b.channel.Safety {
		binding.DebounceMs = 30
	}
	if fieldActions[jobID] {
		binding.Phases = nil
		binding.Action = Action{Field: jobID, Station: answers.text("station")}
		return []*InputBinding{binding}, nil
	}

	threshold, err := answers.number("threshold")
	if err != nil {
		return nil, err
	}
	if threshold != nil && analogKind(b.channel.Type) && jobID != JobMeasure {
		// A reading that trembles around the threshold must not count many times.
		hysteresis := math.Abs(*threshold) * 0.05
		binding.Threshold, binding.Hysteresis = threshold, &hysteresis
	}
	robot, _ := strconv.Atoi(answers.text("robot"))
	action := Action{Score: answers.text("element"), Alliance: answers.text("alliance"), Robot: robot}
	switch jobID {
	case JobCount:
		action.Op = scoring.OpIncrement
		if b.channel.Type != TypeCounter {
			// A piece passes a beam in a few milliseconds, so nothing is waited for; it only cannot count twice.
			binding.DebounceMs, binding.MinIntervalMs = 0, 100
			amount, err := answers.number("amount")
			if err != nil {
				return nil, err
			}
			if amount != nil && *amount != 1 {
				action.Value = *amount
			}
		}
	case JobMark:
		action.Op, action.Value = scoring.OpSet, true
	case JobFollow:
		action.Op, action.Value = scoring.OpSet, true
		binding.Edge = EdgeRising
		released := *binding
		released.Edge, released.Action = EdgeFalling, action
		released.Action.Value = false
		binding.Action = action
		return []*InputBinding{binding, &released}, nil
	case JobToggle:
		action.Op = scoring.OpToggle
	case JobChoose:
		element, option, _ := strings.Cut(action.Score, ":")
		action.Score, action.Op, action.Value = element, scoring.OpSet, option
	case JobTimer:
		action.Op = OpHold
	case JobMeasure:
		action.Op = scoring.OpSet
		if binding.Scale, err = answers.number("scale"); err != nil {
			return nil, err
		}
		if binding.Offset, err = answers.number("offset"); err != nil {
			return nil, err
		}
	case JobReadOption:
		action.Op = scoring.OpSet
	default:
		return nil, fmt.Errorf("there is no job %q", jobID)
	}
	binding.Action = action
	return []*InputBinding{binding}, nil
}

// The match clock as text, m:ss. The seconds are rounded up, as the displays of the FMS do.
const (
	clockSeconds = "int(ceil(%s))"
	clockText    = `string(int(floor(ceil(%[1]s) / 60))) + (int(ceil(%[1]s)) %% 60 < 10 ? ":0" : ":") + ` +
		`string(int(ceil(%[1]s)) %% 60)`
)

func (b *jobBuilder) buildOutput(jobID string, answers JobAnswers) (*OutputBinding, error) {
	binding := &OutputBinding{Channel: b.channel.ID, Alliance: answers.text("alliance")}
	station := answers.text("station")
	switch jobID {
	case JobLamp:
		when, ok := b.condition(answers.text("when"), station)
		if !ok {
			return nil, fmt.Errorf("there is nothing called %q to show", answers.text("when"))
		}
		binding.When = when
		if answers["blink"] == true {
			binding.Look = &Look{P: PatternBlink, Ms: 1000}
		}
	case JobPulse:
		seconds, err := answers.number("seconds")
		if err != nil {
			return nil, err
		}
		if seconds == nil || *seconds <= 0 || *seconds > 10 {
			return nil, fmt.Errorf("a signal lasts more than 0 and at most 10 seconds")
		}
		binding.On, binding.PulseMs = answers.text("event"), max(1, int(math.Round(*seconds*1000)))
	case JobSound:
		binding.On, binding.Look = answers.text("event"), &Look{Play: answers.text("sound")}
	case JobClock:
		remaining := "match_remaining"
		if answers.text("clock") == "phase" {
			remaining = "phase_remaining"
		}
		binding.Value = fmt.Sprintf(clockText, remaining)
		if answers.text("style") == "seconds" {
			binding.Value = fmt.Sprintf(clockSeconds, remaining)
		}
	case JobScore:
		binding.Value = "own.score"
	case JobTeam:
		binding.Value = fmt.Sprintf(`stations.%[1]s.team > 0 ? string(int(stations.%[1]s.team)) : ""`, station)
	default:
		return nil, fmt.Errorf("the job %q is not made with a binding", jobID)
	}
	return binding, nil
}

// describe names the job that made the bindings of one channel, with the answers that make them, and says in a
// sentence what they do. Bindings no job makes are described too, as custom ones.
func (b *jobBuilder) describe(inputs []*InputBinding, outputs []*OutputBinding) InstalledJob {
	job := InstalledJob{Job: JobCustom, Answers: JobAnswers{}, Bindings: []string{}}
	var texts []string
	for _, input := range inputs {
		job.Channel = input.Channel
		job.Bindings = append(job.Bindings, input.ID)
		texts = append(texts, b.describeInput(input))
	}
	for _, output := range outputs {
		job.Channel = output.Channel
		job.Bindings = append(job.Bindings, output.ID)
		texts = append(texts, b.describeOutput(output))
	}
	job.Text = strings.Join(texts, "; ")
	if b.channel == nil || b.game == nil {
		return job
	}
	// The job is the one that would make exactly these bindings from what they say.
	for _, candidate := range b.candidates(inputs, outputs) {
		builtInputs, builtOutputs, err := b.build(candidate.Job, candidate.Answers)
		if err != nil || !sameBindings(inputs, outputs, builtInputs, builtOutputs) {
			continue
		}
		job.Job, job.Answers = candidate.Job, candidate.Answers
		if candidate.Job == JobFollow {
			job.Text = strings.Replace(texts[0], "when it turns on", "while it is on", 1)
		}
		break
	}
	return job
}

// sameBindings compares bindings by what they do, leaving out their ids and their device.
func sameBindings(inputs []*InputBinding, outputs []*OutputBinding, otherIn []*InputBinding, otherOut []*OutputBinding) bool {
	text := func(inputs []*InputBinding, outputs []*OutputBinding) string {
		set := &BindingSet{}
		for _, input := range inputs {
			copied := *input
			copied.ID, copied.Device = "", ""
			set.Inputs = append(set.Inputs, &copied)
		}
		for _, output := range outputs {
			copied := *output
			copied.ID, copied.Device = "", ""
			set.Outputs = append(set.Outputs, &copied)
		}
		data, _ := set.YAML()
		return string(data)
	}
	return text(inputs, outputs) == text(otherIn, otherOut)
}

type jobCandidate struct {
	Job     string
	Answers JobAnswers
}

// candidates are the jobs, with their answers, that might have made some bindings of one channel.
func (b *jobBuilder) candidates(inputs []*InputBinding, outputs []*OutputBinding) []jobCandidate {
	var candidates []jobCandidate
	add := func(job string, answers JobAnswers) { candidates = append(candidates, jobCandidate{job, answers}) }
	if len(inputs) > 0 {
		input := inputs[0]
		action := input.Action
		if action.Field != "" {
			answers := JobAnswers{}
			if action.Station != "" {
				answers["station"] = action.Station
			}
			add(action.Field, answers)
			return candidates
		}
		base := func() JobAnswers {
			answers := JobAnswers{"element": action.Score}
			if action.Alliance != "" {
				answers["alliance"] = action.Alliance
			}
			if action.Robot != 0 {
				answers["robot"] = strconv.Itoa(action.Robot)
			}
			if len(input.Phases) > 0 {
				answers["phases"] = append([]string(nil), input.Phases...)
			}
			if input.Threshold != nil {
				answers["threshold"] = *input.Threshold
			}
			return answers
		}
		switch action.Op {
		case scoring.OpIncrement:
			answers := base()
			if b.channel.Type != TypeCounter {
				answers["amount"] = 1.0
				if amount, ok := toNumber(action.Value); ok {
					answers["amount"] = amount
				}
			}
			add(JobCount, answers)
		case scoring.OpToggle:
			add(JobToggle, base())
		case OpHold:
			add(JobTimer, base())
		case scoring.OpSet:
			add(JobMark, base())
			add(JobFollow, base())
			add(JobReadOption, base())
			measure := base()
			if input.Scale != nil {
				measure["scale"] = *input.Scale
			}
			if input.Offset != nil {
				measure["offset"] = *input.Offset
			}
			add(JobMeasure, measure)
			choose := base()
			choose["element"] = fmt.Sprintf("%s:%v", action.Score, action.Value)
			add(JobChoose, choose)
		}
		return candidates
	}
	if len(outputs) == 0 {
		return nil
	}
	output := outputs[0]
	base := func(more JobAnswers) JobAnswers {
		if output.Alliance != "" {
			more["alliance"] = output.Alliance
		}
		return more
	}
	switch {
	case output.On != "" && output.Look != nil && output.Look.Play != "":
		add(JobSound, base(JobAnswers{"event": output.On, "sound": output.Look.Play}))
	case output.On != "":
		add(JobPulse, base(JobAnswers{"event": output.On, "seconds": float64(output.PulseMs) / 1000}))
	case output.When != "":
		stations := append([]string{""}, b.env.Stations...)
		for _, option := range b.conditions() {
			for _, station := range stations {
				if when, _ := b.condition(option.ID, station); when != output.When {
					continue
				}
				answers := base(JobAnswers{"when": option.ID, "blink": output.Look != nil})
				if station != "" && slices.Contains(option.Needs, "station") {
					answers["station"] = station
				}
				add(JobLamp, answers)
			}
		}
	case output.Value == "own.score":
		add(JobScore, base(JobAnswers{}))
	case output.Value != "":
		for _, clock := range []string{"match", "phase"} {
			for _, style := range []string{"clock", "seconds"} {
				add(JobClock, base(JobAnswers{"clock": clock, "style": style}))
			}
		}
		for _, station := range b.env.Stations {
			add(JobTeam, base(JobAnswers{"station": station}))
		}
	}
	return candidates
}

// elementName, allianceName and phaseName call things what the game calls them, or by their id if it does not have
// them any more.
func (b *jobBuilder) elementName(id string) string {
	if b.game != nil {
		if element := b.game.Element(id); element != nil {
			return nameOr(element.Name, id)
		}
	}
	return id
}

func (b *jobBuilder) allianceName(id string) string {
	if b.game != nil {
		if alliance := b.game.Alliance(id); alliance != nil {
			return nameOr(alliance.Name, id)
		}
	}
	return id
}

func (b *jobBuilder) describeInput(input *InputBinding) string {
	action := input.Action
	if action.Field != "" {
		for _, known := range fieldActionJobs {
			if known.id != action.Field {
				continue
			}
			if action.Station != "" {
				return strings.Replace(known.title, "one station", "station "+action.Station, 1)
			}
			return known.title
		}
		return action.Field
	}
	who := ""
	if action.Alliance != "" {
		who = " for " + b.allianceName(action.Alliance)
	}
	if action.Robot != 0 {
		who += " robot " + strconv.Itoa(action.Robot)
	}
	name := b.elementName(action.Score)
	counter := b.channel != nil && b.channel.Type == TypeCounter
	edge := " when it turns on"
	switch input.Edge {
	case EdgeFalling:
		edge = " when it turns off"
	case EdgeBoth:
		edge = " when it changes"
	}
	var text string
	switch action.Op {
	case scoring.OpIncrement, scoring.OpDecrement:
		verb, link := "Adds ", " to "
		if action.Op == scoring.OpDecrement {
			verb, link = "Takes ", " from "
		}
		amount := "1"
		if action.Value != nil {
			amount = fmt.Sprint(action.Value)
		}
		text = verb + amount + link + name + who + edge
		if counter {
			text = verb + "what it counts" + link + name + who
		}
	case scoring.OpToggle:
		text = "Changes " + name + who + edge
	case OpHold:
		text = "Runs the timer " + name + who + " while it is on"
	case scoring.OpTimerStart:
		text = "Starts the timer " + name + who + edge
	case scoring.OpTimerStop:
		text = "Stops the timer " + name + who + edge
	case scoring.OpSet:
		if action.Value == nil {
			text = "Sets " + name + who + " to what it reads"
			break
		}
		value := fmt.Sprint(action.Value)
		if action.Value == true {
			value = "yes"
		} else if action.Value == false {
			value = "no"
		} else if b.game != nil && b.game.Element(action.Score) != nil {
			if option := b.game.Element(action.Score).Option(value); option != nil {
				value = nameOr(option.Name, value)
			}
		}
		text = "Sets " + name + who + " to " + value + edge
	default:
		text = action.Op + " " + name + who
	}
	if len(input.Phases) > 0 {
		var names []string
		for _, id := range input.Phases {
			name := id
			if b.game != nil && b.game.Phase(id) != nil {
				name = nameOr(b.game.Phase(id).Name, id)
			}
			names = append(names, name)
		}
		text += ", only during " + strings.Join(names, " and ")
	}
	return text
}

func (b *jobBuilder) describeOutput(output *OutputBinding) string {
	optionName := func(options []JobOption, id string) string {
		for _, option := range options {
			if option.ID == id {
				return option.Name
			}
		}
		return id
	}
	who := ""
	if output.Alliance != "" {
		who = " (" + b.allianceName(output.Alliance) + ")"
	}
	if b.game == nil || b.channel == nil {
		return "Shows something the Bindings page describes"
	}
	for _, candidate := range b.candidates(nil, []*OutputBinding{output}) {
		_, built, err := b.build(candidate.Job, candidate.Answers)
		if err != nil || !sameBindings(nil, []*OutputBinding{output}, nil, built) {
			continue
		}
		answers := candidate.Answers
		switch candidate.Job {
		case JobLamp:
			verb := "On"
			if output.Look != nil {
				verb = "Blinks"
			}
			condition := optionName(b.conditions(), answers.text("when"))
			if station := answers.text("station"); station != "" {
				condition = strings.Replace(condition, "a station", "station "+station, 1)
			}
			return verb + " while " + condition + who
		case JobPulse:
			return fmt.Sprintf(
				"On for %s s: %s", answers.text("seconds"), optionName(b.eventQuestion().Options, output.On),
			)
		case JobSound:
			return fmt.Sprintf(
				"Plays %q: %s", output.Look.Play, optionName(b.eventQuestion().Options, output.On),
			)
		case JobClock:
			if answers.text("clock") == "phase" {
				return "Shows the time left in the period"
			}
			return "Shows the time left in the match"
		case JobScore:
			return "Shows the score of " + b.allianceName(output.Alliance)
		case JobTeam:
			return "Shows the team at station " + answers.text("station")
		}
	}
	switch {
	case output.On != "":
		return "Goes on at " + output.On + who
	case output.When != "":
		return "Shows " + output.When + who
	}
	return "Shows " + output.Value + who
}
