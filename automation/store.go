// Reading and changing the stored configuration, for any field profile. A change to the active profile is in force when
// the call returns.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"gopkg.in/yaml.v3"
	"slices"
	"strings"
)

// everyGame is the game id that what belongs to the field, whatever is played on it, is stored under.
const everyGame = ""

// read reads the stored configuration of a profile for a game. The caller holds storeMu.
func (e *Engine) read(game *gamedef.Game, profile string) (*Config, error) {
	record, err := e.db.GetFieldProfileByName(profile)
	if err != nil || record == nil {
		return &Config{}, err
	}
	part := func(gameID string) (*Config, error) {
		set, err := e.db.GetAutomationSet(gameID, record.Id)
		if err != nil || set == nil {
			return &Config{}, err
		}
		return ParseConfig([]byte(set.Yaml))
	}
	config, err := part(everyGame)
	if err != nil {
		return nil, err
	}
	own, err := part(game.ID)
	if err != nil {
		return nil, err
	}
	config.Automations = append(config.Automations, own.Automations...)
	return config, nil
}

// readParts reads only the moving parts of a profile, out of a configuration that has something else in it that cannot be
// read, such as a field of a newer Galaxia. The caller holds storeMu.
func (e *Engine) readParts(profile string) ([]*MovingPart, error) {
	record, err := e.db.GetFieldProfileByName(profile)
	if err != nil || record == nil {
		return nil, err
	}
	set, err := e.db.GetAutomationSet(everyGame, record.Id)
	if err != nil || set == nil {
		return nil, err
	}
	var config struct {
		MovingParts []*MovingPart `yaml:"moving_parts"`
	}
	if err = yaml.Unmarshal([]byte(set.Yaml), &config); err != nil {
		return nil, err
	}
	if slices.Contains(config.MovingParts, nil) {
		return nil, fmt.Errorf("a moving part is empty")
	}
	return config.MovingParts, nil
}

// write stores the configuration of a profile for a game. The caller holds storeMu.
func (e *Engine) write(game *gamedef.Game, profile string, config *Config) error {
	record, err := e.db.GetFieldProfileByName(profile)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("there is no field profile %q", profile)
	}
	shared, own := &Config{Paused: config.Paused, MovingParts: config.MovingParts, Checks: config.Checks}, &Config{}
	for _, rule := range config.Automations {
		if rule.EveryGame {
			shared.Automations = append(shared.Automations, rule)
		} else {
			own.Automations = append(own.Automations, rule)
		}
	}
	for gameID, part := range map[string]*Config{everyGame: shared, game.ID: own} {
		data, err := part.YAML()
		if err != nil {
			return err
		}
		if err = e.db.SaveAutomationSet(gameID, record.Id, string(data)); err != nil {
			return err
		}
	}
	return nil
}

// Load returns the configuration of a field profile for a game, and everything wrong with it.
func (e *Engine) Load(game *gamedef.Game, profile string) (*Config, Problems, error) {
	if game == nil {
		return nil, nil, fmt.Errorf("there is no active game")
	}
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	config, err := e.read(game, profile)
	if err != nil {
		return nil, nil, err
	}
	return config, Validate(config, e.environment(game)), nil
}

// Check returns everything wrong with a configuration, without storing it.
func (e *Engine) Check(game *gamedef.Game, config *Config) Problems {
	return Validate(config, e.environment(game))
}

// Change changes the stored configuration of a profile. change returns the kind and id of what it changed, which must
// have no errors for the change to be stored; with an empty kind nothing is checked, so that a configuration with a
// mistake in it can still be switched off or have things removed. The problems of the whole configuration are
// returned.
func (e *Engine) Change(
	game *gamedef.Game, profile string, change func(config *Config) (kind, id string, err error),
) (Problems, error) {
	if game == nil {
		return nil, fmt.Errorf("there is no active game")
	}
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	config, err := e.read(game, profile)
	if err != nil {
		return nil, err
	}
	kind, id, err := change(config)
	if err != nil {
		return nil, err
	}
	problems := Validate(config, e.environment(game))
	if kind != "" {
		checked := problems
		if id != "" {
			checked = problems.Of(kind, id)
		}
		if err = checked.Err(); err != nil {
			return problems, err
		}
	}
	if err = e.write(game, profile, config); err != nil {
		return problems, err
	}
	if e.devices.Profile() == profile {
		return problems, e.reload(game)
	}
	return problems, nil
}

// SaveAutomation stores an automation in place of the one with the id previous, or as a new one if that is empty.
func (e *Engine) SaveAutomation(
	game *gamedef.Game, profile, previous string, rule *Automation,
) (Problems, error) {
	return e.Change(game, profile, func(config *Config) (string, string, error) {
		rule.Name = strings.TrimSpace(rule.Name)
		if rule.ID == "" {
			rule.ID = freeID(rule.Name, func(id string) bool { return config.Automation(id) != nil })
		}
		index := slices.IndexFunc(config.Automations, func(other *Automation) bool { return other.ID == previous })
		switch {
		case previous == "":
			config.Automations = append(config.Automations, rule)
		case index < 0:
			return "", "", fmt.Errorf("there is no automation %q any more", previous)
		default:
			config.Automations[index] = rule
		}
		return "automation", rule.ID, nil
	})
}

// DeleteAutomation removes an automation.
func (e *Engine) DeleteAutomation(game *gamedef.Game, profile, id string) error {
	_, err := e.Change(game, profile, func(config *Config) (string, string, error) {
		if config.Automation(id) == nil {
			return "", "", fmt.Errorf("there is no automation %q", id)
		}
		config.Automations = slices.DeleteFunc(
			config.Automations, func(rule *Automation) bool { return rule.ID == id },
		)
		return "", "", nil
	})
	return err
}

// SetOff switches one automation off or on.
func (e *Engine) SetOff(game *gamedef.Game, profile, id string, off bool) error {
	_, err := e.Change(game, profile, func(config *Config) (string, string, error) {
		rule := config.Automation(id)
		if rule == nil {
			return "", "", fmt.Errorf("there is no automation %q", id)
		}
		rule.Off = off
		return "", "", nil
	})
	return err
}

// SetPaused pauses every automation of the active profile, or lets them go on. Pausing is in force at once, and ends
// the ones that are running, even if it cannot be stored.
func (e *Engine) SetPaused(game *gamedef.Game, paused bool, by string) error {
	e.mu.Lock()
	if paused {
		e.paused = true
	}
	words := "let the automations go on"
	if paused {
		words = "paused the automations"
	}
	e.note(LogPerson, nil, by+" "+words, nil)
	e.mu.Unlock()
	_, err := e.Change(game, e.devices.Profile(), func(config *Config) (string, string, error) {
		config.Paused = paused
		return "", "", nil
	})
	return err
}

// SavePart stores how a moving part is guarded, in place of what there was for the output previous.
func (e *Engine) SavePart(game *gamedef.Game, profile, previous string, part *MovingPart) (Problems, error) {
	return e.Change(game, profile, func(config *Config) (string, string, error) {
		part.Name = strings.TrimSpace(part.Name)
		index := slices.IndexFunc(
			config.MovingParts, func(other *MovingPart) bool { return other.Output == previous },
		)
		if index < 0 {
			config.MovingParts = append(config.MovingParts, part)
		} else {
			config.MovingParts[index] = part
		}
		return "part", part.Output, nil
	})
}

// DeletePart forgets how a moving part is guarded. If its device says that it moves something, it stays guarded with
// the usual limits.
func (e *Engine) DeletePart(game *gamedef.Game, profile, output string) error {
	_, err := e.Change(game, profile, func(config *Config) (string, string, error) {
		before := len(config.MovingParts)
		config.MovingParts = slices.DeleteFunc(
			config.MovingParts, func(part *MovingPart) bool { return part.Output == output },
		)
		if len(config.MovingParts) == before {
			return "", "", fmt.Errorf("there is no moving part %q", output)
		}
		return "", "", nil
	})
	return err
}

// SaveCheck stores a field check in place of the one with the id previous, or as a new one if that is empty.
func (e *Engine) SaveCheck(game *gamedef.Game, profile, previous string, check *Check) (Problems, error) {
	return e.Change(game, profile, func(config *Config) (string, string, error) {
		check.Name = strings.TrimSpace(check.Name)
		index := slices.IndexFunc(config.Checks, func(other *Check) bool { return other.ID == previous })
		if check.ID == "" {
			check.ID = freeID(check.Name, func(id string) bool {
				return slices.ContainsFunc(config.Checks, func(other *Check) bool { return other.ID == id })
			})
		}
		switch {
		case previous == "":
			config.Checks = append(config.Checks, check)
		case index < 0:
			return "", "", fmt.Errorf("there is no field check %q any more", previous)
		default:
			config.Checks[index] = check
		}
		return "check", check.ID, nil
	})
}

// DeleteCheck removes a field check.
func (e *Engine) DeleteCheck(game *gamedef.Game, profile, id string) error {
	_, err := e.Change(game, profile, func(config *Config) (string, string, error) {
		before := len(config.Checks)
		config.Checks = slices.DeleteFunc(config.Checks, func(check *Check) bool { return check.ID == id })
		if len(config.Checks) == before {
			return "", "", fmt.Errorf("there is no field check %q", id)
		}
		return "", "", nil
	})
	return err
}

// Import replaces the whole configuration, except that the moving parts stay if the file has none: they are what keeps
// the motors safe. Nothing changes if the file has errors.
func (e *Engine) Import(game *gamedef.Game, profile string, data []byte) (Problems, error) {
	imported, err := ParseConfig(data)
	if err != nil {
		return nil, err
	}
	return e.Change(game, profile, func(config *Config) (string, string, error) {
		if len(imported.MovingParts) == 0 {
			imported.MovingParts = config.MovingParts
		}
		*config = *imported
		return "all", "", nil
	})
}

// freeID makes an id from a name that is not taken.
func freeID(name string, taken func(id string) bool) string {
	var builder strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && builder.Len() > 0 {
				builder.WriteByte('-')
			}
			builder.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	base := builder.String()
	if base == "" {
		base = "item"
	}
	if len(base) > 50 {
		base = strings.TrimRight(base[:50], "-")
	}
	id := base
	for i := 2; taken(id); i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return id
}
