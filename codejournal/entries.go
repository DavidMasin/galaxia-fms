// The journal as people read it: one entry for each code, with what was recorded while it ran.

package codejournal

import (
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"slices"
	"time"
)

// What an entry is, compared with the one before.
const (
	KindNew     = "new"     // Other code than before.
	KindFirst   = "first"   // There is nothing before it to compare with.
	KindUnknown = "unknown" // The program started, and nobody can say whether it is other code.
)

var kindWords = map[string]string{
	KindNew:     "New code",
	KindFirst:   "The first code seen here",
	KindUnknown: "The program started. It may be new code, a restart, or the robot was switched on",
}

// How much earlier than Galaxia's note of a connection a recording of it can begin.
const connectSlack = 2 * time.Second

// SameCode compares two builds. known is false if what they say does not tell.
func SameCode(a, b Build) (same, known bool) {
	if a.Version == "" || b.Version == "" {
		if a.Built == "" || b.Built == "" {
			return false, false
		}
		return a.Built == b.Built && a.Project == b.Project, true
	}
	if a.Version != b.Version || a.Changed != b.Changed {
		return false, true
	}
	if !a.Changed {
		return true, true // One commit, built twice, is one code.
	}
	if a.Built == "" || b.Built == "" {
		return false, false
	}
	return a.Built == b.Built, true
}

// RecordingOf is what an entry shows of a recording.
type RecordingOf struct {
	Id      string    `json:"id"`
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"`
	Title   string    `json:"title"`
	Result  string    `json:"result"`
	Driver  string    `json:"driver"`
}

// RunOf is a practice run that went on while a recording was made.
type RunOf struct {
	Id     string `json:"id"`
	Driver string `json:"driver"`
}

// Entry is one code on the robot, from its first start until other code started.
type Entry struct {
	Id        string        `json:"id"`
	Team      int           `json:"team"`
	At        time.Time     `json:"at"`
	Kind      string        `json:"kind"`
	Words     string        `json:"words"`
	Running   bool          `json:"running"`
	Project   string        `json:"project"`
	Version   string        `json:"version"`
	Branch    string        `json:"branch"`
	Changed   bool          `json:"changed"`
	Built     string        `json:"built"`
	Message   string        `json:"message"`
	BuiltBy   string        `json:"builtBy"` // As the code says, like all of the above: no proof of who.
	BuiltOn   string        `json:"builtOn"`
	Computers []string      `json:"computers"` // Those let in and there when it first started, or null.
	Holder    string        `json:"holder"`
	Starts    []time.Time   `json:"starts"`
	SameAs    string        `json:"sameAs"` // An earlier entry with the same code, not the one just before.
	Note      string        `json:"note"`
	By        string        `json:"by"`
	Runs      []RunOf       `json:"runs"`
	Recorded  []RecordingOf `json:"recordings"` // Newest first.
	Driven    float64       `json:"secondsDriven"`
	Battery   *float64      `json:"batteryLow"`
	// The page that lays its newest recording over the newest of the last code before that has one, or "".
	Compare string `json:"compare"`

	build     Build
	connected time.Time
}

// Entries puts starts, oldest first, and recordings together, newest entry first. Starts one after the other of the same
// code are one entry.
func Entries(starts []Start, running string, recordings []robotdata.Recording) []Entry {
	entries := []*Entry{}
	last := map[int]*Entry{} // By team.
	for _, start := range starts {
		before := last[start.Team]
		if before != nil {
			if same, known := SameCode(before.build, start.Build); known && same {
				before.Starts = append(before.Starts, start.At)
				before.Running = before.Running || start.Id == running
				if start.Note != "" { // From when the two were not known to be one.
					before.Note, before.By = joined(before.Note, start.Note), start.NoteBy
				}
				continue
			}
		}
		entry := &Entry{
			Id: start.Id, Team: start.Team, At: start.At, Kind: KindFirst, Running: start.Id == running,
			Project: start.Build.Project, Version: start.Build.Version, Branch: start.Build.Branch,
			Changed: start.Build.Changed, Built: start.Build.Built, Message: start.Build.Message,
			BuiltBy: start.Build.By, BuiltOn: start.Build.On, Computers: start.Computers, Holder: start.Holder,
			Starts: []time.Time{start.At}, Note: start.Note, By: start.NoteBy, Runs: []RunOf{}, Recorded: []RecordingOf{},
			build: start.Build, connected: start.Connected,
		}
		if before != nil {
			entry.Kind = KindUnknown
			if _, known := SameCode(before.build, start.Build); known {
				entry.Kind = KindNew
			}
		}
		for _, earlier := range slices.Backward(entries) {
			if same, known := SameCode(earlier.build, entry.build); earlier.Team == entry.Team && known && same {
				entry.SameAs = earlier.Id
				break
			}
		}
		entry.Words = kindWords[entry.Kind]
		last[start.Team] = entry
		entries = append(entries, entry)
	}

	for _, recording := range recordings {
		for _, entry := range slices.Backward(entries) {
			if entry.Team == recording.Team && !recording.Started.Before(entry.connected.Add(-connectSlack)) {
				entry.take(recording)
				break
			}
		}
	}
	newest := map[int]string{} // The newest recording of the codes before, by team.
	done := make([]Entry, len(entries))
	for i, entry := range entries {
		slices.SortStableFunc(entry.Recorded, func(a, b RecordingOf) int { return b.Started.Compare(a.Started) })
		if len(entry.Recorded) > 0 && newest[entry.Team] != "" {
			entry.Compare = "/robot/recordings/" + entry.Recorded[0].Id + "?with=" + newest[entry.Team]
		}
		if len(entry.Recorded) > 0 {
			newest[entry.Team] = entry.Recorded[0].Id
		}
		done[len(entries)-1-i] = *entry
	}
	return done
}

func joined(a, b string) string {
	if a == "" || a == b {
		return b
	}
	return a + "\n" + b
}

func (entry *Entry) take(recording robotdata.Recording) {
	entry.Recorded = append(entry.Recorded, RecordingOf{recording.Id, recording.Started, recording.Seconds,
		recording.Title, recording.Result, recording.Driver})
	entry.Driven += DrivenIn(recording)
	if low := recording.BatteryLow; low != nil && (entry.Battery == nil || *low < *entry.Battery) {
		value := *low
		entry.Battery = &value
	}
	for _, run := range recording.Runs {
		if slices.ContainsFunc(entry.Runs, func(one RunOf) bool { return one.Id == run }) {
			continue
		}
		driver := ""
		if run == recording.Run {
			driver = recording.Driver
		}
		entry.Runs = append(entry.Runs, RunOf{run, driver})
	}
}

// DrivenIn is how long the robot was enabled in a recording, in seconds.
func DrivenIn(recording robotdata.Recording) float64 {
	total, from := 0.0, -1.0
	for _, change := range recording.Modes {
		if enabled := change.Mode != robotdata.EndDisabled; enabled && from < 0 {
			from = change.At
		} else if !enabled && from >= 0 {
			total, from = total+max(change.At-from, 0), -1
		}
	}
	if from >= 0 {
		total += max(recording.Seconds-from, 0)
	}
	return total
}
