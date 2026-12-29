package drills

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/model"
	"math"
	"math/rand/v2"
	"slices"
)

// How long it is dark between two targets: a time nobody can guess, or drivers start before the light.
const (
	shortestDark = 0.5
	longestDark  = 2.0
	maxMarks     = 500
	// However short the pause of a drill is: a sensor that chatters is not many cycles.
	leastQuiet = 0.3
)

// Play is one drill being driven. Every time is in seconds since the start of the run.
type Play struct {
	drill   model.Drill
	random  func() float64 // From 0 up to 1.
	marks   []float64
	reached []model.PracticeTarget
	lit     int // Index of the target that is lit, or -1.
	last    int // The one before it, or -1.
	litAt   float64
	nextAt  float64
	quiet   float64 // Until when the sensor counts nothing.
}

// NewPlay begins a drill.
func NewPlay(drill model.Drill) *Play {
	play := &Play{drill: drill, random: rand.Float64, marks: []float64{}, reached: []model.PracticeTarget{}, lit: -1, last: -1}
	play.nextAt = play.dark()
	return play
}

func (play *Play) dark() float64 {
	return shortestDark + (longestDark-shortestDark)*play.random()
}

// Tick lights the next target when it is time, and reports whether it did.
func (play *Play) Tick(at float64) bool {
	if play.drill.Kind != model.DrillTargets || play.lit >= 0 || play.Done() || at < play.nextAt {
		return false
	}
	// Never the same twice: the robot is there already.
	next := int(play.random() * float64(len(play.drill.Targets)-1))
	if play.last < 0 {
		next = int(play.random() * float64(len(play.drill.Targets)))
	} else if next >= play.last {
		next++
	}
	play.lit, play.litAt = min(next, len(play.drill.Targets)-1), at
	return true
}

// Press counts a cycle, or the lit target as reached, because a person says so.
func (play *Play) Press(at float64) error {
	switch {
	case play.Done():
		return errors.New("the drill is over")
	case len(play.marks) >= maxMarks:
		return errors.New("this run has all the marks it can hold")
	case play.drill.Kind == model.DrillTargets && play.lit < 0:
		return errors.New("no target is lit; the next one comes in a moment")
	}
	play.count(at)
	return nil
}

// Seen takes in that a sensor turned on (or off, or counted), and reports whether that counted for the drill.
func (play *Play) Seen(device, channel string, off bool, at float64) bool {
	if play.Done() || len(play.marks) >= maxMarks || at < 0 {
		return false
	}
	is := func(input model.DrillInput) bool {
		return input.Device != "" && input == model.DrillInput{Device: device, Channel: channel, Off: off}
	}
	if play.drill.Kind == model.DrillTargets {
		if play.lit < 0 || at < play.litAt || !is(play.drill.Targets[play.lit].Sensor) {
			return false
		}
	} else if !is(play.drill.Counter) || at < play.quiet {
		return false
	}
	play.count(at)
	return true
}

func (play *Play) count(at float64) {
	at = hundredths(at)
	play.marks = append(play.marks, at)
	play.quiet = at + max(play.drill.QuietSec, leastQuiet)
	if play.lit >= 0 {
		play.reached = append(play.reached, model.PracticeTarget{
			Name: play.drill.Targets[play.lit].Name, Lit: hundredths(play.litAt),
			Seconds: hundredths(max(0, at-hundredths(play.litAt))),
		})
		play.last, play.lit, play.nextAt = play.lit, -1, at+play.dark()
	}
}

// TakeBack forgets the last cycle.
func (play *Play) TakeBack() error {
	switch {
	case play.drill.Kind == model.DrillTargets:
		return errors.New("a target that was reached cannot be taken back; end the drill and start again")
	case play.Done():
		return errors.New("the drill is over")
	case len(play.marks) == 0:
		return errors.New("this run has no mark")
	}
	play.marks = play.marks[:len(play.marks)-1]
	return nil
}

// Done reports whether the goal is met. A drill that goes by the clock never is.
func (play *Play) Done() bool {
	return EndsByGoal(play.drill.Kind) && len(play.marks) >= play.drill.Goal
}

// Marks returns when each cycle or target was, for the record of the run.
func (play *Play) Marks() []float64 { return slices.Clone(play.marks) }

// Reached returns the targets that were reached.
func (play *Play) Reached() []model.PracticeTarget { return slices.Clone(play.reached) }

// Lit returns the index of the target that is lit and since when, or -1.
func (play *Play) Lit() (int, float64) { return play.lit, hundredths(play.litAt) }

// Last returns how long the last cycle or target took, or 0. The first cycle is counted from the start.
func (play *Play) Last() float64 {
	if n := len(play.reached); n > 0 {
		return play.reached[n-1].Seconds
	}
	switch n := len(play.marks); n {
	case 0:
		return 0
	case 1:
		return play.marks[0]
	default:
		return hundredths(play.marks[n-1] - play.marks[n-2])
	}
}

func hundredths(value float64) float64 {
	return math.Round(value*100) / 100
}
