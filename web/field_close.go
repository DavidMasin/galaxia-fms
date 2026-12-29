package web

import (
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

// closeProgram ends Galaxia FMS; the tests replace it.
var closeProgram = func() { os.Exit(0) }

// fieldClosePostHandler closes Galaxia FMS so that the field app on the same computer can start another version of it.
// It runs with the arena's lock held, so that the match state it looks at cannot change under it.
func (web *Web) fieldClosePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		writeJsonError(w, http.StatusForbidden, "Galaxia FMS is only closed from its own computer")
		return
	}
	// Browsers name the page a request comes from; the field app does not. No page, on any site, may close the FMS.
	if r.Header.Get("Origin") != "" {
		writeJsonError(w, http.StatusForbidden, "Galaxia FMS is only closed by the field app")
		return
	}
	if err := web.arena.PrepareToClose(); err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	log.Printf("Closing for an update, asked for by the field app")
	writeJson(w, http.StatusOK, map[string]bool{"closing": true})
	time.AfterFunc(300*time.Millisecond, func() { // The answer goes out first.
		web.arena.Devices.SwitchOffToClose()
		closeProgram()
	})
}
