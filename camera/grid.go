package camera

import (
	_ "embed"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The grid: every camera of a recording at once on one clock, and the same with what the cameras see now.
//
//	/recordings/grid                     the page, for ?id=<recording> or ?live=1
//	/recordings/grid/film/<id>/<file>    a recording's film, in pieces
//	/recordings/grid/tape/<camera>       the last minute of a camera, from the recorder's memory

const (
	// A browser opens six connections to one address and no more, and a film that is asked for whole keeps its own for as
	// long as it plays: with six cameras nothing else would load, and a seventh would stay dark. So a film goes out in
	// parts of about four seconds, and the browser asks for the next one.
	filmPiece = 2 << 20
	// The tape starts at any piece, and a browser shows it from the first whole picture. This much more is given for that.
	tapeBefore = 2 * time.Second
)

var (
	//go:embed grid.html
	gridPage []byte
	//go:embed grid.js
	gridScript []byte
	//go:embed grid_strip.js
	gridStripScript []byte

	openRange = regexp.MustCompile(`^bytes=(\d{1,15})-(\d{0,15})$`)
)

// serveGrid answers what is under /recordings/grid, and says whether this was that.
func (recorder *Recorder) serveGrid(w http.ResponseWriter, r *http.Request, path string) bool {
	script := func(data []byte) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(data)
	}
	switch path {
	case "grid":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(gridPage)
		return true
	case "grid.js":
		script(gridScript)
		return true
	case "grid_strip.js":
		script(gridStripScript)
		return true
	}
	if name, ok := strings.CutPrefix(path, "grid/tape/"); ok {
		recorder.showTape(w, r, name)
		return true
	}
	if film, ok := strings.CutPrefix(path, "grid/film/"); ok {
		recorder.showFilmPiece(w, r, film)
		return true
	}
	return false
}

// showFilmPiece is the film as ServeHTTP gives it, but never more than a piece in one answer.
func (recorder *Recorder) showFilmPiece(w http.ResponseWriter, r *http.Request, film string) {
	if filepath.Ext(film) != ".mp4" {
		http.NotFound(w, r)
		return
	}
	part := r.Clone(r.Context())
	part.URL.Path = "/recordings/" + film
	if asked := openRange.FindStringSubmatch(r.Header.Get("Range")); asked != nil {
		from, _ := strconv.ParseInt(asked[1], 10, 64)
		until := from + filmPiece - 1
		if to, err := strconv.ParseInt(asked[2], 10, 64); err == nil {
			until = min(until, to)
		}
		if until >= from {
			part.Header.Set("Range", "bytes="+asked[1]+"-"+strconv.FormatInt(until, 10))
		}
	}
	recorder.ServeHTTP(w, part)
}

// showTape gives the last seconds of a camera as a fragmented MP4, and when its time 0 was: X-Video-Zero, in
// milliseconds since 1970 by this computer's clock. That puts cameras whose videos began at different times on one clock.
func (recorder *Recorder) showTape(w http.ResponseWriter, r *http.Request, name string) {
	back := keepTape
	if seconds, err := strconv.Atoi(r.URL.Query().Get("seconds")); err == nil && seconds > 0 {
		back = min(back, time.Duration(seconds)*time.Second)
	}
	recorder.mutex.Lock()
	tape := recorder.tapes[name]
	var pieces []tapePiece
	var start []byte
	var zero time.Time
	if tape != nil {
		since := recorder.now().Add(-back - tapeBefore)
		first, _ := slices.BinarySearchFunc(tape.pieces, since, func(piece tapePiece, since time.Time) int {
			return piece.at.Compare(since)
		})
		// The list goes on changing; what is in the pieces does not.
		pieces, start = slices.Clone(tape.pieces[first:]), tape.start
		if !tape.clock.zero.IsZero() {
			zero = tape.clock.zero.Add(-leastLate)
		}
	}
	recorder.mutex.Unlock()
	if len(pieces) == 0 || zero.IsZero() {
		http.Error(w, "nothing came from this camera in that time", http.StatusNotFound)
		return
	}
	size := len(start)
	for _, piece := range pieces {
		size += len(piece.data)
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Length", strconv.Itoa(size))
	w.Header().Set("X-Video-Zero", strconv.FormatInt(zero.UnixMilli(), 10))
	out := patientWriter{w, http.NewResponseController(w)}
	if _, err := out.Write(start); err != nil {
		return
	}
	for _, piece := range pieces {
		if _, err := out.Write(piece.data); err != nil {
			return
		}
	}
}
