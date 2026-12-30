package repair

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"time"
)

// What a recording's row says.
const (
	stateFine    = "in DogLog"
	stateUnsent  = "not sent"
	stateBroken  = "to mend"
	stateBusy    = "being sent"
	stateStays   = "only here"
	stateNotHere = "only in the cloud"
	stateTaken   = "not in DogLog any more"
)

// Finding is one thing that is out of step.
type Finding struct {
	// ID stands for the finding and for exactly what would be changed, so that nothing else is done than was shown.
	ID        string   `json:"id"`
	Recording string   `json:"recording,omitempty"`
	Path      string   `json:"path,omitempty"`
	Says      string   `json:"says"`
	Fix       string   `json:"fix,omitempty"` // What repairing does; empty when this cannot mend it.
	Changes   []Change `json:"changes,omitempty"`
	// Optional: somebody seems to have wanted it as it is, so it is mended only when a person chooses this very finding.
	Optional bool `json:"optional,omitempty"`
	send     bool // The fix is to send the recording again.
}

// Row is one recording, wherever it is.
type Row struct {
	Recording string    `json:"recording,omitempty"`
	Name      string    `json:"name"`
	Started   time.Time `json:"started,omitzero"`
	Kept      bool      `json:"kept"`
	State     string    `json:"state"`
	Why       string    `json:"why,omitempty"`
	Here      int64     `json:"here_bytes"`
	Wanted    int       `json:"wanted"`     // Files that should be in the cloud.
	InStorage int       `json:"in_storage"` // Files that are in the storage.
	InDogLog  int       `json:"in_doglog"`  // Files that DogLog lists.
	unsent    bool      // It is to be sent with the older ones.
	lacks     bool      // Files are missing in the storage, and it is sent again when somebody asks for that.
	missing   int64     // Bytes that would have to be copied, as far as anybody knows.
}

// Report is the comparison of the three lists.
type Report struct {
	Rows     []Row     `json:"rows"` // The newest first; those that are only in the cloud last.
	Findings []Finding `json:"findings"`
	Problem  string    `json:"problem,omitempty"`
	Note     string    `json:"note,omitempty"` // Something to know before choosing what to mend.
	// Foreign files are in the storage or in DogLog's list, but not Galaxia's. Nothing here touches them.
	Foreign int `json:"foreign"`
	// ForeignLogs names some of them that are logs, such as those that Studio took from the robot by itself.
	ForeignLogs []string `json:"foreign_logs,omitempty"`
}

type comparison struct {
	report  Report
	runs    map[string]Run // By id.
	byKey   map[string]Run
	known   map[string]File  // DogLog's list, by path.
	stored  map[string]int64 // The storage's files, by path.
	wanted  map[string]bool  // Paths that a recording here has or could have.
	folders map[string]bool  // Folders of recordings here.
	busy    map[string]bool  // Of these, the ones that are being filled now.
	mixed   map[string]bool  // Runs with files that are not Galaxia's, by id.
}

func compare(recordings []Recording, listing Listing, objects []Object) Report {
	all := &comparison{runs: map[string]Run{}, byKey: map[string]Run{}, known: map[string]File{},
		stored: map[string]int64{}, wanted: map[string]bool{}, folders: map[string]bool{},
		busy: map[string]bool{}, mixed: map[string]bool{}}
	all.report.Rows, all.report.Findings = []Row{}, []Finding{}
	for _, run := range listing.Runs {
		all.runs[run.ID] = run
		if run.Key != "" {
			all.byKey[run.Key] = run
		}
	}
	foreign := map[string]bool{}
	for _, file := range listing.Files {
		if own(file.Path) {
			all.known[file.Path] = file
			continue
		}
		all.mixed[file.RunID] = true
		if file.Path != "" && !strings.HasPrefix(file.Path, setupFolder) {
			foreign[file.Path] = true
		}
	}
	for _, object := range objects {
		if own(object.Path) && !strings.HasSuffix(object.Path, ".wpilog") && !strings.HasSuffix(object.Path, ".mp4") {
			continue // A picture for the run, for one. DogLog lists only logs and videos.
		}
		if own(object.Path) {
			all.stored[object.Path] = object.Size
		} else if !strings.HasPrefix(object.Path, ".doglog/") && !strings.HasPrefix(object.Path, setupFolder) {
			foreign[object.Path] = true
		}
	}
	all.report.Foreign = len(foreign)
	for _, name := range sorted(foreign) {
		if strings.HasSuffix(name, ".wpilog") && len(all.report.ForeignLogs) < 20 {
			all.report.ForeignLogs = append(all.report.ForeignLogs, name)
		}
	}
	// One file that both know is enough to tell that they belong together, whatever else lies in the storage.
	together := len(all.known) == 0
	for name := range all.known {
		_, stored := all.stored[name]
		together = together || stored
	}
	if !together {
		all.report.Problem = fmt.Sprintf("DogLog lists %d files of Galaxia, and the storage has none of them. Look whether "+
			"this is the right storage and folder. If it is, send one recording from its own page; until one of the files is "+
			"there, nothing is mended and no older recordings are sent.",
			len(all.known))
	}
	for _, recording := range recordings {
		if len(all.known) == 0 && slices.ContainsFunc(recording.Files, func(file WantedFile) bool { return file.Registered }) {
			all.report.Note = "DogLog lists none of Galaxia's files, and it did before. That is so with a new DogLog team. To " +
				"list everything again, choose all."
		}
	}
	recordings = slices.Clone(recordings)
	slices.SortStableFunc(recordings, func(a, b Recording) int { return b.Started.Compare(a.Started) })
	for _, recording := range recordings {
		all.recording(recording)
	}
	all.withoutRecording()
	return all.report
}

func (all *comparison) find(kind string, finding Finding) {
	sum := sha256.New()
	_ = json.NewEncoder(sum).Encode(finding.Changes)
	if all.report.Problem != "" {
		finding.Fix, finding.Changes, finding.send = "", nil, false
	}
	finding.ID = kind + ":" + cmp.Or(finding.Path, finding.Recording) + ":" + hex.EncodeToString(sum.Sum(nil)[:4])
	all.report.Findings = append(all.report.Findings, finding)
}

// recording compares what one recording should have in the cloud with what is there.
func (all *comparison) recording(recording Recording) {
	row := Row{Recording: recording.ID, Name: recording.Name, Started: recording.Started, Kept: recording.Kept,
		Here: recording.Bytes, Why: recording.Problem, Wanted: len(recording.Files)}
	before := len(all.report.Findings)
	run, runKnown := all.byKey[recording.Run]
	details := &recording.Details
	if runKnown {
		// Somebody may have changed them in Studio, so a run that is there keeps what it says.
		details = nil
	}
	lacks, taken := false, false
	for _, file := range recording.Files {
		all.wanted[file.Path] = true
		all.folders[path.Dir(file.Path)] = true
		if recording.Busy {
			all.busy[path.Dir(file.Path)] = true
		}
		size, stored := all.stored[file.Path]
		known, listed := all.known[file.Path]
		if stored {
			row.InStorage++
		}
		if listed {
			row.InDogLog++
		}
		if recording.Busy {
			continue
		}
		if !stored || file.Size > 0 && size != file.Size {
			if file.Registered && !listed {
				taken = true
			} else {
				lacks = true
			}
			row.missing += file.Size
			// Of one that stays here, a record without a file is looked at in withoutRecording.
			if !stored && !recording.Goes {
				delete(all.wanted, file.Path)
			}
			continue
		}
		if !listed {
			if !recording.Goes {
				continue
			}
			says := "It is in the storage, and DogLog does not list it."
			if file.Registered {
				taken = true
				says = "It is in the storage, and DogLog does not list it any more. Somebody may have taken it off."
			}
			all.find("add", Finding{Recording: recording.ID, Path: file.Path, Says: says, Fix: "Add it to DogLog's list.",
				Optional: file.Registered,
				Changes: []Change{{Type: "add", Kind: file.Kind, Path: file.Path, Size: size,
					Run: &RunRef{Key: recording.Run}, Details: details, Camera: file.Camera, Offset: file.Offset}}})
			continue
		}
		all.listed(recording, file, known, size, details)
	}
	if runKnown && !recording.Busy {
		all.details(recording, run)
	}
	if recording.Outdated != "" && row.InStorage > 0 && recording.Goes && !recording.Busy && !lacks && !taken {
		row.lacks = true
		all.find("outdated", Finding{Recording: recording.ID, Says: recording.Outdated, Fix: "Send a new copy.", Optional: true,
			send: true})
	}
	switch {
	case recording.Busy:
		row.State = stateBusy
	case !recording.Goes:
		row.State = stateStays
		row.Why = cmp.Or(recording.Why, row.Why)
	case taken && !lacks:
		row.State = stateTaken
		if row.missing > 0 || row.InStorage < row.Wanted {
			row.lacks = true
			all.find("send", Finding{Recording: recording.ID, Says: "DogLog does not list files of it any more, and " +
				"they are not in the storage either. Somebody may have removed them.", Fix: "Send them again.", Optional: true, send: true})
		}
	case lacks && row.InStorage == 0 && row.InDogLog == 0:
		row.State, row.unsent, row.lacks = stateUnsent, true, true
	case lacks:
		row.State, row.unsent, row.lacks = stateBroken, true, true
		says := "Files of it are missing in the storage, or not whole there."
		all.find("send", Finding{Recording: recording.ID, Says: says, Fix: "Send what is missing again.", send: true})
	}
	if row.State == "" {
		if row.State = stateFine; len(all.report.Findings) > before && slices.ContainsFunc(all.report.Findings[before:],
			func(finding Finding) bool { return finding.Fix != "" && !finding.Optional }) {
			row.State = stateBroken
		} else {
			row.Why = "" // What once went wrong is mended.
		}
	}
	all.report.Rows = append(all.report.Rows, row)
}

// listed compares a file that is where it should be with what DogLog says of it.
func (all *comparison) listed(recording Recording, file WantedFile, known File, size int64, details *Details) {
	if all.runs[known.RunID].Key != recording.Run {
		// Studio may have found the file by itself, before Galaxia told of it.
		changes := []Change{{Type: "assign", File: &FileRef{file.Path}, Run: &RunRef{Key: recording.Run}}}
		if details != nil && *details != (Details{}) {
			changes = append(changes, Change{Type: "details", Run: &RunRef{Key: recording.Run}, Details: details})
		}
		says := "DogLog has it in another run than this recording's."
		if file.Registered {
			says += " Somebody moved it there."
		}
		all.find("assign", Finding{Recording: recording.ID, Path: file.Path, Changes: changes, Says: says,
			Fix: "Put it into this recording's run.", Optional: file.Registered})
	}
	if known.Size != size || known.Missing {
		finding := Finding{Recording: recording.ID, Path: file.Path, Fix: "Tell DogLog that it is there, and its size.",
			Says:    fmt.Sprintf("DogLog says that it has %d bytes, and it has %d.", known.Size, size),
			Changes: []Change{{Type: "add", Kind: file.Kind, Path: file.Path, Size: size}}}
		if known.Missing {
			finding.Says = "DogLog says that the storage does not have it, and it does."
		}
		all.find("size", finding)
	}
	if file.Kind != kindVideo {
		return
	}
	if known.Camera == "" && file.Camera != "" {
		all.find("camera", Finding{Recording: recording.ID, Path: file.Path,
			Says:    "DogLog does not say which camera it is of.",
			Fix:     "Name its camera " + file.Camera + ".",
			Changes: []Change{{Type: "update", File: &FileRef{file.Path}, Camera: file.Camera}}})
	}
	same := func(a, b *float64) bool { return a != nil && b != nil && math.Abs(*a-*b) < 0.005 }
	if file.Offset == nil || same(known.Offset, file.Offset) {
		return
	}
	finding := Finding{Recording: recording.ID, Path: file.Path,
		Says: "DogLog does not know how the film lies beside the log."}
	if known.Offset != nil {
		finding.Says = fmt.Sprintf("DogLog has the film at %+.2f s beside the log, and here it is %+.2f s.", *known.Offset,
			*file.Offset)
	}
	if known.Offset != nil && !same(known.Offset, file.SentOffset) {
		finding.Says += " Galaxia did not send that number. Somebody set it, probably by looking at the film."
		finding.Optional = true
	}
	finding.Fix = fmt.Sprintf("Set it to %+.2f s.", *file.Offset)
	finding.Changes = []Change{{Type: "update", File: &FileRef{file.Path}, Offset: file.Offset}}
	all.find("offset", finding)
}

// details fills in what a run does not say. What it says otherwise than here may have been changed in Studio, and stays.
func (all *comparison) details(recording Recording, run Run) {
	lacks, names := Details{}, []string{}
	fill := func(name string, missing bool, set func()) {
		if missing {
			set()
			names = append(names, name)
		}
	}
	want := recording.Details
	fill("start", run.Start == "" && want.Start != "", func() { lacks.Start = want.Start })
	fill("duration", run.Duration == 0 && want.Duration != 0, func() { lacks.Duration = want.Duration })
	fill("event", run.Event == "" && want.Event != "", func() { lacks.Event = want.Event })
	fill("match", run.Match == "" && want.Match != "", func() { lacks.Match = want.Match })
	fill("team", run.Team == 0 && want.Team != 0, func() { lacks.Team = want.Team })
	fill("autonomous", run.Auto == nil && want.Auto != nil, func() { lacks.Auto = want.Auto })
	fill("teleop", run.Teleop == nil && want.Teleop != nil, func() { lacks.Teleop = want.Teleop })
	if len(names) == 0 {
		return
	}
	all.find("details", Finding{Recording: recording.ID,
		Says:    "Its run in DogLog does not say: " + strings.Join(names, ", ") + ".",
		Fix:     "Fill that in.",
		Changes: []Change{{Type: "details", Run: &RunRef{Key: recording.Run}, Details: &lacks}}})
}

// withoutRecording looks at what is in the cloud without a recording here that wants it. This computer can have been
// set up anew, so what is whole in the cloud stays there.
func (all *comparison) withoutRecording() {
	folderRuns := map[string]string{} // The run of the files in a folder; "" when there are several.
	gone := map[string][]string{}     // Paths without a file, by run.
	rows := map[string]*Row{}
	count := func(name string) *Row {
		if rows[name] == nil {
			rows[name] = &Row{Name: name, State: stateNotHere}
		}
		return rows[name]
	}
	for path_, file := range all.known {
		_, stored := all.stored[path_]
		if !stored && !all.wanted[path_] && !all.busy[path.Dir(path_)] {
			gone[file.RunID] = append(gone[file.RunID], path_)
		}
		if folder := path.Dir(path_); stored {
			if run, seen := folderRuns[folder]; seen && run != file.RunID {
				folderRuns[folder] = ""
			} else {
				folderRuns[folder] = file.RunID
			}
		}
		if folder := path.Dir(path_); !all.folders[folder] {
			count(folder).InDogLog++
		}
	}
	for path_ := range all.stored {
		if folder := path.Dir(path_); !all.folders[folder] {
			count(folder).InStorage++
		}
	}
	all.goneFiles(gone)
	for _, path_ := range sorted(all.stored) {
		if _, listed := all.known[path_]; listed || all.wanted[path_] || all.folders[path.Dir(path_)] {
			continue
		}
		finding := Finding{Path: path_, Says: "It is in the storage, DogLog does not list it, and its recording is not on " +
			"this computer."}
		if run := folderRuns[path.Dir(path_)]; run != "" && strings.HasSuffix(path_, ".wpilog") {
			finding.Fix = "Add it to the run of the files beside it."
			finding.Changes = []Change{{Type: "add", Kind: kindLog, Path: path_, Size: all.stored[path_], Run: &RunRef{ID: run}}}
		} else {
			finding.Says += " Nobody here knows which run it belongs to, or how it lies beside the log. Add it in Studio."
		}
		all.find("orphan", finding)
	}
	names := sorted(rows)
	slices.Reverse(names)
	for _, name := range names {
		all.report.Rows = append(all.report.Rows, *rows[name])
	}
}

// goneFiles takes records off DogLog's list whose files are gone and that nobody here can send again.
func (all *comparison) goneFiles(gone map[string][]string) {
	files := map[string]int{}
	for _, file := range all.known {
		files[file.RunID]++
	}
	const says = "DogLog lists it, and it is not in the storage any more, nor to be sent from here."
	for _, id := range sorted(gone) {
		paths := gone[id]
		slices.Sort(paths)
		removes := []Change{}
		for _, path_ := range paths {
			removes = append(removes, Change{Type: "remove", File: &FileRef{path_}})
		}
		// A whole run is one thing to decide. DogLog drops a run with its last file, so the removes are enough, and a film on
		// YouTube or a file that somebody added keeps it.
		run, known := all.runs[id]
		if known && strings.HasPrefix(run.Key, ownKey) && len(paths) == files[id] && !all.mixed[id] {
			all.find("gone", Finding{Path: path.Dir(paths[0]), Fix: "Take the run off DogLog's list.", Changes: removes,
				Says: fmt.Sprintf("DogLog lists a run with %d files, and none of them is in the storage any more, nor to be sent "+
					"from here.", len(paths))})
			continue
		}
		for i, path_ := range paths {
			all.find("gone", Finding{Path: path_, Says: says, Fix: "Take it off DogLog's list.", Changes: removes[i : i+1]})
		}
	}
}

// sorted gives the names in a map in a fixed order.
func sorted[T any](from map[string]T) []string {
	names := make([]string, 0, len(from))
	for name := range from {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
