package field

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/lighting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

// electronicsArena has a device on each side of the field, both let in.
func electronicsArena(t *testing.T) *Arena {
	arena := setupTestArena(t)
	selectGame(t, arena, "ball-count", nil)
	startDevices(t, arena, false)
	for _, id := range []string{"goal-red", "goal-blue"} {
		connectGoal(t, arena, id)
		require.Nil(t, arena.Devices.Approve(id))
	}
	return arena
}

func connectGoal(t *testing.T, arena *Arena, id string) *device.VirtualDevice {
	goal, err := arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: id, Name: id, Channels: []*device.Channel{
		{ID: "beam", Dir: device.DirIn, Type: device.TypeDigital},
		{ID: "lamp", Dir: device.DirOut, Type: device.TypeRelay},
		{ID: "strip", Dir: device.DirOut, Type: device.TypeLEDStrip, Pixels: 30},
	}})
	require.Nil(t, err)
	return goal
}

func jobOf(t *testing.T, arena *Arena, id, channel string) *device.InstalledJob {
	jobs, err := arena.DeviceJobs()
	require.Nil(t, err)
	for _, job := range jobs[id] {
		if job.Channel == channel {
			return &job
		}
	}
	return nil
}

// An output goes from the Lighting page to a binding and back, and is never driven by both.
func TestDeviceJobsMoveBetweenLightsAndBindings(t *testing.T) {
	arena := electronicsArena(t)
	lamp := device.ChannelRef{Device: "goal-red", Channel: "lamp"}
	require.Nil(t, arena.SetDeviceJob(lamp, device.JobLights, device.JobAnswers{"alliance": "red"}))
	job := jobOf(t, arena, "goal-red", "lamp")
	require.NotNil(t, job)
	assert.Equal(t, device.JobLights, job.Job)
	assert.Equal(t, "red", job.Answers["alliance"])

	assert.NotNil(t, arena.SetDeviceJob(lamp, device.JobLamp, device.JobAnswers{"when": "nothing"}))
	assert.Equal(t, device.JobLights, jobOf(t, arena, "goal-red", "lamp").Job, "a job that fails changes nothing")
	assert.NotNil(t, arena.SetDeviceJob(lamp, device.JobLights, device.JobAnswers{"alliance": "nobody"}))
	assert.NotNil(t, arena.SetDeviceJob(lamp, device.JobCount, nil))

	require.Nil(t, arena.SetDeviceJob(lamp, device.JobLamp, device.JobAnswers{"when": "running"}))
	assert.Equal(t, device.JobLamp, jobOf(t, arena, "goal-red", "lamp").Job)
	require.Nil(t, arena.SetDeviceJob(lamp, device.JobLights, nil))
	assert.Equal(t, device.JobLights, jobOf(t, arena, "goal-red", "lamp").Job)
	assert.Empty(t, arena.Devices.Jobs()["goal-red"])
	require.Nil(t, arena.ClearDeviceJob(lamp))
	assert.Nil(t, jobOf(t, arena, "goal-red", "lamp"))
}

func TestCopyDeviceJobsWithTheLights(t *testing.T) {
	arena := electronicsArena(t)
	strip := device.ChannelRef{Device: "goal-red", Channel: "strip"}
	require.Nil(t, arena.SetDeviceJob(strip, device.JobLights, device.JobAnswers{"alliance": "red"}))
	require.Nil(t, arena.SetDeviceJob(
		device.ChannelRef{Device: "goal-red", Channel: "lamp"}, device.JobLamp, device.JobAnswers{"when": "running"},
	))
	// The other side has the lamp on the Lighting page, which the copy has to take off it.
	require.Nil(t, arena.SetDeviceJob(
		device.ChannelRef{Device: "goal-blue", Channel: "lamp"}, device.JobLights, nil,
	))
	profile := arena.Devices.Profile()
	fixture, err := arena.Lighting.FixtureOf(arena.Game, profile, strip)
	require.Nil(t, err)
	look := &lighting.Look{P: device.PatternRainbow}
	_, err = arena.Lighting.SetCell(arena.Game, profile, lighting.MomentIdle, fixture.ID, look)
	require.Nil(t, err)

	copied, err := arena.CopyDeviceJobs("goal-red", "goal-blue", true)
	require.Nil(t, err)
	assert.ElementsMatch(t, []string{"lamp", "strip"}, copied)
	assert.Equal(t, device.JobLamp, jobOf(t, arena, "goal-blue", "lamp").Job)
	assert.Equal(t, "blue", jobOf(t, arena, "goal-blue", "strip").Answers["alliance"])
	config, _, err := arena.Lighting.Load(arena.Game, profile)
	require.Nil(t, err)
	assert.Len(t, config.Fixtures, 2)
	for _, fixture := range config.Fixtures {
		assert.Equal(t, device.PatternRainbow, config.Cell(lighting.MomentIdle, fixture.ID).P, fixture.ID)
	}
	_, err = arena.CopyDeviceJobs("goal-red", "goal-red", false)
	assert.NotNil(t, err)
}

func TestReplaceDeviceWithItsLights(t *testing.T) {
	arena := electronicsArena(t)
	require.Nil(t, arena.SetDeviceJob(
		device.ChannelRef{Device: "goal-red", Channel: "strip"}, device.JobLights, device.JobAnswers{"alliance": "red"},
	))
	bindDevices(t, arena, `
inputs:
  - { id: stop, device: goal-red, channel: beam, debounce_ms: 30, action: { field: field_stop } }
`)
	assert.NotNil(t, arena.ReplaceDevice("goal-red", "nobody", nil))
	connectGoal(t, arena, "spare")
	swaps, err := arena.PlanDeviceReplacement("goal-red", "spare")
	require.Nil(t, err)
	assert.Len(t, swaps, 2)

	bypassAll(arena)
	require.Nil(t, arena.StartMatch())
	arena.Update()
	assert.NotNil(t, arena.ReplaceDevice("goal-red", "spare", nil), "not during a match")
	require.Nil(t, arena.AbortMatch())
	arena.Update()

	require.Nil(t, arena.ReplaceDevice("goal-red", "spare", nil))
	_, ok := arena.Devices.Device("goal-red")
	assert.False(t, ok)
	info, _ := arena.Devices.Device("spare")
	assert.Equal(t, "goal-red", info.Name)
	assert.Equal(t, device.JobLights, jobOf(t, arena, "spare", "strip").Job)
	assert.Equal(t, device.ActionFieldStop, jobOf(t, arena, "spare", "beam").Job)
}

func TestRemoveDeviceWithItsJobs(t *testing.T) {
	arena := electronicsArena(t)
	require.Nil(t, arena.SetDeviceJob(device.ChannelRef{Device: "goal-red", Channel: "strip"}, device.JobLights, nil))
	require.Nil(t, arena.SetDeviceJob(
		device.ChannelRef{Device: "goal-red", Channel: "beam"}, device.ActionFieldReset, nil,
	))
	assert.NotNil(t, arena.RemoveDevice("nobody"))
	require.Nil(t, arena.RemoveDevice("goal-red"))
	jobs, err := arena.DeviceJobs()
	require.Nil(t, err)
	assert.Empty(t, jobs)
}
