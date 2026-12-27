// Field automation recipes: small YAML files that turn a few answers (which sensor, which score element, which
// alliance) into Galaxia input bindings. Galaxia already counts, times and stops from devices; a recipe saves
// writing the binding by hand. The built-in recipes are written to an "automations" folder beside the app on first
// start, and any file added there becomes a new card.

package fieldctl

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"go.yaml.in/yaml/v3"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

//go:embed recipes/*
var builtInRecipes embed.FS

// Recipe is one kind of automation.
type Recipe struct {
	Id          string `yaml:"-" json:"id"`
	Title       string `yaml:"title" json:"title"`
	Icon        string `yaml:"icon" json:"icon"`
	Description string `yaml:"description" json:"description"`
	Needs       []Need `yaml:"needs" json:"needs"`
	// The input bindings, as YAML with Go template fields for the answers.
	Inputs yaml.Node `yaml:"inputs" json:"-"`
	source string
}

// Need is one question a recipe asks.
type Need struct {
	Id    string `yaml:"id" json:"id"`
	Kind  string `yaml:"kind" json:"kind"` // device_channel, score_element, alliance, station, phases, choice, number
	Label string `yaml:"label" json:"label"`
	// Channel types for device_channel, element types for score_element.
	Types    []string `yaml:"types,omitempty" json:"types"`
	Choices  []string `yaml:"choices,omitempty" json:"choices"`
	Optional bool     `yaml:"optional,omitempty" json:"optional"`
	// Safety asks for a safety channel, a circuit that is closed until somebody presses the button.
	Safety bool `yaml:"safety,omitempty" json:"safety"`
}

// InstallRecipes writes the built-in recipes into dir, leaving any David has changed.
func InstallRecipes(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, _ := builtInRecipes.ReadDir("recipes")
	for _, entry := range entries {
		target := filepath.Join(dir, entry.Name())
		if _, err := os.Stat(target); err == nil {
			continue
		}
		data, _ := builtInRecipes.ReadFile("recipes/" + entry.Name())
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// LoadRecipes reads every recipe in dir (or the built-in ones, with an empty dir). A broken file is reported and
// skipped, so one typo does not hide the others.
func LoadRecipes(dir string) ([]*Recipe, []error) {
	var fsys fs.FS = os.DirFS(dir)
	root := "."
	if dir == "" {
		fsys, root = builtInRecipes, "recipes"
	}
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return nil, []error{err}
	}
	var recipes []*Recipe
	var problems []error
	for _, entry := range entries {
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if entry.IsDir() || extension != ".yaml" && extension != ".yml" {
			continue
		}
		data, err := fs.ReadFile(fsys, filepath.ToSlash(filepath.Join(root, entry.Name())))
		if err != nil {
			problems = append(problems, err)
			continue
		}
		recipe, err := ParseRecipe(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), data)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", entry.Name(), err))
			continue
		}
		recipes = append(recipes, recipe)
	}
	sort.Slice(recipes, func(i, j int) bool { return recipes[i].Title < recipes[j].Title })
	return recipes, problems
}

func ParseRecipe(id string, data []byte) (*Recipe, error) {
	recipe := &Recipe{Id: id}
	// The inputs hold template fields, which are not YAML until filled in, so they are read as text.
	text := string(data)
	index := strings.Index(text, "\ninputs:")
	if index < 0 {
		return nil, fmt.Errorf("no inputs")
	}
	if err := yaml.Unmarshal([]byte(text[:index]), recipe); err != nil {
		return nil, err
	}
	recipe.source = text[index+1:]
	if recipe.Title == "" {
		return nil, fmt.Errorf("no title")
	}
	if _, err := recipe.template(); err != nil {
		return nil, err
	}
	return recipe, nil
}

func (recipe *Recipe) template() (*template.Template, error) {
	return template.New(recipe.Id).Option("missingkey=zero").Funcs(template.FuncMap{
		"join":  strings.Join,
		"lower": strings.ToLower,
		"upper": strings.ToUpper,
	}).Parse(recipe.source)
}

// ChannelRef is a chosen device channel.
type ChannelRef struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Type    string `json:"type"`
}

// Render fills in the recipe with the answers and returns the bindings, adjusted to each score element's scope.
func (recipe *Recipe) Render(answers map[string]any, game *gamedef.Game) ([]*device.InputBinding, error) {
	values := map[string]any{}
	for _, need := range recipe.Needs {
		answer, ok := answers[need.Id]
		if !ok || answer == nil || answer == "" {
			if !need.Optional {
				return nil, fmt.Errorf("%s is not chosen", need.Label)
			}
			continue
		}
		switch need.Kind {
		case "device_channel":
			ref, ok := answer.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s: choose a device channel", need.Label)
			}
			if need.Safety && ref["safety"] != true {
				return nil, fmt.Errorf("%s: choose a safety channel, whose button is normally closed: with any other "+
					"input a broken wire looks like a button nobody presses", need.Label)
			}
			values[need.Id] = map[string]any{"device": ref["device"], "channel": ref["channel"], "type": ref["type"]}
		case "phases":
			list, _ := answer.([]any)
			var phases []string
			for _, item := range list {
				phases = append(phases, fmt.Sprint(item))
			}
			if len(phases) > 0 {
				values[need.Id] = phases
			}
		default:
			values[need.Id] = answer
		}
	}
	tmpl, err := recipe.template()
	if err != nil {
		return nil, err
	}
	var text bytes.Buffer
	if err = tmpl.Execute(&text, values); err != nil {
		return nil, err
	}
	var document struct {
		Inputs []*device.InputBinding `yaml:"inputs"`
	}
	if err = yaml.Unmarshal(text.Bytes(), &document); err != nil {
		return nil, fmt.Errorf("the recipe made YAML that does not read: %w", err)
	}
	for _, input := range document.Inputs {
		input.ID = bindingIdPattern(input.ID)
		if input.Action.Score == "" || game == nil {
			continue
		}
		var element *gamedef.Element
		for _, candidate := range game.Elements {
			if candidate.ID == input.Action.Score {
				element = candidate
			}
		}
		if element == nil {
			return nil, fmt.Errorf("the game has no element %q", input.Action.Score)
		}
		switch element.Scope {
		case "field":
			input.Action.Alliance = ""
		case "robot":
			robot, _ := strconv.Atoi(fmt.Sprint(answers["robot"]))
			if robot < 1 {
				return nil, fmt.Errorf("%s is counted per robot: choose the robot", element.Name)
			}
			input.Action.Robot = robot
		}
	}
	return document.Inputs, nil
}

// bindingIdPattern keeps a binding id to what Galaxia accepts: letters, digits, dots, dashes and underscores.
func bindingIdPattern(id string) string {
	var builder strings.Builder
	for _, r := range id {
		if r < 128 && (r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' ||
			r >= 'A' && r <= 'Z') {
			builder.WriteRune(r)
		} else {
			builder.WriteRune('-')
		}
	}
	id = builder.String()
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}

// AutomationOptions is what the recipe forms choose from, read from the running FMS.
type AutomationOptions struct {
	Game      string            `json:"game"`
	GameName  string            `json:"gameName"`
	Profile   string            `json:"profile"`
	Channels  []ChannelOption   `json:"channels"`
	Elements  []ElementOption   `json:"elements"`
	Alliances []NamedOption     `json:"alliances"`
	Phases    []NamedOption     `json:"phases"`
	Stations  []string          `json:"stations"`
	Robots    int               `json:"robots"`
	Existing  []ExistingBinding `json:"existing"`
}

type ChannelOption struct {
	Device     string `json:"device"`
	DeviceName string `json:"deviceName"`
	Channel    string `json:"channel"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Online     bool   `json:"online"`
	Safety     bool   `json:"safety"`
}

type ElementOption struct {
	Id    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Scope string `json:"scope"`
}

type NamedOption struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type ExistingBinding struct {
	Id      string `json:"id"`
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Summary string `json:"summary"`
}

// LoadAutomationOptions asks the FMS for its devices, bindings and game.
func LoadAutomationOptions(ctx context.Context, fms *Fms) (*AutomationOptions, *gamedef.Game, error) {
	devices, err := fms.Devices(ctx)
	if err != nil {
		return nil, nil, err
	}
	options := &AutomationOptions{Game: devices.Game, Profile: devices.Profile, Stations: []string{}}
	for _, info := range devices.Devices {
		if info.State != "approved" || info.Manifest == nil {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			if channel.Dir != "in" {
				continue
			}
			options.Channels = append(options.Channels, ChannelOption{
				Device: info.ID, DeviceName: nonEmpty(info.Name, info.ID), Channel: channel.ID,
				Name: nonEmpty(channel.Name, channel.ID), Type: channel.Type, Online: info.Online, Safety: channel.Safety,
			})
		}
	}
	bindings, err := fms.Bindings(ctx)
	if err == nil {
		options.Stations = bindings.Stations
		if bindings.Set != nil {
			for _, input := range bindings.Set.Inputs {
				summary := input.Action.Field
				if input.Action.Score != "" {
					summary = input.Action.Op + " " + input.Action.Score
					if input.Action.Alliance != "" {
						summary += " (" + input.Action.Alliance + ")"
					}
				} else if input.Action.Station != "" {
					summary += " " + input.Action.Station
				}
				options.Existing = append(options.Existing, ExistingBinding{
					Id: input.ID, Device: input.Device, Channel: input.Channel, Summary: summary,
				})
			}
		}
	}
	game, err := fms.Game(ctx, devices.Game)
	if err != nil {
		return options, nil, err
	}
	options.GameName = game.Name
	options.Robots = game.Alliances.Size
	for _, element := range game.Elements {
		if !element.EditableBy("device") {
			continue
		}
		options.Elements = append(options.Elements, ElementOption{
			Id: element.ID, Name: nonEmpty(element.Name, element.ID), Type: element.Type, Scope: element.Scope,
		})
	}
	for _, alliance := range game.Alliances.List {
		options.Alliances = append(options.Alliances, NamedOption{Id: alliance.ID, Name: nonEmpty(alliance.Name,
			alliance.ID)})
	}
	for _, phase := range game.Match.Phases {
		options.Phases = append(options.Phases, NamedOption{Id: phase.ID, Name: nonEmpty(phase.Name, phase.ID)})
	}
	return options, game, nil
}
