package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// The port of the field app, which has the practice timer. It runs on the FMS's computer.
	fieldAppPort = "8770"
	// A timer that is reset this soon was started by mistake.
	shortestPractice = 5 * time.Second
	// Somebody who pauses the timer for longer is not coming back to this run.
	longestPause        = time.Minute
	recordAfterPractice = 5 * time.Second
	// With the field app gone, the practice ends for the cameras too.
	recordWithoutTimer = 30 * time.Second
)

// practiceTimer is the field app's practice timer, as it answers.
type practiceTimer struct {
	Now   time.Time `json:"now"`
	Games []struct {
		Id     string `json:"id"`
		Name   string `json:"name"`
		Phases []struct {
			Name     string  `json:"name"`
			Duration float64 `json:"duration"`
		} `json:"phases"`
	} `json:"games"`
	State struct {
		Game      string    `json:"game"`
		Running   bool      `json:"running"`
		StartedAt time.Time `json:"startedAt"`
		Paused    float64   `json:"paused"`
	} `json:"state"`
}

// practiceRun is where the timer is in its match.
type practiceRun struct {
	name    string
	elapsed float64
	total   float64
	running bool      // It counts, and the match is not over.
	starts  []float64 // When each phase starts, in seconds since the start.
	phases  []string
}

func (timer *practiceTimer) run() practiceRun {
	run := practiceRun{elapsed: timer.State.Paused}
	if timer.State.Running {
		// Both by the field app's clock.
		run.elapsed = timer.Now.Sub(timer.State.StartedAt).Seconds()
	}
	for _, game := range timer.Games {
		if game.Id != timer.State.Game {
			continue
		}
		run.name = "Practice, " + game.Name
		for _, phase := range game.Phases {
			run.starts, run.phases = append(run.starts, run.total), append(run.phases, phase.Name)
			run.total += phase.Duration
		}
	}
	run.running = timer.State.Running && run.elapsed < run.total
	return run
}

// phase is the one the timer is in, and the seconds until it ends.
func (run practiceRun) phase() (name string, left float64) {
	for i, start := range run.starts {
		end := run.total
		if i+1 < len(run.starts) {
			end = run.starts[i+1]
		}
		if run.elapsed >= start && run.elapsed < end {
			return run.phases[i], end - run.elapsed
		}
	}
	return "", 0
}

// PracticeFollower records practice matches by the field app's timer, in the field's normal mode, where the FMS runs
// no matches.
type PracticeFollower struct {
	address  string
	recorder *Recorder
	fms      *FmsFollower
	client   *http.Client

	mutex sync.Mutex
	now   *practiceRun // Nil while the timer does not run.

	// Only for the goroutine that asks.
	session *session
	marked  int // Phases with a mark.
	longest float64
	ended   bool
	paused  time.Time
}

// NewPracticeFollower makes a follower of the field app at the address, or when that is empty of the one on the FMS's
// computer.
func NewPracticeFollower(address string, fms *FmsFollower, recorder *Recorder) (*PracticeFollower, error) {
	if address == "" {
		parsed, err := url.Parse(fms.address)
		if err != nil {
			return nil, err
		}
		address = parsed.Hostname()
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%q is not an address of the field app, such as 10.0.100.5:%s", address, fieldAppPort)
	}
	if parsed.Port() == "" {
		parsed.Host += ":" + fieldAppPort
	}
	return &PracticeFollower{
		address: parsed.Scheme + "://" + parsed.Host, recorder: recorder, fms: fms,
		client: &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}},
	}, nil
}

// Run follows the timer until the context ends.
func (practice *PracticeFollower) Run(ctx context.Context) {
	for {
		wait := askFmsEvery
		if timer, err := practice.ask(ctx); err == nil {
			practice.follow(timer.run())
		} else {
			// The recording ends by itself when this lasts.
			wait = askLostEvery
			practice.tell(nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (practice *PracticeFollower) ask(ctx context.Context) (*practiceTimer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, practice.address+"/api/timer", nil)
	if err != nil {
		return nil, err
	}
	response, err := practice.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the field app answered %s", response.Status)
	}
	timer := &practiceTimer{}
	return timer, json.NewDecoder(io.LimitReader(response.Body, maxFmsAnswer)).Decode(timer)
}

func (practice *PracticeFollower) tell(run *practiceRun) {
	practice.mutex.Lock()
	defer practice.mutex.Unlock()
	practice.now = run
}

// follow starts, marks and ends the recording by where the timer is.
func (practice *PracticeFollower) follow(run practiceRun) {
	matchRuns := practice.fms.matchRuns()
	if run.running && !matchRuns {
		practice.tell(&run)
	} else {
		practice.tell(nil)
	}
	recorder := practice.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if practice.session != nil && !slices.Contains(recorder.sessions, practice.session) {
		practice.session = nil // It has ended by itself.
	}
	now := recorder.now()
	current := practice.session
	if current != nil && (matchRuns || run.running && run.elapsed < practice.longest-1) {
		// The FMS runs a match, which is recorded on its own, or the timer began again.
		practice.end(current)
		current = nil
	}
	if run.running && !matchRuns && current == nil {
		if len(recorder.tapes) == 0 {
			return
		}
		session, err := recorder.startNow(KindMatch, run.name)
		if err != nil {
			return
		}
		practice.session, practice.marked, practice.longest, practice.ended = session, 0, 0, false
		practice.paused = time.Time{}
		current = session
		// Joined in the middle: the phases that are over have no mark.
		for practice.marked+1 < len(run.starts) && run.elapsed >= run.starts[practice.marked+1] {
			practice.marked++
		}
	}
	if current == nil {
		return
	}
	switch {
	case run.running:
		practice.longest, practice.paused, practice.ended = run.elapsed, time.Time{}, false
		current.stopAt = now.Add(recordWithoutTimer)
		for practice.marked < len(run.starts) && run.elapsed >= run.starts[practice.marked] {
			practice.mark(now, run.elapsed-run.starts[practice.marked], "phase", run.phases[practice.marked])
			practice.marked++
		}
	case practice.ended:
	case run.elapsed >= run.total && run.total > 0:
		practice.ended = true
		practice.mark(now, run.elapsed-run.total, "end", "End")
		current.stopAt = now.Add(recordAfterPractice)
	case run.elapsed > 0:
		if practice.paused.IsZero() {
			practice.paused = now
			practice.mark(now, 0, "phase", "Paused")
		}
		current.stopAt = practice.paused.Add(longestPause)
	default:
		practice.end(current)
	}
}

// end stops a run that did not come to its end.
func (practice *PracticeFollower) end(session *session) {
	session.discard = practice.longest < shortestPractice.Seconds()
	practice.recorder.stop(session)
	practice.session = nil
	if session.discard {
		log.Print("The practice timer was only started for a moment: its recording is not kept")
	}
}

func (practice *PracticeFollower) mark(now time.Time, ago float64, kind, text string) {
	session := practice.session
	if len(session.Marks) >= maxMarks {
		return
	}
	at := now.Sub(session.Started).Seconds() - ago
	session.Marks = append(session.Marks, Mark{At: math.Round(at*100) / 100, Kind: kind, Text: text})
	session.changed = true
}

// show puts the timer into what is told about the match, when the FMS has no match of its own.
func (practice *PracticeFollower) show(state *FmsState) {
	practice.mutex.Lock()
	defer practice.mutex.Unlock()
	if practice.now == nil || state.Running {
		return
	}
	name, left := practice.now.phase()
	state.Practice, state.Running = true, true
	state.Match, state.State, state.SecondsLeft = practice.now.name, name, int(math.Ceil(left))
	state.Alliances, state.Robots = []RecordedAlliance{}, []FmsRobot{}
}
