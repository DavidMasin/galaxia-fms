// Ready-made automations: a few questions (which lamp, which switch, how long) turned into automations, field checks
// and moving parts, which can then be changed like any other. Each is a YAML file in templates/ whose config is a Go
// template over the answers.

package automation

import (
	"bytes"
	"embed"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"go.yaml.in/yaml/v3"
	"math"
	"slices"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/*.yaml
var templateFiles embed.FS

// Template is one ready-made automation.
type Template struct {
	ID          string  `yaml:"-" json:"id"`
	Title       string  `yaml:"title" json:"title"`
	Group       string  `yaml:"group" json:"group"`
	Description string  `yaml:"description" json:"description"`
	Moving      string  `yaml:"moving,omitempty" json:"moving,omitempty"` // The field whose output will move something.
	Fields      []Field `yaml:"fields" json:"fields"`
	body        *template.Template
}

// Field is one question a template asks.
type Field struct {
	ID       string   `yaml:"id" json:"id"`
	Kind     string   `yaml:"kind" json:"kind"` // output, input, number, text, sound, event or alliance.
	Label    string   `yaml:"label" json:"label"`
	Types    []string `yaml:"types,omitempty" json:"types,omitempty"` // Channel types, for an output or input.
	Default  string   `yaml:"default,omitempty" json:"default,omitempty"`
	Min      float64  `yaml:"min,omitempty" json:"min,omitempty"`
	Max      float64  `yaml:"max,omitempty" json:"max,omitempty"`
	Optional bool     `yaml:"optional,omitempty" json:"optional,omitempty"`
}

var templateGroups = []string{
	"Lights and sounds", "During the match", "Moving parts", "Before the match", "After the match", "Watching over it",
}

// Templates returns every ready-made automation, by group.
func Templates() ([]*Template, error) {
	entries, err := templateFiles.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	var templates []*Template
	for _, entry := range entries {
		data, err := templateFiles.ReadFile("templates/" + entry.Name())
		if err != nil {
			return nil, err
		}
		parsed, err := parseTemplate(strings.TrimSuffix(entry.Name(), ".yaml"), string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		templates = append(templates, parsed)
	}
	slices.SortStableFunc(templates, func(a, b *Template) int {
		return slices.Index(templateGroups, a.Group) - slices.Index(templateGroups, b.Group)
	})
	return templates, nil
}

func parseTemplate(id, source string) (*Template, error) {
	// What follows config: is not YAML until the answers are filled in.
	head, body, found := strings.Cut(source, "\nconfig:\n")
	if !found {
		return nil, fmt.Errorf("it has no config")
	}
	parsed := &Template{ID: id}
	decoder := yaml.NewDecoder(strings.NewReader(head))
	decoder.KnownFields(true)
	if err := decoder.Decode(parsed); err != nil {
		return nil, err
	}
	if !slices.Contains(templateGroups, parsed.Group) {
		return nil, fmt.Errorf("there is no group %q", parsed.Group)
	}
	var err error
	parsed.body, err = template.New(id).Option("missingkey=error").Funcs(
		template.FuncMap{
			"name": func(string) string { return "" }, "on": func(string) string { return "" },
			"lit": func(string, string, int) string { return "" },
		},
	).Parse(body)
	return parsed, err
}

// Fill turns the answers into configuration, to be added to what there is. words names the devices.
func (t *Template) Fill(answers map[string]string, words Describer) (*Config, error) {
	values := make(map[string]any)
	for _, field := range t.Fields {
		answer := strings.TrimSpace(answers[field.ID])
		if answer == "" {
			answer = field.Default
		}
		if answer == "" {
			if !field.Optional {
				return nil, fmt.Errorf("%s: choose something", field.Label)
			}
			values[field.ID] = ""
			continue
		}
		if err := field.check(answer, words); err != nil {
			return nil, fmt.Errorf("%s: %w", field.Label, err)
		}
		values[field.ID] = answer
	}
	body, err := t.body.Clone()
	if err != nil {
		return nil, err
	}
	body.Funcs(template.FuncMap{
		"name": func(ref string) string { return plain(words.Channel(ref)) }, "on": words.inputOn,
		"lit": words.lit,
	})
	var text bytes.Buffer
	if err = body.Execute(&text, values); err != nil {
		return nil, err
	}
	return ParseConfig(text.Bytes())
}

func (field *Field) check(answer string, words Describer) error {
	switch field.Kind {
	case "output", "input":
		ref, err := ParseRef(answer)
		if err != nil {
			return err
		}
		dir := map[string]string{"output": device.DirOut, "input": device.DirIn}[field.Kind]
		if channel := words.Manifests[ref.Device].Channel(ref.Channel); channel != nil &&
			(channel.Dir != dir || !slices.Contains(field.Types, channel.Type)) {
			return fmt.Errorf("%s cannot be used for this", ref)
		}
	case "number":
		value, err := strconv.ParseFloat(answer, 64)
		if err != nil || math.IsNaN(value) || value < field.Min || (field.Max > 0 && value > field.Max) {
			return fmt.Errorf("a number from %g to %g", field.Min, field.Max)
		}
	case "event", "sound", "alliance":
		if !eventPattern.MatchString(answer) {
			return fmt.Errorf("%q cannot be used", answer)
		}
	case "text":
		if plain(answer) != answer {
			return fmt.Errorf("leave out quotes, braces and backslashes")
		}
	}
	return nil
}

// plain leaves out of a name what would mean something in YAML or between the quotes of a template.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune("\"\\{}", r) {
			return -1
		}
		return r
	}, text)
}

// inputOn is the expression for a digital input being on; for a safety channel, whose circuit is closed at rest, on is
// open.
func (d Describer) inputOn(text string) string {
	ref, err := ParseRef(text)
	if err != nil {
		return "false"
	}
	value := 1
	if channel := d.Manifests[ref.Device].Channel(ref.Channel); channel != nil && channel.Safety {
		value = 0
	}
	return fmt.Sprintf("inputs['%s'].%s == %d", ref.Device, ref.Channel, value)
}

// lit is what a step says to light a lamp, or an LED strip in a colour; with blinkMs it blinks.
func (d Describer) lit(text, colour string, blinkMs int) string {
	look := "p: solid"
	if blinkMs > 0 {
		look = fmt.Sprintf("p: blink, ms: %d", blinkMs)
	}
	if ref, err := ParseRef(text); err == nil {
		channel := d.Manifests[ref.Device].Channel(ref.Channel)
		if channel != nil && channel.Type == device.TypeLEDStrip {
			return fmt.Sprintf("look: { %s, c: [%q] }", look, colour)
		}
	}
	if blinkMs > 0 {
		return `level: "1", look: { ` + look + " }"
	}
	return `level: "1"`
}

// AddTemplate adds what a template makes of the answers to a profile. An output that will move something becomes a
// moving part, unless it is one already: how it is guarded is not changed behind anyone's back. It returns the ids of
// the automations added.
func (e *Engine) AddTemplate(
	game *gamedef.Game, profile, id string, answers map[string]string,
) ([]string, Problems, error) {
	templates, err := Templates()
	if err != nil {
		return nil, nil, err
	}
	index := slices.IndexFunc(templates, func(t *Template) bool { return t.ID == id })
	if index < 0 {
		return nil, nil, fmt.Errorf("there is no ready-made automation %q", id)
	}
	added, err := templates[index].Fill(answers, e.Words(game))
	if err != nil {
		return nil, nil, err
	}
	var ids []string
	problems, err := e.Change(game, profile, func(config *Config) (string, string, error) {
		ids = nil
		for _, part := range added.MovingParts {
			if !slices.ContainsFunc(config.MovingParts, func(other *MovingPart) bool {
				return other.Output == part.Output
			}) {
				config.MovingParts = append(config.MovingParts, part)
			}
		}
		for _, rule := range added.Automations {
			rule.ID = freeID(rule.ID, func(id string) bool { return config.Automation(id) != nil })
			config.Automations = append(config.Automations, rule)
			ids = append(ids, rule.ID)
		}
		for _, check := range added.Checks {
			check.ID = freeID(check.ID, func(id string) bool {
				return slices.ContainsFunc(config.Checks, func(other *Check) bool { return other.ID == id })
			})
			config.Checks = append(config.Checks, check)
		}
		// What was added is checked by itself: a mistake elsewhere does not keep it out.
		return "", "", Validate(added, e.environment(game)).Err()
	})
	return ids, problems, err
}

// Words returns what turns automations into sentences with the names of the devices there are.
func (e *Engine) Words(game *gamedef.Game) Describer {
	words := Describer{Game: game, Manifests: map[string]*device.Manifest{}, DeviceNames: map[string]string{}}
	for _, info := range e.devices.Devices() {
		words.Manifests[info.ID], words.DeviceNames[info.ID] = info.Manifest, info.Name
	}
	return words
}
