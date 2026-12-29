package drills

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	unitCycles  = "cycles"
	unitSeconds = "seconds"
	more        = "more"
	less        = "less"
	// lately is how many of the newest results are taken for how it goes now, and trendRuns how many there have to be
	// before that is compared with the ones before: fewer say nothing.
	lately    = 5
	trendRuns = 8
	// A change smaller than this is none.
	trendShare = 0.03
	// Fewer marks in a run without a drill give no time for a cycle worth keeping.
	leastMarks = 3
)

// Result returns what a finished drill came to, or nil.
func Result(run *model.PracticeRun) *model.PracticeResult {
	drill := run.Drill
	if drill == nil || !drill.Finished {
		return nil
	}
	switch drill.Kind {
	case model.DrillFastest:
		if len(run.Marks) == 0 {
			return nil
		}
		return seconds(run.Marks[len(run.Marks)-1], "")
	case model.DrillTargets:
		if len(drill.Targets) == 0 {
			return nil
		}
		sum := 0.0
		for _, target := range drill.Targets {
			sum += target.Seconds
		}
		return seconds(sum/float64(len(drill.Targets)), " a target")
	}
	return &model.PracticeResult{
		Value: float64(len(run.Marks)), Unit: unitCycles, Better: more, Text: cycles(len(run.Marks)),
	}
}

func seconds(value float64, what string) *model.PracticeResult {
	value = hundredths(value)
	return &model.PracticeResult{Value: value, Unit: unitSeconds, Better: less, Text: timeText(value) + what}
}

func timeText(value float64) string {
	if value < 60 {
		return fmt.Sprintf("%.2f s", value)
	}
	whole := int(math.Round(value * 100))
	return fmt.Sprintf("%d:%05.2f min", whole/6000, float64(whole%6000)/100)
}

func cycles(count int) string {
	if count == 1 {
		return "1 cycle"
	}
	return fmt.Sprintf("%d cycles", count)
}

func better(a, b *model.PracticeResult) bool {
	if a.Better == more {
		return a.Value > b.Value
	}
	return a.Value < b.Value
}

func driverKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// Compare fills in what each drill among the runs came to, the driver's best before it, and how the two compare. runs
// are all there are, the newest first.
func Compare(runs []model.PracticeRun) {
	type key struct {
		driver, drill string
		version       int
	}
	bests := map[key]*model.PracticeResult{}
	for i := len(runs) - 1; i >= 0; i-- {
		run := &runs[i]
		run.Result, run.Best, run.Standing = Result(run), nil, nil
		if run.Drill == nil || run.Running {
			continue
		}
		if run.Result == nil {
			words := "Ended early, so it does not count."
			if !run.Stopped {
				words = fmt.Sprintf("Time is up: %d of %d.", len(run.Marks), run.Drill.Goal)
			}
			run.Standing = &model.PracticeStanding{Words: words}
			continue
		}
		driver := driverKey(run.Driver)
		if driver == "" {
			run.Standing = &model.PracticeStanding{
				Words: run.Result.Text + "." + pace(run) + " Type the driver's name to keep personal bests.",
			}
			continue
		}
		at := key{driver, run.Drill.Id, run.Drill.Version}
		best := bests[at]
		run.Best = best
		run.Standing = standing(run, best)
		if best == nil || better(run.Result, best) {
			now := *run.Result
			now.RunId = run.Id
			bests[at] = &now
		}
	}
}

func standing(run *model.PracticeRun, best *model.PracticeResult) *model.PracticeStanding {
	result := run.Result
	difference := func() string {
		by := math.Abs(result.Value - best.Value)
		if result.Unit == unitCycles {
			return fmt.Sprintf("%d", int(by))
		}
		return timeText(hundredths(by))
	}
	words, isBest := "", false
	switch {
	case best == nil:
		words = fmt.Sprintf("%s, your first result in this drill.", result.Text)
	case better(result, best):
		isBest = true
		word := "more"
		if result.Better == less {
			word = "faster"
		}
		words = fmt.Sprintf("Personal best! %s, %s %s than before.", result.Text, difference(), word)
	case result.Value == best.Value:
		words = fmt.Sprintf("%s, as good as your best.", result.Text)
	default:
		words = fmt.Sprintf("%s. Your best is %s.", result.Text, best.Text)
	}
	return &model.PracticeStanding{Best: isBest, Words: words + pace(run)}
}

// pace says whether the driver held the pace over a long set.
func pace(run *model.PracticeRun) string {
	if run.Drill.Kind != model.DrillEndurance || len(run.Marks) < 4 {
		return ""
	}
	first := 0
	for _, mark := range run.Marks {
		if mark <= run.Seconds/2 {
			first++
		}
	}
	return fmt.Sprintf(" First half %d, second half %d.", first, len(run.Marks)-first)
}

// Driver is one name in the list of drivers.
type Driver struct {
	Name string    `json:"name"`
	Runs int       `json:"runs"`
	Last time.Time `json:"last"`
}

// Progress is how one driver does over time.
type Progress struct {
	Drivers   []Driver   `json:"drivers"` // Who drove last comes first.
	Driver    string     `json:"driver"`
	Runs      int        `json:"runs"`
	Seconds   float64    `json:"seconds"`
	Days      int        `json:"days"` // On how many days they drove.
	Exercises []Exercise `json:"exercises"`
}

// Exercise is a driver's results in one drill, or how long a cycle takes in one part of a match.
type Exercise struct {
	Id      string                `json:"id"` // As the part of a run: "drill:" and an id, or a part of the match.
	Name    string                `json:"name"`
	Unit    string                `json:"unit"`
	Better  string                `json:"better"`
	Count   int                   `json:"count"`
	Earlier int                   `json:"earlier"` // Results from before the drill was changed, which are left out.
	Best    *model.PracticeResult `json:"best"`
	Typical *model.PracticeResult `json:"typical"` // The one in the middle.
	Recent  *model.PracticeResult `json:"recent"`  // The one in the middle of the last few.
	Trend   string                `json:"trend"`   // better, same or worse of late; empty with too few to tell.
	Points  []Point               `json:"points"`  // The oldest first.
}

// Point is one result.
type Point struct {
	RunId int       `json:"runId"`
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
	Text  string    `json:"text"`
	Best  bool      `json:"best"` // The best until then.
}

// ProgressOf sums up the runs of one driver, or only lists the drivers when the name is empty. runs are all there are,
// the newest first; list is the drills there are now.
func ProgressOf(runs []model.PracticeRun, list []model.Drill, driver string, zone *time.Location) Progress {
	progress := Progress{Drivers: []Driver{}, Exercises: []Exercise{}}
	at := map[string]int{}
	for _, run := range runs {
		key := driverKey(run.Driver)
		if key == "" || run.Running {
			continue
		}
		if _, known := at[key]; !known {
			at[key] = len(progress.Drivers)
			progress.Drivers = append(progress.Drivers, Driver{Name: run.Driver, Last: run.StartedAt})
		}
		progress.Drivers[at[key]].Runs++
	}
	wanted := driverKey(driver)
	if index, known := at[wanted]; known {
		progress.Driver = progress.Drivers[index].Name
	} else {
		progress.Driver = strings.Join(strings.Fields(driver), " ")
		return progress
	}

	days := map[string]bool{}
	results := map[string]*Exercise{}
	versions := map[string]int{}
	for _, run := range runs { // The newest first, so the first version met is the latest.
		if driverKey(run.Driver) != wanted || run.Running {
			continue
		}
		progress.Runs++
		progress.Seconds += run.Seconds
		days[run.StartedAt.In(zone).Format(time.DateOnly)] = true

		result, id, name, version := Result(&run), run.Part, run.PartName, 0
		if run.Drill != nil {
			id, name, version = PartPrefix+run.Drill.Id, run.Drill.Name, run.Drill.Version
			if drill := Find(list, run.Drill.Id); drill != nil {
				name, version = drill.Name, drill.Version
			}
		} else {
			result = cycleTime(&run)
			// The same part of another game is another task.
			id, name = run.GameId+"/"+id, name+", time for a cycle"
		}
		if result == nil {
			continue
		}
		exercise := results[id]
		if exercise == nil {
			exercise = &Exercise{Id: id, Name: name, Unit: result.Unit, Better: result.Better, Points: []Point{}}
			results[id], versions[id] = exercise, version
		}
		if run.Drill != nil && run.Drill.Version != versions[id] {
			exercise.Earlier++
			continue
		}
		exercise.Points = append(exercise.Points, Point{
			RunId: run.Id, At: run.StartedAt, Value: result.Value, Text: result.Text,
		})
	}
	progress.Days = len(days)
	progress.Seconds = math.Round(progress.Seconds)
	for _, exercise := range results {
		exercise.sumUp()
		progress.Exercises = append(progress.Exercises, *exercise)
	}
	slices.SortFunc(progress.Exercises, func(a, b Exercise) int {
		if byCount := b.Count - a.Count; byCount != 0 {
			return byCount
		}
		return strings.Compare(a.Id, b.Id)
	})
	return progress
}

// cycleTime is the usual time between two marks of a run without a drill. The way to the first mark is no cycle.
func cycleTime(run *model.PracticeRun) *model.PracticeResult {
	if len(run.Marks) < leastMarks {
		return nil
	}
	var times []float64
	for i := 1; i < len(run.Marks); i++ {
		times = append(times, run.Marks[i]-run.Marks[i-1])
	}
	return seconds(middle(times), "")
}

func (exercise *Exercise) sumUp() {
	slices.Reverse(exercise.Points)
	exercise.Count = len(exercise.Points)
	if exercise.Count == 0 {
		return
	}
	values := make([]float64, 0, exercise.Count)
	for i := range exercise.Points {
		point := &exercise.Points[i]
		values = append(values, point.Value)
		now := &model.PracticeResult{
			Value: point.Value, Unit: exercise.Unit, Better: exercise.Better, Text: point.Text, RunId: point.RunId,
		}
		if exercise.Best == nil || better(now, exercise.Best) {
			exercise.Best, point.Best = now, true
		}
	}
	exercise.Typical = exercise.result(middle(values))
	exercise.Recent = exercise.result(middle(values[max(0, len(values)-lately):]))
	if len(values) < trendRuns {
		return
	}
	before := middle(values[:len(values)-lately])
	change := exercise.Recent.Value - before
	if exercise.Better == less {
		change = -change
	}
	exercise.Trend = "same"
	if change > before*trendShare {
		exercise.Trend = "better"
	} else if -change > before*trendShare {
		exercise.Trend = "worse"
	}
}

func (exercise *Exercise) result(value float64) *model.PracticeResult {
	value = hundredths(value)
	text := timeText(value)
	if exercise.Unit == unitCycles {
		// Between two results in the middle there can be half a cycle.
		if text = fmt.Sprintf("%g cycles", value); value == 1 {
			text = "1 cycle"
		}
	}
	return &model.PracticeResult{Value: value, Unit: exercise.Unit, Better: exercise.Better, Text: text}
}

func middle(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	half := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[half]
	}
	return (sorted[half-1] + sorted[half]) / 2
}

// SameDriver reports whether two names are of one driver: big and small letters and spaces make no difference.
func SameDriver(a, b string) bool { return driverKey(a) == driverKey(b) }
