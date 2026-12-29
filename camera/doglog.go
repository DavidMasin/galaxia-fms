package camera

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Recordings in DogLog Studio: this computer sends each one with its films and the robot's log to the storage of David's
// team, once somebody has connected that. The queue in doglog/sync does it; here it gets the recordings, and a page what
// became of them. Recording never waits for any of it.

const dogLogFolder = "doglog-queue"

// DogLogState is what became of one recording.
type DogLogState struct {
	State   string    `json:"state"` // off, waiting, copying, registered or problem.
	Run     string    `json:"run"`   // The name that this program gave the run.
	Id      string    `json:"id"`    // The one that DogLog gave it; empty until it is known.
	Link    string    `json:"link"`  // Where to open it; empty until then.
	Problem string    `json:"problem"`
	At      time.Time `json:"at"`
}

// DogLogSummary is the whole of it.
type DogLogSummary struct {
	Connected bool   `json:"connected"`
	Paused    bool   `json:"paused"`
	Storage   string `json:"storage"` // Its name, for people.
	Waiting   int    `json:"waiting"`
	Failed    int    `json:"failed"`
	Problem   string `json:"problem"` // Why nothing goes, though it should.
	Why       string `json:"why"`     // What sending waits for just now, when that is as it should be.
}

// DogLog sends recordings to DogLog Studio. A nil one sends nothing.
type DogLog struct {
	recorder *Recorder
	follower *FmsFollower // Nil without an FMS.
	parts    dogLogParts
	queue    *dogsync.Queue
}

// StartDogLog sends recordings, once somebody has connected a storage, until the context ends.
func StartDogLog(ctx context.Context, recorder *Recorder, follower *FmsFollower) error {
	sender, err := newDogLog(recorder, follower, newDogLogParts(recorder))
	if err != nil {
		return err
	}
	sender.parts.connect(ctx, sender)
	go sender.queue.Run(ctx)
	return nil
}

func newDogLog(recorder *Recorder, follower *FmsFollower, parts dogLogParts) (*DogLog, error) {
	sender := &DogLog{recorder: recorder, follower: follower, parts: parts}
	var err error
	sender.queue, err = dogsync.New(filepath.Join(recorder.folder, dogLogFolder), dogsync.Parts{
		Settings: parts.settings, Now: func() time.Time { return recorder.now() }, Recordings: sender.recordings,
		Deleted: sender.isGone, Why: parts.why, Plan: sender.plan, Logs: sender.logs, Describe: sender.describe,
		Room: parts.room, Storage: parts.storage, Cloud: parts.cloud, Show: sender.show,
	})
	if err != nil {
		return nil, err
	}
	recorder.mutex.Lock()
	recorder.dogLog = sender
	recorder.mutex.Unlock()
	return sender, nil
}

// recordings tells the queue what is finished.
func (sender *DogLog) recordings() []dogsync.Recording {
	recorder := sender.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	list := make([]dogsync.Recording, 0, len(recorder.list))
	for _, recording := range recorder.list {
		if recording.GoingOn {
			continue
		}
		list = append(list, dogsync.Recording{
			Id: recording.Id, Started: recording.Started, Ended: recording.ended(), Kept: !recording.automatic(),
			LogsKnown: recording.RobotData || recording.Asked || sender.follower == nil, Mark: dogLogMark(recording),
		})
	}
	return list
}

// dogLogMark is another one when anything is that DogLog hears of, or that decides what goes there.
func dogLogMark(recording *Recording) string {
	parts := []string{strconv.FormatBool(recording.Kept), strconv.FormatBool(recording.RobotData || recording.Asked),
		strconv.FormatFloat(recording.Seconds, 'f', 1, 64)}
	if recording.Run != nil {
		parts = append(parts, "run "+strconv.Itoa(recording.Run.Id))
	}
	marks := fnv.New64a() // They go into the log.
	_ = json.NewEncoder(marks).Encode(recording.Marks)
	parts = append(parts, strconv.FormatUint(marks.Sum64(), 36))
	for _, camera := range recording.Cameras {
		if camera.File != "" {
			parts = append(parts, camera.base)
		}
	}
	return strings.Join(append(parts, recording.Robots...), "|")
}

// isGone says whether a recording was really deleted, and not only cannot be read just now.
func (sender *DogLog) isGone(id string) bool {
	if _, err := os.Stat(sender.recorder.folder); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(sender.recorder.folder, id, recordingFile))
	return errors.Is(err, os.ErrNotExist)
}

// show notes in a recording what became of it.
func (sender *DogLog) show(id string, state dogsync.State) {
	told := DogLogState{State: state.State, Run: state.Run, Id: state.Id, Link: sender.parts.link(state.Id),
		Problem: state.Problem, At: state.At.Round(time.Second)}
	recorder := sender.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return
	}
	if old := recording.DogLog; old != nil {
		before, after := *old, told
		before.At, after.At = time.Time{}, time.Time{}
		if before == after {
			return
		}
	}
	recording.DogLog = &told
	recorder.save(recording)
}

// tell adds what is known about DogLog to the list. It only reads memory, as the caller holds the recorder's mutex.
func (sender *DogLog) tell(list *RecordingList) {
	if sender == nil {
		return
	}
	summary := DogLogSummary(sender.queue.Status())
	list.DogLog = &summary
	if summary.Connected {
		return
	}
	// What waited when somebody turned it off does not wait any more.
	for i, recording := range list.Recordings {
		if state := recording.DogLog; state != nil && slices.Contains([]string{dogsync.StateWaiting, dogsync.StateCopying,
			dogsync.StateProblem}, state.State) {
			off := *state
			off.State, off.Problem = dogsync.StateOff, ""
			list.Recordings[i].DogLog = &off
		}
	}
}

// send sends a recording because somebody asks for it, or looks whether everything of it is still there.
func (sender *DogLog) send(id string) error {
	if sender == nil {
		return dogsync.ErrNotConnected
	}
	err := sender.queue.Add(id)
	if errors.Is(err, dogsync.ErrNoRecording) {
		return os.ErrNotExist
	}
	return err
}

// deleting is before a person's Delete is done, and after it did not work.
func (sender *DogLog) deleting(id string, begins bool) {
	if sender == nil {
		return
	}
	if err := sender.queue.Deleting(id, begins); err != nil {
		log.Printf("DogLog: %v", err)
	}
}

// deleted is for a recording that a person has deleted on this computer.
func (sender *DogLog) deleted(id string) {
	if sender == nil {
		return
	}
	if err := sender.queue.Deleted(id); err != nil {
		log.Printf("A deleted recording stays in DogLog: %v", err)
	}
	sender.parts.forget(id)
}
