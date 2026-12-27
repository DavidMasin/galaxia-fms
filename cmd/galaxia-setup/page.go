package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	style "github.com/DavidMasin/galaxia-fms/look"
	"github.com/DavidMasin/galaxia-fms/update"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed page.html
var page []byte

// view is what the page shows.
type view struct {
	Job       *Job     `json:"job"`
	Kind      string   `json:"kind"`
	Field     bool     `json:"field"`
	Version   string   `json:"version"`
	Installed string   `json:"installed"` // The version that is installed, or "".
	HasData   bool     `json:"hasData"`   // The data folder holds data of an installation from before.
	Open      []string `json:"open"`      // Programs to close first.
	Looking   bool     `json:"looking"`   // Older copies are still looked for.
	Older     []Older  `json:"older"`
	Running   bool     `json:"running"`
	Step      string   `json:"step"`
	Done      string   `json:"done"`
	Problem   string   `json:"problem"`
}

type window struct {
	job     *Job
	older   []Older
	looking bool
	running bool
	problem string
}

// showSetup shows the page in a window until it is closed. The server answers this computer only, and only under an
// address that nobody else knows: on the field computer this program runs as administrator.
func showSetup(job *Job) error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := "/" + rand.Text()
	win := &window{job: job, looking: true}
	go func() {
		older := job.findOlder()
		job.mutex.Lock()
		win.older, win.looking = older, false
		job.mutex.Unlock()
	}()
	closed := make(chan struct{}, 1)
	server := &http.Server{Handler: win.routes(secret, listener.Addr().String(), closed),
		ReadHeaderTimeout: 10 * time.Second}
	go func() { log.Print(server.Serve(listener)) }()
	address := "http://" + listener.Addr().String() + secret + "/"
	if os.Getenv("GALAXIA_SETUP_NO_WINDOW") != "" {
		log.Printf("The page is at %s", address) // To look at the page in a browser while working on it.
		<-closed
		return nil
	}
	view, err := desktop.Open(desktop.Options{Title: windowTitle, URL: address, Width: 760, Height: 780,
		CloseQuestion: func() string {
			job.mutex.Lock()
			defer job.mutex.Unlock()
			if win.running {
				return "Galaxia is being installed. Close anyway?\n\nYou can run the setup program again afterwards."
			}
			return ""
		}})
	if err != nil {
		return err
	}
	if view.Native() {
		select {
		case <-view.Done():
		case <-closed:
			view.Close()
		}
		return nil
	}
	<-closed // A browser's window says nothing by closing: the page's own button ends this.
	return nil
}

func (win *window) routes(secret, host string, closed chan struct{}) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+secret+"/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET "+secret+"/base.css", fieldctl.BaseCssHandler)
	style.Handle(mux, secret+"/")
	mux.HandleFunc("GET "+secret+"/state", func(w http.ResponseWriter, r *http.Request) { reply(w, win.view()) })
	mux.HandleFunc("POST "+secret+"/look", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Folder string `json:"folder"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&request)
		folder := filepath.Clean(strings.Trim(strings.TrimSpace(request.Folder), `"`))
		older := look(folder, win.job.release.Kind)
		if older == nil {
			http.Error(w, "This folder holds none of "+strings.Join(telling[win.job.release.Kind], ", ")+".",
				http.StatusNotFound)
			return
		}
		win.job.mutex.Lock()
		win.older = append([]Older{*older}, win.older...)
		win.job.mutex.Unlock()
		reply(w, older)
	})
	mux.HandleFunc("POST "+secret+"/install", func(w http.ResponseWriter, r *http.Request) {
		var choices struct {
			From     string `json:"from"`
			AtSignIn bool   `json:"atSignIn"`
			StartFms bool   `json:"startFms"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&choices) != nil {
			http.Error(w, "the choices do not read", http.StatusBadRequest)
			return
		}
		job := win.job
		job.mutex.Lock()
		defer job.mutex.Unlock()
		if !win.running {
			job.From, job.AtSignIn, job.StartFms = choices.From, choices.AtSignIn, choices.StartFms
			win.running, win.problem = true, ""
			go func() {
				err := job.run()
				job.mutex.Lock()
				defer job.mutex.Unlock()
				win.running = false
				if err != nil {
					win.problem = sentence(err.Error())
				}
			}()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+secret+"/close", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		select {
		case closed <- struct{}{}:
		default:
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Another site's page cannot reach this under a name of its own.
		if r.Host != host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func (win *window) view() view {
	job := win.job
	// Asked for without the lock: it takes a moment when a program does not answer.
	open := job.open()
	installed := ""
	if installation, err := update.Open(job.Root); err == nil {
		installed = installation.Current
	}
	job.mutex.Lock()
	defer job.mutex.Unlock()
	return view{Job: job, Kind: job.release.Kind.Title(), Field: job.release.Kind == update.FieldPc,
		Version: job.release.Version, Installed: installed, HasData: look(job.Data, job.release.Kind) != nil,
		Open: open, Looking: win.looking, Older: win.older, Running: win.running, Step: job.step, Done: job.done,
		Problem: win.problem}
}
