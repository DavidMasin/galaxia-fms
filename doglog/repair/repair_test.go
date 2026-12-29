package repair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func at[T any](value T) *T { return &value }

// world is a pretend DogLog, a pretend storage and a pretend computer with recordings. Its DogLog does with changes
// what DogLog's own code does: a request is applied whole or not at all, and a run goes with its last file.
type world struct {
	mutex      sync.Mutex
	runs       map[string]Run
	files      map[string]File
	objects    map[string]int64
	recordings map[string]*Recording
	next       int
	applied    []Change
	requests   int
	refuse     string // A path that DogLog does not take.
	lost       int    // So many answers are lost after the changes were made.
	offline    bool
	sent       []string
	arrives    bool // What is sent arrives at once.
	problem    string
	busy       string
	room       int64
}

func newWorld() *world {
	return &world{runs: map[string]Run{}, files: map[string]File{}, objects: map[string]int64{},
		recordings: map[string]*Recording{}, arrives: true, room: -1}
}

func (w *world) Runs(context.Context) (Listing, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if w.offline {
		return Listing{}, errors.New("no internet")
	}
	listing := Listing{}
	for _, id := range sorted(w.runs) {
		listing.Runs = append(listing.Runs, w.runs[id])
	}
	for _, name := range sorted(w.files) {
		listing.Files = append(listing.Files, w.files[name])
	}
	return listing, nil
}

func (w *world) resolve(ref *RunRef) string {
	if ref == nil || ref.ID != "" {
		if ref != nil {
			return ref.ID
		}
		return ""
	}
	for id, run := range w.runs {
		if run.Key == ref.Key {
			return id
		}
	}
	w.next++
	id := fmt.Sprintf("r%d", w.next)
	w.runs[id] = Run{ID: id, Key: ref.Key}
	return id
}

func (w *world) detail(id string, details *Details) {
	if details == nil || id == "" {
		return
	}
	run := w.runs[id]
	data, _ := json.Marshal(details)
	_ = json.Unmarshal(data, &run.Details)
	w.runs[id] = run
}

func (w *world) Apply(_ context.Context, changes []Change) error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.requests++
	if w.offline {
		return errors.New("no internet")
	}
	for _, change := range changes {
		if w.refuse != "" && (change.Path == w.refuse || change.File != nil && change.File.Path == w.refuse) {
			return errors.New("invalid path: " + w.refuse)
		}
	}
	for _, change := range changes {
		w.applied = append(w.applied, change)
		switch change.Type {
		case "add":
			file, there := w.files[change.Path]
			if !there {
				w.next++
				file = File{ID: fmt.Sprintf("f%d", w.next), Kind: change.Kind, Path: change.Path}
			}
			file.Size, file.Missing = change.Size, false
			if run := w.resolve(change.Run); run != "" {
				file.RunID = run
			}
			if change.Camera != "" {
				file.Camera = change.Camera
			}
			if change.Offset != nil {
				file.Offset = change.Offset
			}
			w.files[change.Path] = file
			w.detail(file.RunID, change.Details)
		case "update":
			if file, there := w.files[change.File.Path]; there {
				if change.Camera != "" {
					file.Camera = change.Camera
				}
				if change.Offset != nil {
					file.Offset = change.Offset
				}
				w.files[change.File.Path] = file
			}
		case "assign":
			if file, there := w.files[change.File.Path]; there {
				file.RunID = w.resolve(change.Run)
				w.files[change.File.Path] = file
			}
		case "details":
			w.detail(w.resolve(change.Run), change.Details)
		case "remove":
			delete(w.files, change.File.Path)
		default:
			return errors.New("not a change this makes: " + change.Type)
		}
	}
	for id := range w.runs {
		used := false
		for _, file := range w.files {
			used = used || file.RunID == id
		}
		if !used {
			delete(w.runs, id)
		}
	}
	if w.lost > 0 {
		w.lost--
		return errors.New("no answer came")
	}
	return nil
}

func (w *world) List(context.Context) ([]Object, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	objects := []Object{}
	for _, name := range sorted(w.objects) {
		objects = append(objects, Object{name, w.objects[name]})
	}
	return objects, nil
}

func (w *world) Ours(_ context.Context, name string) (bool, error) {
	return !strings.Contains(name, "stranger"), nil
}

func (w *world) Recordings(context.Context) ([]Recording, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	recordings := []Recording{}
	for _, id := range sorted(w.recordings) {
		recordings = append(recordings, *w.recordings[id])
	}
	return recordings, nil
}

func (w *world) Send(_ context.Context, id string) error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.sent = append(w.sent, id)
	w.recordings[id].Busy, w.recordings[id].Problem = true, ""
	if w.arrives {
		w.arrive(id)
	}
	return nil
}

func (w *world) arrive(id string) {
	recording := w.recordings[id]
	recording.Busy = false
	if recording.Problem = w.problem; w.problem != "" {
		return
	}
	run := w.resolve(&RunRef{Key: recording.Run})
	w.detail(run, &recording.Details)
	for _, file := range recording.Files {
		w.objects[file.Path] = file.Size
		w.files[file.Path] = File{ID: file.Path, RunID: run, Kind: file.Kind, Path: file.Path, Size: file.Size,
			Camera: file.Camera, Offset: file.Offset}
	}
}

func (w *world) MayCopy() (bool, string) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	return w.busy == "", w.busy
}

func (w *world) Room(context.Context) (int64, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	return w.room, nil
}

// record makes a recording with a log and a film, of so many days ago.
func (w *world) record(id string, days int) *Recording {
	folder := "galaxia/" + id + "/"
	recording := &Recording{ID: id, Name: "Robot enabled " + id, Started: time.Now().AddDate(0, 0, -days), Goes: true,
		Run: "galaxia-" + id, Details: Details{Start: "2026-12-29T20:00:00+02:00", Duration: 30, Team: 5987},
		Files: []WantedFile{{Kind: kindLog, Path: folder + "field.wpilog", Size: 100},
			{Kind: kindVideo, Path: folder + "north.mp4", Size: 5000, Camera: "north", Offset: at(-3.0)}}}
	w.recordings[id] = recording
	return recording
}

func (w *world) sentRecord(id string, days int) *Recording {
	recording := w.record(id, days)
	w.arrive(id)
	return recording
}

func (w *world) film(id string) string { return "galaxia/" + id + "/north.mp4" }

func (w *world) changeFile(name string, change func(*File)) {
	file := w.files[name]
	change(&file)
	w.files[name] = file
}

func (w *world) service(t *testing.T) *Service {
	service := New(w, w, w, w, t.TempDir())
	service.look, service.askLimit, service.again = time.Millisecond, time.Millisecond, 5*time.Millisecond
	return service
}

func runService(t *testing.T, service *Service) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx); close(done) }()
	assert.Eventually(t, func() bool {
		service.mutex.Lock()
		defer service.mutex.Unlock()
		return service.ctx != nil
	}, time.Second, time.Millisecond)
	stop = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(stop)
	return stop
}

func rest(t *testing.T, service *Service) State {
	assert.Eventually(t, func() bool { return service.State().Busy == "" }, 5*time.Second, time.Millisecond)
	return service.State()
}

func check(t *testing.T, service *Service) Report {
	assert.Nil(t, service.Check())
	state := rest(t, service)
	assert.Empty(t, state.Problem)
	return *state.Report
}

// repairAll checks, mends all that can be mended, and gives the findings from before.
func repairAll(t *testing.T, service *Service) ([]Finding, Repaired) {
	report := check(t, service)
	ids := []string{}
	for _, finding := range report.Findings {
		if finding.Fix != "" {
			ids = append(ids, finding.ID)
		}
	}
	assert.Nil(t, service.Repair(ids))
	return report.Findings, *rest(t, service).Repaired
}

func TestEverythingInStep(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	w.objects[w.film("a")+".jpg"] = 3
	w.objects[".doglog/api-key"], w.objects["robot/FRC_1.wpilog"] = 40, 900
	service := w.service(t)
	runService(t, service)
	report := check(t, service)
	assert.Empty(t, report.Findings)
	assert.Equal(t, stateFine, report.Rows[0].State)
	assert.Equal(t, 1, report.Foreign)
	assert.Equal(t, []string{"robot/FRC_1.wpilog"}, report.ForeignLogs)
}

func TestRepair(t *testing.T) {
	film := "galaxia/a/north.mp4"
	cases := []struct {
		name string
		do   func(w *world)
		kind string
		then func(t *testing.T, w *world)
	}{
		{"a file that DogLog does not know", func(w *world) { delete(w.files, film) }, "add",
			func(t *testing.T, w *world) {
				assert.Equal(t, -3.0, *w.files[film].Offset)
				assert.Equal(t, "north", w.files[film].Camera)
				assert.Len(t, w.runs, 1)
			}},
		{"a run that somebody removed in Studio", func(w *world) { clear(w.files); clear(w.runs) }, "add",
			func(t *testing.T, w *world) {
				assert.Len(t, w.files, 2)
				for _, run := range w.runs {
					assert.Equal(t, "galaxia-a", run.Key)
					assert.Equal(t, 5987, run.Team)
				}
			}},
		{"a film that Studio put into a run of its own", func(w *world) {
			w.runs["own"] = Run{ID: "own", Key: "studio"}
			w.changeFile(film, func(file *File) { file.RunID = "own" })
		}, "assign", func(t *testing.T, w *world) { assert.Len(t, w.runs, 1) }},
		{"an offset that changed here", func(w *world) {
			w.changeFile(film, func(file *File) { file.Offset = at(-2.5) })
			w.recordings["a"].Files[1].SentOffset = at(-2.5)
		}, "offset",
			func(t *testing.T, w *world) { assert.Equal(t, -3.0, *w.files[film].Offset) }},
		{"no offset", func(w *world) {
			w.changeFile(film, func(file *File) { file.Offset = nil })
		}, "offset", func(t *testing.T, w *world) { assert.Equal(t, -3.0, *w.files[film].Offset) }},
		{"a wrong size", func(w *world) { w.changeFile(film, func(file *File) { file.Size = 7 }) }, "size",
			func(t *testing.T, w *world) {
				assert.Equal(t, int64(5000), w.files[film].Size)
				assert.Equal(t, -3.0, *w.files[film].Offset)
			}},
		{"a file that DogLog believes missing", func(w *world) {
			w.changeFile(film, func(file *File) { file.Missing = true })
		}, "size", func(t *testing.T, w *world) { assert.False(t, w.files[film].Missing) }},
		{"no camera", func(w *world) { w.changeFile(film, func(file *File) { file.Camera = "" }) }, "camera",
			func(t *testing.T, w *world) { assert.Equal(t, "north", w.files[film].Camera) }},
		{"details that are missing, beside one that somebody changed", func(w *world) {
			for id, run := range w.runs {
				run.Team, run.Duration = 0, 12
				w.runs[id] = run
			}
		}, "details", func(t *testing.T, w *world) {
			for _, run := range w.runs {
				assert.Equal(t, 5987, run.Team)
				assert.Equal(t, 12.0, run.Duration)
			}
		}},
		{"a film that somebody took out of the storage", func(w *world) { delete(w.objects, film) }, "send",
			func(t *testing.T, w *world) { assert.Contains(t, w.objects, film) }},
		{"a film that is not whole in the storage", func(w *world) { w.objects[film] = 10 }, "send",
			func(t *testing.T, w *world) { assert.Equal(t, int64(5000), w.objects[film]) }},
		{"a run without files, and its recording is gone", func(w *world) {
			w.sentRecord("b", 1) // So that the storage is not empty.
			delete(w.recordings, "a")
			delete(w.objects, film)
			delete(w.objects, "galaxia/a/field.wpilog")
		}, "gone", func(t *testing.T, w *world) { assert.Len(t, w.runs, 1); assert.Len(t, w.files, 2) }},
		{"a log beside a film that DogLog knows, without a recording here", func(w *world) {
			delete(w.recordings, "a")
			delete(w.files, "galaxia/a/field.wpilog")
		}, "orphan", func(t *testing.T, w *world) {
			assert.Equal(t, w.files[film].RunID, w.files["galaxia/a/field.wpilog"].RunID)
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			w := newWorld()
			w.sentRecord("a", 0)
			test.do(w)
			service := w.service(t)
			runService(t, service)
			findings, repaired := repairAll(t, service)
			assert.NotEmpty(t, findings)
			for _, finding := range findings {
				assert.True(t, strings.HasPrefix(finding.ID, test.kind+":"), finding.ID)
			}
			assert.Empty(t, repaired.Failed)
			assert.Zero(t, repaired.Changed)
			assert.Eventually(t, func() bool { return len(check(t, service).Findings) == 0 }, time.Second, time.Millisecond)
			w.mutex.Lock()
			defer w.mutex.Unlock()
			test.then(t, w)
		})
	}
}

// What must be left alone, with a word about it or without one.
func TestLeftAlone(t *testing.T) {
	film := "galaxia/a/north.mp4"
	cases := []struct {
		name     string
		do       func(w *world)
		findings int
		state    string
	}{
		{"a recording that is not on this computer any more", func(w *world) { delete(w.recordings, "a") }, 0, stateNotHere},
		{"one that is being sent", func(w *world) {
			w.recordings["a"].Busy = true
			delete(w.objects, film)
			w.files["galaxia/a/old.mp4"] = File{Kind: kindVideo, Path: "galaxia/a/old.mp4"}
		}, 0, stateBusy},
		{"one that stays on this computer", func(w *world) {
			w.recordings["a"].Goes = false
			clear(w.files)
			clear(w.objects)
		}, 0, stateStays},
		{"files that are not Galaxia's", func(w *world) {
			w.objects["matches/q1.wpilog"] = 5
			w.runs["x"] = Run{ID: "x"}
			w.files["matches/q2.wpilog"] = File{RunID: "x", Kind: kindLog, Path: "matches/q2.wpilog"}
		}, 0, stateFine},
		{"a log that somebody else put beside a film", func(w *world) {
			delete(w.recordings, "a")
			w.objects["galaxia/a/stranger.wpilog"] = 5
		}, 1, stateNotHere},
		{"the file of the setup page", func(w *world) {
			w.objects["galaxia/setup-check/7/test.wpilog"] = 5
			w.files["galaxia/setup-check/8/test.wpilog"] = File{Kind: kindLog, Path: "galaxia/setup-check/8/test.wpilog"}
		}, 0, stateFine},
		{"another storage, with a file of its own", func(w *world) {
			delete(w.recordings, "a")
			clear(w.objects)
			w.objects["galaxia/b/field.wpilog"] = 5
		}, 2, stateNotHere},
		{"an empty storage and all recordings here", func(w *world) { clear(w.objects) }, 1, stateBroken},
		{"an empty storage", func(w *world) { delete(w.recordings, "a"); clear(w.objects) }, 1, stateNotHere},
		{"a film whose place beside the log nobody knows", func(w *world) {
			delete(w.recordings, "a")
			delete(w.files, film)
		}, 1, stateNotHere},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			w := newWorld()
			w.sentRecord("a", 0)
			test.do(w)
			service := w.service(t)
			runService(t, service)
			report := check(t, service)
			assert.Len(t, report.Findings, test.findings)
			for _, finding := range report.Findings {
				assert.Empty(t, finding.Fix)
				assert.Empty(t, finding.Changes)
			}
			assert.Equal(t, test.state, report.Rows[0].State)
			w.mutex.Lock()
			defer w.mutex.Unlock()
			assert.Empty(t, w.applied)
		})
	}
}

// A run that somebody deleted in Studio comes back only when a person chooses it.
func TestTakenOffInStudio(t *testing.T) {
	for _, stored := range []bool{true, false} {
		w := newWorld()
		w.sentRecord("b", 1)
		recording := w.sentRecord("a", 0)
		for i, file := range recording.Files {
			recording.Files[i].Registered = true
			delete(w.files, file.Path)
			if !stored {
				delete(w.objects, file.Path)
			}
		}
		service := w.service(t)
		runService(t, service)
		report := check(t, service)
		assert.Equal(t, stateTaken, report.Rows[0].State)
		assert.NotEmpty(t, report.Findings)
		for _, finding := range report.Findings {
			assert.True(t, finding.Optional)
		}
		assert.Nil(t, service.CatchUp(true, 0))
		ended(t, service)
		assert.Empty(t, w.sent)
		assert.Len(t, w.files, 2)
		_, repaired := repairAll(t, service)
		assert.Empty(t, repaired.Failed)
		assert.Eventually(t, func() bool { return len(check(t, service).Findings) == 0 }, time.Second, time.Millisecond)
		assert.Len(t, w.files, 4)
	}
}

// What somebody did in Studio stands, unless a person chooses that very finding.
func TestDoneByAPerson(t *testing.T) {
	film := "galaxia/a/north.mp4"
	cases := map[string]func(w *world){
		"another offset": func(w *world) {
			w.recordings["a"].Files[1].SentOffset = at(-3.0)
			w.changeFile(film, func(file *File) { file.Offset = at(-2.0) })
		},
		"another run": func(w *world) {
			w.recordings["a"].Files[1].Registered = true
			w.runs["own"] = Run{ID: "own"}
			w.changeFile(film, func(file *File) { file.RunID = "own" })
		},
		"a newer copy": func(w *world) { w.recordings["a"].Outdated = "More is blurred now than in the copy that was sent." },
	}
	for name, do := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.sentRecord("a", 0)
			do(w)
			service := w.service(t)
			runService(t, service)
			report := check(t, service)
			assert.Equal(t, stateFine, report.Rows[0].State)
			assert.Len(t, report.Findings, 1)
			assert.True(t, report.Findings[0].Optional)
			assert.Nil(t, service.CatchUp(true, 0))
			ended(t, service)
			w.mutex.Lock()
			assert.Empty(t, w.sent)
			assert.Empty(t, w.applied)
			w.mutex.Unlock()
			_, repaired := repairAll(t, service)
			assert.Equal(t, 1, repaired.Done+repaired.Asked)
		})
	}
}

func TestTheStorageLooksEmpty(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	delete(w.recordings, "a")
	clear(w.objects)
	service := w.service(t)
	runService(t, service)
	assert.Contains(t, check(t, service).Problem, "right storage")
}

// A run keeps what is not Galaxia's in it, such as a film on YouTube that somebody added.
func TestRunWithAnotherFile(t *testing.T) {
	w := newWorld()
	w.sentRecord("b", 1)
	w.sentRecord("a", 0)
	run := w.files[w.film("a")].RunID
	w.files["youtube"] = File{ID: "youtube", RunID: run, Kind: kindVideo}
	delete(w.recordings, "a")
	delete(w.objects, w.film("a"))
	delete(w.objects, "galaxia/a/field.wpilog")
	service := w.service(t)
	runService(t, service)
	findings, repaired := repairAll(t, service)
	assert.Len(t, findings, 2)
	assert.Equal(t, 2, repaired.Done)
	assert.Contains(t, w.runs, run)
}

func TestOneRefusalKeepsNoOtherBack(t *testing.T) {
	w := newWorld()
	for i := range 5 {
		id := fmt.Sprintf("a%d", i)
		w.sentRecord(id, i)
		delete(w.files, w.film(id))
	}
	w.refuse = w.film("a2")
	service := w.service(t)
	runService(t, service)
	_, repaired := repairAll(t, service)
	assert.Equal(t, 4, repaired.Done)
	assert.Len(t, repaired.Failed, 1)
	assert.Equal(t, "Invalid path: "+w.film("a2")+".", repaired.Failed[0].Why)
}

func TestAnswerIsLost(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	delete(w.files, w.film("a"))
	w.lost = 2
	service := w.service(t)
	runService(t, service)
	_, repaired := repairAll(t, service)
	assert.Equal(t, 1, repaired.Done)
	assert.Empty(t, repaired.Failed)
	assert.Len(t, w.files, 2)
}

func TestOnlyWhatWasShown(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	w.changeFile(w.film("a"), func(file *File) { file.Offset = at(-2.5) })
	w.recordings["a"].Files[1].SentOffset = at(-2.5)
	service := w.service(t)
	runService(t, service)
	shown := check(t, service).Findings[0].ID
	w.mutex.Lock()
	w.recordings["a"].Files[1].Offset = at(-9.0)
	w.mutex.Unlock()
	assert.Nil(t, service.Repair([]string{shown, "gone:galaxia/a:made-up"}))
	state := rest(t, service)
	assert.Equal(t, 2, state.Repaired.Changed)
	assert.Zero(t, state.Repaired.Done)
	assert.Equal(t, -2.5, *w.files[w.film("a")].Offset)
}

func ended(t *testing.T, service *Service) CatchUp {
	assert.Eventually(t, func() bool { return !service.State().Push.On }, 5*time.Second, time.Millisecond)
	return service.State().Push
}

func TestCatchUp(t *testing.T) {
	w := newWorld()
	w.record("old", 20)
	w.record("middle", 5)
	w.record("new", 1)
	w.record("stays", 2).Goes = false
	w.sentRecord("there", 3)
	service := w.service(t)
	runService(t, service)
	assert.Nil(t, service.CatchUp(true, 7))
	push := ended(t, service)
	assert.Equal(t, []string{"new", "middle"}, w.sent)
	assert.Equal(t, 2, push.Sent)
	assert.Empty(t, push.Problem)
	assert.Nil(t, service.CatchUp(true, 0))
	ended(t, service)
	assert.Equal(t, []string{"new", "middle", "old"}, w.sent)
}

func TestCatchUpStopsWhenTheRoomIsFull(t *testing.T) {
	w := newWorld()
	w.record("a", 1)
	w.room = 5099
	service := w.service(t)
	runService(t, service)
	assert.Nil(t, service.CatchUp(true, 0))
	push := ended(t, service)
	assert.Empty(t, w.sent)
	assert.Contains(t, push.Why, "full")
}

// A recording that somebody asks for while others are sent is sent too, before the older ones that nobody pressed for.
func TestAskedWhileSending(t *testing.T) {
	for _, catchingUp := range []bool{false, true} {
		w := newWorld()
		w.sentRecord("a", 0)
		w.sentRecord("b", 1)
		delete(w.objects, w.film("a"))
		w.arrives = false
		if catchingUp {
			w.record("old", 20)
		}
		service := w.service(t)
		runService(t, service)
		count := func(wanted ...string) func() bool {
			return func() bool { w.mutex.Lock(); defer w.mutex.Unlock(); return slices.Equal(w.sent, wanted) }
		}
		if catchingUp {
			assert.Nil(t, service.CatchUp(true, 0))
		} else {
			repairAll(t, service)
		}
		assert.Eventually(t, count("a"), time.Second, time.Millisecond)
		w.mutex.Lock()
		// As when somebody deleted the run in Studio: catching up alone would not send it.
		for i, file := range w.recordings["b"].Files {
			w.recordings["b"].Files[i].Registered = true
			delete(w.files, file.Path)
			delete(w.objects, file.Path)
		}
		w.mutex.Unlock()
		_, repaired := repairAll(t, service)
		assert.Equal(t, 1, repaired.Asked)
		w.mutex.Lock()
		w.arrives = true
		w.arrive("a")
		w.mutex.Unlock()
		wanted := []string{"a", "b"}
		if catchingUp {
			wanted = append(wanted, "old")
		}
		assert.Eventually(t, count(wanted...), time.Second, time.Millisecond)
		assert.Eventually(t, func() bool { return service.State().Push.Why != "" }, time.Second, time.Millisecond)
		assert.Empty(t, service.State().Push.Problem)
		w.mutex.Lock()
		assert.Contains(t, w.objects, w.film("b"))
		w.mutex.Unlock()
	}
}

func TestNewTeam(t *testing.T) {
	w := newWorld()
	recording := w.sentRecord("a", 0)
	recording.Files[0].Registered, recording.Files[1].Registered = true, true
	clear(w.files)
	clear(w.runs)
	service := w.service(t)
	runService(t, service)
	assert.Contains(t, check(t, service).Note, "new DogLog team")
	_, repaired := repairAll(t, service)
	assert.Equal(t, 2, repaired.Done)
	assert.Empty(t, check(t, service).Note)
}

func TestCatchUpIntoAnotherStorage(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	w.record("b", 1)
	clear(w.objects)
	service := w.service(t)
	runService(t, service)
	assert.Nil(t, service.CatchUp(true, 0))
	assert.Contains(t, ended(t, service).Problem, "right storage")
	assert.Empty(t, w.sent)
}

func TestCatchUpWaitsAndIsStopped(t *testing.T) {
	w := newWorld()
	w.record("a", 1)
	w.busy = "The livestream is on."
	service := w.service(t)
	runService(t, service)
	assert.Nil(t, service.CatchUp(true, 0))
	assert.Eventually(t, func() bool { return service.State().Push.Why == w.busy }, time.Second, time.Millisecond)
	assert.Nil(t, service.CatchUp(false, 0))
	time.Sleep(20 * time.Millisecond)
	w.mutex.Lock()
	w.busy = ""
	w.mutex.Unlock()
	time.Sleep(20 * time.Millisecond)
	w.mutex.Lock()
	defer w.mutex.Unlock()
	assert.Empty(t, w.sent)
	assert.False(t, service.State().Push.On)
}

func TestCatchUpAfterRestartAndWithoutInternet(t *testing.T) {
	w := newWorld()
	w.record("a", 1)
	w.record("b", 2)
	w.arrives = false
	service := w.service(t)
	stop := runService(t, service)
	assert.Nil(t, service.CatchUp(true, 0))
	sent := func(count int) func() bool {
		return func() bool { w.mutex.Lock(); defer w.mutex.Unlock(); return len(w.sent) == count }
	}
	assert.Eventually(t, sent(1), time.Second, time.Millisecond)
	stop()

	w.mutex.Lock()
	w.arrives, w.offline = true, true
	w.arrive("a")
	w.mutex.Unlock()
	again := New(w, w, w, w, service.folder)
	again.look, again.askLimit, again.again = time.Millisecond, time.Millisecond, time.Millisecond
	runService(t, again)
	assert.Eventually(t, func() bool { return strings.Contains(again.State().Push.Why, "no internet") }, time.Second,
		time.Millisecond)
	assert.True(t, again.State().Push.On)
	w.mutex.Lock()
	w.offline = false
	w.mutex.Unlock()
	ended(t, again)
	assert.Equal(t, []string{"a", "b"}, w.sent)
}

func TestCatchUpGivesUpWhenAllAreRefused(t *testing.T) {
	w := newWorld()
	for i := range 6 {
		w.record(fmt.Sprint("a", i), i)
	}
	w.problem = "The token may not write."
	service := w.service(t)
	runService(t, service)
	assert.Nil(t, service.CatchUp(true, 0))
	push := ended(t, service)
	assert.Len(t, w.sent, mostRefusals)
	assert.Contains(t, push.Problem, "may not write")
}

func TestHTTP(t *testing.T) {
	w := newWorld()
	w.sentRecord("a", 0)
	service := w.service(t)
	runService(t, service)
	ask := func(service *Service, method, what, from, kind, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path.Join(Path, what), strings.NewReader(body))
		request.RemoteAddr = from
		request.Header.Set("Content-Type", kind)
		recorder := httptest.NewRecorder()
		service.ServeHTTP(recorder, request)
		return recorder
	}
	const here, kind = "127.0.0.1:9", "application/json"
	assert.Equal(t, http.StatusOK, ask(service, "GET", "repair.json", here, "", "").Code)
	assert.Equal(t, http.StatusForbidden, ask(service, "GET", "repair.json", "10.0.100.7:9", "", "").Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, ask(service, "POST", "push", here, "text/plain", `{"on":true}`).Code)
	assert.Equal(t, http.StatusConflict, ask(service, "POST", "push", here, kind, `{}`).Code)
	assert.Equal(t, http.StatusConflict, ask(service, "POST", "repair", here, kind, `{}`).Code)
	assert.Equal(t, http.StatusNotFound, ask(service, "POST", "other", here, kind, `{}`).Code)
	assert.Equal(t, http.StatusOK, ask(service, "POST", "check", here, kind, `{}`).Code)
	rest(t, service)
	answer := ask(service, "GET", "repair.json", here, "", "").Body.String()
	assert.Contains(t, answer, stateFine)

	var none *Service
	assert.Contains(t, ask(none, "GET", "repair.json", here, "", "").Body.String(), `"connected":false`)
	assert.Contains(t, ask(none, "POST", "push", here, kind, `{"on":true}`).Body.String(), "not connected")
	assert.True(t, slices.Contains([]string{stateFine}, service.State().Report.Rows[0].State))
}
