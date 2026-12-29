package runs

import (
	"math"
	"slices"
	"strings"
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
}

// Changes says how to get from what Cloud was told to what it should say.
//
//	was   what was sent last; nil when nothing was, or when nobody knows
//	want  what should be there; nil when a person deleted the recording
//	have  what Cloud lists now; nil when nobody asked, and then was is taken for it
//
// Doing it twice does no harm. A deletion needs was: only what we know that we put there is taken away. There is no
// change for a run as a whole, since Cloud forgets a run with its last file, and one that somebody added a film of their
// own to keeps that film.
func Changes(was, want *Record, have *Listing) Plan {
	var plan Plan
	if was != nil {
		for _, file := range was.Files {
			if want == nil || want.file(file.Path) == nil {
				plan.Unstore = append(plan.Unstore, file.Path)
				if file.Kind == Video {
					plan.Unstore = append(plan.Unstore, file.Path+".jpg")
				}
				if have == nil || listedFile(have, file.Path) != nil {
					plan.Changes = append(plan.Changes, Remove{File: FileRef{Path: file.Path}})
				}
			}
		}
	}
	if want == nil {
		return plan
	}
	removals := plan.Changes
	plan.Changes = nil
	run := RunRef{Key: want.Key}
	for _, file := range want.Files {
		told := was.file(file.Path)
		var known *CloudFile
		inRun := false
		if have != nil {
			if found := listedFile(have, file.Path); found != nil {
				known, inRun = &found.CloudFile, found.key == want.Key
			}
		} else if told != nil {
			known = &CloudFile{Size: told.Size, Camera: told.Camera, Offset: told.Offset}
			inRun = was.Key == want.Key
		}
		if known == nil {
			plan.Changes = append(plan.Changes, Add{
				Kind: file.Kind, Path: file.Path, Size: file.Size, Run: &run, Camera: file.Camera, Offset: file.Offset,
			})
			continue
		}
		if known.Size != file.Size || known.Missing {
			plan.Changes = append(plan.Changes, Add{Kind: file.Kind, Path: file.Path, Size: file.Size})
		}
		if !inRun { // Studio found the file in the storage before we told Cloud about it.
			plan.Changes = append(plan.Changes, Assign{File: FileRef{Path: file.Path}, Run: run})
		}
		if file.Kind != Video {
			continue
		}
		if told == nil {
			told = &Stored{}
		}
		update := Update{File: FileRef{Path: file.Path}}
		if ours(known.Camera, told.Camera, file.Camera, "") {
			update.Camera = file.Camera
		}
		if file.Offset != nil && !same(known.Offset, file.Offset) &&
			(known.Offset == nil || told.Offset != nil && same(known.Offset, told.Offset)) {
			update.Offset = file.Offset
		}
		if update.Camera != "" || update.Offset != nil {
			plan.Changes = append(plan.Changes, update)
		}
	}
	plan.Changes = append(plan.Changes, detailChanges(was, want, have, run)...)
	// Last, so that the run is never without a file: Cloud would forget it, and with it what people changed.
	plan.Changes = append(plan.Changes, removals...)
	return plan
}

// detailChanges comes after the files were added, as a key that Cloud does not know would make a run with nothing in it.
func detailChanges(was, want *Record, have *Listing, run RunRef) []Change {
	if len(want.Files) == 0 {
		return nil
	}
	var told, known Details
	if was != nil {
		told = was.Details
		if have == nil {
			known = was.Details
		}
	}
	if have != nil {
		for _, one := range have.Runs {
			if one.Key == want.Key {
				known = one.Details
			}
		}
	}
	var changed Details
	if ours(known.Start, told.Start, want.Details.Start, "") {
		changed.Start = want.Details.Start
	}
	if ours(known.Duration, told.Duration, want.Details.Duration, 0) {
		changed.Duration = want.Details.Duration
	}
	if ours(known.Event, told.Event, want.Details.Event, "") {
		changed.Event = want.Details.Event
	}
	if ours(known.Match, told.Match, want.Details.Match, "") {
		changed.Match = want.Details.Match
	}
	if ours(known.Team, told.Team, want.Details.Team, 0) {
		changed.Team = want.Details.Team
	}
	changed.Auto = flag(known.Auto, told.Auto, want.Details.Auto)
	changed.Teleop = flag(known.Teleop, told.Teleop, want.Details.Teleop)
	if changed == (Details{}) {
		return nil
	}
	return []Change{SetDetails{Run: run, Details: changed}}
}

// ours says whether a value has to be sent: it is another one than Cloud has, and what Cloud has is nothing or what we told it.
// A value can not be taken back, only changed.
func ours[T comparable](known, told, want, nothing T) bool {
	return want != nothing && want != known && (known == nothing || known == told)
}

func flag(known, told, want *bool) *bool {
	if want == nil || known != nil && (*known == *want || told == nil || *told != *known) {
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

type listed struct {
	CloudFile
	key string
}

func listedFile(listing *Listing, path string) *listed {
	for _, run := range listing.Runs {
		for _, file := range run.Files {
			if file.Path == path {
				return &listed{file, run.Key}
			}
		}
	}
	for _, file := range listing.Loose {
		if file.Path == path {
			return &listed{file, ""}
		}
	}
	return nil
}

// IsOurs says whether a path in the storage is one that Galaxia makes.
func IsOurs(path string) bool { return strings.HasPrefix(path, Root) }
