package camera

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"image/jpeg"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Everything records by itself, so nobody looks whether it does. The watch looks once a second and says it in one line, the
// recording light: what is being recorded, or what is wrong and what to do about it. It judges the recorder from the
// outside, by the files that grow on the disk and by what the robot says, so that a fault in there does not hide itself.
//
// It must cost next to nothing beside the films: the pictures it judges come once a second anyway, most are only compared
// with the one before, and the ones that are decoded are those that moved.go decodes already.

const (
	watchEvery = time.Second
	// A film's file grows several times a second. The disk may take a moment.
	filmGrows = 3 * time.Second
	// A camera that lives never makes the same picture twice, as each has some noise in it. A network camera may leave out
	// what did not change, for as long as it takes until its next whole picture.
	sameTooLong, sameTooLongNetwork = 4 * time.Second, 15 * time.Second
	// It has pictures and no video. A camera that just came on has the pictures first.
	missingFor = 3 * time.Second
	// After this program's start the cameras need a while until they are all there.
	startsWithin = time.Minute
	fmsGoneFor   = 10 * time.Second
	// The robot is enabled, and by then there should be a film.
	filmWithin = 4 * time.Second
	// What was saved is shown this long, and longer when something is missing.
	savedShown, brokenShown = 4 * time.Second, 12 * time.Second
	// A hole in a film that is worth a word. common.js has the same.
	filmHole = 3.0
	// A phone that was put away is not a camera that is missing.
	phoneMissed = 10 * time.Minute
	// The internet comes and goes. The films wait on this computer.
	doglogGoneFor = time.Hour
	// Then the watch itself is stuck, which only a disk that does not answer does to it.
	watchStuck = 6 * time.Second

	watchAgain   = 12 * time.Second // A little longer than compareEvery, whose look is used where there is one.
	lookInAFilm  = 4 * time.Second  // While something is recorded.
	lookWhenOdd  = time.Second
	darkFor      = 10 * time.Second
	blackFor     = time.Second
	blackBelow   = 30 // Of 255: as good as every part of the picture is under this.
	darkBelow    = 42 // Nine tenths of the picture are under this.
	plainWithin  = 8  // As good as all of the picture is within this.
	lightRed     = "rec"
	lightAmber   = "warn"
	problemWarns = "warn"
	problemTells = "info" // It does not harm the films.
)

// States of the recording light.
const (
	LightRecording = "recording"
	LightSaving    = "saving"
	LightReady     = "ready"
	LightWrong     = "wrong"
	LightOff       = "off"  // Nothing is recorded by itself, because somebody chose that.
	LightNone      = "none" // There are no cameras.
)

// WatchProblem is one thing that is wrong, for people.
type WatchProblem struct {
	Code   string `json:"code"`
	Camera string `json:"camera,omitempty"` // Its name, when it is about one.
	Label  string `json:"label,omitempty"`  // What people call that camera.
	Level  string `json:"level"`
	Short  string `json:"short"` // A few words: "Left is black".
	Text   string `json:"text"`  // One or two sentences.
	Do     string `json:"do"`    // What to do about it.
}

// SavedFilm says what became of the last recording.
type SavedFilm struct {
	Id    string    `json:"id"`
	Text  string    `json:"text"`
	Whole bool      `json:"whole"`
	At    time.Time `json:"at"`
}

// Light is the recording light.
type Light struct {
	State     string         `json:"state"`
	Recording bool           `json:"recording"` // A film grows on the disk now, whatever else is wrong.
	Level     string         `json:"level"`
	Text      string         `json:"text"`
	Title     string         `json:"title"`
	Cameras   int            `json:"cameras"`  // That are being recorded, or could be.
	Expected  int            `json:"expected"` // That should be there.
	Saved     *SavedFilm     `json:"saved"`
	Problems  []WatchProblem `json:"problems"`
}

// DoglogHealth is what the watch has to know of the way to DogLog.
type DoglogHealth struct {
	Connected bool // Somebody set it up.
	Waiting   int  // Recordings that are not there yet.
	Problem   string
}

// eye is what the watch knows of one camera's pictures.
type eye struct {
	picture   []byte
	came      time.Time
	same      time.Time // Since when each picture has been the same as the one before.
	bytes     float64   // Of a usual picture.
	looked    time.Time
	sees      string // "", black, plain or dark.
	seesSince time.Time
	missing   time.Time // Since when there have been no pictures; zero while there are.
	noVideo   time.Time
	wasLive   time.Time
}

// growth is a film's file, as it was at the looks before.
type growth struct {
	size int64
	at   time.Time // When it last grew, or when it was first looked at.
}

// watchedFilm is one recording from its start until it is saved.
type watchedFilm struct {
	labels   map[string]string // Of the cameras that should be in it.
	troubles map[string]string // What was wrong with a camera's pictures meanwhile, by its name.
}

// pictureTroubles are what is said afterwards of a film in which there was not much to see.
var pictureTroubles = map[string]string{"black": "showed nothing", "frozen": "was frozen", "dark": "was too dark"}

// Watch looks after the cameras and the recorder.
type Watch struct {
	// Doglog says how the way to DogLog is; nil where there is none. It is asked every second and must only read memory.
	Doglog func() DoglogHealth

	receiver *Receiver
	size     func(path string) (int64, error)
	started  time.Time

	mutex     sync.Mutex
	eyes      map[string]*eye
	light     Light
	at        time.Time
	robotSaid bool // It is enabled, in its own words.
	// The status of the FMS's answer about the robot, when it was not one about the robot.
	robotRefused int
	robotAt      time.Time // When it said so.

	// Only for the goroutine that looks.
	films     map[*writing]*growth
	going     map[*Recording]*watchedFilm
	saved     *SavedFilm
	enabled   time.Time // Since when the robot has been enabled without a film.
	fmsGone   time.Time
	doglogBad time.Time
}

func newWatch(receiver *Receiver) *Watch {
	return &Watch{receiver: receiver, size: fileSize, eyes: map[string]*eye{}, films: map[*writing]*growth{},
		going: map[*Recording]*watchedFilm{}, light: Light{State: LightNone, Problems: []WatchProblem{}}}
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// run looks until stop is closed.
func (watch *Watch) run(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watch.askRobot(ctx)
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			watch.look()
		}
	}
}

// Light is how it is now.
func (watch *Watch) Light() Light {
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	light := watch.light
	if !watch.at.IsZero() && watch.receiver.now().Sub(watch.at) > watchStuck {
		// What was so some seconds ago must not go on saying that it records.
		stuck := WatchProblem{Code: "disk", Level: problemWarns, Short: diskStuck, Text: diskStuck + ".",
			Do: "Look at the disk that the recordings are on. Restart this computer if it stays so."}
		light.State, light.Level, light.Recording, light.Cameras = LightWrong, lightAmber, false, 0
		light.Text, light.Title = "Not recording: the disk does not answer", stuck.Text+" "+stuck.Do
		light.Saved, light.Problems = nil, []WatchProblem{stuck}
	}
	return light
}

func (watch *Watch) serve(w http.ResponseWriter) { answerJson(w, http.StatusOK, watch.Light()) }

// askRobot asks the FMS whether the robot is enabled, while nothing is recorded and an enable would be. The recorder asks
// too, and this is how it is noticed when nothing comes of that.
func (watch *Watch) askRobot(ctx context.Context) {
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		recorder, fms := watch.receiver.Recorder, watch.receiver.Fms
		if recorder == nil || fms == nil || !recorder.recordsEnables() || recorder.Recording() {
			watch.robotSays(false)
			continue
		}
		var state robotState
		err := fms.request(ctx, http.MethodGet, "/api/v1/robot", nil, &state)
		watch.robotSays(err == nil && state.isEnabled())
		watch.mutex.Lock()
		watch.robotRefused = refusedWith(err)
		watch.mutex.Unlock()
	}
}

func (watch *Watch) robotSays(enabled bool) {
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	watch.robotSaid, watch.robotAt = enabled, watch.receiver.now()
}

func (recorder *Recorder) recordsEnables() bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.choices.Enables
}

// watchedCamera is what one look needs of a camera.
type watchedCamera struct {
	name, label    string
	state, problem string
	live, tooOld   bool
	video          bool
	phone, network bool
	warning        string
	picture        []byte
	seen           time.Time
}

func (watch *Watch) cameras() []watchedCamera {
	receiver := watch.receiver
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	cameras := []watchedCamera{}
	for _, one := range receiver.sortedFeeds() {
		receiver.judge(one)
		if one.State == StateOff {
			continue
		}
		warning := one.Warning
		if one.LateMS < 400 {
			warning = "" // It is well again, and the warning only waits some seconds to be sure of that.
		}
		cameras = append(cameras, watchedCamera{name: one.Name, label: cmp.Or(one.Label, one.Name), state: one.State,
			problem: one.Problem, live: one.Live, tooOld: one.tooOld, video: one.Video, phone: one.Kind == KindPhone,
			network: one.Kind == KindNetwork,
			warning: warning, picture: one.picture, seen: one.LastSeen})
	}
	return cameras
}

// look is one round.
func (watch *Watch) look() {
	now := watch.receiver.now()
	if watch.started.IsZero() {
		watch.started = now
	}
	cameras := watch.cameras()
	expected, problems := []watchedCamera{}, []WatchProblem{}
	live := 0
	for _, camera := range cameras {
		wanted, problem := watch.camera(camera, now)
		if !wanted {
			continue
		}
		expected = append(expected, camera)
		if camera.live && camera.video {
			live++
		}
		if problem != nil {
			problems = append(problems, *problem)
		}
	}
	watch.forgetOthers(cameras)
	if len(expected) > 1 && live == 0 && len(problems) == len(expected) &&
		!slices.ContainsFunc(problems, func(one WatchProblem) bool { return one.Code != "gone" }) {
		problems = []WatchProblem{{Code: "no_cameras", Level: problemWarns, Short: "No camera sends pictures",
			Text: "No camera sends pictures.", Do: "Look at the cameras' power and network, and at the cameras page."}}
	}
	light := Light{Cameras: live, Expected: len(expected)}
	starting, saving := false, false
	if recorder := watch.receiver.Recorder; recorder != nil {
		var films []WatchProblem
		light.Cameras, films, starting, saving = watch.recorder(recorder, expected, problems, live, now)
		light.Recording = light.Cameras > 0
		if !light.Recording {
			light.Cameras = live
		}
		problems = append(films, problems...)
	}
	problems = append(problems, watch.others(light.Recording, now)...)
	light.Problems = append([]WatchProblem{}, problems...) // Never null for a page.
	watch.word(&light, starting, saving, now)
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	watch.light, watch.at = light, watch.receiver.now()
}

func (watch *Watch) forgetOthers(cameras []watchedCamera) {
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	for name := range watch.eyes {
		if !slices.ContainsFunc(cameras, func(camera watchedCamera) bool { return camera.name == name }) {
			delete(watch.eyes, name)
		}
	}
}

// eyeOf gives what is known of a camera. The caller holds the mutex.
func (watch *Watch) eyeOf(name string) *eye {
	if watch.eyes[name] == nil {
		watch.eyes[name] = &eye{}
	}
	return watch.eyes[name]
}

// camera judges one camera, and says whether it should be there.
func (watch *Watch) camera(camera watchedCamera, now time.Time) (wanted bool, problem *WatchProblem) {
	watch.takePicture(camera, now)
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	one := watch.eyeOf(camera.name)
	say := func(code, short, text, do string) (bool, *WatchProblem) {
		return true, &WatchProblem{Code: code, Camera: camera.name, Label: camera.label, Level: problemWarns,
			Short: camera.label + " " + short, Text: text, Do: do}
	}
	if !camera.live {
		if camera.phone && now.Sub(one.wasLive) > phoneMissed {
			return false, nil
		}
		if one.missing.IsZero() {
			one.missing = now
		}
		one.noVideo, one.sees = time.Time{}, ""
		// One that was there and went is told soon; after the start they all need a moment.
		patience := time.Duration(0)
		if one.wasLive.IsZero() {
			patience = startsWithin
		}
		if now.Sub(one.missing) < patience {
			return true, nil
		}
		return say("gone", "sends no pictures", cmp.Or(camera.problem, "Nothing comes from this camera."),
			"If it is not used any more, turn it off or remove it on the cameras page.")
	}
	one.missing, one.wasLive = time.Time{}, now
	if camera.video {
		one.noVideo = time.Time{}
	} else if one.noVideo.IsZero() {
		one.noVideo = now
	}
	tooLong := sameTooLong
	if camera.network {
		tooLong = sameTooLongNetwork
	}
	switch {
	case one.sees == "black" && now.Sub(one.seesSince) >= blackFor:
		return say("black", "is black", "Its picture is black.",
			"Look for something over the lens, and at the light in the room.")
	case one.sees == "plain" && now.Sub(one.seesSince) >= blackFor:
		return say("black", "shows nothing", "Its picture has one colour and nothing in it.",
			"Look for something in front of the lens. If there is nothing, pull the camera's plug and put it back.")
	case !one.same.IsZero() && one.came.Sub(one.same) >= tooLong:
		return say("frozen", "is frozen", "It has sent the same picture again and again since "+one.same.Format("15:04:05")+".",
			"Pull the camera's plug and put it back.")
	case camera.tooOld:
		return say("late", "is far behind", "What it sends is some seconds old.",
			"Close other programs on its computer, and look at its network cable or Wi-Fi.")
	case !one.noVideo.IsZero() && now.Sub(one.noVideo) >= missingFor:
		return say("no_video", "sends no video", "It sends single pictures and no video, so it cannot be recorded.",
			"Turn it off and on again on the cameras page.")
	case one.sees == "dark" && now.Sub(one.seesSince) >= darkFor:
		return say("dark", "is far too dark", "There is hardly anything to see in its picture.",
			"Turn on the light. If the exposure was locked on its setup page, let it choose by itself again.")
	case camera.warning != "":
		return say("late", "is late", camera.warning, "Close other programs on its computer, and look at its network.")
	}
	return true, nil
}

// takePicture looks at a camera's newest single picture. Whether it is the same as the one before is seen from its bytes.
// It is decoded more often than moved.go does it only during a recording, and when it became much smaller, as a black one
// mostly is.
func (watch *Watch) takePicture(camera watchedCamera, now time.Time) {
	watch.mutex.Lock()
	one := watch.eyeOf(camera.name)
	if !camera.live || camera.picture == nil {
		one.picture, one.same = nil, time.Time{}
		watch.mutex.Unlock()
		return
	}
	if camera.seen.Equal(one.came) {
		watch.mutex.Unlock()
		return
	}
	if one.picture != nil && bytes.Equal(one.picture, camera.picture) {
		if one.same.IsZero() {
			one.same = one.came
		}
	} else {
		one.same = time.Time{}
	}
	one.picture, one.came = camera.picture, camera.seen
	size := float64(len(camera.picture))
	small := size*2 < one.bytes
	if !small {
		if one.bytes == 0 {
			one.bytes = size
		}
		one.bytes += (size - one.bytes) / 30
	}
	since := now.Sub(one.looked)
	due := one.looked.IsZero() || since >= watchAgain || watch.light.Recording && since >= lookInAFilm ||
		(small || one.sees != "") && since >= lookWhenOdd
	watch.mutex.Unlock()
	if !due {
		return
	}
	if decoded, err := jpeg.Decode(bytes.NewReader(camera.picture)); err == nil {
		watch.lookedAt(camera.name, newScene(decoded))
	}
}

// lookedAt takes a small copy of what a camera sees now.
func (watch *Watch) lookedAt(name string, small scene) {
	sees := small.nothing()
	now := watch.receiver.now()
	watch.mutex.Lock()
	defer watch.mutex.Unlock()
	one := watch.eyeOf(name)
	if one.looked = now; one.sees != sees {
		one.sees, one.seesSince = sees, now
	}
}

// nothing says why there is nothing to see in a picture: black, plain or dark. "" when there is.
func (small scene) nothing() string {
	if len(small.pixels) == 0 {
		return ""
	}
	counts := [256]int{}
	for _, value := range small.pixels {
		counts[min(255, max(0, int(value)))]++
	}
	// The value that this part of the picture is not above.
	part := func(share float64) int {
		left := int(math.Ceil(share * float64(len(small.pixels))))
		for value, count := range counts {
			if left -= count; left <= 0 {
				return value
			}
		}
		return 255
	}
	switch lowest, highest := part(0.01), part(0.99); {
	case highest < blackBelow:
		return "black"
	case highest-lowest < plainWithin:
		return "plain"
	case part(0.9) < darkBelow:
		return "dark"
	}
	return ""
}

// openFilm is a file that a recording is writing.
type openFilm struct {
	writing *writing
	name    string
	path    string
	behind  bool
}

// recorder looks whether what should be recorded is, and what became of what was.
func (watch *Watch) recorder(recorder *Recorder, expected []watchedCamera, cameraProblems []WatchProblem, live int,
	now time.Time) (growing int, problems []WatchProblem, starting, saving bool) {
	recorder.mutex.Lock()
	open, running := []openFilm{}, map[*Recording]bool{}
	since := now // When the oldest of what is being recorded began.
	for _, session := range recorder.sessions {
		if session.Kind == KindClip {
			continue
		}
		running[session.Recording] = true
		if session.Started.Before(since) {
			since = session.Started
		}
		for name, writing := range session.files {
			if !writing.ended || writing.behind {
				open = append(open, openFilm{writing, name, filepath.Join(session.folder, writing.camera.base) + unfinished,
					writing.behind})
			}
		}
	}
	free, room, trouble := recorder.freeBytes, recorder.room(), recorder.problem
	enables := recorder.choices.Enables
	finished := watch.finished(recorder, running, now)
	recorder.mutex.Unlock()

	say := func(code, short, text, do string) {
		problems = append(problems, WatchProblem{Code: code, Level: problemWarns, Short: short, Text: text, Do: do})
	}
	stuck := recorder.disk.stuck()
	grows := map[string]bool{}
	films := map[*writing]*growth{}
	for _, film := range open {
		before := watch.films[film.writing]
		if before == nil {
			before = &growth{at: now}
		}
		films[film.writing] = before
		if stuck || film.behind {
			continue
		}
		if size, err := watch.size(film.path); err == nil && size > before.size {
			before.size, before.at = size, now
		}
		if before.size > 0 && now.Sub(before.at) < filmGrows {
			grows[film.name] = true
		}
	}
	watch.films = films

	switch {
	case stuck:
		say("disk", "The disk does not answer", diskStuck+".",
			"Look at the disk that the recordings are on. Restart this computer if it stays so.")
	case free < leastFree:
		say("disk", "The disk is full", diskFull+".", "Make room on the disk, or delete recordings on the cameras page.")
	case trouble != "" && trouble != diskFull:
		say("disk", "The disk has a problem", trouble, "Look at the disk that the recordings are on.")
	case free < littleFree:
		text := fmt.Sprintf("The disk of the recordings has %.1f GB free, and recording ends at 5 GB.", float64(free)/(1<<30))
		if room != nil {
			text += fmt.Sprintf(" That is about %d minutes of film.", int(*room/60))
		}
		say("disk", "The disk is nearly full", text, "Make room on the disk, or delete recordings on the cameras page.")
	}

	for recording := range running {
		film := watch.going[recording]
		if film == nil {
			film = &watchedFilm{labels: map[string]string{}, troubles: map[string]string{}}
			watch.going[recording] = film
		}
		for _, camera := range expected {
			film.labels[camera.name] = camera.label
		}
		for _, problem := range cameraProblems {
			if words := pictureTroubles[problem.Code]; words != "" {
				film.troubles[problem.Camera] = words
			}
		}
	}
	if finished != nil {
		watch.saved = finished
	}
	growing = len(grows)
	if len(running) > 0 {
		if starting = growing == 0 && now.Sub(since) < filmGrows; !starting && !stuck && free >= leastFree {
			if growing == 0 && live > 0 {
				say("no_film", "Nothing is written", "A recording is on, but no film grows on the disk.",
					"Press Record on the cameras page to try again. If that does not help, restart the camera program.")
			} else if growing > 0 {
				problems = append(problems, watch.stillFilms(open, grows, expected, now)...)
			}
		}
	}
	watch.withoutFilm(enables && len(running) == 0 && live > 0, now, say)
	for recording := range watch.going {
		saving = saving || !running[recording]
	}
	return growing, problems, starting, saving
}

// stillFilms are those that do not grow while others do.
func (watch *Watch) stillFilms(open []openFilm, grows map[string]bool, expected []watchedCamera,
	now time.Time) []WatchProblem {
	problems := []WatchProblem{}
	for _, camera := range expected {
		if !camera.live || !camera.video || grows[camera.name] {
			continue
		}
		do := "Its film goes on in a new file by itself. If this stays, press Record on the cameras page again."
		text := "Its film does not grow, though its video comes."
		at := slices.IndexFunc(open, func(film openFilm) bool { return film.name == camera.name })
		if at >= 0 && open[at].behind {
			text, do = diskTooSlow+".", "Close what else uses the disk of the recordings."
		} else if at >= 0 && now.Sub(watch.films[open[at].writing].at) < filmGrows {
			continue // It has only begun.
		}
		problems = append(problems, WatchProblem{Code: "film_stuck", Camera: camera.name, Label: camera.label,
			Level: problemWarns, Short: camera.label + " is not recorded", Text: text, Do: do})
	}
	return problems
}

// withoutFilm notices that the robot has been enabled for a while and nothing records.
func (watch *Watch) withoutFilm(wanted bool, now time.Time, say func(code, short, text, do string)) {
	watch.mutex.Lock()
	enabled := watch.robotSaid && now.Sub(watch.robotAt) < 3*time.Second
	watch.mutex.Unlock()
	if !wanted || !enabled {
		watch.enabled = time.Time{}
		return
	}
	if watch.enabled.IsZero() {
		watch.enabled = now
	}
	if now.Sub(watch.enabled) >= filmWithin {
		say("no_film", "The robot is enabled", "The robot is enabled, and nothing is recorded.",
			"Press Record on the cameras page.")
	}
}

// finished says what became of recordings that ended since the last look. The caller holds the recorder's mutex.
func (watch *Watch) finished(recorder *Recorder, running map[*Recording]bool, now time.Time) *SavedFilm {
	var saved *SavedFilm
	for recording, film := range watch.going {
		switch {
		case running[recording]:
		case !slices.Contains(recorder.list, recording):
			delete(watch.going, recording)
			if recording.Kind == KindEnable && saved == nil {
				saved = &SavedFilm{Id: recording.Id, Whole: true, At: now, Text: "Not kept: enabled only for a moment"}
			}
		case !recording.GoingOn:
			delete(watch.going, recording)
			saved = savedFilm(recording, film, now)
		}
	}
	return saved
}

func savedFilm(recording *Recording, film *watchedFilm, now time.Time) *SavedFilm {
	missing := []string{}
	whole := 0
	for _, name := range slices.Sorted(maps.Keys(film.labels)) {
		label := film.labels[name]
		none, hole := filmHoles(recording, name)
		switch {
		case none:
			missing = append(missing, label+" has no film")
			continue
		case hole >= filmHole:
			missing = append(missing, fmt.Sprintf("%s misses %s", label, lengthOf(hole)))
		case film.troubles[name] != "":
			missing = append(missing, label+" "+film.troubles[name])
		}
		whole++
	}
	saved := &SavedFilm{Id: recording.Id, At: now, Whole: len(missing) == 0 && whole > 0}
	switch {
	case whole == 0:
		saved.Text = "Nothing was saved: no camera has a film"
		return saved
	case whole < len(film.labels):
		saved.Text = fmt.Sprintf("Saved: %s, %d of %d cameras", lengthOf(recording.Seconds), whole, len(film.labels))
	default:
		saved.Text = fmt.Sprintf("Saved: %s, %s", lengthOf(recording.Seconds), cameraCount(whole))
	}
	if len(missing) > 0 {
		saved.Text += ". " + shortList(missing)
	}
	return saved
}

// filmHoles says whether a camera has no film in a recording, or else how many seconds are missing in holes that are worth
// a word. A film can only begin at a whole picture and ends a little after the last one, so short ones are nothing.
func filmHoles(recording *Recording, name string) (none bool, missing float64) {
	films := []*RecordedCamera{}
	for _, camera := range recording.Cameras {
		if camera.Name == name && camera.File != "" {
			films = append(films, camera)
		}
	}
	if len(films) == 0 {
		return true, 0
	}
	slices.SortFunc(films, func(a, b *RecordedCamera) int { return cmp.Compare(a.StartsAt, b.StartsAt) })
	until := 0.0
	for _, film := range films {
		if hole := film.StartsAt - until; hole > filmHole {
			missing += hole
		}
		until = max(until, film.StartsAt+film.Seconds)
	}
	if hole := recording.Seconds - until; hole > filmHole {
		missing += hole
	}
	return false, missing
}

func lengthOf(seconds float64) string {
	whole := int(math.Round(seconds))
	if whole < 60 {
		return fmt.Sprintf("%d s", whole)
	}
	return fmt.Sprintf("%d min %d s", whole/60, whole%60)
}

func cameraCount(count int) string {
	if count == 1 {
		return "1 camera"
	}
	return fmt.Sprintf("%d cameras", count)
}

// shortList is the first two of them.
func shortList(list []string) string {
	if len(list) > 2 {
		return fmt.Sprintf("%s, %s and %d more", list[0], list[1], len(list)-2)
	}
	return strings.Join(list, ", ")
}

// others are the programs that the recordings hang on: the FMS starts them, and DogLog gets them.
func (watch *Watch) others(recording bool, now time.Time) []WatchProblem {
	problems := []WatchProblem{}
	recorder, fms := watch.receiver.Recorder, watch.receiver.Fms
	if recorder != nil && fms != nil && !recording {
		recorder.mutex.Lock()
		enables, trouble := recorder.choices.Enables, recorder.enablesProblem
		recorder.mutex.Unlock()
		watch.mutex.Lock()
		what, status := "Enables are not recorded", watch.robotRefused
		watch.mutex.Unlock()
		fms.mutex.Lock()
		if fms.match == nil {
			what, status, trouble = "Nothing starts by itself", fms.refused, fms.problem
		}
		fms.mutex.Unlock()
		if trouble == "" || !enables && !fms.records {
			watch.fmsGone = time.Time{}
		} else if watch.fmsGone.IsZero() {
			watch.fmsGone = now
		} else if now.Sub(watch.fmsGone) >= fmsGoneFor {
			why, do := fmsTrouble(status, fms.token != "")
			problems = append(problems, WatchProblem{Code: "fms", Level: problemWarns, Short: what + ", " + why,
				Text: strings.TrimSuffix(trouble, ".") + ". The FMS is what starts the recordings.",
				Do:   do + " Until then, press Record on the cameras page."})
		}
	}
	if watch.Doglog != nil {
		health := watch.Doglog()
		if !health.Connected || health.Waiting == 0 || health.Problem == "" {
			watch.doglogBad = time.Time{}
		} else if watch.doglogBad.IsZero() {
			watch.doglogBad = now
		} else if now.Sub(watch.doglogBad) >= doglogGoneFor {
			problems = append(problems, WatchProblem{Code: "doglog", Level: problemTells,
				Short: "DogLog has not been reached for an hour",
				Text: fmt.Sprintf("DogLog has not been reached for an hour, and %d recordings wait. They are safe on this computer. %s",
					health.Waiting, health.Problem),
				Do: "Look at the internet of this computer, and at the page DogLog of the cameras."})
		}
	}
	return problems
}

// fmsTrouble says why the FMS starts no recordings, for the line, and what helps. An FMS that answers and lets this program
// not in is another matter than one that is closed: that happens when the field gets its first account.
func fmsTrouble(status int, hasToken bool) (why, do string) {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		why = "the FMS wants a token"
		if hasToken {
			why = "the FMS token is wrong or has the wrong role"
		}
		return why, "In the FMS, under Setup, Accounts, make an API token of the Team role, and start the camera program " +
			"on this computer again with -fms-token and that token."
	case status == http.StatusNotFound:
		return "the FMS is too old", "Update Galaxia FMS on the field's computer."
	case status != 0:
		return "the FMS answers with an error", "Start Galaxia FMS on the field's computer again."
	}
	return "the FMS does not answer", "Open Galaxia FMS on the field's computer."
}

// word makes the light's state and its line from what was found.
func (watch *Watch) word(light *Light, starting, saving bool, now time.Time) {
	wrong := []WatchProblem{}
	titles, shorts := []string{}, []string{}
	for _, problem := range light.Problems {
		if problem.Level == problemWarns {
			// One thing about each camera is enough for the line.
			if problem.Camera == "" || !slices.ContainsFunc(wrong, func(one WatchProblem) bool {
				return one.Camera == problem.Camera
			}) {
				shorts = append(shorts, problem.Short)
			}
			wrong = append(wrong, problem)
		}
		titles = append(titles, strings.TrimSpace(cmp.Or(problem.Label, "")+": "+problem.Text+" "+problem.Do))
	}
	for i, title := range titles {
		titles[i] = strings.TrimPrefix(title, ": ")
	}
	light.Title = strings.Join(titles, "\n")

	records := "Recording, " + cameraCount(light.Cameras)
	if light.Cameras < light.Expected {
		records = fmt.Sprintf("Recording, %d of %d cameras", light.Cameras, light.Expected)
	}
	switch off := watch.off(); {
	case len(wrong) > 0:
		light.State, light.Level, light.Text = LightWrong, lightAmber, shortList(shorts)
		if light.Recording {
			light.Text = records + ". " + light.Text
		} else if slices.ContainsFunc(wrong, func(one WatchProblem) bool {
			return one.Code == "no_film" || one.Code == "disk" && one.Short != "The disk is nearly full"
		}) {
			light.Text = "Not recording. " + light.Text
		}
	case light.Recording:
		light.State, light.Level, light.Text = LightRecording, lightRed, records
	case starting:
		light.State, light.Text = LightReady, "Starting to record"
	case saving:
		light.State, light.Text = LightSaving, "Saving"
	case light.Expected == 0:
		light.State, light.Text = LightNone, "No cameras"
	case light.Cameras == 0:
		light.State, light.Text = LightReady, "Waiting for the cameras"
	case off != "":
		light.State, light.Text = LightOff, off
	default:
		light.State, light.Text = LightReady, "Ready, "+cameraCount(light.Cameras)
	}

	if watch.saved == nil {
		return
	}
	shown := savedShown
	if !watch.saved.Whole {
		shown = brokenShown
	}
	if now.Sub(watch.saved.At) >= shown {
		watch.saved = nil
		return
	}
	light.Saved = watch.saved
	// A new film is more than what became of the last one, and so is what keeps the next one from being made at all.
	urgent := slices.ContainsFunc(wrong, func(one WatchProblem) bool {
		return one.Code == "disk" || one.Code == "no_film" || one.Code == "no_cameras"
	})
	if !light.Recording && !urgent {
		if light.Text, light.Level = watch.saved.Text, ""; !watch.saved.Whole {
			light.Level = lightAmber
		}
	}
}

// off says what does not start by itself because somebody chose that. "" when all of it does.
func (watch *Watch) off() string {
	recorder, fms := watch.receiver.Recorder, watch.receiver.Fms
	switch {
	case recorder == nil:
		return "Recording is off"
	case fms == nil:
		return "Records only by hand"
	case recorder.recordsEnables():
		return ""
	case fms.records:
		return "Ready for matches, enables are not recorded"
	}
	return "Records only by hand"
}
