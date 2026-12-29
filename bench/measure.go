// Results of the measurements, put together by the code that was on the robot, so that "did my change make it faster?"
// has an answer.

package bench

import (
	"cmp"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	keptResults = 500 // Of each measurement; the oldest go first.
	// More results of a measurement than this in a minute are no measurement: a contact that rattles, or robot code
	// that sets a mark in every loop.
	mostResultsAMinute = 60
	mostMarksAMinute   = 300
	// Fewer results than this of a program say nothing about it.
	leastResults = 5
	mostTrying   = 80
)

// Program is what is on the robot now, as its program says.
type Program struct {
	Connected bool
	Code      model.BenchCode
	Recording string // The robot's recording that goes on, or "".
}

func (b *Bench) wakeSettle() {
	if len(b.ran)+len(b.done)+len(b.marks) == 0 {
		return
	}
	select {
	case b.pending <- struct{}{}:
	default:
	}
}

// result takes down what a measurement gave, unless it is one of a flood. The caller holds mu.
func (b *Bench) result(watch *watch, value, exact float64, missed bool, at time.Time) bool {
	now := b.now()
	watch.recent = slices.DeleteFunc(watch.recent, func(at time.Time) bool { return now.Sub(at) > time.Minute })
	if len(watch.recent) >= mostResultsAMinute {
		watch.note = fmt.Sprintf("More than %d results in a minute: the rest is left out.", mostResultsAMinute)
		return false
	}
	watch.recent = append(watch.recent, now)
	b.done = append(b.done, model.BenchResult{
		Profile: b.profile, Measurement: watch.def.Id, At: at.UTC(), Value: value, Exact: exact, Missed: missed,
		Trying: b.set.Trying,
	})
	if !missed {
		b.link.send("Measure/"+watch.def.Id, "double", value)
	}
	return true
}

// settle stores what was measured and tells of it. It may wait for the disk, so mu is not held.
func (b *Bench) settle() {
	b.settleMu.Lock() // One after the other, so that results stay in their order.
	defer b.settleMu.Unlock()
	b.mu.Lock()
	ran, done, marks, started, options := b.ran, b.done, b.marks, b.started, b.options
	b.ran, b.done, b.marks = nil, nil, nil
	b.mu.Unlock()
	for _, mark := range b.fewEnough(marks) {
		options.Mark(mark.text, mark.source, mark.when.at, mark.when.exact())
	}
	for _, run := range ran {
		options.Bus.Publish("bench.run", run)
	}
	if len(done) == 0 {
		return
	}
	program := Program{}
	if options.Program != nil {
		program = b.options.Program()
	}
	if program.Connected && program.Code.Version == "" && !started.IsZero() {
		started = started.UTC()
		program.Code.Started = &started
	}
	for _, result := range done {
		result.Code, result.Recording = program.Code, program.Recording
		if name, err := b.keep(result); err != nil {
			log.Printf("Programming page: a result could not be stored: %v", err)
		} else if name != "" {
			options.Bus.Publish("bench.result", map[string]any{
				"measurement": result.Measurement, "name": name, "value": result.Value, "exact": result.Exact,
				"missed": result.Missed, "at": result.At,
			})
		}
	}
}

// fewEnough leaves out marks beyond a number in a minute, so that robot code that sets one in every loop fills no
// recording. The caller holds settleMu.
func (b *Bench) fewEnough(marks []markNote) []markNote {
	now := b.now()
	if now.Sub(b.marksFrom) > time.Minute {
		b.marksFrom, b.marksIn = now, 0
	}
	marks = marks[:min(len(marks), max(mostMarksAMinute-b.marksIn, 0))]
	b.marksIn += len(marks)
	return marks
}

// keep stores a result and returns the name of its measurement, or "" if that is gone.
func (b *Bench) keep(result model.BenchResult) (string, error) {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	b.mu.Lock()
	watch := b.watches[result.Measurement]
	gone := watch == nil || b.profile != result.Profile
	b.mu.Unlock()
	if gone {
		return "", nil
	}
	if err := b.db.CreateBenchResult(&result); err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	watch.results = append(watch.results, result)
	for len(watch.results) > keptResults {
		if err := b.db.DeleteBenchResult(watch.results[0].Id); err != nil {
			return "", err
		}
		watch.results = slices.Delete(watch.results, 0, 1)
	}
	return watch.def.Name, nil
}

// SetTrying takes down what the programmers try now, in a few words. The results from now on go under it.
func (b *Bench) SetTrying(text string) error {
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) > mostTrying {
		return fmt.Errorf("at most %d letters", mostTrying)
	}
	return b.change(func(set *model.BenchSet) error {
		set.Trying = text
		return nil
	})
}

// LeaveOut says whether a result does not count, such as one that somebody walked through.
func (b *Bench) LeaveOut(id string, result int, out bool) error {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	b.mu.Lock()
	watch := b.watches[id]
	i := -1
	if watch != nil {
		i = slices.IndexFunc(watch.results, func(one model.BenchResult) bool { return one.Id == result })
	}
	if i < 0 {
		b.mu.Unlock()
		return fmt.Errorf("there is no such result")
	}
	changed := watch.results[i]
	b.mu.Unlock()
	changed.LeftOut = out
	if err := b.db.UpdateBenchResult(&changed); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	watch.results[i] = changed // Only the holder of storeMu adds and removes results.
	return nil
}

// ForgetResults deletes all results of a measurement.
func (b *Bench) ForgetResults(id string) error {
	b.storeMu.Lock()
	defer b.storeMu.Unlock()
	b.mu.Lock()
	watch := b.watches[id]
	b.mu.Unlock()
	if watch == nil {
		return fmt.Errorf("there is no measurement %q", id)
	}
	if err := b.db.DeleteBenchResults(b.devices.Profile(), id); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	watch.results, watch.runs = nil, nil
	return nil
}

// ClearRuns starts a stopwatch over, or drops only its last run, such as one that somebody walked through. The results
// that are kept stay, but for that last one, which is left out.
func (b *Bench) ClearRuns(id string, onlyLast bool) error {
	b.mu.Lock()
	watch := b.watches[id]
	if watch == nil {
		b.mu.Unlock()
		return fmt.Errorf("there is no stopwatch %q", id)
	}
	last := 0
	if !onlyLast {
		watch.runs, watch.note = nil, ""
		if watch.test == nil {
			watch.running = false
		}
	} else {
		if len(watch.runs) > 0 {
			watch.runs = watch.runs[:len(watch.runs)-1]
		}
		for _, result := range slices.Backward(watch.results) {
			if !result.LeftOut {
				last = result.Id
				break
			}
		}
	}
	b.mu.Unlock()
	if last == 0 {
		return nil
	}
	return b.LeaveOut(id, last, true)
}

// Result is a result with the group it belongs to.
type Result struct {
	model.BenchResult
	Group string `json:"group"` // The key of the group.
}

// Results returns a measurement and everything it gave, newest first.
func (b *Bench) Results(id string) (MeasurementStatus, []Result, error) {
	status := b.Status()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, one := range status.Measurements {
		if watch := b.watches[id]; one.Id == id && watch != nil {
			results := make([]Result, 0, len(watch.results))
			for _, result := range slices.Backward(watch.results) {
				results = append(results, Result{result, groupKey(result)})
			}
			return one, results, nil
		}
	}
	return MeasurementStatus{}, nil, fmt.Errorf("there is no measurement %q", id)
}

// MeasurementStatus is a measurement with what it gave, as the pages show it.
type MeasurementStatus struct {
	model.BenchStopwatch
	Kind      string      `json:"kind"` // time, count, speed or test.
	Unit      string      `json:"unit"`
	StartText string      `json:"startText"`
	StopText  string      `json:"stopText"`
	Since     *time.Time  `json:"since"`   // When the one going on began, or null.
	Counted   *int64      `json:"counted"` // So far, of a count that goes on.
	Last      *float64    `json:"last"`
	LastExact *float64    `json:"lastExact"`
	More      bool        `json:"higherIsBetter"`
	Note      string      `json:"note"`
	Test      *TestStatus `json:"test"`
	Verdict   Verdict     `json:"verdict"`
	Groups    []Group     `json:"groups"` // Newest first.
}

// Group is the results of one program and one thing that was tried.
type Group struct {
	Key     string          `json:"key"`
	Code    model.BenchCode `json:"code"`
	Trying  string          `json:"trying"`
	Words   string          `json:"words"`
	From    time.Time       `json:"from"`
	To      time.Time       `json:"to"`
	Count   int             `json:"count"` // Without those missed and left out.
	Missed  int             `json:"missed"`
	Best    *float64        `json:"best"`
	Average *float64        `json:"average"`
	Spread  *float64        `json:"spread"` // The standard deviation. Null with fewer than two.
}

// Verdict says whether the newest group is better than the one before.
type Verdict struct {
	State string `json:"state"` // better, worse, same (too close to tell), few (too few results) or none.
	Words string `json:"words"`
}

var units = map[string]string{
	model.BenchTime: "s", model.BenchTest: "s", model.BenchCount: "times", model.BenchSpeed: "m/s",
}

func higherIsBetter(kind string) bool {
	return kind == model.BenchCount || kind == model.BenchSpeed
}

func (watch *watch) measurement() MeasurementStatus {
	def := watch.def
	status := MeasurementStatus{
		BenchStopwatch: def, Kind: cmp.Or(def.Kind, "time"), Unit: units[def.Kind], More: higherIsBetter(def.Kind),
		Note: watch.note, Groups: groupsOf(watch.results, higherIsBetter(def.Kind)),
	}
	if watch.running {
		since := watch.started.at
		status.Since = &since
		if def.Kind == model.BenchCount {
			counted := watch.counted
			status.Counted = &counted
		}
	}
	if test := watch.test; test != nil {
		status.Test = &TestStatus{Left: test.left, Done: test.done, Missed: test.missed, LampOn: watch.running}
	}
	for _, result := range slices.Backward(watch.results) {
		if !result.LeftOut && !result.Missed {
			value, exact := result.Value, result.Exact
			status.Last, status.LastExact = &value, &exact
			break
		}
	}
	status.Verdict = judge(def.Kind, status.Groups)
	return status
}

func groupKey(result model.BenchResult) string {
	code := result.Code
	key := "none"
	switch {
	case code.Version != "":
		if key = "code " + code.Version; code.Changed {
			key += " changed " + code.Built
		}
	case code.Started != nil:
		key = "program " + code.Started.Format(time.RFC3339)
	}
	return key + " | " + result.Trying
}

func codeWords(code model.BenchCode) string {
	switch {
	case code.Version != "":
		words := code.Version
		if code.Branch != "" {
			words += " on " + code.Branch
		}
		if code.Changed {
			words += ", with changes not committed"
			if code.Built != "" {
				words += ", built " + code.Built
			}
		}
		return words
	case code.Started != nil:
		return "program of " + code.Started.Local().Format("2 Jan 15:04") + ", which says no version"
	}
	return "without a robot"
}

func groupsOf(results []model.BenchResult, more bool) []Group {
	groups := []Group{}
	values := map[string][]float64{}
	for _, result := range slices.Backward(results) {
		key := groupKey(result)
		i := slices.IndexFunc(groups, func(group Group) bool { return group.Key == key })
		if i < 0 {
			words := codeWords(result.Code)
			if result.Trying != "" {
				words = result.Trying + " (" + words + ")"
			}
			groups = append(groups, Group{
				Key: key, Code: result.Code, Trying: result.Trying, Words: words, From: result.At, To: result.At,
			})
			i = len(groups) - 1
		}
		if result.At.Before(groups[i].From) {
			groups[i].From = result.At
		}
		switch {
		case result.LeftOut:
		case result.Missed:
			groups[i].Missed++
		default:
			values[key] = append(values[key], result.Value)
		}
	}
	for i := range groups {
		groups[i].measure(values[groups[i].Key], more)
	}
	return groups
}

func (group *Group) measure(values []float64, more bool) {
	if group.Count = len(values); group.Count == 0 {
		return
	}
	best, sum := slices.Min(values), 0.0
	if more {
		best = slices.Max(values)
	}
	for _, value := range values {
		sum += value
	}
	average := sum / float64(len(values))
	group.Best, group.Average = &best, &average
	if len(values) > 1 {
		squares := 0.0
		for _, value := range values {
			squares += (value - average) * (value - average)
		}
		spread := math.Sqrt(squares / float64(len(values)-1))
		group.Spread = &spread
	}
}

// judge compares the newest group with the one before, by Welch's test at 95 %: a difference counts when chance alone
// would give one as large in less than one of twenty comparisons.
func judge(kind string, groups []Group) Verdict {
	groups = slices.DeleteFunc(slices.Clone(groups), func(group Group) bool { return group.Count == 0 })
	if len(groups) < 2 {
		return Verdict{"none", "Nothing to compare with yet. Put other code on the robot, or write what you try now, and " +
			"measure again."}
	}
	now, before := groups[0], groups[1]
	averages := fmt.Sprintf("%s %s on average, and %s %s with %s", spell(*now.Average), units[kind], spell(*before.Average),
		units[kind], before.Words)
	if now.Count < leastResults || before.Count < leastResults {
		return Verdict{"few", fmt.Sprintf("Too few to tell: %s. It takes %d of each, and there are %d and %d.", averages,
			leastResults, now.Count, before.Count)}
	}
	difference := *now.Average - *before.Average
	if !beyondChance(difference, now, before) {
		return Verdict{"same", "Too close to tell: " + averages + ". More results may tell."}
	}
	better := difference > 0 == higherIsBetter(kind)
	words := map[bool]string{true: "Faster", false: "Slower"}[better]
	if kind == model.BenchCount {
		words = map[bool]string{true: "More", false: "Fewer"}[better]
	}
	state := map[bool]string{true: "better", false: "worse"}[better]
	return Verdict{state, words + ": " + averages + ". Chance alone seldom gives such a difference."}
}

func beyondChance(difference float64, a, b Group) bool {
	shareA, shareB := *a.Spread**a.Spread/float64(a.Count), *b.Spread**b.Spread/float64(b.Count)
	if shareA+shareB == 0 {
		return difference != 0
	}
	freedom := (shareA + shareB) * (shareA + shareB) /
		(shareA*shareA/float64(a.Count-1) + shareB*shareB/float64(b.Count-1))
	return math.Abs(difference)/math.Sqrt(shareA+shareB) > studentAt95(freedom)
}

// studentAt95 is Student's t for 95 % on both sides, for the next lower number of degrees of freedom that is listed.
func studentAt95(freedom float64) float64 {
	table := []float64{12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145,
		2.131, 2.120, 2.110, 2.101, 2.093, 2.086, 2.080, 2.074, 2.069, 2.064, 2.060, 2.056, 2.052, 2.048, 2.045, 2.042}
	return table[min(max(int(freedom), 1), len(table))-1]
}

// spell writes a number as finely as somebody can use it.
func spell(value float64) string {
	digits := 2
	if math.Abs(value) < 1 {
		digits = 3
	}
	return strconv.FormatFloat(value, 'f', digits, 64)
}

// checkKind says what is wrong with a measurement, and takes out what its kind does not use.
func (b *Bench) checkKind(def *model.BenchStopwatch) error {
	clean := model.BenchStopwatch{Id: def.Id, Name: def.Name, Start: def.Start, Stop: def.Stop, LongestSec: def.LongestSec}
	between := func(name string, value, low, high float64) error {
		if math.IsNaN(value) || value < low || value > high {
			return fmt.Errorf("%s is %g to %g", name, low, high)
		}
		return nil
	}
	switch def.Kind {
	case model.BenchTime, "time":
	case model.BenchCount:
		clean.Kind, clean.WindowSec = def.Kind, def.WindowSec
		if err := between("the time to count for, in seconds,", def.WindowSec, 0.5, maxLongest); err != nil {
			return err
		}
	case model.BenchSpeed:
		clean.Kind, clean.DistanceM = def.Kind, def.DistanceM
		if err := between("the distance, in metres,", def.DistanceM, 0.01, 100); err != nil {
			return err
		}
	case model.BenchTest:
		clean.Kind, clean.Start = def.Kind, model.BenchTrigger{}
		clean.Lamp, clean.Show, clean.Times, clean.PauseSec = def.Lamp, strings.TrimSpace(def.Show), def.Times, def.PauseSec
		if err := between("how often it is done", float64(def.Times), 1, mostTimes); err != nil {
			return err
		}
		if err := between("the pause, in seconds,", def.PauseSec, 0.5, longestPause); err != nil {
			return err
		}
		channel, err := b.output(lampOf(clean))
		if err != nil {
			return err
		}
		if _, err = showOf(clean, channel); err != nil {
			return fmt.Errorf("%s: %w", channel.DisplayName(), err)
		}
	default:
		return fmt.Errorf("there is no measurement of the kind %q", def.Kind)
	}
	if clean.Kind != model.BenchTest {
		if err := b.checkTrigger(&clean.Start); err != nil {
			return err
		}
	}
	if err := b.checkTrigger(&clean.Stop); err != nil {
		return err
	}
	if clean.Kind == model.BenchSpeed && clean.Start == clean.Stop {
		return fmt.Errorf("a speed needs two different sensors")
	}
	*def = clean
	return nil
}

// Missing is something that the robot's program names and the field does not have.
type Missing struct {
	Name  string `json:"name"`
	Words string `json:"words"`
}

// missing compares what the robot's program says it uses with the field. The caller holds mu.
func (b *Bench) missing(infos []device.Info) []Missing {
	list := []Missing{}
	for _, name := range slices.Sorted(maps.Keys(b.link.uses)) {
		what := b.link.uses[name]
		wanted, words := device.DirIn, "a sensor"
		if what == "lamp" || what == "sound" {
			wanted, words = device.DirOut, "an output"
		}
		id, channelID, _ := strings.Cut(name, "/")
		found := slices.ContainsFunc(infos, func(info device.Info) bool {
			if info.ID != id || info.State != model.DeviceApproved || info.Manifest == nil {
				return false
			}
			channel := info.Manifest.Channel(channelID)
			return channel != nil && channel.Dir == wanted
		})
		if !found && len(list) < problemLimit {
			list = append(list, Missing{cut(name, 80), "Robot code names " + words + " " + cut(name, 80) +
				", and the field has none of that name."})
		}
	}
	return list
}

func cut(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most])
	}
	return text
}
