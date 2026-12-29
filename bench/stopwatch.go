package bench

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	defaultLongest = 60.0
	maxLongest     = 3600.0
	maxStopwatches = 30
	keptRuns       = 200
)

// Run is one time a stopwatch measured.
type Run struct {
	At      time.Time `json:"at"` // When it ended.
	Seconds float64   `json:"seconds"`
}

type watch struct {
	def     model.BenchStopwatch
	running bool
	started time.Time
	runs    []Run
	note    string // Why the last run did not count.
}

// fire gives every stopwatch one moment. The caller holds mu.
func (b *Bench) fire(id, channel string, on bool, at time.Time) {
	is := func(trigger model.BenchTrigger) bool {
		return trigger.Device == id && trigger.Channel == channel && trigger.Off != on
	}
	for _, watch := range b.watches {
		starts, stops := is(watch.def.Start), is(watch.def.Stop)
		if stops && watch.running {
			watch.running = false
			if seconds := at.Sub(watch.started).Seconds(); seconds > watch.def.LongestSec {
				watch.note = tooLong(watch.def)
			} else if seconds >= 0 {
				watch.note = ""
				// In whole microseconds, which is finer than any sensor of the field.
				run := Run{At: at, Seconds: math.Round(seconds*1e6) / 1e6}
				if watch.runs = append(watch.runs, run); len(watch.runs) > keptRuns {
					watch.runs = slices.Delete(watch.runs, 0, len(watch.runs)-keptRuns)
				}
				b.shareRun(watch.def.Id, run)
				b.ran = append(b.ran, map[string]any{
					"stopwatch": watch.def.Id, "name": watch.def.Name, "seconds": run.Seconds, "at": run.At,
				})
			}
		}
		if starts {
			watch.running, watch.started = true, at
		}
	}
}

func (b *Bench) trigger(id, channel string, on bool, at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fire(id, channel, on, at)
}

func tooLong(def model.BenchStopwatch) string {
	return fmt.Sprintf("A run took longer than %g seconds and was left out.", def.LongestSec)
}

func (watch *watch) expire(now time.Time) {
	// A little later than the limit, so that a stop on its way is not taken for a missing one.
	if watch.running && now.Sub(watch.started).Seconds() > watch.def.LongestSec+1 {
		watch.running, watch.note = false, tooLong(watch.def)
	}
}

// StopwatchStatus is a stopwatch as the pages show it.
type StopwatchStatus struct {
	model.BenchStopwatch
	StartText string     `json:"startText"`
	StopText  string     `json:"stopText"`
	Since     *time.Time `json:"since"` // When the run going on began, or null.
	Count     int        `json:"count"`
	Last      *float64   `json:"last"`
	Best      *float64   `json:"best"`
	Average   *float64   `json:"average"`
	// Spread is the standard deviation of the runs: how alike they are. Null with fewer than two.
	Spread *float64 `json:"spread"`
	Runs   []Run    `json:"runs"` // Newest first.
	Note   string   `json:"note"`
}

func (watch *watch) status() StopwatchStatus {
	status := StopwatchStatus{BenchStopwatch: watch.def, Count: len(watch.runs), Runs: []Run{}, Note: watch.note}
	if watch.running {
		since := watch.started
		status.Since = &since
	}
	if len(watch.runs) == 0 {
		return status
	}
	best, sum := math.Inf(1), 0.0
	for _, run := range watch.runs {
		best, sum = math.Min(best, run.Seconds), sum+run.Seconds
	}
	last, average := watch.runs[len(watch.runs)-1].Seconds, sum/float64(len(watch.runs))
	status.Last, status.Best, status.Average = &last, &best, &average
	if len(watch.runs) > 1 {
		squares := 0.0
		for _, run := range watch.runs {
			squares += (run.Seconds - average) * (run.Seconds - average)
		}
		spread := math.Sqrt(squares / float64(len(watch.runs)-1))
		status.Spread = &spread
	}
	status.Runs = slices.Clone(watch.runs)
	slices.Reverse(status.Runs)
	return status
}

// SaveStopwatch adds a stopwatch, or changes the one with its id, and returns the id.
func (b *Bench) SaveStopwatch(def model.BenchStopwatch) (string, error) {
	def.Name = strings.TrimSpace(def.Name)
	if def.Name == "" || len([]rune(def.Name)) > 60 {
		return "", fmt.Errorf("give it a name of 1 to 60 characters")
	}
	if def.LongestSec == 0 {
		def.LongestSec = defaultLongest
	}
	if math.IsNaN(def.LongestSec) || def.LongestSec < 0.1 || def.LongestSec > maxLongest {
		return "", fmt.Errorf("the longest run is 0.1 to %g seconds", maxLongest)
	}
	for _, trigger := range []*model.BenchTrigger{&def.Start, &def.Stop} {
		if err := b.checkTrigger(trigger); err != nil {
			return "", err
		}
	}
	err := b.change(func(set *model.BenchSet) error {
		if def.Id != "" {
			for i := range set.Stopwatches {
				if set.Stopwatches[i].Id == def.Id {
					set.Stopwatches[i] = def
					return nil
				}
			}
			return fmt.Errorf("there is no stopwatch %q", def.Id)
		}
		if len(set.Stopwatches) >= maxStopwatches {
			return fmt.Errorf("there are %d stopwatches already: remove one first", maxStopwatches)
		}
		def.Id = freeID(def.Name, set.Stopwatches)
		set.Stopwatches = append(set.Stopwatches, def)
		return nil
	})
	return def.Id, err
}

// freeID makes an id out of a name, which robot code can use, that no other stopwatch has.
func freeID(name string, taken []model.BenchStopwatch) string {
	var id strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			id.WriteRune(r)
		} else if id.Len() > 0 && !strings.HasSuffix(id.String(), "-") {
			id.WriteByte('-')
		}
	}
	base := strings.Trim(id.String(), "-")
	if base == "" {
		base = "stopwatch"
	}
	for n, candidate := 2, base; ; n++ {
		if !slices.ContainsFunc(taken, func(def model.BenchStopwatch) bool { return def.Id == candidate }) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
}

func (b *Bench) checkTrigger(trigger *model.BenchTrigger) error {
	switch trigger.Device {
	case RobotDevice:
		trigger.Off = false
		if robotMoments[trigger.Channel] == "" {
			return fmt.Errorf("the robot has no moment %q", trigger.Channel)
		}
		return nil
	case MarkDevice:
		if !validMark(trigger.Channel) {
			return fmt.Errorf("a mark has a name of 1 to 40 letters, digits, dashes and underscores")
		}
		return nil
	}
	info, ok := b.devices.Device(trigger.Device)
	if !ok || info.Manifest == nil {
		return fmt.Errorf("there is no device %q", trigger.Device)
	}
	channel := info.Manifest.Channel(trigger.Channel)
	if channel == nil || channel.Dir != device.DirIn {
		return fmt.Errorf("device %q has no input %q", trigger.Device, trigger.Channel)
	}
	switch channel.Type {
	case device.TypeDigital:
	case device.TypeCounter:
		trigger.Off = false
	default:
		return fmt.Errorf("%s gives a value, and a stopwatch needs an input that turns on or counts", channel.DisplayName())
	}
	return nil
}

var robotMoments = map[string]string{
	"enabled": "The robot is enabled", "auto": "Autonomous starts", "teleop": "Teleop starts",
	"disabled": "The robot is disabled",
}

func validMark(name string) bool {
	if name == "" || len(name) > 40 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// DeleteStopwatch removes a stopwatch and its runs.
func (b *Bench) DeleteStopwatch(id string) error {
	return b.change(func(set *model.BenchSet) error {
		before := len(set.Stopwatches)
		set.Stopwatches = slices.DeleteFunc(
			set.Stopwatches, func(def model.BenchStopwatch) bool { return def.Id == id },
		)
		if len(set.Stopwatches) == before {
			return fmt.Errorf("there is no stopwatch %q", id)
		}
		return nil
	})
}

// ClearRuns forgets the runs of a stopwatch, or only its last one, such as a run somebody walked through.
func (b *Bench) ClearRuns(id string, onlyLast bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	watch := b.watches[id]
	switch {
	case watch == nil:
		return fmt.Errorf("there is no stopwatch %q", id)
	case !onlyLast:
		watch.runs, watch.running, watch.note = nil, false, ""
	case len(watch.runs) > 0:
		watch.runs = watch.runs[:len(watch.runs)-1]
	}
	return nil
}
