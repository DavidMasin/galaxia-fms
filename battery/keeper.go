package battery

import (
	"cmp"
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"log"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	lookEvery = 500 * time.Millisecond
	workEvery = 2 * time.Second
	saveRest  = 5 * time.Minute
	// Points of a recording that are asked for. Of each stretch the lowest and the highest stay.
	points = 5000
	// So many recordings are looked at when Galaxia starts, which is all there are.
	mostRecordings = 100000

	// A battery that rested this long is taken for charged if nobody said so.
	charges = 3 * time.Hour
)

// Robot is what is used of package robotdata's recorder.
type Robot interface {
	Team() int
	Status() robotdata.Status
	Recordings(query robotdata.Query) ([]robotdata.Recording, int64)
	Summary(id string) ([]robotdata.ValueSummary, error)
	SeriesOf(id string, names []string, points int, from, to float64) ([]robotdata.Series, error)
}

// Keeper keeps the batteries. All its functions may be called at any time.
type Keeper struct {
	path  string
	robot Robot
	bus   *bus.Bus
	now   func() time.Time

	advice atomic.Pointer[Advice]

	mutex     sync.Mutex
	kept      kept
	question  *Question
	watched   watcher
	restSaved time.Time
	newest    string // The newest recording when all of them had been looked at.
}

// New makes a keeper with the file at path. Nothing is looked at until Run.
func New(path string, robot Robot, events *bus.Bus) *Keeper {
	keeper := &Keeper{path: path, robot: robot, bus: events, now: time.Now}
	keeper.advice.Store(&Advice{})
	keeper.load()
	return keeper
}

// Run watches the robot, and looks through its recordings, until the context ends.
func (keeper *Keeper) Run(ctx context.Context) {
	go func() {
		for sleep(ctx, workEvery) {
			for keeper.work() && sleep(ctx, workEvery/20) {
			}
		}
	}()
	for sleep(ctx, lookEvery) {
		keeper.watch(keeper.robot.Status(), keeper.now())
	}
}

func sleep(ctx context.Context, length time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(length):
		return true
	}
}

// work looks at one recording that was not looked at yet, the newest first. It returns false if there is none, or if it
// can wait: old recordings are not read from the disk while a new one is written to it.
func (keeper *Keeper) work() bool {
	status := keeper.robot.Status()
	if status.Newest == nil || status.Recording != nil {
		return false
	}
	keeper.mutex.Lock()
	done := keeper.newest == status.Newest.Id
	known := make(map[string]bool, len(keeper.kept.Uses))
	for _, use := range keeper.kept.Uses {
		known[use.Recording] = true
	}
	full := len(keeper.kept.Uses) >= mostUses
	keeper.mutex.Unlock()
	if done {
		return false
	}
	list, _ := keeper.robot.Recordings(robotdata.Query{Limit: mostRecordings})
	for i, recording := range list {
		if recording.GoingOn || known[recording.Id] || full && i > 0 {
			continue
		}
		keeper.take(keeper.look(recording))
		return true
	}
	keeper.mutex.Lock()
	keeper.newest = status.Newest.Id
	keeper.mutex.Unlock()
	return false
}

// look reads a recording. One that cannot be read still says when it was and how long.
func (keeper *Keeper) look(recording robotdata.Recording) Use {
	var volts, amps robotdata.Series
	values, err := keeper.robot.Summary(recording.Id)
	if err == nil {
		voltsName, ampsName := topicsOf(values)
		names := []string{}
		for _, name := range []string{voltsName, ampsName} {
			if name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			var series []robotdata.Series
			series, err = keeper.robot.SeriesOf(recording.Id, names, points, 0, 0)
			for _, one := range series {
				switch one.Name {
				case voltsName:
					volts = one
				case ampsName:
					amps = one
				}
			}
		}
	}
	if err != nil {
		log.Printf("The battery in the recording %s cannot be read: %v", recording.Id, err)
	}
	return measure(recording, volts, amps)
}

func (keeper *Keeper) take(use Use) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	use.Battery = keeper.batteryAt(use.Team, use.Started)
	at, _ := slices.BinarySearchFunc(keeper.kept.Uses, use.Started, func(one *Use, started time.Time) int {
		return one.Started.Compare(started)
	})
	keeper.kept.Uses = slices.Insert(keeper.kept.Uses, at, &use)
	if err := keeper.save(); err != nil {
		log.Print(err)
	}
}

// Current is the battery in the robot.
type Current struct {
	Battery string    `json:"battery"`
	Name    string    `json:"name"`
	Since   time.Time `json:"since"`
	By      string    `json:"by"`
	Seconds float64   `json:"seconds"` // That the robot was enabled with it since then.
	Uses    int       `json:"uses"`
	Low     *float64  `json:"low"`
}

// Next is the battery to take next.
type Next struct {
	Battery string `json:"battery"`
	Name    string `json:"name"`
	Words   string `json:"words"`
}

// Seen is a battery with what its recordings say.
type Seen struct {
	Battery
	InRobot      bool       `json:"inRobot"`
	RestingSince *time.Time `json:"restingSince"` // Null while it is in a robot, or if it never was in one.
	LastUsed     *time.Time `json:"lastUsed"`
	Uses         int        `json:"uses"`
	Seconds      float64    `json:"seconds"`
	Low          *float64   `json:"low"`
	Load         *float64   `json:"load"`     // Usually, in its last uses, as are the next two.
	Drop         *float64   `json:"drop"`     // How far it goes down under load.
	MilliOhm     *float64   `json:"milliOhm"` // Only if the robot says its current.
	Tired        Tired      `json:"tired"`
}

// View is all there is to know at a glance.
type View struct {
	Team       int       `json:"team"`
	Current    *Current  `json:"current"`
	Question   *Question `json:"question"`
	Advice     Advice    `json:"advice"`
	Next       *Next     `json:"next"`
	Unassigned int       `json:"unassigned"` // Recordings of which nobody said the battery.
	Batteries  []Seen    `json:"batteries"`
}

// View gives everything, or with a team only that team's batteries.
func (keeper *Keeper) View(team int) View {
	status := keeper.robot.Status()
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	view := View{Team: status.Team, Advice: *keeper.advice.Load(), Batteries: []Seen{}}
	seen := keeper.seen()
	for _, one := range seen {
		if team == 0 || one.Team == team {
			view.Batteries = append(view.Batteries, one)
		}
	}
	view.Next = keeper.next(view.Batteries)
	if open := keeper.open(status.Team); open != nil {
		current := &Current{Battery: open.Battery, Name: keeper.nameOf(open.Battery), Since: open.From, By: open.By}
		count := func(seconds float64, low *float64) {
			current.Seconds = round(current.Seconds+seconds, 10)
			current.Uses++
			if low != nil && (current.Low == nil || *low < *current.Low) {
				current.Low = low
			}
		}
		for _, use := range keeper.kept.Uses {
			if use.Battery == open.Battery && !use.Started.Before(open.From) {
				count(use.Seconds, use.Low)
			}
		}
		if recording := status.Recording; recording != nil && !recording.Started.Before(open.From) {
			use := measure(*recording, robotdata.Series{}, robotdata.Series{})
			count(use.Seconds, use.Low)
		}
		view.Current = current
	}
	if question := keeper.question; question != nil && question.team == status.Team {
		asked := *question
		if view.Next != nil {
			asked.Guess = view.Next.Battery
		}
		view.Question = &asked
	}
	for _, use := range keeper.kept.Uses {
		if use.Battery == "" && (team == 0 || use.Team == team) {
			view.Unassigned++
		}
	}
	return view
}

// Get gives one battery; with a team, only if it is that team's.
func (keeper *Keeper) Get(id string, team int) (Seen, error) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	for _, one := range keeper.seen() {
		if one.Id == id && (team == 0 || one.Team == team) {
			return one, nil
		}
	}
	return Seen{}, ErrNoBattery
}

// Uses gives what a battery did, the newest first; an empty id is for the recordings of which nobody said the battery.
func (keeper *Keeper) Uses(id string, team, limit int) ([]Use, error) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	if id != "" && keeper.find(id) == nil {
		return nil, ErrNoBattery
	}
	uses := []Use{}
	for _, use := range slices.Backward(keeper.kept.Uses) {
		if use.Battery == id && (team == 0 || use.Team == team) {
			if uses = append(uses, *use); len(uses) == limit {
				break
			}
		}
	}
	return uses, nil
}

// TeamOf is the team that a recording is of.
func (keeper *Keeper) TeamOf(recording string) (int, error) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	for _, use := range keeper.kept.Uses {
		if use.Recording == recording {
			return use.Team, nil
		}
	}
	return 0, ErrNoUse
}

// seen puts together what is known of every battery. The mutex is held.
func (keeper *Keeper) seen() []Seen {
	uses := map[string][]*Use{}
	for _, use := range keeper.kept.Uses {
		uses[use.Battery] = append(uses[use.Battery], use)
	}
	tired := judge(keeper.kept.Batteries, uses)
	list := make([]Seen, 0, len(keeper.kept.Batteries))
	for _, battery := range keeper.kept.Batteries {
		one := Seen{Battery: *battery, Tired: tired[battery.Id]}
		for _, use := range uses[battery.Id] {
			one.Uses++
			one.Seconds += use.Seconds
			if use.Low != nil && (one.Low == nil || *use.Low < *one.Low) {
				one.Low = use.Low
			}
			started := use.Started
			one.LastUsed = &started
		}
		one.Seconds = round(one.Seconds, 10)
		loads, drops, ohms := []float64{}, []float64{}, []float64{}
		for _, use := range recent(working(uses[battery.Id])) {
			drop, _ := use.drop()
			loads, drops = append(loads, *use.Load), append(drops, drop)
			if use.MilliOhm != nil {
				ohms = append(ohms, *use.MilliOhm)
			}
		}
		one.Load, one.Drop, one.MilliOhm = usual(loads, 100), usual(drops, 100), usual(ohms, 10)
		for _, stint := range keeper.kept.Stints {
			if stint.Battery != battery.Id {
				continue
			}
			if one.InRobot = stint.To == nil; one.InRobot {
				one.RestingSince = nil
				break
			}
			if one.RestingSince == nil || stint.To.After(*one.RestingSince) {
				one.RestingSince = stint.To
			}
		}
		list = append(list, one)
	}
	return list
}

func usual(numbers []float64, parts float64) *float64 {
	if len(numbers) == 0 {
		return nil
	}
	number := round(median(numbers), parts)
	return &number
}

// next chooses the battery to take: a charged one before one that came out a short while ago, a good one before a tired one,
// and then the one that has rested longest. The mutex is held.
func (keeper *Keeper) next(batteries []Seen) *Next {
	now := keeper.now()
	charged := func(one Seen) bool {
		return one.RestingSince == nil || now.Sub(*one.RestingSince) >= charges ||
			one.Charged != nil && !one.Charged.Before(*one.RestingSince)
	}
	rank := func(one Seen) int {
		place := map[string]int{Worn: 1, WornOut: 2}[one.Tired.Level]
		if !charged(one) {
			place += 3
		}
		return place
	}
	free := slices.DeleteFunc(slices.Clone(batteries), func(one Seen) bool {
		return one.InRobot || one.Aside || one.Retired
	})
	if len(free) == 0 {
		return nil
	}
	best := slices.MinFunc(free, func(a, b Seen) int {
		if order := cmp.Compare(rank(a), rank(b)); order != 0 {
			return order
		}
		since := func(one Seen) int64 {
			if one.RestingSince == nil {
				return math.MinInt64
			}
			return one.RestingSince.UnixNano()
		}
		return cmp.Compare(since(a), since(b))
	})
	next := &Next{Battery: best.Id, Name: best.Name}
	switch {
	case best.RestingSince == nil:
		next.Words = "It was not in the robot yet, as far as Galaxia knows. Check that it is charged."
	case best.Charged != nil && !best.Charged.Before(*best.RestingSince):
		next.Words = "Somebody marked it as charged."
	case charged(best):
		next.Words = "It is out of the robot for " + words(now.Sub(*best.RestingSince)) + ". Check that it was on the charger."
	default:
		next.Words = "All of them were used a short while ago. This one is out for " +
			words(now.Sub(*best.RestingSince)) + ", so it may not be full."
	}
	if best.Tired.Level == Worn || best.Tired.Level == WornOut {
		next.Words += " It is tired: the better ones are not ready."
	}
	return next
}

// words is a length of time for people.
func words(length time.Duration) string {
	minutes := int(max(length, 0).Minutes())
	switch {
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	case minutes < 48*60:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	}
	return fmt.Sprintf("%d days", minutes/60/24)
}
