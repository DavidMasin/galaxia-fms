package camera

import (
	"context"
	"math"
	"net/http"
	"slices"
	"time"
)

// Recording every time the robot is enabled, for those who work on its code and run neither a match nor practice. It is
// off until somebody chooses it. Whether the robot is enabled is what the robot says, as the FMS passes it on: good enough
// to start a film, and for nothing else.

const (
	askChoiceEvery = 2 * time.Second
	// Autonomous and driving after each other, or a robot that is enabled again and again, are one film.
	recordAfterEnable = 5 * time.Second
	recordRobotGone   = 10 * time.Second
	// A robot that was only touched is not worth a film.
	shortestEnable = time.Second
	// One that somebody left enabled is filmed for this long, and again after it was disabled.
	longestEnable = 20 * time.Minute
	// After a film nothing begins for so long, whatever the robot says. The next one goes back further than this, so
	// nothing is missing in it.
	betweenEnables = 2 * time.Second
)

var modeNames = map[string]string{"auto": "Autonomous", "teleop": "Driving", "test": "Test"}

// robotState is what the FMS tells of the robot.
type robotState struct {
	Enabled *bool  `json:"enabled"` // Nil when nobody knows.
	Mode    string `json:"mode"`
}

func (state robotState) isEnabled() bool { return state.Enabled != nil && *state.Enabled }

// EnableFollower records every enable, while somebody chose that.
type EnableFollower struct {
	fms      *FmsFollower
	recorder *Recorder

	// Only for the goroutine that asks.
	session *session
	enabled time.Duration // How long the robot was, in this film.
	since   time.Time     // When it was enabled; zero while it is not.
	mode    string
	ended   time.Time // The last film.
	waits   bool      // For the robot to be disabled, after a film that was as long as one gets.
}

// NewEnableFollower makes one that asks the same FMS as the given follower.
func NewEnableFollower(fms *FmsFollower, recorder *Recorder) *EnableFollower {
	return &EnableFollower{fms: fms, recorder: recorder}
}

// Run follows the robot until the context ends.
func (enables *EnableFollower) Run(ctx context.Context) {
	for {
		wait := askFmsEvery
		if !enables.wanted() {
			enables.follow(robotState{})
			wait = askChoiceEvery
		} else {
			var state robotState
			err := enables.fms.request(ctx, http.MethodGet, "/api/v1/robot", nil, &state)
			problem := ""
			if err != nil {
				state, wait = robotState{}, askLostEvery
				problem = enableProblem(err)
			}
			enables.recorder.mutex.Lock()
			enables.recorder.enablesProblem = problem
			enables.recorder.mutex.Unlock()
			enables.follow(state)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func enableProblem(err error) string {
	if isRefused(err) {
		return robotProblem(err)
	}
	return "The FMS does not answer, and it is what knows when the robot is enabled."
}

func (enables *EnableFollower) wanted() bool {
	enables.recorder.mutex.Lock()
	defer enables.recorder.mutex.Unlock()
	return enables.recorder.choices.Enables
}

func (enables *EnableFollower) follow(state robotState) {
	matchRuns := enables.fms.matchRuns()
	recorder := enables.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	if enables.session != nil && !slices.Contains(recorder.sessions, enables.session) {
		enables.session, enables.ended = nil, now // Its time was over.
	}
	// A match, a run and what somebody records by hand have their own film.
	other := matchRuns || slices.ContainsFunc(recorder.sessions, func(one *session) bool {
		return one != enables.session && one.Kind != KindClip
	})
	on := state.isEnabled()
	if !on {
		enables.waits = false
	}
	current := enables.session
	if current != nil && (other || now.Sub(current.Started) > longestEnable) {
		enables.waits = !other && on
		enables.count(now, on)
		enables.stop(now)
		return
	}
	if current == nil {
		if !on || other || enables.waits || !recorder.choices.Enables || now.Sub(enables.ended) < betweenEnables {
			return
		}
		session, err := recorder.startNow(KindEnable, "Robot enabled")
		if err != nil {
			return
		}
		enables.session, enables.enabled, enables.since, enables.mode = session, 0, time.Time{}, ""
		current = session
	}
	enables.count(now, on)
	mode := ""
	if on {
		if mode = modeNames[state.Mode]; mode == "" {
			mode = "Enabled"
		}
		current.stopAt = now.Add(recordRobotGone) // In case nobody says any more that it was disabled.
	}
	if mode == enables.mode {
		return
	}
	enables.mode = mode
	if !on {
		mode = "Disabled"
		if state.Enabled == nil {
			mode = "Not known"
			current.stopAt = now.Add(recordRobotGone)
		} else {
			current.stopAt = now.Add(recordAfterEnable)
		}
		current.discard = enables.enabled < shortestEnable
	} else {
		current.discard = false
	}
	if len(current.Marks) < maxMarks {
		at := math.Round(now.Sub(current.Started).Seconds()*100) / 100
		current.Marks = append(current.Marks, Mark{At: at, Kind: "phase", Text: mode})
		current.changed = true
	}
}

// count adds up how long the robot was enabled.
func (enables *EnableFollower) count(now time.Time, on bool) {
	if !enables.since.IsZero() {
		enables.enabled += now.Sub(enables.since)
	}
	if enables.since = now; !on {
		enables.since = time.Time{}
	}
}

func (enables *EnableFollower) stop(now time.Time) {
	enables.session.discard = enables.enabled < shortestEnable
	enables.recorder.stop(enables.session)
	enables.session, enables.ended = nil, now
}
