package camera

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/repair"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// patientWriter gives each part of a long answer its own time limit, where the server's is for whole answers.
type patientWriter struct {
	http.ResponseWriter
	control *http.ResponseController
}

func (writer patientWriter) Write(data []byte) (int, error) {
	_ = writer.control.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return writer.ResponseWriter.Write(data)
}

// ServeHTTP answers what is under /recordings, for pages on this computer. The receiver has checked that.
func (recorder *Recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/recordings.json" {
		list := recorder.List()
		// A page that asks every second does not need thousands of them each time.
		if newest, err := strconv.Atoi(r.URL.Query().Get("newest")); err == nil && newest >= 0 {
			list.Recordings = list.Recordings[:min(len(list.Recordings), newest)]
		}
		answerJson(w, http.StatusOK, list)
		return
	}
	if strings.HasPrefix(r.URL.Path, repair.Path) {
		recorder.Repair.Load().ServeHTTP(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/recordings/")
	if recorder.serveLogFiles(w, r, path) {
		return
	}
	if path == "mark" && r.Method != http.MethodPost {
		answerJson(w, http.StatusOK, map[string]bool{"recording": recorder.marksNow()})
		return
	}
	if r.Method == http.MethodPost {
		// Others may be let in to look, and only that.
		if host, _, _ := net.SplitHostPort(r.RemoteAddr); !net.ParseIP(host).IsLoopback() {
			http.Error(w, "recordings can only be changed on the computer that has them", http.StatusForbidden)
			return
		}
		// A browser asks this server first before another site's page may send this type, and it does not agree.
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
			return
		}
		if path == "studio" {
			recorder.openInStudio(w, r)
		} else if !recorder.takeShare(w, r, path) && !recorder.serveTimeline(w, r, path) && !recorder.serveCompare(w, r, path) {
			recorder.command(w, r, path)
		}
		return
	}
	if path == "shares.json" {
		recorder.showShares(w, r)
		return
	}
	if recorder.serveTimeline(w, r, path) || recorder.serveCompare(w, r, path) || recorder.serveGrid(w, r, path) {
		return
	}
	if page, ok := reviewPages[path]; ok {
		w.Header().Set("Content-Type", page.kind)
		_, _ = w.Write(page.data)
		return
	}
	if path == "library.json" {
		recorder.showLibrary(w, r)
		return
	}
	if recorder.showStudio(w, r, path) {
		return
	}
	id, file, _ := strings.Cut(path, "/")
	if recorder.servePreview(w, r, id, file) {
		return
	}
	if file == "value" {
		recorder.showValue(w, r, id)
		return
	}
	if file == "timing.json" {
		recorder.showTiming(w, id)
		return
	}
	kind := "video/mp4"
	recorder.mutex.Lock()
	found := false
	if recording := recorder.find(id); recording != nil {
		if file == robotLogFile {
			found, kind = recording.RobotLog, "application/json"
		} else if file == robotValuesFile {
			found, kind = recording.RobotData, "application/json"
		}
		for _, camera := range recording.Cameras {
			if !found && camera.File != "" && camera.base+".mp4" == file {
				found, file = true, camera.blurredFile(r)
			}
		}
	}
	recorder.mutex.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	inPieces(r)
	// Windows deletes no file that somebody has open, as a page does that shows the film. One opened through a root may be.
	root, err := os.OpenRoot(recorder.folder)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	http.ServeFileFS(patientWriter{w, http.NewResponseController(w)}, r, root.FS(), id+"/"+file)
}

// videoPiece is some 2 seconds of film. With 2 MB something still had to wait now and then, with 8 MB for 10 seconds.
const videoPiece = 1 << 20

// inPieces makes a page's player get a film piece by piece. It asks for all that is left, takes a part, and leaves the
// rest waiting in the connection until it is played. A browser has six connections to one address, so with six films
// everything else on the page waited, for as long as they played. After a piece the player asks for the next one.
// Whoever saves a film gets it whole.
func inPieces(r *http.Request) {
	from, open := strings.CutSuffix(r.Header.Get("Range"), "-")
	from, isBytes := strings.CutPrefix(from, "bytes=")
	if start, err := strconv.ParseInt(from, 10, 63); open && isBytes && err == nil && start >= 0 &&
		r.Header.Get("Sec-Fetch-Dest") == "video" {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+videoPiece-1))
	}
}

func (recorder *Recorder) command(w http.ResponseWriter, r *http.Request, path string) {
	var request struct {
		Name    string  `json:"name"`
		Seconds float64 `json:"seconds"`
		From    float64 `json:"from"`
		To      float64 `json:"to"`
		Kept    bool    `json:"kept"`
		Camera  string  `json:"camera"`
		Late    float64 `json:"late"`
		Always  bool    `json:"always"`
		// Cameras are those whose films go into a clip; none named is all.
		Cameras []string `json:"cameras"`
		choicesChange
		markRequest
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil &&
		!errors.Is(err, io.EOF) {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return
	}
	var err error
	var answer any = map[string]bool{"ok": true}
	id, what, _ := strings.Cut(path, "/")
	switch {
	case path == "start":
		answer, err = recorder.StartByHand(request.Name)
	case path == "stop":
		err = recorder.StopByHand()
	case path == "clip":
		if request.Seconds == 0 {
			request.Seconds = 30
		}
		answer, err = recorder.Clip(time.Duration(request.Seconds*float64(time.Second)), request.Name)
	case path == "choices":
		answer, err = recorder.choose(request.choicesChange)
	case path == "mark":
		answer, err = recorder.MarkNow(request.markRequest)
	case what == "marks":
		err = recorder.EditMark(id, request.markRequest)
	case what == "clip":
		answer, err = recorder.Cut(id, request.From, request.To, request.Name, request.Cameras...)
	case what == "timing":
		err = recorder.Correct(id, request.Camera, request.Late, request.Always)
	case what == "keep":
		err = recorder.Keep(id, request.Kept)
	case what == "blur":
		err = recorder.BlurAgain(id)
	case what == "delete":
		recorder.dogLog.deleting(id, true) // Before, as this program can end in the middle of it.
		if err = recorder.Delete(id); err == nil {
			recorder.dogLog.deleted(id)
		} else {
			recorder.dogLog.deleting(id, false)
		}
	case what == "doglog":
		err = recorder.dogLog.send(id)
	default:
		err = os.ErrNotExist
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such recording"})
	case err != nil:
		answerJson(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		answerJson(w, http.StatusOK, answer)
	}
}

func answerJson(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
