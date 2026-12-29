package camera

import (
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/blur"
	"net/http"
	"net/netip"
	"strings"
)

// The page where somebody draws what is blurred, and what the other pages ask about it:
//
//	/blur                   the page
//	/blur.json              what is blurred in each camera's picture; also for viewers, whose pages cover the same places
//	/blur/cameras/<name>    changes one camera
//	/blur/look/<name>       the camera's picture now, as its films would have it
//	/blur/options           whether the films without blur are deleted

type blurTold struct {
	Cameras     map[string]blur.Settings `json:"cameras"`
	DeleteWhole bool                     `json:"delete_whole"`
	Waiting     int                      `json:"waiting"` // Films that are still to be blurred.
	Older       int                      `json:"older"`   // Recordings from before there was blur for one of their cameras.
	Failed      int                      `json:"failed"`
	Why         string                   `json:"why"` // Why nothing is blurred now, though something waits.
}

// serveBlur answers these, and says whether it was one.
func (receiver *Receiver) serveBlur(w http.ResponseWriter, r *http.Request) bool {
	path, inside := strings.CutPrefix(r.URL.Path, "/blur/")
	if !inside && r.URL.Path != "/blur" && r.URL.Path != "/blur.json" || receiver.Recorder == nil {
		return false
	}
	if r.URL.Path == "/blur.json" {
		told, err := receiver.Recorder.tellBlurred()
		if err != nil {
			// Whoever covers a picture by this must not take it for "nothing to cover".
			answerJson(w, http.StatusInternalServerError, map[string]string{"error": unreadBlur})
			return true
		}
		answerJson(w, http.StatusOK, told)
		return true
	}
	if address, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !address.Addr().Unmap().IsLoopback() {
		http.Error(w, "only on the computer that has the recordings", http.StatusForbidden)
		return true
	}
	if !inside {
		data, _ := staticFiles.ReadFile("static/blur.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
		return true
	}
	// As in Recorder.ServeHTTP: another site's page may not send this type without asking.
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "send JSON with POST", http.StatusUnsupportedMediaType)
		return true
	}
	var asked struct {
		blur.Settings
		DeleteWhole bool `json:"delete_whole"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&asked); err != nil {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return true
	}
	var answer any = map[string]bool{"ok": true}
	var err error
	what, name, _ := strings.Cut(path, "/")
	switch {
	case path == "options":
		err = receiver.Recorder.blur.choices.SetDeleteWhole(asked.DeleteWhole)
	case (what != "cameras" && what != "look") || !ValidName(name):
		http.NotFound(w, r)
		return true
	case what == "cameras":
		answer, err = receiver.Recorder.chooseBlur(name, asked.Settings)
	default:
		answer, err = receiver.lookAt(name, asked.Settings)
	}
	if err != nil {
		answerJson(w, http.StatusConflict, map[string]string{"error": plainDisk(err)})
		return true
	}
	answerJson(w, http.StatusOK, answer)
	return true
}

func (receiver *Receiver) lookAt(name string, settings blur.Settings) (any, error) {
	receiver.mutex.Lock()
	var picture []byte
	if feed := receiver.feeds[name]; feed != nil {
		picture = feed.picture
	}
	receiver.mutex.Unlock()
	if picture == nil {
		return nil, errors.New("this camera shows nothing now")
	}
	picture, found, err := lookBlurred(picture, settings)
	return map[string]any{"picture": picture, "found": found}, err // In base64, as JSON has bytes.
}

func (recorder *Recorder) chooseBlur(name string, settings blur.Settings) (blur.Settings, error) {
	settings, err := recorder.blur.choices.Set(name, settings)
	if err != nil {
		return settings, err
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	// Films that ended while nobody could read what to blur.
	for _, recording := range recorder.list {
		changed := false
		for _, film := range recording.Cameras {
			if film.File != "" && film.Blur != nil && film.Blur.State == blurFailed && film.Blur.Version == "" {
				recorder.wantBlur(film)
				changed = true
			}
		}
		if changed {
			recorder.save(recording)
		}
	}
	return settings, nil
}

func (recorder *Recorder) tellBlurred() (blurTold, error) {
	cameras, err := recorder.blur.choices.All()
	if err != nil {
		return blurTold{}, err
	}
	told := blurTold{Cameras: cameras, DeleteWhole: recorder.blur.choices.DeleteWhole()}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	for _, recording := range recorder.list {
		older := false
		for _, film := range recording.Cameras {
			switch {
			case film.File == "":
			case film.Blur == nil:
				older = older || cameras[film.Name].Any()
			case film.Blur.State == blurWaits:
				told.Waiting++
			case film.Blur.State == blurFailed:
				told.Failed++
			}
		}
		if older {
			told.Older++
		}
	}
	if told.Waiting > 0 {
		told.Why = recorder.blur.why
	}
	return told, nil
}
