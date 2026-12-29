// One evening at the field with a robot, put together for whoever was not there: from the journal of the code, the
// recordings and the field's journal of events.

package codejournal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	// An evening goes on after midnight. Its day ends when nobody is at the field.
	dayBegins  = 5
	dayFormat  = "2006-01-02"
	mostFaults = 100
	// Stands for all that do not fit.
	otherFaults = "Others, more kinds than fit here"
)

// ErrNoDay means that a text is not a day.
var ErrNoDay = errors.New("write the day as 2026-12-29, or today")

// DayOf is the day that a moment belongs to.
func DayOf(at time.Time) string {
	return at.Local().Add(-dayBegins * time.Hour).Format(dayFormat)
}

// Window is from when to when a day lasts; "today" is the day of now.
func Window(day string, now time.Time) (from, to time.Time, err error) {
	if day == "today" {
		day = DayOf(now)
	}
	parsed, err := time.ParseInLocation(dayFormat, day, time.Local)
	if err != nil {
		return from, to, ErrNoDay
	}
	year, month, date := parsed.Date()
	return time.Date(year, month, date, dayBegins, 0, 0, 0, time.Local),
		time.Date(year, month, date+1, dayBegins, 0, 0, 0, time.Local), nil
}

// RobotEvent is an event of the field's journal that says something about a robot.
type RobotEvent struct {
	Time time.Time `json:"time"`
	Type string    `json:"type"`
	Data struct {
		Team   int    `json:"team"`
		Reason string `json:"reason"`
		Level  string `json:"level"`
		Text   string `json:"text"`
		Name   string `json:"name"`
		Over   bool   `json:"over"`
	} `json:"data"`
}

// ReadRobotEvents reads the events about robots from the files of the field's journal. found is false when there is no
// file at all.
func ReadRobotEvents(paths []string) (events []RobotEvent, found bool, err error) {
	mark := []byte(`"type":"robot.`)
	for _, path := range paths {
		file, err := os.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		found = true
		reader := bufio.NewReaderSize(file, 1<<16)
		for {
			line, err := reader.ReadBytes('\n')
			// Most events are of other things. Those are not taken apart.
			if bytes.Contains(line, mark) {
				event := RobotEvent{}
				if json.Unmarshal(line, &event) == nil {
					events = append(events, event)
				}
			}
			if err != nil {
				_ = file.Close()
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, false, err
			}
		}
	}
	return events, found, nil
}

// Fault is something that went wrong, with how often it came.
type Fault struct {
	Level string    `json:"level"` // error or warning.
	Text  string    `json:"text"`
	Count int       `json:"count"`
	First time.Time `json:"first"`
}

// LowBattery is the lowest voltage, and the recording it is in.
type LowBattery struct {
	Volts     float64   `json:"volts"`
	Recording string    `json:"recording"`
	Started   time.Time `json:"started"`
}

// LetIn is a computer that was let in to the robot.
type LetIn struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"` // Which computer, and to what.
	By   string    `json:"by"`
}

// NoteOf is what somebody wrote to a recording.
type NoteOf struct {
	Recording string    `json:"recording"`
	Started   time.Time `json:"started"`
	Title     string    `json:"title"`
	Note      string    `json:"note"`
	Result    string    `json:"result"`
}

// Practised is who drove in practice runs.
type Practised struct {
	Driver string `json:"driver"`
	Runs   int    `json:"runs"`
}

// Evening is the evening of one day.
type Evening struct {
	Day     string    `json:"day"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Entries []Entry   `json:"code"`   // Newest first, with the starts and recordings of this evening only.
	Starts  int       `json:"starts"` // How often the robot's program started, and
	Codes   int       `json:"codes"`  // how many of those surely were other code than before.
	// How often the robot was enabled, and for how long altogether. Without the field's journal they are from the
	// recordings, which leave out short ones.
	Enables        int         `json:"enables"`
	Driven         float64     `json:"secondsDriven"`
	FromRecordings bool        `json:"fromRecordings"`
	Battery        *LowBattery `json:"battery"`
	Faults         []Fault     `json:"faults"`
	Recordings     int         `json:"recordings"`
	Notes          []NoteOf    `json:"notes"`
	Practice       []Practised `json:"practice"`
	// The computers let in to the robot in Galaxia; null for an account that may not see that.
	LetIn []LetIn `json:"letIn"`
}

// Told is what an evening is made of. The team is the only one that is wanted, or 0.
type Told struct {
	Team       int
	Starts     []Start
	Running    string
	Recordings []robotdata.Recording
	Events     []RobotEvent
	HasEvents  bool
	// The robot is enabled at this moment.
	Enabled bool
}

// NewEvening puts an evening together. now ends one that still goes on.
func NewEvening(day string, now time.Time, told Told) (Evening, error) {
	from, to, err := Window(day, now)
	if err != nil {
		return Evening{}, err
	}
	in := func(at time.Time) bool { return !at.Before(from) && at.Before(to) }
	wanted := func(team int) bool { return told.Team == 0 || team == told.Team }
	evening := Evening{Day: from.Format(dayFormat), From: from, To: to, Entries: []Entry{}, Faults: []Fault{},
		Notes: []NoteOf{}, Practice: []Practised{}}

	recordings := []robotdata.Recording{}
	for _, recording := range told.Recordings {
		if wanted(recording.Team) && in(recording.Started) {
			recordings = append(recordings, recording)
		}
	}
	slices.SortStableFunc(recordings, func(a, b robotdata.Recording) int { return a.Started.Compare(b.Started) })
	evening.takeRecordings(recordings)

	// What a code did on another evening is not of this one, but what ran before the first new code is.
	for _, entry := range Entries(told.Starts, told.Running, recordings) {
		entry.Starts = slices.DeleteFunc(entry.Starts, func(at time.Time) bool { return !in(at) })
		if !wanted(entry.Team) || len(entry.Starts) == 0 && len(entry.Recorded) == 0 {
			continue
		}
		evening.Starts += len(entry.Starts)
		if entry.Kind == KindNew && in(entry.At) {
			evening.Codes++
		}
		evening.Entries = append(evening.Entries, entry)
	}

	if !told.HasEvents {
		evening.FromRecordings = true
		for _, recording := range recordings {
			evening.Enables++
			evening.Driven += DrivenIn(recording)
		}
		return evening, nil
	}
	recorded := 0.0
	for _, recording := range recordings {
		recorded += DrivenIn(recording)
	}
	enabled := map[int]time.Time{} // Since when, by team.
	for _, event := range told.Events {
		if !in(event.Time) || !wanted(event.Data.Team) {
			continue
		}
		since, on := enabled[event.Data.Team]
		switch event.Type {
		case "robot.enabled":
			if !on { // Or else it only changed its mode.
				evening.Enables++
				enabled[event.Data.Team] = event.Time
			}
		case "robot.disabled":
			if on {
				evening.Driven += event.Time.Sub(since).Seconds()
				delete(enabled, event.Data.Team)
			}
			switch event.Data.Reason {
			case robotdata.EndLost:
				evening.fault("error", "The robot was lost while it was enabled", event.Time)
			case robotdata.EndEStop:
				evening.fault("warning", "Emergency stop", event.Time)
			}
		case connectEvent:
			delete(enabled, event.Data.Team) // Galaxia was closed meanwhile, so nobody knows how long it was.
		case "robot.alert":
			if event.Data.Level == "error" || event.Data.Level == "warning" {
				evening.fault(event.Data.Level, event.Data.Text, event.Time)
			}
		case "robot.limit":
			if event.Data.Over {
				evening.fault("warning", "Beyond its limit: "+event.Data.Name, event.Time)
			}
		}
	}
	for _, since := range enabled {
		if told.Enabled && in(now) {
			evening.Driven += now.Sub(since).Seconds()
		}
	}
	evening.Driven = max(evening.Driven, recorded) // The recordings know it also when Galaxia was closed meanwhile.
	slices.SortStableFunc(evening.Faults, func(a, b Fault) int {
		if a.Level != b.Level {
			return strings.Compare(a.Level, b.Level) // "error" comes before "warning".
		}
		return b.Count - a.Count
	})
	return evening, nil
}

func (evening *Evening) fault(level, text string, at time.Time) {
	for i := range evening.Faults {
		if fault := &evening.Faults[i]; fault.Level == level && fault.Text == text {
			fault.Count++
			return
		}
	}
	if len(evening.Faults) < mostFaults {
		evening.Faults = append(evening.Faults, Fault{level, text, 1, at})
	} else if text != otherFaults {
		evening.fault(level, otherFaults, at)
	} else {
		evening.Faults = append(evening.Faults, Fault{level, text, 1, at})
	}
}

func (evening *Evening) takeRecordings(recordings []robotdata.Recording) {
	evening.Recordings = len(recordings)
	seen := map[string]bool{}
	for _, recording := range recordings {
		if low := recording.BatteryLow; low != nil && (evening.Battery == nil || *low < evening.Battery.Volts) {
			evening.Battery = &LowBattery{*low, recording.Id, recording.Started}
		}
		if recording.Title != "" || recording.Note != "" || recording.Result != "" {
			evening.Notes = append(evening.Notes,
				NoteOf{recording.Id, recording.Started, recording.Title, recording.Note, recording.Result})
		}
		for _, run := range recording.Runs {
			if seen[run] {
				continue
			}
			seen[run] = true
			driver := ""
			if run == recording.Run {
				driver = recording.Driver
			}
			i := slices.IndexFunc(evening.Practice, func(one Practised) bool { return one.Driver == driver })
			if i < 0 {
				i = len(evening.Practice)
				evening.Practice = append(evening.Practice, Practised{Driver: driver})
			}
			evening.Practice[i].Runs++
		}
	}
}
