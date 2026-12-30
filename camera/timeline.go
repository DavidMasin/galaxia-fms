package camera

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/codejournal"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The recordings of an evening on one clock, to go from one to the next without a list:
//
//	/recordings/timeline.json                     an evening, by ?day= or ?id=, or the newest one
//	/recordings/timeline.json?after=<id>&by=...   the next recording that is worth it, and ?before= the other way
//	/recordings/timeline.js                       the strip that the pages with films show, see there
//	POST /recordings/place                        where somebody is, to come back to
//
// What is on the strip besides the films (the code, the autonomous, brownouts, alerts, marks) is in files beside them that
// can be large. They are looked through once, in the background and only when somebody looks at a strip, and what was
// found is kept in one small file.

//go:embed timeline.js
var timelineScript []byte

const (
	factsFile = "timeline-facts.json"
	placeFile = "timeline-place.json"
	// What was found by an earlier version is looked for again.
	factsVersion = 1
	// So long the FMS is left alone after it did not answer, and the journal of the code is not asked for again.
	askFactsAgain = time.Minute
	// Between two questions to the FMS, as each makes it read a recording from its disk.
	factsPause  = 100 * time.Millisecond
	readAtOnce  = 25
	mostTicks   = 60
	mostWorries = 5
	// Below this a robot is close to a brownout, where the FMS does not say its own number.
	lowVolts = 7.0
)

// Tick is a moment of a recording that is worth seeing on the strip.
type Tick struct {
	At   float64 `json:"at"`   // Seconds since the recording's start.
	Kind string  `json:"kind"` // marked, alert, error, or as the recording's own mark says.
	Text string  `json:"text"`
}

// robotPart is one of the robot's recordings inside a film.
type robotPart struct {
	Id      string  `json:"id"`
	At      float64 `json:"at"`
	Seconds float64 `json:"seconds"`
}

// facts are what was found in the files beside a film.
type facts struct {
	Version int                `json:"version"`
	Log     bool               `json:"log"`   // The robots' match logs were there, and
	Data    bool               `json:"data"`  // so were the robot's values.
	Asked   bool               `json:"asked"` // The FMS has said what is not in the files.
	Parts   []robotPart        `json:"parts,omitempty"`
	AutoAt  map[string]float64 `json:"auto_at,omitempty"` // When the autonomous began, in the robot's own recordings.
	Autos   []string           `json:"autos,omitempty"`
	Codes   []robotdata.Code   `json:"codes,omitempty"` // One after the other; more than one if other code started meanwhile.
	Low     *float64           `json:"low,omitempty"`
	Worries []string           `json:"worries,omitempty"`
	Ticks   []Tick             `json:"ticks,omitempty"`
}

func (facts *facts) worry(text string) {
	if text != "" && !slices.Contains(facts.Worries, text) && len(facts.Worries) < mostWorries {
		facts.Worries = append(facts.Worries, text)
	}
}

func (facts *facts) tick(at float64, kind, text string) {
	if len(facts.Ticks) < mostTicks {
		facts.Ticks = append(facts.Ticks, Tick{math.Round(at*100) / 100, kind, cutText(text)})
	}
}

// Place is where somebody was.
type Place struct {
	Id    string    `json:"id"`
	At    float64   `json:"at"`
	Saved time.Time `json:"saved"`
}

// timeline belongs to a Recorder. Its mutex is never held while waiting for the recorder's or the disk.
type timeline struct {
	fms *FmsFollower // Nil without one.
	// autosOf gives the names of the autonomous that ran in a recording, from whoever knows better than what is asked for
	// here; known is false where that has not been looked into. Set before anything is asked. Nil without one.
	autosOf func(id string) (names []string, known bool)

	mutex     sync.Mutex
	loaded    bool
	facts     map[string]facts // By the recording's id.
	changed   bool
	place     *Place
	day       string // The evening that somebody looks at.
	working   bool
	fmsAgain  time.Time // Not to be asked before.
	journal   []codeEntry
	journalOf string // The day it is of.
	journalAt time.Time
}

// codeEntry is what is used of an entry of the FMS's journal of the robot's code.
type codeEntry struct {
	At time.Time `json:"at"`
	robotdata.Code
	Message string `json:"message"`
	Note    string `json:"note"`
}

// TimelineBlock is one recording of an evening.
type TimelineBlock struct {
	Id      string      `json:"id"`
	Kind    string      `json:"kind"`
	Name    string      `json:"name"`
	Started time.Time   `json:"started"`
	Seconds float64     `json:"seconds"`
	GoingOn bool        `json:"going_on"`
	Kept    bool        `json:"kept"`
	Films   int         `json:"films"`   // How many cameras filmed it, and
	Cameras []string    `json:"cameras"` // which.
	Parts   []robotPart `json:"parts"`
	// Gap is how long after the one before it ended this one began, in seconds; nil for the first of an evening and for clips.
	Gap      *float64 `json:"gap,omitempty"`
	GapWords string   `json:"gap_words,omitempty"`
	Autos    []string `json:"autos"`
	Code     string   `json:"code"`
	NewCode  bool     `json:"new_code"` // Other code than in the one before it.
	Trouble  []string `json:"trouble"`
	Low      *float64 `json:"battery_low,omitempty"`
	Ticks    []Tick   `json:"ticks"`
}

type timelineDay struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// timelineCode is a change of the robot's code.
type timelineCode struct {
	Before  string    `json:"before"` // The first recording with it.
	At      time.Time `json:"at"`     // By this computer's clock.
	Code    string    `json:"code"`
	Message string    `json:"message"`
	Note    string    `json:"note"`
}

// Timeline is one evening.
type Timeline struct {
	Day        string          `json:"day"`
	Days       []timelineDay   `json:"days"` // Every evening with recordings, the newest first.
	From       time.Time       `json:"from"`
	To         time.Time       `json:"to"`
	Reading    int             `json:"reading"` // So many recordings have not been looked through yet.
	Recordings []TimelineBlock `json:"recordings"`
	Codes      []timelineCode  `json:"codes"`
	Place      *Place          `json:"place,omitempty"`
}

// timelineStep is the answer to what comes next.
type timelineStep struct {
	Recording   *TimelineBlock `json:"recording"`
	Words       string         `json:"words"`
	SameEvening bool           `json:"same_evening"`
	Reading     int            `json:"reading"`
}

// serveTimeline answers what is asked about the timeline, and says whether this was it. Only ServeHTTP calls it, which has
// checked who asks.
func (recorder *Recorder) serveTimeline(w http.ResponseWriter, r *http.Request, path string) bool {
	switch {
	case r.Method == http.MethodPost && path == "place":
		var place Place
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&place); err != nil {
			answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
			return true
		}
		if err := recorder.keepPlace(place); err != nil {
			answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such recording"})
			return true
		}
		answerJson(w, http.StatusOK, map[string]bool{"ok": true})
	case r.Method == http.MethodPost:
		return false
	case path == "timeline.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(timelineScript)
	case path == "timeline.json":
		query := r.URL.Query()
		var answer any
		var err error
		if after, before := query.Get("after"), query.Get("before"); after != "" {
			answer, err = recorder.step(after, 1, query.Get("by"))
		} else if before != "" {
			answer, err = recorder.step(before, -1, query.Get("by"))
		} else {
			answer, err = recorder.Timeline(query.Get("day"), query.Get("id"))
		}
		if errors.Is(err, os.ErrNotExist) {
			answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such recording"})
		} else if err != nil {
			answerJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			answerJson(w, http.StatusOK, answer)
		}
	default:
		return false
	}
	return true
}

// byTime copies what there is, the oldest first. Clips begin when what they show did.
func (recorder *Recorder) byTime() []Recording {
	recorder.mutex.Lock()
	now := recorder.now()
	list := make([]Recording, 0, len(recorder.list))
	for _, recording := range recorder.list {
		copied := *recording // Without what is not used here, as this is asked for often.
		copied.Marks = slices.Clone(recording.Marks)
		copied.Cameras = make([]*RecordedCamera, 0, len(recording.Cameras))
		for _, camera := range recording.Cameras {
			if camera.File != "" {
				one := *camera
				copied.Cameras = append(copied.Cameras, &one)
			}
		}
		if copied.GoingOn && copied.Seconds == 0 {
			copied.Seconds = now.Sub(copied.Started).Seconds()
		}
		list = append(list, copied)
	}
	recorder.mutex.Unlock()
	slices.SortStableFunc(list, func(a, b Recording) int { return a.Started.Compare(b.Started) })
	return list
}

// Timeline gives an evening: that of a day, that which a recording is in, or the newest one.
func (recorder *Recorder) Timeline(day, id string) (Timeline, error) {
	list := recorder.byTime()
	result := Timeline{Day: day, Days: []timelineDay{}, Recordings: []TimelineBlock{}, Codes: []timelineCode{}}
	if id != "" {
		index := slices.IndexFunc(list, func(one Recording) bool { return one.Id == id })
		if index < 0 {
			return result, os.ErrNotExist
		}
		result.Day = codejournal.DayOf(list[index].Started)
	}
	if result.Day == "" {
		result.Day = codejournal.DayOf(recorder.now())
		if len(list) > 0 {
			result.Day = codejournal.DayOf(list[len(list)-1].Started)
		}
	}
	var err error
	if result.From, result.To, err = codejournal.Window(result.Day, recorder.now()); err != nil {
		return result, err
	}
	result.Day = codejournal.DayOf(result.From) // "today" is one too.
	for _, one := range slices.Backward(list) {
		of := codejournal.DayOf(one.Started)
		if last := len(result.Days) - 1; last < 0 || result.Days[last].Day != of {
			result.Days = append(result.Days, timelineDay{Day: of})
		}
		result.Days[len(result.Days)-1].Count++
	}

	line := &recorder.timeline
	recorder.lookThrough(list, result.Day)
	line.mutex.Lock()
	defer line.mutex.Unlock()
	result.Reading = line.unread(list)
	if line.place != nil && slices.ContainsFunc(list, func(one Recording) bool { return one.Id == line.place.Id }) {
		place := *line.place
		result.Place = &place
	}
	result.Recordings = line.blocks(list, func(one Recording) bool { return codejournal.DayOf(one.Started) == result.Day })
	for _, block := range result.Recordings {
		if block.NewCode {
			result.Codes = append(result.Codes, line.codeOf(block, line.facts[block.Id].Codes))
		}
	}
	return result, nil
}

// codeOf tells about new code as the FMS's journal does, if it has answered.
func (line *timeline) codeOf(block TimelineBlock, codes []robotdata.Code) timelineCode {
	result := timelineCode{Before: block.Id, At: block.Started, Code: block.Code}
	for _, entry := range line.journal {
		same, known := codejournal.SameCode(codejournal.Build{Code: entry.Code}, codejournal.Build{Code: codes[len(codes)-1]})
		if known && same {
			result.Message, result.Note = entry.Message, entry.Note
			// It can have been on the robot long before. Only a start since the evening began says when it changed.
			if codejournal.DayOf(entry.At) == codejournal.DayOf(block.Started) && entry.At.Before(block.Started) {
				result.At = entry.At
			}
			break
		}
	}
	return result
}

// blocks makes those of some recordings, of which all are given as each depends on the one before. The caller holds the
// mutex.
func (line *timeline) blocks(list []Recording, wanted func(Recording) bool) []TimelineBlock {
	result := []TimelineBlock{}
	var before *Recording
	var ended time.Time // Of all that came before: one by hand can last longer than the next one.
	var code *robotdata.Code
	for i := range list {
		one := &list[i]
		found := line.known(one.Id)
		isClip := one.Kind == KindClip
		newCode := false
		if !isClip {
			for _, next := range found.Codes {
				if code != nil {
					same, known := codejournal.SameCode(codejournal.Build{Code: *code}, codejournal.Build{Code: next})
					newCode = newCode || known && !same
				}
				code = &next
			}
		}
		if wanted(*one) {
			block := newBlock(one, found)
			block.NewCode = newCode
			if !isClip && before != nil && codejournal.DayOf(before.Started) == codejournal.DayOf(one.Started) {
				gap := math.Round(one.Started.Sub(ended).Seconds()*10) / 10
				block.Gap, block.GapWords = &gap, timeBetween(ended, one.Started, "later")
			}
			result = append(result, block)
		}
		if !isClip {
			before = one
			if end := one.ended(); end.After(ended) {
				ended = end
			}
		}
	}
	return result
}

func newBlock(one *Recording, found facts) TimelineBlock {
	block := TimelineBlock{
		Id: one.Id, Kind: one.Kind, Name: one.Match, Started: one.Started, Seconds: one.Seconds, GoingOn: one.GoingOn,
		Kept: one.Kept, Parts: append([]robotPart{}, found.Parts...), Autos: append([]string{}, found.Autos...),
		Trouble: append([]string{}, found.Worries...), Low: found.Low, Ticks: append([]Tick{}, found.Ticks...),
	}
	block.Cameras = []string{}
	for _, camera := range one.Cameras {
		if !slices.Contains(block.Cameras, camera.Name) { // One that came back has several films.
			block.Cameras = append(block.Cameras, camera.Name)
		}
	}
	block.Films = len(block.Cameras)
	if len(found.Codes) > 0 {
		block.Code = codeWords(found.Codes[len(found.Codes)-1])
	}
	for _, mark := range one.Marks {
		if mark.Kind != "phase" && mark.Kind != "end" && len(block.Ticks) < 2*mostTicks {
			block.Ticks = append(block.Ticks, Tick{mark.At, mark.Kind, mark.Text})
		}
	}
	if one.Run != nil {
		for i, mark := range one.Run.Marks[:min(len(one.Run.Marks), mostTicks)] {
			block.Ticks = append(block.Ticks, Tick{one.Run.StartsAt + mark, "marked", fmt.Sprintf("Mark %d of the run", i+1)})
		}
	}
	block.Ticks = slices.DeleteFunc(block.Ticks, func(tick Tick) bool { return tick.At < -1 || tick.At > one.Seconds+1 })
	slices.SortStableFunc(block.Ticks, func(a, b Tick) int { return cmp.Compare(a.At, b.At) })
	return block
}

func codeWords(code robotdata.Code) string {
	version := code.Version
	if version != "" && code.Changed {
		version += " with changes"
	}
	words := []string{}
	for _, word := range []string{version, code.Branch} {
		if word != "" {
			words = append(words, word)
		}
	}
	if len(words) == 0 || version == "" && code.Built != "" {
		words = append(words, strings.TrimSpace("built "+code.Built))
	}
	return strings.Join(words, ", ")
}

// timeBetween says how far apart the end of one and the start of another are, for people. way is later or earlier.
func timeBetween(ended, started time.Time, way string) string {
	apart := started.Sub(ended)
	count := func(number int, what string) string {
		if number == 1 {
			return "1 " + what + " " + way
		}
		return fmt.Sprintf("%d %ss %s", number, what, way)
	}
	from, _, _ := codejournal.Window(codejournal.DayOf(ended), ended)
	to, _, _ := codejournal.Window(codejournal.DayOf(started), started)
	// Not every day has 24 hours.
	days := int(math.Round(to.Sub(from).Hours() / 24))
	switch {
	case days > 0:
		return count(days, "day")
	case apart < -5*time.Second:
		return "at the same time"
	case apart < 5*time.Second:
		return "right after it"
	case apart < time.Minute:
		return count(int(apart.Seconds()), "second")
	}
	if apart = apart.Round(time.Minute); apart < time.Hour {
		return count(int(apart.Minutes()), "minute")
	}
	hours, minutes := int(apart.Hours()), int(apart.Minutes())%60
	if minutes == 0 {
		return count(hours, "hour")
	}
	return fmt.Sprintf("%d:%02d hours %s", hours, minutes, way)
}

// stepWords are what the ways to choose the next one look for.
var stepWords = map[string]string{
	"any": "recording", "auto": "one with the same autonomous", "trouble": "one with a brownout or an alert", "kept": "kept one",
}

// step finds the next recording in a direction, 1 or -1, that is worth it.
func (recorder *Recorder) step(id string, direction int, by string) (timelineStep, error) {
	if by == "" {
		by = "any"
	}
	if stepWords[by] == "" {
		return timelineStep{}, errors.New("by is any, auto, trouble or kept")
	}
	list := recorder.byTime()
	from := slices.IndexFunc(list, func(one Recording) bool { return one.Id == id })
	if from < 0 {
		return timelineStep{}, os.ErrNotExist
	}
	recorder.lookThrough(list, codejournal.DayOf(list[from].Started))
	line := &recorder.timeline
	line.mutex.Lock()
	defer line.mutex.Unlock()
	result := timelineStep{Reading: line.unread(list)}
	autos := line.known(id).Autos
	if by == "auto" && len(autos) == 0 {
		result.Words = "Nobody knows which autonomous this one ran, or it ran none."
		return result, nil
	}
	goingOn := false
	for i := from + direction; i >= 0 && i < len(list); i += direction {
		one, found := &list[i], line.known(list[i].Id)
		fits := one.Kind != KindClip
		switch by {
		case "auto":
			fits = fits && slices.ContainsFunc(found.Autos, func(auto string) bool { return slices.Contains(autos, auto) })
		case "trouble":
			fits = fits && len(found.Worries) > 0
		case "kept":
			fits = one.Kept // A clip that somebody kept is what they look for.
		}
		if !fits {
			continue
		}
		if one.GoingOn {
			goingOn = true
			continue
		}
		block := line.blocks(list, func(other Recording) bool { return other.Id == one.Id })[0]
		result.Recording = &block
		result.SameEvening = codejournal.DayOf(one.Started) == codejournal.DayOf(list[from].Started)
		if direction > 0 {
			result.Words = timeBetween(list[from].ended(), one.Started, "later")
		} else if result.Words = timeBetween(one.ended(), list[from].Started, "earlier"); result.Words == "right after it" {
			result.Words = "right before it"
		}
		return result, nil
	}
	switch {
	case goingOn:
		result.Words = "The next one is still being recorded."
	case direction > 0:
		result.Words = "There is no later " + stepWords[by] + "."
	default:
		result.Words = "There is no earlier " + stepWords[by] + "."
	}
	if result.Reading > 0 && (by == "auto" || by == "trouble") {
		if result.Reading == 1 {
			result.Words += " 1 recording is still being looked through."
		} else {
			result.Words += fmt.Sprintf(" %d recordings are still being looked through.", result.Reading)
		}
	}
	return result, nil
}

func (recorder *Recorder) keepPlace(place Place) error {
	recorder.mutex.Lock()
	known := recorder.find(place.Id) != nil
	recorder.mutex.Unlock()
	// A film can begin a little before its recording does.
	if !known || !(place.At > -60 && place.At < 1e6) {
		return os.ErrNotExist
	}
	place.At, place.Saved = math.Round(place.At*100)/100, recorder.now()
	line := &recorder.timeline
	line.mutex.Lock()
	line.load(recorder.folder)
	line.place = &place
	line.mutex.Unlock()
	data, err := json.Marshal(place)
	if err == nil {
		recorder.disk.add(func() { _ = replaceFile(filepath.Join(recorder.folder, placeFile), data) })
	}
	return nil
}

// load reads what an earlier run of the program left. The caller holds the mutex.
func (line *timeline) load(folder string) {
	if line.loaded {
		return
	}
	line.loaded, line.facts = true, map[string]facts{}
	// Without these files, or with broken ones, it is looked for again.
	if data, err := os.ReadFile(filepath.Join(folder, factsFile)); err == nil && json.Unmarshal(data, &line.facts) != nil {
		line.facts = map[string]facts{}
	}
	if line.facts == nil {
		line.facts = map[string]facts{}
	}
	if data, err := os.ReadFile(filepath.Join(folder, placeFile)); err == nil && line.place == nil {
		place := &Place{}
		if json.Unmarshal(data, place) == nil {
			line.place = place
		}
	}
}

// known is what there is to say about a recording. The caller holds the mutex.
func (line *timeline) known(id string) facts {
	found := line.facts[id]
	if line.autosOf != nil {
		if names, known := line.autosOf(id); known {
			found.Autos = names
		}
	}
	return found
}

// isRead says whether the files that a recording has now have been looked through. The caller holds the mutex.
func (line *timeline) isRead(one Recording) bool {
	found := line.facts[one.Id]
	return one.GoingOn || !one.RobotLog && !one.RobotData ||
		found.Version == factsVersion && found.Log == one.RobotLog && found.Data == one.RobotData
}

func (line *timeline) unread(list []Recording) int {
	count := 0
	for _, one := range list {
		if !line.isRead(one) {
			count++
		}
	}
	return count
}

// lookThrough begins to look through what has not been, that evening first, unless that goes on already. It ends by itself
// when there is no more to do.
func (recorder *Recorder) lookThrough(list []Recording, day string) {
	line := &recorder.timeline
	line.mutex.Lock()
	defer line.mutex.Unlock()
	line.load(recorder.folder)
	line.day = day
	if line.working {
		return
	}
	if one, _ := line.nextToRead(list); one == nil && !line.wantsFms(list, recorder.now()) {
		return
	}
	line.working = true
	go recorder.lookAll()
}

// nextToRead is the newest one of the evening that somebody looks at, or else the newest of all. The caller holds the mutex.
func (line *timeline) nextToRead(list []Recording) (next *Recording, ofDay bool) {
	from, to, _ := codejournal.Window(line.day, time.Now())
	for i := range slices.Backward(list) {
		if line.isRead(list[i]) {
			continue
		}
		if !list[i].Started.Before(from) && list[i].Started.Before(to) {
			return &list[i], true
		}
		if next == nil {
			next = &list[i]
		}
	}
	return next, false
}

// nextToAsk is the newest one of the evening of which the FMS has not said what only it knows. Other evenings are not asked
// about before somebody opens them. The caller holds the mutex.
func (line *timeline) nextToAsk(list []Recording) *Recording {
	for i := range slices.Backward(list) {
		found := line.facts[list[i].Id]
		if found.Data && !found.Asked && line.isRead(list[i]) && codejournal.DayOf(list[i].Started) == line.day {
			return &list[i]
		}
	}
	return nil
}

func (line *timeline) wantsJournal(now time.Time) bool {
	return line.journalOf != line.day || now.Sub(line.journalAt) > askFactsAgain
}

func (line *timeline) wantsFms(list []Recording, now time.Time) bool {
	return line.fms != nil && !now.Before(line.fmsAgain) && (line.nextToAsk(list) != nil || line.wantsJournal(now))
}

func (recorder *Recorder) lookAll() {
	line := &recorder.timeline
	for {
		list, now := recorder.byTime(), recorder.now()
		line.mutex.Lock()
		day := line.day
		var read, ask *Recording
		journal := false
		if read, _ = line.nextToRead(list); read == nil && line.wantsFms(list, now) {
			if journal = line.wantsJournal(now); !journal {
				ask = line.nextToAsk(list)
			}
		}
		if read == nil && ask == nil && !journal {
			recorder.keepFacts(list)
			line.working = false
			line.mutex.Unlock()
			return
		}
		line.mutex.Unlock()

		// Some at a time, before it is looked whether somebody opened another evening meanwhile.
		for range readAtOnce {
			if read == nil {
				break
			}
			found := recorder.readEveningFacts(read)
			line.mutex.Lock()
			line.facts[read.Id], line.changed = found, true
			read, _ = line.nextToRead(list)
			line.mutex.Unlock()
		}
		if ask == nil && !journal {
			continue
		}
		var err error
		if !recorder.fmsHasTime() {
			err = errFmsBusy
		} else if journal {
			err = line.askJournal(day, now)
		} else {
			line.mutex.Lock()
			found := line.facts[ask.Id]
			line.mutex.Unlock()
			if err = line.fms.askFacts(&found); err == nil {
				line.mutex.Lock()
				line.facts[ask.Id], line.changed = found, true
				line.mutex.Unlock()
			}
		}
		if err != nil {
			line.mutex.Lock()
			line.fmsAgain = now.Add(askFactsAgain)
			line.mutex.Unlock()
		}
		time.Sleep(factsPause)
	}
}

var errFmsBusy = errors.New("the FMS or this program has better things to do")

// fmsHasTime says whether this may ask the FMS: never during a match or while a film is being made.
func (recorder *Recorder) fmsHasTime() bool {
	recorder.mutex.Lock()
	recording := len(recorder.sessions) > 0
	recorder.mutex.Unlock()
	return !recording && !recorder.timeline.fms.matchRuns()
}

// keepFacts writes down what was found, without what is about recordings that are gone. The caller holds the line's mutex.
func (recorder *Recorder) keepFacts(list []Recording) {
	line := &recorder.timeline
	if !line.changed {
		return
	}
	line.changed = false
	there := map[string]bool{}
	for _, one := range list {
		there[one.Id] = true
	}
	for id := range line.facts {
		if !there[id] {
			delete(line.facts, id)
		}
	}
	data, err := json.Marshal(line.facts)
	if err != nil {
		log.Printf("Could not keep what is on the timeline: %v", err)
		return
	}
	recorder.disk.add(func() { _ = replaceFile(filepath.Join(recorder.folder, factsFile), data) })
}

// readEveningFacts looks through the files beside a film. What cannot be read is as good as not there.
func (recorder *Recorder) readEveningFacts(one *Recording) facts {
	found := facts{Version: factsVersion, Log: one.RobotLog, Data: one.RobotData, AutoAt: map[string]float64{}}
	low, risky := math.Inf(1), lowVolts
	if one.RobotLog {
		var logs struct {
			Risk   float64 `json:"brownout_risk_volts"`
			Robots []struct {
				Samples struct {
					Battery []*float64 `json:"battery"`
				} `json:"samples"`
			} `json:"robots"`
		}
		recorder.readBeside(one.Id, robotLogFile, &logs)
		if logs.Risk > 0 {
			risky = logs.Risk
		}
		for _, robot := range logs.Robots {
			for _, volts := range robot.Samples.Battery {
				if volts != nil && *volts > 1 { // Less is a robot that has not said it yet.
					low = min(low, *volts)
				}
			}
		}
	}
	if one.RobotData {
		var values struct {
			Recordings []struct {
				Id       string              `json:"id"`
				StartsAt float64             `json:"starts_at"`
				About    robotdata.Recording `json:"about"`
				Series   []struct {
					Name   string          `json:"name"`
					Times  json.RawMessage `json:"times"`
					Values json.RawMessage `json:"values"`
				} `json:"series"`
			} `json:"recordings"`
		}
		recorder.readBeside(one.Id, robotValuesFile, &values)
		for _, robot := range values.Recordings {
			about, starts := robot.About, robot.StartsAt
			found.Parts = append(found.Parts, robotPart{robot.Id, starts, about.Seconds})
			for _, mode := range about.Modes {
				if mode.Mode == "auto" {
					found.AutoAt[robot.Id] = mode.At
					break
				}
			}
			if about.Code != nil && *about.Code != (robotdata.Code{}) {
				if last := len(found.Codes) - 1; last < 0 || found.Codes[last] != *about.Code {
					found.Codes = append(found.Codes, *about.Code)
				}
			}
			if about.BatteryLow != nil {
				low = min(low, *about.BatteryLow)
			}
			for _, alert := range about.Alerts {
				if alert.Level == "error" || alert.Level == "warning" {
					found.worry(cutText(alert.Text))
					found.tick(starts+alert.At, map[bool]string{true: "error", false: "alert"}[alert.Level == "error"], alert.Text)
				}
			}
			for _, limit := range about.Limits {
				found.worry(cutText("Limit: " + limit.Name))
				found.tick(starts+limit.At, "alert", "Limit: "+limit.Name)
			}
			for _, mark := range about.Marks {
				found.tick(starts+mark.At, "marked", cmp.Or(mark.Text, "Marked"))
			}
			for _, series := range robot.Series {
				if !saysBrownout(series.Name) {
					continue
				}
				var times []float64
				var states []any
				if json.Unmarshal(series.Times, &times) == nil && json.Unmarshal(series.Values, &states) == nil {
					found.brownouts(starts, times, states)
				}
			}
		}
	}
	if !math.IsInf(low, 1) {
		low = math.Round(low*100) / 100
		found.Low = &low
		if low < risky {
			found.worry(fmt.Sprintf("The battery fell to %.1f V", low))
		}
	}
	return found
}

func (recorder *Recorder) readBeside(id, file string, into any) {
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, file))
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("The timeline leaves out what is in %s of %q: %v", file, id, err)
	}
}

// saysBrownout knows the values by which robot programs say that they are browned out, as the robot page does.
func saysBrownout(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, "/brownedout") || strings.HasSuffix(name, "/systemstats/faults/brownout")
}

// brownouts notes each time that a flag went up.
func (facts *facts) brownouts(starts float64, times []float64, states []any) {
	for i := range min(len(times), len(states)) {
		if states[i] != true || i > 0 && states[i-1] == true {
			continue
		}
		const text = "The robot browned out"
		if !slices.ContainsFunc(facts.Ticks, func(tick Tick) bool {
			return tick.Text == text && math.Abs(tick.At-starts-times[i]) < 1
		}) {
			facts.tick(starts+times[i], "error", text)
		}
		facts.worry(text)
	}
}

// opMode is the program that runs, as WPILib says from 2027 on. A chooser says only what was chosen.
const opMode = "/driverstation/opmode"

// saysAutonomous knows the values by which dashboards and robot programs say which autonomous is chosen: a chooser with
// "auto" in its name, or a text called like that.
func saysAutonomous(name string) bool {
	name = strings.ToLower(name)
	last := strings.LastIndex(name, "/")
	folder, leaf := name[:max(last, 0)], strings.ReplaceAll(name[last+1:], " ", "")
	folder = folder[strings.LastIndex(folder, "/")+1:]
	switch {
	case name == opMode:
		return true
	case leaf == "active" || leaf == "selected":
		return strings.Contains(folder, "auto")
	case folder == "dashboardinputs":
		return strings.Contains(leaf, "auto")
	}
	return slices.Contains([]string{"auto", "autoname", "autonomous", "autonomousname", "selectedauto", "autoselected",
		"chosenauto", "autocommand", "autonomouscommand", "currentauto"}, leaf)
}

// isGone says whether the FMS has this no more, which will not change. That this program may not ask can change.
func isGone(err error) bool {
	var refusal fmsRefusal
	return errors.As(err, &refusal) && refusal.status == http.StatusNotFound
}

// askFacts asks for what is not beside the film, as only numbers and flags that somebody chose are: which autonomous ran,
// and whether the robot browned out.
func (follower *FmsFollower) askFacts(found *facts) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, part := range found.Parts {
		var there struct {
			Values []valueName `json:"values"`
		}
		err := follower.requestWith(ctx, follower.patient, http.MethodGet, robotPath(part.Id)+"/values", nil, &there)
		if isGone(err) {
			continue
		}
		if err != nil {
			return err
		}
		autoAt, hasAuto := found.AutoAt[part.Id]
		names := []string{}
		for _, value := range there.Values {
			if saysBrownout(value.Name) && value.Kind == "flag" || hasAuto && value.Kind == "text" && saysAutonomous(value.Name) {
				names = append(names, value.Name)
			}
		}
		if len(names) == 0 {
			continue
		}
		var answer struct {
			Series []keptSeries `json:"series"`
		}
		query := url.Values{"name": names[:min(len(names), valuesAtOnce)], "points": {"1000"}}
		err = follower.requestWith(ctx, follower.patient, http.MethodGet, robotPath(part.Id)+"/series?"+query.Encode(), nil,
			&answer)
		if isGone(err) {
			continue
		}
		if err != nil {
			return err
		}
		isOpMode := func(series keptSeries) bool { return strings.ToLower(series.Name) == opMode }
		sure := slices.ContainsFunc(answer.Series, isOpMode)
		for _, series := range answer.Series {
			if saysBrownout(series.Name) {
				found.brownouts(part.At, series.Times, series.Values)
				continue
			}
			if sure && !isOpMode(series) {
				continue
			}
			// What was chosen when the autonomous began: somebody may already have chosen another one since.
			auto := ""
			for i := range min(len(series.Times), len(series.Values)) {
				if text, ok := series.Values[i].(string); ok && (auto == "" || series.Times[i] <= autoAt+0.5) {
					auto = strings.TrimSpace(cutText(text))
				}
			}
			if auto != "" && !slices.Contains(found.Autos, auto) {
				found.Autos = append(found.Autos, auto)
			}
		}
	}
	found.Asked = true
	return nil
}

// askJournal gets what the FMS's journal of the robot's code says about an evening. One that has none is asked again later.
func (line *timeline) askJournal(day string, now time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	follower := line.fms
	var answer struct {
		Entries []codeEntry `json:"entries"`
	}
	path := "/api/v1/robot/code/journal?limit=200&day=" + url.QueryEscape(day)
	err := follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer)
	if err != nil && !isRefused(err) {
		return err
	}
	follower.mutex.Lock()
	ahead := follower.clockAhead
	follower.mutex.Unlock()
	for i := range answer.Entries {
		answer.Entries[i].At = answer.Entries[i].At.Add(-ahead)
	}
	line.mutex.Lock()
	defer line.mutex.Unlock()
	line.journal, line.journalOf, line.journalAt = answer.Entries, day, now
	return nil
}
