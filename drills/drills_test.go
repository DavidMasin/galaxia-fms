package drills

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestReadyMadeDrillsAreValid(t *testing.T) {
	for _, drill := range ReadyMade() {
		prepared, err := Prepare(drill, ReadyMade(), nil)
		require.Nil(t, err, drill.Name)
		assert.Equal(t, 1, prepared.Version, drill.Name)
		assert.NotEmpty(t, Words(&drill))
	}
}

func TestPrepare(t *testing.T) {
	list := ReadyMade()
	target := func(names ...string) (targets []model.DrillTarget) {
		for _, name := range names {
			targets = append(targets, model.DrillTarget{Name: name})
		}
		return targets
	}
	for _, test := range []struct {
		drill   model.Drill
		problem string
	}{
		{model.Drill{Kind: "cycles", Seconds: 60}, "name"},
		{model.Drill{Name: "A", Kind: "dance", Seconds: 60}, "kind"},
		{model.Drill{Name: "A", Kind: "cycles", Seconds: 5}, "lasts from"},
		{model.Drill{Name: "A", Kind: "cycles", Seconds: 901}, "lasts from"},
		{model.Drill{Name: "A", Kind: "fastest"}, "ends after"},
		{model.Drill{Name: "A", Kind: "targets", Goal: 5, Targets: target("One")}, "from 2"},
		{model.Drill{Name: "A", Kind: "targets", Goal: 5, Targets: target("One", "one")}, "two targets"},
		{model.Drill{Name: "A", Kind: "targets", Goal: 5, Targets: []model.DrillTarget{
			{Name: "One", Sensor: model.DrillInput{Device: "d", Channel: "c"}},
			{Name: "Two", Sensor: model.DrillInput{Device: "d", Channel: "c", Off: true}},
		}}, "sensor of another"},
		{model.Drill{Name: "A", DrillId: "gone", Kind: "cycles", Seconds: 60}, "no such drill"},
	} {
		_, err := Prepare(test.drill, list, nil)
		assert.ErrorContains(t, err, test.problem)
	}

	made, err := Prepare(model.Drill{Name: " Load  & shoot! ", Kind: "cycles", Seconds: 60, Goal: 7}, list, nil)
	require.Nil(t, err)
	assert.Equal(t, "load-shoot", made.DrillId)
	assert.Equal(t, "Load & shoot!", made.Name)
	assert.Zero(t, made.Goal)
	removed := made
	removed.Removed = true
	again, err := Prepare(model.Drill{Name: "Load shoot", Kind: "cycles", Seconds: 60}, list, []model.Drill{removed})
	require.Nil(t, err)
	assert.Equal(t, "load-shoot-2", again.DrillId, "the results of the removed one are not taken over")

	list = List([]model.Drill{made})
	require.Len(t, list, 5)
	made.Name = "Other name"
	made, err = Prepare(made, list, nil)
	require.Nil(t, err)
	assert.Equal(t, 1, made.Version, "a name changes nothing that is compared")
	made.Seconds = 90
	made, err = Prepare(made, list, nil)
	require.Nil(t, err)
	assert.Equal(t, 2, made.Version)
	assert.Len(t, List([]model.Drill{{DrillId: "follow", Removed: true}}), 3)
}

func TestCyclesAreCountedBySensorAndPress(t *testing.T) {
	play := NewPlay(model.Drill{Kind: "fastest", Goal: 4, QuietSec: 2, Counter: model.DrillInput{Device: "goal", Channel: "beam"}})
	assert.False(t, play.Seen("goal", "beam", true, 1), "it turned off")
	assert.False(t, play.Seen("goal", "other", false, 1))
	assert.False(t, play.Seen("goal", "beam", false, -0.1), "before the start")
	assert.True(t, play.Seen("goal", "beam", false, 5))
	assert.False(t, play.Seen("goal", "beam", false, 6.9), "the second ball of the same cycle")
	assert.True(t, play.Seen("goal", "beam", false, 7.013))
	assert.Equal(t, 2.01, play.Last())
	require.Nil(t, play.Press(8))
	require.Nil(t, play.TakeBack())
	require.Nil(t, play.Press(9))
	assert.False(t, play.Done())
	require.Nil(t, play.Press(12))
	assert.True(t, play.Done())
	assert.Equal(t, []float64{5, 7.01, 9, 12}, play.Marks())
	assert.ErrorContains(t, play.Press(13), "over")
	assert.False(t, play.Seen("goal", "beam", false, 20))
}

func TestTargets(t *testing.T) {
	targets := []model.DrillTarget{
		{Name: "Left", Sensor: model.DrillInput{Device: "left", Channel: "plate"}}, {Name: "Middle"}, {Name: "Right"},
	}
	play := NewPlay(model.Drill{Kind: "targets", Goal: 200, Targets: targets})
	at, seen, last := 0.0, map[int]int{}, -1
	assert.ErrorContains(t, play.Press(0.1), "no target is lit")
	for range 200 {
		before := at
		for !play.Tick(at) {
			at += 0.01
		}
		assert.GreaterOrEqual(t, at-before, shortestDark-0.02)
		assert.LessOrEqual(t, at-before, longestDark+0.02)
		lit, _ := play.Lit()
		assert.NotEqual(t, last, lit, "never the same twice")
		last = lit
		seen[lit]++
		at += 1.5
		if lit == 0 {
			assert.False(t, play.Seen("right", "plate", false, at))
			assert.True(t, play.Seen("left", "plate", false, at))
		} else {
			assert.False(t, play.Seen("left", "plate", false, at), "another target")
			require.Nil(t, play.Press(at))
		}
	}
	assert.True(t, play.Done())
	assert.False(t, play.Tick(at+10))
	assert.Len(t, seen, 3)
	for _, count := range seen {
		assert.Greater(t, count, 30)
	}
	assert.InDelta(t, 1.5, play.Reached()[7].Seconds, 0.011)
	assert.NotNil(t, play.TakeBack())
}

func run(id int, driver, kind string, marks ...float64) model.PracticeRun {
	return model.PracticeRun{
		Id: id, Driver: driver, Marks: marks, Seconds: 60, StartedAt: time.Date(2026, 12, 1+id, 18, 0, 0, 0, time.UTC),
		Drill: &model.PracticeDrill{Id: "d", Version: 1, Kind: kind, Name: "D", Goal: 2, Finished: true},
	}
}

func TestCompareTellsPersonalBests(t *testing.T) {
	stopped := run(5, "Noa", "fastest", 3)
	stopped.Drill.Finished, stopped.Stopped = false, true
	late := run(6, "Noa", "fastest", 3)
	late.Drill.Finished = false
	changed := run(7, "Noa", "fastest", 90, 100)
	changed.Drill.Version = 2
	runs := []model.PracticeRun{ // The newest first.
		run(9, "", "fastest", 1, 2), run(8, "Noa", "fastest", 10, 21), changed, late, stopped, run(4, "Tal", "fastest", 9, 15),
		run(3, "noa ", "fastest", 9, 19.5), run(2, "Noa", "fastest", 9, 21), run(1, "Noa", "fastest", 10, 65.2),
	}
	Compare(runs)
	words := map[int]string{}
	for _, one := range runs {
		words[one.Id] = one.Standing.Words
	}
	assert.Equal(t, map[int]string{
		1: "1:05.20 min, your first result in this drill.",
		2: "Personal best! 21.00 s, 44.20 s faster than before.",
		3: "Personal best! 19.50 s, 1.50 s faster than before.",
		4: "15.00 s, your first result in this drill.",
		5: "Ended early, so it does not count.",
		6: "Time is up: 1 of 2.",
		7: "1:40.00 min, your first result in this drill.",
		8: "21.00 s. Your best is 19.50 s.",
		9: "2.00 s. Type the driver's name to keep personal bests.",
	}, words)
	assert.Equal(t, 3, runs[1].Best.RunId)
	assert.False(t, runs[1].Standing.Best)
	assert.Nil(t, runs[4].Result)

	endurance := []model.PracticeRun{run(2, "Noa", "endurance", 5, 10, 20, 40, 50), run(1, "Noa", "endurance", 5, 10)}
	Compare(endurance)
	assert.Equal(t, "Personal best! 5 cycles, 3 more than before. First half 3, second half 2.", endurance[0].Standing.Words)
}

func TestProgress(t *testing.T) {
	var runs []model.PracticeRun
	for id := 10; id >= 1; id-- {
		runs = append(runs, run(id, "Noa", "fastest", 5, float64(40-id)))
	}
	plain := model.PracticeRun{
		Id: 11, Driver: "Noa", GameId: "g", Part: "driving", PartName: "Driving only", Marks: []float64{4, 10, 18, 25}, Seconds: 60,
		StartedAt: time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC),
	}
	old := run(0, "Noa", "fastest", 5, 1)
	old.Drill.Version = 0
	runs = append(append([]model.PracticeRun{run(12, "Tal", "cycles", 3), plain}, runs...), old)
	progress := ProgressOf(runs, []model.Drill{{DrillId: "d", Name: "New name", Version: 1}}, "noa", time.UTC)
	assert.Equal(t, []string{"Tal", "Noa"}, []string{progress.Drivers[0].Name, progress.Drivers[1].Name})
	assert.Equal(t, 12, progress.Runs)
	assert.Equal(t, 11, progress.Days)
	require.Len(t, progress.Exercises, 2)
	drill := progress.Exercises[0]
	assert.Equal(t, "drill:d", drill.Id)
	assert.Equal(t, "New name", drill.Name)
	assert.Equal(t, 10, drill.Count)
	assert.Equal(t, 1, drill.Earlier)
	assert.Equal(t, 30.0, drill.Best.Value)
	assert.Equal(t, 34.5, drill.Typical.Value)
	assert.Equal(t, 32.0, drill.Recent.Value)
	assert.Equal(t, "better", drill.Trend)
	assert.Equal(t, 1, drill.Points[0].RunId)
	assert.True(t, drill.Points[9].Best)
	assert.Equal(t, 7.0, progress.Exercises[1].Best.Value)
	assert.Empty(t, progress.Exercises[1].Trend)
	assert.Empty(t, ProgressOf(runs, nil, "nobody", time.UTC).Exercises)
}

func TestAChatteringSensorIsOneCycle(t *testing.T) {
	play := NewPlay(model.Drill{Kind: "cycles", Seconds: 60, Counter: model.DrillInput{Device: "goal", Channel: "beam"}})
	counted := 0
	for i := range 100 {
		if play.Seen("goal", "beam", false, 1+float64(i)*0.01) {
			counted++
		}
	}
	assert.Equal(t, 4, counted, "one for each three tenths of a second")
}
