// Package drills is the exercises of driver practice: what they ask, how one is played, and how a driver's results go
// over time. It knows nothing of the field; the field package gives it the clock, the sensors and the lamps.
package drills

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MinSeconds    = 10
	MaxSeconds    = 900 // As long as the longest free driving.
	MaxGoal       = 100
	MaxTargets    = 12
	MaxQuietSec   = 30
	MaxDrills     = 50
	MaxNameLength = 40
	defaultQuiet  = 2
	defaultGiveUp = 300
)

// PartPrefix comes before the id of a drill where it stands among the parts of a match.
const PartPrefix = "drill:"

var readyMade = []model.Drill{
	{DrillId: "two-minutes", Name: "Two minutes of cycles", Kind: model.DrillCycles, Seconds: 120},
	{DrillId: "ten-cycles", Name: "Ten cycles, fast", Kind: model.DrillFastest, Seconds: defaultGiveUp, Goal: 10},
	{DrillId: "follow", Name: "Follow the target", Kind: model.DrillTargets, Seconds: defaultGiveUp, Goal: 10,
		Targets: []model.DrillTarget{{Name: "Left"}, {Name: "Middle"}, {Name: "Right"}}},
	{DrillId: "six-minutes", Name: "Six minutes without a break", Kind: model.DrillEndurance, Seconds: 360},
}

// ReadyMade returns the drills that Galaxia comes with. None needs a device.
func ReadyMade() []model.Drill {
	list := slices.Clone(readyMade)
	for i := range list {
		list[i].Version = 1
		if list[i].Kind != model.DrillTargets {
			list[i].QuietSec = defaultQuiet
		}
		list[i].Targets = append([]model.DrillTarget{}, list[i].Targets...)
	}
	return list
}

// List puts what is stored over the ready-made drills: those first, then the ones people made, by name.
func List(stored []model.Drill) []model.Drill {
	list := ReadyMade()
	own := []model.Drill{}
	for _, drill := range stored {
		if at := slices.IndexFunc(list, func(one model.Drill) bool { return one.DrillId == drill.DrillId }); at >= 0 {
			list[at] = drill
		} else {
			own = append(own, drill)
		}
	}
	slices.SortStableFunc(own, func(a, b model.Drill) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return slices.DeleteFunc(append(list, own...), func(drill model.Drill) bool { return drill.Removed })
}

// Removed returns the ones that were taken off the list.
func Removed(stored []model.Drill) []model.Drill {
	return slices.DeleteFunc(slices.Clone(stored), func(drill model.Drill) bool { return !drill.Removed })
}

// Find returns the drill with an id, or nil.
func Find(list []model.Drill, id string) *model.Drill {
	for i := range list {
		if list[i].DrillId == id {
			return &list[i]
		}
	}
	return nil
}

// EndsByGoal reports whether a kind of drill is over when its goal is met, and not when its time is.
func EndsByGoal(kind string) bool {
	return kind == model.DrillFastest || kind == model.DrillTargets
}

// Prepare checks a drill that a person made or changed, clears what its kind does not use, and gives it its id and its
// version. list is the drills there are.
func Prepare(drill model.Drill, list, stored []model.Drill) (model.Drill, error) {
	drill.Name = strings.Join(strings.Fields(drill.Name), " ")
	if drill.Name == "" || utf8.RuneCountInString(drill.Name) > MaxNameLength {
		return drill, fmt.Errorf("give the drill a name of 1 to %d characters", MaxNameLength)
	}
	switch drill.Kind {
	case model.DrillCycles, model.DrillFastest, model.DrillTargets, model.DrillEndurance:
	default:
		return drill, fmt.Errorf("there is no kind of drill %q", drill.Kind)
	}
	if EndsByGoal(drill.Kind) {
		if drill.Goal < 1 || drill.Goal > MaxGoal {
			return drill, fmt.Errorf("it ends after 1 to %d", MaxGoal)
		}
		if drill.Seconds == 0 {
			drill.Seconds = defaultGiveUp
		}
	} else {
		drill.Goal = 0
	}
	if drill.Seconds < MinSeconds || drill.Seconds > MaxSeconds {
		return drill, fmt.Errorf("a drill lasts from %d seconds to %d minutes", MinSeconds, MaxSeconds/60)
	}
	if math.IsNaN(drill.QuietSec) || drill.QuietSec < 0 || drill.QuietSec > MaxQuietSec {
		return drill, fmt.Errorf("the pause after a cycle is 0 to %d seconds", MaxQuietSec)
	}
	if drill.Kind == model.DrillTargets {
		drill.Counter, drill.QuietSec = model.DrillInput{}, 0
		if len(drill.Targets) < 2 || len(drill.Targets) > MaxTargets {
			return drill, fmt.Errorf("it needs from 2 to %d targets", MaxTargets)
		}
		drill.Targets = slices.Clone(drill.Targets)
		if err := checkTargets(drill.Targets); err != nil {
			return drill, err
		}
	} else {
		drill.Targets = []model.DrillTarget{}
	}

	drill.Removed, drill.Version = false, 1
	if drill.DrillId == "" {
		if len(list) >= MaxDrills {
			return drill, fmt.Errorf("there are %d drills already: remove one first", MaxDrills)
		}
		drill.DrillId = freeId(drill.Name, list, stored)
		return drill, nil
	}
	old := Find(list, drill.DrillId)
	if old == nil {
		return drill, ErrNoDrill
	}
	if drill.Version = old.Version; !sameTask(*old, drill) {
		drill.Version++
	}
	return drill, nil
}

// ErrNoDrill is returned for a drill that does not exist, or no longer.
var ErrNoDrill = errors.New("there is no such drill any more")

func checkTargets(targets []model.DrillTarget) error {
	names, sensors, lamps := map[string]bool{}, map[string]bool{}, map[model.DrillLamp]bool{}
	for i := range targets {
		target := &targets[i]
		target.Name = strings.Join(strings.Fields(target.Name), " ")
		if target.Name == "" || utf8.RuneCountInString(target.Name) > 20 {
			return errors.New("give every target a name of 1 to 20 characters")
		}
		if key := strings.ToLower(target.Name); names[key] {
			return fmt.Errorf("two targets are called %s", target.Name)
		} else {
			names[key] = true
		}
		if target.Sensor.Device != "" {
			// A sensor that turns on and off again would reach two targets in one pass.
			key := target.Sensor.Device + "/" + target.Sensor.Channel
			if sensors[key] {
				return fmt.Errorf("%s has the sensor of another target", target.Name)
			}
			sensors[key] = true
		}
		if target.Lamp.Device != "" {
			if lamps[target.Lamp] {
				return fmt.Errorf("%s has the lamp of another target", target.Name)
			}
			lamps[target.Lamp] = true
		}
	}
	return nil
}

// sameTask reports whether results of the two can be compared: only names, and which device it is that sees or shows the
// same thing, may differ.
func sameTask(a, b model.Drill) bool {
	task := func(drill model.Drill) any {
		type target struct{ sensor, lamp bool }
		var targets []target
		for _, one := range drill.Targets {
			targets = append(targets, target{one.Sensor.Device != "", one.Lamp.Device != ""})
		}
		return []any{drill.Kind, drill.Seconds, drill.Goal, drill.QuietSec, drill.Counter.Device != "", targets}
	}
	return reflect.DeepEqual(task(a), task(b))
}

// freeId makes an id out of a name that no drill has, nor a removed one, whose results are still in the list of runs.
func freeId(name string, lists ...[]model.Drill) string {
	var id strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			id.WriteRune(r)
		} else if id.Len() > 0 && !strings.HasSuffix(id.String(), "-") {
			id.WriteByte('-')
		}
	}
	base := strings.Trim(id.String(), "-")
	if base == "" {
		base = "drill"
	}
	for n, candidate := 2, base; ; n++ {
		if !slices.ContainsFunc(lists, func(list []model.Drill) bool {
			return Find(list, candidate) != nil
		}) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
}

// Words says in one sentence what a drill asks.
func Words(drill *model.Drill) string {
	counted := "Somebody presses after each one."
	if drill.Counter.Device != "" {
		counted = "A sensor counts them."
	}
	switch drill.Kind {
	case model.DrillCycles:
		return fmt.Sprintf("As many cycles as you can in %s. %s", length(drill.Seconds), counted)
	case model.DrillFastest:
		return fmt.Sprintf("%d cycles, as fast as you can. %s", drill.Goal, counted)
	case model.DrillTargets:
		counted = "A sensor sees you there."
		if slices.ContainsFunc(drill.Targets, func(target model.DrillTarget) bool { return target.Sensor.Device == "" }) {
			counted = "Somebody presses when you are there."
			if slices.ContainsFunc(drill.Targets, func(target model.DrillTarget) bool { return target.Sensor.Device != "" }) {
				counted = "A sensor sees you there, or somebody presses."
			}
		}
		return fmt.Sprintf("Drive to each target as it is called, %d times. %s", drill.Goal, counted)
	}
	return fmt.Sprintf("Cycles for %s without a break: hold your pace. %s", length(drill.Seconds), counted)
}

func length(seconds int) string {
	switch {
	case seconds == 60:
		return "a minute"
	case seconds%60 == 0:
		return fmt.Sprintf("%d minutes", seconds/60)
	case seconds < 60:
		return fmt.Sprintf("%d seconds", seconds)
	}
	return fmt.Sprintf("%d:%02d minutes", seconds/60, seconds%60)
}

// Move makes a drill name a new device in place of an old one, and reports whether it named the old one.
func Move(drill *model.Drill, from, to string, channels map[string]string) bool {
	moved := false
	move := func(device, channel *string) {
		if *device == from {
			*device, moved = to, true
			if channels[*channel] != "" {
				*channel = channels[*channel]
			}
		}
	}
	move(&drill.Counter.Device, &drill.Counter.Channel)
	drill.Targets = slices.Clone(drill.Targets)
	for i := range drill.Targets {
		move(&drill.Targets[i].Sensor.Device, &drill.Targets[i].Sensor.Channel)
		move(&drill.Targets[i].Lamp.Device, &drill.Targets[i].Lamp.Channel)
	}
	return moved
}
