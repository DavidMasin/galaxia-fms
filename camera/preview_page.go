package camera

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// What the pages ask for to find a moment in a film quickly:
//
//	/recordings/preview.js              what makes the rest easy to use
//	/recordings/<id>/thumb.jpg          one picture of the recording
//	/recordings/<id>/strip?camera=      its films' small pictures, and where each whole picture lies
//	/recordings/<id>/strip.jpg?film=    the sheet of small pictures of one film

type previewFilm struct {
	Camera   string    `json:"camera"`
	File     string    `json:"file"`
	StartsAt float64   `json:"starts_at"`
	Seconds  float64   `json:"seconds"`
	Picture  string    `json:"picture"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Columns  int       `json:"columns"`
	Times    []float64 `json:"times"`
	filmTable
}

// filmTable says where a film's pictures lie in time, in seconds since its start.
type filmTable struct {
	Whole    []float64    `json:"whole"`    // Those that need no other, where a player can begin at once.
	Pictures [][2]float64 `json:"pictures"` // All of them: how many follow each other, and how long each is shown.
}

// servePreview answers what is about small pictures, and says whether this was it.
func (recorder *Recorder) servePreview(w http.ResponseWriter, r *http.Request, id, file string) bool {
	switch {
	case id == "preview.js" && file == "":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(previewScript)
		return true
	case file != "thumb.jpg" && file != "strip" && file != "strip.jpg":
		return false
	}
	recording, blurs := filmsToPreview(recorder, id)
	if recording == nil {
		http.NotFound(w, r)
		return true
	}
	switch file {
	case "thumb.jpg":
		recorder.sendPreview(w, r, id, previewPicture)
	case "strip.jpg":
		// Only a film of this recording, as the name comes from outside.
		for _, camera := range recording.Cameras {
			if camera.File != "" && camera.base == r.URL.Query().Get("film") {
				recorder.sendPreview(w, r, id, previewSheetFile(camera.base))
				return true
			}
		}
		http.NotFound(w, r)
	default:
		recorder.showStrip(w, recording, blurs, r.URL.Query().Get("camera"))
	}
	return true
}

func (recorder *Recorder) sendPreview(w http.ResponseWriter, r *http.Request, id, file string) {
	path := filepath.Join(recorder.folder, id, file)
	if recorder.readPreview(id) == nil {
		if state, why := recorder.previews.ask(id); state == "none" {
			http.Error(w, "there is no small picture: "+why, http.StatusNotFound)
		} else {
			http.Error(w, "the small picture is not made yet; ask again in some seconds", http.StatusNotFound)
		}
		return
	}
	// The browser keeps them, and asks each time whether they are still right, which costs next to nothing.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(patientWriter{w, http.NewResponseController(w)}, r, path)
}

func (recorder *Recorder) showStrip(w http.ResponseWriter, recording *Recording, blurs map[string]string, camera string) {
	answer := struct {
		State string        `json:"state"`
		Why   string        `json:"why"`
		Films []previewFilm `json:"films"`
	}{State: "ready", Films: []previewFilm{}}
	index := recorder.readPreview(recording.Id)
	if recording.GoingOn {
		answer.State, answer.Why = "waiting", "It is still being recorded."
	} else if index == nil {
		answer.State, answer.Why = recorder.previews.ask(recording.Id)
	}
	for _, one := range recording.Cameras {
		if one.File == "" || camera != "" && one.Name != camera {
			continue
		}
		film := previewFilm{Camera: one.Name, File: one.File, StartsAt: one.StartsAt, Seconds: one.Seconds}
		film.Times = []float64{}
		if index != nil && index.Films[one.base] != nil {
			sheet := index.Films[one.base]
			film.Width, film.Height, film.Columns, film.Times = sheet.Width, sheet.Height, sheet.Columns, sheet.Times
			film.Picture = fmt.Sprintf("/recordings/%s/strip.jpg?film=%s", url.PathEscape(recording.Id),
				url.QueryEscape(one.base))
		}
		// Of the file that is played: the blurred one can begin at other pictures.
		path, err := blurredFilm(recorder, recording.Id, one, blurs[one.base])
		if err != nil {
			path = filepath.Join(recorder.folder, recording.Id, one.base+".mp4")
		}
		film.filmTable = readFilmTable(path)
		answer.Films = append(answer.Films, film)
	}
	for _, blur := range blurs {
		if blur == previewWaits && answer.Why == "" {
			answer.Why = "Films that are not blurred yet have no small pictures."
		}
	}
	answerJson(w, http.StatusOK, answer)
}

// readFilmTable gives an empty table for a film that it cannot read; it can still be played.
func readFilmTable(path string) filmTable {
	table := filmTable{Whole: []float64{}, Pictures: [][2]float64{}}
	file, err := os.Open(path)
	if err != nil {
		return table
	}
	defer file.Close()
	moov, samples, err := readFinished(file)
	scale := float64(timescale(boxAt(moov, "trak", "mdia", "mdhd")))
	if err != nil || scale == 0 {
		return table
	}
	exact := func(units int64) float64 { return math.Round(float64(units)/scale*1e6) / 1e6 }
	at, last := int64(0), uint32(0)
	for i, picture := range samples {
		if picture.sync {
			table.Whole = append(table.Whole, exact(at+int64(picture.shift)))
		}
		if i == 0 || picture.duration != last {
			table.Pictures = append(table.Pictures, [2]float64{0, float64(picture.duration) / scale})
		}
		table.Pictures[len(table.Pictures)-1][0]++
		last = picture.duration
		at += int64(picture.duration)
	}
	if len(table.Pictures) > mostPictureRuns {
		table.Pictures = [][2]float64{{float64(len(samples)), float64(at) / scale / float64(len(samples))}}
	}
	return table
}

// filmPart is how much of a film a player gets at once, some 2 seconds. A browser reads ahead a few of them, and stops in
// the middle of a larger one, which holds the connection again.
const filmPart = 1 << 20

// inParts lets a player on a page have a film in parts, for which it asks one after the other. A browser has six connections
// to one address, and a player that gets the whole film at once keeps its connection as long as it is open: beside six films
// nothing else would load, no small picture and no answer.
func inParts(r *http.Request) {
	from, open := strings.CutSuffix(strings.TrimPrefix(r.Header.Get("Range"), "bytes="), "-")
	start, err := strconv.ParseInt(from, 10, 64)
	if r.Header.Get("Sec-Fetch-Dest") == "video" && open && err == nil && start >= 0 && start < 1<<50 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+filmPart-1))
	}
}
