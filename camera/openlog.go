package camera

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/logfile"
	"io"
	"log"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A robot's log that somebody brings, beside what the cameras saw. The page has the file and sends it through here, once
// for a look at all of it and once for each enable that is opened. It is read as it passes and never written anywhere;
// what stays, in memory, is the values of the enable that is open.
//
//	/recordings/open                        the page
//	POST /recordings/open/look?name=        the file: its enables, and the film of each
//	POST /recordings/open/<key>/read?enable=&recording=   the file again: the values of one enable, beside a film
//	/recordings/open/<key>-<enable>/robot.json, .../value   those values, as a recording's own have them
//	/recordings/<id>/log.wpilog?robot=      the log of a recording, from the FMS
//	POST /recordings/<id>/folder            shows its folder

const (
	mostOpenLogs = 3
	largestLog   = 16 << 30
	// So much more than the film is read of a log, to have it when somebody slides one against the other.
	aroundFilm = 15 * time.Second
	// Values that are shown when nobody has chosen any.
	firstValues = 4
	fileType    = "application/octet-stream"
	noFilmAsked = "none"
)

//go:embed openlog.html
var openLogPage []byte

//go:embed openlog.js
var openLogScript []byte

// openLog is a file that somebody chose. The file itself stays with the page.
type openLog struct {
	key    string
	name   string
	found  *logfile.Log
	places []logfile.Place
	enable int // Whose values these are.
	about  keptRobot
	title  string
	length float64
	series map[string]*logfile.Series
}

type logFiles struct {
	// ask gets a recording's log from the FMS; nil without one.
	ask     func(ctx context.Context, robot string) (*http.Response, error)
	reading sync.Mutex // One file at a time: it takes all of a processor.
	mutex   sync.Mutex
	open    []*openLog // The newest last.
	number  int
}

// brokenOff remembers that a file did not arrive whole. A log that ends early is nothing wrong by itself.
type brokenOff struct {
	io.Reader
	err error
}

func (reader *brokenOff) Read(data []byte) (int, error) {
	count, err := reader.Reader.Read(data)
	if err != nil && err != io.EOF {
		reader.err = err
	}
	return count, err
}

// serveLogFiles answers what is about logs, and says whether this was.
func (recorder *Recorder) serveLogFiles(w http.ResponseWriter, r *http.Request, path string) bool {
	id, what, _ := strings.Cut(path, "/")
	mine := id == "open" || id == "openlog.js" || what == "log.wpilog" || what == "folder"
	if !mine {
		return false
	}
	if address, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !address.Addr().Unmap().IsLoopback() {
		http.Error(w, "only on the computer that has the recordings", http.StatusForbidden)
		return true
	}
	if r.Method == http.MethodPost {
		recorder.postLogFile(w, r, id, what)
		return true
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "not allowed", http.StatusMethodNotAllowed)
		return true
	}
	key, file, _ := strings.Cut(what, "/")
	switch {
	case path == "open":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(openLogPage)
	case path == "openlog.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(openLogScript)
	case what == "log.wpilog" && id != "open":
		recorder.saveLog(w, r, id)
	case file == robotValuesFile:
		if values, ok := recorder.logFiles.values(key); ok {
			answerJson(w, http.StatusOK, values)
		} else {
			answerJson(w, http.StatusNotFound, map[string]string{"error": "This log is not open any more. Choose the file again"})
		}
	case file == "value":
		if series, ok := recorder.logFiles.value(key, r.URL.Query().Get("name")); ok {
			answerJson(w, http.StatusOK, series)
		} else {
			answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such value"})
		}
	default:
		http.NotFound(w, r)
	}
	return true
}

func (recorder *Recorder) postLogFile(w http.ResponseWriter, r *http.Request, id, what string) {
	refuse := func(code int, text string) { answerJson(w, code, map[string]string{"error": text}) }
	// A browser asks this server first before another site's page may send either type, and it does not agree.
	wanted := fileType
	if what == "folder" {
		wanted = "application/json"
	}
	if r.Header.Get("Content-Type") != wanted {
		refuse(http.StatusUnsupportedMediaType, "send "+wanted)
		return
	}
	if what == "folder" {
		recorder.mutex.Lock()
		there := recorder.find(id) != nil
		recorder.mutex.Unlock()
		if !there {
			refuse(http.StatusNotFound, "there is no such recording")
		} else if err := showFolder(filepath.Join(recorder.folder, id)); err != nil {
			refuse(http.StatusInternalServerError, "The folder could not be opened: "+err.Error())
		} else {
			answerJson(w, http.StatusOK, map[string]bool{"ok": true})
		}
		return
	}
	control := http.NewResponseController(w)
	_ = control.SetWriteDeadline(time.Time{}) // Until all has come. It gives up when nothing comes.
	body := &brokenOff{Reader: deadlineReader{http.MaxBytesReader(w, r.Body, largestLog), control}}
	key, command, _ := strings.Cut(what, "/")
	var answer any
	var err error
	recorder.logFiles.reading.Lock()
	switch {
	case what == "look":
		answer, err = recorder.lookAtLog(body, r.URL.Query().Get("name"))
	case command == "read":
		answer, err = recorder.readLog(body, key, r.URL.Query())
	default:
		err = os.ErrNotExist
	}
	recorder.logFiles.reading.Unlock()
	if body.err == nil {
		_, _ = io.Copy(io.Discard, body) // A browser wants to be rid of all of it before it listens.
	}
	_ = control.SetWriteDeadline(time.Now().Add(10 * time.Second))
	switch {
	case body.err != nil:
		refuse(http.StatusBadRequest, "The file could not be read to its end. Is its drive still there?")
	case errors.Is(err, os.ErrNotExist):
		refuse(http.StatusNotFound, "This log is not open any more. Choose the file again")
	case err != nil:
		refuse(http.StatusBadRequest, err.Error())
	default:
		answerJson(w, http.StatusOK, answer)
	}
}

// shownFilm is where an enable of a log is in the films.
type shownFilm struct {
	Recording string       `json:"recording"`
	StartsAt  float64      `json:"starts_at"` // When the robot was enabled, in seconds since the recording's start.
	Sure      logfile.Sure `json:"sure"`
	Within    float64      `json:"within"` // How many seconds that can be off.
}

func showFilm(place logfile.Place) *shownFilm {
	if place.Sure == logfile.NoFilm {
		return nil
	}
	return &shownFilm{place.Film, place.StartsAt, place.Sure, place.Within}
}

func (recorder *Recorder) lookAtLog(from io.Reader, name string) (any, error) {
	found, err := logfile.Look(from, name)
	if err != nil {
		return nil, err
	}
	files := &recorder.logFiles
	opened := &openLog{name: name, found: found, places: logfile.Match(found, recorder.films()), enable: -1}
	files.mutex.Lock()
	files.number++
	// The time makes a key of a page that was left open useless after a restart, rather than another file's.
	opened.key = strconv.FormatInt(time.Now().UnixMilli(), 36) + "n" + strconv.Itoa(files.number)
	files.open = append(files.open, opened)
	files.open = slices.Clone(files.open[max(len(files.open)-mostOpenLogs, 0):])
	files.mutex.Unlock()

	type enable struct {
		At      *time.Time `json:"at"` // By the log's clock; nil without one.
		Seconds float64    `json:"seconds"`
		Modes   []string   `json:"modes"`
		Film    *shownFilm `json:"film"`
	}
	enables := make([]enable, len(found.Enables))
	for i, one := range found.Enables {
		enables[i] = enable{Seconds: math.Round(one.Seconds()*10) / 10, Modes: []string{}, Film: showFilm(opened.places[i])}
		if at := found.Wall(one.StartUs); !at.IsZero() {
			enables[i].At = &at
		}
		for _, mode := range one.Modes {
			if mode.Mode != "disabled" && !slices.Contains(enables[i].Modes, mode.Mode) {
				enables[i].Modes = append(enables[i].Modes, mode.Mode)
			}
		}
	}
	return map[string]any{
		"key": opened.key, "name": name, "bytes": found.Bytes, "seconds": float64(found.LastUs-found.FirstUs) / 1e6,
		"clock": found.Clock, "damaged": found.Damaged, "unread": append([]string{}, found.Unread...),
		"never_enabled": found.NeverEnabled, "values": len(found.Names), "code": found.Code, "enables": enables,
	}, nil
}

// films are the recordings that a log can belong to.
func (recorder *Recorder) films() []logfile.Film {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	films := []logfile.Film{}
	for _, recording := range recorder.list {
		filmed := slices.ContainsFunc(recording.Cameras, func(camera *RecordedCamera) bool { return camera.File != "" })
		if filmed && !recording.GoingOn && recording.Kind != KindClip {
			films = append(films, logfile.Film{Id: recording.Id, Started: recording.Started, Seconds: recording.Seconds,
				Enables: recording.enabledSpans()})
		}
	}
	return films
}

// enabledSpans is when a robot was enabled in a recording, from its marks. In a match that is when the match says so.
func (recording *Recording) enabledSpans() []logfile.Span {
	var spans []logfile.Span
	from := -1.0
	marks := slices.Clone(recording.Marks)
	slices.SortStableFunc(marks, func(a, b Mark) int { return int(math.Copysign(1, a.At-b.At)) })
	for _, mark := range marks {
		off := mark.Kind == "end" || recording.Kind == KindEnable && (mark.Text == "Disabled" || mark.Text == "Not known")
		switch {
		case mark.Kind != "phase" && mark.Kind != "end":
		case off && from >= 0:
			spans, from = append(spans, logfile.Span{From: from, To: mark.At}), -1
		case !off && from < 0:
			from = mark.At
		}
	}
	if from >= 0 {
		spans = append(spans, logfile.Span{From: from, To: recording.Seconds})
	}
	return logfile.Join(spans)
}

// toldSpans is the same from what the robot said meanwhile, and the names of the values that are kept with the film.
func (recorder *Recorder) toldSpans(id string) (spans []logfile.Span, names []string) {
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
	var values robotValues
	if err != nil || json.Unmarshal(data, &values) != nil {
		return nil, nil
	}
	for _, robot := range values.Recordings {
		for _, series := range robot.Series {
			names = append(names, series.Name)
		}
		var about struct {
			Seconds float64 `json:"seconds"`
			Modes   []struct {
				Mode string  `json:"mode"`
				At   float64 `json:"at"`
			} `json:"modes"`
		}
		if json.Unmarshal(robot.About, &about) != nil {
			continue
		}
		for i, mode := range about.Modes {
			until := about.Seconds
			if i+1 < len(about.Modes) {
				until = about.Modes[i+1].At
			}
			if mode.Mode != "disabled" {
				spans = append(spans, logfile.Span{From: robot.StartsAt + mode.At, To: robot.StartsAt + until})
			}
		}
	}
	return logfile.Join(spans), names
}

// readLog takes the values of one enable out of a log, for as long as the film beside it is.
func (recorder *Recorder) readLog(from io.Reader, key string, query url.Values) (any, error) {
	files := &recorder.logFiles
	files.mutex.Lock()
	at := slices.IndexFunc(files.open, func(one *openLog) bool { return one.key == key })
	var opened openLog
	if at >= 0 {
		opened = *files.open[at]
	}
	files.mutex.Unlock()
	number, err := strconv.Atoi(query.Get("enable"))
	if at < 0 || err != nil || number < 0 || number >= len(opened.found.Enables) {
		return nil, os.ErrNotExist
	}
	enable, place := opened.found.Enables[number], opened.places[number]
	if asked := query.Get("recording"); asked == noFilmAsked {
		place = logfile.Place{}
	} else if asked != "" && asked != place.Film {
		// Somebody knows better. The robot is enabled once in most films, and soon after their start.
		place = logfile.Place{Film: asked, StartsAt: recordBefore.Seconds(), Sure: logfile.Guess, Within: 5}
		if own := opened.found.Wall(enable.StartUs); !own.IsZero() {
			recorder.mutex.Lock()
			if film := recorder.find(asked); film != nil {
				if in := own.Sub(film.Started).Seconds(); in > 0 && in < film.Seconds {
					place.StartsAt = in
				} else if spans := film.enabledSpans(); len(spans) > 0 {
					place.StartsAt = spans[0].From
				}
			}
			recorder.mutex.Unlock()
		}
	}
	var film *Recording
	var kept []string
	if place.Sure != logfile.NoFilm {
		recorder.mutex.Lock()
		if known := recorder.find(place.Film); known != nil {
			copied := known.clone()
			film = &copied
		}
		recorder.mutex.Unlock()
	}
	if film == nil {
		place = logfile.Place{}
	} else {
		var spans []logfile.Span
		spans, kept = recorder.toldSpans(film.Id)
		place = place.Refine(enable, spans)
	}

	// From here on in the log's time. Without a film there is a little of what was before and after.
	around := aroundFilm.Microseconds()
	fromUs, toUs := enable.StartUs-around/3, enable.EndUs+around/3
	if film != nil {
		begins := enable.StartUs - int64(place.StartsAt*1e6)
		fromUs, toUs = min(fromUs, begins-around), max(toUs, begins+int64(film.Seconds*1e6)+around)
	}
	fromUs, toUs = max(fromUs, opened.found.FirstUs), min(toUs, opened.found.LastUs)
	series, err := opened.found.Read(from, fromUs, toUs)
	if err != nil {
		return nil, err
	}

	seconds := func(us int64) float64 { return math.Round(float64(us-fromUs)/1e3) / 1e3 }
	type mode struct {
		Mode string  `json:"mode"`
		At   float64 `json:"at"`
	}
	modes := []mode{}
	for _, one := range opened.found.Enables {
		for _, change := range one.Modes {
			if change.AtUs >= fromUs && change.AtUs <= toUs {
				modes = append(modes, mode{change.Mode, seconds(change.AtUs)})
			}
		}
	}
	about, err := json.Marshal(map[string]any{"seconds": seconds(toUs), "modes": modes, "code": opened.found.Code,
		"alerts": []any{}, "marks": []any{}, "limits": []any{}})
	if err != nil {
		return nil, err
	}
	opened.enable, opened.series = number, series
	opened.about = keptRobot{Id: "log", About: about,
		StartsAt: math.Round((place.StartsAt-seconds(enable.StartUs))*1000) / 1000,
		Names:    []valueName{}, Series: []keptSeries{}}
	// Without a film the time is counted from a little before the enable, as in a film.
	opened.title, opened.length = opened.name, enable.Seconds()+2*recordBefore.Seconds()
	if film == nil {
		opened.about.StartsAt = recordBefore.Seconds() - seconds(enable.StartUs)
	}
	for _, name := range opened.found.Names {
		opened.about.Names = append(opened.about.Names, valueName{name.Name, name.Kind})
	}
	for _, name := range opened.firstNames(kept) {
		opened.about.Series = append(opened.about.Series, showSeries(series[name]))
	}

	files.mutex.Lock()
	defer files.mutex.Unlock()
	for i, one := range files.open {
		if one.key == key {
			files.open[i] = &opened
		} else {
			one := *one
			one.series, one.enable = nil, -1 // One enable's values at a time are enough for the memory.
			files.open[i] = &one
		}
	}
	return map[string]any{"values": fmt.Sprintf("/recordings/open/%s-%d/%s", key, number, robotValuesFile),
		"film": showFilm(place)}, nil
}

// firstNames are the values to show before somebody chooses: the battery, what is kept with the film too, and otherwise
// some that change.
func (opened *openLog) firstNames(kept []string) []string {
	var names []string
	add := func(name string) {
		if opened.series[name] != nil && !slices.Contains(names, name) && len(names) < valuesKept {
			names = append(names, name)
		}
	}
	for _, name := range opened.found.Names {
		if isBattery(name.Name) {
			add(name.Name)
		}
	}
	batteries := len(names)
	for _, name := range kept {
		add(name)
	}
	// What the field and the Driver Station told the robot is no news.
	outside := func(name string) bool {
		return strings.HasPrefix(name, "/FMSInfo/") || strings.HasPrefix(name, "/DriverStation/") || strings.HasPrefix(name, "DS:")
	}
	for _, points := range []int{2, 1} { // Those that change first.
		for _, folder := range []string{"/Telemetry/", "/Robot/", ""} {
			for _, name := range opened.found.Names {
				if len(names) < batteries+firstValues && strings.HasPrefix(name.Name, folder) && name.Kind == "number" &&
					!outside(name.Name) && opened.series[name.Name] != nil && len(opened.series[name.Name].Times) >= points {
					add(name.Name)
				}
			}
		}
	}
	return names
}

func showSeries(series *logfile.Series) keptSeries {
	shown := keptSeries{Name: series.Name, Kind: series.Kind, Times: series.Times, Cut: series.Cut,
		Values: make([]any, len(series.Values))}
	for i, value := range series.Values {
		switch {
		case series.Kind == "flag":
			shown.Values[i] = value != 0
		case !math.IsNaN(value) && !math.IsInf(value, 0): // Those cannot be shown, and JSON cannot have them.
			shown.Values[i] = value
		}
	}
	return shown
}

// find gives the log that has an enable's values. The mutex is held.
func (files *logFiles) find(key string) *openLog {
	key, enable, _ := strings.Cut(key, "-")
	for _, one := range files.open {
		if one.key == key && one.series != nil && strconv.Itoa(one.enable) == enable {
			return one
		}
	}
	return nil
}

// openedValues are robotValues with what a page needs when there is no recording that they belong to.
type openedValues struct {
	robotValues
	Title   string  `json:"title"`
	Seconds float64 `json:"seconds"`
}

func (files *logFiles) values(key string) (openedValues, bool) {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	opened := files.find(key)
	if opened == nil {
		return openedValues{}, false
	}
	return openedValues{robotValues{Recordings: []keptRobot{opened.about}}, opened.title, opened.length}, true
}

func (files *logFiles) value(key, name string) (keptSeries, bool) {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	opened := files.find(key)
	if opened == nil {
		return keptSeries{}, false
	}
	if series := opened.series[name]; series != nil {
		return showSeries(series), true
	}
	// It is in the log, but only later than this.
	if at := slices.IndexFunc(opened.found.Names, func(one logfile.Name) bool { return one.Name == name }); at >= 0 {
		return keptSeries{Name: name, Kind: opened.found.Names[at].Kind, Times: []float64{}, Values: []any{}}, true
	}
	return keptSeries{}, false
}

// ---- The other way round: from a recording to its log

// askLogFile gets the log of one recording of the robot: the file that the robot wrote itself when the FMS has it, and
// otherwise what the FMS wrote down.
func (follower *FmsFollower) askLogFile(ctx context.Context, robot string) (*http.Response, error) {
	var err error
	for _, file := range []string{"own.wpilog", "log.wpilog"} {
		var request *http.Request
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, follower.address+robotPath(robot)+"/"+file, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", "galaxia-camera")
		if follower.token != "" {
			request.Header.Set("Authorization", "Bearer "+follower.token)
		}
		var response *http.Response
		if response, err = follower.events.Do(request); err != nil {
			log.Printf("The FMS did not give a log: %v", err)
			return nil, errors.New("The FMS does not answer, and it is what has the log")
		}
		// An FMS that does not know the address may answer it with a page.
		if response.StatusCode == http.StatusOK && !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
			return response, nil
		}
		response.Body.Close()
		err = fmsRefusal{response.StatusCode, "The FMS does not have this log any more, or does not give it"}
	}
	return nil, err
}

func (recorder *Recorder) saveLog(w http.ResponseWriter, r *http.Request, id string) {
	robot := r.URL.Query().Get("robot")
	recorder.mutex.Lock()
	var robots []string
	if recording := recorder.find(id); recording != nil {
		robots = slices.Clone(recording.Robots)
	}
	recorder.mutex.Unlock()
	if robot == "" && len(robots) > 0 {
		robot = robots[0]
	}
	if !slices.Contains(robots, robot) {
		http.Error(w, "There is no log of a robot with this recording", http.StatusNotFound)
		return
	}
	if recorder.logFiles.ask == nil {
		http.Error(w, "This program does not follow an FMS, and the FMS is what has the log", http.StatusBadGateway)
		return
	}
	response, err := recorder.logFiles.ask(r.Context(), robot)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", fileType)
	w.Header().Set("Content-Disposition", `attachment; filename="robot-`+plainName(robot)+`.wpilog"`)
	if response.ContentLength > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	if r.Method == http.MethodHead {
		return
	}
	_, err = io.Copy(patientWriter{w, http.NewResponseController(w)}, response.Body)
	if err != nil && r.Context().Err() == nil {
		log.Printf("The log of a recording broke off: %v", err)
		panic(http.ErrAbortHandler) // So that the browser does not take half a file for a whole one.
	}
}

// plainName leaves of a name what can be in a file's name everywhere.
func plainName(name string) string {
	return strings.Map(func(letter rune) rune {
		if letter < 128 && (letter == '-' || letter >= '0' && letter <= '9' || letter >= 'a' && letter <= 'z' ||
			letter >= 'A' && letter <= 'Z') {
			return letter
		}
		return -1
	}, name)
}

// showFolder opens a folder in the computer's own window for files. A variable for the tests.
var showFolder = func(path string) error {
	program := map[string]string{"windows": "explorer.exe", "darwin": "open"}[runtime.GOOS]
	if program == "" {
		program = "xdg-open"
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	command := exec.Command(program, path)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }() // Explorer's own answer says nothing.
	return nil
}
