package doglog

import (
	"math"
	"net/url"
	"strings"
	"time"
)

// Listing is what Cloud knows of the team's runs and files at one moment.
type Listing struct {
	Runs  []Run
	Loose []File // in no run

	runByID, runByKey    map[string]int
	fileByID, fileByPath map[string]*File
	youtube              map[string][]*File
}

type Run struct {
	ID  string `json:"id"`
	Key string `json:"key,omitempty"`
	Details
	Files []File `json:"-"`
}

type File struct {
	ID      string   `json:"id"`
	RunID   string   `json:"runId,omitempty"`
	Kind    Kind     `json:"kind"`
	Path    string   `json:"path,omitempty"`
	Size    int64    `json:"size,omitempty"`
	Camera  string   `json:"camera,omitempty"`
	Offset  *float64 `json:"offset,omitempty"`
	YouTube string   `json:"youtube,omitempty"`
	Missing bool     `json:"missing,omitempty"` // the storage did not have it when Studio last looked
}

// NewListing matches files to runs by the run's ID. A file may name a run that is not among the runs; it gets one with
// nothing but the ID, so that no file is lost. What comes twice counts as it was the last time.
func NewListing(runs []Run, files []File) *Listing {
	l := &Listing{
		runByID: map[string]int{}, runByKey: map[string]int{},
		fileByID: map[string]*File{}, fileByPath: map[string]*File{}, youtube: map[string][]*File{},
	}
	addRun := func(run Run) {
		run.Files = nil
		if at, ok := l.runByID[run.ID]; ok {
			l.Runs[at] = run
			return
		}
		l.runByID[run.ID] = len(l.Runs)
		l.Runs = append(l.Runs, run)
	}
	for _, run := range runs {
		addRun(run)
	}
	last := map[string]int{}
	for i, file := range files {
		last[file.ID] = i
	}
	for i, file := range files {
		if last[file.ID] != i {
			continue
		}
		if file.RunID == "" {
			l.Loose = append(l.Loose, file)
			continue
		}
		if _, ok := l.runByID[file.RunID]; !ok {
			addRun(Run{ID: file.RunID})
		}
		run := &l.Runs[l.runByID[file.RunID]]
		run.Files = append(run.Files, file)
	}

	// Only now, because a slice that grows moves what is in it.
	for i := range l.Runs {
		if l.Runs[i].Key != "" {
			l.runByKey[l.Runs[i].Key] = i
		}
		for j := range l.Runs[i].Files {
			l.index(&l.Runs[i].Files[j])
		}
	}
	for i := range l.Loose {
		l.index(&l.Loose[i])
	}
	return l
}

func (l *Listing) index(file *File) {
	l.fileByID[file.ID] = file
	if file.Path != "" {
		l.fileByPath[file.Path] = file
	}
	if file.YouTube != "" {
		id := youtubeID(file.YouTube)
		l.youtube[id] = append(l.youtube[id], file)
	}
}

// Run is nil when Cloud lists no such run. Cloud lists files with their runs, so a run without files may well exist.
func (l *Listing) Run(ref RunRef) *Run {
	at, ok := l.runByID[ref.ID]
	if ref.ID == "" {
		at, ok = l.runByKey[ref.Key]
	}
	if !ok {
		return nil
	}
	return &l.Runs[at]
}

// File is nil when Cloud does not know the file.
func (l *Listing) File(ref FileRef) *File {
	if ref.ID != "" {
		return l.fileByID[ref.ID]
	}
	return l.fileByPath[ref.Path]
}

// Has says whether Cloud is already as the change wants it: every field that the change gives. When in doubt it says no,
// since sending a change again does no harm. The exception is a YouTube video without a path: a second one could not be
// told from the first, so the link in the right run is enough.
func (l *Listing) Has(change Change) bool {
	switch c := change.(type) {
	case Add:
		if c.Path == "" {
			for _, file := range l.youtube[youtubeID(c.YouTube)] {
				if l.inRun(file, c.Run) {
					return true
				}
			}
			return false
		}
		file := l.File(FileRef{Path: c.Path})
		return file != nil && file.Kind == c.Kind && (c.Size == 0 || file.Size == c.Size) && l.inRun(file, c.Run) &&
			(c.Camera == "" || file.Camera == c.Camera) && sameOffset(c.Offset, file.Offset) &&
			(c.YouTube == "" || youtubeID(file.YouTube) == youtubeID(c.YouTube)) &&
			(c.Details == nil || l.described(RunRef{ID: file.RunID}, *c.Details))
	case Update:
		file := l.File(c.File)
		return file != nil && (c.Camera == "" || file.Camera == c.Camera) && sameOffset(c.Offset, file.Offset) &&
			(c.YouTube == "" || youtubeID(file.YouTube) == youtubeID(c.YouTube))
	case SetDetails:
		return l.described(c.Run, c.Details)
	case Move:
		file := l.File(FileRef{Path: c.To})
		return file != nil && l.File(FileRef{Path: c.From}) == nil && l.inRun(file, c.Run)
	case Assign:
		file := l.File(c.File)
		return file != nil && l.inRun(file, &c.Run)
	case Remove:
		return l.File(c.File) == nil
	case RemoveRun:
		return l.Run(RunRef{ID: c.ID}) == nil
	}
	return false
}

func (l *Listing) inRun(file *File, ref *RunRef) bool {
	if ref == nil {
		return true
	}
	run := l.Run(*ref)
	return run != nil && run.ID == file.RunID
}

func (l *Listing) described(ref RunRef, want Details) bool {
	run := l.Run(ref)
	if run == nil {
		return false
	}
	have := run.Details
	return (want.Start == "" || sameTime(want.Start, have.Start)) &&
		(want.Duration == 0 || near(want.Duration, have.Duration)) &&
		(want.Event == "" || want.Event == have.Event) &&
		(want.Match == "" || want.Match == have.Match) &&
		(want.Team == 0 || want.Team == have.Team) &&
		sameBool(want.Auto, have.Auto) && sameBool(want.Teleop, have.Teleop)
}

func sameOffset(want, have *float64) bool {
	return want == nil || (have != nil && near(*want, *have))
}

func sameBool(want, have *bool) bool {
	return want == nil || (have != nil && *want == *have)
}

// near forgives a rounding to thousandths, which no one sees in a film.
func near(a, b float64) bool { return math.Abs(a-b) <= 0.001 }

// sameTime compares the moments, since Cloud may write a time in another zone than it was given in.
func sameTime(a, b string) bool {
	if a == b {
		return true
	}
	at, err := time.Parse(time.RFC3339, a)
	if err != nil {
		return false
	}
	bt, err := time.Parse(time.RFC3339, b)
	return err == nil && at.Sub(bt).Abs() < time.Second
}

// youtubeID takes the video's ID out of the ways to write a link, so that Cloud may keep it in another way.
func youtubeID(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Host == "" {
		return link
	}
	if v := u.Query().Get("v"); v != "" {
		return v
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	return parts[len(parts)-1]
}
