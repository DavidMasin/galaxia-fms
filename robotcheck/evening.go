// Why the robot lagged: what the points of the evening have in common.

package robotcheck

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/diag"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"time"
)

const (
	// A robot that sends more than this has little room left for its driver on a field.
	muchMbps = 6.0
	fewSlow  = 3
)

// slow reports whether a driver felt a point.
func slow(point robotdata.Point) bool {
	return point.State == robotdata.LinkSilent || point.DelayMs != nil && *point.DelayMs > float64(slowDelay/time.Millisecond) ||
		point.Late*20 > point.Asked
}

// Explain says in sentences how the connection was over the points and what its bad moments have in common. It only finds
// what goes together; that is a hint of where to look, and no proof.
func Explain(points []robotdata.Point) []string {
	there, bad := 0, []robotdata.Point{}
	for _, point := range points {
		if point.State != robotdata.LinkConnected && point.State != robotdata.LinkSilent {
			continue
		}
		there++
		if slow(point) {
			bad = append(bad, point)
		}
	}
	if there == 0 {
		return []string{"The robot was not connected in this time."}
	}
	length := time.Duration(there) * robotdata.PointLasts
	if len(bad) == 0 {
		return []string{fmt.Sprintf("The robot was connected for %s and answered in time all along.", spell(length))}
	}
	words := []string{fmt.Sprintf("The robot was connected for %s. In about %s of it, it was slow or gone.", spell(length),
		spell(time.Duration(len(bad))*robotdata.PointLasts))}
	if len(bad) < fewSlow {
		return append(words, "That is too little to say why.")
	}
	count := func(holds func(robotdata.Point) bool) int {
		number := 0
		for _, point := range bad {
			if holds(point) {
				number++
			}
		}
		return number
	}
	most := func(number int) bool { return number*2 > len(bad) }
	weak := count(func(point robotdata.Point) bool {
		return point.SignalDb != nil && *point.SignalDb < diag.SignalWatchDb || point.RxMbps != nil && *point.RxMbps < cautionMbps
	})
	full := count(func(point robotdata.Point) bool { return point.UsedMbps != nil && *point.UsedMbps > muchMbps })
	low := count(func(point robotdata.Point) bool {
		return point.Battery != nil && *point.Battery < diag.BrownoutRiskVolts+1
	})
	started := count(func(point robotdata.Point) bool { return point.Started })
	told := count(func(point robotdata.Point) bool { return point.SignalDb != nil || point.RxMbps != nil })
	found := false
	say := func(is bool, sentence string) {
		if is {
			found = true
			words = append(words, sentence)
		}
	}
	say(most(weak), "The radio's signal was weak in most of these moments. Look at where the robot was, and at its radio.")
	say(most(full), fmt.Sprintf("The robot sent much in most of these moments, over %.0f Mbit/s. "+
		"Look at camera pictures and logged values.", muchMbps))
	say(most(low), "The battery was very low in most of these moments. A robot that browns out loses its connection too.")
	say(most(started), "The robot's program started again in most of these moments. Look for a crash or a loose power cable.")
	if !found && !most(told) {
		words = append(words, "The field's radio told nothing for most of these moments, so whether it was the signal is not known.")
	} else if !found {
		words = append(words, "The signal was good, the battery held and little was sent. Look at the robot program's loop time and "+
			"at the computer and cables between here and the radio.")
	}
	return words
}

func spell(length time.Duration) string {
	if length < time.Minute {
		return fmt.Sprintf("%d seconds", int(length.Seconds()))
	}
	minutes := int(length.Round(time.Minute).Minutes())
	if minutes == 1 {
		return "a minute"
	}
	if minutes < 120 {
		return fmt.Sprintf("%d minutes", minutes)
	}
	return fmt.Sprintf("%.1f hours", length.Hours())
}
