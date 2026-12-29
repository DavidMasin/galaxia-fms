package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Which autonomous ran in a recording, and which code: for the page that compares one autonomous over the code versions
// (compare.go). The robot does not have to say either, so each answer says how sure it is. It is found once, some seconds
// after the robot's values came, and kept beside the film. What a person says about a run is kept there too, and wins.
//
// No name of a person goes into that file: of the FMS's journal only what says which code it was is kept.

const (
	autoFileName    = "auto.json"
	autoFileVersion = 1
	askAutosEvery   = 3 * time.Second
	askAutosNext    = 200 * time.Millisecond // Between two of many, as after an update.
	// A program says what it runs a little after autonomous began, and the time of a value is rounded.
	saysAutoWithin = 0.5
	// What the scheduler ran this long before autonomous did not begin with it.
	beforeAuto      = 0.1
	mostAutoValues  = valuesAtOnce
	mostNameLetters = 80
	journalPage     = 500
	mostJournal     = 10
	journalLasts    = 15 * time.Second
)

// How sure it is which autonomous ran.
const (
	surePerson = "person" // Somebody said it.
	sureSure   = "sure"   // The robot's library says what ran.
	sureLikely = "likely" // The program or its dashboard says something that is called so.
	sureGuess  = "guess"
)

// AutoRun is one autonomous in a recording.
type AutoRun struct {
	Robot   string  `json:"robot"`    // The FMS's recording of the robot that it is in.
	RobotAt float64 `json:"robot_at"` // When it began in that one, in seconds.
	At      float64 `json:"at"`       // And in this recording. Can be less than zero.
	Seconds float64 `json:"seconds"`
	Team    int     `json:"team"`
	Name    string  `json:"name"` // Empty when nothing says it.
	Sure    string  `json:"sure"`
	Why     string  `json:"why"`
	Worked  string  `json:"worked"` // What a person said: "yes", "no" or nothing.
	// The battery's voltage when it began, if the robot told it.
	Battery *float64 `json:"battery"`
	Code    autoCode `json:"code"`
	Named   string   `json:"named,omitempty"` // The name that a person gave it.
}

// autoCode is which code ran, as the program said. All of it may be empty.
type autoCode struct {
	Entry   string `json:"entry,omitempty"` // In the FMS's journal of the robot's code.
	Project string `json:"project,omitempty"`
	Version string `json:"version,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Changed bool   `json:"changed,omitempty"` // Built with changes that were not committed.
	Built   string `json:"built,omitempty"`
	// The program said whether there were such changes.
	ChangedTold bool `json:"changedTold,omitempty"`
}

// says whether the program told anything by which one code can be told from another.
func (code autoCode) known() bool { return code.Version != "" || code.Built != "" }

// clean says whether it is surely what the commit holds.
func (code autoCode) clean() bool { return code.Version != "" && code.ChangedTold && !code.Changed }

type autoFile struct {
	Version int       `json:"version"`
	Autos   []AutoRun `json:"autos"`
}

// journalEntry is what is used of an entry of the FMS's journal.
type journalEntry struct {
	Id         string    `json:"id"`
	At         time.Time `json:"at"`
	Project    string    `json:"project"`
	Version    string    `json:"version"`
	Branch     string    `json:"branch"`
	Changed    bool      `json:"changed"`
	Built      string    `json:"built"`
	Message    string    `json:"message"`
	Note       string    `json:"note"`
	Team       int       `json:"team"`
	Recordings []struct {
		Id     string `json:"id"`
		Result string `json:"result"`
	} `json:"recordings"`
}

func (entry *journalEntry) code() autoCode {
	return autoCode{Entry: entry.Id, Project: entry.Project, Version: entry.Version, Branch: entry.Branch,
		Changed: entry.Changed, Built: entry.Built, ChangedTold: entry.Changed}
}

// autoStore is what is known of the autonomous in all recordings. The recorder has one.
type autoStore struct {
	load  sync.Once
	mutex sync.Mutex
	known map[string][]AutoRun // By recording. Lists are replaced, never changed.

	// askJournal gets the FMS's journal of the robot's code, the newest first; nil without an FMS.
	askJournal func(ctx context.Context) ([]journalEntry, error)
	asking     sync.Mutex // Held while the journal is asked for.
	journal    []journalEntry
	journalAt  time.Time // When it was asked for last, with or without an answer.
	problem    string    // Why there is no journal.
	changing   sync.Mutex
}

// AutosOf gives the autonomous in a recording. known is false when it has not been looked into yet.
func (recorder *Recorder) AutosOf(id string) (autos []AutoRun, known bool) {
	recorder.loadAutos()
	recorder.autos.mutex.Lock()
	defer recorder.autos.mutex.Unlock()
	autos, known = recorder.autos.known[id]
	return slices.Clone(autos), known
}

// loadAutos reads what was found in earlier days, the first time that somebody wants to know.
func (recorder *Recorder) loadAutos() {
	recorder.autos.load.Do(func() {
		recorder.mutex.Lock()
		ids := []string{}
		for _, recording := range recorder.list {
			ids = append(ids, recording.Id)
		}
		recorder.mutex.Unlock()
		known := map[string][]AutoRun{}
		for _, id := range ids {
			data, err := os.ReadFile(filepath.Join(recorder.folder, id, autoFileName))
			var file autoFile
			// One that cannot be read is made again.
			if err == nil && json.Unmarshal(data, &file) == nil && file.Version == autoFileVersion {
				known[id] = file.Autos
			}
		}
		recorder.autos.mutex.Lock()
		recorder.autos.known = known
		recorder.autos.mutex.Unlock()
	})
}

func (recorder *Recorder) keepAutos(id string, autos []AutoRun) error {
	data, err := json.Marshal(autoFile{autoFileVersion, autos})
	if err != nil {
		return err
	}
	if err = recorder.keepBeside(id, autoFileName, data, func(*Recording) {}); err != nil {
		return err
	}
	recorder.autos.mutex.Lock()
	recorder.autos.known[id] = autos
	recorder.autos.mutex.Unlock()
	return nil
}

// collectAutos looks into one recording after another until the context ends, in a goroutine of its own like
// collectRobotValues.
func (follower *FmsFollower) collectAutos(ctx context.Context) {
	later := map[string]time.Time{}
	for {
		wait := askAutosEvery
		if found, err := follower.askAutos(ctx, later); err == nil && found {
			wait = askAutosNext
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// askAutos looks into the newest recording that has not been yet, and says whether there was one. Never during a match,
// as askRobotLog.
func (follower *FmsFollower) askAutos(ctx context.Context, later map[string]time.Time) (found bool, err error) {
	follower.mutex.Lock()
	ready := follower.match != nil && !follower.match.running()
	follower.mutex.Unlock()
	if !ready {
		return false, nil
	}
	recorder, now := follower.recorder, follower.now()
	recorder.loadAutos()
	recorder.mutex.Lock()
	type wanted struct {
		id    string
		ended time.Time
	}
	all := []wanted{}
	for _, recording := range slices.Backward(recorder.list) {
		// A clip is a part of another recording.
		if !recording.GoingOn && recording.RobotData && recording.Kind != KindClip {
			all = append(all, wanted{recording.Id, recording.ended()})
		}
	}
	recorder.mutex.Unlock()
	for _, one := range all {
		id := one.id
		if _, known := recorder.AutosOf(id); known || now.Before(later[id]) {
			continue
		}
		autos, err := follower.findAutos(ctx, id, one.ended)
		if err == nil {
			err = recorder.keepAutos(id, autos)
		}
		if err != nil {
			later[id] = now.Add(askLogsLater) // Others may be looked into meanwhile.
			return true, err
		}
		delete(later, id)
		return true, nil
	}
	return false, nil
}

func (recorder *Recorder) readRobotValues(id string) (values robotValues, err error) {
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
	if err != nil {
		return values, err
	}
	return values, json.Unmarshal(data, &values)
}

// aboutRobot is what is used of what the FMS tells about a recording of the robot.
type aboutRobot struct {
	Team    int     `json:"team"`
	Seconds float64 `json:"seconds"`
	Modes   []struct {
		Mode string  `json:"mode"`
		At   float64 `json:"at"`
	} `json:"modes"`
	Code *struct {
		Project string `json:"project"`
		Version string `json:"version"`
		Branch  string `json:"branch"`
		Changed bool   `json:"changed"`
		Built   string `json:"built"`
		// An FMS from before it had this does not tell it, and then it counts as not said.
		ChangedTold bool `json:"changedTold"`
	} `json:"code"`
}

func (follower *FmsFollower) findAutos(ctx context.Context, id string, ended time.Time) ([]AutoRun, error) {
	autos := []AutoRun{}
	values, err := follower.recorder.readRobotValues(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err != nil {
		log.Printf("Which autonomous ran in %q cannot be found: %v", id, err)
		return autos, nil // It will not be better the next time.
	}
	for _, robot := range values.Recordings {
		var about aboutRobot
		if json.Unmarshal(robot.About, &about) != nil {
			continue
		}
		var mine []AutoRun
		for i, change := range about.Modes {
			if change.Mode != "auto" {
				continue
			}
			ends := about.Seconds
			if i+1 < len(about.Modes) {
				ends = about.Modes[i+1].At
			}
			mine = append(mine, AutoRun{
				Robot: robot.Id, RobotAt: change.At, At: thousandth(robot.StartsAt + change.At),
				Seconds: thousandth(max(ends-change.At, 0)), Team: about.Team, Battery: batteryAt(robot.Series, change.At),
			})
		}
		if len(mine) == 0 {
			continue // Nothing to ask the FMS for.
		}
		texts, err := follower.askTexts(ctx, robot.Id)
		if err != nil && !isRefused(err) {
			return nil, err
		}
		code, err := follower.recorder.codeOf(ctx, robot.Id, about, ended)
		if err != nil {
			return nil, err
		}
		for i := range mine {
			mine[i].Name, mine[i].Sure, mine[i].Why = nameAuto(texts, mine[i].RobotAt, mine[i].Seconds)
			mine[i].Code = code
		}
		autos = append(autos, mine...)
	}
	return autos, nil
}

func thousandth(value float64) float64 { return math.Round(value*1000) / 1000 }

// batteryAt is the battery's highest voltage within half a second of a moment. The motors pull it down by some volts as
// soon as autonomous begins, and a single value there would tell more about the moment than about the battery.
func batteryAt(series []keptSeries, at float64) *float64 {
	for _, one := range series {
		if !isBattery(one.Name) || one.Kind != "number" {
			continue
		}
		highest, _ := heldAt(one.Times, one.Values, at-0.5).(float64)
		for i, time := range one.Times {
			if volts, ok := one.Values[i].(float64); ok && math.Abs(time-at) <= 0.5 {
				highest = max(highest, volts)
			}
		}
		if highest > 0 {
			highest = math.Round(highest*100) / 100
			return &highest
		}
	}
	return nil
}

// heldAt is the last value that was set until a moment, or nil.
func heldAt[T any](times []float64, values []T, at float64) any {
	var held any
	for i, time := range times {
		if time > at {
			break
		}
		held = values[i]
	}
	return held
}

// textSeries is a text that the robot told, over time.
type textSeries struct {
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Times  []float64 `json:"times"`
	Values []any     `json:"values"`
}

func (series *textSeries) at(moment float64) string {
	text, _ := heldAt(series.Times, series.Values, moment).(string)
	return strings.TrimSpace(text)
}

const opModeValue = "/DriverStation/OpMode"

var (
	// A text with one of these names says which autonomous it is. "AutoState" and its like do not.
	autoValue = regexp.MustCompile(`(?i)^((selected|chosen|current|active|running)[ _-]?)?auto(n|nomous)?s?[ _-]?` +
		`(name|command|routine|mode|program|choices?|chooser|selector|selected|selection)?$`)
	autoWord = regexp.MustCompile(`(?i:(^|[^a-z])auto(n|nomous)?s?([^a-z]|$))|Auto(n|nomous)?s?([A-Z]|$)`)
	// Command names that a scheduler's list shows, but that say nothing.
	notAuto = []string{"", "none", "null", "no auto", "instantcommand"}
)

// chooserPart splits the name of a value of a dashboard's chooser into the chooser and the value's place in it.
func chooserPart(name string) (chooser, part string) {
	slash := strings.LastIndex(name, "/")
	if slash <= 0 {
		return "", ""
	}
	switch part = name[slash+1:]; part {
	case "active", "selected", "options":
		return name[:slash], part
	}
	return "", ""
}

func lastPart(name string) string { return name[strings.LastIndex(name, "/")+1:] }

func isScheduler(name string) bool {
	folder, part := filepath.Split(filepath.ToSlash(name))
	return part == "Names" && strings.Contains(strings.ToLower(folder), "schedul")
}

// mayName says how early a value is looked at for the name of an autonomous; 0 is not at all.
func mayName(name string) int {
	chooser, part := chooserPart(name)
	switch {
	case name == opModeValue:
		return 1
	case part == "active" || part == "selected":
		if autoWord.MatchString(lastPart(chooser)) {
			return 3
		}
		return 5
	case part == "" && autoValue.MatchString(lastPart(name)):
		return 2
	case isScheduler(name):
		return 4
	}
	return 0
}

// askTexts gets the texts of a recording of the robot that may say which autonomous ran.
func (follower *FmsFollower) askTexts(ctx context.Context, robot string) ([]textSeries, error) {
	var known struct {
		Values []valueName `json:"values"`
	}
	err := follower.requestWith(ctx, follower.patient, http.MethodGet, robotPath(robot)+"/values", nil, &known)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, value := range known.Values {
		if value.Kind == "text" && mayName(value.Name) > 0 {
			names = append(names, value.Name)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	slices.SortStableFunc(names, func(a, b string) int { return mayName(a) - mayName(b) })
	query := url.Values{"name": names[:min(len(names), mostAutoValues)]}
	var answer struct {
		Series []textSeries `json:"series"`
	}
	path := robotPath(robot) + "/series?" + query.Encode()
	if err = follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(answer.Series, func(one textSeries) bool {
		return one.Kind != "text" || len(one.Times) != len(one.Values)
	}), nil
}

// nameAuto says which autonomous began at a moment, how sure that is, and why. Only what was said until then counts: a
// chooser that somebody changes afterwards says nothing about this run.
func nameAuto(texts []textSeries, began, seconds float64) (name, sure, why string) {
	said := began + min(saysAutoWithin, seconds/2) // Driving after it can have a name too.
	find := func(rank int) []*textSeries {
		var found []*textSeries
		for i := range texts {
			if mayName(texts[i].Name) == rank {
				found = append(found, &texts[i])
			}
		}
		return found
	}
	for _, text := range find(1) {
		// Its time is that of the robot's loop, as the mode's is.
		if name = text.at(said); name != "" {
			return cutName(name), sureSure, "The robot said that this op mode ran."
		}
	}
	for _, text := range find(2) {
		if name = text.at(said); name != "" {
			return cutName(name), sureLikely, fmt.Sprintf("The program said so in %s.", text.Name)
		}
	}
	// Until the start only: from then on the choice is for the next one.
	chosen := func(rank int) (name, chooser string, many bool) {
		choosers := map[string]map[string]string{}
		for _, text := range find(rank) {
			chooser, part := chooserPart(text.Name)
			if choice := text.at(began); choice != "" {
				if choosers[chooser] == nil {
					choosers[chooser] = map[string]string{}
				}
				choosers[chooser][part] = choice
			}
		}
		for one, parts := range choosers {
			// What the robot took, before what the dashboard asked for.
			choice := parts["active"]
			if choice == "" {
				choice = parts["selected"]
			}
			if many = len(choosers) > 1; !many || one < chooser || chooser == "" {
				name, chooser = choice, one
			}
		}
		return name, chooser, many
	}
	if name, chooser, many := chosen(3); name != "" {
		if many {
			return cutName(name), sureGuess, fmt.Sprintf("There are several choosers for it. This was chosen in %s.", lastPart(chooser))
		}
		return cutName(name), sureLikely, fmt.Sprintf("It was chosen on the dashboard, in %s. That it ran is not said.", lastPart(chooser))
	}
	for _, text := range find(4) {
		before := strings.Split(text.at(began-beforeAuto), "\n")
		var fresh []string
		for _, command := range strings.Split(text.at(said), "\n") {
			command = strings.TrimSpace(command)
			if !slices.Contains(before, command) && !slices.Contains(notAuto, strings.ToLower(command)) {
				fresh = append(fresh, command)
			}
		}
		if len(fresh) == 1 {
			return cutName(fresh[0]), sureGuess, "It is the command that began with autonomous."
		}
	}
	if name, chooser, many := chosen(5); name != "" && !many {
		return cutName(name), sureGuess, fmt.Sprintf("It was chosen in %s, the only chooser on the dashboard.", lastPart(chooser))
	}
	return "", "", "The robot did not say which autonomous it was."
}

func cutName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if letters := []rune(name); len(letters) > mostNameLetters {
		return string(letters[:mostNameLetters])
	}
	return name
}

// ---- Which code

// codeOf says which code ran in a recording of the robot. The recording itself says it best: it was written then. The
// journal knows the program's start, which tells two codes apart that say nothing about themselves.
func (recorder *Recorder) codeOf(ctx context.Context, robot string, about aboutRobot, ended time.Time) (autoCode, error) {
	code := autoCode{}
	if about.Code != nil {
		code = autoCode{Project: about.Code.Project, Version: about.Code.Version, Branch: about.Code.Branch,
			Changed: about.Code.Changed, Built: about.Code.Built, ChangedTold: about.Code.ChangedTold}
	}
	entries, _, err := recorder.codeJournal(ctx, func(entries []journalEntry, asked time.Time) bool {
		// One that was asked for after the recording and does not have it will not have it later either.
		return entryOf(entries, robot) != nil || asked.After(ended.Add(journalLasts))
	})
	if err != nil && !isRefused(err) {
		return code, err
	}
	entry := entryOf(entries, robot)
	switch {
	case entry == nil:
	case !code.known():
		code = entry.code()
	// The journal takes one commit that was built twice for one code, and tells when it was built first.
	case entry.Version == code.Version && entry.Changed == code.Changed && (entry.Built == code.Built || !code.Changed):
		code.Entry = entry.Id
	}
	return code, nil
}

func entryOf(entries []journalEntry, robot string) *journalEntry {
	for i := range entries {
		for _, recording := range entries[i].Recordings {
			if recording.Id == robot {
				return &entries[i]
			}
		}
	}
	return nil
}

// codeJournal gives the FMS's journal. It asks for it again when the one that is here, from when it was asked for, is not
// enough; a nil
// enough takes one that is some seconds old. When the FMS does not answer it gives the last one, and the error.
func (recorder *Recorder) codeJournal(ctx context.Context, enough func([]journalEntry, time.Time) bool) (entries []journalEntry,
	problem string, err error) {
	autos := &recorder.autos
	if autos.askJournal == nil {
		return nil, "", nil
	}
	autos.asking.Lock()
	defer autos.asking.Unlock()
	if enough == nil {
		enough = func(_ []journalEntry, asked time.Time) bool { return time.Since(asked) < journalLasts }
	}
	if enough(autos.journal, autos.journalAt) {
		return autos.journal, autos.problem, nil
	}
	entries, err = autos.askJournal(ctx)
	autos.journalAt = time.Now()
	switch {
	case err == nil:
		autos.journal, autos.problem = entries, ""
	case isRefused(err):
		autos.problem = "This FMS does not tell which code ran: it is older, or this program's API token may not ask."
	default:
		autos.problem = "The FMS does not answer. What it knows of the code may be missing here."
	}
	return autos.journal, autos.problem, err
}

func (follower *FmsFollower) askCodeJournal(ctx context.Context) ([]journalEntry, error) {
	entries, before := []journalEntry{}, ""
	for range mostJournal {
		var answer struct {
			Entries []journalEntry `json:"entries"`
			More    bool           `json:"more"`
		}
		query := url.Values{"limit": {strconv.Itoa(journalPage)}}
		if before != "" {
			query.Set("before", before)
		}
		path := "/api/v1/robot/code/journal?" + query.Encode()
		if err := follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer); err != nil {
			return nil, err
		}
		entries = append(entries, answer.Entries...)
		if !answer.More || len(answer.Entries) == 0 {
			break
		}
		before = answer.Entries[len(answer.Entries)-1].Id
	}
	return entries, nil
}
