// What an automation shows on an output for a moment: compiled once, worked out again while it lasts.

package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/rules"
	"math"
	"strings"
	"time"
)

// ShowSpec is what to show on an output. Which field applies depends on the type of its channel: Level (a number or an
// expression) for digital, relay and pwm, with a Look that blinks if wanted; Look for led_strip; Text for display, with
// expressions between braces; Play for sound.
type ShowSpec struct {
	Level string
	Look  *Look
	Text  string
	Play  string
}

// Show is a compiled ShowSpec.
type Show struct {
	channelType string
	level       *rules.Program
	look        *compiledLook
	text        []textPart
	play        string
}

type textPart struct {
	plain   string
	program *rules.Program
}

// CompileShow checks what is to be shown on a channel of the given type ("" for a device that has not been seen yet)
// for an alliance ("" for none) and compiles it. It returns everything wrong with it.
func CompileShow(
	channelType string, spec ShowSpec, game *gamedef.Game, stations []string, alliance string,
) (*Show, []string) {
	var problems []string
	c := &compiler{game: game, set: &compiledSet{}}
	roots := outputRoots(game, stations, alliance != "")
	compileExpr := func(what, src string) *rules.Program {
		if src == "" {
			return nil
		}
		program, err := rules.Compile(src, roots, rules.Options{})
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s %q: %v", what, src, err))
			return nil
		}
		return program
	}
	show := &Show{channelType: channelType, play: spec.Play}
	if show.channelType == "" {
		switch {
		case spec.Play != "":
			show.channelType = TypeSound
		case spec.Text != "":
			show.channelType = TypeDisplay
		case spec.Level != "":
			show.channelType = TypeDigital
		case spec.Look != nil:
			show.channelType = TypeLEDStrip
		}
	}
	blinks := spec.Look != nil && spec.Look.P == PatternBlink
	wants, given := "", true
	switch show.channelType {
	case TypeDigital, TypeRelay, TypePWM:
		if spec.Level == "" && blinks {
			spec.Level = "1"
		}
		if spec.Level == "" || (spec.Look != nil && !blinks) || spec.Text != "" || spec.Play != "" {
			wants, given = "a level (1 for on), and at most a look that blinks", false
		}
	case TypeLEDStrip:
		if spec.Look == nil || spec.Level != "" || spec.Text != "" || spec.Play != "" {
			wants, given = "a look", false
		}
	case TypeDisplay:
		if spec.Text == "" || spec.Look != nil || spec.Level != "" || spec.Play != "" {
			wants, given = "a text", false
		}
	case TypeSound:
		if spec.Play == "" || spec.Look != nil || spec.Level != "" || spec.Text != "" {
			wants, given = "a sound to play", false
		}
	default:
		return nil, []string{"it does not say what to show"}
	}
	if !given {
		return nil, []string{fmt.Sprintf("a %s output takes %s", show.channelType, wants)}
	}
	show.level = compileExpr("level", spec.Level)
	show.look = c.look("", "look", spec.Look, alliance, compileExpr)
	for _, problem := range c.set.problems {
		problems = append(problems, problem.Message)
	}
	rest := spec.Text
	for rest != "" {
		before, after, found := strings.Cut(rest, "{")
		if before != "" {
			show.text = append(show.text, textPart{plain: before})
		}
		if !found {
			break
		}
		source, end, closed := strings.Cut(after, "}")
		if !closed || strings.TrimSpace(source) == "" {
			problems = append(problems, "text: between { and } goes the value to show")
			break
		}
		show.text = append(show.text, textPart{program: compileExpr("text", source)})
		rest = end
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return show, nil
}

// Sources returns the expressions it reads.
func (show *Show) Sources() []string {
	var sources []string
	add := func(program *rules.Program) {
		if program != nil {
			sources = append(sources, program.Source)
		}
	}
	add(show.level)
	if show.look != nil {
		add(show.look.v)
		for _, segment := range show.look.segments {
			add(segment.v)
		}
	}
	for _, part := range show.text {
		add(part.program)
	}
	return sources
}

// Command works out what is shown, elapsed after it began.
func (show *Show) Command(eval func(*rules.Program) (any, error), elapsed time.Duration) (*Command, error) {
	switch show.channelType {
	case TypeSound:
		return &Command{Play: show.play, Transient: true}, nil
	case TypeLEDStrip:
		return show.look.command(eval)
	case TypeDisplay:
		var text strings.Builder
		for _, part := range show.text {
			if part.program == nil {
				text.WriteString(part.plain)
				continue
			}
			value, err := eval(part.program)
			if err != nil {
				return nil, err
			}
			if n, ok := value.(float64); ok {
				value = math.Round(n*100) / 100
			}
			fmt.Fprint(&text, value)
		}
		shown := text.String()
		return &Command{Text: &shown}, nil
	}
	value, err := eval(show.level)
	if err != nil {
		return nil, err
	}
	level, ok := rules.ToNumber(value)
	if !ok || math.IsNaN(level) {
		return nil, fmt.Errorf("the level gave %v, which is not a number", value)
	}
	if level = math.Max(0, math.Min(1, level)); show.channelType != TypePWM && level != 0 {
		level = 1
	}
	pausing := false
	if show.look != nil {
		period := time.Duration(show.look.look.Ms) * time.Millisecond
		if period <= 0 {
			period = defaultBlinkPeriod
		}
		if elapsed%period >= period/2 {
			level, pausing = 0, level != 0
		}
	}
	return &Command{V: number(level), Pausing: pausing}, nil
}

// CheckEvent checks that a match event is one of the device package's, or of the game's phases and cues.
func CheckEvent(game *gamedef.Game, event string) error {
	return (&compiler{game: game}).checkEvent(event)
}
