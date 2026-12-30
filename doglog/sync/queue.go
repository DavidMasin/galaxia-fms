package dogsync

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	lookEvery = 5 * time.Second
	// How long the films wait for it to be settled which logs belong to them, and those logs for the FMS.
	logPatience = 10 * time.Minute
	notYetAgain = 30 * time.Second
	// The robot's own log can come this late, when the robot was switched off after driving.
	logsMayComeFor = 3 * 24 * time.Hour
	lateLogFirst   = time.Minute
	lateLogMost    = time.Hour
	// After something failed for one recording, and after nobody answered or this computer was refused.
	problemFirst = time.Minute
	problemMost  = 6 * time.Hour
	laterFirst   = 15 * time.Second
	laterMost    = 5 * time.Minute
	deniedFirst  = time.Minute
	deniedMost   = 15 * time.Minute
	tidyEvery    = 12 * time.Hour
	workFolder   = "work"
)

// Status is the queue as a whole.
type Status struct {
	Connected bool   `json:"connected"`
	Paused    bool   `json:"paused"`
	Storage   string `json:"storage"`
	Waiting   int    `json:"waiting"` // Recordings that will go by themselves.
	Failed    int    `json:"failed"`  // Those with a problem of their own.
	Problem   string `json:"problem"` // Why none goes, though they should.
	Why       string `json:"why"`     // What copying waits for just now, when that is as it should be.
}

// Queue sends recordings, one after the other. What it is told and what it did is on the disk, so it goes on where it
// was when the program starts again.
type Queue struct {
	parts Parts
	store store
	now   func() time.Time
	woken chan struct{}
	// Read without a lock, as those who ask must never wait for a disk.
	status atomic.Pointer[Status]

	mutex   sync.Mutex // Also held while an entry is written.
	entries map[string]*Entry
	// What is being worked on, and how to end that.
	working string
	cancel  context.CancelFunc
	// Nothing is done before, as nobody answered; and how often in a row, and what is wrong.
	hold    time.Time
	holds   int
	problem string

	// Only for the worker.
	looked bool // Since the program started.
	tidied time.Time
}

// New reads the queue that is in the folder, and makes one when there is none.
func New(folder string, parts Parts) (*Queue, error) {
	queue := &Queue{parts: parts, store: store{folder: folder}, now: time.Now, woken: make(chan struct{}, 1)}
	if parts.Now != nil {
		queue.now = parts.Now
	}
	queue.status.Store(&Status{})
	var err error
	if queue.entries, err = queue.store.load(); err != nil {
		return nil, err
	}
	for _, entry := range queue.entries {
		entry.rest()
	}
	return queue, nil
}

// Run works until the context ends.
func (queue *Queue) Run(ctx context.Context) {
	for _, entry := range queue.Entries() {
		queue.parts.Show(entry.Recording, entry.state())
	}
	for ctx.Err() == nil {
		if queue.Round(ctx) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-queue.woken:
		case <-time.After(lookEvery):
		}
	}
}

// Wake makes the queue look at once.
func (queue *Queue) Wake() {
	select {
	case queue.woken <- struct{}{}:
	default:
	}
}

// Status never waits.
func (queue *Queue) Status() Status { return *queue.status.Load() }

// Entries are copies of all that is known, in the order in which they are worked on.
func (queue *Queue) Entries() []Entry {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	entries := make([]Entry, 0, len(queue.entries))
	for _, entry := range queue.sorted() {
		entries = append(entries, *entry.clone())
	}
	return entries
}

func (queue *Queue) sorted() []*Entry {
	entries := make([]*Entry, 0, len(queue.entries))
	for _, entry := range queue.entries {
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, order)
	return entries
}

// Add sends a recording because a person asks for it, or asks for it again: then all of it goes back to where it should be,
// also what was deleted in Studio. Nothing may call it by itself; that is what Again is for.
func (queue *Queue) Add(id string) error {
	settings := queue.parts.Settings()
	if !settings.On {
		return ErrNotConnected
	}
	recordings := queue.parts.Recordings()
	index := slices.IndexFunc(recordings, func(recording Recording) bool { return recording.Id == id })
	if index < 0 {
		return ErrNoRecording
	}
	queue.mutex.Lock()
	entry := queue.entries[id]
	if entry == nil || entry.Team != settings.Team {
		entry = newEntry(recordings[index], settings)
		entry.Older = true
	}
	entry = entry.clone()
	entry.Check, entry.Asked, entry.NoFilms, entry.Out, entry.OutWhy = true, true, false, "", ""
	for i := range entry.Files {
		entry.Files[i].Gone = false
	}
	entry.Tries, entry.Looks, entry.Due = 0, 0, queue.at(0)
	if entry.State != StateRegistered {
		entry.State, entry.Problem = StateWaiting, ""
	}
	entry.At = queue.now()
	err := queue.put(entry)
	if err == nil && queue.working == id {
		queue.cancel() // It begins again, as what it is doing was decided before.
	}
	queue.hold, queue.holds = time.Time{}, 0
	queue.mutex.Unlock()
	if err != nil {
		return err
	}
	queue.parts.Show(id, entry.state())
	queue.Wake()
	return nil
}

// Again looks at a recording once more, as when somebody has corrected how a film lies on its log. One that the queue does
// not have, or that stays here, is left as it is.
func (queue *Queue) Again(id string) {
	queue.mutex.Lock()
	if entry := queue.entries[id]; entry != nil && entry.Told != nil && entry.Out == "" {
		entry = entry.clone()
		entry.Due, entry.Tries = queue.at(0), 0
		if err := queue.put(entry); err != nil {
			log.Printf("DogLog: %v", err)
		}
	}
	queue.mutex.Unlock()
	queue.Wake()
}

// TakeOut takes a recording's films out of the storage and of Cloud. They stay on this computer, and are not sent again
// unless somebody asks. The logs stay in DogLog. why is for people.
func (queue *Queue) TakeOut(id, why string) error { return queue.takeOut(id, why, OutFilms) }

// Deleting is said before a person's wish to delete a recording is done here, and taken back when that did not work.
// Should the program end in between, the wish is not lost.
func (queue *Queue) Deleting(id string, begins bool) error {
	err := queue.change(id, func(entry *Entry) { entry.Deleting = begins })
	if errors.Is(err, ErrNoRecording) {
		return nil // Nothing of it was ever to be sent.
	}
	return err
}

// Deleted is for a recording that a person has deleted here: it goes everywhere.
func (queue *Queue) Deleted(id string) error { return queue.takeOut(id, "It was deleted", OutForget) }

func (queue *Queue) takeOut(id, why, what string) error {
	queue.mutex.Lock()
	entry := queue.entries[id]
	if entry == nil {
		queue.mutex.Unlock()
		if what == OutForget {
			return nil
		}
		return ErrNoRecording
	}
	rank := []string{"", OutFilms, OutAll, OutForget}
	if slices.Index(rank, entry.Out) > slices.Index(rank, what) {
		queue.mutex.Unlock()
		return nil // More than that is on its way out already. Above all, nothing takes back a person's Delete.
	}
	entry = entry.clone()
	entry.Out, entry.OutWhy = what, why
	entry.Tries, entry.Due, entry.At = 0, queue.at(0), queue.now()
	err := queue.put(entry)
	if err == nil && queue.working == id {
		queue.cancel()
	}
	queue.mutex.Unlock()
	queue.Wake()
	return err
}

// at is a moment from now. The mutex may be held.
func (queue *Queue) at(later time.Duration) *time.Time {
	at := queue.now().Add(later)
	return &at
}

// put keeps an entry, first on the disk. The mutex is held.
func (queue *Queue) put(entry *Entry) error {
	if err := queue.store.save(entry); err != nil {
		return errors.New("The list of what goes to DogLog could not be written: " + plain(err))
	}
	queue.entries[entry.Recording] = entry
	return nil
}

// change changes an entry and shows it. Without it, or with a disk that does not take it, the worker has to stop.
func (queue *Queue) change(id string, do func(entry *Entry)) error {
	queue.mutex.Lock()
	entry := queue.entries[id]
	if entry == nil {
		queue.mutex.Unlock()
		return ErrNoRecording
	}
	before := entry.state()
	entry = entry.clone()
	do(entry)
	if state := entry.state(); state != before {
		entry.At = queue.now()
	}
	err := queue.put(entry)
	after := entry.state()
	queue.mutex.Unlock()
	if err == nil && after != before {
		queue.parts.Show(id, after)
	}
	return err
}

func (queue *Queue) get(id string) *Entry {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	if entry := queue.entries[id]; entry != nil {
		return entry.clone()
	}
	return nil
}

// Round looks what there is to do and does the first of it. It returns false when there was nothing.
func (queue *Queue) Round(ctx context.Context) bool {
	settings := queue.parts.Settings()
	if settings.On {
		queue.look(settings)
	}
	queue.tell()
	if !settings.On || settings.Paused {
		return false
	}
	next := queue.next(settings.Team)
	if next == "" {
		queue.tidy(ctx)
		return false
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	queue.mutex.Lock()
	queue.working, queue.cancel = next, cancel
	queue.mutex.Unlock()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		queue.watch(work, cancel, settings)
	}()
	err := queue.work(work, next)
	stopped := work.Err() != nil // By somebody, and not by what went wrong.
	cancel()
	<-watched
	queue.mutex.Lock()
	queue.working, queue.cancel = "", nil
	queue.mutex.Unlock()
	if stopped { // It goes on another time, where it is.
		_ = queue.change(next, (*Entry).rest)
	} else {
		queue.after(next, err)
	}
	queue.tell()
	return ctx.Err() == nil
}

// watch ends the work when somebody turns DogLog off or to another storage, or wants a pause.
func (queue *Queue) watch(work context.Context, cancel context.CancelFunc, before Settings) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-work.Done():
			return
		case <-ticker.C:
			if now := queue.parts.Settings(); !now.On || now.Paused || now.Team != before.Team {
				cancel()
			}
			queue.tell()
		}
	}
}

func newEntry(recording Recording, settings Settings) *Entry {
	return &Entry{Recording: recording.Id, Team: settings.Team, Started: recording.Started, Ended: recording.Ended,
		Kept: recording.Kept, State: StateWaiting}
}

// look brings the entries in step with the recordings.
func (queue *Queue) look(settings Settings) {
	known, shown := map[string]bool{}, map[string]State{}
	recordings := queue.parts.Recordings()
	queue.mutex.Lock()
	for _, recording := range recordings {
		known[recording.Id] = true
		entry := queue.entries[recording.Id]
		if entry != nil && entry.Deleting && !queue.looked { // The program ended before it was deleted.
			entry = entry.clone()
			entry.Deleting = false
			if err := queue.put(entry); err != nil {
				queue.problem = err.Error()
				break
			}
		}
		switch {
		case entry == nil || entry.Team != settings.Team:
			if !recording.Ended.After(settings.Since) {
				continue
			}
			entry = newEntry(recording, settings)
			entry.Due, entry.At = queue.at(0), queue.now()
		case entry.Out == "" && entry.Mark != recording.Mark && (entry.Due == nil || entry.Due.After(queue.now())) &&
			entry.State != StateProblem && entry.Tries == 0:
			entry = entry.clone()
			entry.Due = queue.at(0)
		default:
			continue
		}
		if err := queue.put(entry); err != nil {
			queue.problem = err.Error()
			break
		}
		shown[recording.Id] = entry.state()
	}
	missing := []string{}
	for id, entry := range queue.entries {
		if !known[id] && entry.Out == "" && (entry.Due != nil || entry.Deleting) {
			missing = append(missing, id)
		}
	}
	queue.looked = true
	queue.mutex.Unlock()
	for id, state := range shown {
		queue.parts.Show(id, state)
	}
	for _, id := range missing {
		if queue.parts.Deleted(id) {
			queue.gone(id)
		}
	}
}

// gone is for a recording that this computer deleted to make room. What is in DogLog stays there.
func (queue *Queue) gone(id string) {
	entry := queue.get(id)
	if entry == nil {
		return
	}
	if entry.Deleting {
		_ = queue.Deleted(id)
		return
	}
	registered := entry.Told != nil
	if !registered && len(entry.Files) > 0 {
		// Files that no run has are of no use to anybody.
		_ = queue.takeOut(id, "It was deleted here to make room, before all of it was sent", OutForget)
		return
	}
	if !registered {
		queue.mutex.Lock()
		defer queue.mutex.Unlock()
		if now := queue.entries[id]; now == nil || now.Out != "" {
			return // A person's Delete has just been told.
		}
		if err := queue.store.forget(id); err == nil {
			delete(queue.entries, id)
		}
		return
	}
	_ = queue.change(id, func(entry *Entry) {
		if entry.Out == "" {
			entry.Due, entry.State = nil, StateRegistered
		}
	})
}

// next is the recording to work on now, or empty.
func (queue *Queue) next(team string) string {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	now := queue.now()
	if now.Before(queue.hold) {
		return ""
	}
	for _, entry := range queue.sorted() {
		if entry.Team == team && entry.Due != nil && !entry.Due.After(now) {
			return entry.Recording
		}
	}
	return ""
}

// tell brings the status up to date.
func (queue *Queue) tell() {
	settings := queue.parts.Settings()
	status := Status{Connected: settings.On, Paused: settings.On && settings.Paused}
	if settings.On {
		queue.mutex.Lock()
		status.Storage, status.Problem = settings.Name, queue.problem
		for _, entry := range queue.entries {
			if entry.Team != settings.Team || entry.Due == nil {
				continue
			}
			if entry.Out != "" || entry.State == StateWaiting || entry.State == StateCopying {
				status.Waiting++
			} else if entry.State == StateProblem {
				status.Failed++
			}
		}
		queue.mutex.Unlock()
		if status.Waiting > 0 {
			status.Why = queue.parts.Why()
		}
	}
	queue.status.Store(&status)
}

// growing is the time to wait after so many failures in a row.
func growing(first, most time.Duration, times int) time.Duration {
	return min(first<<min(max(times-1, 0), 20), most)
}

// after notes how the work on a recording ended, and when to go on.
func (queue *Queue) after(id string, err error) {
	if err == nil {
		queue.mutex.Lock()
		queue.hold, queue.holds, queue.problem = time.Time{}, 0, ""
		queue.mutex.Unlock()
		return
	}
	text := plain(err)
	later, denied := errors.Is(err, ErrLater), errors.Is(err, ErrDenied)
	if later || denied {
		first, most := laterFirst, laterMost
		if denied {
			first, most = deniedFirst, deniedMost
		}
		queue.mutex.Lock()
		if queue.problem != text {
			log.Printf("DogLog: %s", text)
		}
		queue.holds++
		queue.hold, queue.problem = queue.now().Add(growing(first, most, queue.holds)), text
		queue.mutex.Unlock()
	}
	saveErr := queue.change(id, func(entry *Entry) {
		switch {
		case later || denied:
			entry.rest()
			if entry.State == StateWaiting {
				entry.Problem = text
			}
		case errors.Is(err, ErrNotYet):
			entry.Due = queue.at(notYetAgain)
			entry.rest()
			if entry.State == StateWaiting {
				entry.Problem = text
			}
		default:
			if entry.Problem != text {
				log.Printf("DogLog: a recording has a problem: %s", text)
			}
			entry.Tries++
			entry.Due = queue.at(growing(problemFirst, problemMost, entry.Tries))
			entry.State, entry.Problem = StateProblem, text
		}
	})
	if saveErr != nil && !errors.Is(saveErr, ErrNoRecording) {
		queue.mutex.Lock()
		queue.holds++
		queue.hold = queue.now().Add(growing(laterFirst, laterMost, queue.holds))
		queue.problem = plain(saveErr)
		queue.mutex.Unlock()
	}
}

// tidy cleans up while nothing is being sent.
func (queue *Queue) tidy(ctx context.Context) {
	now := queue.now()
	queue.mutex.Lock()
	held, wanted := now.Before(queue.hold), map[string]bool{}
	for _, entry := range queue.entries {
		for _, file := range entry.Files {
			wanted[file.Path] = entry.Out == "" && !file.Stored
		}
	}
	queue.mutex.Unlock()
	if held || now.Sub(queue.tidied) < tidyEvery {
		return
	}
	queue.tidied = now
	if err := queue.parts.Storage.Tidy(ctx, func(path string) bool { return wanted[path] }); err != nil {
		log.Printf("DogLog: uploads that were cut off could not be cleaned up: %s", plain(err))
	}
	_ = os.RemoveAll(filepath.Join(queue.store.folder, workFolder)) // Nothing is being worked on.
}
