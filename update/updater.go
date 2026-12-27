package update

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"
)

//go:embed ui/update.js
var updateJs []byte

// Updater is the Update button of a program: it finds a newer version, brings it, and hands over to galaxia-setup.
// It does nothing by itself: every step begins with somebody pressing a button.
type Updater struct {
	Installation *Installation // nil for a program that is not installed; it then only says so.
	Version      string
	// Ready says why the programs must not be interrupted now, a match for example. It is asked before an update,
	// every few seconds during it, and once more right before the programs close.
	Ready func(ctx context.Context) error
	// Close closes the other programs of this installation that run, and returns all that are to run again,
	// this one too. After an error everything still runs.
	Close func(ctx context.Context) ([]Running, error)
	// Reopen undoes Close, when the change could not begin after all.
	Reopen func(programs []Running)
	// Quit ends this program.
	Quit func()

	mutex     sync.Mutex
	phase     string // "", checking, downloading, switching
	done      int64
	total     int64
	problem   string
	available *Available
	checked   time.Time
}

// Status is what the page shows.
type Status struct {
	Installed bool       `json:"installed"`
	Kind      string     `json:"kind,omitempty"`
	Version   string     `json:"version,omitempty"`
	Previous  string     `json:"previous,omitempty"`
	Folder    string     `json:"folder,omitempty"`
	Data      string     `json:"data,omitempty"`
	Last      *Result    `json:"last,omitempty"`
	Available *Available `json:"available,omitempty"`
	Newer     bool       `json:"newer"`
	Checked   *time.Time `json:"checked,omitempty"`
	Phase     string     `json:"phase"`
	Done      int64      `json:"done"`
	Total     int64      `json:"total"`
	Problem   string     `json:"problem,omitempty"`
}

var (
	errNotInstalled = errors.New("Galaxia is not installed on this computer: this program runs from a folder it was " +
		"copied to. Run the setup program once")
	errUnderWay = errors.New("an update is already under way")
)

// Status returns what is known now.
func (updater *Updater) Status() Status {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	status := Status{Phase: updater.phase, Done: updater.done, Total: updater.total, Problem: updater.problem}
	if updater.Installation == nil {
		return status
	}
	if updater.phase == "" {
		_ = updater.Installation.reload() // Keeps what it had if the file does not read.
	}
	installation := updater.Installation
	status.Installed, status.Kind, status.Version = true, installation.Kind.Title(), updater.Version
	status.Previous, status.Last = installation.Previous, installation.Last
	status.Folder, status.Data = installation.root, installation.Data
	if updater.available != nil {
		status.Available, status.Checked = updater.available, &updater.checked
		status.Newer = Compare(updater.available.Version, updater.Version) > 0
	}
	return status
}

// begin claims the updater for one job at a time.
func (updater *Updater) begin(phase string) error {
	if updater.Installation == nil {
		return errNotInstalled
	}
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	if updater.phase != "" {
		return errUnderWay
	}
	updater.phase, updater.problem, updater.done, updater.total = phase, "", 0, 0
	return nil
}

func (updater *Updater) end(err error) {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()
	updater.phase = ""
	if err != nil {
		updater.problem = err.Error()
		log.Printf("Update: %v", err)
	}
}

// Check asks GitHub for the newest version.
func (updater *Updater) Check(ctx context.Context) error {
	if err := updater.begin("checking"); err != nil {
		return err
	}
	available, err := Latest(ctx, updater.Installation.Kind)
	if err == nil {
		updater.mutex.Lock()
		updater.available, updater.checked = available, time.Now()
		updater.mutex.Unlock()
	}
	updater.end(err)
	return err
}

// Install brings the version the last check found and changes to it. It returns once that has begun.
func (updater *Updater) Install(ctx context.Context) error {
	updater.mutex.Lock()
	available := updater.available
	updater.mutex.Unlock()
	if updater.Installation == nil {
		return errNotInstalled
	}
	if available == nil {
		return errors.New("look for a new version first")
	}
	if Compare(available.Version, updater.Version) <= 0 {
		return errors.New("this is the newest version already")
	}
	if err := updater.ready(ctx); err != nil {
		return err
	}
	if err := updater.begin("downloading"); err != nil {
		return err
	}
	go func() {
		version, err := updater.fetch(available)
		if err == nil {
			err = updater.change(version)
		}
		updater.end(err)
	}()
	return nil
}

// Use changes to a version that is on this computer: the one before (Back), or one the setup program has unpacked.
func (updater *Updater) Use(ctx context.Context, version string) error {
	if updater.Installation == nil {
		return errNotInstalled
	}
	if !ValidVersion(version) || version == updater.Version {
		return errors.New("that version cannot be changed to")
	}
	if err := updater.ready(ctx); err != nil {
		return err
	}
	if err := updater.begin("switching"); err != nil {
		return err
	}
	go func() { updater.end(updater.change(version)) }()
	return nil
}

// Back changes to the version from before.
func (updater *Updater) Back(ctx context.Context) error {
	previous := updater.Status().Previous
	if updater.Installation != nil && previous == "" {
		return errors.New("there is no earlier version on this computer")
	}
	return updater.Use(ctx, previous)
}

func (updater *Updater) ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return updater.Ready(ctx)
}

// readyEvery is how often a download looks whether it may go on.
var readyEvery = 2 * time.Second

// fetch downloads and unpacks, and stops when a match begins: the field has better things to do then.
func (updater *Updater) fetch(available *Available) (string, error) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go func() {
		ticker := time.NewTicker(readyEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := updater.ready(ctx); err != nil && ctx.Err() == nil {
					cancel(errors.New("the update was stopped and nothing was changed: " + err.Error()))
				}
			}
		}
	}()
	return updater.Installation.Fetch(ctx, available, func(done, total int64) {
		updater.mutex.Lock()
		updater.done, updater.total = done, total
		updater.mutex.Unlock()
	})
}

// change closes the programs and leaves the rest to galaxia-setup, which is the one that stays.
func (updater *Updater) change(version string) error {
	updater.mutex.Lock()
	updater.phase = "switching"
	updater.mutex.Unlock()
	installation := updater.Installation
	if err := installation.Verify(version); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// Tried before anything closes: without administrator's rights, say, there would be nobody to go on.
	if err := installation.WritePlan(Plan{To: version}); err != nil {
		return errors.New("the programs' folder cannot be written to: close this program and start it again as " +
			"administrator")
	}
	if err := updater.ready(ctx); err != nil {
		return err
	}
	programs, err := updater.Close(ctx)
	if err != nil {
		return err
	}
	if err = installation.WritePlan(Plan{To: version, Programs: programs}); err == nil {
		command := exec.Command(installation.Setup(), "switch")
		command.Dir = installation.root
		goOn(command)
		if err = command.Start(); err == nil {
			_ = command.Process.Release()
			log.Printf("Closing to change from version %s to %s", updater.Version, version)
			updater.Quit()
			return nil
		}
	}
	_ = os.Remove(installation.root + string(os.PathSeparator) + planFile)
	updater.Reopen(programs)
	return err
}

// Register adds the button's requests to a program's server. guard wraps every one of them: they are for the
// person at this computer only.
func (updater *Updater) Register(mux *http.ServeMux, guard func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /update.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(updateJs)
	})
	mux.HandleFunc("GET /api/update", guard(func(w http.ResponseWriter, r *http.Request) { updater.answer(w, nil) }))
	mux.HandleFunc("POST /api/update/check", guard(func(w http.ResponseWriter, r *http.Request) {
		updater.answer(w, updater.Check(r.Context()))
	}))
	mux.HandleFunc("POST /api/update/install", guard(func(w http.ResponseWriter, r *http.Request) {
		updater.answer(w, updater.Install(r.Context()))
	}))
	mux.HandleFunc("POST /api/update/back", guard(func(w http.ResponseWriter, r *http.Request) {
		updater.answer(w, updater.Back(r.Context()))
	}))
	mux.HandleFunc("POST /api/update/use", guard(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request)
		updater.answer(w, updater.Use(r.Context(), request.Version))
	}))
}

func (updater *Updater) answer(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(updater.Status())
}
