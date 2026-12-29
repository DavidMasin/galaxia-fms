// What the field sees by itself beside each step of the first evening. A fact is news beside the question and never the
// answer: only the person sees whether a wheel stands still.

package web

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	firstTryOk   = "ok"   // It is as the step wants it.
	firstTryWait = "wait" // Not yet.
	firstTryOff  = "off"  // The field cannot see it now.

	// How old what the field app said may be, so that several open pages ask it once.
	firstTryLookAge   = 2 * time.Second
	firstTryLookLimit = 3 * time.Second
	// Before the first answer, how far back something counts as done this evening.
	firstTryEvening = 12 * time.Hour
)

// firstTryFact is one thing the field sees.
type firstTryFact struct {
	State string `json:"state"`
	Words string `json:"words"`
}

// firstTryLook is what the field app said, asked before the arena's lock is taken.
type firstTryLook struct {
	at           time.Time
	field        fieldctl.FieldState
	fieldErr     error
	computers    fieldctl.RobotComputers
	computersErr error
	since        time.Time // What happened after this belongs to the evening.
}

// firstTryLooks remembers the last look.
type firstTryLooks struct {
	mutex sync.Mutex
	last  firstTryLook
}

func (looks *firstTryLooks) now(ctx context.Context) firstTryLook {
	looks.mutex.Lock()
	defer looks.mutex.Unlock()
	if time.Since(looks.last.at) < firstTryLookAge {
		return looks.last
	}
	// Not ended by one page that is closed: the others get the same answer.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), firstTryLookLimit)
	defer cancel()
	look := firstTryLook{}
	look.fieldErr = askFieldApp(ctx, "GET", "/api/state", nil, &look.field)
	if look.fieldErr == nil {
		look.computersErr = askFieldApp(ctx, "GET", "/api/robot-computers", nil, &look.computers)
	} else {
		look.computersErr = look.fieldErr
	}
	look.at = time.Now()
	looks.last = look
	return look
}

// firstTryFacts are the facts by the name the steps' file gives them. They run with the arena's lock held.
var firstTryFacts = map[string]func(web *Web, look *firstTryLook) firstTryFact{
	"version":     (*Web).firstTryVersion,
	"account":     (*Web).firstTryAccount,
	"mode_normal": func(_ *Web, look *firstTryLook) firstTryFact { return look.mode("normal") },
	"mode_fms":    func(_ *Web, look *firstTryLook) firstTryFact { return look.mode("fms") },
	"robot":       (*Web).firstTryRobot,
	"recording":   (*Web).firstTryRecording,
	"computers":   func(_ *Web, look *firstTryLook) firstTryFact { return look.computersIn() },
	"practice":    (*Web).firstTryPractice,
	"device":      (*Web).firstTryDevice,
	"phone":       (*Web).firstTryPhone,
	"station":     (*Web).firstTryStation,
}

// firstTryFactsOf looks at the field, for the steps that have something to see, by step. It is called without the arena's lock.
func (web *Web) firstTryFactsOf(ctx context.Context, parts []firstTryPart, started time.Time) map[string]firstTryFact {
	look := web.firstTryLooks.now(ctx)
	if look.since = started; started.IsZero() {
		look.since = time.Now().Add(-firstTryEvening)
	}
	facts := map[string]firstTryFact{}
	web.arena.Do(func() {
		for _, part := range parts {
			for _, step := range part.Steps {
				if fact := firstTryFacts[step.Fact]; fact != nil {
					facts[step.Id] = fact(web, &look)
				}
			}
		}
	})
	return facts
}

func firstTryClock(at time.Time) string {
	if at.Local().Format("2006-01-02") != time.Now().Format("2006-01-02") {
		return at.Local().Format("2 January, 15:04")
	}
	return at.Local().Format("15:04")
}

func firstTryUnseen(err error) firstTryFact {
	return firstTryFact{firstTryOff, "Cannot be seen now: " + err.Error() + "."}
}

func (web *Web) firstTryVersion(look *firstTryLook) firstTryFact {
	teams, err := web.arena.Database.GetAllTeams()
	if err != nil {
		return firstTryUnseen(err)
	}
	version := galaxiaVersion()
	words := fmt.Sprintf("Galaxia FMS %s runs here. Teams on the list: %s.", version, count(len(teams), "team"))
	switch {
	case len(teams) == 0:
		return firstTryFact{firstTryWait, words}
	case look.fieldErr != nil:
		return firstTryFact{firstTryWait, words + " Galaxia Field does not answer: open it."}
	case look.field.Version != "" && look.field.Version != version:
		return firstTryFact{firstTryWait, words + " Galaxia Field is another version, " + look.field.Version + "."}
	}
	return firstTryFact{firstTryOk, words + " Galaxia Field answers."}
}

func (web *Web) firstTryAccount(*firstTryLook) firstTryFact {
	if web.hasLogin() {
		return firstTryFact{firstTryOk, "The field has an account."}
	}
	return firstTryFact{firstTryWait, "Nobody has an account on this field yet."}
}

// mode says whether the field is in the mode with this id.
func (look *firstTryLook) mode(id string) firstTryFact {
	if look.fieldErr != nil {
		return firstTryUnseen(look.fieldErr)
	}
	title := func(id string) string {
		for _, mode := range look.field.Modes {
			if mode.Id == id {
				return mode.Title
			}
		}
		return id
	}
	if change := look.field.Change; change != nil {
		switch change.State {
		case "running":
			return firstTryFact{firstTryWait, "Changing to " + title(change.Target) + " now. Do not unplug anything."}
		case "failed":
			return firstTryFact{firstTryWait, "The change to " + title(change.Target) + " did not finish. Galaxia Field says why."}
		}
	}
	switch look.field.Mode {
	case "":
		return firstTryFact{firstTryWait, "Galaxia Field cannot tell which mode the field is in."}
	case id:
	default:
		return firstTryFact{firstTryWait, "The field is in " + title(look.field.Mode) + "."}
	}
	words := "The field is in " + title(id) + "."
	if problems := look.problems(); len(problems) > 0 {
		return firstTryFact{firstTryWait, fmt.Sprintf("%s But Galaxia Field says: %s", words, strings.Join(problems, " "))}
	}
	return firstTryFact{firstTryOk, words}
}

// problems are the titles of what the field app says is wrong.
func (look *firstTryLook) problems() []string {
	var titles []string
	for _, problem := range look.field.Problems {
		// What the field only waits for, such as a robot that is off, is not wrong.
		if problem.Level != fieldctl.ProblemWait {
			titles = append(titles, strings.TrimSuffix(problem.Title, ".")+".")
		}
	}
	return titles
}

func (web *Web) firstTryRobot(*firstTryLook) firstTryFact {
	status := web.arena.Robot.Status()
	switch {
	case status.Resting:
		return firstTryFact{firstTryOff, "The robot is not read while a qualification or playoff match is loaded."}
	case status.Team == 0 && !status.Connected:
		return firstTryFact{firstTryWait, "Galaxia does not know which team's robot to read."}
	case !status.Connected && status.Problem != "":
		return firstTryFact{firstTryWait, status.Problem}
	case !status.Connected:
		return firstTryFact{firstTryWait, "Looking for the robot at " + status.Address + "."}
	}
	words := "Connected to the robot at " + status.Address + "."
	if status.Battery != nil && status.BatteryAge != nil {
		words += fmt.Sprintf(" The robot says battery %.1f V, %.0f s ago.", *status.Battery, *status.BatteryAge)
	}
	return firstTryFact{firstTryOk, words}
}

func (web *Web) firstTryRecording(look *firstTryLook) firstTryFact {
	status := web.arena.Robot.Status()
	if status.Recording != nil {
		return firstTryFact{firstTryWait, "Recording now."}
	}
	newest := status.Newest
	if newest == nil || newest.Started.Before(look.since) {
		return firstTryFact{firstTryWait, "No recording of this evening yet."}
	}
	words := fmt.Sprintf("Recorded at %s, %.0f seconds.", firstTryClock(newest.Started), newest.Seconds)
	if newest.Incomplete {
		return firstTryFact{firstTryWait, words + " Some values are missing in it."}
	}
	return firstTryFact{firstTryOk, words}
}

func (look *firstTryLook) computersIn() firstTryFact {
	if look.computersErr != nil {
		return firstTryUnseen(look.computersErr)
	}
	if waiting := look.computers.Waiting; len(waiting) > 0 {
		return firstTryFact{firstTryWait, waiting[0].Name + " waits to be let in."}
	}
	if len(look.computers.Computers) == 0 {
		return firstTryFact{firstTryWait, "No computer was let in yet."}
	}
	state, words := firstTryWait, []string{}
	for _, computer := range look.computers.Computers {
		switch {
		case computer.Robot:
			state = firstTryOk
			words = append(words, computer.Name+" reaches the robot.")
		case computer.Here:
			words = append(words, computer.Name+" is here, and does not reach the robot.")
		default:
			words = append(words, computer.Name+" is let in, and not here now.")
		}
	}
	return firstTryFact{state, strings.Join(words, " ")}
}

func (web *Web) firstTryPractice(look *firstTryLook) firstTryFact {
	runs, err := web.arena.Database.GetPracticeRuns(0, 1)
	switch {
	case err != nil:
		return firstTryUnseen(err)
	case len(runs) == 0 || runs[0].StartedAt.Before(look.since):
		return firstTryFact{firstTryWait, "No practice run this evening yet."}
	case runs[0].Running:
		return firstTryFact{firstTryWait, "A run is going on."}
	}
	words := fmt.Sprintf("The last run began at %s and took %.0f seconds, with %s.",
		firstTryClock(runs[0].StartedAt), runs[0].Seconds, count(len(runs[0].Marks), "mark"))
	if !runs[0].RobotsHeld {
		words += " It was only a clock."
	}
	return firstTryFact{firstTryOk, words}
}

func (web *Web) firstTryDevice(*firstTryLook) firstTryFact {
	var online, away []string
	for _, info := range web.approvedDevices() {
		if info.Online {
			online = append(online, info.Name)
		} else {
			away = append(away, info.Name)
		}
	}
	switch {
	case len(online) > 0 && len(away) > 0:
		return firstTryFact{firstTryOk, "Connected: " + listNames(online) + ". Not connected: " + listNames(away) + "."}
	case len(online) > 0:
		return firstTryFact{firstTryOk, "Connected: " + listNames(online) + "."}
	case len(away) > 0:
		return firstTryFact{firstTryWait, "Not connected: " + listNames(away) + "."}
	}
	return firstTryFact{firstTryWait, "The field has no device yet."}
}

func (web *Web) firstTryPhone(look *firstTryLook) firstTryFact {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		return firstTryUnseen(err)
	}
	var phones []string
	for _, session := range sessions {
		if session.App && (session.CreatedAt.After(look.since) || session.LastSeenAt.After(look.since)) &&
			!slices.Contains(phones, session.Device) {
			phones = append(phones, session.Device)
		}
	}
	if len(phones) == 0 {
		return firstTryFact{firstTryWait, "No phone signed in this evening yet."}
	}
	return firstTryFact{firstTryOk, "Signed in with the app: " + listNames(phones) + "."}
}

// firstTryStation says how the stations with a team that is not left out are linked.
func (web *Web) firstTryStation(*firstTryLook) firstTryFact {
	state, words := firstTryOk, []string{}
	for _, id := range []string{"R1", "R2", "R3", "B1", "B2", "B3"} {
		station := web.arena.AllianceStations[id]
		if station == nil || station.Team == nil || station.Bypass {
			continue
		}
		connection := station.DsConn
		link := "no driver station yet"
		switch {
		case connection != nil && connection.RobotLinked:
			link = "driver station, radio and robot are connected"
		case connection != nil && connection.RadioLinked:
			link = "the radio is connected, the robot's program is not"
		case connection != nil && connection.DsLinked:
			link = "the driver station is connected, the robot is not"
		}
		if connection == nil || !connection.RobotLinked {
			state = firstTryWait
		}
		words = append(words, fmt.Sprintf("%s, team %d: %s.", id, station.Team.Id, link))
	}
	if len(words) == 0 {
		return firstTryFact{firstTryWait, "No match with a team is loaded."}
	}
	return firstTryFact{state, strings.Join(words, " ")}
}
