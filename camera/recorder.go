package camera

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/repair"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// The last seconds of every camera stay in memory, for a clip of what just happened and for a recording's start.
	keepTape = 60 * time.Second
	// A recording begins this long before it was asked for.
	recordBefore = 3 * time.Second
	// A forgotten recording ends by itself.
	longestRecording = 3 * time.Hour
	maxMarks         = 1000
	// Below this the disk is too full to record: the computer needs the rest for itself.
	leastFree = 5 << 30
	// One without a film is written down this often, so that after a crash it is known how long it went on.
	saveWithoutFilm = 10 * time.Second
	// A camera goes on in a new file after this much, so that finishing one always fits in what is left of the disk.
	largestVideo = 4 << 30
	// And below this it is time to say so: there is room for some 20 matches.
	littleFree = 10 << 30
	// How often the size of the folder and the free space are looked at.
	checkDiskEvery = 10 * time.Second
	lookAgain      = 20
	recordingFile  = "recording.json"
	unfinished     = ".part"
	diskFull       = "Not recording: the disk has less than 5 GB free"
)

// Kinds of recording.
const (
	KindMatch  = "match"  // Of a match or a practice run of the FMS.
	KindEnable = "enable" // Of a robot that was enabled outside of one, when somebody chose that; see enables.go.
	KindHand   = "hand"   // Started and stopped by a person.
	KindClip   = "clip"   // The last seconds, or a part of another recording, saved afterwards.
)

// Mark is a moment in a recording.
type Mark struct {
	At   float64 `json:"at"` // Seconds since the recording's start.
	Kind string  `json:"kind"`
	Text string  `json:"text"`
	markPress
}

// RecordedAlliance is one side of a recorded match.
type RecordedAlliance struct {
	Id    string  `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	Teams []int   `json:"teams"`
	Score float64 `json:"score"`
}

// RecordedCamera is one video of a recording. A camera that stopped and came back has several.
type RecordedCamera struct {
	Name     string  `json:"name"`
	File     string  `json:"file,omitempty"` // Where to get it from the receiver, once it is ready.
	Bytes    int64   `json:"bytes"`
	StartsAt float64 `json:"starts_at"` // Seconds since the recording's start; can be less than zero.
	Seconds  float64 `json:"seconds"`
	Problem  string  `json:"problem,omitempty"`
	Late     float64 `json:"late,omitempty"`    // What the camera itself needed, in seconds. StartsAt is without it. See timing.go.
	Checked  bool    `json:"checked,omitempty"` // Late is what a person measured.
	base     string  // The file's name without its ending.
	// Blur is what is blurred before the film may leave this computer; nil for nothing. See blur.go.
	Blur *FilmBlur `json:"blur,omitempty"`
}

// Recording is what all cameras saw during a match, or for as long as somebody wanted.
type Recording struct {
	Id        string             `json:"id"`
	Kind      string             `json:"kind"`
	Match     string             `json:"match"` // Its name, for people; a hand recording has one too.
	MatchId   int                `json:"match_id,omitempty"`
	Started   time.Time          `json:"started"` // Where its films begin: 3 seconds before what it is of.
	Seconds   float64            `json:"seconds"`
	GoingOn   bool               `json:"going_on"` // Still recording, or still being finished.
	Alliances []RecordedAlliance `json:"alliances"`
	Cameras   []*RecordedCamera  `json:"cameras"`
	Marks     []Mark             `json:"marks"`
	// ClockAhead is how many seconds the FMS's clock was ahead of this computer's; nil when nobody knew.
	ClockAhead *float64 `json:"clock_ahead,omitempty"`
	// ClockWithinMs is how far off that can be.
	ClockWithinMs int  `json:"clock_within_ms,omitempty"`
	RobotLog      bool `json:"robot_log"` // What the robots did is kept too; see robotlog.go.
	// RobotData: the values that the robot told of itself are kept too; see robotvalues.go.
	RobotData bool         `json:"robot_data"`
	Robots    []string     `json:"robots,omitempty"` // The FMS's recordings of the robot whose values these are.
	Run       *RecordedRun `json:"run,omitempty"`
	Kept      bool         `json:"kept"`            // Somebody marked it: it is never deleted by itself.
	Asked     bool         `json:"asked,omitempty"` // The FMS knows no more about it.
	// An enable that lasts longer than one film goes on in the next: Follows and GoesOnIn are their ids, and Part counts
	// them from 2.
	Follows  string       `json:"follows,omitempty"`
	GoesOnIn string       `json:"goes_on_in,omitempty"`
	Part     int          `json:"part,omitempty"`
	CutOff   bool         `json:"cut_off,omitempty"` // The program ended in the middle of it.
	DogLog   *DogLogState `json:"doglog,omitempty"`  // Nil for one that was never to go there; see doglog.go. Never changed, only replaced.
	Afterwards
	discard bool // Not worth keeping when it ends.
	// The film before it that was cut off, while it is not known whether that shows the same enable, and since when the robot
	// is enabled in this one.
	cutOff *Recording
	since  time.Time
}

// isPart says whether it goes on where another film ended, or may.
func (recording *Recording) isPart() bool { return recording.Follows != "" || recording.cutOff != nil }

// automatic recordings are those that nobody asked for, and that are deleted by themselves unless somebody marked them.
func (recording *Recording) automatic() bool {
	return (recording.Kind == KindMatch || recording.Kind == KindEnable) && !recording.Kept
}

// ended is when it ended, by this computer's clock.
func (recording *Recording) ended() time.Time {
	return recording.Started.Add(time.Duration(recording.Seconds * float64(time.Second)))
}

func (recording *Recording) clone() Recording {
	result := *recording
	if recording.Run != nil {
		run := *recording.Run
		run.Marks = slices.Clone(run.Marks)
		result.Run = &run
	}
	result.Alliances = append([]RecordedAlliance{}, recording.Alliances...)
	result.Robots = slices.Clone(recording.Robots)
	result.Marks = append([]Mark{}, recording.Marks...)
	slices.SortStableFunc(result.Marks, func(a, b Mark) int { return cmp.Compare(a.At, b.At) })
	result.Cameras = make([]*RecordedCamera, len(recording.Cameras))
	for i, camera := range recording.Cameras {
		copied := *camera
		if camera.Blur != nil { // It changes while a copy is made or told.
			blurred := *camera.Blur
			copied.Blur = &blurred
		}
		result.Cameras[i] = &copied
	}
	return result
}

type tapePiece struct {
	at   time.Time
	data []byte
}

// tape is the last seconds of one camera's video, as long as that video goes on without a gap.
type tape struct {
	name   string
	start  []byte
	pieces []tapePiece
	times  pictureTimes
	clock  lateness // Says when a picture was taken, also when it came late.
}

func (tape *tape) add(at time.Time, data []byte) {
	tape.pieces = append(tape.pieces, tapePiece{at, data})
	old := 0
	for old < len(tape.pieces) && at.Sub(tape.pieces[old].at) > keepTape {
		old++
	}
	// Cut in larger steps, as each cut copies what stays.
	if old > 100 || old > len(tape.pieces)/2 {
		tape.pieces = append([]tapePiece(nil), tape.pieces[old:]...)
	}
}

// writing is a video that is being recorded.
type writing struct {
	camera *RecordedCamera
	path   string
	ended  bool
	behind bool     // Ended because the disk was too slow; it goes on in a new file.
	file   *os.File // Only the disk queue touches this.
}

// session is a recording that is going on.
type session struct {
	*Recording
	files   map[string]*writing // By camera.
	folder  string
	stopAt  time.Time // Zero: when somebody says so.
	changed bool      // The marks or scores, since they were written to the disk.
	saved   time.Time // When one without a film was written to the disk the last time.
}

// Recorder saves the cameras' live video, as it comes, in a folder for each recording:
//
//	2026-12-26 18-30-05 Practice 3/field-pc.mp4
//	2026-12-26 18-30-05 Practice 3/recording.json    the match, its teams and scores, and moments in it
//	2026-12-26 18-30-05 Practice 3/robots.json       what the robots did, from the FMS's match logs
type Recorder struct {
	folder string
	// Repair keeps the recordings, the team's storage and DogLog in step; nil while DogLog is not connected.
	Repair    atomic.Pointer[repair.Service]
	keepBytes int64 // Older matches are deleted to stay under this; 0 keeps all.
	choices   Choices
	// askValue gets one more of the robot's values from the FMS; nil without one.
	askValue  func(ctx context.Context, robot, name string) (keptSeries, error)
	logFiles  logFiles     // Those that somebody opened; see openlog.go.
	opener    studioOpener // See studio_open.go.
	values    sync.Mutex   // Held while a file with the robot's values is changed.
	autos     autoStore    // Which autonomous ran in each; see autos.go.
	now       func() time.Time
	freeSpace func(folder string) (uint64, error)

	blur     blurring
	disk     *diskQueue
	timeline timeline // Going from one recording to the next, see timeline.go.
	largest  int64    // largestVideo, but for tests.

	mutex          sync.Mutex
	tapes          map[string]*tape
	sessions       []*session
	list           []*Recording // All of them, oldest first.
	usedBytes      int64
	keptBytes      int64 // Of that, what is not deleted by itself.
	freeBytes      uint64
	problem        string
	enablesProblem string
	enablesWaits   string
	enablesAsk     string // See choices.go.
	touches        touchCount
	missed         []MissedEnable
	valuesProblem  string
	unmeasured     map[*Recording]bool // Written to since checkDisk saw how large they are.
	finished       map[string]bool     // Since the program started.
	onFinished     []listener[Recording]
	onChanged      []listener[Recording]
	onDeleted      []listener[deletion]
	// clockAhead is how far the FMS's clock is ahead of this one, in seconds; nil until somebody has asked it.
	clockAhead  *float64
	clockWithin time.Duration // How far off that can be, and
	comparedAt  time.Time     // when it was found.
	delays      map[string]float64
	// OnTiming is called when a person corrected where a recording's films lie beside the robot's log.
	OnTiming  func(id string)
	finishing sync.WaitGroup
	library   library
	dogLog    *DogLog

	checking sync.Mutex // Held while checkDisk works; it guards what follows.
	sizes    map[*Recording]int64
	nextLook int // Where in the list the look again at what did not change goes on.

	share sharing // Clips to give to somebody; see share.go.
	// MayMake says whether films may be put together now, and if not, why; nil: this looks for itself.
	MayMake func() (may bool, why string)
	// FilmToShare gives the file that others may see of a film: a blurred one where that camera is blurred. While that is not
	// made yet it says so in waits, and the clip waits. nil: see filmsToShare.
	FilmToShare func(id string, film *RecordedCamera) (path, waits string, err error)
	// ShareToDogLog sends a clip there, when a person asked for that; nil: there is no such choice.
	ShareToDogLog func(id string) error

	previews previewWork // The films' small pictures; see preview.go.
}

// NewRecorder reads what is in the folder, and finishes recordings that were cut off when the program stopped.
func NewRecorder(folder string, keepBytes int64) (*Recorder, error) {
	recorder := &Recorder{
		folder: folder, keepBytes: keepBytes, now: time.Now, freeSpace: freeSpace, tapes: map[string]*tape{},
		disk: newDiskQueue(), largest: largestVideo, unmeasured: map[*Recording]bool{}, finished: map[string]bool{},
		sizes: map[*Recording]int64{},
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	recorder.opener.zero = recorder.studioZero
	recorder.loadChoices()
	recorder.loadBlur()
	paths, _ := filepath.Glob(filepath.Join(folder, "*", recordingFile))
	defer recorder.checkDisk()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	slices.Sort(paths) // By time, as the names begin with it.
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Printf("Could not read %s: %v", path, err)
			continue
		}
		recording := &Recording{}
		if err := json.Unmarshal(data, recording); err != nil || recording.Id != filepath.Base(filepath.Dir(path)) {
			log.Printf("Leaving out %s, which is not a recording this can read", path)
			continue
		}
		for _, camera := range recording.Cameras {
			camera.base = strings.TrimSuffix(filepath.Base(filepath.FromSlash(camera.File)), ".mp4")
		}
		recorder.list = append(recorder.list, recording)
		if recording.GoingOn {
			recorder.rescue(recording)
		}
	}
	return recorder, nil
}

// rescue finishes a recording that the program did not get to the end of.
func (recorder *Recorder) rescue(recording *Recording) {
	log.Printf("Finishing the recording %q, which was cut off", recording.Id)
	recording.CutOff = recording.Kind != KindClip
	if len(recording.Cameras) == 0 && recording.Seconds == 0 {
		// With no film to say how long it was, it went on until it was written down the last time; see tick.
		recording.Seconds = saveWithoutFilm.Seconds()
		if info, err := os.Stat(filepath.Join(recorder.folder, recording.Id, recordingFile)); err == nil {
			recording.Seconds = max(recording.Seconds, info.ModTime().Sub(recording.Started).Seconds())
		}
	}
	var files []*writing
	for _, camera := range recording.Cameras {
		if camera.File != "" {
			continue
		}
		camera.base = recordedName(recording, camera)
		files = append(files, &writing{camera: camera, path: filepath.Join(recorder.folder, recording.Id, camera.base)})
	}
	recorder.finishing.Add(1)
	go recorder.finish(recording, files)
}

// recordedName is the file name of one of a recording's videos, by its place among those of the same camera.
func recordedName(recording *Recording, wanted *RecordedCamera) string {
	count := 0
	for _, camera := range recording.Cameras {
		if camera.Name == wanted.Name {
			count++
		}
		if camera == wanted {
			break
		}
	}
	if count > 1 {
		return fmt.Sprintf("%s_%d", wanted.Name, count)
	}
	return wanted.Name
}

// follow records one camera's video for as long as it lasts. It is one more watcher of the live video: when the disk
// is slow it falls behind and begins again, and the live view does not notice.
func (recorder *Recorder) follow(name string, stream *videoStream) {
	for {
		pieces := stream.watch()
		start, ok := <-pieces
		if !ok {
			return
		}
		tape := &tape{name: name, start: start}
		tape.times.newest(start)
		recorder.mutex.Lock()
		recorder.tapes[name] = tape
		for _, session := range recorder.sessions {
			recorder.begin(session, tape, time.Time{})
		}
		recorder.mutex.Unlock()
		for data := range pieces {
			recorder.take(tape, data)
		}
		recorder.mutex.Lock()
		if recorder.tapes[name] == tape {
			delete(recorder.tapes, name)
			for _, session := range recorder.sessions {
				recorder.end(session, name)
			}
		}
		recorder.mutex.Unlock()
	}
}

func (recorder *Recorder) take(tape *tape, data []byte) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.tapes[tape.name] != tape {
		return // The camera began a new video before this one was known to be over.
	}
	now := recorder.now()
	if picture, ok := tape.times.newest(data); ok {
		tape.clock.came(now, picture)
	}
	tape.add(now, data)
	for _, session := range recorder.sessions {
		recorder.write(session, tape.name, now, data)
	}
}

// begin starts a file for one camera in a recording, with what is on its tape since a moment.
func (recorder *Recorder) begin(session *session, tape *tape, since time.Time) {
	recorder.end(session, tape.name)
	camera := &RecordedCamera{Name: tape.name, Problem: "Nothing was recorded"}
	session.Cameras = append(session.Cameras, camera)
	camera.base = recordedName(session.Recording, camera)
	writing := &writing{camera: camera, path: filepath.Join(session.folder, camera.base)}
	session.files[tape.name] = writing
	recorder.disk.add(func() {
		file, err := os.Create(writing.path + unfinished)
		if err != nil {
			recorder.broken(writing, err)
			return
		}
		writing.file = file
		recorder.append(writing, tape.start)
	})
	if !since.IsZero() {
		for _, piece := range tape.pieces {
			if !piece.at.Before(since) {
				recorder.write(session, tape.name, piece.at, piece.data)
			}
		}
	}
	session.changed = true
}

func (recorder *Recorder) write(session *session, name string, at time.Time, data []byte) {
	writing := session.files[name]
	if writing == nil || writing.ended {
		return
	}
	if !recorder.disk.addBytes(len(data), func() { recorder.append(writing, data) }) {
		log.Printf("%s: %s", name, diskTooSlow)
		recorder.end(session, name)
		writing.behind = true
		return
	}
	camera := writing.camera
	if camera.Bytes == 0 {
		camera.StartsAt = recorder.tapes[name].taken(at, data).Sub(session.Started).Seconds()
		recorder.lineUp(camera)
		camera.Problem = ""
		session.changed = true
	}
	camera.Bytes += int64(len(data))
	recorder.usedBytes += int64(len(data))
}

// append writes to a video's file. Only the disk queue calls it, without the mutex.
func (recorder *Recorder) append(writing *writing, data []byte) {
	if writing.file == nil {
		return
	}
	if _, err := writing.file.Write(data); err != nil {
		_ = writing.file.Close()
		writing.file = nil
		recorder.broken(writing, err)
	}
}

func (recorder *Recorder) broken(writing *writing, err error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	writing.ended = true
	writing.camera.Problem = plainDisk(err)
	recorder.fail("Could not record " + writing.camera.Name + ": " + plainDisk(err))
}

// taken is when the camera took the first picture of a piece that came at a moment. The marks in a recording are about
// that, and cameras whose videos come with different delays are in step with each other.
func (tape *tape) taken(came time.Time, data []byte) time.Time {
	start := fields{data: inside(data, "moof", "traf", "tfdt")}
	version := start.uint32() >> 24
	at := uint64(start.uint32())
	if version == 1 {
		at = at<<32 | uint64(start.uint32())
	}
	if start.short || tape.times.perSecond == 0 || tape.clock.zero.IsZero() {
		return came
	}
	picture := time.Duration(float64(at) / float64(tape.times.perSecond) * float64(time.Second))
	return tape.clock.zero.Add(picture - leastLate)
}

// end closes the file of a camera in a recording.
func (recorder *Recorder) end(session *session, name string) {
	writing := session.files[name]
	if writing == nil {
		return
	}
	writing.ended, writing.behind = true, false
	recorder.disk.add(func() {
		if writing.file != nil {
			_ = writing.file.Close()
			writing.file = nil
		}
	})
}

// plainDisk says in plain words what kept something from being written or deleted. What it does not know it leaves as it is.
func plainDisk(err error) string {
	const windowsDiskFull, windowsInUse = syscall.Errno(112), syscall.Errno(32)
	switch onWindows := runtime.GOOS == "windows"; {
	case errors.Is(err, syscall.ENOSPC), onWindows && errors.Is(err, windowsDiskFull):
		return "the disk is full. Make room on it."
	case onWindows && errors.Is(err, windowsInUse):
		return "another program has the file open. Close the video there."
	case errors.Is(err, fs.ErrPermission):
		return "this computer does not let the camera program write in the recordings' folder."
	}
	return err.Error()
}

func (recorder *Recorder) fail(problem string) {
	if recorder.problem != problem {
		log.Print(problem)
	}
	recorder.problem = problem
}

var notInFileName = regexp.MustCompile(`[^\p{L}\p{N} _-]+`)

// start begins a recording of something that began at a moment, now or a while ago. The caller holds the mutex.
func (recorder *Recorder) start(kind, name string, started time.Time) (*session, error) {
	if recorder.disk.stuck() {
		return nil, errors.New(diskStuck)
	}
	if recorder.freeBytes < leastFree {
		return nil, errors.New(recorder.problem)
	}
	now := recorder.now()
	name = strings.TrimSpace(name)
	if letters := []rune(name); len(letters) > 60 {
		name = strings.TrimSpace(string(letters[:60]))
	}
	if name == "" {
		name = "Recording"
	}
	safe := strings.TrimSpace(notInFileName.ReplaceAllString(name, "-"))
	id := started.Format("2006-01-02 15-04-05 ") + safe
	folder := filepath.Join(recorder.folder, id)
	err := os.Mkdir(folder, 0o755)
	for i := 2; errors.Is(err, os.ErrExist) && i < 100; i++ {
		// Another one of this name in the same second, or in the hour that a clock set back has twice.
		folder = filepath.Join(recorder.folder, fmt.Sprintf("%s %d", id, i))
		err = os.Mkdir(folder, 0o755)
	}
	id = filepath.Base(folder)
	if err != nil {
		if !errors.Is(err, os.ErrExist) {
			recorder.fail("Could not record: " + plainDisk(err))
		}
		return nil, err
	}
	session := &session{
		Recording: &Recording{Id: id, Kind: kind, Match: name, Started: started, GoingOn: true, ClockAhead: recorder.clockAhead,
			ClockWithinMs: recorder.clockWithinMs(),
			Alliances:     []RecordedAlliance{}, Cameras: []*RecordedCamera{}, Marks: []Mark{}},
		files: map[string]*writing{}, folder: folder, stopAt: now.Add(longestRecording),
	}
	recorder.problem = ""
	recorder.sessions = append(recorder.sessions, session)
	at := len(recorder.list)
	for at > 0 && started.Before(recorder.list[at-1].Started) && recorder.list[at-1].Kind != KindClip {
		at--
	}
	recorder.list = slices.Insert(recorder.list, at, session.Recording)
	return session, nil
}

// startNow begins a recording with all the cameras there are.
func (recorder *Recorder) startNow(kind, name string) (*session, error) {
	return recorder.startFrom(kind, name, recorder.now())
}

// startFrom begins one of something that began a while ago, as far as the cameras' last seconds go back.
func (recorder *Recorder) startFrom(kind, name string, started time.Time) (*session, error) {
	session, err := recorder.start(kind, name, started)
	if err != nil {
		return nil, err
	}
	// Its time counts from its first pictures, so that whoever plays it from 0 sees how it came to it.
	since := started.Add(-recordBefore)
	session.Started = since
	// So much at once must not look like a disk that is too slow.
	for left := recorder.now().Sub(since); left > 2*recordBefore && recorder.taped(since) > mostWaiting/2; left /= 2 {
		since = since.Add(left / 2)
	}
	for _, name := range recorder.cameraNames() {
		recorder.begin(session, recorder.tapes[name], since)
	}
	recorder.save(session.Recording)
	log.Printf("Recording %q with %d cameras", session.Match, len(session.Cameras))
	return session, nil
}

// taped is how many bytes the cameras have sent since a moment.
func (recorder *Recorder) taped(since time.Time) (bytes int) {
	for _, tape := range recorder.tapes {
		for _, piece := range slices.Backward(tape.pieces) {
			if piece.at.Before(since) {
				break
			}
			bytes += len(piece.data)
		}
	}
	return bytes
}

func (recorder *Recorder) cameraNames() []string {
	names := make([]string, 0, len(recorder.tapes))
	for name := range recorder.tapes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// stop ends a recording and finishes its files in the background. The caller holds the mutex.
func (recorder *Recorder) stop(stopped *session) {
	index := slices.Index(recorder.sessions, stopped)
	if index < 0 {
		return
	}
	recorder.sessions = slices.Delete(recorder.sessions, index, index+1)
	if stopped.Seconds == 0 {
		stopped.Seconds = recorder.now().Sub(stopped.Started).Seconds()
	}
	files := make([]*writing, 0, len(stopped.Cameras))
	for _, camera := range stopped.Cameras {
		recorder.end(stopped, camera.Name)
		files = append(files, &writing{camera: camera, path: filepath.Join(stopped.folder, camera.base)})
	}
	if stopped.discard {
		recorder.forget(stopped.Recording)
		recorder.disk.add(func() {
			if err := recorder.removeFiles(stopped.Recording); err != nil {
				log.Printf("Could not delete a recording that is not needed: %v", err)
			}
		})
		return
	}
	recorder.save(stopped.Recording)
	recorder.finishing.Add(1)
	go recorder.finish(stopped.Recording, files)
}

// finish turns the files of a recording into ordinary MP4s.
func (recorder *Recorder) finish(recording *Recording, files []*writing) {
	defer recorder.finishing.Done()
	recorder.disk.flush()
	length := 0.0
	for _, writing := range files {
		saved, err := finishVideo(writing.path+unfinished, writing.path+".mp4")
		recorder.mutex.Lock()
		camera := writing.camera
		if err == nil {
			camera.File = "/recordings/" + url.PathEscape(recording.Id) + "/" + camera.base + ".mp4"
			camera.Bytes, camera.Seconds, camera.Problem = saved.bytes, saved.seconds, ""
			camera.StartsAt += saved.skipped
			length = max(length, camera.StartsAt+camera.Seconds)
			recorder.wantBlur(camera)
		} else {
			// What there is stays on the disk, for somebody who can do more with it.
			log.Printf("%s, %s: %v", recording.Id, camera.Name, err)
			if camera.Problem == "" {
				camera.Problem = "The video could not be finished: " + err.Error()
			}
		}
		recorder.save(recording)
		recorder.mutex.Unlock()
		if err == nil {
			// Only now: until it is written down that the video is finished, it may have to be finished again.
			recorder.disk.flush()
			_ = os.Remove(writing.path + unfinished)
		}
	}
	recorder.mutex.Lock()
	if recording.Seconds == 0 {
		recording.Seconds = length
	}
	recording.GoingOn = false
	recorder.save(recording)
	recorder.lookForBlur()
	for _, next := range recorder.list {
		if next.cutOff == recording {
			recorder.join(next)
		}
	}
	recorder.mutex.Unlock()
	recorder.disk.flush()
	recorder.mutex.Lock()
	recorder.tellFinished(recording)
	recorder.mutex.Unlock()
	recorder.checkDisk()
	log.Printf("Saved the recording %q", recording.Id)
}

// save writes down what is known about a recording. The caller holds the mutex.
func (recorder *Recorder) save(recording *Recording) {
	data, err := json.MarshalIndent(recording, "", "  ")
	if err != nil {
		recorder.fail("Could not write about the recording: " + err.Error())
		return
	}
	recorder.unmeasured[recording] = true
	path := filepath.Join(recorder.folder, recording.Id, recordingFile)
	recorder.disk.add(func() {
		// Through to the disk: a film without this is lost to everybody after a power cut.
		if err := keepFile(path, data); err != nil && !errors.Is(err, os.ErrNotExist) {
			recorder.mutex.Lock()
			recorder.fail("Could not write about the recording: " + plainDisk(err))
			recorder.mutex.Unlock()
		}
	})
}

// checkDisk deletes the oldest matches when the folder holds more than it should, and notes how full the disk is. The
// caller does not hold the mutex, as the disk can take its time.
func (recorder *Recorder) checkDisk() {
	recorder.checking.Lock()
	defer recorder.checking.Unlock()
	recorder.mutex.Lock()
	known := slices.Clone(recorder.list)
	var look []*Recording
	for _, recording := range known {
		if _, measured := recorder.sizes[recording]; !measured || recording.GoingOn || recorder.unmeasured[recording] {
			look = append(look, recording)
		}
	}
	clear(recorder.unmeasured)
	recorder.mutex.Unlock()
	// Of the others only a few each time: there can be thousands, and the disk has films to write.
	for range min(lookAgain, len(known)) {
		recorder.nextLook = (recorder.nextLook + 1) % len(known)
		look = append(look, known[recorder.nextLook])
	}
	there, gone := map[string]bool{}, map[*Recording]bool{}
	folders, err := os.ReadDir(recorder.folder)
	for _, folder := range folders {
		there[folder.Name()] = true
	}
	for _, recording := range known {
		gone[recording] = err == nil && !there[recording.Id] // Somebody deleted it.
	}
	for _, recording := range look {
		size := int64(0)
		_ = filepath.WalkDir(filepath.Join(recorder.folder, recording.Id), func(_ string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				if info, err := entry.Info(); err == nil {
					size += info.Size()
				}
			}
			return nil
		})
		recorder.sizes[recording] = size
	}
	sizes := map[*Recording]int64{}
	for _, recording := range known {
		sizes[recording] = recorder.sizes[recording]
	}
	recorder.sizes = sizes // Without those that are not in the list any more.
	free, freeErr := recorder.freeSpace(recorder.folder)
	now := recorder.now()

	recorder.mutex.Lock()
	recorder.list = slices.DeleteFunc(recorder.list, func(recording *Recording) bool { return gone[recording] })
	recorder.usedBytes = 0
	for _, size := range sizes {
		recorder.usedBytes += size
	}
	if freeErr != nil {
		log.Printf("Could not tell how full the disk is: %v", freeErr)
		free = leastFree
	}
	recorder.freeBytes = free
	old := recorder.tooOld(now, sizes)
	recorder.list = slices.DeleteFunc(recorder.list, func(recording *Recording) bool {
		return slices.Contains(old, recording)
	})
	for _, recording := range old {
		recorder.usedBytes -= sizes[recording]
	}
	recorder.keptBytes = 0
	for _, recording := range recorder.list {
		if !recording.automatic() {
			recorder.keptBytes += sizes[recording]
		}
	}
	if free < leastFree {
		recorder.fail(diskFull)
	} else if recorder.problem == diskFull {
		recorder.problem = ""
	}
	recorder.mutex.Unlock()

	for _, recording := range old {
		blurAgain := recorder.withoutBlur(recording.Id)
		err := recorder.removeFiles(recording)
		blurAgain()
		if err != nil {
			recorder.mutex.Lock()
			recorder.fail("Could not delete an old recording: " + plainDisk(err))
			recorder.list = slices.Insert(recorder.list, 0, recording) // To be tried again.
			recorder.mutex.Unlock()
			continue
		}
		log.Printf("Deleted the recording %q to make room", recording.Id)
		recorder.mutex.Lock()
		recorder.tellDeleted(recording, false)
		recorder.mutex.Unlock()
	}
}

func (recorder *Recorder) forget(recording *Recording) {
	recorder.list = slices.DeleteFunc(recorder.list, func(other *Recording) bool { return other == recording })
}

// besideFilms are the names of the files that this program keeps in a recording's folder beside the films, and deletes
// with it. What somebody else put there stays.
var besideFilms = []string{robotLogFile, robotValuesFile, autoFileName}

// keepsBeside adds names to them, for a part of the program with files of its own: from an init function, with patterns as
// path.Match has them, such as "preview-*.jpg", or "notes/*.json" for files in one folder more.
func keepsBeside(patterns ...string) {
	for _, pattern := range patterns {
		if _, err := path.Match(pattern, ""); err != nil || strings.Count(pattern, "/") > 1 || pattern == "*" {
			panic("not a name of files beside a film: " + pattern)
		}
	}
	besideFilms = append(besideFilms, patterns...)
}

// removeFiles deletes the files a recording is made of, and its folder when nothing else is in there.
func (recorder *Recorder) removeFiles(recording *Recording) error {
	folder := filepath.Join(recorder.folder, recording.Id)
	// The list of files goes last: while it is there, a deletion that failed can be tried again.
	var paths []string
	for _, camera := range recording.Cameras {
		base := filepath.Join(folder, camera.base)
		paths = append(paths, base+".mp4", base+".mp4.new", base+unfinished,
			base+blurredEnd, base+blurredEnd+".new", base+blurredEnd+".making")
	}
	var folders []string
	for _, pattern := range besideFilms {
		found, _ := fs.Glob(os.DirFS(folder), pattern)
		for _, name := range found {
			paths = append(paths, filepath.Join(folder, filepath.FromSlash(name)))
			if inside, _, ok := strings.Cut(name, "/"); ok && !slices.Contains(folders, inside) {
				folders = append(folders, inside)
			}
		}
	}
	paths = append(paths, filepath.Join(folder, recordingFile))
	paths = append(previewFiles(folder, recording), paths...)
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, inside := range folders {
		_ = os.Remove(filepath.Join(folder, inside))
	}
	_ = os.Remove(folder)
	return nil
}

// Run ends recordings whose time has come and watches the disk, until stop is closed. Then it finishes what is going
// on.
func (recorder *Recorder) Run(stop <-chan struct{}) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	checked := recorder.now()
	for {
		select {
		case <-stop:
			recorder.Close()
			return
		case <-ticker.C:
			recorder.mutex.Lock()
			now := recorder.now()
			if now.Sub(checked) > checkDiskEvery {
				checked = now
				recorder.disk.add(recorder.checkDisk)
			}
			recorder.tick(now)
			recorder.mutex.Unlock()
		}
	}
}

func (recorder *Recorder) tick(now time.Time) {
	for _, session := range slices.Clone(recorder.sessions) {
		if !session.stopAt.IsZero() && now.After(session.stopAt) || recorder.freeBytes < leastFree {
			recorder.stop(session)
			continue
		}
		for name, writing := range session.files {
			if tape := recorder.tapes[name]; writing.behind && tape != nil && recorder.disk.empty() {
				recorder.begin(session, tape, time.Time{})
			} else if tape != nil && !writing.ended && writing.camera.Bytes > recorder.largest {
				// From a little earlier, as a video can only begin at a whole picture.
				recorder.begin(session, tape, now.Add(-1500*time.Millisecond))
			}
		}
		if session.changed || len(session.Cameras) == 0 && now.Sub(session.saved) > saveWithoutFilm {
			session.changed, session.saved = false, now
			recorder.save(session.Recording)
		}
	}
}

// Close ends every recording and waits until their files are finished.
func (recorder *Recorder) Close() {
	recorder.mutex.Lock()
	for _, session := range slices.Clone(recorder.sessions) {
		recorder.stop(session)
	}
	recorder.mutex.Unlock()
	recorder.finishing.Wait()
	// What was changed in a finished recording, as when the robots' data came, may still be on its way to the disk.
	recorder.disk.flush()
}

// StartByHand begins a recording that goes on until StopByHand.
func (recorder *Recorder) StartByHand(name string) (Recording, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.byHand() != nil {
		return Recording{}, errors.New("already recording")
	}
	if len(recorder.tapes) == 0 {
		return Recording{}, errors.New("no camera sends video now")
	}
	session, err := recorder.startNow(KindHand, name)
	if err != nil {
		return Recording{}, err
	}
	return session.clone(), nil
}

func (recorder *Recorder) byHand() *session {
	for _, session := range recorder.sessions {
		if session.Kind == KindHand {
			return session
		}
	}
	return nil
}

// StopByHand ends the recording that StartByHand began.
func (recorder *Recorder) StopByHand() error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	session := recorder.byHand()
	if session == nil {
		return errors.New("nothing is being recorded by hand")
	}
	recorder.stop(session)
	return nil
}

// Clip saves the last seconds of every camera.
func (recorder *Recorder) Clip(length time.Duration, name string) (Recording, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if length < time.Second || length > keepTape {
		return Recording{}, fmt.Errorf("a clip is 1 to %d seconds", int(keepTape.Seconds()))
	}
	if len(recorder.tapes) == 0 {
		return Recording{}, errors.New("no camera sends video now")
	}
	if name == "" {
		name = "Clip"
	}
	clip, err := recorder.start(KindClip, name, recorder.now())
	if err != nil {
		return Recording{}, err
	}
	clip.Started, clip.Seconds = clip.Started.Add(-length), length.Seconds()
	for _, name := range recorder.cameraNames() {
		// A second more, as a video can only begin at a whole picture.
		recorder.begin(clip, recorder.tapes[name], clip.Started.Add(-time.Second))
	}
	// What was marked in a match in that time belongs to the clip too.
	for _, other := range recorder.sessions {
		if other.Kind != KindMatch && other.Kind != KindEnable {
			continue
		}
		clip.Alliances = append(clip.Alliances, other.Alliances...)
		shift := other.Started.Sub(clip.Started).Seconds()
		for _, mark := range other.Marks {
			if mark.At += shift; mark.At >= 0 {
				clip.Marks = append(clip.Marks, mark)
			}
		}
	}
	recorder.stop(clip)
	return clip.clone(), nil
}

// Delete removes a finished recording.
func (recorder *Recorder) Delete(id string) error {
	defer recorder.withoutBlur(id)()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return os.ErrNotExist
	}
	if recording.GoingOn {
		return errors.New("this recording is still going on")
	}
	if recorder.disk.stuck() {
		return errors.New(diskStuck)
	}
	if err := recorder.removeFiles(recording); err != nil {
		return err
	}
	recorder.forget(recording)
	recorder.tellDeleted(recording, true)
	return nil
}

func (recorder *Recorder) find(id string) *Recording {
	for _, recording := range recorder.list {
		if recording.Id == id {
			return recording
		}
	}
	return nil
}

// RecordingList is all there is to know about the recordings.
type RecordingList struct {
	Recordings []Recording `json:"recordings"` // The newest first.
	Recording  bool        `json:"recording"`  // Something is being recorded now.
	ByHand     bool        `json:"by_hand"`    // Somebody started it.
	Problem    string      `json:"problem"`
	UsedBytes  int64       `json:"used_bytes"`
	KeepBytes  int64       `json:"keep_bytes"` // 0 when nothing is deleted by itself.
	FreeBytes  uint64      `json:"free_bytes"`
	KeptBytes  int64       `json:"kept_bytes"` // What is never deleted by itself.
	// RoomSeconds is how long can still be recorded, as things were recorded lately, before the disk is too full; nil when
	// nothing says how much that takes.
	RoomSeconds *float64 `json:"room_seconds"`
	Choices     Choices  `json:"choices"`
	// EnablesProblem is why robots that are enabled are not recorded, though they should be. EnablesWaits is why nothing
	// can begin now though nothing is broken, as when there is no robot.
	EnablesProblem string `json:"enables_problem"`
	EnablesWaits   string `json:"enables_waits"`
	// EnablesAsk is what the page has to tell once: "new_on", "old_off", "unreadable", or nothing. See choices.go.
	EnablesAsk string `json:"enables_ask"`
	Touches    int    `json:"touches"` // Enables of today that were too short for a film.
	// Missed are enables that are on no film, as far as anybody can tell afterwards, and why. The newest first.
	Missed        []MissedEnable `json:"missed"`
	Evenings      *Evenings      `json:"evenings"`
	Total         int            `json:"total"`          // Of the recordings, also of those left out of an answer.
	ValuesProblem string         `json:"values_problem"` // Why the robot's values do not come beside the films.
	// DogLog is what goes to DogLog Studio, on a computer whose program can do that.
	DogLog *DogLogSummary `json:"doglog,omitempty"`
}

// List tells about all recordings.
func (recorder *Recorder) List() RecordingList {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	result := RecordingList{
		Recordings: []Recording{}, Recording: len(recorder.sessions) > 0, ByHand: recorder.byHand() != nil,
		Problem: recorder.problem, UsedBytes: recorder.usedBytes, KeepBytes: recorder.keepBytes,
		FreeBytes: recorder.freeBytes, KeptBytes: recorder.keptBytes, RoomSeconds: recorder.room(),
		Choices: recorder.choices, EnablesProblem: recorder.enablesProblem, ValuesProblem: recorder.valuesProblem,
		EnablesWaits: recorder.enablesWaits, EnablesAsk: recorder.enablesAsk, Touches: recorder.touches.on(recorder.now()),
		Missed: append([]MissedEnable{}, recorder.missed...), Evenings: recorder.evenings(recorder.now()),
		Total: len(recorder.list),
	}
	if recorder.disk.stuck() {
		result.Problem = diskStuck
	} else if result.Problem == "" && result.FreeBytes < littleFree {
		result.Problem = fmt.Sprintf("The disk of the recordings is nearly full: %.1f GB free, and recording ends at 5 GB",
			float64(result.FreeBytes)/(1<<30))
	} else if result.Problem == "" && result.KeepBytes > 0 && result.KeptBytes >= result.KeepBytes {
		result.Problem = fmt.Sprintf("What is marked, clips and recordings by hand fill the %.0f GB for recordings, so only the "+
			"newest match stays. Delete some, or allow more", float64(result.KeepBytes)/(1<<30))
	}
	now := recorder.now()
	for _, recording := range recorder.list {
		copied := recording.clone()
		recorder.tellBlur(&copied)
		if copied.GoingOn && copied.Seconds == 0 {
			copied.Seconds = now.Sub(copied.Started).Seconds()
		}
		result.Recordings = append(result.Recordings, copied)
	}
	slices.Reverse(result.Recordings)
	recorder.dogLog.tell(&result)
	return result
}
