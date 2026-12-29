package repair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	// Path is where the service answers on the computer that has the recordings.
	Path = "/recordings/doglog/"
	// How many findings are mended with one request.
	fixesAtOnce = 50
	// After so many refusals in a row there is something wrong with all of them.
	mostRefusals  = 3
	catchUpFile   = "doglog-catch-up.json"
	checking      = "checking"
	repairing     = "repairing"
	oneAtATime    = "It is at work already. Wait until that is done."
	NotConnected  = "DogLog is not connected on this computer yet."
	checkAtMost   = 5 * time.Minute
	repairAtMost  = 15 * time.Minute
	lookEvery     = 2 * time.Second
	askLimitEvery = 10 * time.Second
	againAfter    = time.Minute
)

// Failed is a finding that could not be mended.
type Failed struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// Repaired is what came of the last repair.
type Repaired struct {
	Done   int      `json:"done"`
	Asked  int      `json:"asked"` // Recordings that are sent again now, one after the other.
	Failed []Failed `json:"failed"`
	// Changed is how many were not touched, as things had changed since they were shown.
	Changed int `json:"changed"`
}

// CatchUp is how far sending the older recordings is.
type CatchUp struct {
	On      bool   `json:"on"`
	Days    int    `json:"days"` // Only recordings of the last days; 0 for all.
	Now     string `json:"now,omitempty"`
	Sent    int    `json:"sent"`
	Waiting int    `json:"waiting"`
	Why     string `json:"why,omitempty"`     // Why it waits, or how it ended.
	Problem string `json:"problem,omitempty"` // Why it stopped without having sent all.
}

// State is everything a page or a command shows.
type State struct {
	Connected bool      `json:"connected"`
	Busy      string    `json:"busy"`
	CheckedAt time.Time `json:"checked_at,omitzero"`
	Problem   string    `json:"problem,omitempty"`
	Report    *Report   `json:"report,omitempty"`
	Repaired  *Repaired `json:"repaired,omitempty"`
	Push      CatchUp   `json:"push"`
}

// Service checks, repairs and catches up, for one page and the commands of galaxia-camera.
type Service struct {
	cloud  Cloud
	store  Store
	field  Field
	limits Limits
	folder string // For what must survive a restart.

	look, askLimit, again time.Duration // The constants, but for tests.

	mutex sync.Mutex
	state State
	// asked are recordings that a repair wants sent again, whether or not it catches up.
	asked   map[string]bool
	stopNow context.CancelFunc
	wake    chan struct{}
	ctx     context.Context
	working sync.WaitGroup
}

type kept struct {
	On    bool     `json:"on"`
	Days  int      `json:"days"`
	Asked []string `json:"asked"`
}

// New makes a service that keeps its few notes in a folder. Nothing is sent before Run.
func New(cloud Cloud, store Store, field Field, limits Limits, folder string) *Service {
	service := &Service{cloud: cloud, store: store, field: field, limits: limits, folder: folder, look: lookEvery,
		askLimit: askLimitEvery, again: againAfter, asked: map[string]bool{}, wake: make(chan struct{}, 1)}
	service.state.Connected = true
	var before kept
	if data, err := os.ReadFile(filepath.Join(folder, catchUpFile)); err == nil && json.Unmarshal(data, &before) == nil {
		service.state.Push.On, service.state.Push.Days = before.On, before.Days
		for _, id := range before.Asked {
			service.asked[id] = true
		}
	}
	return service
}

// Run works until the context ends, and goes on with what a restart cut off.
func (service *Service) Run(ctx context.Context) {
	service.mutex.Lock()
	service.ctx = ctx
	service.mutex.Unlock()
	service.wakeUp()
	service.catchUp(ctx)
	service.working.Wait()
}

func (service *Service) wakeUp() {
	select {
	case service.wake <- struct{}{}:
	default:
	}
}

// keep writes down what a restart must not lose. The caller holds the mutex.
func (service *Service) keep() error {
	asked := sorted(service.asked)
	data, _ := json.Marshal(kept{service.state.Push.On, service.state.Push.Days, asked})
	path := filepath.Join(service.folder, catchUpFile)
	if err := os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// State gives a copy that nobody changes any more.
func (service *Service) State() State {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.state
}

// compareNow asks all three. DogLog comes before the storage and the storage before this computer: a recording that is
// being sent meanwhile then has a file without a record, and never a record that seems to have no file.
func (service *Service) compareNow(ctx context.Context) (Report, error) {
	before, err := service.field.Recordings(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("the recordings here cannot be read: %w", err)
	}
	listing, err := service.cloud.Runs(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("DogLog's list cannot be read: %w", err)
	}
	objects, err := service.store.List(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("the storage cannot be read: %w", err)
	}
	recordings, err := service.field.Recordings(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("the recordings here cannot be read: %w", err)
	}
	// What was sent while the lists were read is in one and not in the other.
	busy := map[string]bool{}
	for _, recording := range before {
		busy[recording.ID] = recording.Busy
	}
	for i := range recordings {
		recordings[i].Busy = recordings[i].Busy || busy[recordings[i].ID]
	}
	report := compare(recordings, listing, objects)
	for i := range report.Findings {
		finding := &report.Findings[i]
		if finding.Recording != "" || len(finding.Changes) == 0 || finding.Changes[0].Type != "add" {
			continue
		}
		ours, err := service.store.Ours(ctx, finding.Path)
		if err != nil {
			return Report{}, fmt.Errorf("the storage cannot be read: %w", err)
		}
		if !ours {
			finding.Fix, finding.Changes = "", nil
			finding.Says = "It is in the storage among Galaxia's files, and Galaxia did not put it there."
		}
	}
	return report, nil
}

func (service *Service) keepReport(report Report, err error) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.state.Problem = ""; err != nil {
		service.state.Problem = sentence(err)
		return
	}
	service.state.Report, service.state.CheckedAt = &report, time.Now()
}

// start does something that takes a while, unless something else is going on.
func (service *Service) start(what string, atMost time.Duration, work func(context.Context)) error {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.ctx == nil || service.ctx.Err() != nil {
		return errors.New("the program is starting or stopping")
	}
	if service.state.Busy != "" {
		return errors.New(oneAtATime)
	}
	service.state.Busy = what
	service.working.Go(func() {
		ctx, cancel := context.WithTimeout(service.ctx, atMost)
		defer cancel()
		work(ctx)
		service.mutex.Lock()
		service.state.Busy = ""
		service.mutex.Unlock()
	})
	return nil
}

// Check compares the lists. State tells when it is done.
func (service *Service) Check() error {
	return service.start(checking, checkAtMost, func(ctx context.Context) {
		service.keepReport(service.compareNow(ctx))
	})
}

// Repair mends the findings with these ids, as far as they are still as they were shown.
func (service *Service) Repair(ids []string) error {
	if len(ids) == 0 {
		return errors.New("choose what to mend")
	}
	return service.start(repairing, repairAtMost, func(ctx context.Context) { service.repair(ctx, ids) })
}

func (service *Service) repair(ctx context.Context, ids []string) {
	report, err := service.compareNow(ctx)
	if err != nil {
		service.keepReport(report, err)
		return
	}
	result := &Repaired{Failed: []Failed{}}
	fixes, sends := []Finding{}, []string{}
	for _, finding := range report.Findings {
		if finding.Fix == "" || !slices.Contains(ids, finding.ID) {
			continue
		}
		if finding.send {
			sends = append(sends, finding.Recording)
		} else {
			fixes = append(fixes, finding)
		}
	}
	result.Changed = len(ids) - len(fixes) - len(sends)
	why := map[string]string{}
	refusals := 0
	for group := range slices.Chunk(fixes, fixesAtOnce) {
		changes := []Change{}
		for _, finding := range group {
			changes = append(changes, finding.Changes...)
		}
		if err := service.cloud.Apply(ctx, changes); err == nil {
			continue
		}
		// One change that DogLog does not take must not keep the others from it.
		for _, finding := range group {
			for _, change := range finding.Changes {
				err := service.cloud.Apply(ctx, []Change{change})
				if err == nil {
					refusals = 0
					continue
				}
				why[finding.ID] = sentence(err)
				refusals++
				break
			}
			if refusals >= mostRefusals || ctx.Err() != nil {
				break
			}
		}
		if refusals >= mostRefusals || ctx.Err() != nil {
			break
		}
	}
	// Only a new look says what took effect: an answer can be lost after the change was made.
	after, err := service.compareNow(ctx)
	service.keepReport(after, err)
	still := map[string]bool{}
	for _, finding := range after.Findings {
		still[finding.ID] = true
	}
	for _, finding := range fixes {
		reason := why[finding.ID]
		if err == nil && !still[finding.ID] {
			result.Done++
			continue
		}
		if reason == "" {
			reason = "It was not done, or DogLog does not show it yet. Check again."
		}
		result.Failed = append(result.Failed, Failed{finding.ID, reason})
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.state.Repaired = result
	if len(sends) > 0 {
		for _, id := range sends {
			service.asked[id] = true
		}
		result.Asked = len(sends)
		if err := service.keep(); err != nil {
			service.state.Problem = sentence(err)
		}
		service.wakeUp()
	}
}

// CatchUp starts or stops sending the recordings that were never sent. A recording that is on its way when it is
// stopped still arrives.
func (service *Service) CatchUp(on bool, days int) error {
	if days < 0 || days > 3650 {
		return errors.New("days is 0 to 3650")
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.state.Push = CatchUp{On: on, Days: days, Sent: service.state.Push.Sent}
	if on {
		service.state.Push.Sent = 0
	} else {
		clear(service.asked)
	}
	if service.stopNow != nil {
		service.stopNow()
	}
	service.wakeUp()
	return service.keep()
}

// ServeHTTP answers what is under Path. It changes things only for pages and programs of this computer; whoever puts
// it behind an address has checked the Host, and that a page of another site did not send the request.
func (service *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if host, _, _ := net.SplitHostPort(r.RemoteAddr); !net.ParseIP(host).IsLoopback() {
		http.Error(w, "this is only for the computer that has the recordings", http.StatusForbidden)
		return
	}
	what := r.URL.Path[min(len(Path), len(r.URL.Path)):]
	if what == "repair.json" && r.Method == http.MethodGet {
		if service == nil {
			answer(w, http.StatusOK, State{Problem: NotConnected})
			return
		}
		answer(w, http.StatusOK, service.State())
		return
	}
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
		return
	}
	var request struct {
		IDs  []string `json:"ids"`
		On   *bool    `json:"on"`
		Days int      `json:"days"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&request)
	switch {
	case err != nil:
		answer(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return
	case service == nil:
		err = errors.New(NotConnected)
	case what == "check":
		err = service.Check()
	case what == "repair":
		err = service.Repair(request.IDs)
	case what == "push" && request.On == nil:
		err = errors.New("say whether it is to be on")
	case what == "push":
		err = service.CatchUp(*request.On, request.Days)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		answer(w, http.StatusConflict, map[string]string{"error": sentence(err)})
		return
	}
	answer(w, http.StatusOK, service.State())
}

func answer(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
