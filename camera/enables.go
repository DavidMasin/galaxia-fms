package camera

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"slices"
	"time"
)

// Recording every time the robot is enabled, for those who work on its code and run neither a match nor practice. It is on
// unless somebody turned it off. Whether the robot is enabled is what the robot says, as the FMS passes it on: good enough
// to start a film, and for nothing else.
//
// The FMS is asked about twice a second and keeps a recording of the robot for each enable, whose times are exact. So a film
// begins at the enable itself also when this heard of it late, and an enable that came and went while the FMS did not
// answer is still filmed from what the cameras sent last, or said to be missing.

const (
	askChoiceEvery = 2 * time.Second
	// Autonomous and driving after each other, or a robot that is enabled again and again, are one film.
	recordAfterEnable = 5 * time.Second
	recordRobotGone   = 10 * time.Second
	// A robot that was only touched is not worth a film.
	shortestEnable = time.Second
	// One that stays enabled goes on in a new film after this long. The FMS does the same with its recording of the robot.
	longestEnable = 20 * time.Minute
	// How far back this looks for enables without a film when the program starts, and how many it tells.
	lookBack   = 12 * time.Hour
	mostMissed = 50
)

const (
	enableName     = "Robot enabled"
	whyNotRunning  = "The camera program was not running, or did not reach the FMS yet"
	whyFmsLost     = "The FMS did not answer the camera program"
	whyNoMatches   = "Matches are not recorded on this computer"
	whyLate        = "The camera program heard of it too late"
	disabledMode   = "disabled"
	enableListPath = "/api/v1/robot/recordings?limit=100"
	// Two computers' clocks, and two ways to see an enable, differ by less.
	clocksDiffer = 500 * time.Millisecond
)

var modeNames = map[string]string{"auto": "Autonomous", "teleop": "Driving", "test": "Test"}

// robotEnable is the FMS's recording of an enable, by the FMS's clock.
type robotEnable struct {
	Id      string    `json:"id"`
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"` // How long the robot was enabled, or was until now.
	GoingOn bool      `json:"goingOn"`
	ByHand  bool      `json:"byHand"` // It goes on while the robot is disabled.
	Modes   []struct {
		Mode string  `json:"mode"`
		At   float64 `json:"at"`
	} `json:"modes"`
}

// robotState is what the FMS tells of the robot.
type robotState struct {
	Enabled   *bool        `json:"enabled"` // Nil when nobody knows.
	Mode      string       `json:"mode"`
	Problem   string       `json:"problem"`
	Recording *robotEnable `json:"recording"`
	Newest    *robotEnable `json:"newest"` // The last one that is over.
	lost      bool         // The FMS did not answer.
}

func (state robotState) isEnabled() bool { return state.Enabled != nil && *state.Enabled }

// MissedEnable is one that is on no film.
type MissedEnable struct {
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"`
	Why     string    `json:"why"`
}

// touchCount counts the enables of a day that were too short for a film.
type touchCount struct {
	day   string
	count int
}

func (touches *touchCount) add(now time.Time) {
	*touches = touchCount{now.Format(time.DateOnly), touches.on(now) + 1}
}

func (touches touchCount) on(now time.Time) int {
	if touches.day != now.Format(time.DateOnly) {
		return 0
	}
	return touches.count
}

// EnableFollower records every enable, unless somebody turned that off.
type EnableFollower struct {
	fms      *FmsFollower
	recorder *Recorder

	// Only for the goroutine that asks.
	session *session
	enabled time.Duration // How long the robot was, in this film.
	since   time.Time     // When it was enabled; zero while it is not.
	mode    string
	lost    bool // The FMS does not answer.
	refused bool // The film of this enable could not begin.

	began     time.Time // When this first asked.
	asked     time.Time // The last answer: what is new has changed since then.
	notBefore time.Time // The next film is not of anything before this: that has one, or the robot was seen disabled.
	looked    time.Time // The enables until then have a film or are known to be without.
	// Why there may be no film of what began before these moments.
	lostAt                                 time.Time // Until the second answer after it, or zero.
	lostUntil, refusedUntil, unwantedUntil time.Time
	refusedWhy                             string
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
			// What is not wanted is not missed either.
			enables.looked = enables.recorder.now()
			wait = askChoiceEvery
		} else if err := enables.ask(ctx); err != nil {
			wait = askLostEvery
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (enables *EnableFollower) ask(ctx context.Context) error {
	var state robotState
	err := enables.fms.request(ctx, http.MethodGet, "/api/v1/robot", nil, &state)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	problem := ""
	if err != nil {
		state = robotState{lost: true}
		problem = enableProblem(err)
	}
	recorder := enables.recorder
	recorder.mutex.Lock()
	if recorder.choices.Enables {
		recorder.enablesProblem, recorder.enablesWaits = problem, ""
		if problem == "" && state.Enabled == nil {
			recorder.enablesWaits = state.Problem
		}
	}
	recorder.mutex.Unlock()
	enables.follow(state)
	if err == nil {
		enables.lookForMissed(ctx, state)
	}
	return err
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
	if enables.began.IsZero() {
		enables.began, enables.notBefore, enables.asked = now, now, now
	}
	if current := enables.session; current != nil && !slices.Contains(recorder.sessions, current) {
		if current.discard {
			recorder.touches.add(now)
		}
		enables.session, enables.notBefore = nil, current.ended() // Its time was over.
	}
	current := enables.session
	// A match and a run have their own film. While somebody records by hand each enable still gets its own.
	if matchRuns || slices.ContainsFunc(recorder.sessions, func(one *session) bool { return one.Kind == KindMatch }) {
		if current != nil {
			enables.count(now, state.isEnabled())
			enables.stop(now)
		}
		enables.notBefore, enables.asked = now, now
		if !enables.fms.records {
			enables.unwantedUntil = now
		}
		return
	}
	if state.lost {
		if current != nil && !enables.lost && !enables.since.IsZero() {
			// The robot can go on without the FMS, and nobody is there to say that it does not.
			current.stopAt = now.Add(recordWithoutFms)
			enables.changeMode("Not known", now)
		}
		if !enables.lost {
			enables.lost, enables.lostAt = true, now
		}
		return
	}
	if enables.lost {
		enables.lost, enables.lostUntil = false, now
	} else {
		enables.lostAt = time.Time{}
	}
	defer func() { enables.asked = now }()
	on := state.isEnabled()
	changed := enables.changedAt(state, now)
	if current == nil {
		if !on || !recorder.choices.Enables {
			if state.Enabled != nil {
				enables.notBefore, enables.refused = now, false
			}
			return
		}
		if current = enables.start(changed, 0, enables.enabledSince(state)); current == nil {
			return
		}
	} else if on && now.Sub(current.Started) > longestEnable {
		part := max(current.Part, 1) + 1
		if next := enables.start(now, part, now); next != nil {
			next.Follows, current.GoesOnIn = current.Id, next.Id
			recorder.save(next.Recording)
			recorder.stop(current)
			current, changed = next, now
		}
	}
	enables.count(now, on)
	enables.takeLength(state, now)
	mode := "Not known"
	switch {
	case on:
		if mode = modeNames[state.Mode]; mode == "" {
			mode = "Enabled"
		}
		current.stopAt = now.Add(recordRobotGone) // In case nobody says any more that it was disabled.
	case state.Enabled != nil:
		mode = "Disabled"
	}
	current.discard = !on && !current.isPart() && enables.enabled < shortestEnable
	if mode == enables.mode {
		return
	}
	if mode == "Disabled" {
		current.stopAt = now.Add(recordAfterEnable)
	} else if !on {
		current.stopAt = now.Add(recordRobotGone)
	}
	enables.changeMode(mode, changed)
}

// start begins the film of an enable: the first one, or a later part. The robot can have been enabled for longer than the
// film goes back. The caller holds the recorder's mutex.
func (enables *EnableFollower) start(started time.Time, part int, since time.Time) *session {
	recorder, before := enables.recorder, enables.recorder.lastOne()
	if part > 0 || before != nil && (before.Kind != KindEnable || !before.CutOff) {
		before = nil
	}
	session, err := recorder.startFrom(KindEnable, partName(part), started)
	if err != nil {
		if !enables.refused {
			log.Printf("The robot is enabled and not recorded: %v", err)
		}
		enables.refused, enables.refusedUntil, enables.refusedWhy = true, recorder.now(), err.Error()
		return nil
	}
	session.Part = part
	if before != nil {
		// Perhaps this program was ended in the middle of the same enable.
		session.cutOff, session.since = before, since
		if before.Seconds > 0 || !before.GoingOn {
			recorder.join(session.Recording)
		} // Else its length is not known before it is finished, which can take longer than the FMS takes to answer.
	}
	enables.session, enables.enabled, enables.since, enables.mode = session, 0, time.Time{}, ""
	enables.refused = false
	return session
}

func partName(part int) string {
	if part == 0 {
		return enableName
	}
	return fmt.Sprintf("%s, part %d", enableName, part)
}

// join makes a film the next part of the one that was cut off before it, if both are of the same enable. The caller holds
// the mutex.
func (recorder *Recorder) join(recording *Recording) {
	before := recording.cutOff
	recording.cutOff = nil
	if !recording.since.Before(before.ended().Add(clocksDiffer)) {
		return
	}
	recording.Part = max(before.Part, 1) + 1
	if recording.Match == enableName { // Else somebody gave it another name.
		recording.Match = partName(recording.Part)
	}
	recording.Follows, before.GoesOnIn = before.Id, recording.Id
	recorder.saveChange(before)
	recorder.saveChange(recording)
}

// lastOne is the newest recording, or nil. The caller holds the mutex.
func (recorder *Recorder) lastOne() *Recording {
	if len(recorder.list) == 0 {
		return nil
	}
	return recorder.list[len(recorder.list)-1]
}

// local is a moment of the FMS by this computer's clock.
func (enables *EnableFollower) local(at time.Time) time.Time {
	return at.Add(-enables.fms.ahead())
}

// enabledSince is when the robot was enabled the last time, as the FMS noted it, or now.
func (enables *EnableFollower) enabledSince(state robotState) time.Time {
	since := enables.recorder.now()
	if state.Recording == nil {
		return since
	}
	for _, mode := range slices.Backward(state.Recording.Modes) {
		if mode.Mode == disabledMode {
			break
		}
		since = enables.local(state.Recording.at(mode.At))
	}
	return since
}

func (enable *robotEnable) at(seconds float64) time.Time {
	return enable.Started.Add(time.Duration(seconds * float64(time.Second)))
}

// changedAt is when the robot came to be as it is now. It is not before the last answer, when that was not so yet, and not
// further back than the cameras' last seconds go. The caller holds the recorder's mutex.
func (enables *EnableFollower) changedAt(state robotState, now time.Time) time.Time {
	at := now
	if enables.session == nil {
		at = enables.enabledSince(state)
	} else if recording := state.Recording; recording != nil && len(recording.Modes) > 0 {
		last := recording.Modes[len(recording.Modes)-1]
		if state.Enabled != nil && *state.Enabled == (last.Mode != disabledMode) {
			at = enables.local(recording.at(last.At))
		}
		if at.Before(enables.lostAt) {
			at = now // It is as it was before, and only known again.
		}
	}
	for _, earliest := range []time.Time{enables.asked, enables.notBefore, now.Add(-keepTape)} {
		if at.Before(earliest) {
			at = earliest
		}
	}
	if at.After(now) {
		at = now
	}
	return at
}

func (enables *EnableFollower) changeMode(mode string, at time.Time) {
	enables.mode = mode
	enables.session.markPhase(mode, at)
}

func (session *session) markPhase(text string, at time.Time) {
	if len(session.Marks) >= maxMarks {
		return
	}
	seconds := math.Round(at.Sub(session.Started).Seconds()*100) / 100
	session.Marks = append(session.Marks, Mark{At: seconds, Kind: "phase", Text: text})
	session.changed = true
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

// takeLength takes the length from the FMS, which hears every change. Asked twice a second, a robot that was enabled for
// little more than the shortest time can look like less.
func (enables *EnableFollower) takeLength(state robotState, now time.Time) {
	for _, one := range []*robotEnable{state.Recording, state.Newest} {
		if one == nil || one.ByHand || enables.local(one.Started).Before(enables.session.Started.Add(recordBefore-clocksDiffer)) {
			continue
		}
		enables.enabled = max(enables.enabled, min(time.Duration(one.Seconds*float64(time.Second)), now.Sub(enables.session.Started)))
	}
}

func (enables *EnableFollower) stop(now time.Time) {
	enables.session.discard = !enables.session.isPart() && enables.enabled < shortestEnable
	enables.recorder.stop(enables.session)
	enables.session, enables.notBefore = nil, now
}

// lookForMissed looks through what the FMS recorded of the robot since the last time for enables that no film shows.
func (enables *EnableFollower) lookForMissed(ctx context.Context, state robotState) {
	recorder := enables.recorder
	if enables.looked.IsZero() {
		recorder.mutex.Lock()
		enables.looked = recorder.now().Add(-lookBack)
		for _, recording := range recorder.list {
			live := slices.ContainsFunc(recorder.sessions, func(one *session) bool { return one.Recording == recording })
			if !live && recording.Started.After(enables.looked) {
				enables.looked = recording.Started
			}
		}
		recorder.mutex.Unlock()
	}
	if state.Newest == nil || !enables.local(state.Newest.Started).After(enables.looked) {
		return
	}
	var answer struct {
		Recordings []robotEnable `json:"recordings"`
	}
	if err := enables.fms.request(ctx, http.MethodGet, enableListPath, nil, &answer); err != nil {
		answer.Recordings = []robotEnable{*state.Newest}
	}
	slices.SortFunc(answer.Recordings, func(a, b robotEnable) int { return a.Started.Compare(b.Started) })
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	for _, one := range answer.Recordings {
		started := enables.local(one.Started)
		if one.GoingOn || !started.After(enables.looked) {
			continue
		}
		enables.looked = started
		if !one.ByHand && one.Seconds >= shortestEnable.Seconds() && !recorder.shows(started, one.Seconds) {
			enables.catchUp(one, started)
		}
	}
}

// shows says whether something was recorded during an enable. The caller holds the mutex.
func (recorder *Recorder) shows(started time.Time, seconds float64) bool {
	ended := started.Add(time.Duration(seconds * float64(time.Second)))
	for _, recording := range recorder.list {
		if recording.Kind == KindClip || !recording.Started.Before(ended) {
			continue
		}
		// One that goes on has no length yet, and neither has one that is being finished after a crash.
		if recording.GoingOn && recording.Seconds == 0 || recording.ended().After(started) {
			return true
		}
	}
	return false
}

// remembers says whether a camera's last seconds go back to before a moment. Without any camera there is nothing to
// remember, and the entry with what the robot told is all there can be; unless they are only not here yet. The caller holds
// the mutex.
func (recorder *Recorder) remembers(ended time.Time, notHereYet bool) bool {
	for _, tape := range recorder.tapes {
		if len(tape.pieces) > 0 && tape.pieces[0].at.Before(ended) {
			return true
		}
	}
	return len(recorder.tapes) == 0 && !notHereYet
}

// catchUp makes the film of an enable that is over from what the cameras sent last, or notes that there is none. The
// caller holds the recorder's mutex.
func (enables *EnableFollower) catchUp(one robotEnable, started time.Time) {
	recorder := enables.recorder
	now := recorder.now()
	why := whyLate
	switch {
	case started.Before(enables.refusedUntil):
		why = enables.refusedWhy
	case started.Before(enables.unwantedUntil):
		why = whyNoMatches
	case now.Sub(started) < keepTape && recorder.remembers(started.Add(time.Duration(one.Seconds*float64(time.Second))),
		started.Before(enables.began)):
		session, err := recorder.startFrom(KindEnable, enableName, started)
		if err == nil {
			for _, mode := range one.Modes {
				name := modeNames[mode.Mode]
				if mode.Mode == disabledMode {
					name = "Disabled"
				} else if name == "" {
					name = "Enabled"
				}
				session.markPhase(name, enables.local(one.at(mode.At)))
			}
			recorder.stop(session)
			return
		}
		why = err.Error()
	case started.Before(enables.began):
		why = whyNotRunning
	case started.Before(enables.lostUntil):
		why = whyFmsLost
	}
	log.Printf("No film of the robot enabled at %s: %s", started.Format(time.TimeOnly), why)
	recorder.missed = slices.Insert(recorder.missed, 0, MissedEnable{started, one.Seconds, why})
	recorder.missed = recorder.missed[:min(len(recorder.missed), mostMissed)]
}
