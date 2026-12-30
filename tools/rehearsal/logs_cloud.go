// The internet of the evening of enables (logs_evening.go): DogLog's Cloud and the team's storage, both pretended, and the
// line to them, which can be cut. Everything that the camera program sends out goes through that line, so this sees all of
// it. What came of it is read with requests of its own and not with the programs' packages, which could be wrong the same
// way on both sides.

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	cloudPort   = 9101 // On the driver station PC, as DogLog's address is there for this evening.
	storagePort = 9102
	// The storage's own, which must be nowhere but in requests to it, where the secret one never is.
	pretendBucket    = "films"
	pretendKeyId     = "rehearsal-access-key-id"
	pretendSecretKey = "rehearsal-secret-access-key"
	// What a stream leaves for uploads at most, and what may still be on its way when it begins.
	streamLeaves    = 2_000_000 / 8
	alreadyOnItsWay = 9 << 20
	// How far film and log may be apart, when the program says that it is sure.
	offsetWithin = 0.1
	// The pause of an upload after a stream, and the robot's log that is waited for, take the longest.
	registeredWithin = 4 * time.Minute
	// Each one waits for its films to be blurred and made smaller, one after the other. On four slow cores that is 7 s.
	registeredEach = 12 * time.Second
)

// pretendInternet is what is outside of the field.
type pretendInternet struct {
	there          atomic.Bool
	cloud, storage http.Handler
	changeKey      func() error
	object         func(path string) ([]byte, bool) // What lies in the storage.
	objects        func() map[string]int64          // Every path there with its size.
	key            func() string
	stumble, tidy  func() error

	mu       sync.Mutex
	asked    int   // Requests of any kind.
	sent     int64 // Bytes to the storage.
	liveFrom int64 // What was sent when the stream began, and
	liveAt   time.Time
	changes  [][]byte // Everything that DogLog's Cloud was told.
}

// line is the way to one of the two. Without internet a connection breaks.
func (internet *pretendInternet) line(to http.Handler, isStorage bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !internet.there.Load() {
			panic(http.ErrAbortHandler)
		}
		internet.mu.Lock()
		internet.asked++
		internet.mu.Unlock()
		if isStorage {
			r.Body = &counted{r.Body, internet}
		} else if r.Method == http.MethodPost {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				panic(http.ErrAbortHandler)
			}
			internet.mu.Lock()
			internet.changes = append(internet.changes, body)
			internet.mu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		to.ServeHTTP(w, r)
	})
}

// counted counts what is sent, and loses the connection when the internet goes in the middle of it.
type counted struct {
	io.ReadCloser
	internet *pretendInternet
}

func (body *counted) Read(data []byte) (int, error) {
	if !body.internet.there.Load() {
		return 0, errors.New("the internet is gone")
	}
	n, err := body.ReadCloser.Read(data)
	body.internet.mu.Lock()
	body.internet.sent += int64(n)
	body.internet.mu.Unlock()
	return n, err
}

func (e *logsEvening) connect() {
	e.begin("DogLog and the team's storage")
	if state, err := e.atCameras().get("/doglog.json"); err != nil || state["can"] != true {
		e.notYet("DogLog")
		return
	}
	internet, err := newPretendInternet()
	e.must("the pretended Cloud and storage are there", func() error {
		if err != nil {
			return err
		}
		internet.there.Store(true)
		return errors.Join(
			e.station.listen(cloudPort, func(listener net.Listener) {
				_ = http.Serve(listener, internet.line(internet.cloud, false))
			}),
			e.station.listen(storagePort, func(listener net.Listener) {
				_ = http.Serve(listener, internet.line(internet.storage, true))
			}),
		)
	})
	e.check("before anything is set up, a recording stays here and nobody outside is asked", func() error {
		if err := e.enable("before DogLog was set up", nil); err != nil {
			return err
		}
		e.before = len(e.enables)
		if internet.asked != 0 {
			return fmt.Errorf("there were %d requests", internet.asked)
		}
		return nil
	})
	page := e.atCameras()
	e.must("the storage is set up on the page DogLog, as a person does", func() error {
		_, err := page.post("/doglog/storage", object{
			"endpoint": fmt.Sprintf("http://127.0.0.1:%d", storagePort), "bucket": pretendBucket, "root": "",
			"access_key_id": pretendKeyId, "secret_access_key": pretendSecretKey,
		})
		return err
	})
	e.must("Check everything finds nothing wrong", func() error {
		if _, err := page.post("/doglog/check", object{}); err != nil {
			return err
		}
		return within(60*time.Second, func() error {
			answer, err := page.get("/doglog.json")
			if err != nil {
				return err
			}
			if at(answer, "check", "running") == true || at(answer, "check", "ok") != true {
				return fmt.Errorf("the check is %v", answer["check"])
			}
			return nil
		})
	})
	if list, err := page.get("/recordings.json"); err == nil && list["doglog"] == nil {
		e.notYet("what sends the recordings")
		return
	}
	e.must("sending is turned on", func() error { return done(page.post("/doglog/switch", object{"on": true})) })
	e.cloud = internet
	e.must("a part of the picture of one camera is to be blurred", func() error {
		return done(page.post("/blur/cameras/"+blurredCamera, object{"areas": []object{blurredArea}}))
	})
}

func (internet *pretendInternet) newKey() error { return internet.changeKey() }

func (internet *pretendInternet) streamBegins() {
	if internet == nil {
		return
	}
	internet.mu.Lock()
	defer internet.mu.Unlock()
	internet.liveFrom, internet.liveAt = internet.sent, time.Now()
}

func (internet *pretendInternet) streamUndisturbed() error {
	internet.mu.Lock()
	defer internet.mu.Unlock()
	sent, may := internet.sent-internet.liveFrom, time.Since(internet.liveAt).Seconds()*streamLeaves+alreadyOnItsWay
	if float64(sent) > may {
		return fmt.Errorf("%d bytes were sent in %.0f s of the stream", sent, time.Since(internet.liveAt).Seconds())
	}
	return nil
}

// What DogLog has in the end

type cloudFile struct {
	Id     string   `json:"id"`
	RunId  string   `json:"runId"`
	Kind   string   `json:"kind"`
	Path   string   `json:"path"`
	Size   int64    `json:"size"`
	Camera string   `json:"camera"`
	Offset *float64 `json:"offset"`
}

type cloudRun struct {
	Id       string  `json:"id"`
	Key      string  `json:"key"`
	Start    string  `json:"start"`
	Duration float64 `json:"duration"`
	files    []cloudFile
}

// runs asks the Cloud for everything it has, page by page, as any tool with the key can.
func (internet *pretendInternet) runs() (map[string]*cloudRun, error) {
	runs, files, cursor := map[string]*cloudRun{}, []cloudFile{}, ""
	for {
		request := httptest.NewRequest("GET", "/v1/runs?limit=100"+cursor, nil)
		request.Header.Set("Authorization", "Bearer "+internet.key())
		answer := httptest.NewRecorder()
		internet.cloud.ServeHTTP(answer, request)
		if answer.Code != http.StatusOK {
			return nil, fmt.Errorf("the Cloud answers %d: %s", answer.Code, answer.Body)
		}
		var page struct {
			Runs       []cloudRun  `json:"runs"`
			Files      []cloudFile `json:"files"`
			NextCursor *string     `json:"nextCursor"`
		}
		if err := json.Unmarshal(answer.Body.Bytes(), &page); err != nil {
			return nil, err
		}
		for _, one := range page.Runs {
			runs[one.Id] = &one
		}
		files = append(files, page.Files...)
		if page.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + *page.NextCursor
	}
	byKey := map[string]*cloudRun{}
	for _, file := range files {
		if run := runs[file.RunId]; run != nil {
			run.files = append(run.files, file)
		}
	}
	for _, run := range runs {
		if byKey[run.Key] != nil {
			return nil, fmt.Errorf("two runs have the key %q", run.Key)
		}
		byKey[run.Key] = run
	}
	return byKey, nil
}

func (e *logsEvening) inTheCloud() {
	if e.cloud == nil {
		return
	}
	e.begin("Every enable is a run in DogLog, with its log and its films")
	e.check("everything is sent in the end", func() error {
		return within(registeredWithin+time.Duration(len(e.enables))*registeredEach, func() error {
			films, err := e.sentFilms()
			if err != nil {
				return err
			}
			states := map[string]int{}
			problem := ""
			for _, one := range films {
				states[one.DogLog.State]++
				if one.DogLog.Problem != "" {
					problem = one.DogLog.Problem
				}
			}
			if states["registered"] != len(films) {
				time.Sleep(time.Second)
				return fmt.Errorf("the recordings are %v, and one says %q", states, problem)
			}
			return nil
		})
	})
	runs, err := e.cloud.runs()
	e.check("DogLog's list can be read, and no run is there twice", func() error { return err })
	if err != nil {
		return
	}
	eachFilm := func(ask func(one film, run *cloudRun) error) func() error {
		return func() error {
			films, err := e.sentFilms()
			problems := []error{err}
			for _, one := range films {
				run := runs[one.DogLog.Run]
				if run == nil {
					err = fmt.Errorf("DogLog has no run %q", one.DogLog.Run)
				} else {
					err = ask(one, run)
				}
				if err != nil {
					problems = append(problems, fmt.Errorf("%s: %w", one.Id, err))
				}
			}
			return errors.Join(problems...)
		}
	}
	e.check("each recording is one run, with a log and every film", eachFilm(func(one film, run *cloudRun) error {
		logs, films := 0, 0
		for _, file := range run.files {
			if file.Kind == "log" {
				logs++
			} else {
				films++
			}
		}
		if logs == 0 || films != len(one.Cameras) || run.Start == "" {
			return fmt.Errorf("it has %d logs and %d films of %d, and starts at %q", logs, films, len(one.Cameras), run.Start)
		}
		return nil
	}))
	e.check("no run is there that is no recording", func() error {
		films, err := e.sentFilms()
		if err == nil && len(runs) != len(films) {
			err = fmt.Errorf("there are %d runs for %d recordings", len(runs), len(films))
		}
		return err
	})
	e.check("every registered file lies in the storage, whole", eachFilm(func(_ film, run *cloudRun) error {
		for _, file := range run.files {
			data, there := e.cloud.object(file.Path)
			if !there || int64(len(data)) != file.Size {
				return fmt.Errorf("%s has %d bytes and not %d", file.Path, len(data), file.Size)
			}
		}
		return nil
	}))
	e.check("nothing lies in the storage that DogLog does not know, and nothing was sent twice", func() error {
		known, all := map[string]bool{keyInStorage: true}, int64(0)
		for _, run := range runs {
			for _, file := range run.files {
				known[file.Path] = true
			}
		}
		for path, size := range e.cloud.objects() {
			if all += size; !known[path] {
				return fmt.Errorf("%s is not in DogLog", path)
			}
		}
		// What was on its way when the power or the internet went is sent again.
		if again := e.cloud.sent - all; again > all/3+alreadyOnItsWay {
			return fmt.Errorf("%d bytes were sent for %d in the storage", e.cloud.sent, all)
		}
		return nil
	})
	e.check("no upload was begun and forgotten", e.cloud.tidy)
	e.check("no two logs have the same name, by which Studio finds a log's run", func() error {
		names := map[string]string{}
		for file := range e.cloud.objects() {
			if path.Ext(file) == ".mp4" {
				continue
			}
			if names[path.Base(file)] != "" {
				return fmt.Errorf("%s and %s", names[path.Base(file)], file)
			}
			names[path.Base(file)] = file
		}
		return nil
	})
	e.check("in each, the moment that the robot flashes is the same one in the log and in the films",
		eachFilm(e.linedUp))
	e.check("DogLog was told no person's name, and no key of the storage", func() error {
		for _, body := range e.cloud.changes {
			for _, secret := range []string{pretendKeyId, pretendSecretKey, e.token, "programmer", "mentor", "Owner"} {
				if strings.Contains(string(body), secret) {
					return fmt.Errorf("%q is in %.300s", secret, body)
				}
			}
		}
		return nil
	})
	e.check("no key is in what the program wrote, or in the recordings' folder", e.noKeyLeft)
}

// deleteOne is a person who deletes a recording, which goes from everywhere, and only that one.
func (e *logsEvening) deleteOne() {
	if e.cloud == nil {
		return
	}
	e.check("a recording that a person deletes goes from this computer, DogLog and the storage, and no other does", func() error {
		all, err := e.films()
		if err != nil {
			return err
		}
		films, err := e.sentFilms()
		if err != nil {
			return err
		}
		gone := films[0]
		before, err := e.cloud.runs()
		if err != nil {
			return err
		}
		if before[gone.DogLog.Run] == nil {
			return fmt.Errorf("DogLog has no run %q", gone.DogLog.Run)
		}
		if _, err = e.atCameras().post("/recordings/"+url.PathEscape(gone.Id)+"/delete", object{}); err != nil {
			return err
		}
		return within(time.Minute, func() error {
			after, err := e.cloud.runs()
			if err != nil {
				return err
			}
			if after[gone.DogLog.Run] != nil || len(after) != len(before)-1 {
				return fmt.Errorf("DogLog has %d runs after %d", len(after), len(before))
			}
			for _, file := range before[gone.DogLog.Run].files {
				if _, there := e.cloud.object(file.Path); there {
					return fmt.Errorf("%s is still in the storage", file.Path)
				}
			}
			left, err := e.films()
			if err == nil && len(left) != len(all)-1 {
				err = fmt.Errorf("%d recordings are left of %d", len(left), len(all))
			}
			return err
		})
	})
}

// sentFilms are the recordings from after DogLog was set up.
func (e *logsEvening) sentFilms() ([]film, error) {
	films, err := e.films()
	if err != nil {
		return nil, err
	}
	sent := []film{}
	for _, one := range films {
		if one.end().After(e.enables[e.before-1].end.Add(betweenEnables)) {
			sent = append(sent, one)
		}
	}
	if len(sent) == 0 {
		return nil, errors.New("no recording is new enough to be sent")
	}
	return sent, nil
}

// linedUp works out where a film has to stand beside its log, from the moment the robot flashed.
func (e *logsEvening) linedUp(one film, run *cloudRun) error {
	flashed := time.Time{}
	for _, enabled := range e.enables {
		if !enabled.flash.IsZero() && enabled.flash.After(one.Started) && enabled.flash.Before(one.end()) {
			flashed = enabled.flash
		}
	}
	if flashed.IsZero() {
		return nil // The power was gone at that moment.
	}
	for _, log := range run.files {
		if log.Kind != "log" {
			continue
		}
		data, _ := e.cloud.object(log.Path)
		begin, flash, err := flashInLog(data)
		if err != nil {
			return fmt.Errorf("%s: %w", log.Path, err)
		}
		if len(run.files) < 2 {
			return errors.New("it has no film")
		}
		for _, file := range run.files {
			if file.Kind != "video" {
				continue
			}
			if file.Offset == nil {
				return fmt.Errorf("%s has no offset", file.Path)
			}
			off := math.Inf(1)
			// A camera that came back has several films, and which is which only the moment tells.
			for _, camera := range one.Cameras {
				inFilm := flashed.Sub(one.Started).Seconds() - camera.StartsAt
				if off = min(off, math.Abs(flash-begin+*file.Offset-inFilm)); off <= offsetWithin {
					break
				}
			}
			if off > offsetWithin {
				return fmt.Errorf("%s with offset %.3f is %.0f ms off", file.Path, *file.Offset, off*1000)
			}
		}
	}
	return nil
}

// flashInLog reads a .wpilog: when its first value is, which DogLog Studio counts from, and when the robot's flash went on.
func flashInLog(data []byte) (begin, flash float64, err error) {
	if len(data) < 12 || string(data[:6]) != "WPILOG" {
		return 0, 0, errors.New("it is no .wpilog")
	}
	begin, entry := math.Inf(1), uint64(0)
	name := []byte(strings.TrimPrefix(flashValue, "/"))
	number := func(b []byte) (value uint64) {
		var whole [8]byte
		copy(whole[:], b)
		return binary.LittleEndian.Uint64(whole[:])
	}
	for rest := data[12+number(data[8:12]):]; len(rest) > 0; {
		id, size, when := int(rest[0]&3)+1, int(rest[0]>>2&3)+1, int(rest[0]>>4&7)+1
		head := 1 + id + size + when
		if len(rest) < head {
			return 0, 0, errors.New("its last record is cut off")
		}
		which, length := number(rest[1:1+id]), int(number(rest[1+id:1+id+size]))
		at := float64(number(rest[1+id+size:head])) / 1e6
		if len(rest) < head+length {
			return 0, 0, errors.New("its last record is cut off")
		}
		payload := rest[head : head+length]
		switch {
		case which != 0:
			begin = min(begin, at)
			if which == entry && length == 1 && payload[0] == 1 && flash == 0 {
				flash = at
			}
		case length > 5 && payload[0] == 0 && bytes.Contains(payload, name):
			entry = number(payload[1:5])
		}
		rest = rest[head+length:]
	}
	if flash == 0 {
		return 0, 0, fmt.Errorf("it has no %s that goes on", flashValue)
	}
	return begin, flash, nil
}

// noKeyLeft looks for the keys where nobody may find them.
func (e *logsEvening) noKeyLeft() error {
	places := map[string][]byte{"what the camera program wrote": []byte(e.camera.output.String())}
	folder := e.filmsFolder() + "/recordings"
	if err := readSmallFiles(folder, places); err != nil {
		return err
	}
	for _, path := range []string{"/doglog.json", "/recordings.json", "/load.json", "/cameras.json"} {
		if data, err := e.atCameras().fetch(path); err == nil {
			places[path] = data
		}
	}
	for place, text := range places {
		for what, key := range map[string]string{"the storage's secret": pretendSecretKey, "DogLog's key": e.cloud.key()} {
			if bytes.Contains(text, []byte(key)) {
				return fmt.Errorf("%s is in %s", what, place)
			}
		}
	}
	return nil
}

func readSmallFiles(folder string, into map[string][]byte) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := folder + "/" + entry.Name()
		if entry.IsDir() {
			if err = readSmallFiles(path, into); err != nil {
				return err
			}
			continue
		}
		if info, err := entry.Info(); err != nil || info.Size() > 1<<20 {
			continue
		}
		if data, err := os.ReadFile(path); err == nil {
			into[path] = data
		}
	}
	return nil
}
