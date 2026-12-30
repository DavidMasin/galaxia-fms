package runs

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"slices"
	"testing"
)

// cloud does what DogLog's server is seen to do with changes (cloud/convex/runs.ts at 5ab1aaa): a key makes a run, a file at
// a known path is changed, what is gone is passed over, and a run without files is forgotten. careful is as their
// documentation has it instead: adding a file that is known changes its size only.
type cloud struct {
	t       *testing.T
	careful bool
	runs    map[string]*CloudRun // By key.
	files   map[string]*listed   // By path.
}

func newCloud(t *testing.T, careful bool) *cloud {
	return &cloud{t: t, careful: careful, runs: map[string]*CloudRun{}, files: map[string]*listed{}}
}

func (cloud *cloud) run(key string) *CloudRun {
	require.NotEmpty(cloud.t, key)
	if cloud.runs[key] == nil {
		cloud.runs[key] = &CloudRun{ID: "id of " + key, Key: key}
	}
	return cloud.runs[key]
}

func (cloud *cloud) set(key string, details Details) {
	run := cloud.run(key)
	for _, one := range []struct{ to, from *string }{
		{&run.Start, &details.Start}, {&run.Event, &details.Event}, {&run.Match, &details.Match},
	} {
		if *one.from != "" {
			*one.to = *one.from
		}
	}
	if details.Duration != 0 {
		run.Duration = details.Duration
	}
	if details.Team != 0 {
		run.Team = details.Team
	}
	if details.Auto != nil {
		run.Auto = details.Auto
	}
	if details.Teleop != nil {
		run.Teleop = details.Teleop
	}
}

func (cloud *cloud) apply(changes []Change) {
	for _, change := range changes {
		switch change := change.(type) {
		case Add:
			file := cloud.files[change.Path]
			known := file != nil
			if !known {
				file = &listed{CloudFile: CloudFile{Kind: change.Kind, Path: change.Path}}
				cloud.files[change.Path] = file
			}
			file.Size, file.Missing = change.Size, false
			if known && cloud.careful {
				continue
			}
			if change.Run != nil {
				file.key = cloud.run(change.Run.Key).Key
			}
			cloud.film(file, change.Camera, change.Offset)
		case Update:
			if file := cloud.files[change.File.Path]; file != nil {
				cloud.film(file, change.Camera, change.Offset)
			}
		case Assign:
			if file := cloud.files[change.File.Path]; file != nil {
				file.key = cloud.run(change.Run.Key).Key
			}
		case SetDetails:
			cloud.set(change.Run.Key, change.Details)
		case Remove:
			delete(cloud.files, change.File.Path)
		}
	}
	for key := range cloud.runs {
		if !slices.ContainsFunc(cloud.list().Runs, func(run CloudRun) bool { return run.Key == key && len(run.Files) > 0 }) {
			delete(cloud.runs, key)
		}
	}
}

func (cloud *cloud) film(file *listed, camera string, offset *float64) {
	if camera != "" {
		file.Camera = camera
	}
	if offset != nil {
		file.Offset = offset
	}
}

func (cloud *cloud) list() *Listing {
	result := &Listing{}
	for key, run := range cloud.runs {
		one := *run
		for _, file := range cloud.files {
			if file.key == key {
				one.Files = append(one.Files, file.CloudFile)
			}
		}
		// Tests move files by hand, and a run they leave empty is forgotten too.
		if len(one.Files) > 0 {
			result.Runs = append(result.Runs, one)
		}
	}
	for _, file := range cloud.files {
		if file.key == "" {
			result.Loose = append(result.Loose, file.CloudFile)
		}
	}
	return result
}

// says is what Cloud knows of a run, as a record.
func (cloud *cloud) says(key string) *Record {
	run := cloud.runs[key]
	if run == nil {
		return nil
	}
	record := &Record{Key: key, Details: run.Details}
	for _, file := range cloud.files {
		if file.key == key {
			record.Files = append(record.Files, Stored{file.Kind, file.Path, file.Size, file.Camera, file.Offset})
		}
	}
	slices.SortFunc(record.Files, func(a, b Stored) int {
		if a.Path < b.Path {
			return -1
		}
		return 1
	})
	return record
}

func number(value float64) *float64 { return &value }

func record() *Record {
	yes, no := true, false
	return &Record{
		Key: "galaxia-1", Details: Details{Start: "2026-12-29T22:16:05+02:00", Duration: 40, Event: EventEnable, Team: 5987,
			Auto: &yes, Teleop: &no},
		Files: []Stored{
			{Video, "galaxia/a/field-pc.mp4", 1000, "Field pc", number(0)},
			{Video, "galaxia/a/pi-red.mp4", 2000, "Pi red", number(-0.25)},
			{Log, "galaxia/a/x-sent.wpilog", 300, "", nil},
		},
	}
}

func (record *Record) copy() *Record {
	copied := *record
	copied.Files = slices.Clone(record.Files)
	return &copied
}

// Everything that can happen to a recording, after it was sent. In every case Cloud says afterwards what it should, whether it
// was asked first or not, and a second time there is nothing left to do.
func TestLife(t *testing.T) {
	for _, one := range []struct {
		name    string
		change  func(want *Record)
		changes []Change
		unstore []string
	}{
		{name: "nothing", change: func(want *Record) {}},
		{
			name:   "renamed, or kept", // Neither is in a record.
			change: func(want *Record) {},
		},
		{
			name: "a second log",
			change: func(want *Record) {
				want.Files = slices.Insert(want.Files, 2, Stored{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5000})
			},
			changes: []Change{Add{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5000, Run: &RunRef{Key: "galaxia-1"}}},
		},
		{
			name:    "a smaller copy",
			change:  func(want *Record) { want.Files[1].Size = 700 },
			changes: []Change{Add{Kind: Video, Path: "galaxia/a/pi-red.mp4", Size: 700}},
		},
		{
			name:   "another offset, also zero",
			change: func(want *Record) { want.Files[1].Offset = number(0) },
			changes: []Change{
				Update{File: FileRef{Path: "galaxia/a/pi-red.mp4"}, Offset: number(0)},
			},
		},
		{
			name:   "less than a millisecond",
			change: func(want *Record) { want.Files[1].Offset = number(-0.2502) },
		},
		{
			name:   "another name for a camera",
			change: func(want *Record) { want.Files[0].Camera = "Stands" },
			changes: []Change{
				Update{File: FileRef{Path: "galaxia/a/field-pc.mp4"}, Camera: "Stands"},
			},
		},
		{
			name:   "it was a practice run after all",
			change: func(want *Record) { want.Details.Event, want.Details.Match = EventPractice, "RUN3" },
			changes: []Change{
				SetDetails{Run: RunRef{Key: "galaxia-1"}, Details: Details{Event: EventPractice, Match: "RUN3"}},
			},
		},
		{
			name:    "a film left the bucket",
			change:  func(want *Record) { want.Files = want.Files[1:] },
			unstore: []string{"galaxia/a/field-pc.mp4", "galaxia/a/field-pc.mp4.jpg"},
			changes: []Change{Remove{File: FileRef{Path: "galaxia/a/field-pc.mp4"}}},
		},
	} {
		for _, asked := range []bool{true, false} {
			t.Run(one.name+map[bool]string{true: ", asked", false: ", not asked"}[asked], func(t *testing.T) {
				cloud, was := newCloud(t, true), record()
				listing := func() *Listing {
					if asked {
						return cloud.list()
					}
					return nil
				}
				cloud.apply(Changes(Round{Want: was, Have: listing()}).Changes)
				require.Equal(t, was, cloud.says("galaxia-1"))

				want := was.copy()
				one.change(want)
				slices.SortFunc(want.Files, func(a, b Stored) int { return map[bool]int{true: -1, false: 1}[a.Path < b.Path] })
				plan := Changes(Round{Was: was, Want: want, Have: listing()})
				assert.Equal(t, one.changes, plan.Changes)
				assert.Equal(t, one.unstore, plan.Unstore)
				cloud.apply(plan.Changes)
				cloud.apply(plan.Changes) // As after an answer that got lost.
				if len(one.changes) > 0 {
					assert.Equal(t, want, cloud.says("galaxia-1"))
				}
				plan = Changes(Round{Was: want, Want: want, Have: listing()})
				assert.Empty(t, plan.Changes)
				assert.Empty(t, plan.Unstore)
			})
		}
	}
}

func TestDeletedByAPerson(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	plan := Changes(Round{Was: was, Have: cloud.list()})
	assert.Len(t, plan.Unstore, 5) // With the films' pictures.
	assert.Len(t, plan.Changes, 3)
	cloud.apply(plan.Changes)
	assert.Empty(t, cloud.runs)
	assert.Empty(t, Changes(Round{Was: was, Have: cloud.list()}).Changes)

	// Somebody put a file of their own into the run. It is not ours to take.
	cloud.apply(Changes(Round{Want: was}).Changes)
	cloud.files["2026/other.mp4"] = &listed{CloudFile{Kind: Video, Path: "2026/other.mp4"}, was.Key}
	plan = Changes(Round{Was: was, Have: cloud.list()})
	assert.NotContains(t, plan.Unstore, "2026/other.mp4")
	cloud.apply(plan.Changes)
	assert.Len(t, cloud.says(was.Key).Files, 1)

	// A note that is broken takes away nothing that is not ours.
	was.Files[0].Path = "2026/other.mp4"
	plan = Changes(Round{Was: was, Have: cloud.list()})
	assert.NotContains(t, plan.Unstore, "2026/other.mp4")
	assert.Empty(t, plan.Changes)

	// Without knowing what was sent, nothing is taken away.
	assert.Equal(t, Plan{}, Changes(Round{Have: cloud.list()}))
}

// Studio lists the storage when somebody opens its page, and makes runs of what it finds, also between our upload and our word.
func TestStudioWasFirst(t *testing.T) {
	for _, careful := range []bool{true, false} {
		cloud, want := newCloud(t, careful), record()
		cloud.apply([]Change{Add{Kind: Video, Path: "galaxia/a/field-pc.mp4", Size: 1000, Run: &RunRef{Key: "video:x"}}})
		cloud.files["galaxia/a/x-sent.wpilog"] = &listed{CloudFile: CloudFile{Kind: Log, Path: "galaxia/a/x-sent.wpilog"}}
		cloud.apply(Changes(Round{Want: want, Have: cloud.list()}).Changes)
		assert.Equal(t, want, cloud.says(want.Key))
		assert.Len(t, cloud.runs, 1)
	}
}

func TestWhatPeopleChangedStays(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	no := false
	cloud.apply([]Change{
		Update{File: FileRef{Path: "galaxia/a/pi-red.mp4"}, Camera: "Broadcast", Offset: number(1.5)},
		SetDetails{Run: RunRef{Key: was.Key}, Details: Details{Event: "CAPH", Auto: &no}},
	})
	want := was.copy()
	want.Files[1].Offset, want.Files[1].Camera, want.Details.Event = number(-0.3), "Red", "Other"
	assert.Empty(t, Changes(Round{Was: was, Want: want, Have: cloud.list()}).Changes)
	// The same when nobody remembers what was sent.
	assert.Empty(t, Changes(Round{Want: want, Have: cloud.list()}).Changes)

	// What is missing is filled in, also by somebody who does not remember.
	cloud.files["galaxia/a/field-pc.mp4"].Offset = nil
	cloud.files["galaxia/a/field-pc.mp4"].Missing = true
	cloud.runs[was.Key].Team = 0
	assert.Equal(t, []Change{
		Add{Kind: Video, Path: "galaxia/a/field-pc.mp4", Size: 1000},
		Update{File: FileRef{Path: "galaxia/a/field-pc.mp4"}, Offset: number(0)},
		SetDetails{Run: RunRef{Key: was.Key}, Details: Details{Team: 5987}},
	}, Changes(Round{Want: want, Have: cloud.list()}).Changes)
}

// A run with no file must not be made: nobody would find it again, as Cloud lists files.
func TestNoEmptyRun(t *testing.T) {
	assert.Empty(t, Changes(Round{Want: &Record{Key: "galaxia-1", Details: record().Details}, Have: &Listing{}}).Changes)
}

// Somebody put our files into a run of their own in Studio.
func TestMovedByAPerson(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	for _, other := range []string{"2026/CAPH/Q18#WPILIB_1.wpilog", "galaxia-2"} {
		for _, file := range cloud.files {
			file.key = cloud.run(other).Key
		}
		delete(cloud.runs, was.Key)
		for _, again := range []bool{false, true} {
			assert.Empty(t, Changes(Round{Was: was, Want: was, Have: cloud.list(), Again: again}).Changes)
		}
		// What comes later goes to the rest, and does not make a run of its own.
		want := was.copy()
		want.Files = append(want.Files, Stored{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5})
		want.Details.Match = "RUN3"
		assert.Equal(t, []Change{
			Add{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5, Run: &RunRef{ID: "id of " + other}},
		}, Changes(Round{Was: was, Want: want, Have: cloud.list()}).Changes)
	}

	// Also when Cloud says no key of that run. Files in no run at all are nobody's choice.
	listing := cloud.list()
	require.Len(t, listing.Runs, 1)
	listing.Runs[0].Key = ""
	assert.Empty(t, Changes(Round{Was: was, Want: was, Have: listing}).Changes)
	listing = &Listing{Loose: listing.Runs[0].Files}
	assert.Len(t, Changes(Round{Was: was, Want: was, Have: listing}).Changes, len(was.Files)+1)

	// Only one of them: the rest stays, and so does our run.
	cloud = newCloud(t, false)
	cloud.apply(Changes(Round{Want: was}).Changes)
	cloud.files["galaxia/a/pi-red.mp4"].key = cloud.run("galaxia-2").Key
	want := was.copy()
	want.Details.Match = "RUN3"
	assert.Equal(t, []Change{SetDetails{Run: RunRef{Key: was.Key}, Details: Details{Match: "RUN3"}}},
		Changes(Round{Was: was, Want: want, Have: cloud.list()}).Changes)
}

func TestDeletedInStudio(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	want := was.copy()
	want.Files = append(want.Files, Stored{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5})

	delete(cloud.files, "galaxia/a/pi-red.mp4")
	plan := Changes(Round{Was: was, Want: want, Have: cloud.list()})
	assert.Equal(t, []string{"galaxia/a/pi-red.mp4"}, plan.Gone)
	assert.Empty(t, plan.Unstore)
	assert.Len(t, plan.Changes, 1) // The new log.

	// The whole run: what comes later stays away too.
	clear(cloud.files)
	clear(cloud.runs)
	plan = Changes(Round{Was: was, Want: want, Have: cloud.list()})
	assert.Len(t, plan.Gone, 4)
	assert.Empty(t, plan.Changes)

	plan = Changes(Round{Was: was, Want: want, Have: cloud.list(), Again: true})
	assert.Empty(t, plan.Gone)
	cloud.apply(plan.Changes)
	assert.Equal(t, want.Details, cloud.says(want.Key).Details)
	assert.Len(t, cloud.says(want.Key).Files, 4)

	// It was about to be sent and nobody saw it arrive: that is no deletion.
	plan = Changes(Round{Tried: want, Want: want, Have: &Listing{}})
	assert.Empty(t, plan.Gone)
	assert.Len(t, plan.Changes, 5)
}

// The program ended after it sent something and before it wrote that down.
func TestEndedInBetween(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	tried := was.copy()
	tried.Files[1].Offset, tried.Details.Match = number(-0.5), "RUN3"
	cloud.apply(Changes(Round{Was: was, Want: tried, Have: cloud.list()}).Changes)
	want := was.copy()
	want.Files[1].Offset, want.Details.Match = number(-0.7), "RUN4"
	assert.Equal(t, []Change{
		Update{File: FileRef{Path: "galaxia/a/pi-red.mp4"}, Offset: number(-0.7)},
		SetDetails{Run: RunRef{Key: was.Key}, Details: Details{Match: "RUN4"}},
	}, Changes(Round{Was: was, Tried: tried, Want: want, Have: cloud.list()}).Changes)

	// What was only tried and is not wanted any more goes too.
	assert.Len(t, Changes(Round{Tried: was, Have: cloud.list()}).Changes, 3)
}

func TestTheSameMoment(t *testing.T) {
	cloud, was := newCloud(t, false), record()
	cloud.apply(Changes(Round{Want: was}).Changes)
	cloud.runs[was.Key].Start = "2026-12-29T20:16:05.000Z"
	assert.Empty(t, Changes(Round{Was: was, Want: was, Have: cloud.list()}).Changes)
	want := was.copy()
	want.Details.Start = "2026-12-29T22:16:02+02:00"
	assert.Len(t, Changes(Round{Was: was, Want: want, Have: cloud.list()}).Changes, 1)
}
