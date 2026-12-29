package bench

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fixture struct {
	t     *testing.T
	b     *Bench
	m     *device.Manager
	db    *model.Database
	box   *device.VirtualDevice
	robot *nt4.TestServer
	ctx   context.Context
	lock  sync.Mutex
	now   time.Time
}

func (f *fixture) clock() time.Time {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.now
}

func (f *fixture) advance(d time.Duration) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.now = f.now.Add(d)
}

type fixedRobot string

func (r fixedRobot) Address() string { return string(r) }
func (r fixedRobot) Team() int       { return 1 }

func exactly(at time.Time) moment { return moment{at: at} }

func ref(channel string) device.ChannelRef { return device.ChannelRef{Device: "box", Channel: channel} }

// newFixture is a bench with one virtual device and a robot that it may connect to.
func newFixture(t *testing.T) *fixture {
	db, err := model.OpenDatabase(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.GetEventSettings()
	require.NoError(t, err)
	f := &fixture{t: t, db: db, robot: nt4.NewTestServer(t), now: time.Now()}
	events := bus.New(100)
	f.m, err = device.NewManager(device.Options{Database: db, Bus: events})
	require.NoError(t, err)
	virtual := device.NewVirtualTransport()
	require.NoError(t, f.m.AddTransport(virtual))
	require.NoError(t, f.m.Start())
	t.Cleanup(f.m.Stop)
	in, out := device.DirIn, device.DirOut
	f.box, err = virtual.Connect(&device.Manifest{Proto: 1, ID: "box", Name: "Box", Channels: []*device.Channel{
		{ID: "beam", Dir: in, Type: device.TypeDigital, Name: "Beam"},
		{ID: "goal", Dir: in, Type: device.TypeDigital, Name: "Goal"},
		{ID: "balls", Dir: in, Type: device.TypeCounter, Name: "Balls"},
		{ID: "tag", Dir: in, Type: device.TypeText, Name: "Tag"},
		{ID: "lamp", Dir: out, Type: device.TypeDigital, Name: "Lamp"},
		{ID: "strip", Dir: out, Type: device.TypeLEDStrip, Name: "Strip", Pixels: 30},
		{ID: "horn", Dir: out, Type: device.TypeSound, Name: "Horn"},
		{ID: "gate", Dir: out, Type: device.TypeRelay, Name: "Gate", Moving: true},
	}})
	require.NoError(t, err)
	require.NoError(t, f.m.Approve("box"))
	require.NoError(t, f.m.SetNothingMoves(ref("lamp"), true))
	f.b = New(Options{Devices: f.m, Database: db, Bus: events, Robot: fixedRobot(f.robot.Address()), Now: f.clock})
	require.NoError(t, f.b.SetDatabase(db))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f.ctx = ctx
	f.b.Start(ctx)
	return f
}

func (f *fixture) eventually(condition func() bool, message string) {
	f.t.Helper()
	require.Eventually(f.t, condition, 8*time.Second, 5*time.Millisecond, message)
}

func (f *fixture) tick(state string) {
	f.m.SetMatch(device.MatchInfo{Running: state == "running"})
	if state != "idle" {
		f.m.PrepareForMatch()
	}
	f.b.onOutputTick(&device.Snapshot{Clock: scoring.Clock{State: state}})
}

// connectRobotCode shares the sensors and returns the robot's program, as another client of the robot's server.
func (f *fixture) connectRobotCode() *nt4.Client {
	require.NoError(f.t, f.b.SetRobotLink(true))
	f.eventually(func() bool { return f.b.Status().Robot.Connected }, "the link never came up")
	code, err := nt4.Dial(f.ctx, f.robot.Address(), "robot-code")
	require.NoError(f.t, err)
	f.t.Cleanup(code.Close)
	return code
}

func (f *fixture) publish(code *nt4.Client, topic, kind string) *nt4.Publisher {
	publisher, err := code.Publish(topic, kind)
	require.NoError(f.t, err)
	return publisher
}

func sensorOf(status Status, channel string) SensorStatus {
	for _, sensor := range status.Sensors {
		if sensor.Channel == channel {
			return sensor
		}
	}
	return SensorStatus{}
}

func outputOf(status Status, channel string) OutputStatus {
	for _, output := range status.Outputs {
		if output.Channel == channel {
			return output
		}
	}
	return OutputStatus{}
}

func TestSensorsAreCountedAndShared(t *testing.T) {
	f := newFixture(t)
	f.connectRobotCode()
	for range 3 {
		f.box.SetInput("beam", 1)
		f.box.SetInput("beam", 0)
	}
	f.box.SetInput("beam", 1)
	f.box.SetInput("tag", "abc")
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Count/box/beam") == int64(4) }, "no count")
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Field/box/beam") == true }, "no value")
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Field/box/tag") == "abc" }, "no text")
	assert.Equal(t, true, f.robot.Value("/Galaxia/Field/box/Online"))
	assert.Equal(t, false, f.robot.Value("/Galaxia/Stopped"))
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Heartbeat") != nil }, "no heartbeat")

	assert.Equal(t, int64(4), *sensorOf(f.b.Status(), "beam").Count)
	f.b.ZeroCounts()
	assert.Equal(t, int64(0), *sensorOf(f.b.Status(), "beam").Count)
	f.box.SetInput("beam", 0)
	f.box.SetInput("beam", 1)
	f.eventually(func() bool { return *sensorOf(f.b.Status(), "beam").Count == 1 }, "not counted from zero")
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Count/box/beam") == int64(5) }, "robot code lost the total")

	f.b.SetField("the field stop is pressed", false)
	f.eventually(func() bool { return f.robot.Value("/Galaxia/StopReason") == "the field stop is pressed" }, "no stop")
	assert.Equal(t, true, f.robot.Value("/Galaxia/Stopped"))
	f.box.Disconnect()
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Field/box/Online") == false }, "not told that it went")
}

func TestRobotCodeSwitchesOnlyWhatAPersonAllowed(t *testing.T) {
	f := newFixture(t)
	code := f.connectRobotCode()
	strip := f.publish(code, "/Galaxia/Ask/box/strip", "string")
	require.NoError(t, strip.Set("blink red 300"))
	f.eventually(func() bool { return outputOf(f.b.Status(), "strip").Problem != "" }, "not refused")
	assert.Nil(t, f.box.Output("strip"))
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Problem") != nil }, "robot code is not told why")

	// The tick lets what is asked already through.
	require.NoError(t, f.b.LetRobotSwitch(ref("strip"), true))
	assert.Equal(t, &device.Command{P: "blink", C: []string{"#ff0000"}, Ms: 300}, f.box.Output("strip"))

	// A person's hand comes first, and gives it back.
	require.NoError(t, f.b.Switch(ref("strip"), &device.Command{P: "solid", C: []string{"#00ff00"}}))
	assert.Equal(t, "solid", f.box.Output("strip").P)
	require.NoError(t, f.b.Switch(ref("strip"), nil))
	assert.Equal(t, "blink", f.box.Output("strip").P)

	// Without the tick it goes off.
	require.NoError(t, f.b.LetRobotSwitch(ref("strip"), false))
	assert.Nil(t, f.box.Output("strip"))
	require.NoError(t, f.b.LetRobotSwitch(ref("strip"), true))
	assert.NotNil(t, f.box.Output("strip"))

	// When the robot goes, so does what it asked for.
	f.robot.CloseClientConnections()
	require.NoError(t, f.b.SetRobotLink(false))
	f.eventually(func() bool { return f.box.Output("strip") == nil }, "it stays on without the robot")
}

func TestNothingHereMovesAnything(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.m.AllowMotion())
	on := 1.0
	assert.ErrorContains(t, f.b.Switch(ref("gate"), &device.Command{V: &on}), "moves something")
	assert.ErrorContains(t, f.b.LetRobotSwitch(ref("gate"), true), "moves something")
	assert.ErrorContains(t, f.m.KeepOutput(ref("gate"), &device.Command{V: &on}), "moves something")

	// Not even with a setup that says so, or for a lamp that turns out to be a motor.
	require.NoError(t, f.b.LetRobotSwitch(ref("lamp"), true))
	require.NoError(t, f.b.change(func(set *model.BenchSet) error {
		set.RobotOutputs = append(set.RobotOutputs, "box/gate")
		return nil
	}))
	code := f.connectRobotCode()
	gate, lamp := f.publish(code, "/Galaxia/Ask/box/gate", "boolean"), f.publish(code, "/Galaxia/Ask/box/lamp", "boolean")
	require.NoError(t, gate.Set(true))
	require.NoError(t, lamp.Set(true))
	f.eventually(func() bool { return f.box.Output("lamp") != nil }, "the lamp stays off")
	assert.Nil(t, f.box.Output("gate"))
	f.m.SetMovingParts([]device.MovingPart{{ChannelRef: ref("lamp"), During: device.MoveAnyTime}})
	assert.False(t, isOn(f.box.Output("lamp")))
	for _, command := range f.box.History() {
		assert.False(t, command.Channel == "gate" && isOn(command.Command), "the gate moved")
	}
}

func isOn(command *device.Command) bool { return command != nil && command.V != nil && *command.V != 0 }

func TestAMatchTakesTheOutputs(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.b.LetRobotSwitch(ref("lamp"), true))
	code := f.connectRobotCode()
	lamp := f.publish(code, "/Galaxia/Ask/box/lamp", "boolean")
	require.NoError(t, lamp.Set(true))
	f.eventually(func() bool { return isOn(f.box.Output("lamp")) }, "the lamp stays off")
	require.NoError(t, f.b.Switch(ref("strip"), &device.Command{P: "solid", C: []string{"#00ff00"}}))

	f.tick("countdown")
	assert.Nil(t, f.box.Output("lamp"))
	assert.Nil(t, f.box.Output("strip"))
	f.tick("running")
	assert.ErrorContains(t, f.b.Switch(ref("strip"), &device.Command{P: "rainbow"}), "match is running")
	require.NoError(t, lamp.Set(false))
	require.NoError(t, lamp.Set(true))
	time.Sleep(50 * time.Millisecond)
	assert.Nil(t, f.box.Output("lamp"))
	// Afterwards the robot's program gets what it asks for, and a person's hand is not remembered.
	f.tick("post")
	assert.True(t, isOn(f.box.Output("lamp")))
	assert.Nil(t, f.box.Output("strip"))

	// A match of a tournament leaves the robots alone as soon as it is loaded.
	f.b.SetField("", true)
	assert.Nil(t, f.box.Output("lamp"))
	f.eventually(func() bool { return !f.b.Status().Robot.Connected }, "still connected in a tournament")
	assert.NotEmpty(t, f.b.Status().Robot.Problem)
	f.b.SetField("", false)
	f.eventually(func() bool { return f.b.Status().Robot.Connected }, "not connected again")
}

func TestWhatAHandSwitchedOnEndsByItself(t *testing.T) {
	f := newFixture(t)
	lit := func(channel string) bool { f.tick("idle"); return f.box.Output(channel) != nil }
	green := &device.Command{P: "solid", C: []string{"#00ff00"}}
	require.NoError(t, f.b.Switch(ref("strip"), green))
	f.advance(WatchTime - time.Second)
	assert.True(t, lit("strip"))
	f.b.Watched()
	f.advance(WatchTime - time.Second)
	assert.True(t, lit("strip"))
	f.advance(2 * time.Second)
	assert.False(t, lit("strip"), "on with nobody there")

	watch := func(d time.Duration) {
		for ; d > 0; d -= 10 * time.Second {
			f.advance(10 * time.Second)
			f.b.Watched()
		}
	}
	require.NoError(t, f.b.Switch(ref("strip"), green))
	watch(HandTime - 10*time.Second)
	assert.True(t, lit("strip"))
	watch(10 * time.Second)
	assert.False(t, lit("strip"), "on for too long")
}

// Only a person can tell whether a relay drives a lamp or a motor.
func TestAnOutputThatMayBeAMotorStaysOff(t *testing.T) {
	f := newFixture(t)
	on := &device.Command{V: new(float64)}
	*on.V = 1
	require.NoError(t, f.b.SetNothingMoves(ref("lamp"), false))
	assert.ErrorContains(t, f.b.Switch(ref("lamp"), on), "may be a motor")
	assert.ErrorContains(t, f.b.LetRobotSwitch(ref("lamp"), true), "may be a motor")
	assert.ErrorContains(t, f.m.KeepOutput(ref("lamp"), on), "may be a motor")
	require.NoError(t, f.b.change(func(set *model.BenchSet) error {
		set.RobotOutputs = append(set.RobotOutputs, "box/lamp")
		return nil
	}))
	code := f.connectRobotCode()
	require.NoError(t, f.publish(code, "/Galaxia/Ask/box/lamp", "boolean").Set(true))
	f.eventually(func() bool { return outputOf(f.b.Status(), "lamp").Problem != "" }, "not refused")
	assert.Nil(t, f.box.Output("lamp"))
	assert.False(t, *outputOf(f.b.Status(), "lamp").NothingMoves)
	assert.Nil(t, outputOf(f.b.Status(), "strip").NothingMoves)

	require.NoError(t, f.b.SetNothingMoves(ref("lamp"), true))
	assert.True(t, isOn(f.box.Output("lamp")), "what the robot asks for already")
	require.NoError(t, f.b.Switch(ref("lamp"), on))
	require.NoError(t, f.b.SetNothingMoves(ref("lamp"), false))
	assert.False(t, isOn(f.box.Output("lamp")), "it goes off at once")
	assert.False(t, outputOf(f.b.Status(), "lamp").ByHand)
	stored, err := f.db.GetDeviceByDeviceId("box")
	require.NoError(t, err)
	assert.Empty(t, stored.NothingMoves)

	for _, channel := range []string{"gate", "strip", "beam", "none"} {
		assert.Error(t, f.b.SetNothingMoves(ref(channel), true), channel)
	}
}

func TestStopwatch(t *testing.T) {
	f := newFixture(t)
	beam, goal := model.BenchTrigger{Device: "box", Channel: "beam"}, model.BenchTrigger{Device: "box", Channel: "goal"}
	id, err := f.b.SaveStopwatch(model.BenchStopwatch{Name: " Start to goal! ", Start: beam, Stop: goal, LongestSec: 10})
	require.NoError(t, err)
	assert.Equal(t, "start-to-goal", id)
	again, err := f.b.SaveStopwatch(model.BenchStopwatch{Name: "Start to goal", Start: beam, Stop: beam})
	require.NoError(t, err)
	assert.Equal(t, "start-to-goal-2", again)
	at := f.clock()
	pulse := func(channel string, after float64) {
		moment := at.Add(time.Duration(after * float64(time.Second)))
		f.b.input(ref(channel), 1.0, exactly(moment))
		f.b.input(ref(channel), 0.0, exactly(moment.Add(time.Millisecond)))
	}
	pulse("goal", 0) // Nothing started yet.
	pulse("beam", 1)
	pulse("goal", 3)
	pulse("goal", 3.5) // Only the first counts.
	pulse("beam", 5)
	pulse("beam", 6) // Started anew.
	pulse("goal", 9)
	pulse("beam", 20)
	pulse("goal", 40) // Too long.
	watch := f.b.Status().Stopwatches[0]
	assert.Equal(t, 2, watch.Count)
	assert.Equal(t, 3.0, *watch.Last)
	assert.Equal(t, 2.0, *watch.Best)
	assert.Equal(t, 2.5, *watch.Average)
	assert.InDelta(t, 0.7071, *watch.Spread, 0.001)
	assert.Contains(t, watch.Note, "longer than 10 seconds")
	assert.Equal(t, "Box, Beam turns on", watch.StartText)
	laps := f.b.Status().Stopwatches[1]
	assert.Equal(t, []float64{14, 1, 4}, []float64{laps.Runs[0].Seconds, laps.Runs[1].Seconds, laps.Runs[2].Seconds})

	// It survives a restart, a change of its name keeps the runs, and a change of what it measures does not.
	_, err = f.b.SaveStopwatch(model.BenchStopwatch{Id: id, Name: "Renamed", Start: beam, Stop: goal, LongestSec: 10})
	require.NoError(t, err)
	assert.Equal(t, 2, f.b.Status().Stopwatches[0].Count)
	require.NoError(t, f.b.SetDatabase(f.db))
	assert.Equal(t, "Renamed", f.b.Status().Stopwatches[0].Name)
	require.NoError(t, f.b.ClearRuns(id, true))
	assert.Equal(t, 1, f.b.Status().Stopwatches[0].Count)
	require.NoError(t, f.b.DeleteStopwatch(again))
	assert.Error(t, f.b.DeleteStopwatch(again))

	// A sensor that goes away ends a run.
	pulse("beam", 50)
	require.NotNil(t, f.b.Status().Stopwatches[0].Since)
	f.box.Disconnect()
	f.eventually(func() bool { return f.b.Status().Stopwatches[0].Since == nil }, "it runs on without its sensor")

	for _, bad := range []model.BenchStopwatch{
		{Name: "", Start: beam, Stop: goal}, {Name: "x", Start: beam}, {Name: "x", Start: beam, Stop: goal, LongestSec: -1},
		{Name: "x", Start: model.BenchTrigger{Device: "box", Channel: "tag"}, Stop: goal},
		{Name: "x", Start: model.BenchTrigger{Device: "box", Channel: "lamp"}, Stop: goal},
		{Name: "x", Start: model.BenchTrigger{Device: RobotDevice, Channel: "flies"}, Stop: goal},
	} {
		_, err = f.b.SaveStopwatch(bad)
		assert.Error(t, err, bad)
	}
}

// A stopwatch goes by what the robot does and by marks of its program, too.
func TestStopwatchByTheRobot(t *testing.T) {
	f := newFixture(t)
	goal := model.BenchTrigger{Device: "box", Channel: "goal"}
	_, err := f.b.SaveStopwatch(model.BenchStopwatch{
		Name: "Auto", Start: model.BenchTrigger{Device: RobotDevice, Channel: "auto"}, Stop: goal,
	})
	require.NoError(t, err)
	at := f.clock()
	f.b.handle(bus.Event{Type: "robot.enabled", Time: at.Add(time.Second), Data: map[string]any{
		"mode": "auto", "at": at.Format(time.RFC3339Nano),
	}})
	f.b.input(ref("goal"), 1.0, exactly(at.Add(2*time.Second)))
	assert.InDelta(t, 2, *f.b.Status().Stopwatches[0].Last, 0.001)

	_, err = f.b.SaveStopwatch(model.BenchStopwatch{
		Name: "Mark", Start: model.BenchTrigger{Device: MarkDevice, Channel: "shoot"},
		Stop: model.BenchTrigger{Device: MarkDevice, Channel: "shoot", Off: true},
	})
	require.NoError(t, err)
	shoot := f.publish(f.connectRobotCode(), "/Galaxia/Mark/shoot", "boolean")
	require.NoError(t, shoot.Set(false))
	require.NoError(t, shoot.Set(true))
	f.eventually(func() bool { return f.b.Status().Stopwatches[1].Since != nil }, "the mark does not start it")
	require.NoError(t, shoot.Set(false))
	f.eventually(func() bool { return f.b.Status().Stopwatches[1].Count == 1 }, "the mark does not stop it")
}

func TestAReplacedDeviceKeepsItsPlace(t *testing.T) {
	f := newFixture(t)
	beam := model.BenchTrigger{Device: "box", Channel: "beam"}
	_, err := f.b.SaveStopwatch(model.BenchStopwatch{Name: "Laps", Start: beam, Stop: beam})
	require.NoError(t, err)
	require.NoError(t, f.b.LetRobotSwitch(ref("lamp"), true))
	channels, err := f.b.ChannelsOf("box")
	require.NoError(t, err)
	assert.Equal(t, []string{"beam", "lamp"}, channels)
	require.NoError(t, f.b.MoveDevice("box", "crate", map[string]string{"beam": "ray", "lamp": "lamp"}))
	assert.Equal(t, []string{"crate/lamp"}, f.b.set.RobotOutputs)
	assert.Equal(t, model.BenchTrigger{Device: "crate", Channel: "ray"}, f.b.set.Stopwatches[0].Start)
}

func TestCommandFor(t *testing.T) {
	level, one := 0.5, 1.0
	text := "hello"
	for _, test := range []struct {
		kind  string
		value any
		want  *device.Command
	}{
		{device.TypeDigital, true, &device.Command{V: &one}},
		{device.TypeRelay, int64(3), &device.Command{V: &one}},
		{device.TypePWM, 0.5, &device.Command{V: &level}},
		{device.TypePWM, 7.0, &device.Command{V: &one}},
		{device.TypeDisplay, "hello", &device.Command{Text: &text}},
		{device.TypeDisplay, 0.5, &device.Command{V: &level}},
		{device.TypeSound, "buzzer", &device.Command{Play: "buzzer"}},
		{device.TypeLEDStrip, "Green", &device.Command{P: "solid", C: []string{"#00ff00"}}},
		{device.TypeLEDStrip, "chase #112233 red 250", &device.Command{P: "chase", C: []string{"#112233", "#ff0000"}, Ms: 250}},
		{device.TypeLEDStrip, "progress green 0.5", &device.Command{P: "progress", C: []string{"#00ff00"}, V: &level}},
		{device.TypeLEDStrip, "off", &device.Command{P: "off"}},
		{device.TypeLEDStrip, "", nil},
	} {
		command, err := CommandFor(test.kind, test.value)
		assert.NoError(t, err, test.value)
		assert.Equal(t, test.want, command, test.value)
	}
	for kind, value := range map[string]any{
		device.TypeDigital: "on", device.TypePWM: "half", device.TypeSound: 1.0, device.TypeLEDStrip: "sparkle red",
	} {
		_, err := CommandFor(kind, value)
		assert.Error(t, err, value)
	}
	for _, value := range []any{"blink", "red green blue", true, "   ", "red blink"} {
		_, err := CommandFor(device.TypeLEDStrip, value)
		assert.Error(t, err, value)
	}
}

func TestOnlyTeam(t *testing.T) {
	teams := []int{5987}
	robot := &OnlyTeam{Teams: func() []int { return teams }}
	assert.Equal(t, 5987, robot.Team())
	assert.Equal(t, "10.59.87.2", robot.Address())
	robot.Tried("10.59.87.2", false)
	assert.Equal(t, "10.0.100.82", robot.Address())
	robot.Tried("10.1.2.2", false) // Another robot's.
	robot.Tried("10.0.100.82", true)
	for range stayAtAnswer {
		robot.Tried("10.0.100.82", false)
		assert.Equal(t, "10.0.100.82", robot.Address())
	}
	robot.Tried("10.0.100.82", false)
	assert.Equal(t, "10.59.87.2", robot.Address())
	teams = []int{1, 2}
	assert.Equal(t, "", robot.Address())
	assert.Equal(t, 0, robot.Team())
}
