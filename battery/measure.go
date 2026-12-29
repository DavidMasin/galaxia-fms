package battery

import (
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"math"
	"slices"
	"strings"
)

const (
	step        = 0.05 // Seconds between two looks at a recording; values come at most ten times a second.
	loadShare   = 0.05
	leastSpread = 40.0 // Amperes that the current has to vary by before it says anything of the resistance.
	leastFit    = 0.5
	mostAmps    = 1000.0
)

// leafOf is the last part of a value's name, without what libraries write differently.
func leafOf(name string) string {
	leaf := strings.ToLower(name[strings.LastIndex(name, "/")+1:])
	return strings.NewReplacer("_", "", " ", "").Replace(leaf)
}

// topicsOf finds the battery's voltage and the current of the whole robot among the values of a recording. A roboRIO's own
// input current, which logging libraries call the battery's, is not the robot's, so it does not count.
func topicsOf(values []robotdata.ValueSummary) (volts, amps string) {
	bestVolts, bestAmps := -1, -1
	for _, value := range values {
		if value.Kind != "number" {
			continue
		}
		switch leaf := leafOf(value.Name); {
		case leaf == "batteryvoltage":
			if value.Changes+1 > bestVolts {
				volts, bestVolts = value.Name, value.Changes+1
			}
		case value.Name == "/sys/battery" && volts == "":
			volts, bestVolts = value.Name, 0
		case leaf == "totalcurrent" || leaf == "totalcurrentamps":
			if value.Changes > bestAmps {
				amps, bestAmps = value.Name, value.Changes
			}
		}
	}
	return volts, amps
}

// enabledSpans are the times that the robot was enabled in a recording.
func enabledSpans(recording robotdata.Recording) [][2]float64 {
	spans := [][2]float64{}
	from := -1.0
	for _, change := range recording.Modes {
		if on := change.Mode != robotdata.EndDisabled; on && from < 0 {
			from = change.At
		} else if !on && from >= 0 {
			spans, from = append(spans, [2]float64{from, change.At}), -1
		}
	}
	if from >= 0 && recording.Seconds > from {
		spans = append(spans, [2]float64{from, recording.Seconds})
	}
	return spans
}

// walk goes through a series, which holds each value until the next one.
type walk struct {
	series robotdata.Series
	next   int
	value  float64
	known  bool
}

func (walk *walk) at(second float64) (float64, bool) {
	for walk.next < len(walk.series.Times) && walk.series.Times[walk.next] <= second {
		walk.value, walk.known = walk.series.Values[walk.next].(float64)
		walk.next++
	}
	return walk.value, walk.known
}

// measure says what a battery did in a recording.
func measure(recording robotdata.Recording, volts, amps robotdata.Series) Use {
	use := Use{Recording: recording.Id, Team: recording.Team, Started: recording.Started}
	spans := enabledSpans(recording)
	for _, span := range spans {
		use.Seconds += span[1] - span[0]
	}
	use.Seconds = round(use.Seconds, 10)
	use.Start, use.Low = recording.BatteryStart, recording.BatteryLow

	voltage, current := walk{series: volts}, walk{series: amps}
	seen, pairs := []float64{}, [][2]float64{}
	for _, span := range spans {
		for i := 0; ; i++ {
			second := span[0] + float64(i)*step
			if second >= span[1] {
				break
			}
			v, known := voltage.at(second)
			a, drawn := current.at(second)
			if !known || v <= 0 || v >= 30 {
				continue
			}
			seen = append(seen, v)
			if drawn && a >= 0 && a <= mostAmps {
				pairs = append(pairs, [2]float64{a, v})
			}
		}
	}
	if len(seen) > 0 {
		slices.Sort(seen)
		load := round(seen[int(float64(len(seen))*loadShare)], 100)
		use.Load = &load
	}
	use.MilliOhm = resistance(pairs)
	return use
}

// resistance is the slope of the voltage over the current: of the battery with its cables and breaker, up to where the
// voltage is measured. It is nil if the recording does not show it clearly.
func resistance(pairs [][2]float64) *float64 {
	if len(pairs) < 100 {
		return nil
	}
	count, sumA, sumV := float64(len(pairs)), 0.0, 0.0
	low, high := math.Inf(1), 0.0
	for _, pair := range pairs {
		sumA, sumV = sumA+pair[0], sumV+pair[1]
		low, high = min(low, pair[0]), max(high, pair[0])
	}
	if high-low < leastSpread {
		return nil
	}
	meanA, meanV := sumA/count, sumV/count
	aa, av, vv := 0.0, 0.0, 0.0
	for _, pair := range pairs {
		a, v := pair[0]-meanA, pair[1]-meanV
		aa, av, vv = aa+a*a, av+a*v, vv+v*v
	}
	if aa == 0 || vv == 0 || av*av/(aa*vv) < leastFit {
		return nil
	}
	if milliOhm := round(-av/aa*1000, 10); milliOhm > 2 && milliOhm < 150 {
		return &milliOhm
	}
	return nil
}

func round(number, parts float64) float64 {
	return math.Round(number*parts) / parts
}

func median(numbers []float64) float64 {
	sorted := slices.Sorted(slices.Values(numbers))
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}
