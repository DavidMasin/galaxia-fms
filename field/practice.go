// Driver practice: one team's robot drives a whole match, one part of it, or freely for a while, again and again,
// without a schedule. A run is a test match that remembers its teams and which part is played, so that every stop,
// check, device and display works as in any match. Only a person starts one.
//
// A part is played by starting the match clock where the part begins and stopping it where it ends: the game keeps all
// its phases, and what goes by the phase or the match time finds what it would find in a whole match.
//
// While the driver stations are in control (as in normal mode) the field neither enables nor stops a robot. A run is
// then a clock with the field's sounds, lights and score, and says so (RobotsHeld).

package field

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/drills"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"log"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// The parts every game can have; besides them, each phase in which drivers drive or robots are autonomous is
	// "phase:" and its id, and each drill is "drill:" and its id (see practice_drill.go).
	PracticeWholeMatch = "match"
	PracticeAutonomous = "auto"
	PracticeDriving    = "driving"
	PracticeFree       = "free"
	practicePhase      = "phase:"

	// DefaultPracticeFreeMinutes and MaxPracticeFreeMinutes are how long free driving lasts. It always ends by itself,
	// because nobody may be left to end it: the one who started it can have closed the page.
	DefaultPracticeFreeMinutes = 10
	MaxPracticeFreeMinutes     = 15

	// MaxPracticeNameLength is how long the name of a driver may be, and MaxPracticeNoteLength a note, in characters.
	MaxPracticeNameLength = 40
	MaxPracticeNoteLength = 200

	maxPracticeMarks = 500
	// How long the score of a run stays on the field before the next one is made ready.
	practiceOverSec = 15
	// How often it is looked at whether the practice message has changed.
	practiceLookPeriod = 250 * time.Millisecond
)

// practiceRun is what driver practice has on the field.
type practiceRun struct {
	match *model.Match // The test match that is the run; another match on the field ends the practice.
	part  string
	free  int // Minutes of free driving.
	// length is how many seconds the clock runs where the game does not say it: free driving and drills. Otherwise 0.
	length  float64
	drill   *model.Drill // The drill that is loaded, if it is one.
	playing *drillRun    // The drill while it is driven.
	// The record of the run that is on or was the last, and nil before one has started.
	record    *model.PracticeRun
	overAt    time.Time
	lostSince time.Time // When a robot was first missed, while one is.
	linkLost  time.Duration
	// The part that is played, worked out once for the game it belongs to.
	played     PracticePart
	playedGame *gamedef.Game
}

// PracticePart is something that can be practised.
type PracticePart struct {
	Id      string  `json:"id"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	// Robots is what the robots do first: auto or teleop.
	Robots string `json:"robots"`
	// Drill says what a drill asks; nil for a part of the match.
	Drill       *PracticePartDrill `json:"drill,omitempty"`
	first, last int
}

// PracticeSetup is what a person chooses. What is nil stays as it is.
type PracticeSetup struct {
	Teams       map[string]int `json:"teams"`
	Part        *string        `json:"part"`
	Driver      *string        `json:"driver"`
	FreeMinutes *int           `json:"freeMinutes"`
}

// PracticeMessage is all there is to know about driver practice, for browsers and the API. It is sent when something
// other than its clock changes; the clock goes on from StartedAt.
type PracticeMessage struct {
	Active         bool                `json:"active"` // Practice is on the field.
	State          string              `json:"state"`  // idle, busy, waiting, ready, countdown, running or over.
	OnField        string              `json:"onField"`
	RobotsHeld     bool                `json:"robotsHeld"` // False while the driver stations enable and stop the robots.
	Teams          map[string]int      `json:"teams"`
	Stations       []string            `json:"stations"`
	Part           string              `json:"part"`
	Driver         string              `json:"driver"`
	FreeMinutes    int                 `json:"freeMinutes"`
	MaxFreeMinutes int                 `json:"maxFreeMinutes"`
	Parts          []PracticePart      `json:"parts"`
	WaitingFor     []string            `json:"waitingFor"`
	RunId          int                 `json:"runId"` // The run that is on, or 0.
	Phase          string              `json:"phase"`
	RemainingSec   float64             `json:"remainingSec"` // Left of what the clock shows now, and of the whole run.
	RunSec         float64             `json:"runSec"`
	ElapsedSec     float64             `json:"elapsedSec"`
	StartedAt      *time.Time          `json:"startedAt"`
	StartsInSec    float64             `json:"startsInSec"` // During the countdown.
	Drill          *PracticeDrillState `json:"drill"`
	Marks          []float64           `json:"marks"`
	Score          map[string]float64  `json:"score"`
	Drivers        []string            `json:"drivers"`
	LastRun        *model.PracticeRun  `json:"lastRun"`
	Robots         []PracticeRobotLink `json:"robots"`
}

// PracticeRobotLink is how far the field sees one of the robots.
type PracticeRobotLink struct {
	Station   string `json:"station"`
	Team      int    `json:"team"`
	Connected bool   `json:"connected"`
	Stopped   bool   `json:"stopped"` // By an E-stop or an A-stop of the field.
}

// practiceLook is what the practice message was made of when it was last sent.
type practiceLook struct {
	message *PracticeMessage
	at      time.Time // When it was sent; zero once it has been sent again.
	drivers []string
	lastRun *model.PracticeRun
	read    bool // Whether drivers and lastRun have been read since a run was changed.
}

// PracticeParts lists what the active game lets a driver practise: the whole match, each stretch of it, each phase of
// a stretch that has several, and free driving.
func (arena *Arena) PracticeParts(freeMinutes int) []PracticePart {
	phases := arena.Game.Match.Phases
	parts := []PracticePart{{
		Id: PracticeWholeMatch, Name: "Whole match", Seconds: arena.Game.Duration(), last: len(phases) - 1,
	}}
	for _, phase := range phases {
		if phase.Robots != gamedef.RobotsDisabled {
			parts[0].Robots = phase.Robots
			break
		}
	}
	var single []PracticePart
	for _, stretch := range []struct{ robots, id, name string }{
		{gamedef.RobotsAuto, PracticeAutonomous, "Autonomous only"},
		{gamedef.RobotsTeleop, PracticeDriving, "Driving only"},
	} {
		first := slices.IndexFunc(phases, func(phase *gamedef.Phase) bool { return phase.Robots == stretch.robots })
		if first < 0 {
			continue
		}
		part := PracticePart{Id: stretch.id, Name: stretch.name, Robots: stretch.robots, first: first, last: first}
		for i := first; i < len(phases) && phases[i].Robots == stretch.robots; i++ {
			part.last = i
			part.Seconds += phases[i].Duration
		}
		parts = append(parts, part)
	}
	for i, phase := range phases {
		neighbour := i > 0 && phases[i-1].Robots == phase.Robots ||
			i+1 < len(phases) && phases[i+1].Robots == phase.Robots
		if phase.Robots != gamedef.RobotsDisabled && neighbour {
			single = append(single, PracticePart{
				Id: practicePhase + phase.ID, Name: phase.Name, Seconds: phase.Duration, Robots: phase.Robots,
				first: i, last: i,
			})
		}
	}
	parts = append(parts, single...)
	if first := slices.IndexFunc(phases, func(phase *gamedef.Phase) bool {
		return phase.Robots == gamedef.RobotsTeleop
	}); first >= 0 {
		parts = append(parts, PracticePart{
			Id: PracticeFree, Name: "Free driving", Seconds: float64(freeMinutes * 60), Robots: gamedef.RobotsTeleop,
			first: first, last: first,
		})
		for i := range arena.drills {
			parts = append(parts, drillPart(&arena.drills[i], first))
		}
	}
	return parts
}

// practicePart returns the part with the given id, or the whole match if the active game has no such part.
func (arena *Arena) practicePart(id string, freeMinutes int) PracticePart {
	parts := arena.PracticeParts(freeMinutes)
	for _, part := range parts {
		if part.Id == id {
			return part
		}
	}
	return parts[0]
}

// PracticeLoaded reports whether the match on the field is a run of driver practice.
func (arena *Arena) PracticeLoaded() bool {
	return arena.practice != nil && arena.practice.match == arena.CurrentMatch
}

// practisesPart reports whether the match on the field ends, begins or lasts otherwise than the game says.
func (arena *Arena) practisesPart() bool {
	return arena.PracticeLoaded() && arena.practice.part != PracticeWholeMatch
}

func (arena *Arena) loadedPart() *PracticePart {
	practice := arena.practice
	if practice.playedGame != arena.Game {
		practice.played, practice.playedGame = arena.practicePart(practice.part, practice.free), arena.Game
	}
	return &practice.played
}

// firstPhase returns the index of the phase in which the match on the field starts.
func (arena *Arena) firstPhase() int {
	if !arena.practisesPart() {
		return 0
	}
	return arena.loadedPart().first
}

// lastPhase returns the index of the phase with which the match on the field ends.
func (arena *Arena) lastPhase() int {
	if !arena.practisesPart() {
		return len(arena.Game.Match.Phases) - 1
	}
	return arena.loadedPart().last
}

// phaseDuration returns how long the phase with the given index lasts in the match on the field.
func (arena *Arena) phaseDuration(index int) float64 {
	if index < 0 || index >= len(arena.Game.Match.Phases) {
		return 0
	}
	if arena.practisesPart() && arena.practice.length > 0 && index == arena.firstPhase() {
		return arena.practice.length
	}
	return arena.Game.Match.Phases[index].Duration
}

// stretchClock gives the game's expressions and the devices the length that free driving or a drill really has.
func (arena *Arena) stretchClock(clock *scoring.Clock) {
	if !arena.practisesPart() || arena.practice.length == 0 {
		return
	}
	clock.PhaseDuration = arena.phaseDuration(arena.PhaseIndex)
	clock.PhaseElapsed = math.Min(arena.PhaseTimeSec(), clock.PhaseDuration)
	clock.MatchTime = arena.phaseStartSec(arena.PhaseIndex) + clock.PhaseElapsed
	clock.MatchRemaining = clock.PhaseDuration - clock.PhaseElapsed
}

// ErrPracticeRunning is returned for what cannot be done during a run.
var ErrPracticeRunning = errors.New("a match or a run is going on; stop it first")

// SetUpPractice stores what is to be practised and puts it on the field, ready to start. Without a team yet, the rest is
// kept until there is one.
func (arena *Arena) SetUpPractice(setup PracticeSetup) error {
	if err := arena.PracticeMayLoad(); err != nil {
		return err
	}
	settings, err := arena.practiceSettings(setup)
	if err != nil {
		return err
	}
	if err = arena.Database.UpdateEventSettings(settings); err != nil {
		return err
	}
	*arena.EventSettings = *settings
	if len(settings.PracticeTeams) == 0 {
		return nil
	}
	return arena.loadPractice()
}

// CheckPracticeSetup returns why the setup cannot be used, or nil, and changes nothing.
func (arena *Arena) CheckPracticeSetup(setup PracticeSetup) error {
	_, err := arena.practiceSettings(setup)
	return err
}

// practiceSettings returns the event's settings with the setup taken into them.
func (arena *Arena) practiceSettings(setup PracticeSetup) (*model.EventSettings, error) {
	settings := *arena.EventSettings
	if setup.Teams != nil {
		teams, err := arena.checkPracticeTeams(setup.Teams)
		if err != nil {
			return nil, err
		}
		settings.PracticeTeams = teams
	}
	if setup.FreeMinutes != nil {
		if *setup.FreeMinutes < 1 || *setup.FreeMinutes > MaxPracticeFreeMinutes {
			return nil, fmt.Errorf("free driving lasts from 1 to %d minutes", MaxPracticeFreeMinutes)
		}
		settings.PracticeFreeMinutes = *setup.FreeMinutes
	}
	if setup.Part != nil {
		if !slices.ContainsFunc(arena.PracticeParts(1), func(part PracticePart) bool { return part.Id == *setup.Part }) {
			return nil, fmt.Errorf("%s has no part %q to practise", arena.Game.Name, *setup.Part)
		}
		settings.PracticePart = *setup.Part
	}
	if setup.Driver != nil {
		settings.PracticeDriver = shortText(*setup.Driver, MaxPracticeNameLength)
	}
	return &settings, nil
}

// PracticeMayLoad returns why practice cannot be put on the field now, or nil.
func (arena *Arena) PracticeMayLoad() error {
	switch {
	case arena.MatchState == PreMatch, arena.MatchState == PostMatch && arena.PracticeLoaded():
		return nil
	case arena.MatchState == PostMatch:
		return fmt.Errorf("%s has a result that is not committed: commit or discard it on Match play first",
			arena.CurrentMatch.LongName)
	case arena.MatchState == TimeoutActive, arena.MatchState == PostTimeout:
		return errors.New("a timeout is running; end it first")
	}
	return ErrPracticeRunning
}

func (arena *Arena) checkPracticeTeams(wanted map[string]int) (map[string]int, error) {
	teams := map[string]int{}
	for station, team := range wanted {
		if team == 0 {
			continue
		}
		if !slices.Contains(arena.activeStationIds(), station) {
			return nil, fmt.Errorf("%s has no station %q", arena.Game.Name, station)
		}
		if team < 0 || team > MaxTeamNumber {
			return nil, fmt.Errorf("%d is not a team number", team)
		}
		for other, otherTeam := range teams {
			if otherTeam == team {
				return nil, fmt.Errorf("team %d is in both %s and %s", team, min(other, station), max(other, station))
			}
		}
		teams[station] = team
	}
	if len(teams) == 0 {
		return nil, errors.New("type the number of the team that practises")
	}
	return teams, nil
}

// practiceTeams returns the stored teams at the stations that the active game has.
func (arena *Arena) practiceTeams() map[string]int {
	teams := map[string]int{}
	for station, team := range arena.EventSettings.PracticeTeams {
		if slices.Contains(arena.activeStationIds(), station) {
			teams[station] = team
		}
	}
	return teams
}

func (arena *Arena) practiceFreeMinutes() int {
	if minutes := arena.EventSettings.PracticeFreeMinutes; minutes > 0 {
		return min(minutes, MaxPracticeFreeMinutes)
	}
	return DefaultPracticeFreeMinutes
}

// loadPractice puts the stored practice on the field, over a run that has ended. The access point is left alone when
// it has the same teams already, so that the robot stays connected from one run to the next.
func (arena *Arena) loadPractice() error {
	if err := arena.PracticeMayLoad(); err != nil {
		return err
	}
	teams := arena.practiceTeams()
	if len(teams) == 0 {
		return errors.New("type the number of the team that practises")
	}
	match := &model.Match{Type: model.Test, ShortName: "T", LongName: "Practice"}
	for station, team := range teams {
		setMatchTeam(match, station, team)
	}
	sameTeams := arena.PracticeLoaded() && matchTeams(match) == matchTeams(arena.CurrentMatch)
	if err := arena.ResetMatch(); err != nil {
		return err
	}
	if sameTeams {
		var onField [6]*model.Team
		for i, station := range accessPointStationIds {
			onField[i] = arena.AllianceStations[station].Team
		}
		arena.preloadedTeams = &onField
	}
	var last *model.PracticeRun
	if arena.practice != nil {
		last = arena.practice.record
	}
	arena.savePracticeScore()
	arena.endDrill()
	arena.practice = &practiceRun{
		match: match, part: arena.EventSettings.PracticePart, free: arena.practiceFreeMinutes(), record: last,
	}
	if arena.practice.part == "" {
		arena.practice.part = PracticeWholeMatch
	}
	// A game that was changed may not have the part any more.
	part := arena.loadedPart()
	arena.practice.part = part.Id
	arena.practice.drill = arena.drillOfPart(part.Id)
	if part.Id == PracticeFree || arena.practice.drill != nil {
		arena.practice.length = part.Seconds
	}
	if err := arena.LoadMatch(match); err != nil {
		return err
	}
	arena.MatchTimeNotifier.Notify()
	return arena.BypassEmptyStations()
}

// leavePractice is told of every match that is loaded. Any match but a run takes the practice off the field.
func (arena *Arena) leavePractice(next *model.Match) {
	if arena.practice == nil || arena.practice.match == next {
		return
	}
	arena.savePracticeScore()
	arena.endDrill()
	arena.practice = nil
}

// closePracticeRecord closes the record of a run that Galaxia itself was closed in. Practice is not put back on the
// field after a restart: that would set up the access point without a person having pressed anything.
func (arena *Arena) closePracticeRecord() {
	runs, err := arena.Database.GetPracticeRuns(0, 1)
	if err == nil && len(runs) > 0 && runs[0].Running {
		runs[0].Running, runs[0].Stopped = false, true
		err = arena.Database.UpdatePracticeRun(&runs[0])
	}
	if err != nil {
		log.Printf("Failed to close the record of the last practice run: %v", err)
	}
}

// StartPractice starts the next run, for a person who pressed Start. All that keeps a match from starting keeps it from
// starting too.
func (arena *Arena) StartPractice() error {
	if !arena.PracticeLoaded() {
		if err := arena.loadPractice(); err != nil {
			return err
		}
	}
	arena.MuteMatchSounds = false
	return arena.StartMatch()
}

// StopPractice ends the run that is on, or calls its countdown off.
func (arena *Arena) StopPractice() error {
	if !arena.PracticeLoaded() {
		return errors.New("no practice is on the field")
	}
	if arena.MatchState != Countdown && arena.MatchState != InMatch {
		return errors.New("no run is going on")
	}
	return arena.AbortMatch()
}

// NextPractice makes the next run ready at once, instead of a while after the last.
func (arena *Arena) NextPractice() error {
	return arena.loadPractice()
}

// practiceWithoutRobots reports whether the match on the field is a run in which the driver stations enable the robots:
// a clock, for which no robot has to be connected to the field.
func (arena *Arena) practiceWithoutRobots() bool {
	return arena.PracticeLoaded() && arena.EventSettings.DriverStationsInControl
}

// openPracticeRun starts the record of a run that has just started.
func (arena *Arena) openPracticeRun() {
	if !arena.PracticeLoaded() {
		return
	}
	practice, part := arena.practice, arena.loadedPart()
	practice.record = &model.PracticeRun{
		StartedAt: arena.CurrentMatch.StartedAt.UTC(), Driver: arena.EventSettings.PracticeDriver, Teams: arena.practiceTeams(),
		GameId: arena.Game.ID, Part: part.Id, PartName: part.Name, PlannedSeconds: part.Seconds, Running: true,
		RobotsHeld: !arena.EventSettings.DriverStationsInControl, Score: map[string]float64{}, Marks: []float64{},
	}
	arena.startDrill()
	if err := arena.Database.CreatePracticeRun(practice.record); err != nil {
		log.Printf("Failed to store the practice run: %v", err)
	}
	arena.practiceSent.read = false
	arena.refreshBusContext()
	arena.Bus.Publish("practice.started", practiceEvent(practice.record))
}

func practiceEvent(run *model.PracticeRun) map[string]any {
	event := map[string]any{
		"run": run.Id, "startedAt": run.StartedAt, "driver": run.Driver, "teams": maps.Clone(run.Teams), "part": run.Part,
		"partName": run.PartName, "seconds": run.Seconds, "stopped": run.Stopped,
	}
	if run.Drill != nil {
		event["drill"] = run.Drill.Id
		if result := drills.Result(run); result != nil {
			event["result"], event["resultText"] = result.Value, result.Text
		}
	}
	return event
}

// recordPracticeRun closes the record of a run that has just ended.
func (arena *Arena) recordPracticeRun(aborted bool) {
	if !arena.PracticeLoaded() || arena.practice.record == nil || !arena.practice.record.Running {
		return
	}
	practice := arena.practice
	practice.overAt = time.Now()
	run := practice.record
	run.Running, run.Stopped = false, aborted
	run.Seconds = roundTenth(arena.matchEndTimeSec - arena.phaseStartSec(arena.firstPhase()))
	if !practice.lostSince.IsZero() {
		practice.linkLost += time.Since(practice.lostSince)
		practice.lostSince = time.Time{}
	}
	run.LinkLostSec = roundTenth(practice.linkLost.Seconds())
	run.Score = arena.practiceScore()
	arena.closeDrillRecord(run, aborted)
	arena.storePracticeRun(run)
	arena.Bus.Publish("practice.ended", practiceEvent(run))
}

// savePracticeScore stores the score of the last run once more, with what was counted after its end.
func (arena *Arena) savePracticeScore() {
	if !arena.PracticeLoaded() || arena.practice.record == nil || arena.practice.record.Running ||
		arena.practice.overAt.IsZero() {
		return
	}
	arena.practice.overAt = time.Time{}
	if score := arena.practiceScore(); !maps.Equal(score, arena.practice.record.Score) {
		arena.practice.record.Score = score
		arena.storePracticeRun(arena.practice.record)
	}
}

func (arena *Arena) storePracticeRun(run *model.PracticeRun) {
	arena.practiceSent.read = false
	arena.storePracticeMarks(run)
}

// storePracticeMarks stores a run that goes on. It changes neither the drivers nor the last run, which are therefore not
// read again: with thousands of runs that takes too long for the middle of one.
func (arena *Arena) storePracticeMarks(run *model.PracticeRun) {
	if run.Id == 0 {
		return
	}
	if err := arena.Database.UpdatePracticeRun(run); err != nil {
		log.Printf("Failed to store the practice run: %v", err)
	}
}

func (arena *Arena) practiceScore() map[string]float64 {
	scores := map[string]float64{}
	if result, _, _ := arena.ScoreSnapshot(); result != nil {
		for id, alliance := range result.Alliances {
			scores[id] = alliance.Score
		}
	}
	return scores
}

func roundTenth(value float64) float64 {
	return math.Round(value*10) / 10
}

// MarkPractice notes a moment of the run that is on, such as the end of a cycle.
func (arena *Arena) MarkPractice() error {
	run, err := arena.markedRun()
	if err != nil {
		return err
	}
	if arena.practice.playing != nil {
		return arena.pressDrill()
	}
	if len(run.Marks) >= maxPracticeMarks {
		return errors.New("this run has all the marks it can hold")
	}
	elapsed := arena.MatchTimeSec() - arena.phaseStartSec(arena.firstPhase())
	run.Marks = append(slices.Clone(run.Marks), roundTenth(elapsed))
	arena.storePracticeMarks(run)
	return nil
}

// UnmarkPractice takes the last mark of the run back.
func (arena *Arena) UnmarkPractice() error {
	run, err := arena.markedRun()
	if err != nil {
		return err
	}
	if arena.practice.playing != nil {
		return arena.takeBackDrill()
	}
	if len(run.Marks) == 0 {
		return errors.New("this run has no mark")
	}
	run.Marks = slices.Clone(run.Marks[:len(run.Marks)-1])
	arena.storePracticeMarks(run)
	return nil
}

func (arena *Arena) markedRun() (*model.PracticeRun, error) {
	if !arena.PracticeLoaded() || arena.MatchState != InMatch || arena.practice.record == nil {
		return nil, errors.New("no run is going on")
	}
	return arena.practice.record, nil
}

// ChangePracticeRun corrects who drove in a stored run, or its note. What is nil stays as it is.
func (arena *Arena) ChangePracticeRun(id int, driver, note *string) (*model.PracticeRun, error) {
	run, err := arena.Database.GetPracticeRunById(id)
	if err != nil || run == nil {
		return nil, err
	}
	if practice := arena.practice; practice != nil && practice.record != nil && practice.record.Id == id {
		// The one in memory is stored again at the end of the run.
		run = practice.record
	}
	if driver != nil {
		run.Driver = shortText(*driver, MaxPracticeNameLength)
	}
	if note != nil {
		run.Note = shortText(*note, MaxPracticeNoteLength)
	}
	arena.practiceSent.read = false
	if err = arena.Database.UpdatePracticeRun(run); err != nil {
		return nil, err
	}
	runs, err := arena.PracticeRuns(0, 0)
	for i := range runs {
		if runs[i].Id == id {
			return &runs[i], nil
		}
	}
	return run, err
}

// DeletePracticeRun forgets a run, unless it is going on.
func (arena *Arena) DeletePracticeRun(id int) error {
	if practice := arena.practice; practice != nil && practice.record != nil && practice.record.Id == id {
		if practice.record.Running {
			return ErrPracticeRunning
		}
		practice.record = nil
	}
	arena.practiceSent.read = false
	return arena.Database.DeletePracticeRun(id)
}

// ForgetPracticeRuns deletes every run.
func (arena *Arena) ForgetPracticeRuns() error {
	if arena.practice != nil {
		if arena.practice.record != nil && arena.practice.record.Running {
			return ErrPracticeRunning
		}
		arena.practice.record = nil
	}
	arena.practiceSent.read = false
	return arena.Database.TruncatePracticeRuns()
}

// shortText takes out line breaks and double spaces and cuts a text to a length.
func shortText(text string, length int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > length {
		text = string([]rune(text)[:length])
	}
	return text
}

// updatePractice is practice's part of a pass of the arena loop.
func (arena *Arena) updatePractice(now time.Time) {
	if arena.PracticeLoaded() {
		switch arena.MatchState {
		case InMatch:
			arena.playDrill(now)
			arena.watchPracticeRobots(now)
		case PostMatch:
			// Never while somebody is still entering the score, nor while a stop is pressed. This loads the next run,
			// it does not start it.
			if practice := arena.practice; !practice.overAt.IsZero() &&
				now.Sub(practice.overAt) >= practiceOverSec*time.Second && !arena.practiceScoreOpen() &&
				!arena.practiceStopped() {
				if err := arena.loadPractice(); err != nil {
					log.Printf("The next practice run was not made ready: %v", err)
					practice.overAt = now
				}
			}
		}
	}
	if now.Sub(arena.practiceLooked) < practiceLookPeriod && arena.MatchState == arena.lastMatchState &&
		arena.PhaseIndex == arena.lastPhaseIndex {
		return
	}
	arena.practiceLooked = now
	message := arena.practiceMessage()
	timeless := *message
	timeless.RemainingSec, timeless.RunSec, timeless.ElapsedSec, timeless.StartsInSec = 0, 0, 0, 0
	if arena.practiceSent.message == nil || !reflect.DeepEqual(*arena.practiceSent.message, timeless) {
		arena.practiceSent.message, arena.practiceSent.at = &timeless, now
		arena.tellPractice(message)
	} else if at := arena.practiceSent.at; !at.IsZero() && now.Sub(at) >= time.Second {
		// Once more: the answer to a press can reach a page after the news of what the press led to, such as the end of
		// a drill, and the page would then show the older of the two.
		arena.practiceSent.at = time.Time{}
		arena.tellPractice(message)
	}
}

// practiceScoreOpen reports whether a scoring or referee's tablet is open that is not done with the score.
func (arena *Arena) practiceScoreOpen() bool {
	for _, panel := range arena.ScoringPanels() {
		if arena.ScoringPanelRegistry.GetNumPanels(panel.ID) > arena.GetNumScoreCommitted(panel.ID) {
			return true
		}
	}
	return arena.ScoringPanelRegistry.GetNumPanels(HeadRefereePosition) > 0 && !arena.RefereeScoreReady()
}

// practiceStopped reports whether a stop of the field or of a station is pressed.
func (arena *Arena) practiceStopped() bool {
	if arena.Devices.Stops().FieldStop || arena.Plc.IsEnabled() && arena.Plc.GetFieldEStop() {
		return true
	}
	for _, station := range arena.AllianceStations {
		if station.EStop || station.AStop {
			return true
		}
	}
	return false
}

// watchPracticeRobots notes the lowest battery and the lost links of a run, and ends it when every robot in it has been
// emergency stopped: none of them can move again before the next.
func (arena *Arena) watchPracticeRobots(now time.Time) {
	run := arena.practice.record
	if run == nil || arena.EventSettings.DriverStationsInControl {
		// The field does not hear from the robots: nothing is better than a wrong figure.
		return
	}
	stopped, robots, missing := 0, 0, false
	for _, stationId := range arena.activeStationIds() {
		station := arena.AllianceStations[stationId]
		if station.Team == nil || station.Bypass {
			continue
		}
		robots++
		if station.EStop {
			stopped++
		}
		if station.DsConn == nil || !station.DsConn.RobotLinked {
			missing = true
		} else if volts := station.DsConn.BatteryVoltage; volts > 0 && (run.MinBattery == 0 || volts < run.MinBattery) {
			run.MinBattery = math.Round(volts*100) / 100
		}
	}
	if missing && arena.practice.lostSince.IsZero() {
		arena.practice.lostSince = now
	} else if !missing && !arena.practice.lostSince.IsZero() {
		arena.practice.linkLost += now.Sub(arena.practice.lostSince)
		arena.practice.lostSince = time.Time{}
	}
	if robots > 0 && stopped == robots {
		if err := arena.AbortMatch(); err != nil {
			log.Printf("Failed to end the practice run after an emergency stop: %v", err)
		}
	}
}

// Practice returns how driver practice stands, in the same shape as the "practice" message.
func (arena *Arena) Practice() *PracticeMessage {
	return arena.practiceMessage()
}

// tellPractice sends how practice stands to every page.
func (arena *Arena) tellPractice(message *PracticeMessage) {
	arena.PracticeNotifier.NotifyWithMessage(message)
	arena.PracticeNamelessNotifier.NotifyWithMessage(message.Nameless())
}

// Nameless returns the message without what says who drives, for somebody who has not signed in.
func (message *PracticeMessage) Nameless() *PracticeMessage {
	nameless := *message
	nameless.Driver, nameless.Drivers = "", []string{}
	if message.LastRun != nil {
		run := message.LastRun.Nameless()
		nameless.LastRun = &run
	}
	return &nameless
}

func (arena *Arena) generatePracticeMessage() any {
	return arena.practiceMessage()
}

func (arena *Arena) practiceMessage() *PracticeMessage {
	settings, loaded := arena.EventSettings, arena.PracticeLoaded()
	message := &PracticeMessage{
		Active: loaded, OnField: arena.CurrentMatch.LongName, RobotsHeld: !settings.DriverStationsInControl,
		Teams: arena.practiceTeams(), Stations: arena.activeStationIds(), Driver: settings.PracticeDriver,
		FreeMinutes: arena.practiceFreeMinutes(), MaxFreeMinutes: MaxPracticeFreeMinutes, WaitingFor: []string{},
		Marks: []float64{}, Score: map[string]float64{}, Robots: []PracticeRobotLink{},
	}
	message.Parts = arena.PracticeParts(message.FreeMinutes)
	part := arena.practicePart(settings.PracticePart, message.FreeMinutes)
	message.Part = part.Id
	message.RemainingSec, message.RunSec = part.Seconds, part.Seconds
	message.Drivers, message.LastRun = arena.practiceHistory()
	message.Drill = arena.drillState(part.Id)
	message.State = "busy"
	if !loaded {
		if arena.MatchState == PreMatch && arena.CurrentMatch.Type == model.Test {
			message.State = "idle"
		}
		return message
	}

	message.Score = arena.practiceScore()
	for _, stationId := range message.Stations {
		if station := arena.AllianceStations[stationId]; station.Team != nil {
			message.Robots = append(message.Robots, PracticeRobotLink{
				Station: stationId, Team: station.Team.Id,
				Stopped:   message.RobotsHeld && (station.EStop || station.AStop),
				Connected: message.RobotsHeld && arena.robotConnected(station),
			})
			if message.RobotsHeld && settings.NetworkSecurityEnabled && station.Team.WpaKey == "" &&
				!arena.robotConnected(station) && arena.MatchState == PreMatch {
				message.WaitingFor = append(message.WaitingFor, fmt.Sprintf(
					"team %d has no Wi-Fi key in Galaxia: enter it in the field app, on Radio", station.Team.Id))
			}
		}
	}
	first := arena.phaseStartSec(arena.firstPhase())
	last := arena.lastPhase()
	end := arena.phaseStartSec(last) + arena.phaseDuration(last)
	message.RemainingSec = arena.modeRemainingSec()
	switch arena.MatchState {
	case PreMatch:
		message.State = "ready"
	case Countdown:
		message.State = "countdown"
		message.StartedAt = utcTime(arena.countdown.goAt)
		message.StartsInSec = math.Max(0, math.Round(time.Until(arena.countdown.goAt).Seconds()*1000)/1000)
	case InMatch:
		message.State = "running"
		message.ElapsedSec = roundTenth(arena.MatchTimeSec() - first)
		message.RunSec = roundTenth(math.Max(0, end-arena.MatchTimeSec()))
		message.StartedAt = utcTime(arena.MatchStartTime.Add(time.Duration(first * float64(time.Second))))
		if phase := arena.CurrentPhase(); phase != nil {
			message.Phase = phase.Name
		}
		if run := arena.practice.record; run != nil {
			message.RunId, message.Marks = run.Id, append(message.Marks, run.Marks...)
		}
	case PostMatch:
		message.State, message.RunSec = "over", 0
	}
	message.RemainingSec = roundTenth(message.RemainingSec)
	if arena.MatchState == PreMatch || arena.MatchState == PostMatch {
		message.WaitingFor = append(message.WaitingFor, arena.getReadyConditions()...)
		if message.State == "ready" && len(message.WaitingFor) > 0 {
			message.State = "waiting"
		}
	}
	return message
}

func utcTime(moment time.Time) *time.Time {
	utc := moment.UTC().Round(time.Millisecond)
	return &utc
}

// practiceHistory returns the drivers there have been, the latest first, and the last run that has ended. They are read
// from the database again only after a run was stored, as the arena's loop asks for them four times a second.
func (arena *Arena) practiceHistory() ([]string, *model.PracticeRun) {
	sent := &arena.practiceSent
	if sent.read {
		return sent.drivers, sent.lastRun
	}
	runs, err := arena.PracticeRuns(0, 0)
	if err != nil {
		log.Printf("Failed to read the practice runs: %v", err)
	}
	sent.drivers, sent.lastRun, sent.read = []string{}, nil, true
	for i := range runs {
		if sent.lastRun == nil && !runs[i].Running {
			sent.lastRun = &runs[i]
		}
		if driver := runs[i].Driver; driver != "" && !slices.Contains(sent.drivers, driver) && len(sent.drivers) < 12 {
			sent.drivers = append(sent.drivers, driver)
		}
	}
	return sent.drivers, sent.lastRun
}
