package camera

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/annotate"
	cloudroom "github.com/DavidMasin/galaxia-fms/doglog/room"
	dogruns "github.com/DavidMasin/galaxia-fms/doglog/runs"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"github.com/DavidMasin/galaxia-fms/doglog/storage"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"github.com/DavidMasin/galaxia-fms/doglog/timing"
	"github.com/DavidMasin/galaxia-fms/load"
	"hash/fnv"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// dogLogParts are what other packages know about DogLog: what somebody chose, what a run is called, how a film lies on its
// log, what goes up, the storage and the Cloud. This is the only place where they are put together.
type dogLogParts struct {
	settings func() dogsync.Settings
	why      func() string
	plan     func(ctx context.Context, recording doglog.Recording, asked bool) (dogsync.Plan, error)
	describe func(recording doglog.Recording, files []dogsync.Local) (dogsync.Description, error)
	// join writes one log from those of the robot's recordings that open gives. It leaves out those that it does not give.
	join func(recording doglog.Recording, to io.Writer, open func(robot string) (io.ReadCloser, error)) error
	// version is another one when join would write something else, as after somebody has marked a moment.
	version func(id string) string
	room    func(ctx context.Context, id string, bytes int64) error
	link    func(id string) string
	forget  func(id string) // A person deleted the recording: whatever was made of it to be sent goes too.
	// connect tells the rest of this program about DogLog, before anything runs.
	connect func(ctx context.Context, sender *DogLog)
	storage dogsync.Storage
	cloud   dogsync.Cloud
}

const (
	cutOffUploads = "uploads"
	// An upload that was cut off so long ago, and that nobody wants any more, is ended.
	forgottenAfter = 24 * time.Hour
)

// dogLogJoint is where the parts meet.
type dogLogJoint struct {
	recorder *Recorder
	room     *cloudroom.Room

	mutex  sync.Mutex
	chosen settings.Storage // What the two below are for.
	store  storage.Store
	client *doglog.Client
}

func newDogLogJoint(recorder *Recorder) *dogLogJoint {
	joint := &dogLogJoint{recorder: recorder}
	joint.room = &cloudroom.Room{Folder: filepath.Join(recorder.folder, dogLogFolder, "films"), Start: startChild,
		WhileFree: load.WhileFree, Share: joint.share}
	joint.room.FFmpeg = besideOrInstalled("ffmpeg")
	return joint
}

func newDogLogParts(recorder *Recorder) dogLogParts {
	joint := newDogLogJoint(recorder)
	joint.room.Tidy()
	if doglogParts != nil {
		doglogParts.Room = joint.page()
	}
	return dogLogParts{settings: joint.settings, why: func() string { return load.Now().Why }, plan: joint.plan, describe: joint.describe, join: joint.join,
		version: joint.version, room: joint.makeRoom, link: dogruns.StudioLink, forget: joint.room.Forget, connect: joint.connect,
		storage: dogLogStorage{joint}, cloud: dogLogCloud{joint}}
}

// besideOrInstalled finds a program as cmd/galaxia-camera does; empty when there is none, and then films go as they are.
func besideOrInstalled(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), name)
		if _, err := os.Stat(beside); err == nil {
			return beside
		}
	}
	path, _ := exec.LookPath(name)
	return path
}

func (joint *dogLogJoint) settings() dogsync.Settings {
	chosen, err := settings.Load(joint.recorder.folder) // After an error it is off.
	at := chosen.Storage
	if err != nil || !chosen.On || at.Kind == "" {
		return dogsync.Settings{}
	}
	return dogsync.Settings{On: true, Since: chosen.OnSince, Paused: chosen.Paused, Name: storageName(at),
		Team: strings.Join([]string{at.Kind, at.Endpoint, at.Bucket, at.Root, at.Folder}, "|")}
}

// open gives the storage and the Cloud as they are chosen now.
func (joint *dogLogJoint) open() (storage.Store, *doglog.Client, error) {
	chosen, err := settings.Load(joint.recorder.folder)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: The settings for DogLog could not be read", dogsync.ErrDenied)
	}
	joint.mutex.Lock()
	defer joint.mutex.Unlock()
	// Credentials that were typed anew are read by a new one, so one that was refused is never kept; see trouble.
	if joint.store != nil && joint.chosen == chosen.Storage {
		return joint.store, joint.client, nil
	}
	at, rehearsal := chosen.Storage, doglogRehearsal()
	store, err := storage.New(storage.Config{Kind: at.Kind, Endpoint: at.Endpoint, Region: at.Region, Bucket: at.Bucket,
		Root: at.Root, Folder: at.Folder, State: filepath.Join(joint.recorder.folder, dogLogFolder, cutOffUploads),
		AllowHTTP: rehearsal != "", Pace: load.Upload})
	if err != nil {
		return nil, nil, dogLogTrouble(err)
	}
	client, err := doglog.New(cmp.Or(rehearsal, doglog.Cloud), store.Key)
	if err != nil {
		return nil, nil, err
	}
	client.AllowHTTP = rehearsal != ""
	joint.chosen, joint.store, joint.client = at, store, client
	return store, client, nil
}

// trouble sorts an error for the queue, and forgets a connection that was refused.
func (joint *dogLogJoint) trouble(err error) error {
	err = dogLogTrouble(err)
	if errors.Is(err, dogsync.ErrDenied) {
		joint.mutex.Lock()
		joint.store, joint.client = nil, nil
		joint.mutex.Unlock()
	}
	return err
}

func dogLogTrouble(err error) error {
	var said *doglog.Error
	switch {
	case err == nil:
		return nil
	// The key first: when the storage did not give it, DogLog's error has the storage's inside.
	case storage.Temporary(err):
		return fmt.Errorf("%w: %w", dogsync.ErrLater, err)
	case errors.Is(err, storage.ErrNoKey), errors.Is(err, storage.ErrRefused), errors.Is(err, storage.ErrNoCredentials):
		return fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	case errors.Is(err, storage.ErrChanged):
		return fmt.Errorf("%w: %w", dogsync.ErrNotYet, err)
	case errors.As(err, &said) && said.Try == doglog.Later:
		return fmt.Errorf("%w: %w", dogsync.ErrLater, err)
	case errors.As(err, &said) && said.Try == doglog.KeyNeeded:
		return fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	}
	return err
}

// connect tells the others in this program about DogLog, and hears from them.
func (joint *dogLogJoint) connect(ctx context.Context, sender *DogLog) {
	sender.recorder.OnTiming = sender.queue.Again
	go joint.keepInStep(ctx)
	sender.recorder.ShareToDogLog = sender.queue.Add
	sender.recorder.MayMake = func() (bool, string) {
		switch now := load.Now(); {
		case now.MayCopy:
			return true, ""
		case now.Recording:
			return false, "It waits until the recording that is going on has ended."
		default:
			return false, "It waits until the livestream is over."
		}
	}
	if sender.follower != nil {
		sender.follower.DoglogStates = sender.states
		sender.follower.receiver.Watch.Doglog = func() DoglogHealth {
			now := sender.queue.Status()
			return DoglogHealth{Connected: now.Connected, Waiting: now.Waiting, Problem: now.Problem}
		}
	}
}

// states is what the FMS is told.
func (sender *DogLog) states() (DoglogSummary, map[string]DoglogState) {
	list := sender.recorder.List()
	states := map[string]DoglogState{}
	for _, recording := range list.Recordings {
		if state := recording.DogLog; state != nil {
			states[recording.Id] = DoglogState{State: state.State, Run: state.Run, Link: state.Link, Problem: state.Problem}
		}
	}
	now := list.DogLog
	return DoglogSummary{Connected: now.Connected, Storage: now.Storage, Waiting: now.Waiting, Problem: now.Problem}, states
}

type dogLogStorage struct{ joint *dogLogJoint }

func (here dogLogStorage) Put(ctx context.Context, path, file string) error {
	store, _, err := here.joint.open()
	if err == nil {
		_, err = store.Put(ctx, path, file, nil)
	}
	return here.joint.trouble(err)
}

func (here dogLogStorage) Size(ctx context.Context, path string) (int64, error) {
	store, _, err := here.joint.open()
	if err != nil {
		return 0, err
	}
	info, err := store.Stat(ctx, path)
	if errors.Is(err, storage.ErrNotFound) {
		return -1, nil
	}
	return info.Size, here.joint.trouble(err)
}

func (here dogLogStorage) Remove(ctx context.Context, path string) error {
	store, _, err := here.joint.open()
	if err == nil {
		err = store.Remove(ctx, path)
	}
	if errors.Is(err, storage.ErrNotOurs) {
		log.Printf("DogLog: %s stays in the storage: %v", path, err)
		return nil
	}
	return here.joint.trouble(err)
}

func (here dogLogStorage) Tidy(ctx context.Context, wanted func(path string) bool) error {
	store, _, err := here.joint.open()
	if err != nil {
		return err
	}
	return here.joint.trouble(store.Tidy(ctx, forgottenAfter, wanted))
}

type dogLogCloud struct{ joint *dogLogJoint }

func (here dogLogCloud) Change(ctx context.Context, change dogsync.Change) (dogsync.Outcome, error) {
	_, client, err := here.joint.open()
	if err != nil {
		return dogsync.Outcome{}, err
	}
	have, err := client.Runs(ctx)
	if err != nil {
		return dogsync.Outcome{}, here.joint.trouble(err)
	}
	round := dogruns.Round{Have: have, Again: change.Again}
	for _, one := range []struct {
		from *dogsync.Record
		to   **dogruns.Record
	}{{change.Was, &round.Was}, {change.Tried, &round.Tried}, {change.Want, &round.Want}} {
		if *one.to, err = dogLogRecord(one.from); err != nil {
			return dogsync.Outcome{}, err
		}
	}
	plan := dogruns.Changes(round) // The queue has taken plan.Unstore out of the storage before.
	if len(plan.Changes) > 0 {
		if err := client.Apply(ctx, plan.Changes); err != nil {
			return dogsync.Outcome{}, here.joint.trouble(err)
		}
		if have, err = client.Runs(ctx); err != nil {
			return dogsync.Outcome{}, here.joint.trouble(err)
		}
		for _, one := range plan.Changes {
			if !have.Has(one) {
				return dogsync.Outcome{}, fmt.Errorf("DogLog said yes, but its list does not show it: %s", one)
			}
		}
	}
	outcome := dogsync.Outcome{Gone: plan.Gone}
	if change.Want == nil {
		return outcome, nil
	}
	if run := have.Run(doglog.RunRef{Key: change.Want.Key}); run != nil && len(run.Files) > 0 {
		outcome.Id = run.ID
		return outcome, nil
	}
	for _, file := range change.Want.Files { // Somebody put them into another run.
		if known := have.File(doglog.FileRef{Path: file.Path}); known != nil && outcome.Id == "" {
			outcome.Id = known.RunID
		}
	}
	return outcome, nil
}

func dogLogRecord(record *dogsync.Record) (*dogruns.Record, error) {
	if record == nil {
		return nil, nil
	}
	result := &dogruns.Record{Key: record.Key}
	if len(record.Details) > 0 {
		if err := json.Unmarshal(record.Details, &result.Details); err != nil {
			return nil, fmt.Errorf("the run's details: %w", err)
		}
	}
	for _, file := range record.Files {
		kind := doglog.Log
		if file.Kind == dogsync.KindVideo {
			kind = doglog.Video
		}
		result.Files = append(result.Files, dogruns.Stored{Kind: kind, Path: file.Path, Size: file.Bytes, Camera: file.Camera,
			Offset: file.Offset})
	}
	return result, nil
}

func (joint *dogLogJoint) plan(_ context.Context, recording doglog.Recording, asked bool) (dogsync.Plan, error) {
	chosen, err := settings.Load(joint.recorder.folder)
	var about cloudroom.Settings
	if err == nil {
		about, err = cloudroom.Read(chosen.Room)
	}
	if err != nil {
		return dogsync.Plan{}, fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	}
	kinds := chosen.Kinds
	if asked { // Then it goes whatever was chosen for those that nobody asks for.
		about.OnlyKept, kinds, recording.Kind = false, nil, KindEnable
	}
	told := joint.room.Plan(recording, about, kinds)
	plan := dogsync.Plan{Go: told.Goes, Why: told.Why}
	for _, film := range told.Films {
		index := slices.IndexFunc(recording.Films, func(one doglog.Film) bool { return one.Name == film.Name })
		if index < 0 {
			continue
		}
		whole := recording.Films[index]
		_, blur, err := joint.share(recording.ID, whole)
		if errors.Is(err, dogsync.ErrNotYet) {
			return dogsync.Plan{}, err
		} else if err != nil {
			plan.Why = fmt.Sprintf("The film of %s stays here: %v", whole.Camera, err)
			continue
		}
		var made cloudroom.Made
		plan.Films = append(plan.Films, dogsync.Local{Name: film.Name, Kind: dogsync.KindVideo, Seconds: whole.Seconds,
			Version: blur, Make: func(ctx context.Context) (string, string, error) {
				var err error
				if made, err = film.Make(ctx); errors.Is(err, cloudroom.ErrNotNow) {
					return "", "", fmt.Errorf("%w: %w", dogsync.ErrNotYet, err)
				}
				return made.File, made.Blur, err
			}, Done: func() {
				if made.Done != nil {
					made.Done()
				}
			}})
	}
	return plan, nil
}

func (joint *dogLogJoint) describe(recording doglog.Recording, files []dogsync.Local) (dogsync.Description, error) {
	chosen, err := settings.Load(joint.recorder.folder)
	if err != nil {
		return dogsync.Description{}, fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	}
	lined, err := joint.recorder.LineUp(recording.ID)
	if err != nil {
		return dogsync.Description{}, err
	}
	run := dogruns.For(recording, dogruns.Options{Start: lined.Zero, Event: chosen.Event, CameraNames: chosen.CameraNames})
	if run.Details.Team == 0 {
		run.Details.Team = chosen.Team
	}
	details, err := json.Marshal(run.Details)
	if err != nil {
		return dogsync.Description{}, err
	}
	about := dogsync.Description{Key: run.Key, Details: details, Files: map[string]dogsync.FileDescription{}}
	for _, file := range files {
		among := run.Logs
		if file.Kind == dogsync.KindVideo {
			among = run.Films
		}
		for _, one := range among {
			if one.Name != file.Name {
				continue
			}
			told := dogsync.FileDescription{Path: one.Path, Camera: one.Camera}
			if file.Kind == dogsync.KindVideo {
				offset := lined.Film(one.Name + ".mp4")
				told.Offset, told.Sure = &offset.Seconds, offset.Sure
			}
			about.Files[file.Name] = told
		}
	}
	return about, nil
}

func (joint *dogLogJoint) join(
	recording doglog.Recording, to io.Writer, open func(robot string) (io.ReadCloser, error),
) error {
	lined, notes, err := joint.lined(recording.ID)
	if err != nil {
		return err
	}
	if notes == nil {
		return lined.Join(to, open)
	}
	reader, writer := io.Pipe()
	defer reader.Close() // Ends the other when this one stops early.
	go func() { _ = writer.CloseWithError(lined.Join(writer, open)) }()
	return annotate.Write(to, reader, *notes)
}

// lined is how a recording's logs lie beside its films, and what is written into them; nil for nothing.
func (joint *dogLogJoint) lined(id string) (timing.Plan, *annotate.Notes, error) {
	lined, err := joint.recorder.LineUp(id)
	if err != nil {
		return lined, nil, err
	}
	chosen, err := settings.Load(joint.recorder.folder)
	if err != nil {
		return lined, nil, fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	}
	notes, err := joint.recorder.LogNotes(id, chosen.Notes, func(name string) string {
		return dogruns.CameraName(name, chosen.CameraNames)
	})
	if errors.Is(err, os.ErrNotExist) {
		return lined, nil, nil
	} else if err != nil {
		return lined, nil, err
	}
	recording, err := joint.recorder.dogLogRecording(id)
	if err != nil {
		return lined, nil, err
	}
	notes.StartUs = lined.ZeroUs + recording.Started.Sub(lined.Zero).Microseconds()
	return lined, &notes, nil
}

// version: a log is written anew when its zero is another one, as all films are counted from that, and when a mark is.
func (joint *dogLogJoint) version(id string) string {
	lined, notes, err := joint.lined(id)
	if err != nil {
		return ""
	}
	sum := fnv.New64a()
	_ = json.NewEncoder(sum).Encode([]any{lined.Zero.UnixMicro(), lined.ZeroUs, lined.Parts})
	if notes != nil {
		_, _ = io.WriteString(sum, notes.Fingerprint())
	}
	return fmt.Sprintf("%x", sum.Sum64())
}

func (joint *dogLogJoint) queue() *dogsync.Queue {
	joint.recorder.mutex.Lock()
	defer joint.recorder.mutex.Unlock()
	if joint.recorder.dogLog == nil {
		return nil
	}
	return joint.recorder.dogLog.queue
}

func (joint *dogLogJoint) makeRoom(ctx context.Context, id string, need int64) error {
	recording, err := joint.recorder.dogLogRecording(id)
	if err != nil {
		return err
	}
	budget, err := joint.budget()
	if err != nil {
		return err
	}
	err = budget.MakeRoom(ctx, cloudroom.Sent{ID: id, Started: recording.Started, Kept: recording.Kept}, need)
	var full *cloudroom.Full
	switch {
	case errors.As(err, &full):
		return fmt.Errorf("%w: %w", dogsync.ErrStays, err)
	case errors.Is(err, cloudroom.ErrLeaving):
		return fmt.Errorf("%w: It waits until older films have left the cloud", dogsync.ErrNotYet)
	}
	return err
}

func (joint *dogLogJoint) budget() (*cloudroom.Budget, error) {
	chosen, err := settings.Load(joint.recorder.folder)
	var about cloudroom.Settings
	if err == nil {
		about, err = cloudroom.Read(chosen.Room)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", dogsync.ErrDenied, err)
	}
	return &cloudroom.Budget{Limit: about.Limit(), Sent: joint.sent, List: joint.list,
		TakeOut: func(id, why string) error { return joint.queue().TakeOut(id, why) }}, nil
}

func (joint *dogLogJoint) list(ctx context.Context) ([]cloudroom.Object, error) {
	store, _, err := joint.open()
	if err != nil {
		return nil, err
	}
	found, err := store.List(ctx, "")
	objects := make([]cloudroom.Object, len(found))
	for i, one := range found {
		objects[i] = cloudroom.Object{Path: one.Path, Bytes: one.Size}
	}
	return objects, joint.trouble(err)
}

// sent are the recordings whose films are in the storage, also while they are on their way out.
func (joint *dogLogJoint) sent() []cloudroom.Sent {
	queue, team := joint.queue(), joint.settings().Team
	if queue == nil {
		return nil
	}
	list := []cloudroom.Sent{}
	for _, entry := range queue.Entries() {
		if entry.Team != team {
			continue
		}
		one := cloudroom.Sent{ID: entry.Recording, Started: entry.Started, Kept: entry.Kept}
		for _, file := range entry.Files {
			if file.Kind != dogsync.KindVideo || file.Gone || !file.Stored {
				continue
			}
			one.Bytes += file.Bytes
			one.FilmSeconds += file.Seconds
			one.Films = append(one.Films, cloudroom.SentFilm{Camera: filmsCamera(file.Name), Blur: file.Version})
		}
		if len(one.Films) > 0 {
			recording, err := joint.recorder.dogLogRecording(entry.Recording)
			one.OnPC = err == nil && len(recording.Films) > 0
			list = append(list, one)
		}
	}
	return list
}

// filmsCamera is the camera of a film by the film's name: field-pc_2 is the second film of field-pc.
func filmsCamera(film string) string {
	name, number, found := strings.Cut(film, "_")
	if found && strings.Trim(number, "0123456789") == "" {
		return name
	}
	return film
}

// page answers for the part of the DogLog page about the room in the cloud.
func (joint *dogLogJoint) page() *cloudroom.Page {
	recorder := joint.recorder
	return &cloudroom.Page{Room: joint.room,
		Load: func() (cloudroom.Settings, []string, error) {
			chosen, err := settings.Load(recorder.folder)
			if err != nil {
				return cloudroom.Settings{}, nil, err
			}
			about, err := cloudroom.Read(chosen.Room)
			return about, chosen.Kinds, err
		},
		Save: func(about cloudroom.Settings, kinds []string) error {
			raw, err := json.Marshal(about)
			if err != nil {
				return err
			}
			_, err = settings.Change(recorder.folder, func(chosen *settings.Settings) error {
				chosen.Room, chosen.Kinds = raw, kinds
				return nil
			})
			return err
		},
		Budget: func() *cloudroom.Budget {
			if !joint.settings().On {
				return nil
			}
			budget, _ := joint.budget()
			return budget
		},
		Recordings: func() []doglog.Recording {
			list := []doglog.Recording{}
			for _, known := range recorder.List().Recordings {
				if recording, err := recorder.dogLogRecording(known.Id); err == nil && !known.GoingOn {
					list = append(list, recording)
				}
			}
			return list
		},
		State: func(id string) (string, string) {
			recorder.mutex.Lock()
			defer recorder.mutex.Unlock()
			if recording := recorder.find(id); recording != nil && recording.DogLog != nil {
				return recording.DogLog.State, recording.DogLog.Problem
			}
			return dogsync.StateOff, ""
		},
		Blur: func(camera string) string {
			told, err := recorder.blur.choices.For(camera)
			if err != nil || !told.Any() {
				return ""
			}
			return told.Version
		},
		// The ready copy has the blur of an earlier choice, and would go as it is. No film loses its blur here: what was seen
		// cannot be taken back.
		Again: func(id string) error {
			if err := recorder.BlurMore(id); err != nil {
				return err
			}
			return joint.queue().Add(id)
		},
		Priced: func() bool {
			chosen, err := settings.Load(recorder.folder)
			return err == nil && strings.Contains(chosen.Storage.Endpoint, ".r2.cloudflarestorage.com")
		},
	}
}

// share gives the only file of a film that may ever be sent: the film where its camera has no blur, and else the blurred copy.
func (joint *dogLogJoint) share(id string, film doglog.Film) (path, blur string, err error) {
	path, blur, err = joint.recorder.ShareFile(id, &RecordedCamera{Name: film.Camera, base: film.Name})
	if errors.Is(err, ErrBlurWaits) {
		err = fmt.Errorf("%w: Waiting for blur", dogsync.ErrNotYet)
	}
	return path, blur, err
}
