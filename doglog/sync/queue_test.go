package dogsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// world is everything around the queue. It outlives a queue, as the storage and Cloud do when this program is killed.
type world struct {
	t          *testing.T
	folder     string
	clock      time.Time
	settings   Settings
	recordings []*pretendRecording
	storage    map[string]int64
	files      map[string]cloudFile // By path.
	runs       map[string]string    // Details by key.
	full       bool
	puts       []string
	changes    int
	made       int
	shown      map[string]State
	fail       func(what string) error // Asked before every call to the storage and to Cloud.
	// step is called between all things that are done. A test can end the program there.
	step  func()
	queue *Queue
}

type cloudFile struct {
	key, kind, camera string
	bytes             int64
	offset            *float64
}

type pretendRecording struct {
	Recording
	films   []string
	noRobot bool // The FMS has no log.
	own     bool // The robot's own log has come.
	ownLate bool
	marks   string // In the logs.
	smaller bool
	version string // Of the films.
	offset  float64
	why     string // Not to go, because.
	stays   string // One film does not, because.
}

func newWorld(t *testing.T) *world {
	world := &world{t: t, folder: filepath.Join(t.TempDir(), "queue"), storage: map[string]int64{}, runs: map[string]string{},
		clock: time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC), files: map[string]cloudFile{}, shown: map[string]State{},
		settings: Settings{On: true, Since: time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC), Name: "Pretend", Team: "one"},
		step:     func() {}}
	world.start()
	return world
}

// start starts the program, again if it ran.
func (world *world) start() {
	queue, err := New(world.folder, Parts{
		Settings: func() Settings { return world.settings },
		Recordings: func() (list []Recording) {
			for _, one := range world.recordings {
				list = append(list, one.Recording)
			}
			return list
		},
		Deleted: func(id string) bool { return world.find(id) == nil },
		Why:     func() string { return "" },
		Plan:    world.plan, Logs: world.logs, Describe: world.describe, Room: world.room, Storage: world, Cloud: world,
		Show: func(id string, state State) { world.shown[id] = state },
	})
	require.NoError(world.t, err)
	queue.now = func() time.Time { return world.clock }
	queue.store.step = func() { world.step() }
	world.queue = queue
}

func (world *world) find(id string) *pretendRecording {
	for _, one := range world.recordings {
		if one.Id == id {
			return one
		}
	}
	return nil
}

// record makes a recording that has just ended.
func (world *world) record(id string, films ...string) *pretendRecording {
	world.clock = world.clock.Add(time.Minute)
	one := &pretendRecording{Recording: Recording{Id: id, Ended: world.clock, LogsKnown: true}, films: films, offset: 3}
	for _, film := range films {
		require.NoError(world.t, os.WriteFile(world.film(id, film), []byte(id+film), 0o644))
	}
	world.recordings = append(world.recordings, one)
	return one
}

func (world *world) film(id, film string) string {
	return filepath.Join(filepath.Dir(world.folder), id+film+".mp4")
}

// settle lets the queue work until it has nothing to do.
func (world *world) settle() {
	for range 200 {
		if !world.queue.Round(context.Background()) {
			return
		}
	}
	world.t.Fatal("the queue does not come to rest")
}

func (world *world) later(by time.Duration) {
	world.clock = world.clock.Add(by)
	world.settle()
}

func (world *world) plan(_ context.Context, id string, asked bool) (Plan, error) {
	one := world.find(id)
	if one.why != "" && !asked {
		return Plan{Why: one.why}, nil
	}
	plan := Plan{Go: true, Why: one.stays}
	for _, film := range one.films {
		local := Local{Name: film, Kind: KindVideo, Path: world.film(id, film), Version: one.version}
		if one.smaller {
			local.Path, local.Make = "", func(context.Context) (string, string, error) {
				world.made++
				path := world.film(id, film) + ".small"
				return path, one.version, os.WriteFile(path, []byte("small"), 0o644)
			}
		}
		plan.Films = append(plan.Films, local)
	}
	return plan, nil
}

func (world *world) logs(_ context.Context, id, folder string, sent map[string]string) (Logs, error) {
	one := world.find(id)
	if err := world.failing("logs"); err != nil {
		return Logs{}, err
	}
	logs := Logs{More: one.ownLate && !one.own}
	names := []string{"field", "own"}
	if !one.own {
		names = names[:1]
	}
	if one.noRobot {
		return Logs{Problem: "The robot was not heard"}, nil
	}
	for _, name := range names {
		local := Local{Name: name, Kind: KindLog, Version: one.marks}
		if version, there := sent[name]; !there || version != one.marks {
			local.Path = filepath.Join(folder, name)
			if err := os.WriteFile(local.Path, []byte(name+one.marks), 0o644); err != nil {
				return Logs{}, err
			}
		}
		logs.Files = append(logs.Files, local)
	}
	return logs, nil
}

func (world *world) describe(_ context.Context, id string, files []Local) (Description, error) {
	one := world.find(id)
	details, _ := json.Marshal(map[string]string{"match": one.Mark})
	result := Description{Key: "galaxia-" + id, Details: details, Files: map[string]FileDescription{}}
	for _, file := range files {
		about := FileDescription{Path: "galaxia/" + id + "/" + file.Name}
		if file.Kind == KindVideo {
			about.Camera, about.Offset, about.Sure = file.Name, new(one.offset), true
		}
		result.Files[file.Name] = about
	}
	return result, nil
}

func (world *world) failing(what string) error {
	if world.fail == nil {
		return nil
	}
	return world.fail(what)
}

func (world *world) Put(_ context.Context, path, file string) error {
	world.step()
	if err := world.failing("put"); err != nil {
		return err
	}
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if size, ok := world.storage[path]; !ok || size != info.Size() {
		world.puts = append(world.puts, path)
	}
	world.storage[path] = info.Size()
	world.step()
	return nil
}

func (world *world) Size(_ context.Context, path string) (int64, error) {
	if size, ok := world.storage[path]; ok {
		return size, world.failing("size")
	}
	return -1, world.failing("size")
}

func (world *world) Remove(_ context.Context, path string) error {
	world.step()
	if err := world.failing("remove"); err != nil {
		return err
	}
	delete(world.storage, path)
	world.step()
	return nil
}

func (world *world) Tidy(context.Context, func(string) bool) error { return nil }

func (world *world) room(context.Context, string, int64) error {
	if world.full {
		return fmt.Errorf("%w: The storage is full, so the films stay on this computer", ErrStays)
	}
	return nil
}

func (world *world) Change(_ context.Context, change Change) (Outcome, error) {
	world.step()
	if err := world.failing("change"); err != nil {
		return Outcome{}, err
	}
	world.changes++
	there := func(file RecordFile) bool { return world.files[file.Path].key != "" }
	left := change.Was != nil && !change.Again && !slices.ContainsFunc(change.Was.Files, there)
	outcome, wanted := Outcome{}, map[string]bool{}
	if change.Want != nil {
		for _, file := range change.Want.Files {
			wanted[file.Path] = true
			old := world.files[file.Path]
			if old.key == "" && (left || !change.Again && change.Was.file(file.Path) != nil) {
				outcome.Gone = append(outcome.Gone, file.Path)
				continue
			}
			assert.Contains(world.t, world.storage, file.Path, "a file must be there before Cloud hears of it")
			offset := file.Offset
			if old.offset != nil && !slices.ContainsFunc([]*Record{change.Was, change.Tried}, func(record *Record) bool {
				told := record.file(file.Path)
				return told != nil && told.Offset != nil && *told.Offset == *old.offset
			}) {
				offset = old.offset // Somebody moved the film in Studio.
			}
			world.files[file.Path] = cloudFile{change.Want.Key, file.Kind, file.Camera, file.Bytes, offset}
			world.runs[change.Want.Key], outcome.Id = string(change.Want.Details), "id-of-"+change.Want.Key
		}
	}
	for _, record := range []*Record{change.Was, change.Tried} {
		if record == nil {
			continue
		}
		for _, file := range record.Files {
			if !wanted[file.Path] {
				assert.NotContains(world.t, world.storage, file.Path, "Studio would find it again")
				world.deleteInCloud(file.Path)
			}
		}
	}
	world.step()
	return outcome, nil
}

// deleteInCloud forgets a file, and a run with its last one.
func (world *world) deleteInCloud(path string) {
	key := world.files[path].key
	delete(world.files, path)
	for _, file := range world.files {
		if file.key == key {
			return
		}
	}
	delete(world.runs, key)
}

// deleteInStudio is what a person does there: the file goes from both.
func (world *world) deleteInStudio(paths ...string) {
	for _, path := range paths {
		world.deleteInCloud(path)
		delete(world.storage, path)
	}
}

func (world *world) paths() []string { return slices.Sorted(maps.Keys(world.files)) }

func TestARecordingBecomesARunWithItsLogAndFilms(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi", "pc")
	world.settle()
	assert.Equal(t, []string{"galaxia/one/field", "galaxia/one/pc", "galaxia/one/pi"}, world.paths())
	assert.Equal(t, 1, world.changes, "the log and all films together")
	assert.InDelta(t, 3, *world.files["galaxia/one/pi"].offset, 0)
	assert.Nil(t, world.files["galaxia/one/field"].offset)
	assert.Equal(t, `{"match":""}`, world.runs["galaxia-one"])
	state := world.shown["one"]
	assert.Equal(t, []string{StateRegistered, "galaxia-one", "id-of-galaxia-one", ""},
		[]string{state.State, state.Run, state.Id, state.Problem})
	assert.Equal(t, Status{Connected: true, Storage: "Pretend"}, world.queue.Status())

	// Nothing more happens, also not after a new start.
	world.start()
	world.later(time.Hour)
	assert.Equal(t, 1, world.changes)
	assert.Len(t, world.puts, 3)
}

// The program can be killed between any two things that it does. Afterwards everything is there, and once.
func TestKilledAnywhere(t *testing.T) {
	type killed struct{}
	run := func(world *world, steps int) (ended bool) {
		left := steps
		world.step = func() {
			if left--; left == 0 {
				panic(killed{})
			}
		}
		defer func() {
			if reason := recover(); reason != nil {
				if _, ok := reason.(killed); !ok {
					panic(reason)
				}
			}
			world.step = func() {}
		}()
		world.settle()
		return true
	}
	for _, takeOut := range []bool{false, true} {
		for steps := 1; ; steps++ {
			require.Less(t, steps, 200)
			world := newWorld(t)
			world.record("one", "pi", "pc").smaller = true
			world.record("two", "pi")
			if takeOut {
				world.settle()
				world.recordings = world.recordings[1:]
				require.NoError(t, world.queue.Deleted("one"))
			}
			ended := run(world, steps)
			world.start()
			world.settle()
			wanted := []string{"galaxia/one/field", "galaxia/one/pc", "galaxia/one/pi", "galaxia/two/field", "galaxia/two/pi"}
			if takeOut {
				wanted = wanted[3:]
				assert.NotContains(t, world.runs, "galaxia-one")
				assert.Len(t, world.queue.Entries(), 1)
			}
			require.Equal(t, wanted, world.paths(), "killed at step %d", steps)
			assert.Equal(t, wanted, slices.Sorted(maps.Keys(world.storage)), "nothing forgotten in the storage")
			for path, file := range world.files {
				assert.Equal(t, world.storage[path], file.bytes)
			}
			for _, entry := range world.queue.Entries() {
				assert.Equal(t, StateRegistered, entry.State)
			}
			assert.Len(t, world.puts, 5, "nothing is copied twice")
			if ended {
				break
			}
		}
	}
}

func TestNothingLeavesBeforeItIsConnected(t *testing.T) {
	world := newWorld(t)
	world.settings = Settings{}
	world.fail = func(what string) error { t.Errorf("%s was asked", what); return nil }
	world.record("before", "pi")
	world.later(time.Hour)
	assert.Equal(t, Status{}, world.queue.Status())
	assert.ErrorIs(t, world.queue.Add("before"), ErrNotConnected)
	assert.Empty(t, world.shown)

	world.fail = nil
	world.settings = Settings{On: true, Paused: true, Team: "one", Since: world.clock}
	world.settle()
	world.record("paused", "pi")
	world.later(time.Hour)
	assert.Empty(t, world.puts)
	assert.Equal(t, 1, world.queue.Status().Waiting)
	world.settings.Paused = false
	world.settle()
	assert.Equal(t, []string{"galaxia/paused/field", "galaxia/paused/pi"}, world.paths(), "not the one from before")

	// Off, and on again: what was made in between stays here, until somebody asks for it.
	world.settings.On = false
	world.settle()
	world.record("off", "pi")
	world.settle()
	world.clock = world.clock.Add(time.Second)
	world.settings.On, world.settings.Since = true, world.clock
	world.settle()
	assert.Len(t, world.runs, 1)
	require.NoError(t, world.queue.Add("off"))
	world.settle()
	assert.Len(t, world.runs, 2)
	assert.ErrorIs(t, world.queue.Add("never"), ErrNoRecording)
}

func TestHoursWithoutInternet(t *testing.T) {
	world := newWorld(t)
	asked := 0
	world.fail = func(string) error { asked++; return fmt.Errorf("%w: The storage does not answer", ErrLater) }
	for i := range 40 {
		world.record(fmt.Sprintf("e%02d", i), "pi")
		world.settle()
	}
	for range 3 * 60 {
		world.later(time.Minute)
	}
	assert.Less(t, asked, 120, "it does not ask all the time")
	status := world.queue.Status()
	assert.Equal(t, 40, status.Waiting)
	assert.Equal(t, "The storage does not answer", status.Problem)
	assert.Equal(t, StateWaiting, world.shown["e39"].State)
	world.fail = nil
	world.later(laterMost)
	assert.Len(t, world.runs, 40)
	assert.Len(t, world.files, 80)
	assert.Equal(t, "galaxia/e39/field", world.puts[0], "the newest first")
	assert.Empty(t, world.queue.Status().Problem)
}

func TestOneWithAProblemDoesNotStopTheOthers(t *testing.T) {
	world := newWorld(t)
	world.record("good", "pi")
	world.record("bad", "pi")
	refuse := true
	world.fail = func(what string) error {
		if what == "change" && refuse && world.storage["galaxia/bad/pi"] > 0 &&
			world.storage["galaxia/good/pi"] == 0 {
			return errors.New("DogLog refuses the field \"camera\" (https://api.example/x?signature=SECRET)")
		}
		return nil
	}
	world.settle()
	assert.Contains(t, world.runs, "galaxia-good")
	assert.Equal(t, StateProblem, world.shown["bad"].State)
	assert.Contains(t, world.shown["bad"].Problem, "camera")
	assert.NotContains(t, world.shown["bad"].Problem, "SECRET")
	assert.Equal(t, 1, world.queue.Status().Failed)
	refuse = false
	world.later(problemFirst)
	assert.Contains(t, world.runs, "galaxia-bad")
}

func TestARefusedKeyWaitsForAPerson(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi")
	world.fail = func(string) error { return fmt.Errorf("%w: DogLog does not take the key", ErrDenied) }
	world.settle()
	assert.Equal(t, "DogLog does not take the key", world.queue.Status().Problem)
	world.fail = nil
	world.settle()
	assert.Empty(t, world.runs, "not at once")
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.runs, 1)
}

func TestLogsThatComeLate(t *testing.T) {
	world := newWorld(t)
	// The FMS is away: the films go after a while, and the log when it is known.
	one := world.record("one", "pi")
	one.LogsKnown = false
	world.settle()
	assert.Empty(t, world.puts)
	assert.Equal(t, StateWaiting, world.shown["one"].State)
	world.later(logPatience)
	assert.Equal(t, []string{"galaxia/one/pi"}, world.paths())
	assert.Equal(t, StateRegistered, world.shown["one"].State)
	assert.NotEmpty(t, world.shown["one"].Problem)
	one.LogsKnown, one.Mark, one.ownLate, one.offset = true, "log", true, 2.5
	world.settle()
	assert.Equal(t, []string{"galaxia/one/field", "galaxia/one/pi"}, world.paths())
	assert.InDelta(t, 2.5, *world.files["galaxia/one/pi"].offset, 0, "the film lies on the log as it is now")
	assert.Empty(t, world.shown["one"].Problem)
	// Then the robot's own.
	world.later(time.Hour)
	assert.Len(t, world.files, 2)
	one.own = true
	world.later(lateLogMost)
	assert.Len(t, world.files, 3)
	assert.Len(t, world.puts, 3)
	assert.Nil(t, world.queue.Entries()[0].Due)

	// No robot at all, and no camera at all.
	world.record("film only", "pi").noRobot = true
	world.record("log only")
	world.settle()
	assert.Contains(t, world.files, "galaxia/film only/pi")
	assert.Contains(t, world.files, "galaxia/log only/field")
	assert.Equal(t, "The robot was not heard", world.shown["film only"].Problem)
	// Neither.
	world.record("nothing").noRobot = true
	world.settle()
	assert.Equal(t, StateOff, world.shown["nothing"].State)
}

func TestAnFmsThatIsGoneDoesNotHoldTheFilmsForever(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi")
	world.fail = func(what string) error {
		if what == "logs" {
			return fmt.Errorf("%w: The FMS does not answer", ErrNotYet)
		}
		return nil
	}
	world.settle()
	assert.Empty(t, world.files)
	world.later(logPatience)
	assert.Equal(t, []string{"galaxia/one/pi"}, world.paths())
	world.fail = nil
	world.later(lateLogMost)
	assert.Len(t, world.files, 2)
}

func TestChangesAreToldAndNoMore(t *testing.T) {
	world := newWorld(t)
	one := world.record("one", "pi")
	world.settle()
	one.Mark, one.offset = "Renamed", 3.25
	world.settle()
	assert.Equal(t, `{"match":"Renamed"}`, world.runs["galaxia-one"])
	assert.InDelta(t, 3.25, *world.files["galaxia/one/pi"].offset, 0)
	assert.Equal(t, 2, world.changes)
	assert.Len(t, world.puts, 2)
	one.offset = 3.5
	world.settle()
	assert.InDelta(t, 3.25, *world.files["galaxia/one/pi"].offset, 0, "nobody said that it changed")
	world.queue.Again("one")
	world.queue.Again("never")
	world.settle()
	assert.InDelta(t, 3.5, *world.files["galaxia/one/pi"].offset, 0)

	// A mark that is added later goes into the log, which goes to the same place.
	one.marks = "good"
	world.queue.Again("one")
	world.settle()
	assert.Equal(t, int64(len("fieldgood")), world.files["galaxia/one/field"].bytes)
	assert.Len(t, world.puts, 3)
	assert.Len(t, world.files, 2)

	// Somebody tidied the storage. Asking puts back what is missing, and only that.
	delete(world.storage, "galaxia/one/pi")
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Contains(t, world.storage, "galaxia/one/pi")
	assert.Len(t, world.puts, 4)
}

func TestWhatDoesNotGo(t *testing.T) {
	world := newWorld(t)
	one := world.record("one", "pi")
	one.why = "Shorter than 5 seconds"
	world.settle()
	assert.Equal(t, []string{StateOff, one.why}, []string{world.shown["one"].State, world.shown["one"].Problem})
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 2)
	one.Mark = "changed" // The rule does not take away what is there.
	world.settle()
	assert.Len(t, world.files, 2)

	require.NoError(t, world.queue.TakeOut("one", "To make room in the storage"))
	world.settle()
	assert.Equal(t, []string{"galaxia/one/field"}, world.paths(), "the log stays")
	assert.Len(t, world.storage, 1)
	assert.Equal(t, []string{StateRegistered, "To make room in the storage"},
		[]string{world.shown["one"].State, world.shown["one"].Problem})
	one.Mark = "again"
	world.later(24 * time.Hour)
	assert.Len(t, world.files, 1, "it is not sent again by itself")
	assert.Equal(t, "To make room in the storage", world.shown["one"].Problem)
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 2)
}

func TestOneFilmStays(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi").stays = "The film of pc could not be blurred"
	world.settle()
	assert.Equal(t, State{State: StateRegistered, Run: "galaxia-one", Id: "id-of-galaxia-one",
		Problem: "The film of pc could not be blurred", At: world.clock}, world.shown["one"])
}

func TestAFullStorageGetsTheLogsAlone(t *testing.T) {
	world := newWorld(t)
	world.full = true
	world.record("one", "pi")
	world.settle()
	assert.Equal(t, []string{"galaxia/one/field"}, world.paths())
	assert.Equal(t, State{State: StateRegistered, Run: "galaxia-one", Id: "id-of-galaxia-one",
		Problem: "The storage is full, so the films stay on this computer", At: world.clock}, world.shown["one"])
	world.record("no log", "pi").noRobot = true
	world.settle()
	assert.Equal(t, StateOff, world.shown["no log"].State)
	assert.Len(t, world.storage, 1)
	world.full = false
	world.later(24 * time.Hour)
	assert.Len(t, world.files, 1)
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 2)
}

func TestDeletedInStudioStaysDeleted(t *testing.T) {
	world := newWorld(t)
	one := world.record("one", "pi", "pc")
	one.ownLate = true
	world.settle()
	// One film. It stays away whatever happens to the recording, until somebody sends it again.
	world.deleteInStudio("galaxia/one/pc")
	one.Mark = "Renamed"
	world.settle()
	assert.Equal(t, []string{"galaxia/one/field", "galaxia/one/pi"}, world.paths())
	assert.Equal(t, StateRegistered, world.shown["one"].State)
	assert.Contains(t, world.shown["one"].Problem, "A part of it was deleted in DogLog Studio")
	one.Mark = "Kept"
	world.queue.Again("one")
	world.start()
	world.later(2 * time.Minute)
	assert.Len(t, world.puts, 3)
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 3)
	assert.Empty(t, world.shown["one"].Problem)

	// All of it. The robot's own log, which comes later, does not bring it back, and leaves nothing in the storage.
	world.deleteInStudio(world.paths()...)
	one.own = true
	world.later(lateLogMost)
	assert.Empty(t, world.files)
	assert.Empty(t, world.runs)
	assert.Empty(t, world.storage)
	assert.Equal(t, StateOff, world.shown["one"].State)
	assert.Contains(t, world.shown["one"].Problem, "It was deleted in DogLog Studio")
	puts := len(world.puts)
	one.Mark = "Renamed again"
	world.later(24 * time.Hour)
	assert.Empty(t, world.storage)
	assert.Len(t, world.puts, puts)
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 4)
	assert.Len(t, world.storage, 4)
	assert.Equal(t, StateRegistered, world.shown["one"].State)
	assert.Empty(t, world.shown["one"].Problem)
}

// Cloud did as it was told and nobody saw it. What it has then is not taken for something that a person changed.
func TestAnAnswerThatNeverCame(t *testing.T) {
	world := newWorld(t)
	one := world.record("one", "pi")
	world.settle()
	one.offset = 4
	world.queue.Again("one")
	func() {
		defer func() { recover() }()
		steps := 0
		world.step = func() {
			if world.changes == 2 {
				if steps++; steps == 1 {
					panic("killed")
				}
			}
		}
		world.settle()
	}()
	world.step = func() {}
	assert.InDelta(t, 4, *world.files["galaxia/one/pi"].offset, 0)
	one.offset = 5
	world.start()
	world.settle()
	assert.InDelta(t, 5, *world.files["galaxia/one/pi"].offset, 0)

	// And what a person changed stays.
	moved := world.files["galaxia/one/pi"]
	moved.offset = new(7.0)
	world.files["galaxia/one/pi"] = moved
	one.offset = 6
	world.queue.Again("one")
	world.settle()
	assert.InDelta(t, 7, *world.files["galaxia/one/pi"].offset, 0)
}

func TestAFilmThatWasMadeAnew(t *testing.T) {
	world := newWorld(t)
	one := world.record("one", "pi")
	world.settle()
	one.version = "2"
	require.NoError(t, os.WriteFile(world.film("one", "pi"), []byte("with more of it blurred"), 0o644))
	world.queue.Again("one")
	world.settle()
	assert.Len(t, world.puts, 2, "nothing is replaced by itself")
	assert.Contains(t, world.shown["one"].Problem, "made anew")
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.puts, 3)
	assert.Equal(t, int64(len("with more of it blurred")), world.files["galaxia/one/pi"].bytes)
	assert.Empty(t, world.shown["one"].Problem)
}

func TestDeletedHere(t *testing.T) {
	world := newWorld(t)
	world.record("room", "pi")
	world.record("person", "pi")
	world.settle()
	world.recordings = nil
	require.NoError(t, world.queue.Deleted("person"))
	world.fail = func(string) error { return fmt.Errorf("%w: No internet", ErrLater) }
	world.settle()
	assert.Len(t, world.files, 4)
	world.fail = nil
	world.start()
	world.later(laterMost)
	assert.Equal(t, []string{"galaxia/room/field", "galaxia/room/pi"}, world.paths(), "making room changes nothing in DogLog")
	assert.Len(t, world.queue.Entries(), 1)
	require.NoError(t, world.queue.Deleted("never sent"))

	// Before it was sent.
	world.fail = func(what string) error {
		if what == "change" {
			return fmt.Errorf("%w: No internet", ErrLater)
		}
		return nil
	}
	world.record("half", "pi")
	world.settle()
	assert.Contains(t, world.storage, "galaxia/half/pi")
	world.recordings = nil
	world.fail = nil
	world.later(laterMost)
	assert.NotContains(t, world.storage, "galaxia/half/pi")
	assert.Len(t, world.queue.Entries(), 1)
}

// The budget asks for the oldest recordings, and a person can have deleted just those.
func TestNothingTakesBackAPersonsDelete(t *testing.T) {
	world := newWorld(t)
	world.record("old", "pi")
	world.settle()
	require.NoError(t, world.queue.Deleted("old"))
	world.recordings = nil
	require.NoError(t, world.queue.TakeOut("old", "To make room"))
	world.queue.gone("old") // It was missed before the Delete was told.
	world.settle()
	assert.Empty(t, world.storage)
	assert.Empty(t, world.files)
	assert.Empty(t, world.queue.Entries())

	// The program ends after the recording was deleted and before anybody could say so.
	world.record("cut off", "pi")
	world.record("not yet", "pi")
	world.settle()
	require.NoError(t, world.queue.Deleting("cut off", true))
	require.NoError(t, world.queue.Deleting("not yet", true))
	require.NoError(t, world.queue.Deleting("never sent", true))
	world.recordings = world.recordings[1:]
	world.start()
	world.settle()
	assert.Equal(t, []string{"galaxia/not yet/field", "galaxia/not yet/pi"}, world.paths())
	world.recordings = nil // The other one was not deleted then, but later to make room.
	world.settle()
	assert.Len(t, world.files, 2)
}

func TestAFilmThatIsGoneDoesNotHoldBackTheOthers(t *testing.T) {
	world := newWorld(t)
	world.record("one", "a", "b", "c")
	world.fail = func(what string) error {
		if what == "put" && len(world.puts) == 2 {
			world.fail = nil
			return fmt.Errorf("film b: %w", os.ErrNotExist)
		}
		return nil
	}
	world.settle()
	assert.Equal(t, []string{"galaxia/one/a", "galaxia/one/c", "galaxia/one/field"}, world.paths())
	assert.Equal(t, StateRegistered, world.shown["one"].State)
	assert.Contains(t, world.shown["one"].Problem, "A film is not on this computer any more")
}

func TestAnotherStorage(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi")
	world.settle()
	world.files, world.storage, world.runs = map[string]cloudFile{}, map[string]int64{}, map[string]string{}
	world.settings.Team, world.settings.Since = "two", world.clock
	world.later(time.Hour)
	assert.Empty(t, world.files, "old ones do not go to a new storage by themselves")
	world.record("two", "pi")
	world.settle()
	assert.Len(t, world.files, 2)
	require.NoError(t, world.queue.Add("one"))
	world.settle()
	assert.Len(t, world.files, 4)
}

func TestAPauseEndsWhatIsGoingOn(t *testing.T) {
	world := newWorld(t)
	world.queue.parts.Storage = slowStorage{world}
	world.record("one", "pi")
	done := make(chan bool)
	go func() { done <- world.queue.Round(context.Background()) }()
	require.Eventually(t, func() bool { return world.queue.Status().Waiting == 1 }, 5*time.Second, time.Millisecond)
	require.NoError(t, world.queue.TakeOut("one", "Not this one"))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on")
	}
	world.queue.parts.Storage = world
	world.settle()
	assert.Equal(t, "Not this one", world.shown["one"].Problem)
}

type slowStorage struct{ *world }

func (slowStorage) Put(ctx context.Context, _, _ string) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestADamagedListIsLeftOut(t *testing.T) {
	world := newWorld(t)
	world.record("one", "pi")
	world.settle()
	paths, _ := filepath.Glob(filepath.Join(world.folder, "one-*.json"))
	require.Len(t, paths, 1)
	require.NoError(t, os.WriteFile(paths[0], []byte("{"), 0o644))
	world.start()
	world.settle()
	assert.Len(t, world.files, 2)
	assert.Len(t, world.puts, 2, "the storage has them already")
	assert.Equal(t, StateRegistered, world.shown["one"].State)
}

func TestFileNames(t *testing.T) {
	assert.NotEqual(t, fileName("a b"), fileName("a-b"))
	assert.Less(t, len(fileName(strings.Repeat("אב", 80))), 80)
}
