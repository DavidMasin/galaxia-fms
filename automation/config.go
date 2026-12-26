// Package automation runs what the field does by itself: when something happens (the match reaches a phase, a sensor is
// pressed, a person taps a button), it does a list of steps on the field's devices. It is data, stored per game and
// field profile and exchanged as YAML.
//
// Nothing here is part of a safety function. Stops are handled by the device manager and the arena, which also hold
// every moving part still when it must be (device/motion.go), whatever an automation asks for. An automation can never
// start a match, press the start button or commit a score.
package automation

import (
	"bytes"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"go.yaml.in/yaml/v3"
	"strings"
)

// Config is everything set up on the Automation page for one game and field profile. The automations belong to the
// game, except those marked for every game. The rest belongs to the field and is the same in every game: a motor is as
// dangerous in the next game as in this one.
type Config struct {
	// Paused stops every automation from starting. Field checks and the guards of the moving parts go on.
	Paused      bool          `yaml:"paused,omitempty" json:"paused"`
	Automations []*Automation `yaml:"automations,omitempty" json:"automations"`
	MovingParts []*MovingPart `yaml:"moving_parts,omitempty" json:"movingParts"`
	Checks      []*Check      `yaml:"checks,omitempty" json:"checks"`
}

// Automation is one rule: when this happens, do these steps.
type Automation struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name,omitempty" json:"name"`
	Off  bool   `yaml:"off,omitempty" json:"off,omitempty"`
	// EveryGame keeps it for every game played on this field, not only the one it was made in.
	EveryGame bool    `yaml:"every_game,omitempty" json:"every_game,omitempty"`
	Alliance  string  `yaml:"alliance,omitempty" json:"alliance,omitempty"` // Sets "own" and the colour "alliance".
	When      Trigger `yaml:"when" json:"when"`
	// Button puts a button for it on the Field control page, whatever else starts it.
	Button bool     `yaml:"button,omitempty" json:"button,omitempty"`
	Phases []string `yaml:"phases,omitempty,flow" json:"phases,omitempty"` // Empty means any time.
	If     string   `yaml:"if,omitempty" json:"if,omitempty"`              // Starts only if true.
	While  string   `yaml:"while,omitempty" json:"while,omitempty"`        // Ends as soon as it is not true.
	// Again says what happens when it is started while it runs: AgainRestart (the default) or AgainIgnore.
	Again    string  `yaml:"again,omitempty" json:"again,omitempty"`
	Cooldown float64 `yaml:"cooldown,omitempty" json:"cooldown,omitempty"` // Seconds between one start and the next.
	Repeat   int     `yaml:"repeat,omitempty" json:"repeat,omitempty"`     // How many times the steps are done.
	// DuringStop lets it start, and go on, while a stop is pressed: a warning light, say. Moving parts stay still.
	DuringStop bool   `yaml:"during_stop,omitempty" json:"during_stop,omitempty"`
	Steps      []Step `yaml:"steps" json:"steps"`
}

// What happens when an automation is started while it runs.
const (
	AgainRestart = "restart"
	AgainIgnore  = "ignore"
)

// Trigger is what starts an automation: exactly one of Event, Input, Becomes, Changes and Hand.
type Trigger struct {
	Event string `yaml:"event,omitempty" json:"event,omitempty"`
	// Input is a device's input, as device/channel, and Is what happens on it.
	Input  string   `yaml:"input,omitempty" json:"input,omitempty"`
	Is     string   `yaml:"is,omitempty" json:"is,omitempty"`
	Than   *float64 `yaml:"than,omitempty" json:"than,omitempty"`     // For above and below.
	Margin float64  `yaml:"margin,omitempty" json:"margin,omitempty"` // How far back it must go before it counts again.
	Text   string   `yaml:"text,omitempty" json:"text,omitempty"`     // For read: only this text.
	// Person says that the input is a button a person presses, not a sensor. Between matches a moving part moves only
	// when a person started the automation.
	Person bool `yaml:"person,omitempty" json:"person,omitempty"`
	// Becomes is an expression that turns true, and Changes one whose value changes, To: up, down or any.
	Becomes string `yaml:"becomes,omitempty" json:"becomes,omitempty"`
	Changes string `yaml:"changes,omitempty" json:"changes,omitempty"`
	To      string `yaml:"to,omitempty" json:"to,omitempty"`
	// For is how many seconds an input or Becomes must stay so first.
	For  float64 `yaml:"for,omitempty" json:"for,omitempty"`
	Hand bool    `yaml:"hand,omitempty" json:"hand,omitempty"` // Only a person starts it.
}

// What can happen on an input.
const (
	IsPressed  = device.InputPressed
	IsReleased = device.InputReleased
	IsCounted  = device.InputCounted
	IsRead     = device.InputRead
	IsAbove    = "above"
	IsBelow    = "below"
)

// Which change of a value starts an automation.
const (
	ChangesUp   = "up"
	ChangesDown = "down"
	ChangesAny  = "any"
)

// Events beside the match events of the device package.
const (
	EventMatchLoaded  = "match.loaded"
	EventFieldReset   = "field.reset"
	EventVolunteers   = "field.volunteers"
	EventFieldClosed  = "field.closed"
	EventStopPressed  = "stop.pressed"
	EventStopReleased = "stop.released"
)

// Step is one thing an automation does: exactly one of Output, Sound, Field, Say and Wait.
type Step struct {
	// Output is a device's output, as device/channel, with what it shows: a Level (a number or an expression) for a
	// digital, relay or pwm output, a Look for LEDs, a Text for a display (an expression between braces is filled
	// in), and what to Play for a sound output.
	Output string       `yaml:"output,omitempty" json:"output,omitempty"`
	Level  string       `yaml:"level,omitempty" json:"level,omitempty"`
	Look   *device.Look `yaml:"look,omitempty" json:"look,omitempty"`
	Text   string       `yaml:"text,omitempty" json:"text,omitempty"`
	Play   string       `yaml:"play,omitempty" json:"play,omitempty"`
	// Stay keeps the output so until the automation ends, instead of For some seconds or Until something is true.
	Stay bool `yaml:"stay,omitempty" json:"stay,omitempty"`

	Sound string `yaml:"sound,omitempty" json:"sound,omitempty"` // Played by the audience display.
	Field string `yaml:"field,omitempty" json:"field,omitempty"`
	Say   string `yaml:"say,omitempty" json:"say,omitempty"` // Shown on Match Play and the Field control page.
	Wait  bool   `yaml:"wait,omitempty" json:"wait,omitempty"`

	For float64 `yaml:"for,omitempty" json:"for,omitempty"` // Seconds. With Until, the longest it may take.
	// Until ends the step when it turns true. Late says what happens if it has not after For seconds: LateStop (the
	// default) ends the automation and says so, LateGoOn goes on with the next step.
	Until string `yaml:"until,omitempty" json:"until,omitempty"`
	Late  string `yaml:"late,omitempty" json:"late,omitempty"`
	// Together does the step at the same time as the one before it, not after it.
	Together bool `yaml:"together,omitempty" json:"together,omitempty"`
}

const (
	LateStop = "stop"
	LateGoOn = "go_on"
)

// What an automation can have the field do. Starting a match, pressing the start button and committing a score are
// not among them, and never will be: a person does those.
const (
	DoFieldReset  = "field_reset"
	DoVolunteers  = "volunteers"
	DoFieldClosed = "field_closed"
	DoAbortMatch  = "abort_match"
	DoNextMatch   = "next_match"
	DoStopMoving  = "stop_moving"
)

// FieldActions are what an automation can have the field do, in the order the page offers them.
var FieldActions = []string{
	DoVolunteers, DoFieldReset, DoFieldClosed, DoNextMatch, DoStopMoving, DoAbortMatch,
}

// MovingPart is how an output that moves something is guarded. See device.MovingPart.
type MovingPart struct {
	Output    string   `yaml:"output" json:"output"`
	Name      string   `yaml:"name,omitempty" json:"name"`
	During    string   `yaml:"during,omitempty" json:"during,omitempty"`
	MaxOn     float64  `yaml:"max_on,omitempty" json:"max_on,omitempty"`   // Seconds.
	MinOff    float64  `yaml:"min_off,omitempty" json:"min_off,omitempty"` // Seconds.
	OnStop    string   `yaml:"on_stop,omitempty" json:"on_stop,omitempty"`
	NeverWith []string `yaml:"never_with,omitempty,flow" json:"never_with,omitempty"`
}

// Check is something that must be so before a match can start, such as the field gate being closed.
type Check struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name,omitempty" json:"name"`
	Off  bool   `yaml:"off,omitempty" json:"off,omitempty"`
	That string `yaml:"that" json:"that"`                   // What must be true.
	Say  string `yaml:"say,omitempty" json:"say,omitempty"` // What is wrong when it is not.
	// OnlyWarn shows it without keeping the match from starting.
	OnlyWarn bool `yaml:"only_warn,omitempty" json:"only_warn,omitempty"`
}

// ParseConfig reads a configuration from YAML. Unknown keys are errors, so that a typo is reported, not ignored.
func ParseConfig(data []byte) (*Config, error) {
	config := new(Config)
	if len(bytes.TrimSpace(data)) == 0 {
		return config, nil
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(config); err != nil {
		return nil, fmt.Errorf("the automations are not valid: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	for i, rule := range config.Automations {
		if rule == nil {
			return nil, fmt.Errorf("the automations are not valid: automation %d is empty", i+1)
		}
	}
	for i, part := range config.MovingParts {
		if part == nil {
			return nil, fmt.Errorf("the automations are not valid: moving part %d is empty", i+1)
		}
	}
	for i, check := range config.Checks {
		if check == nil {
			return nil, fmt.Errorf("the automations are not valid: check %d is empty", i+1)
		}
	}
	return config, nil
}

// YAML returns the configuration as the Automation page exports it.
func (config *Config) YAML() ([]byte, error) {
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(config); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// Clone returns a deep copy.
func (config *Config) Clone() *Config {
	data, err := config.YAML()
	if err != nil {
		return &Config{}
	}
	clone, err := ParseConfig(data)
	if err != nil {
		return &Config{}
	}
	return clone
}

// Automation returns the automation with the given id, or nil.
func (config *Config) Automation(id string) *Automation {
	for _, rule := range config.Automations {
		if rule.ID == id {
			return rule
		}
	}
	return nil
}

// Title is what the automation is called on the pages.
func (rule *Automation) Title() string {
	if rule.Name != "" {
		return rule.Name
	}
	return rule.ID
}

// Title is what the check is called on the pages.
func (check *Check) Title() string {
	if check.Name != "" {
		return check.Name
	}
	return check.ID
}

// parseRef reads a device/channel.
func parseRef(text string) (device.ChannelRef, error) {
	id, channel, found := strings.Cut(text, "/")
	if !found || !device.ValidDeviceID(id) || !device.ValidChannelID(channel) {
		return device.ChannelRef{}, fmt.Errorf("%q is not device/channel", text)
	}
	return device.ChannelRef{Device: id, Channel: channel}, nil
}
