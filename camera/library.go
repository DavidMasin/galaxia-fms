package camera

import (
	_ "embed"
	"encoding/json"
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
	reading bool
}

func (recorder *Recorder) showLibrary(w http.ResponseWriter, r *http.Request) {
	data, version, err := recorder.libraryList()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if r.URL.Query().Get("known") == version {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

// libraryList is /recordings.json with less and more: without the marks, which a list does not need, and with what the
// robot said of each. It goes over the JSON and not the Go types, so whatever else is told of a recording is here too.
func (recorder *Recorder) libraryList() (data []byte, version string, err error) {
	list := recorder.List()
	facts := recorder.libraryFacts(list.Recordings)
	result, err := asFields(list)
	if err != nil {
		return nil, "", err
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
			return nil, "", err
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
			return nil, "", err
		}
		for name, value := range more {
			fields[name] = value
		}
		recordings = append(recordings, fields)
	}
	if result["recordings"], err = json.Marshal(recordings); err != nil {
		return nil, "", err
	}
	// The room on the disk changes all the time, and is no reason to send everything again.
	free, room := result["free_bytes"], result["room_seconds"]
	delete(result, "free_bytes")
	delete(result, "room_seconds")
	stable, err := json.Marshal(result)
	if err != nil {
		return nil, "", err
	}
	sum := fnv.New64a()
	_, _ = sum.Write(stable)
	version = strconv.FormatUint(sum.Sum64(), 36)
	result["free_bytes"], result["room_seconds"] = free, room
	result["version"] = json.RawMessage(strconv.Quote(version))
	data, err = json.Marshal(result)
	return data, version, err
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

// libraryFacts gives what is known of the recordings, and has the rest read in the background.
func (recorder *Recorder) libraryFacts(recordings []Recording) map[string]libraryFacts {
	library := &recorder.library
	library.mutex.Lock()
	defer library.mutex.Unlock()
	if !library.loaded {
		library.loaded, library.facts = true, map[string]libraryFacts{}
		if data, err := os.ReadFile(filepath.Join(recorder.folder, libraryFile)); err == nil {
			if json.Unmarshal(data, &library.facts) != nil || library.facts == nil {
				library.facts = map[string]libraryFacts{} // It can all be read again.
			}
		}
	}
	known := maps.Clone(library.facts)
	if !library.reading {
		library.reading = true
		go recorder.readFacts(recordings, known)
	}
	return known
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
		library.mutex.Unlock()
		changed = true
		time.Sleep(readFactsEvery)
	}
	library.mutex.Lock()
	for id := range library.facts {
		if !there[id] {
			delete(library.facts, id)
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
