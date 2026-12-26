// Automations in words, for the pages, the log and the app: one place, so that all of them say the same.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"regexp"
	"strconv"
	"strings"
)

// Describer turns automations into sentences with the names people gave to devices, channels and phases.
type Describer struct {
	Game        *gamedef.Game
	Manifests   map[string]*device.Manifest
	DeviceNames map[string]string
}

var eventWords = map[string]string{
	device.EventMatchStart: "the match starts", device.EventMatchEnd: "the match ends",
	device.EventMatchAbort: "the match is aborted", device.EventScorePosted: "the score is posted",
	device.EventCountdownStart: "the countdown starts", device.EventCountdownBeat: "the countdown beats",
	device.EventCountdownGo: "the countdown ends", device.EventCountdownCancel: "the countdown is called off",
	EventMatchLoaded: "a match is loaded", EventFieldReset: "the field is marked safe to enter",
	EventVolunteers: "volunteers are called to the field", EventFieldClosed: "the field is closed again",
	EventStopPressed: "a stop is pressed", EventStopReleased: "every stop is released",
}

var fieldActionWords = map[string]string{
	DoFieldReset: "mark the field safe to enter", DoVolunteers: "call the volunteers to the field",
	DoFieldClosed: "close the field again", DoAbortMatch: "abort the match", DoNextMatch: "load the next match",
	DoStopMoving: "stop every moving part",
}

// FieldActionWords says what a field action does.
func FieldActionWords(action string) string {
	if words := fieldActionWords[action]; words != "" {
		return words
	}
	return action
}

func (d Describer) phase(id string) string {
	if d.Game != nil {
		if phase := d.Game.Phase(id); phase != nil && phase.Name != "" {
			return phase.Name
		}
	}
	return id
}

// Event says what a match event is.
func (d Describer) Event(event string) string {
	if words := eventWords[event]; words != "" {
		return words
	}
	if rest, ok := strings.CutPrefix(event, "phase."); ok {
		if id, ok := strings.CutSuffix(rest, ".start"); ok {
			return d.phase(id) + " starts"
		}
		if id, ok := strings.CutSuffix(rest, ".end"); ok {
			return d.phase(id) + " ends"
		}
	}
	if cue, ok := strings.CutPrefix(event, "cue."); ok {
		return fmt.Sprintf("the match reaches %q", strings.ReplaceAll(cue, "_", " "))
	}
	return event
}

// Channel names a device/channel.
func (d Describer) Channel(text string) string {
	ref, err := ParseRef(text)
	if err != nil {
		return text
	}
	name, channelName := d.DeviceNames[ref.Device], ref.Channel
	manifest := d.Manifests[ref.Device]
	if name == "" && manifest != nil {
		name = manifest.Name
	}
	if name == "" {
		name = ref.Device
	}
	if channel := manifest.Channel(ref.Channel); channel != nil {
		channelName = channel.DisplayName()
	}
	return name + ", " + channelName
}

var (
	inputExpression = regexp.MustCompile(`inputs\['([^']+)'\]\.([A-Za-z_]\w*)( == [01]\b)?`)
	phaseExpression = regexp.MustCompile(`\bphase == '([^']+)'`)
	notOnExpression = regexp.MustCompile(`not \(([^()]*) is on\)`)
	wordExpressions = strings.NewReplacer(
		"match_state == 'running'", "a match is running", "match_state != 'running'", "no match is running",
		" && ", " and ", " || ", " or ", "!stopped", "no stop is pressed", "!(", "not (",
		"match_remaining", "the seconds left in the match", "own.score", "the alliance's score",
	)
)

// Expression says the common conditions in words, and leaves anything else as it is written.
func (d Describer) Expression(source string) string {
	if source == "stopped" {
		return "a stop is pressed"
	}
	text := inputExpression.ReplaceAllStringFunc(source, func(match string) string {
		parts := inputExpression.FindStringSubmatch(match)
		name := d.Channel(parts[1] + "/" + parts[2])
		switch parts[3] {
		case " == 1":
			return name + " is on"
		case " == 0":
			return name + " is off"
		}
		return name
	})
	text = phaseExpression.ReplaceAllStringFunc(text, func(match string) string {
		return "it is " + d.phase(phaseExpression.FindStringSubmatch(match)[1])
	})
	return notOnExpression.ReplaceAllString(wordExpressions.Replace(text), "$1 is off")
}

func seconds(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if value == 1 {
		return text + " second"
	}
	return text + " seconds"
}

// Trigger says when an automation starts.
func (d Describer) Trigger(trigger *Trigger) string {
	var words string
	switch {
	case trigger.Event != "":
		return "When " + d.Event(trigger.Event)
	case trigger.Hand:
		return "When a person presses its button"
	case trigger.Input != "":
		words = "When " + d.Channel(trigger.Input)
		switch trigger.Is {
		case IsPressed:
			words += " is on"
			if trigger.For == 0 {
				words = "When " + d.Channel(trigger.Input) + " turns on"
			}
		case IsReleased:
			words += " is off"
			if trigger.For == 0 {
				words = "When " + d.Channel(trigger.Input) + " turns off"
			}
		case IsCounted:
			words += " counts one"
		case IsRead:
			words += " reads something"
			if trigger.Text != "" {
				words = "When " + d.Channel(trigger.Input) + fmt.Sprintf(" reads %q", trigger.Text)
			}
		case IsAbove, IsBelow:
			words += " is " + trigger.Is
			if trigger.Than != nil {
				words += " " + strconv.FormatFloat(*trigger.Than, 'f', -1, 64)
			}
		}
	case trigger.Becomes != "":
		words = "As soon as " + d.Expression(trigger.Becomes)
	case trigger.Changes != "":
		words = "When this changes: " + d.Expression(trigger.Changes)
		switch trigger.To {
		case ChangesUp:
			words = "When this goes up: " + d.Expression(trigger.Changes)
		case ChangesDown:
			words = "When this goes down: " + d.Expression(trigger.Changes)
		}
	}
	if trigger.For > 0 {
		words += " for " + seconds(trigger.For)
	}
	return words
}

// Conditions says what else must be so, one line each.
func (d Describer) Conditions(rule *Automation) []string {
	lines := []string{}
	if len(rule.Phases) > 0 {
		names := make([]string, len(rule.Phases))
		for i, phase := range rule.Phases {
			names[i] = d.phase(phase)
		}
		lines = append(lines, "Only during "+strings.Join(names, ", "))
	}
	if rule.If != "" {
		lines = append(lines, "Only if "+d.Expression(rule.If))
	}
	if rule.While != "" {
		lines = append(lines, "Goes on only while "+d.Expression(rule.While))
	}
	if rule.Repeat > 1 {
		lines = append(lines, fmt.Sprintf("The steps are done %d times", rule.Repeat))
	}
	if rule.Cooldown > 0 {
		lines = append(lines, "At most once every "+seconds(rule.Cooldown))
	}
	if rule.DuringStop && rule.While != "stopped" {
		lines = append(lines, "Goes on while a stop is pressed")
	}
	return lines
}

// Step says what a step does.
func (d Describer) Step(step *Step) string {
	var words string
	switch {
	case step.Output != "":
		channel := d.Channel(step.Output)
		switch {
		case step.Play != "":
			return fmt.Sprintf("Play %q on %s", step.Play, channel)
		case step.Text != "":
			words = fmt.Sprintf("Show %q on %s", step.Text, channel)
		case step.Look != nil && step.Look.P == device.PatternBlink && step.Level != "":
			words = "Blink " + channel
		case step.Level == "1":
			words = "Turn on " + channel
		case step.Level == "0":
			words = "Keep off " + channel
		case step.Level != "":
			words = "Set " + channel + " to " + step.Level
		case step.Look != nil:
			pattern := step.Look.P
			if pattern == "" {
				pattern = device.PatternSolid
			}
			words = "Show " + pattern
			if len(step.Look.C) > 0 {
				colours := strings.Join(step.Look.C, ", ")
				words += " " + strings.ReplaceAll(colours, "alliance", "in the alliance's colour")
			}
			words += " on " + channel
		}
		if step.Stay {
			return words + " until this ends"
		}
	case step.Sound != "":
		return fmt.Sprintf("Play the sound %q on the audience display", step.Sound)
	case step.Field != "":
		words = FieldActionWords(step.Field)
		return strings.ToUpper(words[:1]) + words[1:]
	case step.Say != "":
		return "Tell the scorekeeper: " + step.Say
	case step.Wait:
		words = "Wait"
	}
	switch {
	case step.Until != "":
		words += " until " + d.Expression(step.Until) + ", at most " + seconds(step.For)
	case step.For > 0:
		words += " for " + seconds(step.For)
	}
	return words
}
