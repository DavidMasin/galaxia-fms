package join

import (
	"context"
	"embed"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/look"
	"net"
	"net/http"
	"slices"
	"time"
)

//go:embed ui
var uiFiles embed.FS

// UiFile is one of the program's own files, for the field's page too: page.html, icon.svg.
func UiFile(name string) []byte {
	data, _ := uiFiles.ReadFile("ui/" + name)
	return data
}

// Page is the program's page, for people at this computer. It shows how things stand, and takes three answers: that the
// code is the one the field shows, that this computer asks once more, and that the program goes.
func (computer *Computer) Page() http.Handler {
	mux := http.NewServeMux()
	file := func(name, kind string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write(UiFile(name))
		}
	}
	mux.HandleFunc("GET /{$}", file("page.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /page.js", file("page.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /icon.svg", file("icon.svg", "image/svg+xml"))
	look.Handle(mux, "/")
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, computer.Status())
	})
	mux.HandleFunc("POST /api/confirm", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Key []byte }
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&request)
		if err == nil {
			err = computer.Confirm(request.Key)
		}
		if err != nil {
			writeJson(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /ending.js", file("ending.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("POST /api/end-seen", computer.endSeenHandler)
	mux.HandleFunc("POST /api/ask", func(w http.ResponseWriter, r *http.Request) {
		computer.AskAgain()
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/leave", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		if err := computer.Leave(ctx); err != nil {
			writeJson(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		// A web page elsewhere, open in this computer's browser, neither reads this nor answers for the person.
		host, _, err := net.SplitHostPort(r.Host)
		origin := r.Header.Get("Origin")
		if err != nil || !slices.Contains([]string{"127.0.0.1", "localhost"}, host) ||
			origin != "" && origin != "http://"+r.Host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "requests from other pages are refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJson(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
