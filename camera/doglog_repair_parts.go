package camera

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/repair"
	cloudroom "github.com/DavidMasin/galaxia-fms/doglog/room"
	dogruns "github.com/DavidMasin/galaxia-fms/doglog/runs"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"github.com/DavidMasin/galaxia-fms/load"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"time"
)

// What doglog/repair compares and mends: this computer's recordings as the queue knows them, the storage and the Cloud.

// keepInStep has a repair.Service while a storage is connected, and another one for another storage: what somebody wanted
// to catch up with in one must not go on in the next.
func (joint *dogLogJoint) keepInStep(ctx context.Context) {
	stop, team := func() {}, ""
	defer func() { stop() }()
	for ctx.Err() == nil {
		if now := joint.settings().Team; now != team {
			stop()
			stop, team = func() {}, now
			joint.recorder.Repair.Store(nil)
			if now != "" {
				hash := fnv.New64a()
				_, _ = hash.Write([]byte(now))
				folder := filepath.Join(joint.recorder.folder, dogLogFolder, fmt.Sprintf("repair-%x", hash.Sum64()))
				if err := os.MkdirAll(folder, 0o755); err != nil {
					log.Printf("DogLog: nothing can be mended: %s", plainDisk(err))
				} else {
					service := repair.New(repairCloud{joint}, repairStore{joint}, repairField{joint}, repairLimits{joint}, folder)
					with, cancel := context.WithCancel(ctx)
					stop = cancel
					joint.recorder.Repair.Store(service)
					go service.Run(with)
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

type repairCloud struct{ joint *dogLogJoint }

func (here repairCloud) Runs(ctx context.Context) (repair.Listing, error) {
	_, client, err := here.joint.open()
	if err != nil {
		return repair.Listing{}, err
	}
	have, err := client.Runs(ctx)
	if err != nil {
		return repair.Listing{}, here.joint.trouble(err)
	}
	list := repair.Listing{}
	add := func(files []doglog.File) {
		for _, file := range files {
			list.Files = append(list.Files, repair.File{ID: file.ID, RunID: file.RunID, Kind: string(file.Kind), Path: file.Path,
				Size: file.Size, Camera: file.Camera, Offset: file.Offset, Missing: file.Missing})
		}
	}
	for _, run := range have.Runs {
		list.Runs = append(list.Runs, repair.Run{ID: run.ID, Key: run.Key, Details: repairDetails(run.Details)})
		add(run.Files)
	}
	add(have.Loose)
	return list, nil
}

func repairDetails(details doglog.Details) (result repair.Details) {
	data, _ := json.Marshal(details)
	_ = json.Unmarshal(data, &result) // They have the same names, those of DogLog's API.
	return result
}

func (here repairCloud) Apply(ctx context.Context, changes []repair.Change) error {
	_, client, err := here.joint.open()
	if err != nil {
		return err
	}
	list := make([]doglog.Change, len(changes))
	for i, change := range changes {
		var run doglog.RunRef
		if change.Run != nil {
			run = doglog.RunRef{ID: change.Run.ID, Key: change.Run.Key}
		}
		var file doglog.FileRef
		if change.File != nil {
			file.Path = change.File.Path
		}
		var details *doglog.Details
		if change.Details != nil {
			details = &doglog.Details{}
			data, _ := json.Marshal(change.Details)
			_ = json.Unmarshal(data, details)
		}
		switch change.Type {
		case "add":
			add := doglog.Add{Kind: doglog.Kind(change.Kind), Path: change.Path, Size: change.Size, Details: details,
				Camera: change.Camera, Offset: change.Offset}
			if change.Run != nil {
				add.Run = &run
			}
			list[i] = add
		case "update":
			list[i] = doglog.Update{File: file, Camera: change.Camera, Offset: change.Offset}
		case "details":
			if details == nil {
				return fmt.Errorf("a change without details")
			}
			list[i] = doglog.SetDetails{Run: run, Details: *details}
		case "assign":
			list[i] = doglog.Assign{File: file, Run: run}
		case "remove":
			list[i] = doglog.Remove{File: file}
		default:
			return fmt.Errorf("there is no change called %q", change.Type)
		}
	}
	return here.joint.trouble(client.Apply(ctx, list))
}

type repairStore struct{ joint *dogLogJoint }

func (here repairStore) List(ctx context.Context) ([]repair.Object, error) {
	found, err := here.joint.list(ctx)
	objects := make([]repair.Object, len(found))
	for i, one := range found {
		objects[i] = repair.Object{Path: one.Path, Size: one.Bytes}
	}
	return objects, err
}

func (here repairStore) Ours(ctx context.Context, path string) (bool, error) {
	store, _, err := here.joint.open()
	if err != nil {
		return false, err
	}
	info, err := store.Stat(ctx, path)
	return info.Ours, here.joint.trouble(err)
}

type repairLimits struct{ joint *dogLogJoint }

func (here repairLimits) MayCopy() (bool, string) {
	if here.joint.settings().Paused {
		return false, "Sending to DogLog is paused."
	}
	now := load.Now()
	return now.MayCopy && !now.Streaming, now.Why
}

func (here repairLimits) Room(ctx context.Context) (int64, error) {
	budget, err := here.joint.budget()
	if err != nil {
		return 0, err
	}
	return budget.Left(ctx)
}

type repairField struct{ joint *dogLogJoint }

func (here repairField) Send(_ context.Context, id string) error { return here.joint.queue().Add(id) }

func (here repairField) Recordings(ctx context.Context) ([]repair.Recording, error) {
	joint := here.joint
	chosen, err := settings.Load(joint.recorder.folder)
	if err != nil {
		return nil, err
	}
	about, err := cloudroom.Read(chosen.Room)
	if err != nil {
		return nil, err
	}
	team, entries := joint.settings().Team, map[string]dogsync.Entry{}
	for _, entry := range joint.queue().Entries() {
		if entry.Team == team {
			entries[entry.Recording] = entry
		}
	}
	list := []repair.Recording{}
	for _, known := range joint.recorder.List().Recordings {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		recording, err := joint.recorder.dogLogRecording(known.Id)
		if err != nil {
			continue // Deleted just now.
		}
		one := repair.Recording{ID: known.Id, Name: known.Match, Started: known.Started, Kept: recording.Kept, Goes: true,
			Busy: known.GoingOn}
		for _, film := range recording.Films {
			one.Bytes += film.Bytes
		}
		if known.GoingOn {
			list = append(list, one)
			continue
		}
		lined, err := joint.recorder.LineUp(known.Id)
		if err != nil {
			return nil, err
		}
		entry, queued := entries[known.Id]
		if queued && entry.State == dogsync.StateProblem {
			one.Problem = entry.Problem
		}
		one.Busy = queued && entry.State != dogsync.StateProblem &&
			(entry.Asked || entry.Out != "" || entry.State == dogsync.StateWaiting || entry.State == dogsync.StateCopying)
		if queued && len(entry.Files) > 0 {
			sentBefore(&one, entry)
			for i, file := range entry.Files {
				if file.Kind == dogsync.KindVideo {
					offset := lined.Film(file.Name + ".mp4").Seconds
					one.Files[i].Offset = &offset
				}
			}
			list = append(list, one)
			continue
		}
		plan := joint.room.Plan(recording, about, chosen.Kinds)
		one.Goes, one.Why = plan.Goes, plan.Why
		if queued && entry.State == dogsync.StateOff && entry.Problem != "" {
			one.Goes, one.Why = false, entry.Problem // As one that was taken out to make room.
		}
		run := dogruns.For(recording, dogruns.Options{Start: lined.Zero, Event: chosen.Event, CameraNames: chosen.CameraNames})
		one.Run, one.Details = run.Key, repairDetails(run.Details)
		for _, film := range plan.Films {
			for _, named := range run.Films {
				if named.Name == film.Name {
					offset := lined.Film(film.Name + ".mp4").Seconds
					one.Files = append(one.Files, repair.WantedFile{Kind: dogsync.KindVideo, Path: named.Path, Size: film.About,
						Camera: named.Camera, Offset: &offset})
				}
			}
		}
		list = append(list, one)
	}
	return list, nil
}

// sentBefore says what was sent, under the names that it was sent with.
func sentBefore(one *repair.Recording, entry dogsync.Entry) {
	one.Run = entry.Key
	told := map[string]dogsync.RecordFile{}
	if entry.Told != nil {
		_ = json.Unmarshal(entry.Told.Details, &one.Details)
		for _, file := range entry.Told.Files {
			told[file.Path] = file
		}
	}
	for _, file := range entry.Files {
		before, registered := told[file.Path]
		one.Files = append(one.Files, repair.WantedFile{Kind: file.Kind, Path: file.Path, Size: file.Bytes,
			Camera: before.Camera, SentOffset: before.Offset, Registered: registered})
	}
}
