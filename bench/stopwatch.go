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
	countSettles   = 500 * time.Millisecond
)

// Run is one time a stopwatch measured.
type Run struct {
	At      time.Time `json:"at"` // When it ended.
	Seconds float64   `json:"seconds"`
}

type watch struct {
	def     model.BenchStopwatch
	running bool
	started moment
	counted int64 // Of a count that goes on.
	runs    []Run
	note    string              // Why the last run did not count.
	results []model.BenchResult // Oldest first.
	recent  []time.Time         // When the last results came, to hold back a flood of them.
	test    *lampTest
}

// measuresSame reports whether a changed measurement still gives what it gave before.
func measuresSame(a, b model.BenchStopwatch) bool {
	b.Name, b.LongestSec, b.Times, b.PauseSec = a.Name, a.LongestSec, a.Times, a.PauseSec
	return a == b
}

// fire gives every measurement one moment, at which something happened n times. The caller holds mu.
func (b *Bench) fire(id, channel string, on bool, n int64, when moment) {
	is := func(trigger model.BenchTrigger) bool {
		return trigger.Device == id && trigger.Channel == channel && trigger.Off != on
	}
	for _, watch := range b.watches {
		starts, stops := is(watch.def.Start), is(watch.def.Stop)
		switch watch.def.Kind {
		case model.BenchCount:
			if starts && watch.running && when.at.Sub(watch.started.at) > window(watch.def) {
				b.countEnds(watch) // The next one begins while this one only waits for what is late.
			}
			if starts && !watch.running {
				watch.running, watch.started, watch.counted, watch.note = true, when, 0, ""
			}
			if after := when.at.Sub(watch.started.at); stops && watch.running && after >= 0 && after <= window(watch.def) {
				watch.counted += n
			}
		case model.BenchTest:
			if seconds, exact := between(watch.started, when); stops && watch.running && watch.test != nil && seconds >= 0 {
				b.answered(watch, seconds, exact, seconds > watch.def.LongestSec, when.at)
			}
		default:
			if stops && watch.running {
				watch.running = false
				b.stopped(watch, when)
			}
			if starts {
				watch.running, watch.started = true, when
			}
		}
	}
}

// stopped ends a time or a speed.
func (b *Bench) stopped(watch *watch, when moment) {
	seconds, exact := between(watch.started, when)
	if seconds < 0 && -seconds <= exact {
		seconds = 0 // As far as anybody can tell.
	}
	switch {
	case seconds > watch.def.LongestSec:
		watch.note = tooLong(watch.def)
	case seconds < 0:
	case watch.def.Kind == model.BenchSpeed && seconds <= 2*exact:
		watch.note = "Too fast to tell: put the two further apart. It took " + spell(seconds) + " s, and the field sees " +
			"such a time to " + spell(exact) + " s."
	case watch.def.Kind == model.BenchSpeed:
		watch.note = ""
		speed := watch.def.DistanceM / seconds
		b.result(watch, speed, speed*exact/seconds, false, when.at)
	default:
		watch.note = ""
		run := Run{At: when.at, Seconds: seconds}
		if watch.runs = append(watch.runs, run); len(watch.runs) > keptRuns {
			watch.runs = slices.Delete(watch.runs, 0, len(watch.runs)-keptRuns)
		}
		b.shareRun(watch.def.Id, run)
		if b.result(watch, seconds, exact, false, when.at) {
			b.ran = append(b.ran, map[string]any{
				"stopwatch": watch.def.Id, "name": watch.def.Name, "seconds": run.Seconds, "at": run.At,
			})
		}
	}
}

func window(def model.BenchStopwatch) time.Duration {
	return time.Duration(def.WindowSec * float64(time.Second))
}

func (b *Bench) trigger(id, channel string, when moment) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fire(id, channel, true, 1, when)
}

func tooLong(def model.BenchStopwatch) string {
	return fmt.Sprintf("A run took longer than %g seconds and was left out.", def.LongestSec)
}

func (b *Bench) countEnds(watch *watch) {
	watch.running = false
	b.result(watch, float64(watch.counted), 0, false, watch.started.at.Add(window(watch.def)))
}

// expire ends a count whose time is over, and a run that nothing stopped.
func (b *Bench) expire(watch *watch, now time.Time) {
	if !watch.running || watch.test != nil {
		return
	}
	passed := now.Sub(watch.started.at)
	if watch.def.Kind == model.BenchCount {
		// What happened in time may arrive a little later.
		if passed > window(watch.def)+countSettles {
			b.countEnds(watch)
		}
		return
	}
	// A little later than the limit, so that a stop on its way is not taken for a missing one.
	if passed.Seconds() > watch.def.LongestSec+1 {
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
		since := watch.started.at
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
	if err := b.checkKind(&def); err != nil {
		return "", err
	}
	err := b.change(func(set *model.BenchSet) error {
		if def.Id != "" {
			for i := range set.Stopwatches {
				if set.Stopwatches[i].Id == def.Id {
					if !measuresSame(set.Stopwatches[i], def) {
						if err := b.db.DeleteBenchResults(b.devices.Profile(), def.Id); err != nil {
							return err
						}
					}
					set.Stopwatches[i] = def
					return nil
				}
			}
			return fmt.Errorf("there is no stopwatch %q", def.Id)
		}
		if len(set.Stopwatches) >= maxStopwatches {
			return fmt.Errorf("there are %d measurements already: remove one first", maxStopwatches)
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
		return fmt.Errorf("%s gives a value, and a measurement needs an input that turns on or counts", channel.DisplayName())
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
		return b.db.DeleteBenchResults(b.devices.Profile(), id)
	})
}
