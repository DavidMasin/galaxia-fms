package camera

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The page /recordings/compare: one autonomous, all its runs, and the code each ran with. "It worked an hour ago, what
// changed?" Which autonomous it was is found in autos.go; whether it worked is what a person said, and nothing else.
//
//	GET  /recordings/compare                 the page
//	GET  /recordings/compare.json            the runs of one autonomous: ?auto=<key>, or ?id=<recording>, and ?days=
//	GET  /recordings/compare/curves.json     one value over some runs: ?run=<run>&run=<run>&name=<value>
//	POST /recordings/compare/mark            {"run", "worked": "yes", "no" or "", "name"}
//	GET  /recordings/<id>/auto.json          what is known of the autonomous in one recording

const (
	// More curves than this over each other say nothing.
	mostCurves     = 20
	mostRunsShown  = 400
	curvePoints    = 300
	curveBefore    = 1.0 // Seconds before autonomous that a curve shows, and after it.
	curveAfter     = 1.0
	namesFromRuns  = 3
	mostCodesNamed = 12
	dayBegins      = 5 // As in the FMS's journal of the code: an evening goes on after midnight.
	runMark        = "@"
)

var (
	//go:embed compare.html
	comparePage []byte
	//go:embed compare.js
	compareScript []byte
)

// comparedRun is one run on the page.
type comparedRun struct {
	Id        string    `json:"id"` // The same in every recording that has it.
	Recording string    `json:"recording"`
	Started   time.Time `json:"started"` // When autonomous began, by this computer's clock.
	Evening   string    `json:"evening"`
	Films     int       `json:"films"`
	Kept      bool      `json:"kept"`
	AutoRun
	// WorkedBy says where the mark comes from: "here", or "robot page", where it is about the whole recording.
	WorkedBy string `json:"worked_by"`

	kind  string
	whole bool // The recording has all of it.
}

// comparedCode is one code with its runs: a row on the page.
type comparedCode struct {
	Key string `json:"key"`
	// Known is false when nobody can say which code it was. Such rows are never the same code as another one.
	Known   bool   `json:"known"`
	Words   string `json:"words"`
	Project string `json:"project"`
	Version string `json:"version"`
	Branch  string `json:"branch"`
	Changed bool   `json:"changed"`
	Built   string `json:"built"`
	// Whether the program said if it had changes that were not committed.
	ChangedTold bool          `json:"changedTold"`
	Message     string        `json:"message"` // From the FMS's journal, only while it answers.
	Note        string        `json:"note"`
	Runs        []comparedRun `json:"runs"` // Oldest first.
}

type namedAuto struct {
	Key  string    `json:"key"`
	Team int       `json:"team"`
	Name string    `json:"name"` // Empty: those of which nobody knows which they were.
	Runs int       `json:"runs"`
	Last time.Time `json:"last"`
}

// comparedBreak is the last run that worked and the first after it that did not.
type comparedBreak struct {
	Good string `json:"good"`
	Bad  string `json:"bad"`
	// Unmarked are the runs between the two of which nobody said whether they worked.
	Unmarked   []string      `json:"unmarked"`
	WorksAgain bool          `json:"works_again"` // A run after the two worked.
	Same       string        `json:"same"`        // "yes", "no" or "unknown": whether both ran the same code.
	Words      []string      `json:"words"`
	Codes      []betweenCode `json:"codes"` // What the journal knows of the codes after the good one, up to the bad one's.
}

type betweenCode struct {
	At      time.Time `json:"at"`
	Words   string    `json:"words"`
	Message string    `json:"message"`
	Note    string    `json:"note"`
}

type autoComparison struct {
	Autos   []namedAuto    `json:"autos"` // The one that ran last comes first.
	Auto    string         `json:"auto"`
	Codes   []comparedCode `json:"codes"` // The one with the newest run first.
	Break   *comparedBreak `json:"break"`
	Reading int            `json:"reading"` // So many recordings have not been looked into yet.
	Without int            `json:"without"` // And so many have no robot data, so nothing can be known.
	Older   int            `json:"older"`   // Runs of this one from before the days that were asked for.
	Problem string         `json:"problem"`
}

// serveCompare answers what belongs to the page, and says whether this was that. ServeHTTP has checked who may change.
func (recorder *Recorder) serveCompare(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method == http.MethodPost {
		if path != "compare/mark" {
			return false
		}
		recorder.markRun(w, r)
		return true
	}
	switch path {
	case "compare":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(comparePage)
	case "compare.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(compareScript)
	case "compare.json":
		answerJson(w, http.StatusOK, recorder.compare(r.Context(), r.URL.Query()))
	case "compare/curves.json":
		query := r.URL.Query()
		answerJson(w, http.StatusOK, recorder.curves(r.Context(), query["run"], query.Get("name")))
	default:
		id, file, _ := strings.Cut(path, "/")
		if file != autoFileName {
			return false
		}
		autos, known := recorder.AutosOf(id)
		if !known {
			answerJson(w, http.StatusNotFound, map[string]string{"error": "this recording has not been looked into yet"})
			return true
		}
		answerJson(w, http.StatusOK, autoFile{autoFileVersion, autos})
	}
	return true
}

func eveningOf(at time.Time) string {
	return at.Local().Add(-dayBegins * time.Hour).Format("2006-01-02")
}

func runId(auto *AutoRun) string {
	return auto.Robot + runMark + strconv.FormatInt(int64(math.Round(auto.RobotAt*1000)), 10)
}

func autoKey(team int, name string) string { return strconv.Itoa(team) + ":" + name }

// allRuns gives each autonomous once, the oldest first, whatever recordings it is in: what is filmed by hand and a film
// that goes on in another one have the same robot in both.
func (recorder *Recorder) allRuns() (runs []comparedRun, reading, without int) {
	recorder.loadAutos()
	recorder.mutex.Lock()
	recorder.autos.mutex.Lock()
	found := map[string]int{}
	for _, recording := range recorder.list {
		if recording.GoingOn || recording.Kind == KindClip {
			continue
		}
		autos, known := recorder.autos.known[recording.Id]
		if !known {
			if recorder.autos.askJournal != nil && (recording.RobotData || !recording.Asked) {
				reading++
			} else {
				without++
			}
			continue
		}
		films := 0
		for _, camera := range recording.Cameras {
			if camera.File != "" {
				films++
			}
		}
		for i := range autos {
			auto := autos[i]
			started := recording.Started.Add(time.Duration(auto.At * float64(time.Second)))
			run := comparedRun{
				Id: runId(&auto), Recording: recording.Id, Started: started, Evening: eveningOf(started), Films: films,
				Kept: recording.Kept, AutoRun: auto, kind: recording.Kind,
				whole: auto.At >= 0 && auto.At+auto.Seconds <= recording.Seconds+1,
			}
			if run.Worked != "" {
				run.WorkedBy = "here"
			}
			at, there := found[run.Id]
			if !there {
				found[run.Id] = len(runs)
				runs = append(runs, run)
			} else if run.betterThan(&runs[at]) {
				runs[at] = run
			}
		}
	}
	recorder.autos.mutex.Unlock()
	recorder.mutex.Unlock()
	slices.SortStableFunc(runs, func(a, b comparedRun) int { return a.Started.Compare(b.Started) })
	return runs, reading, without
}

// betterThan says which of two recordings of the same autonomous is shown.
func (run *comparedRun) betterThan(other *comparedRun) bool {
	if run.whole != other.whole {
		return run.whole
	}
	if (run.Films > 0) != (other.Films > 0) {
		return run.Films > 0
	}
	return other.kind == KindHand && run.kind != KindHand
}

// codeKey is the same for two runs only if they surely had the same code. Changes that were not committed can be any,
// so those are the same only while the same build stayed on the robot. A program that does not say whether it had some is
// told apart by its build as well, and without one goes by its commit, which is not sure.
func codeKey(run *comparedRun) (key string, known bool) {
	code := &run.Code
	switch {
	case code.clean():
		return "commit " + code.Project + " " + code.Version, true
	case code.Built != "" && code.Entry != "":
		return "build " + code.Project + " " + code.Version + " " + code.Built + " " + code.Entry, true
	case code.Version != "" && !code.Changed:
		return "perhaps " + code.Project + " " + code.Version + " " + code.Built, false
	case code.Entry != "":
		return "start " + code.Entry, false
	}
	return "run " + run.Id, false
}

func shortCommit(version string) string {
	if len(version) > 9 {
		return version[:9]
	}
	return version
}

// builtAt is when a program was built, as people here read a time. A program may say it in words of its own.
func builtAt(built string) string {
	if at, err := time.Parse(time.RFC3339, built); err == nil {
		return at.Local().Format("2 Jan 15:04")
	}
	return built
}

// words names a code as people do.
func (code *autoCode) words() string {
	name := ""
	switch {
	case code.Version != "":
		name = shortCommit(code.Version)
		if code.Branch != "" {
			name += " on " + code.Branch
		}
		if code.Changed {
			name += ", with changes that were not committed"
		}
	case code.Built != "":
		name = "Built " + builtAt(code.Built)
	default:
		return "Not known which code"
	}
	if code.Version != "" && !code.clean() && code.Built != "" {
		name += ", built " + builtAt(code.Built)
	}
	return name
}

func (recorder *Recorder) compare(ctx context.Context, query url.Values) autoComparison {
	runs, reading, without := recorder.allRuns()
	result := autoComparison{Autos: []namedAuto{}, Codes: []comparedCode{}, Reading: reading, Without: without}
	entries, problem, _ := recorder.codeJournal(ctx, nil)
	result.Problem = problem

	entryById, entryByRobot, results := map[string]*journalEntry{}, map[string]*journalEntry{}, map[string]string{}
	for i := range entries {
		entry := &entries[i]
		entryById[entry.Id] = entry
		for _, recording := range entry.Recordings {
			entryByRobot[recording.Id], results[recording.Id] = entry, recording.Result
		}
	}
	autos := map[string]*namedAuto{}
	for i := range runs {
		run := &runs[i]
		if run.Worked == "" {
			run.Worked = map[string]string{"good": "yes", "bad": "no"}[results[run.Robot]]
			if run.Worked != "" {
				run.WorkedBy = "robot page"
			}
		}
		if entry := entryByRobot[run.Robot]; entry != nil && run.Code == (autoCode{}) {
			run.Code = entry.code()
		}
		key := autoKey(run.Team, run.Name)
		if autos[key] == nil {
			autos[key] = &namedAuto{Key: key, Team: run.Team, Name: run.Name}
		}
		autos[key].Runs++
		autos[key].Last = run.Started
	}
	for _, auto := range autos {
		result.Autos = append(result.Autos, *auto)
	}
	slices.SortFunc(result.Autos, func(a, b namedAuto) int {
		// Those without a name last: there is little to compare.
		if (a.Name == "") != (b.Name == "") {
			return cmp.Compare(b.Name, a.Name)
		}
		return b.Last.Compare(a.Last)
	})
	result.Auto = chosenAuto(&result, runs, query)

	var from time.Time
	if days, err := strconv.Atoi(query.Get("days")); err == nil && days > 0 && days < 10000 {
		now := recorder.now().Local().Add(-dayBegins * time.Hour)
		from = time.Date(now.Year(), now.Month(), now.Day()-days+1, dayBegins, 0, 0, 0, time.Local)
	}
	runs = slices.DeleteFunc(runs, func(run comparedRun) bool { return autoKey(run.Team, run.Name) != result.Auto })
	all := len(runs)
	runs = slices.DeleteFunc(runs, func(run comparedRun) bool { return run.Started.Before(from) })
	runs = runs[max(len(runs)-mostRunsShown, 0):]
	result.Older = all - len(runs)

	rows := map[string]*comparedCode{}
	order := []*comparedCode{}
	for i := range runs {
		run := &runs[i]
		key, known := codeKey(run)
		row := rows[key]
		if row == nil {
			row = &comparedCode{Key: key, Known: known, Words: run.Code.words(), Project: run.Code.Project,
				Version: run.Code.Version, Branch: run.Code.Branch, Changed: run.Code.Changed, Built: run.Code.Built,
				ChangedTold: run.Code.ChangedTold}
			rows[key] = row
			order = append(order, row)
		}
		if entry := entryById[run.Code.Entry]; entry != nil {
			row.Message, row.Note = cmp.Or(entry.Message, row.Message), cmp.Or(entry.Note, row.Note)
		}
		row.Runs = append(row.Runs, *run)
	}
	slices.SortStableFunc(order, func(a, b *comparedCode) int {
		return b.Runs[len(b.Runs)-1].Started.Compare(a.Runs[len(a.Runs)-1].Started)
	})
	for _, row := range order {
		result.Codes = append(result.Codes, *row)
	}
	result.Break = findBreak(runs, entries)
	return result
}

// chosenAuto is the autonomous that was asked for, or the one that ran last.
func chosenAuto(result *autoComparison, runs []comparedRun, query url.Values) string {
	if query.Has("auto") {
		return query.Get("auto")
	}
	if id := query.Get("id"); id != "" {
		for _, run := range runs {
			if run.Recording == id || run.Id == id {
				return autoKey(run.Team, run.Name)
			}
		}
	}
	if len(result.Autos) == 0 {
		return ""
	}
	return result.Autos[0].Key
}

// findBreak finds the last run that worked and the first after it that did not, by what people said of them. Runs of
// which nobody said anything are left out, and named.
func findBreak(runs []comparedRun, entries []journalEntry) *comparedBreak {
	good, bad, last := -1, -1, -1
	for i := range runs {
		if runs[i].Worked == "" {
			continue
		}
		if last >= 0 && runs[last].Worked == "yes" && runs[i].Worked == "no" {
			good, bad = last, i
		}
		last = i
	}
	if good < 0 {
		return nil
	}
	before, after := &runs[good], &runs[bad]
	found := &comparedBreak{Good: before.Id, Bad: after.Id, Unmarked: []string{}, WorksAgain: runs[last].Worked == "yes",
		Codes: []betweenCode{}}
	for _, run := range runs[good+1 : bad] {
		found.Unmarked = append(found.Unmarked, run.Id)
	}
	found.Same, found.Words = codeDifference(&before.Code, &after.Code, before, after)
	if found.Same == "yes" {
		return found
	}
	// The journal's newest is first, and an entry begins with the first start of its code. The bad run's own is among them.
	begins, ends := -1, -1
	for i := range entries {
		if entries[i].Id == after.Code.Entry {
			begins = i
		}
		if entries[i].Id == before.Code.Entry {
			ends = i
		}
	}
	if begins < 0 || ends < begins {
		return found
	}
	for _, entry := range slices.Backward(entries[begins:ends]) {
		if entry.Team != after.Team || len(found.Codes) == mostCodesNamed {
			continue
		}
		code := entry.code()
		found.Codes = append(found.Codes, betweenCode{entry.At, code.words(), entry.Message, entry.Note})
	}
	return found
}

// codeDifference says in plain words how the code of the second run differs from that of the first.
func codeDifference(a, b *autoCode, before, after *comparedRun) (same string, words []string) {
	first, sure := codeKey(before)
	second, _ := codeKey(after)
	switch {
	case !a.known() || !b.known():
		same = "unknown"
		words = append(words, "Nobody can say whether the code changed: the program did not say which one it is.")
		if a.Entry != "" && b.Entry != "" && a.Entry == b.Entry {
			words = append(words, "The robot's program did not start again between the two, as far as the FMS saw.")
		}
	case first == second && sure:
		same = "yes"
		if !a.clean() {
			words = append(words, "Both ran the same build: "+a.words()+".")
		} else {
			words = append(words, "Both ran the same code: "+a.words()+".")
		}
		words = append(words, "So look at something else first: the battery, the robot, or how it was placed.")
	case a.Version != "" && a.Version == b.Version && a.Project == b.Project:
		same = "no"
		switch {
		case !a.ChangedTold || !b.ChangedTold:
			same = "unknown"
			words = append(words, "Both are commit "+shortCommit(a.Version)+", as far as the program tells. It does not say whether "+
				"there were changes that were not committed.")
			if a.Built != "" && b.Built != "" && a.Built != b.Built {
				words = append(words, "They are two builds: "+builtAt(a.Built)+" and "+builtAt(b.Built)+".")
			}
		case a.Changed && b.Changed:
			same = "unknown"
			words = append(words, "Both were built from commit "+shortCommit(a.Version)+" with changes that were not committed. "+
				"Which changes, nobody can say.")
		case b.Changed:
			words = append(words, "The same commit, "+shortCommit(a.Version)+", but the second one was built with changes that were "+
				"not committed.")
		default:
			words = append(words, "The same commit, "+shortCommit(a.Version)+", but the first one was built with changes that were "+
				"not committed. They are not in the second.")
		}
	default:
		same = "no"
		words = append(words, "It worked with "+a.words()+". It did not with "+b.words()+".")
	}
	if before.Battery != nil && after.Battery != nil {
		words = append(words, fmt.Sprintf("The battery had %.1f V at the start, and %.1f V the second time.",
			*before.Battery, *after.Battery))
	}
	return same, words
}

// ---- What a person says

func (recorder *Recorder) markRun(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Run    string  `json:"run"`
		Worked *string `json:"worked"`
		Name   *string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return
	}
	if request.Worked != nil && !slices.Contains([]string{"yes", "no", ""}, *request.Worked) {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": `worked is "yes", "no" or empty`})
		return
	}
	err := recorder.changeRun(request.Run, func(auto *AutoRun) {
		if request.Worked != nil {
			auto.Worked = *request.Worked
		}
		if request.Name != nil {
			if name := cutName(*request.Name); name != "" {
				auto.Name, auto.Named, auto.Sure, auto.Why = name, name, surePerson, "Somebody gave it this name."
			}
		}
	})
	switch {
	case errors.Is(err, os.ErrNotExist):
		answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such run"})
	case err != nil:
		log.Printf("What was said about a run could not be saved: %v", err)
		answerJson(w, http.StatusConflict, map[string]string{"error": "it could not be saved: " + plainDisk(err)})
	default:
		answerJson(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// changeRun changes a run in every recording that has it: one of them may be deleted later.
func (recorder *Recorder) changeRun(id string, change func(*AutoRun)) error {
	recorder.autos.changing.Lock()
	defer recorder.autos.changing.Unlock()
	recorder.loadAutos()
	recorder.mutex.Lock()
	recordings := []string{}
	for _, recording := range recorder.list {
		recordings = append(recordings, recording.Id)
	}
	recorder.mutex.Unlock()
	found := false
	for _, recording := range recordings {
		autos, _ := recorder.AutosOf(recording)
		at := slices.IndexFunc(autos, func(auto AutoRun) bool { return runId(&auto) == id })
		if at < 0 {
			continue
		}
		found = true
		change(&autos[at])
		if err := recorder.keepAutos(recording, autos); err != nil {
			return err
		}
	}
	if !found {
		return os.ErrNotExist
	}
	return nil
}

// ---- One value over many runs

type runCurve struct {
	Run    string    `json:"run"`
	Times  []float64 `json:"times"` // In seconds since autonomous began.
	Values []any     `json:"values"`
	Until  float64   `json:"until"` // The last value holds until then.
}

type runCurves struct {
	Name    string      `json:"name"`
	Kind    string      `json:"kind"`
	Names   []valueName `json:"names"` // What else can be shown.
	Curves  []runCurve  `json:"curves"`
	Missing int         `json:"missing"` // Runs that do not have this value.
	Problem string      `json:"problem"`
}

func (recorder *Recorder) curves(ctx context.Context, wanted []string, name string) runCurves {
	result := runCurves{Name: name, Names: []valueName{}, Curves: []runCurve{}}
	runs, _, _ := recorder.allRuns()
	runs = slices.DeleteFunc(runs, func(run comparedRun) bool { return !slices.Contains(wanted, run.Id) })
	runs = runs[max(len(runs)-mostCurves, 0):]
	robots := make([]*keptRobot, len(runs))
	kept := map[string]int{} // In how many runs a number is there without asking the FMS, and changes.
	names := map[string]string{}
	for i, run := range slices.Backward(runs) {
		values, err := recorder.readRobotValues(run.Recording)
		if err != nil {
			continue
		}
		at := slices.IndexFunc(values.Recordings, func(robot keptRobot) bool { return robot.Id == run.Robot })
		if at < 0 {
			continue
		}
		robots[i] = &values.Recordings[at]
		if len(runs)-i <= namesFromRuns {
			for _, one := range robots[i].Names {
				names[one.Name] = one.Kind
			}
		}
		for _, series := range robots[i].Series {
			if series.Kind == "number" && len(series.Values) > 1 && !strings.HasPrefix(series.Name, fieldValues) {
				kept[series.Name]++
			}
		}
	}
	for one, kind := range names {
		result.Names = append(result.Names, valueName{one, kind})
	}
	slices.SortFunc(result.Names, func(a, b valueName) int { return cmp.Compare(a.Name, b.Name) })
	if result.Name == "" {
		result.Name = usualValue(kept)
	}
	if result.Name == "" {
		return result
	}
	for i, run := range runs {
		var series *keptSeries
		if robots[i] != nil {
			if at := slices.IndexFunc(robots[i].Series, func(one keptSeries) bool { return one.Name == result.Name }); at >= 0 {
				series = &robots[i].Series[at]
			} else if result.Problem == "" && slices.ContainsFunc(robots[i].Names, func(one valueName) bool { return one.Name == result.Name }) {
				one, err := recorder.value(ctx, run.Recording, run.Robot, result.Name)
				if ctx.Err() != nil {
					return result // The page has gone on to another one.
				}
				if err == nil {
					series = &one
				} else if !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "does not have this recording") {
					result.Problem = err.Error() + "." // The others would wait for it as long.
				}
			}
		}
		curve := runCurve{Run: run.Id}
		if series != nil {
			result.Kind = series.Kind
			curve.cut(series, run.RobotAt, run.Seconds)
		}
		if len(curve.Times) == 0 {
			result.Missing++
			continue
		}
		result.Curves = append(result.Curves, curve)
	}
	return result
}

// usualValue is what the page shows before somebody chose: what most runs have, and rather not the battery.
func usualValue(kept map[string]int) string {
	best := ""
	for name, count := range kept {
		switch other := kept[best]; {
		case best == "":
		case isBattery(name) != isBattery(best):
			if isBattery(name) {
				continue
			}
		case count < other || count == other && name > best:
			continue
		}
		best = name
	}
	return best
}

// cut takes the time around autonomous out of a value, in seconds since it began, with few enough points to draw many.
func (curve *runCurve) cut(series *keptSeries, began, seconds float64) {
	from, until := began-curveBefore, began+seconds+curveAfter
	curve.Until = thousandth(seconds + curveAfter)
	add := func(at float64, value any) {
		curve.Times, curve.Values = append(curve.Times, thousandth(at-began)), append(curve.Values, value)
	}
	if held := heldAt(series.Times, series.Values, from); held != nil {
		add(from, held)
	}
	first, _ := slices.BinarySearchFunc(series.Times, from, func(time, from float64) int {
		if time > from {
			return 1
		}
		return -1
	})
	last := first
	for last < len(series.Times) && series.Times[last] <= until {
		last++
	}
	times, values := series.Times[first:last], series.Values[first:last]
	if len(times) <= curvePoints || series.Kind != "number" {
		for i := range times {
			add(times[i], values[i])
		}
		return
	}
	// Of each stretch its lowest and its highest, in their order: a short jump must not get lost.
	stretches := curvePoints / 2
	for stretch := range stretches {
		start, end := stretch*len(times)/stretches, (stretch+1)*len(times)/stretches
		low, high := -1, -1
		for i := start; i < end; i++ {
			number, ok := values[i].(float64)
			if !ok {
				continue
			}
			if low < 0 || number < values[low].(float64) {
				low = i
			}
			if high < 0 || number > values[high].(float64) {
				high = i
			}
		}
		if low < 0 {
			continue
		}
		add(times[min(low, high)], values[min(low, high)])
		if low != high {
			add(times[max(low, high)], values[max(low, high)])
		}
	}
}
