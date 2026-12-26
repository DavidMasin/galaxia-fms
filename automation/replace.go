// A broken device's automations, checks and moving parts go to the device that replaces it.

package automation

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"regexp"
	"slices"
)

// ChannelsOf returns the channels of a device that automations, checks and moving parts name, in any game and field
// profile.
func (e *Engine) ChannelsOf(deviceID string) ([]string, error) {
	var channels []string
	err := e.eachStored(func(_ *model.AutomationSet, config *Config) error {
		config.rewrite(deviceID, func(channel string) (string, string) {
			if channel != "" && !slices.Contains(channels, channel) {
				channels = append(channels, channel)
			}
			return deviceID, channel
		})
		return nil
	})
	return channels, err
}

// MoveDevice points everything that names one device at another one, in every game and field profile. channels says
// which channel takes over from which; a channel it does not name keeps its id.
func (e *Engine) MoveDevice(game *gamedef.Game, from, to string, channels map[string]string) error {
	err := e.eachStored(func(set *model.AutomationSet, config *Config) error {
		before, err := config.YAML()
		if err != nil {
			return err
		}
		config.rewrite(from, func(channel string) (string, string) {
			if channels[channel] != "" {
				channel = channels[channel]
			}
			return to, channel
		})
		after, err := config.YAML()
		if err != nil || string(after) == string(before) {
			return err
		}
		return e.db.SaveAutomationSet(set.GameId, set.ProfileId, string(after))
	})
	if err != nil {
		return err
	}
	return e.Reload(game)
}

func (e *Engine) eachStored(visit func(set *model.AutomationSet, config *Config) error) error {
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	sets, err := e.db.GetAllAutomationSets()
	if err != nil {
		return err
	}
	for i := range sets {
		config, err := ParseConfig([]byte(sets[i].Yaml))
		if err != nil {
			return err
		}
		if err = visit(&sets[i], config); err != nil {
			return err
		}
	}
	return nil
}

// rewrite replaces every mention of a device's channels by what replace returns for the channel. An expression that
// asks about the device itself, such as whether it is there, has no channel: replace gets "".
func (config *Config) rewrite(deviceID string, replace func(channel string) (deviceID, channelID string)) {
	inExpression := regexp.MustCompile(`inputs\[(['"])` + regexp.QuoteMeta(deviceID) + `['"]\](\??\.)?([A-Za-z_]\w*)?`)
	ref := func(text *string) {
		if parsed, err := ParseRef(*text); err == nil && parsed.Device == deviceID {
			id, channel := replace(parsed.Channel)
			*text = device.ChannelRef{Device: id, Channel: channel}.String()
		}
	}
	expression := func(texts ...*string) {
		for _, text := range texts {
			*text = inExpression.ReplaceAllStringFunc(*text, func(match string) string {
				parts := inExpression.FindStringSubmatch(match)
				if parts[3] == "" {
					id, _ := replace("")
					return fmt.Sprintf("inputs[%s%s%s]%s", parts[1], id, parts[1], parts[2])
				}
				id, channel := replace(parts[3])
				return fmt.Sprintf("inputs[%s%s%s]%s%s", parts[1], id, parts[1], parts[2], channel)
			})
		}
	}
	for _, rule := range config.Automations {
		ref(&rule.When.Input)
		expression(&rule.When.Becomes, &rule.When.Changes, &rule.If, &rule.While)
		for i := range rule.Steps {
			step := &rule.Steps[i]
			ref(&step.Output)
			expression(&step.Level, &step.Text, &step.Until)
			if step.Look != nil {
				expression(&step.Look.V)
				for j := range step.Look.Seg {
					expression(&step.Look.Seg[j].V)
				}
			}
		}
	}
	for _, part := range config.MovingParts {
		ref(&part.Output)
		for i := range part.NeverWith {
			ref(&part.NeverWith[i])
		}
	}
	for _, check := range config.Checks {
		expression(&check.That)
	}
}
