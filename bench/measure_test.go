package bench

import (
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
	"time"
)

var (
	beam  = model.BenchTrigger{Device: "box", Channel: "beam"}
	goal  = model.BenchTrigger{Device: "box", Channel: "goal"}
	balls = model.BenchTrigger{Device: "box", Channel: "balls"}
	start = model.BenchTrigger{Device: RobotDevice, Channel: "enabled"}
)

// set changes what the bench asks, while it runs.
func (f *fixture) set(change func(options *Options)) {
	f.b.mu.Lock()
	defer f.b.mu.Unlock()
	change(&f.b.options)
}

func (f *fixture) save(def model.BenchStopwatch) string {
	f.t.Helper()
	id, err := f.b.SaveStopwatch(def)
	require.NoError(f.t, err)
	return id
}

func (f *fixture) measured(id string) MeasurementStatus {
	f.t.Helper()
	status, _, err := f.b.Results(id)
	require.NoError(f.t, err)
	return status
}

func (f *fixture) pulse(channel string, at time.Time) {
	f.b.input(ref(channel), 1.0, exactly(at))
	f.b.input(ref(channel), 0.0, exactly(at.Add(time.Millisecond)))
}

func TestWhenAnEventHappened(t *testing.T) {
	heard := time.UnixMilli(1_800_000_000_000)
	event := func(data map[string]any) bus.Event { return bus.Event{Time: heard, Data: data} }
	for name, one := range map[string]struct {
		data  map[string]any
		at    time.Duration
		exact time.Duration
	}{
		"arrival":              {map[string]any{"via": "mqtt"}, 0, lateByNetwork},
		"a cable":              {map[string]any{"via": "serial"}, 0, lateByCable},
		"the device's time":    {map[string]any{"via": "mqtt", "ts": heard.UnixMilli() - 40}, -40 * time.Millisecond, clockOff},
		"a clock ahead":        {map[string]any{"ts": heard.UnixMilli() + 30}, 0, clockOff},
		"a clock never set":    {map[string]any{"via": "ws", "ts": int64(1234)}, 0, lateByNetwork},
		"the robot":            {map[string]any{"at": heard.Add(-time.Second)}, -time.Second, clockOff},
		"the robot, as a text": {map[string]any{"at": heard.Add(-time.Second).Format(time.RFC3339Nano)}, -time.Second, clockOff},
	} {
		at, exact := MomentOf(event(one.data))
		assert.Equal(t, one.at, at.Sub(heard), name)
		assert.Equal(t, one.exact, exact, name)
	}
	// Two events that arrive late are off by the difference only.
	_, exact := between(moment{heard, lateByNetwork, 0}, moment{heard, lateByNetwork, 0})
	assert.Equal(t, 0.05, exact)
	_, exact = between(moment{heard, clockOff, clockOff}, moment{heard, lateByNetwork, 0})
	assert.Equal(t, 0.06, exact)
}

func TestSpeedAndCount(t *testing.T) {
	f := newFixture(t)
	speed := f.save(model.BenchStopwatch{Name: "Speed", Kind: model.BenchSpeed, Start: beam, Stop: goal, DistanceM: 3})
	count := f.save(model.BenchStopwatch{Name: "Balls", Kind: model.BenchCount, Start: beam, Stop: balls, WindowSec: 10})
	at := f.clock()
	f.b.input(ref("balls"), 5.0, exactly(at.Add(-time.Second))) // A total from before.
	f.pulse("beam", at)
	f.b.input(ref("balls"), 7.0, exactly(at.Add(time.Second)))
	f.pulse("goal", at.Add(1500*time.Millisecond))
	f.b.input(ref("balls"), 8.0, exactly(at.Add(9*time.Second)))
	f.b.input(ref("balls"), 9.0, exactly(at.Add(10100*time.Millisecond))) // Too late.
	f.advance(10*time.Second + countSettles)
	f.tick("idle")
	assert.Equal(t, int64(3), *f.measured(count).Counted, "what happened in time may still arrive")
	f.advance(time.Millisecond)
	f.tick("idle")
	f.eventually(func() bool { return f.measured(count).Last != nil && f.measured(speed).Last != nil }, "no result")
	assert.Equal(t, 3.0, *f.measured(count).Last)
	assert.Equal(t, 2.0, *f.measured(speed).Last)

	// One that begins as soon as the last is over is not lost.
	at = f.clock()
	f.pulse("beam", at)
	f.b.input(ref("balls"), 10.0, exactly(at.Add(time.Second)))
	f.pulse("beam", at.Add(10200*time.Millisecond))
	f.b.input(ref("balls"), 14.0, exactly(at.Add(10300*time.Millisecond)))
	f.tick("idle")
	f.eventually(func() bool { return *f.measured(count).Last == 1 }, "the first of two in a row is lost")
	assert.Equal(t, int64(4), *f.measured(count).Counted)
	assert.Equal(t, "m/s", f.measured(speed).Unit)

	// Nearer than the field can see.
	f.b.input(ref("beam"), 1.0, moment{at.Add(20 * time.Second), lateByNetwork, 0})
	f.b.input(ref("goal"), 1.0, moment{at.Add(20*time.Second + 80*time.Millisecond), lateByNetwork, 0})
	assert.Contains(t, f.measured(speed).Note, "Too fast to tell")
	assert.Empty(t, f.b.Status().Stopwatches, "the app of 1.3.0 knows only times")

	for _, wrong := range []model.BenchStopwatch{
		{Name: "x", Kind: model.BenchSpeed, Start: beam, Stop: beam, DistanceM: 1},
		{Name: "x", Kind: model.BenchSpeed, Start: beam, Stop: goal},
		{Name: "x", Kind: model.BenchCount, Start: beam, Stop: goal},
		{Name: "x", Kind: "other", Start: beam, Stop: goal},
		{Name: "x", Kind: model.BenchTest, Stop: goal, Lamp: "box/gate", Times: 3, PauseSec: 1},
		{Name: "x", Kind: model.BenchTest, Stop: goal, Lamp: "box/strip", Times: 0, PauseSec: 1},
		{Name: "x", Kind: model.BenchTest, Stop: goal, Lamp: "box/horn", Times: 3, PauseSec: 1},
	} {
		_, err := f.b.SaveStopwatch(wrong)
		assert.Error(t, err, "%+v", wrong)
	}
}

func TestResultsAreKeptByProgram(t *testing.T) {
	f := newFixture(t)
	var lock sync.Mutex
	program := Program{Connected: true, Code: model.BenchCode{Version: "aaa", Branch: "main"}, Recording: "20261229-190000"}
	f.set(func(options *Options) {
		options.Program = func() Program { lock.Lock(); defer lock.Unlock(); return program }
	})
	id := f.save(model.BenchStopwatch{Name: "To goal", Start: start, Stop: goal})
	results := 0
	run := func(seconds ...float64) {
		for _, one := range seconds {
			at := f.clock()
			f.b.trigger(RobotDevice, "enabled", exactly(at))
			f.pulse("goal", at.Add(time.Duration(one*float64(time.Second))))
			f.advance(5 * time.Second)
			f.b.settle()
			results++
		}
	}
	run(2.0, 2.1, 1.9, 2.0, 2.05)
	assert.Equal(t, "none", f.measured(id).Verdict.State)
	lock.Lock()
	program.Code = model.BenchCode{Version: "bbb", Branch: "main"}
	lock.Unlock()
	run(1.5, 1.6)
	assert.Equal(t, "few", f.measured(id).Verdict.State)
	run(1.55, 1.5, 1.6)
	status, kept, err := f.b.Results(id)
	require.NoError(t, err)
	assert.Equal(t, "better", status.Verdict.State, status.Verdict.Words)
	assert.Contains(t, status.Verdict.Words, "Faster: 1.55 s on average, and 2.01 s with aaa on main")
	require.Len(t, status.Groups, 2)
	assert.Equal(t, "bbb on main", status.Groups[0].Words)
	assert.Equal(t, 5, status.Groups[0].Count)
	assert.Equal(t, 1.5, *status.Groups[0].Best)
	require.Len(t, kept, results)
	assert.Equal(t, "20261229-190000", kept[0].Recording)

	// The same program with something else tried is a group of its own.
	require.NoError(t, f.b.SetTrying("  kP   0.2 "))
	run(1.55, 1.5, 1.6, 1.52, 1.61)
	status = f.measured(id)
	assert.Equal(t, "kP 0.2 (bbb on main)", status.Groups[0].Words)
	assert.Equal(t, "same", status.Verdict.State, status.Verdict.Words)

	// One that somebody walked through is left out, and can come back.
	run(9)
	newest := func() Result { _, list, _ := f.b.Results(id); return list[0] }
	require.NoError(t, f.b.ClearRuns(id, true))
	assert.True(t, newest().LeftOut)
	assert.Equal(t, 5, f.measured(id).Groups[0].Count)
	require.NoError(t, f.b.LeaveOut(id, newest().Id, false))
	assert.Equal(t, 6, f.measured(id).Groups[0].Count)
	assert.Error(t, f.b.LeaveOut(id, 99999, true))

	// Everything is there after a restart, also under another name and limit, but not when it measures something else.
	require.NoError(t, f.b.SetDatabase(f.db))
	assert.Len(t, f.measured(id).Groups, 3)
	f.save(model.BenchStopwatch{Id: id, Name: "Other name", Start: start, Stop: goal, LongestSec: 5})
	assert.Len(t, f.measured(id).Groups, 3)
	f.save(model.BenchStopwatch{Id: id, Name: "Other name", Start: start, Stop: beam})
	assert.Empty(t, f.measured(id).Groups)
	require.NoError(t, f.b.SetDatabase(f.db))
	assert.Empty(t, f.measured(id).Groups)
}

// A program that says no version still has a group for each start of it.
func TestAProgramWithoutAVersion(t *testing.T) {
	f := newFixture(t)
	f.set(func(options *Options) {
		options.Program = func() Program { return Program{Connected: true} }
	})
	id := f.save(model.BenchStopwatch{Name: "Laps", Start: beam, Stop: beam})
	at := f.clock()
	f.b.handle(bus.Event{Type: "robot.connected", Time: at, Data: map[string]any{}})
	f.pulse("beam", at)
	f.pulse("beam", at.Add(time.Second))
	f.b.settle()
	f.b.handle(bus.Event{Type: "robot.connected", Time: at.Add(time.Minute), Data: map[string]any{}})
	f.pulse("beam", at.Add(2*time.Second))
	f.b.settle()
	require.Len(t, f.measured(id).Groups, 1, "only the radio was away")
	f.b.handle(bus.Event{Type: "robot.code_started", Time: at.Add(time.Hour), Data: map[string]any{}})
	f.pulse("beam", at.Add(3*time.Second))
	f.b.settle()
	require.Len(t, f.measured(id).Groups, 2)
	assert.Contains(t, f.measured(id).Groups[0].Words, "says no version")
}

func TestAFloodIsHeldBack(t *testing.T) {
	f := newFixture(t)
	marked := 0
	var lock sync.Mutex
	f.set(func(options *Options) {
		options.Mark = func(string, string, time.Time, time.Duration) { lock.Lock(); marked++; lock.Unlock() }
	})
	id := f.save(model.BenchStopwatch{Name: "Laps", Start: beam, Stop: beam})
	at := f.clock()
	for i := range 1000 {
		f.pulse("beam", at.Add(time.Duration(i)*10*time.Millisecond))
	}
	f.b.settle()
	f.eventually(func() bool { return f.measured(id).Groups != nil && len(f.measured(id).Groups) == 1 }, "no result")
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, mostResultsAMinute, f.measured(id).Groups[0].Count)
	assert.Contains(t, f.measured(id).Note, "left out")
	lock.Lock()
	assert.Equal(t, mostMarksAMinute, marked)
	lock.Unlock()
}

func TestOnlyTheNewestResultsAreKept(t *testing.T) {
	f := newFixture(t)
	id := f.save(model.BenchStopwatch{Name: "Laps", Start: beam, Stop: beam})
	for i := range keptResults + 5 {
		_, err := f.b.keep(model.BenchResult{Profile: f.b.profile, Measurement: id, Value: float64(i)})
		require.NoError(t, err)
	}
	stored, err := f.db.GetBenchResults(f.b.profile)
	require.NoError(t, err)
	assert.Len(t, stored, keptResults)
	assert.Equal(t, float64(keptResults+4), *f.measured(id).Last)
}

func TestLampTest(t *testing.T) {
	f := newFixture(t)
	def := model.BenchStopwatch{
		Name: "React", Kind: model.BenchTest, Lamp: "box/strip", Stop: goal, Times: 3, PauseSec: 3, LongestSec: 5,
	}
	id := f.save(def)
	lit := func() bool { f.tick("idle"); return f.box.Output("strip") != nil }
	untilLit := func() {
		t.Helper()
		require.False(t, lit())
		f.advance(1990 * time.Millisecond)
		require.False(t, lit(), "the pause is at least two thirds")
		f.advance(2020 * time.Millisecond)
		require.True(t, lit(), "and at most four thirds")
	}
	require.NoError(t, f.b.StartTest(id))
	assert.ErrorContains(t, f.b.StartTest(id), "goes on already")
	f.pulse("goal", f.clock()) // Too early: nothing to answer yet.
	untilLit()
	assert.Equal(t, "#00ff00", f.box.Output("strip").C[0])
	assert.True(t, f.measured(id).Test.LampOn)
	f.b.input(ref("goal"), 1.0, exactly(f.clock().Add(700*time.Millisecond)))
	assert.Nil(t, f.box.Output("strip"), "answered")
	f.b.input(ref("goal"), 0.0, exactly(f.clock().Add(800*time.Millisecond)))
	untilLit()
	f.advance(5100 * time.Millisecond) // No answer.
	assert.False(t, lit())
	assert.Equal(t, 1, f.measured(id).Test.Missed)
	untilLit()
	f.pulse("goal", f.clock().Add(500*time.Millisecond))
	assert.Nil(t, f.measured(id).Test, "that was the last")
	f.eventually(func() bool { groups := f.measured(id).Groups; return len(groups) == 1 && groups[0].Count == 2 }, "no results")
	assert.Equal(t, 1, f.measured(id).Groups[0].Missed)
	assert.Equal(t, 0.5, *f.measured(id).Groups[0].Best)

	// Whatever ends it takes the lamp off.
	for name, end := range map[string]func(){
		"a person":     func() { require.NoError(t, f.b.StopTest(id)) },
		"a match":      func() { f.tick("countdown") },
		"a tournament": func() { f.b.SetField("", true) },
		"a stop":       func() { f.b.SetField("the field stop is pressed", false) },
		"keep still": func() {
			f.m.StopMotion("a person")
			f.eventually(func() bool { return f.measured(id).Test == nil }, "goes on")
		},
		"nobody watching": func() { f.advance(WatchTime + time.Second) },
		"it is removed":   func() { require.NoError(t, f.b.DeleteStopwatch(id)); f.save(def) },
	} {
		require.NoError(t, f.m.AllowMotion())
		require.NoError(t, f.b.StartTest(id), name)
		untilLit()
		end()
		f.tick("idle")
		assert.Nil(t, f.box.Output("strip"), name)
		assert.Nil(t, f.measured(id).Test, name)
		f.b.SetField("", false)
	}
	f.b.SetField("", true)
	assert.Error(t, f.b.StartTest(id), "a match of a tournament is loaded")
	f.b.SetField("", false)
	f.box.Disconnect()
	assert.ErrorContains(t, f.b.StartTest(id), "not connected")
}

// The lamp of a test is one that the page may switch, also when that changes after the test was made.
func TestALampTestMovesNothing(t *testing.T) {
	f := newFixture(t)
	id := f.save(model.BenchStopwatch{Name: "React", Kind: model.BenchTest, Lamp: "box/lamp", Stop: goal, Times: 3, PauseSec: 1})
	require.NoError(t, f.b.StartTest(id))
	f.b.Watched()
	require.NoError(t, f.b.SetNothingMoves(ref("lamp"), false))
	f.advance(2 * time.Second)
	f.tick("idle")
	assert.False(t, isOn(f.box.Output("lamp")))
	assert.Contains(t, f.measured(id).Note, "may be a motor")
	assert.ErrorContains(t, f.b.StartTest(id), "may be a motor")
}

func TestScope(t *testing.T) {
	f := newFixture(t)
	at := f.clock()
	f.b.input(ref("beam"), 1.0, exactly(at.Add(-50*time.Second)))
	f.b.input(ref("beam"), 0.0, exactly(at.Add(-20*time.Second)))
	f.b.input(ref("beam"), 1.0, exactly(at.Add(-2*time.Second)))
	_, series := f.b.History([]string{"box/beam", "none/none"}, 30*time.Second)
	assert.Equal(t, []float64{-30, -20, -2}, series[0].Times)
	assert.Equal(t, []any{true, false, true}, series[0].Values)
	assert.Equal(t, "flag", series[0].Kind)
	assert.Empty(t, series[1].Times)
}

// A sensor's value is stamped with when it happened, and robot code reads the same value as ever.
func TestRobotCodeAndTheTimeOfAnEvent(t *testing.T) {
	f := newFixture(t)
	marks := make(chan string, 10)
	f.set(func(options *Options) {
		options.Mark = func(_, source string, _ time.Time, _ time.Duration) { marks <- source }
	})
	code := f.connectRobotCode()
	f.b.input(ref("beam"), 1.0, moment{at: time.Now().Add(-300 * time.Millisecond)})
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Field/box/beam") == true }, "no value")
	f.b.input(ref("beam"), 0.0, moment{at: time.Now().Add(-200 * time.Millisecond)})
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Field/box/beam") == false }, "no value")

	id := f.save(model.BenchStopwatch{
		Name: "Shot", Start: model.BenchTrigger{Device: MarkDevice, Channel: "shot"}, Stop: goal, LongestSec: 5,
	})
	shot := f.publish(code, "/Galaxia/Mark/shot", "boolean")
	require.NoError(t, shot.Set(true))
	require.NoError(t, shot.Set(false))
	f.eventually(func() bool { return f.measured(id).Since != nil }, "a mark that is on for no time is lost")
	f.pulse("goal", f.clock().Add(time.Second))
	f.b.settle()
	f.eventually(func() bool { return f.robot.Value("/Galaxia/Measure/shot") != nil }, "robot code is not told")
	assert.Contains(t, []string{<-marks, <-marks, <-marks}, "mark/shot")

	uses := f.publish(code, "/Galaxia/Uses/box/baem", "string")
	require.NoError(t, uses.Set("switch"))
	require.NoError(t, f.publish(code, "/Galaxia/Uses/box/beam", "string").Set("switch"))
	f.eventually(func() bool { return len(f.b.Status().Robot.Missing) == 1 }, "a wrong name is not told")
	assert.Equal(t, "box/baem", f.b.Status().Robot.Missing[0].Name)
}
