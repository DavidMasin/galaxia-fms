package dogsync

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
)

// work brings DogLog in step with one recording. It can end anywhere, also by a power cut: every step is written down
// when it is done, and can be done again when that was not written.
func (queue *Queue) work(ctx context.Context, id string) error {
	entry := queue.get(id)
	if entry == nil {
		return nil
	}
	if entry.Out != "" {
		return queue.remove(ctx, entry)
	}
	recordings := queue.parts.Recordings()
	index := slices.IndexFunc(recordings, func(recording Recording) bool { return recording.Id == id })
	if index < 0 {
		return fmt.Errorf("%w: The recording cannot be found on the disk just now", ErrNotYet)
	}
	recording := recordings[index]
	if entry.Mark != recording.Mark || entry.Kept != recording.Kept { // Now, so that what changes from here on is seen.
		if err := queue.change(id, func(entry *Entry) { entry.Mark, entry.Kept = recording.Mark, recording.Kept }); err != nil {
			return err
		}
	}
	young := queue.now().Sub(recording.Ended) < logPatience
	if !recording.LogsKnown && young && !entry.Asked {
		return fmt.Errorf("%w: Waiting for the FMS to say which log belongs to it", ErrNotYet)
	}
	plan, err := queue.parts.Plan(ctx, id, entry.Asked)
	if err != nil {
		return err
	}
	registered := entry.Told != nil
	if !plan.Go && !registered {
		if len(entry.Files) > 0 { // An attempt from before the rule was changed would only cost room.
			return queue.takeOut(id, plan.Why, OutAll)
		}
		return queue.finish(ctx, entry, recording, Logs{}, StateOff, plan.Why)
	}
	if entry.Check {
		if err := queue.checkStorage(ctx, entry); err != nil {
			return err
		}
	}
	folder := queue.workFolder(id)
	logs, err := queue.logs(ctx, entry, recording, folder, young)
	if err != nil {
		return err
	}
	films := plan.Films
	if !plan.Go || entry.NoFilms {
		films = nil
	}
	files := slices.Concat(logs.Files, films)
	why := ""
	if entry.NoFilms {
		why = entry.OutWhy
	}
	if len(files) == 0 && len(entry.Files) == 0 {
		return queue.finish(ctx, entry, recording, logs, StateOff, cmp.Or(why, logs.Problem, "It has neither a film nor a log"))
	}
	about, err := queue.parts.Describe(ctx, id, files)
	if err != nil {
		return err
	}
	if entry.Key == "" {
		if about.Key == "" {
			return errors.New("The run has no name")
		}
		if err := queue.change(id, func(entry *Entry) { entry.Key = about.Key }); err != nil {
			return err
		}
	}
	done := func() {
		for _, film := range films {
			if film.Done != nil {
				film.Done()
			}
		}
	}
	err = queue.send(ctx, id, files, about)
	switch {
	case errors.Is(err, ErrStays):
		done()
		return queue.takeOut(id, plain(err), OutFilms) // And the logs go without them.
	case errors.Is(err, os.ErrNotExist):
		why = "A film is not on this computer any more, so it could not be sent"
	case err != nil:
		return err
	}
	if err := queue.register(ctx, id, about); err != nil {
		return err
	}
	if entry = queue.get(id); entry == nil || entry.Out != "" {
		return nil // Somebody has deleted it in the meantime; that is done next.
	}
	state := StateRegistered
	if entry.deleted() {
		state, why, logs.More = StateOff, "It was deleted in DogLog Studio. Send it again to put it back", false
	}
	why = cmp.Or(why, missing(entry), older(entry, films), plan.Why, logs.Problem, unsure(about))
	if err := queue.finish(ctx, entry, recording, logs, state, why); err != nil {
		return err
	}
	done()
	return nil
}

func (queue *Queue) workFolder(id string) string {
	return filepath.Join(queue.store.folder, workFolder, fileName(id))
}

// unsure says when a film may lie wrong on its log.
func unsure(about Description) string {
	for _, file := range about.Files {
		if file.Offset != nil && !file.Sure {
			return "The film may not lie exactly on the log"
		}
	}
	return ""
}

// missing says when somebody deleted a part of the run in Studio.
func missing(entry *Entry) string {
	if slices.ContainsFunc(entry.Files, func(file SentFile) bool { return file.Gone }) {
		return "A part of it was deleted in DogLog Studio. Send it again to put that back"
	}
	return ""
}

// older says when a film was made anew here after it was sent, as with more of it blurred.
func older(entry *Entry, films []Local) string {
	for _, film := range films {
		if sent := entry.file(film.Name); sent != nil && sent.Version != film.Version {
			return "A film was made anew after it was sent, as with another blur. Send it again to replace the one in DogLog"
		}
	}
	return ""
}

// logs gets the logs, and goes on without them when the FMS keeps the films waiting for too long.
func (queue *Queue) logs(ctx context.Context, entry *Entry, recording Recording, folder string, young bool) (Logs, error) {
	if !recording.LogsKnown {
		return Logs{More: true, Problem: "The FMS has not said yet which log belongs to it"}, nil
	}
	sent := map[string]string{}
	for _, file := range entry.Files {
		if file.Kind == KindLog && file.Stored {
			sent[file.Name] = file.Version
		}
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return Logs{}, err
	}
	logs, err := queue.parts.Logs(ctx, entry.Recording, folder, sent)
	if errors.Is(err, ErrNotYet) && !young {
		return Logs{More: true, Problem: plain(err)}, nil
	}
	return logs, err
}

// finish writes down that everything there is was sent, and when to look for a late log.
func (queue *Queue) finish(
	ctx context.Context, entry *Entry, recording Recording, logs Logs, state, problem string,
) error {
	err := queue.change(entry.Recording, func(entry *Entry) {
		if ctx.Err() != nil {
			return // Somebody has just asked for something else.
		}
		entry.State, entry.Problem, entry.Tries = state, problem, 0
		entry.Check, entry.Asked = false, false
		if entry.Out != "" {
			return // Somebody has just said so. It stays due.
		}
		if entry.Due = nil; logs.More && queue.now().Sub(recording.Ended) < logsMayComeFor {
			entry.Looks++
			entry.Due = queue.at(growing(lateLogFirst, lateLogMost, entry.Looks))
		}
	})
	if err == nil {
		_ = os.RemoveAll(queue.workFolder(entry.Recording)) // What cannot be deleted goes at the next tidying.
	}
	return err
}

// checkStorage looks whether the storage still has what was sent, and notes what has to be sent again.
func (queue *Queue) checkStorage(ctx context.Context, entry *Entry) error {
	for i := range entry.Files {
		file := &entry.Files[i]
		if !file.Stored || file.Gone {
			continue
		}
		size, err := queue.parts.Storage.Size(ctx, file.Path)
		if err != nil {
			return err
		}
		if size == file.Bytes {
			continue
		}
		file.Stored = false
		if err := queue.changeFile(entry.Recording, file.Name, func(file *SentFile) { file.Stored = false }); err != nil {
			return err
		}
	}
	return nil
}

func (queue *Queue) changeFile(id, name string, do func(file *SentFile)) error {
	return queue.change(id, func(entry *Entry) {
		if file := entry.file(name); file != nil {
			do(file)
		}
	})
}

// send brings into the storage what is not there yet. os.ErrNotExist says that all went but what is not on this computer
// any more.
func (queue *Queue) send(ctx context.Context, id string, files []Local, about Description) error {
	type ready struct {
		Local
		target string
		bytes  int64
	}
	var all []ready
	var bytes int64
	var gone error
	films := false
	for _, file := range files {
		entry := queue.get(id)
		sent := entry.file(file.Name)
		if sent != nil && (sent.Gone || sent.Stored && (sent.Version == file.Version || file.Kind == KindVideo && !entry.Asked)) {
			continue
		}
		if entry.deleted() {
			continue // Nor does a log that comes late go into a run that somebody deleted.
		}
		one := ready{Local: file, target: about.Files[file.Name].Path}
		if sent != nil {
			one.target = sent.Path
		}
		if one.target == "" {
			return fmt.Errorf("%s has no name in the storage", file.Name)
		}
		if file.Make != nil {
			if err := queue.change(id, func(entry *Entry) { entry.State, entry.Problem = StateCopying, "" }); err != nil {
				return err
			}
			var err error
			if one.Path, one.Version, err = file.Make(ctx); errors.Is(err, os.ErrNotExist) {
				gone = err
				continue
			} else if err != nil {
				return err
			}
		}
		info, err := os.Stat(one.Path)
		if errors.Is(err, os.ErrNotExist) {
			gone = err
			continue
		} else if err != nil {
			return err
		}
		one.bytes = info.Size()
		films = films || file.Kind == KindVideo
		bytes += one.bytes
		all = append(all, one)
	}
	if films {
		if err := queue.parts.Room(ctx, id, bytes); err != nil {
			return err
		}
	}
	for _, file := range all {
		if file.Make != nil { // The others can have taken an hour, and somebody can have chosen another blur in the meantime.
			var err error
			var info os.FileInfo
			if file.Path, file.Version, err = file.Make(ctx); err == nil {
				info, err = os.Stat(file.Path)
			}
			if errors.Is(err, os.ErrNotExist) {
				gone = err
				continue
			} else if err != nil {
				return err
			}
			file.bytes = info.Size()
		}
		// Written down before it begins: whatever is in the storage has to be known here, or nobody would ever remove it.
		if err := queue.change(id, func(entry *Entry) {
			entry.State, entry.Problem = StateCopying, ""
			sent := entry.file(file.Name)
			if sent == nil {
				entry.Files = append(entry.Files, SentFile{Name: file.Name, Kind: file.Kind, Path: file.target})
				sent = &entry.Files[len(entry.Files)-1]
			}
			// The old one may be half replaced from here on, so it counts as not there until the new one is.
			sent.Bytes, sent.Seconds, sent.Version, sent.Stored = file.bytes, file.Seconds, file.Version, false
		}); err != nil {
			return err
		}
		if err := queue.parts.Storage.Put(ctx, file.target, file.Path); errors.Is(err, os.ErrNotExist) {
			gone = err
			continue
		} else if err != nil {
			return err
		}
		if err := queue.changeFile(id, file.Name, func(file *SentFile) { file.Stored = true }); err != nil {
			return err
		}
	}
	return gone
}

// register makes Cloud know what is in the storage now, and say of it what is right now.
func (queue *Queue) register(ctx context.Context, id string, about Description) error {
	for {
		entry := queue.get(id)
		if entry == nil || entry.Out != "" {
			return nil
		}
		want, err := entry.wanted(about)
		if err != nil {
			return err
		}
		if want == nil || !entry.Check && entry.Tried == nil && same(entry.Told, want) {
			return nil
		}
		// One that was cut off, and said something else, is brought to its end first. Otherwise nobody could tell what it
		// changed from what a person changed.
		unfinished := entry.Tried != nil && !same(entry.Tried, want)
		if unfinished {
			want = entry.Tried
		}
		if err := queue.tellCloud(ctx, entry, want); err != nil || !unfinished {
			return err
		}
	}
}

// wanted is the run as Cloud should have it; nil when there is nothing in it.
func (entry *Entry) wanted(about Description) (*Record, error) {
	want := &Record{Key: entry.Key, Details: compact(about.Details)}
	for _, file := range entry.Files {
		told := entry.Told.file(file.Path)
		if told == nil && !file.Stored {
			continue
		}
		one := RecordFile{Kind: file.Kind, Path: file.Path, Bytes: file.Bytes}
		if told != nil { // It holds for a film that was deleted here to make room, as nobody describes that any more.
			one.Camera, one.Offset = told.Camera, told.Offset
			if !file.Stored {
				one.Bytes = told.Bytes
			}
		}
		if now, known := about.Files[file.Name]; known && file.Kind == KindVideo {
			if now.Offset != nil && (math.IsNaN(*now.Offset) || math.IsInf(*now.Offset, 0)) {
				return nil, errors.New("The film's place on the log could not be worked out")
			}
			one.Camera, one.Offset = now.Camera, now.Offset
		}
		want.Files = append(want.Files, one)
	}
	if len(want.Files) == 0 {
		return nil, nil
	}
	return want, nil
}

// tellCloud makes Cloud have a run, and notes what it was seen to have then.
func (queue *Queue) tellCloud(ctx context.Context, entry *Entry, want *Record) error {
	id := entry.Recording
	if err := queue.change(id, func(entry *Entry) { entry.Tried = want }); err != nil {
		return err
	}
	outcome, err := queue.parts.Cloud.Change(ctx, Change{Was: entry.Told, Tried: want, Want: want, Again: entry.Asked})
	if err != nil {
		return err
	}
	// Somebody deleted the run while a new file for it was on its way. That one has to go again, or Studio would find it
	// and make a run without a name of it.
	stray := func(path string) bool { return slices.Contains(outcome.Gone, path) && entry.Told.file(path) == nil }
	for _, file := range want.Files {
		if stray(file.Path) {
			if err := queue.parts.Storage.Remove(ctx, file.Path); err != nil {
				return err
			}
		}
	}
	if err := queue.change(id, func(entry *Entry) {
		if ctx.Err() != nil {
			return // Somebody has just asked for something else. Tried stays, so nothing is lost.
		}
		entry.RunId, entry.Told, entry.Tried = outcome.Id, want.without(stray), nil
		entry.markGone(outcome.Gone)
		for i := range entry.Files {
			if stray(entry.Files[i].Path) {
				entry.Files[i].Stored = false
			}
		}
	}); err != nil {
		return err
	}
	return ctx.Err()
}

func (entry *Entry) markGone(paths []string) {
	for i := range entry.Files {
		if entry.Told.file(entry.Files[i].Path) != nil || slices.Contains(paths, entry.Files[i].Path) {
			entry.Files[i].Gone = slices.Contains(paths, entry.Files[i].Path)
		}
	}
}

func same(a, b *Record) bool {
	return a != nil && b != nil && a.Key == b.Key && bytes.Equal(compact(a.Details), compact(b.Details)) &&
		slices.EqualFunc(a.Files, b.Files, func(a, b RecordFile) bool {
			offsets := a.Offset == nil && b.Offset == nil ||
				a.Offset != nil && b.Offset != nil && math.Abs(*a.Offset-*b.Offset) < 0.0005
			a.Offset, b.Offset = nil, nil
			return offsets && a == b
		})
}

func compact(details json.RawMessage) json.RawMessage {
	var result bytes.Buffer
	if json.Compact(&result, details) != nil {
		return nil
	}
	return result.Bytes()
}

// remove takes files away: out of the storage first. Studio looks through the storage by itself, and would put a file that
// only Cloud had forgotten into a new run without a name.
func (queue *Queue) remove(ctx context.Context, entry *Entry) error {
	id := entry.Recording
	leaves := func(file SentFile) bool { return entry.Out != OutFilms || file.Kind == KindVideo }
	// Whatever ever began to go there counts as tried: the program can have ended before the rest was written down.
	tried := &Record{Key: entry.Key}
	if last := cmp.Or(entry.Tried, entry.Told); last != nil {
		tried.Details = last.Details
	}
	for _, file := range entry.Files {
		if !leaves(file) {
			continue
		}
		if err := queue.parts.Storage.Remove(ctx, file.Path); err != nil {
			return err
		}
		tried.Files = append(tried.Files, RecordFile{Kind: file.Kind, Path: file.Path, Bytes: file.Bytes})
	}
	stay := entry.Told.without(func(path string) bool { return tried.file(path) != nil })
	outcome := Outcome{Id: entry.RunId}
	if len(tried.Files) > 0 {
		var err error
		outcome, err = queue.parts.Cloud.Change(ctx, Change{Was: entry.Told, Tried: tried, Want: stay})
		if err != nil {
			return err
		}
	}
	if entry.Out == OutForget {
		_ = os.RemoveAll(queue.workFolder(id))
		queue.mutex.Lock()
		defer queue.mutex.Unlock()
		if now := queue.entries[id]; now != nil && now.Out != OutForget {
			return nil // Somebody has said something else in the meantime.
		}
		if err := queue.store.forget(id); err != nil {
			return err
		}
		delete(queue.entries, id)
		return nil
	}
	return queue.change(id, func(now *Entry) {
		now.RunId, now.Told, now.Tried, now.Files = outcome.Id, stay, nil, slices.DeleteFunc(now.Files, leaves)
		if now.Out != entry.Out {
			return // Somebody has said something else in the meantime.
		}
		now.markGone(outcome.Gone)
		now.Out, now.Tries, now.Problem = "", 0, now.OutWhy
		now.NoFilms = true
		if entry.Out == OutFilms {
			now.State, now.Due = StateWaiting, queue.at(0) // For the logs.
			if stay != nil {
				now.State = StateRegistered
			}
		} else {
			now.State, now.Due = StateOff, nil
		}
	})
}
