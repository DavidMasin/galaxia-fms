// Setting up field electronics where it takes more than the device manager: a channel's job may be a binding or a
// fixture of the Lighting page, and a device that is replaced has both. The Field electronics page and the API call
// these with the arena's lock held.

package field

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/lighting"
	"slices"
)

// electronicsLocked says why the setup of the devices cannot change now, or nil. During a match a change could let go
// of a stop or count something twice.
func (arena *Arena) electronicsLocked() error {
	if arena.MatchState == Countdown || arena.MatchState == InMatch {
		return fmt.Errorf("not while a match is running")
	}
	return nil
}

// DeviceJobs returns the job of every channel that has one, by device, the ones on the Lighting page included.
func (arena *Arena) DeviceJobs() (map[string][]device.InstalledJob, error) {
	jobs := arena.Devices.Jobs()
	config, _, err := arena.Lighting.Load(arena.Game, arena.Devices.Profile())
	if err != nil {
		return jobs, err
	}
	for _, fixture := range config.Fixtures {
		text, answers := "Follows the match, for the whole field", device.JobAnswers{}
		if fixture.Alliance != "" {
			name := fixture.Alliance
			if alliance := arena.Game.Alliance(fixture.Alliance); alliance != nil && alliance.Name != "" {
				name = alliance.Name
			}
			text, answers["alliance"] = "Follows the match, for "+name, fixture.Alliance
		}
		jobs[fixture.Device] = append(jobs[fixture.Device], device.InstalledJob{
			Channel: fixture.Channel, Job: device.JobLights, Text: text, Answers: answers, Bindings: []string{},
		})
	}
	return jobs, nil
}

// SetDeviceJob gives a channel of a device a job, in place of the one it had.
func (arena *Arena) SetDeviceJob(ref device.ChannelRef, job string, answers device.JobAnswers) error {
	if err := arena.electronicsLocked(); err != nil {
		return err
	}
	jobs, err := arena.Devices.JobsFor(ref)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(jobs, func(candidate device.Job) bool { return candidate.ID == job }) {
		return fmt.Errorf("%s cannot do the job %q in this game", ref.Channel, job)
	}
	profile := arena.Devices.Profile()
	fixture, err := arena.Lighting.FixtureOf(arena.Game, profile, ref)
	if err != nil {
		return err
	}
	if job != device.JobLights {
		if fixture == nil {
			return arena.Devices.SetJob(ref, job, answers)
		}
		// An output is driven by the Lighting page or by a binding, so the fixture has to go first. If the job turns
		// out wrong it comes back, with its looks.
		before, err := arena.Lighting.Export(arena.Game, profile)
		if err != nil {
			return err
		}
		if err = arena.Lighting.DeleteFixture(arena.Game, profile, fixture.ID); err != nil {
			return err
		}
		if err = arena.Devices.SetJob(ref, job, answers); err != nil {
			if _, importErr := arena.Lighting.Import(arena.Game, profile, before); importErr != nil {
				return fmt.Errorf("%w; the lights it had could not be put back: %v", err, importErr)
			}
		}
		return err
	}

	alliance, _ := answers["alliance"].(string)
	if alliance != "" && arena.Game.Alliance(alliance) == nil {
		return fmt.Errorf("there is no alliance %q", alliance)
	}
	if fixture != nil {
		fixture.Alliance = alliance
		_, err = arena.Lighting.SaveFixture(arena.Game, profile, fixture, false)
		return err
	}
	fixture, err = arena.newFixture(ref)
	if err != nil {
		return err
	}
	fixture.Alliance = alliance
	if err = arena.Devices.ClearJob(ref); err != nil {
		return err
	}
	return arena.Lighting.AddFixture(arena.Game, profile, fixture, nil)
}

// newFixture describes a channel as a fixture.
func (arena *Arena) newFixture(ref device.ChannelRef) (*lighting.Fixture, error) {
	info, ok := arena.Devices.Device(ref.Device)
	if !ok || info.Manifest.Channel(ref.Channel) == nil {
		return nil, fmt.Errorf("there is no channel %s", ref)
	}
	channel := info.Manifest.Channel(ref.Channel)
	name := info.Name
	outputs := 0
	for _, other := range info.Manifest.Channels {
		if other.Dir == device.DirOut {
			outputs++
		}
	}
	if outputs > 1 {
		name += ": " + channel.DisplayName()
	}
	return &lighting.Fixture{
		Name: name, Device: ref.Device, Channel: ref.Channel, Kind: channel.Type, Pixels: channel.Pixels,
	}, nil
}

// ClearDeviceJob takes a channel's job away.
func (arena *Arena) ClearDeviceJob(ref device.ChannelRef) error {
	if err := arena.electronicsLocked(); err != nil {
		return err
	}
	fixture, err := arena.Lighting.FixtureOf(arena.Game, arena.Devices.Profile(), ref)
	if err != nil {
		return err
	}
	if fixture != nil {
		if err = arena.Lighting.DeleteFixture(arena.Game, arena.Devices.Profile(), fixture.ID); err != nil {
			return err
		}
	}
	return arena.Devices.ClearJob(ref)
}

// RemoveDevice takes a device's jobs away, in the game and field profile in use, and forgets it.
func (arena *Arena) RemoveDevice(id string) error {
	if err := arena.electronicsLocked(); err != nil {
		return err
	}
	info, ok := arena.Devices.Device(id)
	if !ok {
		return fmt.Errorf("there is no device %q", id)
	}
	if info.BuiltIn {
		return fmt.Errorf("the PLC is removed in Settings")
	}
	config, _, err := arena.Lighting.Load(arena.Game, arena.Devices.Profile())
	if err != nil {
		return err
	}
	for _, fixture := range config.Fixtures {
		if fixture.Device == id {
			if err = arena.Lighting.DeleteFixture(arena.Game, arena.Devices.Profile(), fixture.ID); err != nil {
				return err
			}
		}
	}
	if err = arena.Devices.ClearJobs(id); err != nil {
		return err
	}
	if virtual := arena.DeviceVirtual.Device(id); virtual != nil {
		virtual.Disconnect()
	}
	return arena.Devices.Delete(id)
}

// CopyDeviceJobs gives a device the jobs of another one, and with mirror those of the other side of the field. It
// returns the channels that got one.
func (arena *Arena) CopyDeviceJobs(from, to string, mirror bool) ([]string, error) {
	if err := arena.electronicsLocked(); err != nil {
		return nil, err
	}
	if from == to {
		return nil, fmt.Errorf("choose another device to copy from")
	}
	var side *device.Mirror
	if mirror {
		var err error
		if side, err = device.NewMirror(arena.Devices.Environment()); err != nil {
			return nil, err
		}
	}
	profile := arena.Devices.Profile()
	config, _, err := arena.Lighting.Load(arena.Game, profile)
	if err != nil {
		return nil, err
	}
	target, ok := arena.Devices.Device(to)
	if !ok || target.Manifest == nil {
		return nil, fmt.Errorf("device %q has not connected yet", to)
	}
	// A channel that a binding is about to drive must not be a fixture any more, and the other way round.
	var fixtures []*lighting.Fixture
	takenOver := make(map[string]bool)
	for _, job := range arena.Devices.Jobs()[from] {
		takenOver[job.Channel] = true
	}
	for _, fixture := range config.Fixtures {
		channel := target.Manifest.Channel(fixture.Channel)
		if fixture.Device == from && channel != nil && channel.Dir == device.DirOut && channel.Type == fixture.Kind {
			fixtures = append(fixtures, fixture)
			takenOver[fixture.Channel] = true
		}
	}
	for _, fixture := range config.Fixtures {
		if fixture.Device == to && takenOver[fixture.Channel] {
			if err = arena.Lighting.DeleteFixture(arena.Game, profile, fixture.ID); err != nil {
				return nil, err
			}
		}
	}
	copied, err := arena.Devices.CopyJobs(from, to, side)
	if err != nil {
		return nil, err
	}
	for _, like := range fixtures {
		ref := device.ChannelRef{Device: to, Channel: like.Channel}
		fixture, err := arena.newFixture(ref)
		if err != nil {
			return copied, err
		}
		fixture.Alliance, fixture.Brightness = side.Alliance(like.Alliance), like.Brightness
		if fixture.Pixels >= like.Pixels {
			fixture.Segments = slices.Clone(like.Segments)
			for i := range fixture.Segments {
				fixture.Segments[i].Alliance = side.Alliance(fixture.Segments[i].Alliance)
			}
		}
		fixture.Reverse = like.Reverse
		if err = arena.Devices.ClearJob(ref); err != nil {
			return copied, err
		}
		if len(fixture.Segments) != len(like.Segments) {
			err = arena.Lighting.AddFixture(arena.Game, profile, fixture, nil)
		} else {
			err = arena.Lighting.AddFixture(arena.Game, profile, fixture, like)
		}
		if err != nil {
			return copied, err
		}
		copied = append(copied, like.Channel)
	}
	return copied, nil
}

// PlanDeviceReplacement says which channel of a new device would take over from each one of the old device that has
// something to do.
func (arena *Arena) PlanDeviceReplacement(oldID, newID string) ([]device.ChannelSwap, error) {
	used, err := arena.channelsInUse(oldID)
	if err != nil {
		return nil, err
	}
	taken, err := arena.Lighting.ChannelsOf(newID)
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 {
		return nil, fmt.Errorf("the new device has jobs of its own; take them away first")
	}
	return arena.Devices.PlanReplacement(oldID, newID, used)
}

// channelsInUse returns the channels of a device that the lighting, the automations, the Programming page and the drills
// use; the bindings are the device
// manager's own.
func (arena *Arena) channelsInUse(deviceID string) ([]string, error) {
	used, err := arena.Lighting.ChannelsOf(deviceID)
	if err != nil {
		return nil, err
	}
	moved, err := arena.Automation.ChannelsOf(deviceID)
	benched, benchErr := arena.Bench.ChannelsOf(deviceID)
	err = errors.Join(err, benchErr)
	for _, channel := range slices.Concat(moved, benched, arena.drillChannelsOf(deviceID)) {
		if !slices.Contains(used, channel) {
			used = append(used, channel)
		}
	}
	return used, err
}

// ReplaceDevice lets a new device take over from an old one, with its name, its place and its jobs in every game and
// field profile, and forgets the old one. If the old one is repaired and connects again, it is a new device.
func (arena *Arena) ReplaceDevice(oldID, newID string, channels map[string]string) error {
	if err := arena.electronicsLocked(); err != nil {
		return err
	}
	swaps, err := arena.PlanDeviceReplacement(oldID, newID)
	if err != nil {
		return err
	}
	used, err := arena.channelsInUse(oldID)
	if err != nil {
		return err
	}
	to := make(map[string]string, len(swaps))
	for _, swap := range swaps {
		to[swap.Channel] = swap.To
		if channels[swap.Channel] != "" {
			to[swap.Channel] = channels[swap.Channel]
		}
	}
	if err = arena.Devices.Replace(oldID, newID, to, used); err != nil {
		return err
	}
	if err = arena.Lighting.MoveDevice(arena.Game, oldID, newID, to); err != nil {
		return err
	}
	if err = arena.Automation.MoveDevice(arena.Game, oldID, newID, to); err != nil {
		return err
	}
	if err = arena.Bench.MoveDevice(oldID, newID, to); err != nil {
		return err
	}
	if err = arena.moveDrillDevice(oldID, newID, to); err != nil {
		return err
	}
	if virtual := arena.DeviceVirtual.Device(oldID); virtual != nil {
		virtual.Disconnect()
	}
	return arena.Devices.Delete(oldID)
}
