package battery

import (
	"fmt"
	"slices"
)

// How tired a battery seems.
const (
	Unknown = "unknown"
	Good    = "good"
	Worn    = "tired"
	WornOut = "retire"
)

const (
	leastSeconds = 20.0 // A shorter use says little, and so does
	leastDrop    = 0.8  // one in which the robot hardly drew anything, or
	fullVolts    = 12.2 // one that began with a battery that was not full.
	fewUses      = 3
	recentUses   = 5

	wornRatio, wornOutRatio = 1.35, 1.7
	// Without the current a harder practice looks like a worse battery, so the difference has to be plain in volts too.
	wornVolts, wornOutVolts = 0.6, 1.2
)

// Tired is an estimate of how tired a battery is: how far its voltage goes down, beside the best that this robot had.
type Tired struct {
	Level string   `json:"level"`
	Words string   `json:"words"`
	Ratio *float64 `json:"ratio"` // To the best one; 1 is as good.
	From  string   `json:"from"`  // What it goes by: voltage, or voltage and current, which is better.
}

const (
	fromVoltage = "voltage"
	fromCurrent = "current"
)

// working are the uses that say something of how tired a battery is.
func working(uses []*Use) []*Use {
	return slices.DeleteFunc(slices.Clone(uses), func(use *Use) bool {
		drop, known := use.drop()
		return !known || use.Seconds < leastSeconds || drop < leastDrop || *use.Start < fullVolts
	})
}

func recent[T any](uses []T) []T {
	return uses[max(0, len(uses)-recentUses):]
}

// judge says of each battery how tired it seems. Batteries are compared only on the same team's robot.
func judge(batteries []*Battery, uses map[string][]*Use) map[string]Tired {
	type measured struct {
		team int
		now  map[string]float64 // By what it is from.
	}
	mine := map[string]measured{}
	best := map[string]float64{} // By team and what it is from.
	key := func(team int, from string) string { return fmt.Sprint(team, from) }
	for _, battery := range batteries {
		all := working(uses[battery.Id])
		if len(all) == 0 {
			continue
		}
		one := measured{all[len(all)-1].Team, map[string]float64{}}
		numbers := map[string][]float64{}
		for _, use := range all {
			if use.Team != one.team {
				continue
			}
			drop, _ := use.drop()
			numbers[fromVoltage] = append(numbers[fromVoltage], drop)
			if use.MilliOhm != nil {
				numbers[fromCurrent] = append(numbers[fromCurrent], *use.MilliOhm)
			}
		}
		for from, list := range numbers {
			if len(list) < fewUses {
				continue
			}
			one.now[from] = median(recent(list))
			// How it was at first counts too: with a single battery there is no other to compare it with.
			lowest := min(one.now[from], median(list[:min(len(list), recentUses)]))
			if known, ok := best[key(one.team, from)]; !ok || lowest < known {
				best[key(one.team, from)] = lowest
			}
		}
		mine[battery.Id] = one
	}
	tired := map[string]Tired{}
	for _, battery := range batteries {
		one := mine[battery.Id]
		from := fromCurrent
		now, known := one.now[from]
		if !known {
			from = fromVoltage
			now, known = one.now[from]
		}
		if !known {
			tired[battery.Id] = Tired{Level: Unknown, Words: fmt.Sprintf(
				"It takes %d recordings of real driving, begun with it full, to tell.", fewUses)}
			continue
		}
		lowest := best[key(one.team, from)]
		ratio := round(now/lowest, 100)
		result := Tired{Level: Good, Ratio: &ratio, From: from, Words: "About as good as the best this robot had."}
		apart := func(volts float64) bool { return from == fromCurrent || now-lowest >= volts }
		more := fmt.Sprintf("Its voltage goes down %.0f%% more than with the best this robot had.", (ratio-1)*100)
		if ratio >= wornOutRatio && apart(wornOutVolts) {
			result.Level, result.Words = WornOut, more+" Do not take it to a match; test it, or retire it."
		} else if ratio >= wornRatio && apart(wornVolts) {
			result.Level, result.Words = Worn, more+" Keep it for work in the pit."
		}
		tired[battery.Id] = result
	}
	return tired
}
