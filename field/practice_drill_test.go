package field

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// drillArena returns an arena with practice for team 254 and two goals with a beam, a lamp and a strip.
func drillArena(t *testing.T) (*Arena, *device.VirtualDevice, *device.VirtualDevice) {
	arena := practiceArena(t, PracticeWholeMatch)
	startDevices(t, arena, false)
	left, right := connectGoal(t, arena, "left"), connectGoal(t, arena, "right")
	require.Nil(t, arena.Devices.Approve("left"))
	require.Nil(t, arena.Devices.Approve("right"))
	return arena, left, right
}

func chooseDrill(t *testing.T, arena *Arena, id string) {
	part, driver := "drill:"+id, "Noa"
	require.Nil(t, arena.SetUpPractice(PracticeSetup{Part: &part, Driver: &driver}))
	connectRobot(arena, "B2")
}

func TestDrillByPressEndsAtItsGoal(t *testing.T) {
	arena := practiceArena(t, PracticeWholeMatch)
	saved, err := arena.SaveDrill(model.Drill{Name: "Two", Kind: "fastest", Goal: 2, Seconds: 100})
	require.Nil(t, err)
	chooseDrill(t, arena, saved.DrillId)
	practice := arena.Practice()
	assert.Equal(t, "ready", practice.State)
	assert.Equal(t, 100.0, practice.RunSec)
	assert.Equal(t, &PracticeDrillState{Kind: "fastest", Goal: 2}, practice.Drill)

	startPractice(t, arena)
	auto, enabled := arena.robotMode()
	assert.False(t, auto)
	assert.True(t, enabled)
	skipTo(arena, 10)
	require.Nil(t, arena.MarkPractice())
	_, err = arena.SaveDrill(model.Drill{Name: "Three", Kind: "fastest", Goal: 2})
	assert.ErrorIs(t, err, ErrPracticeRunning)
	skipTo(arena, 25)
	assert.Equal(t, 1, arena.Practice().Drill.Count)
	require.Nil(t, arena.MarkPractice())
	arena.Update()
	assert.Equal(t, PostMatch, arena.MatchState)
	_, enabled = arena.robotMode()
	assert.False(t, enabled)
	run := arena.Practice().LastRun
	require.NotNil(t, run)
	assert.True(t, run.Drill.Finished)
	assert.False(t, run.Stopped)
	assert.InDelta(t, 25, run.Seconds, 0.3)
	assert.InDelta(t, 25, run.Result.Value, 0.3)
	assert.Contains(t, run.Standing.Words, "first result")
	assert.Nil(t, arena.practice.playing)

	// Again with one press, and quicker.
	connectRobot(arena, "B2")
	startPractice(t, arena)
	skipTo(arena, 5)
	require.Nil(t, arena.MarkPractice())
	skipTo(arena, 9)
	require.Nil(t, arena.MarkPractice())
	arena.Update()
	run = arena.Practice().LastRun
	assert.True(t, run.Standing.Best)
	assert.InDelta(t, 25, run.Best.Value, 0.3)
	stored, err := arena.Database.GetPracticeRunById(run.Id)
	require.Nil(t, err)
	assert.Nil(t, stored.Standing, "what depends on other runs is not stored")
}

func TestDrillThatEndsEarlyOrByTime(t *testing.T) {
	arena := practiceArena(t, PracticeWholeMatch)
	chooseDrill(t, arena, "two-minutes")
	startPractice(t, arena)
	skipTo(arena, 5)
	require.Nil(t, arena.StopPractice())
	arena.Update()
	run := arena.Practice().LastRun
	assert.False(t, run.Drill.Finished)
	assert.Nil(t, run.Result)

	connectRobot(arena, "B2")
	startPractice(t, arena)
	skipTo(arena, 5)
	require.Nil(t, arena.MarkPractice())
	skipTo(arena, 119)
	assert.Equal(t, InMatch, arena.MatchState)
	skipTo(arena, 120.1)
	assert.Equal(t, PostMatch, arena.MatchState)
	run = arena.Practice().LastRun
	assert.Equal(t, "1 cycle", run.Result.Text)
	assert.InDelta(t, 120, run.Seconds, 0.1)

	// An emergency stop of the only robot ends a drill too, and it does not count.
	connectRobot(arena, "B2")
	startPractice(t, arena)
	arena.AllianceStations["B2"].EStop = true
	arena.Update()
	arena.Update()
	assert.Equal(t, PostMatch, arena.MatchState)
	assert.False(t, arena.Practice().LastRun.Drill.Finished)
}

func TestDrillCountsWithASensor(t *testing.T) {
	arena, left, _ := drillArena(t)
	require.Nil(t, left.SetInput("beam", 1.0))
	_, err := arena.SaveDrill(model.Drill{Name: "Shots", Kind: "cycles", Seconds: 60, Counter: model.DrillInput{Device: "left", Channel: "strip"}})
	assert.NotNil(t, err, "an output counts nothing")
	saved, err := arena.SaveDrill(model.Drill{
		Name: "Shots", Kind: "cycles", Seconds: 60, QuietSec: 1, Counter: model.DrillInput{Device: "left", Channel: "beam"},
	})
	require.Nil(t, err)
	chooseDrill(t, arena, saved.DrillId)
	assert.Empty(t, arena.Practice().Drill.Problem)
	startPractice(t, arena)
	count := func() int {
		arena.Update()
		return arena.Practice().Drill.Count
	}
	require.Nil(t, left.SetInput("beam", 1.0))
	assert.Equal(t, 0, count(), "it was on before the start")
	require.Nil(t, left.SetInput("beam", 0.0))
	require.Nil(t, left.SetInput("beam", 1.0))
	require.Nil(t, left.SetInput("beam", 0.0))
	require.Nil(t, left.SetInput("beam", 1.0))
	assert.Equal(t, 1, count())
	skipTo(arena, 10)
	require.Nil(t, left.SetInput("beam", 0.0))
	assert.Equal(t, 1, count())
	left.Disconnect()
	assert.Contains(t, arena.Practice().Drill.Problem, "left is not connected")
	connectGoal(t, arena, "left")
	left = arena.DeviceVirtual.Device("left")
	require.Nil(t, left.SetInput("beam", 1.0))
	assert.Equal(t, 1, count(), "what a device says when it comes back is no cycle")
	require.Nil(t, arena.MarkPractice())
	assert.Equal(t, 2, count())
}

func TestDrillLightsItsTargets(t *testing.T) {
	arena, left, right := drillArena(t)
	drill := model.Drill{Name: "Lights", Kind: "targets", Goal: 3, Targets: []model.DrillTarget{
		{Name: "Left", Sensor: model.DrillInput{Device: "left", Channel: "beam"}, Lamp: model.DrillLamp{Device: "left", Channel: "strip"}},
		{Name: "Right", Sensor: model.DrillInput{Device: "right", Channel: "beam"}, Lamp: model.DrillLamp{Device: "right", Channel: "lamp"}},
	}}
	_, err := arena.SaveDrill(drill)
	assert.ErrorContains(t, err, "may be a motor")
	require.Nil(t, arena.Devices.SetNothingMoves(device.ChannelRef{Device: "right", Channel: "lamp"}, true))
	saved, err := arena.SaveDrill(drill)
	require.Nil(t, err)
	chooseDrill(t, arena, saved.DrillId)
	startPractice(t, arena)
	assert.Equal(t, device.PatternOff, left.Output("strip").P)
	assert.Equal(t, 0.0, *right.Output("lamp").V)

	goals := map[string]*device.VirtualDevice{"Left": left, "Right": right}
	seconds := 0.0
	for number := range 3 {
		seconds += 3
		skipTo(arena, seconds)
		target := arena.Practice().Drill.Target
		require.NotNil(t, target)
		assert.Equal(t, target.Name == "Left", left.Output("strip").P == device.PatternSolid)
		assert.Equal(t, target.Name == "Right", *right.Output("lamp").V == 1)
		require.Nil(t, goals[target.Name].SetInput("beam", 1.0))
		require.Nil(t, goals[target.Name].SetInput("beam", 0.0))
		arena.Update()
		assert.Equal(t, number+1, len(arena.practice.record.Marks))
	}
	arena.Update()
	require.Equal(t, PostMatch, arena.MatchState)
	assert.Nil(t, left.Output("strip"))
	assert.Nil(t, right.Output("lamp"))
	run := arena.Practice().LastRun
	require.Len(t, run.Drill.Targets, 3)
	assert.NotEqual(t, run.Drill.Targets[0].Name, run.Drill.Targets[1].Name)
	assert.Equal(t, "seconds", run.Result.Unit)
	assert.Less(t, run.Result.Value, 3.0)
}

func TestDrillLetsGoOfWhatMoves(t *testing.T) {
	arena, left, _ := drillArena(t)
	lamp := device.ChannelRef{Device: "left", Channel: "lamp"}
	require.Nil(t, arena.Devices.SetNothingMoves(lamp, true))
	saved, err := arena.SaveDrill(model.Drill{Name: "Lights", Kind: "targets", Goal: 3, Targets: []model.DrillTarget{
		{Name: "Left", Lamp: model.DrillLamp{Device: "left", Channel: "lamp"}}, {Name: "Right"},
	}})
	require.Nil(t, err)
	chooseDrill(t, arena, saved.DrillId)
	startPractice(t, arena)
	require.NotNil(t, left.Output("lamp"))
	require.Nil(t, arena.Devices.SetNothingMoves(lamp, false))
	arena.playDrill(time.Now().Add(2 * drillLampPeriod))
	assert.Nil(t, left.Output("lamp"))
	assert.Contains(t, arena.Practice().Drill.Problem, "may be a motor")
}

func TestDrillIsAClockWhileTheDriverStationsAreInControl(t *testing.T) {
	arena := practiceArena(t, PracticeWholeMatch)
	arena.EventSettings.DriverStationsInControl = true
	require.Nil(t, arena.Database.UpdateEventSettings(arena.EventSettings))
	chooseDrill(t, arena, "ten-cycles")
	arena.AllianceStations["B2"].DsConn = nil
	startPractice(t, arena)
	assert.False(t, arena.Practice().RobotsHeld)
	require.Nil(t, arena.MarkPractice())
	assert.False(t, arena.practice.record.RobotsHeld)
}

func TestRemovedAndMovedDrills(t *testing.T) {
	arena, _, _ := drillArena(t)
	saved, err := arena.SaveDrill(model.Drill{
		Name: "Shots", Kind: "cycles", Seconds: 60, Counter: model.DrillInput{Device: "left", Channel: "beam"},
	})
	require.Nil(t, err)
	chooseDrill(t, arena, saved.DrillId)
	require.Nil(t, arena.moveDrillDevice("left", "right", map[string]string{}))
	assert.Equal(t, "right", arena.practice.drill.Counter.Device, "the run that waits goes by it")
	assert.Equal(t, []string{"beam"}, arena.drillChannelsOf("right"))

	require.Nil(t, arena.RemoveDrill(saved.DrillId, true))
	assert.Equal(t, PracticeWholeMatch, arena.Practice().Part)
	assert.Nil(t, arena.practice.drill)
	assert.ErrorIs(t, arena.RemoveDrill(saved.DrillId, true), ErrNoDrill)
	require.Nil(t, arena.RemoveDrill(saved.DrillId, false))
	assert.NotNil(t, arena.drillOfPart("drill:"+saved.DrillId))
	require.Nil(t, arena.RemoveDrill("follow", true))
	_, removed, err := arena.Drills()
	require.Nil(t, err)
	assert.Len(t, removed, 1)
}
