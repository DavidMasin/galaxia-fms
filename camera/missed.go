package camera

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

// Every enable that the FMS saw becomes a recording. EnableFollower films nearly all of them. What it leaves out is found
// here some seconds later, by comparing the recordings with what the FMS tells: its events say of every enable when it was,
// also of one that was shorter than a second. It is saved from the cameras' last minute, which is in memory. With that gone
// too there is a recording without a film, which says why and has what the robot told.

const (
	askMissedEvery = 2 * time.Second
	// The FMS's list of the robot's recordings is needed where its events are gone, as after it started again.
	askListEvery = 10 * time.Second
	// Enables this close to each other are one film, as in EnableFollower.
	joinMissed = recordAfterEnable
	// So long after an enable its own film is there or it is not, and what came after it is in memory too.
	missedSettles = recordAfterEnable + 2*time.Second
	// What is this old must be saved now, whatever may still come.
	missedAtRisk = keepTape - 10*time.Second
	// A shorter hole in what is filmed is not worth an entry of its own.
	leastMissed = time.Second
	// The FMS's events and its recordings do not say exactly the same moments.
	missedSlack = time.Second
	// What happened while this program was away for longer is not told one by one.
	mostAway   = 15 * time.Minute
	missedFile = "missed.json"
	// So much is given to the disk at once, so that the films of now get their turn in between.
	missedPiece = 1 << 20
	whyNoCamera = "No camera sent a video"
)

// Afterwards is what a recording says that was made after what it shows.
type Afterwards struct {
	Recovered bool   `json:"recovered,omitempty"` // Saved from the cameras' last minute, after the robot was enabled.
	Short     bool   `json:"short,omitempty"`     // The robot was enabled for less than a second.
	NoFilm    string `json:"no_film,omitempty"`   // Why there is no film, only what the robot told.
}

// span is a stretch of time, by this computer's clock.
type span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func (one span) length() time.Duration { return one.To.Sub(one.From) }

func (one span) meets(other span) bool { return one.From.Before(other.To) && other.From.Before(one.To) }

// without gives what is left of a stretch outside of others.
func (one span) without(others []span) []span {
	left := []span{one}
	for _, other := range others {
		var next []span
		for _, part := range left {
			if !part.meets(other) {
				next = append(next, part)
				continue
			}
			if part.From.Before(other.From) {
				next = append(next, span{part.From, other.From})
			}
			if other.To.Before(part.To) {
				next = append(next, span{other.To, part.To})
			}
		}
		left = next
	}
	return left
}

type modeAt struct {
	mode string
	at   time.Time
}

// robotEnabled is one time that the robot was enabled, by the FMS's clock until it is compared with the films.
type robotEnabled struct {
	span
	goesOn bool
	modes  []modeAt
}

// missedNotes is what has to be known after a restart: what was deleted since must not come back.
type missedNotes struct {
	Since   time.Time `json:"since"`   // Nothing before this is looked at; zero while enables are not recorded.
	Decided []span    `json:"decided"` // Enables that are done with.
}

// MissedEnables finds the enables that are on no film.
type MissedEnables struct {
	fms      *FmsFollower
	recorder *Recorder

	// Only for its own goroutine.
	notes    missedNotes
	began    time.Time
	lastSeq  uint64
	answered time.Time // By the FMS's clock.
	now      *robotEnabled
	seen     []robotEnabled // From the events, oldest first.
	listed   []robotEnabled // From the FMS's recordings.
	listAt   time.Time      // When to ask for those again.
	lost     time.Time      // When the FMS did not answer the last time.
	ahead    time.Duration  // The FMS's clock, as in the last round.
}

// NewMissedEnables makes one that asks the same FMS as the given follower.
func NewMissedEnables(fms *FmsFollower, recorder *Recorder) *MissedEnables {
	missed := &MissedEnables{fms: fms, recorder: recorder, began: recorder.now()}
	data, err := os.ReadFile(filepath.Join(recorder.folder, missedFile))
	if err == nil {
		err = json.Unmarshal(data, &missed.notes)
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("Could not read %s, so what happened before now is not looked at: %v", missedFile, err)
		}
		missed.notes = missedNotes{}
	}
	return missed
}

// Run looks for them until the context ends.
func (missed *MissedEnables) Run(ctx context.Context) {
	for {
		wait := askMissedEvery
		if err := missed.look(ctx); err != nil {
			missed.lost = missed.recorder.now()
			if wait = askLostEvery; isRefused(err) {
				wait = askLogsLater // One from before it knew the robot, or one that does not tell this program.
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// look does one round. A round that did not hear everything decides nothing.
func (missed *MissedEnables) look(ctx context.Context) error {
	recorder := missed.recorder
	recorder.mutex.Lock()
	wanted, now := recorder.choices.Enables, recorder.now()
	recorder.mutex.Unlock()
	if !wanted {
		if !missed.notes.Since.IsZero() {
			missed.notes = missedNotes{}
			missed.write()
		}
		return nil
	}
	if missed.notes.Since.IsZero() {
		missed.notes.Since = now
		missed.write()
	}
	if oldest := now.Add(-mostAway); missed.notes.Since.Before(oldest) {
		missed.notes.Since = oldest
	}
	if missed.fms.matchRuns() && !missed.fms.records {
		missed.notes.Since = now // Somebody chose that matches are not filmed.
	}
	if ahead := missed.fms.ahead(); (ahead - missed.ahead).Abs() > missedSlack {
		// One of the clocks was set. What was told by the old time cannot be found on the films any more, and another
		// minute's film would be worse than none.
		if missed.ahead = ahead; !missed.answered.IsZero() {
			missed.seen, missed.now, missed.listAt, missed.notes.Since = nil, nil, time.Time{}, now
		}
	}
	if err := missed.askEvents(ctx); err != nil {
		missed.listAt = time.Time{}
		return err
	}
	if !now.Before(missed.listAt) {
		if err := missed.askList(ctx); err != nil {
			return err
		}
		missed.listAt = now.Add(askListEvery)
	}
	missed.compare()
	return nil
}

// askEvents reads when the robot was enabled and disabled since the last time.
func (missed *MissedEnables) askEvents(ctx context.Context) error {
	for {
		var answer struct {
			Events  []fmsEvent `json:"events"`
			LastSeq uint64     `json:"lastSeq"`
			More    bool       `json:"more"`
		}
		path := "/api/v1/events?types=robot.enabled,robot.disabled&since=" + strconv.FormatUint(missed.lastSeq, 10)
		if err := missed.fms.request(ctx, http.MethodGet, path, nil, &answer); err != nil {
			return err
		}
		if answer.LastSeq < missed.lastSeq {
			// The FMS has started again. It tells anew of a robot that is still enabled, and since when.
			missed.lastSeq, missed.listAt = 0, time.Time{}
			missed.disabled(missed.answered)
			continue
		}
		for _, event := range answer.Events {
			missed.lastSeq = event.Seq
			missed.take(event)
		}
		if !answer.More || len(answer.Events) == 0 {
			missed.lastSeq = answer.LastSeq
			missed.answered = missed.recorder.now().Add(missed.fms.ahead())
			return nil
		}
	}
}

func (missed *MissedEnables) take(event fmsEvent) {
	var data struct {
		Mode string    `json:"mode"`
		At   time.Time `json:"at"`
	}
	if json.Unmarshal(event.Data, &data) != nil || data.At.IsZero() || data.At.After(event.Time) {
		data.At = event.Time
	}
	if event.Type == "robot.disabled" {
		missed.disabled(data.At)
		return
	}
	if missed.now == nil {
		missed.now = &robotEnabled{span: span{From: data.At}, goesOn: true}
	}
	if len(missed.now.modes) < maxMarks {
		missed.now.modes = append(missed.now.modes, modeAt{data.Mode, data.At})
	}
}

func (missed *MissedEnables) disabled(at time.Time) {
	if missed.now == nil {
		return
	}
	one := *missed.now
	missed.now = nil
	if one.To, one.goesOn = at, false; !one.To.After(one.From) {
		one.To = one.From.Add(time.Millisecond)
	}
	missed.seen = append(missed.seen, one)
}

// askList reads the same from the FMS's recordings of the robot, which outlast a restart.
func (missed *MissedEnables) askList(ctx context.Context) error {
	var answer struct {
		Recordings []robotEnable `json:"recordings"`
	}
	if err := missed.fms.requestWith(ctx, missed.fms.patient, http.MethodGet, enableListPath, nil, &answer); err != nil {
		if isRefused(err) {
			return nil // The events are enough most of the time.
		}
		return err
	}
	missed.listed = nil
	for _, recording := range slices.Backward(answer.Recordings) {
		var one *robotEnabled
		end := func(at time.Time) {
			if one != nil && at.After(one.From) {
				one.To = at
				missed.listed = append(missed.listed, *one)
			}
			one = nil
		}
		for _, mode := range recording.Modes {
			if mode.Mode == disabledMode {
				end(recording.at(mode.At))
				continue
			}
			if one == nil {
				one = &robotEnabled{span: span{From: recording.at(mode.At)}}
			}
			one.modes = append(one.modes, modeAt{mode.Mode, recording.at(mode.At)})
		}
		if one != nil {
			// Whether it is still enabled is what the events say; this is up to when it was for sure.
			end(recording.at(recording.Seconds))
		}
	}
	return nil
}

// enables gives all that is known, by this computer's clock and with the same one told twice put together.
func (missed *MissedEnables) enables(now time.Time) []robotEnabled {
	ahead := missed.fms.ahead()
	since := missed.notes.Since
	missed.seen = slices.DeleteFunc(missed.seen, func(one robotEnabled) bool {
		return one.To.Add(-ahead).Before(since.Add(-time.Minute))
	})
	all := slices.Clone(missed.seen)
	if missed.now != nil {
		one := *missed.now
		one.To = now.Add(ahead)
		all = append(all, one)
	}
	all = append(all, missed.listed...)
	slices.SortStableFunc(all, func(a, b robotEnabled) int { return a.From.Compare(b.From) })
	var result []robotEnabled
	for _, one := range all {
		one.From, one.To, one.modes = one.From.Add(-ahead), one.To.Add(-ahead), slices.Clone(one.modes)
		for i := range one.modes {
			one.modes[i].at = one.modes[i].at.Add(-ahead)
		}
		if one.To.After(now) {
			one.To = now
		}
		if one.From.Before(since) {
			one.From = since
		}
		if !one.To.After(one.From) {
			continue
		}
		if len(result) > 0 {
			// Two that are told apart by less than the slack are most likely one that is told twice.
			if last := &result[len(result)-1]; one.From.Before(last.To.Add(missedSlack / 2)) {
				last.goesOn = last.goesOn || one.goesOn
				if one.To.After(last.To) {
					last.To = one.To
				}
				last.modes = joinModes(last.modes, one.modes)
				continue
			}
		}
		result = append(result, one)
	}
	return result
}

func joinModes(modes, more []modeAt) []modeAt {
	for _, one := range more {
		if !slices.ContainsFunc(modes, func(known modeAt) bool {
			return known.mode == one.mode && known.at.Sub(one.at).Abs() < missedSlack
		}) {
			modes = append(modes, one)
		}
	}
	slices.SortStableFunc(modes, func(a, b modeAt) int { return a.at.Compare(b.at) })
	return modes
}

// compare finds what is on no film, and saves it when nothing better can come any more, or when it is about to be lost.
func (missed *MissedEnables) compare() {
	recorder := missed.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.clockAhead == nil || recorder.disk.stuck() {
		return // The next round.
	}
	now := recorder.now()
	missed.explain()
	enables := missed.enables(now)
	covers := missed.covers(now)
	decided := false
	for len(enables) > 0 {
		// Those that follow each other closely belong together.
		count := 1
		for count < len(enables) && enables[count].From.Sub(enables[count-1].To) <= joinMissed {
			count++
		}
		group := enables[:count]
		enables = enables[count:]
		if missed.settle(group, covers, now) {
			decided = true
		}
	}
	if decided {
		oldest := now.Add(-2 * mostAway)
		missed.notes.Decided = slices.DeleteFunc(missed.notes.Decided, func(one span) bool { return one.To.Before(oldest) })
		missed.write()
	}
}

// explain says why there is no film in a recording that began when no camera sent a video. The caller holds the mutex.
func (missed *MissedEnables) explain() {
	for _, recording := range slices.Backward(missed.recorder.list) {
		if recording.ended().Before(missed.notes.Since) {
			return
		}
		if recording.Kind == KindEnable && !recording.GoingOn && len(recording.Cameras) == 0 && recording.NoFilm == "" {
			recording.NoFilm = whyNoCamera
			missed.recorder.saveChange(recording)
		}
	}
}

// covers are the times that need nothing more. What somebody records by hand does not count: each enable
// has a film of its own beside it.
func (missed *MissedEnables) covers(now time.Time) []span {
	var covers []span
	for _, recording := range missed.recorder.list {
		if recording.Kind == KindClip || recording.Kind == KindHand || recording.discard {
			continue
		}
		film := span{recording.Started, recording.ended()}
		if recording.GoingOn && recording.Seconds == 0 {
			film.To = now
		}
		covers = append(covers, film)
	}
	for _, one := range missed.notes.Decided {
		covers = append(covers, span{one.From.Add(-missedSlack), one.To.Add(missedSlack)})
	}
	return covers
}

// settle does what is to be done about enables that belong together, and says whether anything was decided. The caller
// holds the recorder's mutex.
func (missed *MissedEnables) settle(group []robotEnabled, covers []span, now time.Time) bool {
	last := group[len(group)-1]
	settled := !last.goesOn && now.Sub(last.To) >= missedSettles
	// Pieces that follow each other are one film; a film in between makes them two.
	type hole struct {
		parts   []span
		enables []robotEnabled
		whole   bool // One of them is in no recording at all.
	}
	var holes []hole
	for _, one := range group {
		parts := one.without(covers)
		alone := len(parts) == 1 && parts[0] == one.span
		for _, part := range parts {
			if !alone && part.length() < leastMissed {
				continue
			}
			if count := len(holes); count > 0 {
				before := &holes[count-1]
				from := before.parts[len(before.parts)-1].To
				between := span{from, part.From}
				if part.From.Sub(from) <= joinMissed && !slices.ContainsFunc(covers, between.meets) {
					before.parts, before.whole = append(before.parts, part), before.whole || alone
					if known := before.enables[len(before.enables)-1]; known.span != one.span {
						before.enables = append(before.enables, one)
					}
					continue
				}
			}
			holes = append(holes, hole{[]span{part}, []robotEnabled{one}, alone})
		}
	}
	if missed.throwsAway(span{group[0].From, last.To}) {
		return false // Its film goes on, and will be gone when it ends.
	}
	if !settled {
		// While it may still get its own film, only what would be lost is saved.
		if len(holes) == 0 || now.Sub(holes[0].parts[0].From.Add(-recordBefore)) < missedAtRisk {
			return false
		}
	}
	for _, hole := range holes {
		first, last := hole.parts[0], hole.parts[len(hole.parts)-1]
		missed.save(span{first.From, last.To}, hole.enables, hole.whole, now)
		if !settled {
			missed.notes.Decided = append(missed.notes.Decided, hole.parts...)
		}
	}
	if settled {
		for _, one := range group {
			missed.decide(one.span)
		}
	}
	return settled || len(holes) > 0
}

// throwsAway says whether a film goes on that will not be kept.
func (missed *MissedEnables) throwsAway(part span) bool {
	return slices.ContainsFunc(missed.recorder.sessions, func(one *session) bool {
		return one.discard && part.To.After(one.Started)
	})
}

// decide notes that nothing more has to be done about an enable.
func (missed *MissedEnables) decide(one span) {
	for _, known := range missed.notes.Decided {
		if !one.From.Before(known.From) && !one.To.After(known.To) {
			return
		}
	}
	missed.notes.Decided = append(missed.notes.Decided, one)
}

// savedTape is what one camera's memory still has of a time.
type savedTape struct {
	camera *RecordedCamera
	start  []byte
	pieces []tapePiece
	began  time.Time // When its first picture was taken.
}

// save makes a recording of what the cameras still remember, or one that says why there is no film. The caller holds the
// recorder's mutex.
func (missed *MissedEnables) save(what span, enables []robotEnabled, whole bool, now time.Time) {
	recorder := missed.recorder
	end := what.To.Add(recordAfterEnable)
	if end.After(now) {
		end = now
	}
	tapes := recorder.remembered(what, end)
	if len(tapes) == 0 && !whole {
		return // The rest of it is on a film, and nothing can be done about this part.
	}
	why := missed.why(what)
	told := slices.IndexFunc(recorder.missed, func(one MissedEnable) bool {
		return one.Started.Before(what.To.Add(missedSlack)) && one.Started.After(what.From.Add(-missedSlack))
	})
	if told >= 0 {
		why = recorder.missed[told].Why // EnableFollower knows better.
	}
	film, err := recorder.start(KindEnable, enableName, what.From)
	if err != nil {
		if told < 0 && whole {
			recorder.missed = slices.Insert(recorder.missed, 0, MissedEnable{what.From, what.length().Seconds(), err.Error()})
			recorder.missed = recorder.missed[:min(len(recorder.missed), mostMissed)]
		}
		return
	}
	if told >= 0 {
		recorder.missed = slices.Delete(recorder.missed, told, told+1)
	}
	// It is over already: nothing that the cameras send from now on belongs to it.
	recorder.sessions = slices.DeleteFunc(recorder.sessions, func(one *session) bool { return one == film })
	recording := film.Recording
	recording.Started = what.From.Add(-recordBefore) // As startFrom has it.
	recording.Seconds = math.Round(end.Sub(recording.Started).Seconds()*1000) / 1000
	recording.Marks = missedMarks(recording, enables)
	on := time.Duration(0)
	for _, one := range enables {
		on += one.length()
		if one.length() < shortestEnable && recorder.touches.on(now) > 0 {
			recorder.touches.count-- // EnableFollower counted it as one without a film.
		}
	}
	recording.Short = on < shortestEnable
	if recording.Recovered = len(tapes) > 0; !recording.Recovered {
		recording.NoFilm = why
	}
	var files []*writing
	for _, tape := range tapes {
		camera := tape.camera
		camera.StartsAt = tape.began.Sub(recording.Started).Seconds()
		recording.Cameras = append(recording.Cameras, camera)
		camera.base = recordedName(recording, camera)
		files = append(files, &writing{camera: camera, path: filepath.Join(film.folder, camera.base)})
		recorder.usedBytes += camera.Bytes
	}
	recorder.save(recording)
	if recording.Recovered {
		log.Printf("Saving a film of the robot enabled at %s from what %d cameras remember",
			what.From.Format(time.TimeOnly), len(tapes))
	} else {
		log.Printf("No film of the robot enabled at %s: %s", what.From.Format(time.TimeOnly), why)
	}
	recorder.finishing.Add(1)
	go func() {
		for i, tape := range tapes {
			recorder.writeTape(files[i], tape)
		}
		recorder.finish(recording, files)
	}()
}

// remembered is what the cameras' memory has of a time, for those that saw something of it. The caller holds the mutex.
func (recorder *Recorder) remembered(what span, end time.Time) []savedTape {
	var tapes []savedTape
	// A second more, as a video can only begin at a whole picture.
	from := what.From.Add(-recordBefore - time.Second)
	for _, name := range recorder.cameraNames() {
		tape := recorder.tapes[name]
		saved := savedTape{start: tape.start, camera: &RecordedCamera{Name: name, Problem: "Nothing was recorded"}}
		for _, piece := range tape.pieces {
			taken := tape.taken(piece.at, piece.data)
			if taken.Before(from) || taken.After(end) {
				continue
			}
			if len(saved.pieces) == 0 {
				saved.began = taken
			}
			saved.pieces = append(saved.pieces, piece)
			saved.camera.Bytes += int64(len(piece.data))
		}
		if len(saved.pieces) > 0 && saved.began.Before(what.To) {
			tapes = append(tapes, saved)
		}
	}
	return tapes
}

// why says why there is no film at all.
func (missed *MissedEnables) why(what span) string {
	switch {
	case what.From.Before(missed.began):
		return whyNotRunning
	case len(missed.recorder.tapes) == 0:
		return whyNoCamera
	case missed.recorder.now().Sub(what.To) < keepTape:
		return "The cameras had only just started"
	case what.From.Before(missed.lost):
		return whyFmsLost
	}
	return whyLate
}

func missedMarks(recording *Recording, enables []robotEnabled) []Mark {
	marks := []Mark{}
	add := func(at time.Time, text string) {
		seconds := math.Round(at.Sub(recording.Started).Seconds()*100) / 100
		if len(marks) < maxMarks {
			marks = append(marks, Mark{At: max(seconds, 0), Kind: "phase", Text: text})
		}
	}
	for _, one := range enables {
		before := ""
		for _, mode := range one.modes {
			name := modeNames[mode.mode]
			if name == "" {
				name = "Enabled"
			}
			if name != before {
				add(mode.at, name)
			}
			before = name
		}
		if !one.goesOn {
			add(one.To, "Disabled")
		}
	}
	return marks
}

// writeTape writes what a camera remembered, a little at a time: the films that are being made now come first. It does not
// count as video that waits for the disk, which would cost those their pictures.
func (recorder *Recorder) writeTape(writing *writing, tape savedTape) {
	recorder.disk.add(func() {
		file, err := os.Create(writing.path + unfinished)
		if err != nil {
			recorder.broken(writing, err)
			return
		}
		writing.file = file
		recorder.append(writing, tape.start)
	})
	for next := 0; next < len(tape.pieces); {
		first, size := next, 0
		for next < len(tape.pieces) && size < missedPiece {
			size += len(tape.pieces[next].data)
			next++
		}
		pieces := tape.pieces[first:next]
		recorder.disk.add(func() {
			for _, piece := range pieces {
				recorder.append(writing, piece.data)
			}
		})
		recorder.disk.flush()
	}
	recorder.disk.add(func() {
		if writing.file != nil {
			_ = writing.file.Close()
			writing.file = nil
		}
	})
}

// write keeps the notes for the next start.
func (missed *MissedEnables) write() {
	data, err := json.Marshal(missed.notes)
	if err != nil {
		return
	}
	path := filepath.Join(missed.recorder.folder, missedFile)
	missed.recorder.disk.add(func() {
		if err := replaceFile(path, data); err != nil {
			log.Printf("Could not write %s: %v", missedFile, plainDisk(err))
		}
	})
}
