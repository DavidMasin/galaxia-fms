package camera

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/studiolink"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// "Open in DogLog Studio": the same recording at the same second in Studio on this computer, and the way back, films
// that follow Studio's cursor. What starts Studio's command is in studiolink/; here is which log it is, and where its
// time begins in the recording.

const (
	// Longer than anything that studiolink waits for, as this server gives an answer 10 seconds otherwise.
	studioAnswers = 100 * time.Second
	// Two pages that follow Studio cost no more than one.
	cursorIsFresh    = 700 * time.Millisecond
	largestStudioLog = 512 << 20
	// The log of a run in DogLog begins this long before the recording, where the films begin, or with the robot's first
	// recording in it if that is earlier. See docs/doglog.md.
	runBegins = -3.0
)

//go:embed studio_open.js
var studioScript []byte

func init() {
	reviewPages["studio.js"] = struct {
		kind string
		data []byte
	}{"text/javascript; charset=utf-8", studioScript}
}

// studioOpener is what a Recorder has for this. Its zero value works, without an FMS and without DogLog.
type studioOpener struct {
	once   sync.Once
	studio *studiolink.Studio
	// askLog writes a log of the robot, as the FMS has it; nil without an FMS.
	askLog func(ctx context.Context, robot string, to io.Writer) error
	// zero is where the log of a recording's run begins, in seconds since the recording's start, and whether that is
	// sure. nil: runBegins says it.
	zero func(id string) (seconds float64, sure bool, err error)
	// run is a recording's run in DogLog; nil: what its JSON says.
	run func(recording Recording) (id, link string)

	mutex  sync.Mutex
	opened openedInStudio
	asking sync.Mutex
	cursor map[string]any
	asked  time.Time
}

// openedInStudio is what was shown last.
type openedInStudio struct {
	key, recording string
	begins         float64
	about          bool
}

type studioAnswer struct {
	Opened bool `json:"opened"`
	Moved  bool `json:"moved"`
	// About: the moment is right to a second or so, and not to a picture.
	About bool   `json:"about"`
	By    string `json:"by,omitempty"`   // run or file.
	Link  string `json:"link,omitempty"` // For a browser, where Studio is not on this computer.
	Why   string `json:"why,omitempty"`
}

func (opener *studioOpener) program() *studiolink.Studio {
	opener.once.Do(func() {
		if opener.studio == nil {
			opener.studio = studiolink.New()
		}
	})
	return opener.studio
}

// runOf reads a recording's run in DogLog as every page reads it, from the recording's own JSON. So it is there as soon
// as something fills it in.
func runOf(recording Recording) (id, link string) {
	data, err := json.Marshal(recording)
	if err != nil {
		return "", ""
	}
	return readRun(data)
}

func readRun(data []byte) (id, link string) {
	var known struct {
		Doglog struct {
			Id   string `json:"id"`
			Link string `json:"link"`
		} `json:"doglog"`
	}
	_ = json.Unmarshal(data, &known)
	if !strings.HasPrefix(known.Doglog.Link, "https://") {
		known.Doglog.Link = ""
	}
	return known.Doglog.Id, known.Doglog.Link
}

func (opener *studioOpener) runOf(recording Recording) (id, link string) {
	if opener.run != nil {
		return opener.run(recording)
	}
	return runOf(recording)
}

// showStudio answers what pages ask about Studio.
func (recorder *Recorder) showStudio(w http.ResponseWriter, r *http.Request, path string) bool {
	switch path {
	case "studio.json":
		answerJson(w, http.StatusOK, map[string]bool{"command": recorder.opener.program().Installed()})
	case "studio/cursor":
		answerJson(w, http.StatusOK, recorder.studioCursor(r.Context()))
	default:
		return false
	}
	return true
}

// openInStudio is POST /recordings/studio. The caller has checked who asks.
func (recorder *Recorder) openInStudio(w http.ResponseWriter, r *http.Request) {
	var asked struct {
		Recording string  `json:"recording"`
		Run       string  `json:"run"`
		At        float64 `json:"at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&asked); err != nil {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(studioAnswers))
	// A page that is closed in the middle must not leave Studio half way. It has its own time limits.
	answer := recorder.studioOpen(context.WithoutCancel(r.Context()), asked.Recording, asked.Run, asked.At)
	answerJson(w, http.StatusOK, answer)
}

func (recorder *Recorder) studioOpen(ctx context.Context, id, run string, at float64) studioAnswer {
	recorder.mutex.Lock()
	var recording Recording
	for _, known := range recorder.list {
		if id != "" && known.Id == id {
			recording = known.clone()
		} else if id == "" && run != "" {
			if theirs, _ := recorder.opener.runOf(known.clone()); theirs == run {
				recording = known.clone()
			}
		}
	}
	recorder.mutex.Unlock()
	opener := &recorder.opener
	switch {
	case recording.Id == "":
		return studioAnswer{Why: "This recording is not on this computer any more"}
	case recording.GoingOn:
		return studioAnswer{Why: "This is still being recorded. Try again when it has ended"}
	}
	run, link := opener.runOf(recording)
	if !opener.program().Installed() {
		if link != "" {
			return studioAnswer{Link: link, Why: "DogLog Studio is not installed on this computer, so it opens in the browser"}
		}
		return studioAnswer{Why: "DogLog Studio is not installed on this computer. Get it from doglog.dev, and press again"}
	}
	var err error
	answer := studioAnswer{Link: link}
	var what studiolink.What
	opened := openedInStudio{recording: recording.Id}
	if run != "" {
		answer.By, what.Run = "run", run
		opened.key = "run " + run
		opened.begins, opened.about = recorder.runBegins(recording)
	} else {
		answer.By = "file"
		var remove func()
		what.Path, opened, remove, err = recorder.logForStudio(ctx, recording, at)
		// Studio has read the whole file when it answers. What stays would outlive a recording that somebody deletes.
		defer remove()
	}
	if err != nil {
		return studioAnswer{Link: link, Why: sentence(err)}
	}
	what.Key = opened.key
	answer.About = opened.about
	answer.Moved, answer.Why, err = opener.program().Open(ctx, what, at-opened.begins)
	if err != nil {
		answer.Why, answer.About = sentence(err), false
		return answer
	}
	answer.Opened = true
	opener.mutex.Lock()
	opener.opened = opened
	opener.mutex.Unlock()
	return answer
}

// sentence is an error as a page shows it.
func sentence(err error) string {
	text := err.Error()
	return strings.ToUpper(text[:1]) + text[1:]
}

// robotsBeside reads which of the robot's recordings lie in a recording, and where.
func (recorder *Recorder) robotsBeside(recording Recording) (values robotValues, err error) {
	if !recording.RobotData {
		return values, errors.New("There is no log of the robot with this recording")
	}
	data, err := os.ReadFile(filepath.Join(recorder.folder, recording.Id, robotValuesFile))
	if err == nil {
		err = json.Unmarshal(data, &values)
	}
	if err != nil || len(values.Recordings) == 0 {
		return values, errors.New("What the robot said in this recording could not be read")
	}
	return values, nil
}

func (recorder *Recorder) runBegins(recording Recording) (begins float64, about bool) {
	if recorder.opener.zero != nil {
		if begins, sure, err := recorder.opener.zero(recording.Id); err == nil {
			return begins, !sure
		}
	}
	if begins = runBegins; recording.Kind == KindClip {
		begins = 0 // Its films begin where it does.
	}
	if values, err := recorder.robotsBeside(recording); err == nil && recording.Kind != KindClip {
		begins = min(begins, values.Recordings[0].StartsAt)
	}
	return begins, true
}

// logForStudio gets the log of the robot's recording at a moment from the FMS, for a recording that is not in DogLog.
func (recorder *Recorder) logForStudio(ctx context.Context, recording Recording, at float64) (path string,
	opened openedInStudio, remove func(), err error) {
	remove = func() {}
	values, err := recorder.robotsBeside(recording)
	if err != nil {
		return "", opened, remove, err
	}
	if recorder.opener.askLog == nil {
		return "", opened, remove, errors.New("This program does not follow an FMS, which has the log")
	}
	// The one that goes on at that moment, or went on last before it.
	chosen := 0
	for i, robot := range values.Recordings {
		if robot.StartsAt <= at {
			chosen = i
		}
	}
	robot := values.Recordings[chosen]
	folder, err := os.MkdirTemp("", "galaxia-studio-")
	if err != nil {
		return "", opened, remove, err
	}
	remove = func() { _ = os.RemoveAll(folder) }
	// Studio shows this name, and takes two files of one name for the same. The recording's own name can hold words that
	// somebody typed.
	name := fmt.Sprintf("galaxia-%s-%d.wpilog", recording.Started.Local().Format("20060102-150405.000"), chosen+1)
	path = filepath.Join(folder, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", opened, remove, err
	}
	err = recorder.opener.askLog(ctx, robot.Id, file)
	if closed := file.Close(); err == nil {
		err = closed
	}
	return path, openedInStudio{"file " + name, recording.Id, robot.StartsAt, values.ClockUnknown}, remove, err
}

// askLog copies a log of the robot from the FMS. Never during a match, as everything else that is large.
func (follower *FmsFollower) askLog(ctx context.Context, robot string, to io.Writer) error {
	follower.mutex.Lock()
	busy := follower.match != nil && follower.match.running()
	follower.mutex.Unlock()
	if busy {
		return errors.New("The log comes from the FMS, and a match is running there. Try again after it")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, follower.address+robotPath(robot)+"/log.wpilog", nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "galaxia-camera")
	if follower.token != "" {
		request.Header.Set("Authorization", "Bearer "+follower.token)
	}
	response, err := follower.patient.Do(request)
	if err != nil {
		return errors.New("The log comes from the FMS, which does not answer")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("The FMS does not have the log of this recording any more, or does not give it")
	}
	count, err := io.Copy(to, io.LimitReader(response.Body, largestStudioLog+1))
	switch {
	case count > largestStudioLog:
		return errors.New("The log is too large to hand to DogLog Studio from here")
	case err != nil:
		return errors.New("The log did not come whole from the FMS. Try again")
	}
	return nil
}

// studioCursor is where Studio is, for a page that follows it. Nothing runs between two questions, so it costs nothing
// from the moment that no page asks. While a film is being made it is not asked either: films come first.
func (recorder *Recorder) studioCursor(ctx context.Context) map[string]any {
	recorder.mutex.Lock()
	filming := len(recorder.sessions) > 0
	recorder.mutex.Unlock()
	if filming {
		return map[string]any{"why": "Waiting: something is being recorded"}
	}
	opener := &recorder.opener
	opener.asking.Lock()
	defer opener.asking.Unlock()
	if opener.cursor != nil && time.Since(opener.asked) < cursorIsFresh {
		return opener.cursor
	}
	key, after, err := opener.program().Cursor(ctx)
	opener.mutex.Lock()
	opened := opener.opened
	opener.mutex.Unlock()
	switch {
	case err != nil:
		opener.cursor = map[string]any{"why": sentence(err)}
	case key != opened.key:
		opener.cursor = map[string]any{"why": sentence(studiolink.ErrNothingShown)}
	default:
		opener.cursor = map[string]any{"recording": opened.recording, "at": after + opened.begins, "about": opened.about}
	}
	opener.asked = time.Now()
	return opener.cursor
}
