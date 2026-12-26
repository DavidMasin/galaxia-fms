// What setting up a device needs of the lighting: finding the fixtures of a device, moving them to the device that
// replaces it, and copying one with its looks.

package lighting

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"slices"
	"strings"
)

// ChannelsOf lists the channels of a device that are fixtures in any field profile.
func (e *Engine) ChannelsOf(deviceID string) ([]string, error) {
	e.storeMu.Lock()
	defer e.storeMu.Unlock()
	profiles, err := e.db.GetAllFieldProfiles()
	if err != nil {
		return nil, err
	}
	var channels []string
	for _, profile := range profiles {
		fixtures, err := e.db.GetLightingFixtures(profile.Id)
		if err != nil {
			return nil, err
		}
		for _, fixture := range fixtures {
			if fixture.DeviceId == deviceID && !slices.Contains(channels, fixture.ChannelId) {
				channels = append(channels, fixture.ChannelId)
			}
		}
	}
	return channels, nil
}

// MoveDevice points every fixture of one device, in every field profile, at another device. channels says which
// channel takes over from which; a channel it does not name keeps its id. The fixtures keep their scenes.
func (e *Engine) MoveDevice(game *gamedef.Game, from, to string, channels map[string]string) error {
	manifest := e.devices.Environment().Manifests[to]
	err := func() error {
		e.storeMu.Lock()
		defer e.storeMu.Unlock()
		profiles, err := e.db.GetAllFieldProfiles()
		if err != nil {
			return err
		}
		for _, profile := range profiles {
			fixtures, err := e.db.GetLightingFixtures(profile.Id)
			if err != nil {
				return err
			}
			for i := range fixtures {
				fixture := &fixtures[i]
				if fixture.DeviceId != from {
					continue
				}
				fixture.DeviceId = to
				if channel := channels[fixture.ChannelId]; channel != "" {
					fixture.ChannelId = channel
				}
				if channel := manifest.Channel(fixture.ChannelId); channel != nil && channel.Type == KindLEDStrip {
					fixture.Pixels = channel.Pixels
				}
				if err = e.db.UpdateLightingFixture(fixture); err != nil {
					return err
				}
			}
		}
		return nil
	}()
	if err != nil {
		return err
	}
	return e.Reload(game)
}

// AddFixture puts a channel of a device on the Lighting page of the active field profile, under a free id, with the
// starting scenes. like is a fixture whose looks it gets instead, or nil.
func (e *Engine) AddFixture(game *gamedef.Game, profile string, fixture *Fixture, like *Fixture) error {
	config, _, err := e.Load(game, profile)
	if err != nil {
		return err
	}
	fixture = fixture.clone()
	base := strings.ReplaceAll(fixture.Device, ".", "-") + "_" + fixture.Channel
	if len(base) > 36 {
		base = base[:36]
	}
	fixture.ID = base
	for n := 2; config.Fixture(fixture.ID) != nil; n++ {
		fixture.ID = fmt.Sprintf("%s-%d", base, n)
	}
	if _, err = e.SaveFixture(game, profile, fixture, true); err != nil || like == nil {
		return err
	}
	for _, moment := range Moments(game) {
		for i, target := range like.Targets() {
			look := config.Cell(moment.ID, target)
			if i == 0 || look != nil {
				own := fixture.ID + strings.TrimPrefix(target, like.ID)
				if _, err = e.SetCell(game, profile, moment.ID, own, look); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// FixtureOf returns the fixture of a channel in a field profile, or nil.
func (e *Engine) FixtureOf(game *gamedef.Game, profile string, ref device.ChannelRef) (*Fixture, error) {
	config, _, err := e.Load(game, profile)
	if err != nil {
		return nil, err
	}
	for _, fixture := range config.Fixtures {
		if fixture.Device == ref.Device && fixture.Channel == ref.Channel {
			return fixture, nil
		}
	}
	return nil, nil
}
