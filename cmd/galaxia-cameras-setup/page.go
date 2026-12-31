package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	style "github.com/DavidMasin/galaxia-fms/look"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed page.html
var page []byte

// view is what the page shows.
type view struct {
	Version   string   `json:"version"`
	Before    string   `json:"before"`    // Which computer it was set up as.
	ByAddress string   `json:"byAddress"` // Which computer has this one's address.
	Open      []string `json:"open"`      // Folders whose camera programs have to be closed first.
	Running   bool     `json:"running"`
	Step      string   `json:"step"`
	Done      *outcome `json:"done"`
	Problem   string   `json:"problem"`
}

type window struct {
	job     *Job
	was     string
	running bool
	problem string
}

// showSetup shows the page in a window until it is closed. The server answers this computer only, and only under an
// address that nobody else knows.
func showSetup(job *Job) error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := "/" + rand.Text()
	win := &window{job: job, was: job.before()}
	closed := make(chan struct{}, 1)
	server := &http.Server{Handler: win.routes(secret, listener.Addr().String(), closed), ReadHeaderTimeout: 10 * time.Second}
	go func() { log.Print(server.Serve(listener)) }()
	address := "http://" + listener.Addr().String() + secret + "/"
	if os.Getenv("GALAXIA_SETUP_NO_WINDOW") != "" {
		log.Printf("The page is at %s", address) // To look at the page in a browser while working on it.
		<-closed
		return nil
	}
	view, err := desktop.Open(desktop.Options{Title: windowTitle, URL: address, Width: 760, Height: 760,
		CloseQuestion: func() string {
			job.mutex.Lock()
			defer job.mutex.Unlock()
			if win.running {
				return "The camera programs are being installed. Close anyway?\n\nYou can run the setup program again afterwards."
			}
			return ""
		}})
	if err != nil {
		return err
	}
	if !view.Native() {
		<-closed // A browser's window says nothing by closing: the page's own button ends this.
		return nil
	}
	select {
	case <-view.Done():
	case <-closed:
		view.Close()
	}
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
	mux.HandleFunc("GET "+secret+"/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(win.view())
	})
	mux.HandleFunc("POST "+secret+"/install", func(w http.ResponseWriter, r *http.Request) {
		var chosen choices
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&chosen) != nil {
			http.Error(w, "the choices do not read", http.StatusBadRequest)
			return
		}
		win.install(chosen)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+secret+"/open", func(w http.ResponseWriter, r *http.Request) {
		win.job.mutex.Lock()
		done := win.job.done
		win.job.mutex.Unlock()
		if done != nil {
			_ = openPage(done.Page)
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

func (win *window) install(chosen choices) {
	job := win.job
	job.mutex.Lock()
	defer job.mutex.Unlock()
	if win.running {
		return
	}
	win.running, win.problem, job.step, job.done = true, "", "", nil
	go func() {
		err := job.run(chosen)
		job.mutex.Lock()
		defer job.mutex.Unlock()
		win.running = false
		if err != nil {
			win.problem = sentence(err.Error())
		}
	}()
}

func (win *window) view() view {
	addresses, _ := net.InterfaceAddrs()
	open := win.job.strangers()
	win.job.mutex.Lock()
	defer win.job.mutex.Unlock()
	return view{Version: version, Before: win.was, ByAddress: byAddress(addresses), Open: open, Running: win.running,
		Step: win.job.step, Done: win.job.done, Problem: win.problem}
}
