package runs

import (
	"math"
	"slices"
	"strings"
	"time"
)

// The life of a run. Whatever happens to a recording, the question is the same: what should Cloud say now, what did we tell it
// last, and what does it say? A film that comes later, a second log, a smaller copy in place of a film, a corrected
// offset and a deletion are all differences between these.
//
// What people change in Studio is theirs. A value that Cloud has and that is not the one we sent stays.

// Record is what Cloud should say about a recording, or what it was told.
type Record struct {
	Key     string   `json:"key"`
	Details Details  `json:"details"`
	Files   []Stored `json:"files"`
}

// Stored is a file in the team's storage.
type Stored struct {
	Kind   Kind     `json:"kind"`
	Path   string   `json:"path"`
	Size   int64    `json:"size"`
	Camera string   `json:"camera,omitempty"`
	Offset *float64 `json:"offset,omitempty"` // Nil when it is not known (yet).
}

// Plan is what has to be done, in this order, once every wanted file is in the storage: take Unstore out of the storage, where
// a film's picture may be missing, and then send Changes to Cloud. Studio registers by itself what it finds in the storage and Cloud does not know, as a run without a name.
// So a file has to be gone from the storage before Cloud forgets it.
type Plan struct {
	Unstore []string // Paths, and only of files that we put there.
	Changes []Change
	// Gone are wanted files that somebody took out of Cloud in Studio. They are not sent, unless a person asks for it.
	Gone []string
}

// Round is what is known when somebody looks whether Cloud has to be told anything.
type Round struct {
	Was   *Record // What Cloud was seen to have after it was sent. Nil when nothing was, or when nobody remembers.
	Tried *Record // What was about to be sent the last time, written down before, in case nobody saw how it ended. Can be nil.
	Want  *Record // What should be there. Nil when a person deleted the recording.
	Have  *Listing
	// Again: a person asked to send the recording once more, so that what is gone from Cloud goes back. Otherwise what was
	// there and is not any more was taken away by somebody in Studio, and stays away.
	Again bool
}

// Changes says how to get from what Cloud was told to what it should say. Have is what Cloud lists now; when it is nil nobody
// asked, and Was is taken for it.
//
// Doing it twice does no harm. A deletion needs Was or Tried: only what we know that we put there is taken away. There is no
// change for a run as a whole, since Cloud forgets a run with its last file, and one that somebody added a film of their
// own to keeps that film.
func Changes(round Round) Plan {
	plan := round.taken()
	if round.Want == nil {
		return plan
	}
	removals := plan.Changes
	plan.Changes = nil
	target, left := round.target()
	if left { // Somebody took the whole run away.
		for _, file := range round.Want.Files {
			plan.Gone = append(plan.Gone, file.Path)
		}
		plan.Changes = removals
		return plan
	}
	inOurs := false // Whether our run has a file, also after this.
	for _, file := range round.Want.Files {
		told := round.Was.file(file.Path)
		known := round.known(file.Path)
		if known == nil {
			if told != nil && !round.Again {
				plan.Gone = append(plan.Gone, file.Path)
				continue
			}
			plan.Changes = append(plan.Changes, Add{
				Kind: file.Kind, Path: file.Path, Size: file.Size, Run: &target, Camera: file.Camera, Offset: file.Offset,
			})
			inOurs = inOurs || target.Key != ""
			continue
		}
		if known.Size != file.Size || known.Missing {
			plan.Changes = append(plan.Changes, Add{Kind: file.Kind, Path: file.Path, Size: file.Size})
		}
		if known.key == round.Want.Key {
			inOurs = true
		} else if told == nil || known.madeByStudio() {
			// Studio found the file in the storage before we told Cloud about it. Out of any other run it is not taken: there
			// somebody put it.
			if target.ID == "" || known.RunID != target.ID {
				plan.Changes = append(plan.Changes, Assign{File: FileRef{Path: file.Path}, Run: target})
			}
			inOurs = inOurs || target.Key != ""
		}
		if file.Kind == Video {
			plan.Changes = append(plan.Changes, round.filmChanges(file, known)...)
		}
	}
	if inOurs { // Otherwise the key would make a run with nothing in it.
		plan.Changes = append(plan.Changes, round.detailChanges()...)
	}
	// Last, so that the run is never without a file: Cloud would forget it, and with it what people changed.
	plan.Changes = append(plan.Changes, removals...)
	return plan
}

// taken is what we put there and is not wanted any more. Whatever a broken note says, nothing outside of our folder is touched.
func (round Round) taken() Plan {
	var plan Plan
	for _, record := range []*Record{round.Was, round.Tried} {
		if record == nil {
			continue
		}
		for _, file := range record.Files {
			if round.Want.file(file.Path) != nil || !IsOurs(file.Path) || slices.Contains(plan.Unstore, file.Path) {
				continue
			}
			plan.Unstore = append(plan.Unstore, file.Path)
			if file.Kind == Video {
				plan.Unstore = append(plan.Unstore, file.Path+".jpg")
			}
			if round.Have == nil || round.known(file.Path) != nil {
				plan.Changes = append(plan.Changes, Remove{File: FileRef{Path: file.Path}})
			}
		}
	}
	return plan
}

// target is the run that new files go into: ours, or the one that somebody moved all of ours into. left says that Cloud has
// none of the files that it had.
func (round Round) target() (target RunRef, left bool) {
	target = RunRef{Key: round.Want.Key}
	if round.Was == nil || len(round.Was.Files) == 0 || round.Have == nil || round.Again {
		return target, false
	}
	left = true
	moved := ""
	for _, file := range round.Was.Files {
		known := round.known(file.Path)
		if known == nil {
			continue
		}
		if left = false; known.key == round.Want.Key || known.madeByStudio() ||
			moved != "" && moved != known.RunID {
			return target, false
		}
		moved = known.RunID
	}
	if moved != "" {
		target = RunRef{ID: moved}
	}
	return target, left
}

// madeByStudio says whether the file is in a run that Studio made by itself when it found the file, or in none at all.
func (file *listed) madeByStudio() bool {
	if file.RunID == "" {
		return true
	}
	folder := file.Path[:strings.LastIndex(file.Path, "/")+1]
	return file.key == "video:"+file.Path || strings.HasPrefix(file.key, strings.TrimSuffix(folder, "/")+"#")
}

func (round Round) filmChanges(file Stored, known *listed) []Change {
	var told, tried Stored
	if found := round.Was.file(file.Path); found != nil {
		told = *found
	}
	if found := round.Tried.file(file.Path); found != nil {
		tried = *found
	}
	update := Update{File: FileRef{Path: file.Path}}
	if ours(known.Camera, told.Camera, tried.Camera, file.Camera) {
		update.Camera = file.Camera
	}
	if file.Offset != nil && !same(known.Offset, file.Offset) &&
		(known.Offset == nil || same(known.Offset, told.Offset) || same(known.Offset, tried.Offset)) {
		update.Offset = file.Offset
	}
	if update.Camera == "" && update.Offset == nil {
		return nil
	}
	return []Change{update}
}

func (round Round) detailChanges() []Change {
	var told, tried, known Details
	if round.Was != nil {
		told = round.Was.Details
		if round.Have == nil {
			known = told
		}
	}
	if round.Tried != nil {
		tried = round.Tried.Details
	}
	if round.Have != nil {
		for _, one := range round.Have.Runs {
			if one.Key == round.Want.Key {
				known = one.Details
			}
		}
	}
	want := round.Want.Details
	var changed Details
	// Cloud can write the same moment in another way.
	if moment(known.Start) != moment(want.Start) &&
		ours(moment(known.Start), moment(told.Start), moment(tried.Start), moment(want.Start)) {
		changed.Start = want.Start
	}
	if ours(known.Duration, told.Duration, tried.Duration, want.Duration) {
		changed.Duration = want.Duration
	}
	if ours(known.Event, told.Event, tried.Event, want.Event) {
		changed.Event = want.Event
	}
	if ours(known.Match, told.Match, tried.Match, want.Match) {
		changed.Match = want.Match
	}
	if ours(known.Team, told.Team, tried.Team, want.Team) {
		changed.Team = want.Team
	}
	changed.Auto = flag(known.Auto, told.Auto, tried.Auto, want.Auto)
	changed.Teleop = flag(known.Teleop, told.Teleop, tried.Teleop, want.Teleop)
	if changed == (Details{}) {
		return nil
	}
	return []Change{SetDetails{Run: RunRef{Key: round.Want.Key}, Details: changed}}
}

func moment(text string) string {
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at.UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	return text
}

// ours says whether a value has to be sent: it is another one than Cloud has, and what Cloud has is nothing or what we told it.
// A value can not be taken back, only changed.
func ours[T comparable](known, told, tried, want T) bool {
	var nothing T
	return want != nothing && want != known && (known == nothing || known == told || known == tried)
}

func flag(known, told, tried, want *bool) *bool {
	is := func(other *bool) bool { return other != nil && *other == *known }
	if want == nil || known != nil && (is(want) || !is(told) && !is(tried)) {
		return nil
	}
	return want
}

// same compares offsets as they are sent, in milliseconds.
func same(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return math.Abs(*a-*b) < 0.0005
}

func (record *Record) file(path string) *Stored {
	if record == nil {
		return nil
	}
	if i := slices.IndexFunc(record.Files, func(file Stored) bool { return file.Path == path }); i >= 0 {
		return &record.Files[i]
	}
	return nil
}

// listed is a file as Cloud has it, and the key of its run.
type listed struct {
	CloudFile
	key string
}

// known is what Cloud has at a path, or nil.
func (round Round) known(path string) *listed {
	if round.Have == nil {
		if told := round.Was.file(path); told != nil {
			return &listed{CloudFile{Path: path, Size: told.Size, Camera: told.Camera, Offset: told.Offset}, round.Was.Key}
		}
		return nil
	}
	for _, run := range round.Have.Runs {
		for _, file := range run.Files {
			if file.Path == path {
				file.RunID = run.ID
				return &listed{file, run.Key}
			}
		}
	}
	for _, file := range round.Have.Loose {
		if file.Path == path {
			return &listed{file, ""}
		}
	}
	return nil
}

// IsOurs says whether a path in the storage is one that Galaxia makes.
func IsOurs(path string) bool { return strings.HasPrefix(path, Root) }
