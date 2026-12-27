// Package setup is the page that makes a board a field device: choose a kit, see what to buy and how to wire it, load the
// firmware over USB, say where it stands, and try it. A pretended board (package pretend) takes the place of a real one
// for a person without hardware. The program around it is cmd/galaxia-device-setup.
package setup

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits/pretend"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultPort is where the page is on this computer.
const DefaultPort = 8795

//go:embed static
var staticFiles embed.FS

// Setup is the page and what it remembers while it runs.
type Setup struct {
	boards *boards
	ports  func() ([]Port, error)
	mu     sync.Mutex
	// pretended is the board without hardware, one at a time.
	pretended *pretend.Board
}

// New returns a Setup that uses this computer's USB ports.
func New() *Setup { return &Setup{boards: newBoards(nil), ports: listPorts} }

// Close lets go of the ports and switches a pretended board off.
func (s *Setup) Close() {
	s.boards.closeAll()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pretended != nil {
		s.pretended.Close()
		s.pretended = nil
	}
}

// Handler serves the page to this computer only.
func (s *Setup) Handler() http.Handler {
	files, _ := fs.Sub(staticFiles, "static")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /api/kits", func(w http.ResponseWriter, r *http.Request) {
		version, _, err := kits.Firmware()
		if err != nil {
			refuse(w, err)
			return
		}
		answer(w, map[string]any{
			"kits": kits.All(), "groups": kits.Groups, "partKinds": kits.PartKinds(), "firmware": version,
		})
	})
	mux.HandleFunc("POST /api/plan", s.plan)
	mux.HandleFunc("GET /api/ports", func(w http.ResponseWriter, r *http.Request) {
		ports, err := s.ports()
		if err != nil {
			refuse(w, err)
			return
		}
		answer(w, ports)
	})
	mux.HandleFunc("GET /api/load", func(w http.ResponseWriter, r *http.Request) { answer(w, s.boards.loading()) })
	mux.HandleFunc("POST /api/load", s.load)
	mux.HandleFunc("POST /api/board", s.askBoard)
	mux.HandleFunc("POST /api/pretend", s.pretend)
	mux.HandleFunc("POST /api/reach", s.reach)
	return onlyHere(mux)
}

// onlyHere refuses pages of other sites, also ones that give their own name this computer's address.
func onlyHere(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !local("http://"+r.Host) || origin != "" && !local(origin) {
			http.Error(w, "open this page as http://localhost on the computer it runs on", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; "+
			"frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func local(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1")
}

func answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func refuse(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	// Browsers do not send this type from another site without asking first.
	if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); kind != "application/json" {
		http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(into); err != nil {
		http.Error(w, "that cannot be read: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Setup) plan(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Config kits.Config    `json:"config"`
		Parts  []kits.KitPart `json:"parts"`
	}
	if !read(w, r, &request) {
		return
	}
	kit := kits.Find(request.Config.Kind)
	if kit == nil {
		refuse(w, fmt.Errorf("there is no kit called %q", request.Config.Kind))
		return
	}
	answer(w, kit.MakePlan(request.Config, request.Parts))
}

func (s *Setup) load(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Port  string `json:"port"`
		Board string `json:"board"`
	}
	if !read(w, r, &request) {
		return
	}
	if err := s.boards.startLoading(request.Port, request.Board); err != nil {
		refuse(w, err)
		return
	}
	answer(w, s.boards.loading())
}

func (s *Setup) askBoard(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Port    string         `json:"port"`
		Request map[string]any `json:"request"`
	}
	if !read(w, r, &request) {
		return
	}
	reply, err := s.boards.ask(request.Port, request.Request)
	if err != nil {
		refuse(w, err)
		return
	}
	answer(w, reply)
}

// pretend starts a board without hardware ("start" with its settings), ends it, or asks it something.
func (s *Setup) pretend(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Start   *kits.Config   `json:"start"`
		Stop    bool           `json:"stop"`
		Request map[string]any `json:"request"`
	}
	if !read(w, r, &request) {
		return
	}
	if request.Start != nil {
		if err := request.Start.Check(); err != nil {
			refuse(w, err)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if (request.Start != nil || request.Stop) && s.pretended != nil {
		s.pretended.Close()
		s.pretended = nil
	}
	switch {
	case request.Start != nil:
		// The same board every time, so that the FMS has to approve each pretended kit only once.
		s.pretended = pretend.New(*request.Start, pretendToken)
		answer(w, map[string]any{"ok": true})
	case request.Stop:
		answer(w, map[string]any{"ok": true})
	case s.pretended == nil:
		refuse(w, errors.New("no board is being pretended"))
	default:
		answer(w, s.pretended.Ask(request.Request))
	}
}

// pretendToken is the password of the pretended board. It protects nothing: a pretended board does nothing real.
const pretendToken = "0000000000000000000000000000beef"

// reach says whether an FMS's device port answers at an address.
func (s *Setup) reach(w http.ResponseWriter, r *http.Request) {
	var request struct {
		FMS  string `json:"fms"`
		Port int    `json:"port"`
	}
	if !read(w, r, &request) {
		return
	}
	if request.Port == 0 {
		request.Port = 1883
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(request.FMS, fmt.Sprint(request.Port)), 2*time.Second)
	if err == nil {
		_ = conn.Close()
	}
	answer(w, map[string]any{"reached": err == nil})
}
