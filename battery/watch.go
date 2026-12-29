package battery

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"log"
	"math"
	"time"
)

const (
	settles     = 3 * time.Second // How long the voltage takes to be at rest, and
	restsLong   = time.Minute     // to hardly rise any more by itself.
	radioDrop   = 8 * time.Second // Nobody changes a battery faster than this, and no robot starts faster.
	aJump       = 0.35            // Volts that a rested battery does not rise by itself, and
	aBigJump    = 0.6             // one that was just driven.
	freshVolts  = 12.4
	justSaid    = 15 * time.Minute // Whoever says it before changing the battery is not asked again after it.
	hush        = 10 * time.Minute
	forgetAfter = 2 * time.Hour

	restNow, restSoon       = 11.9, 12.2 // At rest a battery is about a quarter and half full there.
	loadNow, loadSoon       = 8.0, 9.5
	loadNowFor, loadSoonFor = 2.0, 5.0 // Seconds of the last minute of driving.
	cutsOff                 = 6.8      // Near here a robot's controller cuts its motors.
	restAdvice              = 30 * time.Second
)

// How urgent an advice is.
const (
	Soon = "soon"
	Now  = "now"
)

// Advice is to change the battery. An empty level is none.
type Advice struct {
	Level string     `json:"level"`
	Words string     `json:"words"`
	Since *time.Time `json:"since"`
}

// Question is one to people: which battery is in the robot, or whether it was changed.
type Question struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"` // which or changed.
	Words  string    `json:"words"`
	Before *float64  `json:"before"`
	Now    float64   `json:"now"`
	Guess  string    `json:"guess"` // The battery it probably is, or empty.
	team   int
}

const (
	askWhich   = "which"
	askChanged = "changed"
)

type sample struct {
	at      time.Time
	seconds float64
	volts   float64
}

// watcher is what is remembered from one look at the robot to the next.
type watcher struct {
	team        int
	lookedAt    time.Time
	connectedAt time.Time // Zero while it is not.
	goneAt      time.Time
	disabledAt  time.Time // Zero while it is enabled.
	rested      float64   // The last voltage while disabled since it connected, or 0.
	compared    bool      // Whether it may be another battery was looked at since it connected.
	driven      []sample
	recording   string
	heard       string    // The recording whose lowest voltage people know of.
	hushed      time.Time // Until when a low voltage at rest is known.
}

func (watched *watcher) settle() {
	watched.driven, watched.heard = nil, watched.recording
	watched.hushed = watched.lookedAt.Add(hush)
}

// Advice is what to do about the battery in the robot. It never waits.
func (keeper *Keeper) Advice() Advice {
	return *keeper.advice.Load()
}

func rank(level string) int {
	return map[string]int{Soon: 1, Now: 2}[level]
}

func (keeper *Keeper) setAdvice(advice Advice) {
	keeper.advice.Store(&advice)
}

// advise raises the advice. A battery does not get better in the robot, so it never goes back by itself. The mutex is held.
func (keeper *Keeper) advise(level, why string, now time.Time) {
	if rank(level) <= rank(keeper.Advice().Level) {
		return
	}
	id, name := "", "the battery"
	if open := keeper.open(keeper.watched.team); open != nil {
		id, name = open.Battery, "battery "+keeper.nameOf(open.Battery)
	}
	when := "now"
	if level == Soon {
		when = "soon"
	}
	now = now.UTC()
	advice := Advice{Level: level, Words: fmt.Sprintf("Change %s %s: %s.", name, when, why), Since: &now}
	keeper.setAdvice(advice)
	// For whoever tells people. It rests on what the robot says, so nothing may move or stop on it.
	if keeper.bus != nil {
		keeper.bus.Publish("robot.battery_advice", map[string]any{
			"team": keeper.watched.team, "battery": id, "name": keeper.nameOf(id), "level": level, "words": advice.Words,
		})
	}
}

// watch looks at how the robot is now.
func (keeper *Keeper) watch(status robotdata.Status, now time.Time) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	watched := &keeper.watched
	if watched.team != status.Team {
		keeper.question = nil
		keeper.setAdvice(Advice{})
		*watched = watcher{team: status.Team}
	}
	passed := min(now.Sub(watched.lookedAt).Seconds(), 2*lookEvery.Seconds())
	watched.lookedAt = now
	if !status.Connected {
		if !watched.connectedAt.IsZero() {
			watched.goneAt, watched.connectedAt, watched.disabledAt = now, time.Time{}, time.Time{}
			keeper.saveRest(now)
		}
		if now.Sub(watched.goneAt) > forgetAfter && keeper.Advice().Level != "" {
			keeper.setAdvice(Advice{})
		}
		return
	}
	if watched.connectedAt.IsZero() {
		watched.connectedAt, watched.rested = now, 0
		if watched.goneAt.IsZero() || now.Sub(watched.goneAt) >= radioDrop {
			watched.compared, watched.driven, watched.hushed = false, nil, time.Time{}
		}
	}
	if status.Enabled == nil || status.Battery == nil {
		return
	}
	volts := *status.Battery
	if status.Recording != nil {
		watched.recording = status.Recording.Id
	}
	if *status.Enabled {
		watched.disabledAt = time.Time{}
		if !watched.compared && watched.rested > 0 {
			keeper.compare(watched.rested, now)
		}
		keeper.driving(status, volts, passed, now)
		return
	}
	if watched.disabledAt.IsZero() {
		watched.disabledAt = now
	}
	rests := now.Sub(watched.disabledAt)
	if rests < settles {
		if watched.compared {
			return
		}
		watched.rested = volts
		return
	}
	watched.rested = volts
	if !watched.compared {
		keeper.compare(volts, now)
	}
	keeper.kept.Rest[status.Team] = rest{volts, now.UTC(), rests >= restsLong}
	if now.Sub(keeper.restSaved) > saveRest {
		keeper.saveRest(now)
	}
	if rests < restAdvice || now.Before(watched.hushed) {
		return
	}
	if volts < restNow {
		keeper.advise(Now, fmt.Sprintf("it has %.1f V with the robot disabled", volts), now)
	} else if volts < restSoon {
		keeper.advise(Soon, fmt.Sprintf("it has %.1f V with the robot disabled", volts), now)
	}
}

// saveRest writes the voltage at rest down. The mutex is held.
func (keeper *Keeper) saveRest(now time.Time) {
	keeper.restSaved = now
	if len(keeper.kept.Batteries) == 0 {
		return
	}
	if err := keeper.save(); err != nil {
		log.Print(err)
	}
}

// driving looks at the voltage under load. The mutex is held.
func (keeper *Keeper) driving(status robotdata.Status, volts, passed float64, now time.Time) {
	watched := &keeper.watched
	watched.driven = append(watched.driven, sample{now, passed, volts})
	for len(watched.driven) > 0 && now.Sub(watched.driven[0].at) > time.Minute {
		watched.driven = watched.driven[1:]
	}
	deep, low := 0.0, 0.0
	lowest := math.Inf(1)
	for _, one := range watched.driven {
		if one.volts < loadNow {
			deep += one.seconds
		}
		if one.volts < loadSoon {
			low += one.seconds
		}
		lowest = min(lowest, one.volts)
	}
	recording := status.Recording
	switch {
	case recording != nil && recording.Id != watched.heard && recording.BatteryLow != nil && *recording.BatteryLow < cutsOff:
		keeper.advise(Now, fmt.Sprintf("it fell to %.1f V, where a robot cuts its motors", *recording.BatteryLow), now)
	case deep >= loadNowFor:
		keeper.advise(Now, fmt.Sprintf("it goes down to %.1f V while driving", lowest), now)
	case low >= loadSoonFor:
		keeper.advise(Soon, fmt.Sprintf("it goes down to %.1f V while driving", lowest), now)
	}
}

// compare asks people about the battery if nobody said which it is, or if the voltage rose while the robot was off by more
// than a battery does by itself. The mutex is held.
func (keeper *Keeper) compare(volts float64, now time.Time) {
	watched := &keeper.watched
	watched.compared = true
	if len(keeper.kept.Batteries) == 0 {
		return
	}
	at := watched.connectedAt.UTC()
	open := keeper.open(watched.team)
	before, known := keeper.kept.Rest[watched.team]
	needed := aBigJump
	if before.Long {
		needed = aJump
	}
	jumped := known && volts >= freshVolts && volts-before.Volts >= needed
	if open == nil {
		if keeper.question == nil || jumped {
			keeper.ask(&Question{At: at, Kind: askWhich, Words: "Which battery is in the robot?", Now: volts})
		}
		return
	}
	if !jumped || at.Sub(open.From) < justSaid {
		return
	}
	if keeper.question != nil {
		// Changed once more, and nobody said to which. What was driven since the first time was with neither the battery
		// before nor this one.
		first := keeper.question.At
		open.To = &first
		for _, use := range keeper.kept.Uses {
			if use.Team == watched.team && !use.ByHand && !use.Started.Before(first) {
				use.Battery = ""
			}
		}
		keeper.saveRest(now)
		keeper.ask(&Question{At: at, Kind: askWhich, Words: "Which battery is in the robot?", Now: volts})
		return
	}
	keeper.ask(&Question{
		At: at, Kind: askChanged, Before: &before.Volts, Now: volts,
		Words: fmt.Sprintf("Was the battery changed? It had %.1f V, and after the robot was off it has %.1f V.",
			before.Volts, volts),
	})
}

func (keeper *Keeper) ask(question *Question) {
	question.team = keeper.watched.team
	keeper.question = question
	keeper.setAdvice(Advice{}) // It was about a battery that is probably out.
}
