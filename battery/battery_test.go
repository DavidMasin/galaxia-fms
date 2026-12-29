package battery

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type pretendRobot struct {
	status     robotdata.Status
	recordings []robotdata.Recording // Newest first.
	series     map[string][]robotdata.Series
}

func (robot *pretendRobot) Team() int                { return robot.status.Team }
func (robot *pretendRobot) Status() robotdata.Status { return robot.status }
func (robot *pretendRobot) Recordings(robotdata.Query) ([]robotdata.Recording, int64) {
	return robot.recordings, 0
}

func (robot *pretendRobot) Summary(id string) ([]robotdata.ValueSummary, error) {
	if robot.series[id] == nil {
		return nil, robotdata.ErrNoRecording
	}
	values := []robotdata.ValueSummary{}
	for _, series := range robot.series[id] {
		values = append(values, robotdata.ValueSummary{Name: series.Name, Kind: "number", Changes: len(series.Times)})
	}
	return values, nil
}

func (robot *pretendRobot) SeriesOf(id string, names []string, _ int, _, _ float64) ([]robotdata.Series, error) {
	return robot.series[id], nil
}

type harness struct {
	*Keeper
	t      *testing.T
	robot  *pretendRobot
	clock  time.Time
	events *bus.Subscription
}

func newHarness(t *testing.T) *harness {
	robot := &pretendRobot{status: robotdata.Status{Team: 254}, series: map[string][]robotdata.Series{}}
	events := bus.New(10)
	h := &harness{t: t, robot: robot, clock: time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC),
		events: events.Subscribe([]string{"robot"}, 1000)}
	h.Keeper = New(filepath.Join(t.TempDir(), "batteries.json"), robot, events)
	h.now = func() time.Time { return h.clock }
	return h
}

func (h *harness) add(names ...string) {
	for _, name := range names {
		_, err := h.Add(name)
		require.NoError(h.t, err)
	}
}

// robotIs has the robot stay as it is for a time.
func (h *harness) robotIs(connected, enabled bool, volts float64, length time.Duration) {
	h.robot.status.Connected, h.robot.status.Enabled, h.robot.status.Battery = connected, nil, nil
	if connected {
		h.robot.status.Enabled, h.robot.status.Battery = &enabled, &volts
	}
	for end := h.clock.Add(length); h.clock.Before(end); h.clock = h.clock.Add(lookEvery) {
		h.watch(h.robot.status, h.clock)
	}
}

func (h *harness) question() string {
	if question := h.View(0).Question; question != nil {
		return question.Kind
	}
	return ""
}

func (h *harness) inRobot() string {
	if current := h.View(0).Current; current != nil {
		return current.Battery
	}
	return ""
}

// record makes a recording of driving in which the voltage goes from full down by drop, with the current that takes it.
func (h *harness) record(drop, milliOhm float64) string {
	id := fmt.Sprintf("r%d", len(h.robot.recordings))
	start, low := 12.8, 12.8-drop
	volts := robotdata.Series{Name: "/Robot/BatteryVoltage", Kind: "number"}
	amps := robotdata.Series{Name: "/PD/TotalCurrent", Kind: "number"}
	for i := range 600 {
		load := math.Abs(math.Sin(float64(i) / 20))
		volts.Times, volts.Values = append(volts.Times, float64(i)/10), append(volts.Values, any(start-drop*load))
		if milliOhm > 0 {
			amps.Times, amps.Values = append(amps.Times, float64(i)/10), append(amps.Values, any(drop*load/milliOhm*1000))
		}
	}
	h.robot.series[id] = []robotdata.Series{volts, amps}
	recording := robotdata.Recording{Id: id, Team: h.robot.status.Team, Started: h.clock, Seconds: 60,
		Modes:        []robotdata.ModeChange{{Mode: "teleop", At: 0}, {Mode: "disabled", At: 30}, {Mode: "teleop", At: 35}},
		BatteryStart: &start, BatteryLow: &low}
	h.robot.recordings = append([]robotdata.Recording{recording}, h.robot.recordings...)
	h.robot.status.Newest = &recording
	h.clock = h.clock.Add(2 * time.Minute)
	for h.work() {
	}
	return id
}

func TestQuestions(t *testing.T) {
	for _, test := range []struct {
		name           string
		before, after  float64
		drove          bool
		off, said      time.Duration
		none           bool
		asks, asksNone string
	}{
		{name: "another battery", before: 12.0, after: 12.9, off: time.Minute, asks: askChanged},
		{name: "the same battery", before: 12.0, after: 12.1, off: time.Minute},
		{name: "recovers after driving", before: 12.0, after: 12.5, drove: true, off: time.Minute},
		{name: "another one after driving", before: 11.9, after: 12.8, drove: true, off: time.Minute, asks: askChanged},
		{name: "the radio dropped", before: 12.0, after: 12.9, off: 5 * time.Second},
		{name: "a worse one", before: 12.8, after: 12.0, off: time.Minute},
		{name: "nobody said which", before: 12.0, after: 12.1, off: time.Minute, none: true, asks: askWhich},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newHarness(t)
			h.add("One", "Two")
			if !test.none {
				require.NoError(t, h.PutIn("1", "Dana", time.Time{}))
				h.clock = h.clock.Add(time.Hour)
			}
			h.robotIs(true, false, test.before, 2*time.Minute)
			if test.drove {
				h.robotIs(true, true, test.before-1, time.Minute)
				h.robotIs(true, false, test.before, 10*time.Second)
			}
			if test.none {
				assert.Equal(t, askWhich, h.question())
				require.NoError(t, h.Same())
			}
			h.robotIs(false, false, 0, test.off)
			h.robotIs(true, false, test.after, 10*time.Second)
			assert.Equal(t, test.asks, h.question())
			if test.asks == askChanged {
				assert.Equal(t, "2", h.View(0).Question.Guess)
			}
		})
	}
}

func TestWhoSaysItFirstIsNotAsked(t *testing.T) {
	h := newHarness(t)
	h.add("One", "Two")
	require.NoError(t, h.PutIn("1", "Dana", time.Time{}))
	h.clock = h.clock.Add(time.Hour)
	h.robotIs(true, false, 11.8, 2*time.Minute)
	assert.Equal(t, Now, h.Advice().Level)
	require.NoError(t, h.PutIn("2", "Dana", time.Time{}))
	h.robotIs(true, false, 11.8, time.Minute) // It is still in while somebody fetches the other one.
	assert.Empty(t, h.Advice().Level)
	h.robotIs(false, false, 0, time.Minute)
	h.robotIs(true, false, 12.9, 10*time.Second)
	assert.Empty(t, h.question())
	assert.Equal(t, "2", h.inRobot())
}

func TestTheAnswerCountsFromTheChange(t *testing.T) {
	h := newHarness(t)
	h.add("One", "Two", "Three")
	require.NoError(t, h.PutIn("1", "Dana", time.Time{}))
	h.clock = h.clock.Add(time.Hour)
	h.robotIs(true, false, 12, 2*time.Minute)
	first := h.record(3, 0)
	h.robotIs(false, false, 0, time.Minute)
	h.robotIs(true, false, 12.9, 10*time.Second)
	require.Equal(t, askChanged, h.question())
	second := h.record(3, 0) // Nobody has answered yet.
	batteryOf := func(id string) string {
		for _, use := range h.kept.Uses {
			if use.Recording == id {
				return use.Battery
			}
		}
		return "?"
	}
	assert.Equal(t, "1", batteryOf(second))
	require.NoError(t, h.PutIn("2", "Noa", time.Time{}))
	assert.Equal(t, []string{"1", "2"}, []string{batteryOf(first), batteryOf(second)})
	view := h.View(0)
	assert.Nil(t, view.Question)
	assert.Equal(t, 1, view.Current.Uses)
	assert.Equal(t, 55.0, view.Current.Seconds)
	assert.NotNil(t, view.Batteries[0].RestingSince)
	assert.True(t, view.Batteries[1].InRobot)

	// What somebody said of one recording stays.
	require.NoError(t, h.Assign(second, "3"))
	h.clock = h.clock.Add(time.Hour)
	h.robotIs(true, false, 12, 2*time.Minute)

	// Changed twice, and nobody answered: whose recordings those were is not known.
	h.robotIs(false, false, 0, time.Minute)
	h.robotIs(true, false, 12.9, 10*time.Second)
	between := h.record(3, 0)
	h.robotIs(true, false, 12, 2*time.Minute)
	h.robotIs(false, false, 0, time.Minute)
	h.robotIs(true, false, 12.9, 10*time.Second)
	assert.Equal(t, askWhich, h.question())
	assert.Empty(t, h.inRobot())
	assert.Equal(t, []string{"3", ""}, []string{batteryOf(second), batteryOf(between)})
	assert.Equal(t, 1, h.View(0).Unassigned)

	// All of it is there after Galaxia was closed.
	again := New(h.path, h.robot, nil)
	assert.Equal(t, h.View(0).Batteries, again.View(0).Batteries)
}

// Whatever reaches the robot can say what it likes. However often it does, it makes one question and few events.
func TestAFloodOfJumps(t *testing.T) {
	h := newHarness(t)
	h.add("One")
	require.NoError(t, h.PutIn("1", "", time.Time{}))
	h.clock = h.clock.Add(time.Hour)
	for range 200 {
		h.robotIs(true, false, 5, time.Minute)
		h.robotIs(false, false, 0, 10*time.Second)
		h.robotIs(true, false, 13, 10*time.Second)
		h.robotIs(true, true, 1, 10*time.Second)
	}
	assert.Equal(t, askWhich, h.question())
	assert.LessOrEqual(t, len(h.kept.Stints), 1)
	assert.Empty(t, h.kept.Uses)
	info, err := os.Stat(h.path)
	require.NoError(t, err)
	assert.Less(t, info.Size(), int64(2000))
}

func TestAdvice(t *testing.T) {
	for _, test := range []struct {
		name    string
		enabled bool
		volts   float64
		length  time.Duration
		level   string
	}{
		{"full", false, 12.7, time.Minute, ""},
		{"half", false, 12.1, time.Minute, Soon},
		{"empty", false, 11.5, time.Minute, Now},
		{"only just disabled", false, 11.5, 10 * time.Second, ""},
		{"drives well", true, 10.5, time.Minute, ""},
		{"a short dip", true, 7.5, time.Second, ""},
		{"sags", true, 9.2, 10 * time.Second, Soon},
		{"sags deep", true, 7.5, 5 * time.Second, Now},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newHarness(t)
			h.add("One")
			require.NoError(t, h.PutIn("1", "", time.Time{}))
			h.robotIs(true, test.enabled, test.volts, test.length)
			assert.Equal(t, test.level, h.Advice().Level)
			if test.level == "" {
				return
			}
			assert.Contains(t, h.Advice().Words, "Change battery One")
			// It does not come back at once after somebody heard it, and never for a battery that rests a little.
			h.robotIs(true, false, 12.4, time.Minute)
			assert.Equal(t, test.level, h.Advice().Level)
			require.NoError(t, h.Same())
			h.robotIs(true, false, 12.4, time.Minute)
			assert.Empty(t, h.Advice().Level)
		})
	}
}

func TestTired(t *testing.T) {
	for _, test := range []struct {
		name                         string
		goodDrop, goodOhm, bad, ohms float64
		level, from                  string
	}{
		{"as good", 3, 0, 3.2, 0, Good, fromVoltage},
		{"tired", 3, 0, 4.3, 0, Worn, fromVoltage},
		{"worn out", 3, 0, 5.4, 0, WornOut, fromVoltage},
		{"a small difference of little driving", 0.9, 0, 1.3, 0, Good, fromVoltage},
		{"a harder practice, by the current", 2, 15, 4, 16, Good, fromCurrent},
		{"worn out, by the current", 3, 15, 3, 28, WornOut, fromCurrent},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newHarness(t)
			h.add("One", "Two")
			for range fewUses {
				require.NoError(t, h.PutIn("1", "", time.Time{}))
				h.record(test.goodDrop, test.goodOhm)
				require.NoError(t, h.PutIn("2", "", time.Time{}))
				if h.View(0).Batteries[1].Uses < fewUses-1 {
					assert.Equal(t, Unknown, h.View(0).Batteries[1].Tired.Level)
				}
				h.record(test.bad, test.ohms)
			}
			seen := h.View(0).Batteries
			assert.Equal(t, Good, seen[0].Tired.Level)
			assert.Equal(t, test.level, seen[1].Tired.Level, seen[1].Tired.Words)
			assert.Equal(t, test.from, seen[1].Tired.From)
			if test.ohms > 0 {
				assert.InDelta(t, test.ohms, *seen[1].MilliOhm, 0.5)
			}
		})
	}
}

func TestNext(t *testing.T) {
	h := newHarness(t)
	assert.Nil(t, h.View(0).Next)
	h.add("One", "Two", "Three")
	next := func() string {
		if next := h.View(0).Next; next != nil {
			return next.Battery
		}
		return ""
	}
	require.NoError(t, h.PutIn("1", "", time.Time{}))
	assert.Equal(t, "2", next())
	for _, id := range []string{"2", "3", "1"} {
		h.clock = h.clock.Add(20 * time.Minute)
		require.NoError(t, h.PutIn(id, "", time.Time{}))
	}
	assert.Equal(t, "2", next(), "it is out the longest")
	yes := true
	require.NoError(t, h.Change("3", Change{Charged: &yes}))
	assert.Equal(t, "3", next(), "somebody says it is charged")
	require.NoError(t, h.Change("3", Change{Aside: &yes}))
	require.NoError(t, h.Change("2", Change{Retired: &yes}))
	assert.Empty(t, next())
}

func TestWhatPeopleEnter(t *testing.T) {
	h := newHarness(t)
	h.add("One", "Two")
	_, err := h.Add(" one ")
	assert.ErrorIs(t, err, errNameTaken)
	_, err = h.Add(" ")
	assert.Error(t, err)
	month, wrong := "2025-01", "last year"
	assert.NoError(t, h.Change("1", Change{Bought: &month}))
	assert.Error(t, h.Change("1", Change{Bought: &wrong}))
	assert.ErrorIs(t, h.PutIn("9", "", time.Time{}), ErrNoBattery)
	assert.Error(t, h.PutIn("1", "", h.clock.Add(time.Hour)))
	require.NoError(t, h.Delete("2"))
	h.add("Three")
	assert.Equal(t, "3", h.View(0).Batteries[1].Id, "the label of a deleted battery must not open another one")

	// A file that cannot be read is kept.
	require.NoError(t, os.WriteFile(h.path, []byte("{broken"), 0o644))
	again := New(h.path, h.robot, nil)
	assert.Empty(t, again.View(0).Batteries)
	kept, err := filepath.Glob(h.path + ".*.broken")
	assert.NoError(t, err)
	assert.Len(t, kept, 1)
}

func TestTheOldestUsesGo(t *testing.T) {
	h := newHarness(t)
	for i := range mostUses + 5 {
		h.kept.Uses = append(h.kept.Uses, &Use{Recording: fmt.Sprint(i), Started: h.clock})
	}
	require.NoError(t, h.save())
	assert.Len(t, h.kept.Uses, mostUses)
	assert.Equal(t, "5", h.kept.Uses[0].Recording)
	info, err := os.Stat(h.path)
	require.NoError(t, err)
	assert.Less(t, info.Size(), int64(8<<20))
}

func TestMovingToAnotherComputer(t *testing.T) {
	h := newHarness(t)
	h.add("One", "Two")
	require.NoError(t, h.PutIn("1", "Dana", time.Time{}))
	h.record(3, 15)
	data, count, err := h.Export()
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	other := newHarness(t)
	other.add("Another")
	require.NoError(t, other.Import(data))
	assert.Equal(t, h.View(0).Batteries, other.View(0).Batteries)
	assert.Equal(t, h.View(0).Current, other.View(0).Current)
	again := New(other.path, other.robot, nil)
	assert.Equal(t, h.View(0).Batteries, again.View(0).Batteries, "it is on the disk too")
	other.add("Three")
	assert.Equal(t, "3", other.View(0).Batteries[2].Id)

	for name, damaged := range map[string]string{
		"no JSON":            "{",
		"nothing in a place": `{"batteries":[null]}`,
		"no name":            `{"batteries":[{"id":"1"}]}`,
		"an odd id":          `{"batteries":[{"id":"../1","name":"x"}]}`,
		"an id twice":        `{"batteries":[{"id":"1","name":"x"},{"id":"1","name":"y"}]}`,
		"an unknown battery": `{"batteries":[],"stints":[{"battery":"4"}]}`,
	} {
		assert.ErrorIs(t, other.Import(damaged), errDamaged, name)
	}
	assert.Len(t, other.View(0).Batteries, 3)
}
