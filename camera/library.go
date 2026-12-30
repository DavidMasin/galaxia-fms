package camera

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
)

// The library: every recording on this computer, to choose one from. The driver station app opens it in a window.
//
//	/recordings/library        the page
//	/recordings/library.json   the list, see libraryList
//
// The pictures in it are those of /recordings/<id>/thumb.jpg, where there are such; without them it says which cameras.

const (
	// What was found in the robot's values, so that they are read once and not at every start: they are large.
	libraryFile = "library.json"
	// One recording's values are read, and then nothing for so long: the films that are being made need the disk more.
	readFactsEvery = 30 * time.Millisecond
	// The robot's values of a recording change without the list only when they are fetched once more.
	lookForFactsEvery = time.Minute
)

var (
	//go:embed library.html
	libraryPage []byte
	//go:embed library.js
	libraryScript []byte
	//go:embed library.css
	libraryStyle []byte
)

func init() {
	add := func(name, kind string, data []byte) {
		page := reviewPages[name]
		page.kind, page.data = kind+"; charset=utf-8", data
		reviewPages[name] = page
	}
	add("library", "text/html", libraryPage)
	add("library.js", "text/javascript", libraryScript)
	add("library.css", "text/css", libraryStyle)
}

// libraryFacts is what the list shows of the robot's values beside a recording.
type libraryFacts struct {
	Code       *libraryCode `json:"code"` // Of the last recording of the robot that named its code.
	Alerts     int          `json:"alerts"`
	BatteryLow *float64     `json:"battery_low"`
	// Which file this is from.
	Bytes   int64     `json:"bytes"`
	Changed time.Time `json:"changed"`
}

type libraryCode struct {
	Project string `json:"project"`
	Version string `json:"version"`
	Branch  string `json:"branch"`
	Changed bool   `json:"changed"`
}

// library is the recorder's part of it.
type library struct {
	mutex   sync.Mutex
	loaded  bool
	facts   map[string]libraryFacts
	news    int // Counts the changes of the facts.
	reading bool
	// When the values were last looked through, and for which list.
	looked    time.Time
	lookedFor uint64
	// The list as it was last built, and what it was built from: a page asks every 3 seconds, and seldom is anything new.
	built     map[string]json.RawMessage
	builtFrom uint64
	version   string
}

func (recorder *Recorder) showLibrary(w http.ResponseWriter, r *http.Request) {
	data, _, err := recorder.libraryList(r.URL.Query().Get("known"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if data == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// libraryList gives the list, or nothing when the version that somebody knows is still the newest.
func (recorder *Recorder) libraryList(known string) (data []byte, version string, err error) {
	list := recorder.List()
	// The room on the disk and the length of what is being recorded change all the time, and are no reason to send
	// everything again. The room goes with whatever is sent.
	room, err := asFields(struct {
		Free    uint64   `json:"free_bytes"`
		Seconds *float64 `json:"room_seconds"`
	}{list.FreeBytes, list.RoomSeconds})
	if err != nil {
		return nil, "", err
	}
	list.FreeBytes, list.RoomSeconds = 0, nil
	for i := range list.Recordings {
		if list.Recordings[i].GoingOn {
			list.Recordings[i].Seconds = 0
		}
	}
	sum := fnv.New64a()
	if err := json.NewEncoder(sum).Encode(list); err != nil {
		return nil, "", err
	}
	library := &recorder.library
	library.mutex.Lock()
	defer library.mutex.Unlock()
	facts := recorder.libraryFacts(list.Recordings, sum.Sum64())
	fmt.Fprint(sum, library.news)
	if from := sum.Sum64(); library.built == nil || library.builtFrom != from {
		built, err := buildLibrary(list, facts)
		if err != nil {
			return nil, "", err
		}
		library.built, library.builtFrom, library.version = built, from, strconv.FormatUint(from, 36)
	}
	if known == library.version {
		return nil, known, nil
	}
	result := maps.Clone(library.built)
	maps.Copy(result, room)
	result["version"] = json.RawMessage(strconv.Quote(library.version))
	data, err = json.Marshal(result)
	return data, library.version, err
}

// buildLibrary is /recordings.json with less and more: without the marks, which a list does not need, and with what the
// robot said of each. It goes over the JSON and not the Go types, so whatever else is told of a recording is here too.
func buildLibrary(list RecordingList, facts map[string]libraryFacts) (map[string]json.RawMessage, error) {
	result, err := asFields(list)
	if err != nil {
		return nil, err
	}
	recordings := make([]map[string]json.RawMessage, 0, len(list.Recordings))
	for _, recording := range list.Recordings {
		teams, bytes := []int{}, int64(0)
		for _, alliance := range recording.Alliances {
			teams = append(teams, alliance.Teams...)
		}
		for _, camera := range recording.Cameras {
			bytes += camera.Bytes
		}
		fact := facts[recording.Id]
		film := !recording.GoingOn && slices.ContainsFunc(recording.Cameras, func(camera *RecordedCamera) bool {
			return camera.File != ""
		})
		recording.Marks, recording.Alliances = nil, nil
		if recording.Run != nil {
			recording.Run.Marks = nil // A clone's.
		}
		fields, err := asFields(recording)
		if err != nil {
			return nil, err
		}
		delete(fields, "marks")
		delete(fields, "alliances")
		more, err := asFields(struct {
			Day        string       `json:"day"`
			Teams      []int        `json:"teams"`
			Bytes      int64        `json:"bytes"`
			Film       bool         `json:"film"`
			Code       *libraryCode `json:"code"`
			Alerts     int          `json:"alerts"`
			BatteryLow *float64     `json:"battery_low"`
		}{dayOf(recording.Started), teams, bytes, film, fact.Code, fact.Alerts, fact.BatteryLow})
		if err != nil {
			return nil, err
		}
		for name, value := range more {
			fields[name] = value
		}
		recordings = append(recordings, fields)
	}
	result["recordings"], err = json.Marshal(recordings)
	return result, err
}

// dayOf is the evening that a moment belongs to. It goes on until 5 in the morning, as in the FMS's journal
// of the code.
func dayOf(at time.Time) string {
	return at.Local().Add(-5 * time.Hour).Format("2006-01-02")
}

func asFields(value any) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	fields := map[string]json.RawMessage{}
	return fields, json.Unmarshal(data, &fields)
}

// libraryFacts gives what is known of the recordings, and has the rest read in the background. The library is locked.
func (recorder *Recorder) libraryFacts(recordings []Recording, list uint64) map[string]libraryFacts {
	library := &recorder.library
	if !library.loaded {
		library.loaded, library.facts = true, map[string]libraryFacts{}
		if data, err := os.ReadFile(filepath.Join(recorder.folder, libraryFile)); err == nil {
			if json.Unmarshal(data, &library.facts) != nil || library.facts == nil {
				library.facts = map[string]libraryFacts{} // It can all be read again.
			}
		}
	}
	if !library.reading && (library.lookedFor != list || time.Since(library.looked) > lookForFactsEvery) {
		library.reading, library.lookedFor, library.looked = true, list, time.Now()
		go recorder.readFacts(recordings, maps.Clone(library.facts))
	}
	return library.facts
}

// readFacts looks into the robot's values beside each recording that it has not looked into yet, the newest first.
func (recorder *Recorder) readFacts(recordings []Recording, known map[string]libraryFacts) {
	library := &recorder.library
	changed := false
	there := map[string]bool{}
	for _, recording := range recordings {
		there[recording.Id] = true
		if !recording.RobotData {
			continue
		}
		path := filepath.Join(recorder.folder, recording.Id, robotValuesFile)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		facts, ok := known[recording.Id]
		if ok && facts.Bytes == info.Size() && facts.Changed.Equal(info.ModTime()) {
			continue
		}
		if recorder.records() {
			break // The next time that somebody looks.
		}
		facts, err = readLibraryFacts(path)
		if err != nil {
			log.Printf("What the robot said in %q cannot be read: %v", recording.Id, err)
			facts = libraryFacts{} // Not again and again.
		}
		facts.Bytes, facts.Changed = info.Size(), info.ModTime()
		library.mutex.Lock()
		library.facts[recording.Id] = facts
		library.news++
		library.mutex.Unlock()
		changed = true
		time.Sleep(readFactsEvery)
	}
	library.mutex.Lock()
	for id := range library.facts {
		if !there[id] {
			delete(library.facts, id)
			library.news++
			changed = true
		}
	}
	data, err := json.Marshal(library.facts)
	library.mutex.Unlock()
	if changed && err == nil {
		if err := replaceFile(filepath.Join(recorder.folder, libraryFile), data); err != nil {
			log.Printf("Could not keep what the list of recordings shows: %v", err)
		}
	}
	library.mutex.Lock()
	library.reading = false
	library.mutex.Unlock()
}

func readLibraryFacts(path string) (libraryFacts, error) {
	file, err := os.Open(path)
	if err != nil {
		return libraryFacts{}, err
	}
	defer file.Close()
	var values struct {
		Recordings []struct {
			About struct {
				Code       *libraryCode      `json:"code"`
				Alerts     []json.RawMessage `json:"alerts"`
				BatteryLow *float64          `json:"batteryLow"`
			} `json:"about"`
		} `json:"recordings"`
	}
	if err := json.NewDecoder(file).Decode(&values); err != nil {
		return libraryFacts{}, err
	}
	facts := libraryFacts{}
	for _, robot := range values.Recordings {
		if code := robot.About.Code; code != nil && *code != (libraryCode{}) {
			facts.Code = code
		}
		facts.Alerts += len(robot.About.Alerts)
		if low := robot.About.BatteryLow; low != nil && (facts.BatteryLow == nil || *low < *facts.BatteryLow) {
			facts.BatteryLow = low
		}
	}
	return facts, nil
}

// records says whether anything is being recorded now.
func (recorder *Recorder) records() bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return len(recorder.sessions) > 0
}
