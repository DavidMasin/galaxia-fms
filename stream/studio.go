package stream

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
	"github.com/DavidMasin/galaxia-fms/obs"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The ways cameras fill the picture.
const (
	LayoutFull   = "full"
	LayoutInsets = "insets"
	LayoutAll    = "all"
	LayoutTitle  = "title"
	LayoutReplay = "replay"
)

const (
	actTimeout   = 30 * time.Second // Making every scene takes some seconds.
	askTimeout   = 3 * time.Second
	collectEvery = 5
)

// Studio is the whole programme: the cameras, OBS, the match, the robot, and what is on air.
type Studio struct {
	path     string
	now      func() time.Time
	director *obs.Director
	fms      *fmsLink
	robot    *robot
	events   chan obs.Event

	acting    sync.Mutex // Held while something is being changed in OBS, so that two changes never mix.
	uploading sync.Mutex // Held while the internet connection is being tested.

	lock          sync.Mutex
	config        Config
	receiver      *receiver
	cameras       []camera
	cameraProblem string
	motions       map[string]*motion
	pictures      map[string][]byte
	match         *matchState
	obsProblem    string    // Why this program cannot reach OBS, when it knows better than the Director.
	practice      bool      // A match of the practice timer has started.
	obsThere      bool      // OBS is installed, or on another computer.
	obsOpen       time.Time // Since when it has been seen running on this computer without being connected, or zero.
	wasConnected  bool
	wasStreaming  bool
	cutOff        bool // OBS went away in the middle of a stream.
	ready         bool // OBS has this program's own scene collection open.
	built         string
	arranged      string
	large         string // The large camera of the insets.
	lastScene     string
	sceneSince    time.Time
	sound         []soundInput
	service       serviceState
	health        health
	chapters      streamChapters // Of the stream that runs, or of the last one.
	test          selfTest
	replayFile    string    // The last one that OBS saved.
	removedFile   string    // The recording of the last test, which is gone.
	ownFiles      []ownFile // What OBS made for this program, the oldest first.
	recorded      obs.Status
	diskFree      uint64
	diskKnown     bool
	overlays      atomic.Int32 // The overlay pages that OBS has open.
	activity      activityLog
	follow        *receiver
	steers        bool               // The follow program can drive a robot now.
	nearness      map[string]float64 // How near each camera is to the robot, while that is known.
	films         string             // The folder for films; empty for the usual one.
	lastFilm      string
	filmProblem   string
	uploadRates   []float64 // Of the last test of the internet connection.
	testingUpload bool
	noBlur        bool   // The camera program cannot cover parts of a picture.
	together      string // Why this computer cannot stream and record at once, by the last test; empty when it can.
	replaying     bool
	replayReady   bool
	titleUntil    time.Time
	previewAt     time.Time
	preview       []byte
}

// serviceState is where OBS streams to. The key itself is never kept or shown.
type serviceState struct {
	Name   string `json:"name"`
	KeySet bool   `json:"key_set"`
}

// health is how the stream is doing.
type health struct {
	Seconds      int     `json:"seconds"`
	Kbps         int     `json:"kbps"`
	DroppedPct   float64 `json:"dropped_percent"` // Pictures the internet connection did not take, of the last seconds.
	SlowPct      float64 `json:"slow_percent"`    // Pictures this computer was too slow for, of the last seconds.
	CpuPct       float64 `json:"cpu_percent"`     // Of OBS.
	Reconnecting bool    `json:"reconnecting"`
	// Congestion is how full OBS's buffer for the internet is, 0 to 1, before any picture is lost. load/ goes by it.
	Congestion float64 `json:"congestion"`
	WantedKbps int     `json:"wanted_kbps"`
	// Pictures that this stream lost so far, in all, by the same two reasons. The second counts since OBS was opened.
	DroppedTotal int    `json:"dropped_total"`
	SlowTotal    int    `json:"slow_total"`
	Verdict      string `json:"verdict"` // good, poor or bad; empty while not streaming.
	Advice       string `json:"advice,omitempty"`

	bytes, skipped, total float64
	stats                 obsStats
	at                    time.Time
}

// NewStudio makes the programme with the settings in the file at path.
func NewStudio(path string) (*Studio, error) {
	config, err := LoadConfig(path)
	studio := &Studio{path: path, now: time.Now, config: config, robot: newRobot(), events: make(chan obs.Event, 64),
		motions: map[string]*motion{}, chapters: readChapters(path),
		test: selfTest{Results: []check{}}, activity: activityLog{}, follow: newReceiver(followAddress),
		pictures: map[string][]byte{}, cameras: []camera{}, sound: []soundInput{}}
	studio.readOwnFiles()
	studio.receiver = newReceiver(config.Cameras.Address)
	studio.fms = newFmsLink(studio.matchEvent)
	studio.director = obs.NewDirector(studio.fms.bus)
	studio.director.OnEvent(func(event obs.Event) {
		select {
		case studio.events <- event:
		default:
		}
	})
	studio.applyConfig()
	return studio, err
}

// Run follows everything until ctx ends.
func (studio *Studio) Run(ctx context.Context) {
	studio.director.Start()
	defer studio.director.Stop()
	var running sync.WaitGroup
	running.Go(func() { studio.robot.run(ctx) })
	running.Go(func() { studio.fms.run(ctx) })
	running.Go(func() { every(ctx, time.Second, func() { studio.watchCameras(ctx) }) })
	running.Go(func() { every(ctx, 500*time.Millisecond, func() { studio.watchMatch(ctx) }) })
	running.Go(func() { every(ctx, 5*time.Second, func() { studio.watchFilms(ctx) }) })
	running.Go(func() { every(ctx, time.Second, func() { studio.watchFollow(ctx) }) })
	running.Go(func() { every(ctx, time.Minute, func() { studio.tidy(ctx) }) })
	running.Go(func() {
		count := 0
		every(ctx, time.Second, func() {
			studio.watchObs(ctx, count%collectEvery == 0)
			count++
		})
	})
	running.Wait()
}

func every(ctx context.Context, period time.Duration, do func()) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		do()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Config gives the settings, without the password.
func (studio *Studio) Config() Config {
	studio.lock.Lock()
	defer studio.lock.Unlock()
	config := studio.config
	config.Obs.Password = ""
	return config
}

// SetConfig checks, applies and saves new settings. An empty password keeps the one there is.
func (studio *Studio) SetConfig(config Config) error {
	if err := config.check(); err != nil {
		return err
	}
	studio.lock.Lock()
	previous := studio.config
	if config.Obs.Password == "" && config.Obs.Address == previous.Obs.Address {
		config.Obs.Password = previous.Obs.Password
	}
	// These have commands of their own. The page that sends the settings may have been open since before the last one.
	config.Cameras.Off, config.Cameras.Seen = previous.Cameras.Off, previous.Cameras.Seen
	config.Cameras.FacesShown = previous.Cameras.FacesShown
	config.Auto.On, config.Title = previous.Auto.On, previous.Title
	if err := config.save(studio.path); err != nil {
		studio.lock.Unlock()
		return fmt.Errorf("could not save the settings: %w", err)
	}
	studio.config = config
	if config.Cameras.Address != previous.Cameras.Address {
		studio.receiver = newReceiver(config.Cameras.Address)
		studio.built = ""
	}
	ready := studio.ready
	studio.lock.Unlock()
	studio.applyConfig()
	if ready && config.Quality != previous.Quality {
		return studio.act(func(ctx context.Context) error {
			if err := studio.idle(); err != nil {
				return fmt.Errorf("the quality is saved, and comes into use at the next set-up: %w", err)
			}
			return setQuality(ctx, studio.director.Call, qualities[config.Quality])
		})
	}
	return nil
}

func (studio *Studio) applyConfig() {
	studio.lock.Lock()
	config := studio.config
	fms, relay := config.Fms.Address, ""
	if studio.match != nil && studio.match.Address != "" {
		if address, err := webAddress(studio.match.Address, "8080"); err == nil {
			if fms == "" {
				fms = address
			}
			if fms == address {
				relay = studio.receiver.address + "/fms/events"
			}
		}
	}
	// With somebody's own scenes open in OBS there is nothing of ours to record.
	records := config.Fms.RecordMatches && studio.ready && !(studio.match != nil && studio.match.DrivesObs)
	settings := obs.Settings{Enabled: true, Address: config.Obs.Address, Password: config.Obs.Password,
		RecordMatches: records, RecordAfterSec: 10}
	studio.obsProblem = ""
	studio.obsThere = !isLocal(config.Obs.Address) || obsProgram() != ""
	if config.Obs.Password == "" && isLocal(config.Obs.Address) {
		if folder, err := obsFolder(); err == nil {
			address, password, err := obsServer(folder)
			if err == nil {
				settings.Address, settings.Password = address, password
			} else if errors.Is(err, errServerOff) {
				studio.obsProblem = serverOff
			} else {
				studio.obsProblem = "OBS has not been used on this computer yet."
			}
		}
	}
	robot := config.Robot
	studio.lock.Unlock()
	studio.fms.setAddress(fms, relay)
	studio.robot.configure(robot)
	studio.director.Configure(settings)
}

func (studio *Studio) watchCameras(ctx context.Context) {
	studio.lock.Lock()
	receiver := studio.receiver
	studio.lock.Unlock()
	cameras, err := receiver.list(ctx)
	if err != nil {
		studio.lock.Lock()
		studio.cameraProblem = "The camera program does not run on this computer. Run start-receiver.bat in the galaxia-cameras folder."
		// The cameras stay listed, as the scenes for them stay too.
		for i := range studio.cameras {
			studio.cameras[i].Live, studio.cameras[i].Activity = false, 0
		}
		studio.pictures = map[string][]byte{}
		studio.lock.Unlock()
		return
	}
	var fetching sync.WaitGroup
	pictures := make([][]byte, len(cameras))
	for i, camera := range cameras {
		if camera.Live {
			fetching.Go(func() { pictures[i], _ = receiver.get(ctx, camera.Picture, maxPictureBytes) })
		}
	}
	fetching.Wait()
	problem := ""
	if len(cameras) > 0 {
		// Without this page OBS shows nothing, and nobody would know why.
		if _, err := receiver.get(ctx, cameras[0].View, 1<<20); err == statusError(http.StatusNotFound) {
			problem = "The camera program on this computer is too old for OBS, so the cameras stay black there. Put the newest one on it."
		}
	}
	faces, blurs := receiver.faces(ctx)
	streaming := studio.director.Status().Streaming
	studio.lock.Lock()
	defer studio.lock.Unlock()
	studio.noBlur = !blurs
	studio.keepFacesOff(faces)
	studio.greet(cameras, streaming)
	for i := range cameras {
		_, cameras[i].Faces = faces[cameras[i].Name]
	}
	studio.cameraProblem = problem
	studio.pictures = map[string][]byte{}
	for i := range cameras {
		name := cameras[i].Name
		if pictures[i] == nil {
			delete(studio.motions, name)
			continue
		}
		if studio.motions[name] == nil {
			studio.motions[name] = &motion{}
		}
		if studio.motions[name].add(pictures[i]) == nil {
			studio.pictures[name] = pictures[i]
			cameras[i].Activity = studio.motions[name].activity()
			studio.activity.add(name, studio.now(), cameras[i].Activity)
		}
	}
	studio.cameras = cameras
}

func (studio *Studio) watchMatch(ctx context.Context) {
	studio.lock.Lock()
	receiver, before := studio.receiver, studio.match
	studio.lock.Unlock()
	var match *matchState
	if data, err := receiver.get(ctx, "/fms.json", 1<<20); err == nil {
		match = readMatch(data)
	}
	studio.lock.Lock()
	studio.match = match
	event := practiceEvent(studio.practice, match)
	if event != "" {
		studio.practice = event == "match.started"
	}
	studio.lock.Unlock()
	if event != "" {
		studio.fms.tell(event, match.Match, nil)
	}
	if match != nil && (before == nil || before.Address != match.Address || before.DrivesObs != match.DrivesObs) {
		studio.applyConfig()
	}
}

// matchEvent is called for each event of the FMS's match, on the goroutine that reads them.
func (studio *Studio) matchEvent(kind string) {
	studio.lock.Lock()
	drives := studio.match != nil && studio.match.DrivesObs
	replay, ready := studio.config.Fms.ReplayAtEnd, studio.ready
	if kind == "match.started" && studio.health.Verdict != "" {
		studio.chapters.List = addChapter(studio.chapters.List, studio.health.Seconds, studio.fms.now())
		studio.chapters.Began = studio.now().Add(-time.Duration(studio.health.Seconds) * time.Second)
		studio.chapters.save(studio.path)
	}
	studio.lock.Unlock()
	if drives || !ready {
		return
	}
	switch kind {
	case "match.countdown", "match.started":
		if studio.director.Status().Scene == titleScene {
			go studio.report("the match", studio.leaveTitle)
		}
	case "match.ended":
		if replay {
			time.AfterFunc(3*time.Second, func() { studio.report("the replay", studio.Replay) })
		}
	}
}

func (studio *Studio) report(what string, do func() error) {
	if err := do(); err != nil {
		log.Printf("Could not do what %s asks for: %v", what, err)
	}
}

func (studio *Studio) leaveTitle() error {
	return studio.Take(LayoutFull, "")
}

// act runs one change in OBS at a time.
func (studio *Studio) act(do func(ctx context.Context) error) error {
	studio.acting.Lock()
	defer studio.acting.Unlock()
	if !studio.director.Status().Connected {
		return errors.New("OBS is not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), actTimeout)
	defer cancel()
	return do(ctx)
}

func (studio *Studio) idle() error {
	status := studio.director.Status()
	if status.Streaming || status.Recording {
		return errBusy
	}
	return nil
}

// SetUp makes the scenes in OBS, or opens them when they are there.
func (studio *Studio) SetUp() error {
	err := studio.act(func(ctx context.Context) error {
		if err := studio.idle(); err != nil {
			return err
		}
		studio.lock.Lock()
		quality := qualities[studio.config.Quality]
		studio.lock.Unlock()
		if err := openCollection(ctx, studio.director.Call, quality); err != nil {
			return err
		}
		if err := studio.build(ctx); err != nil {
			return err
		}
		// OBS starts a new collection with one empty scene.
		if err := studio.show(ctx, titleScene); err != nil {
			return err
		}
		var items struct {
			SceneItems []struct{} `json:"sceneItems"`
		}
		if studio.director.Call(ctx, "GetSceneItemList", object{"sceneName": "Scene"}, &items) == nil &&
			len(items.SceneItems) == 0 {
			_ = studio.director.Call(ctx, "RemoveScene", object{"sceneName": "Scene"}, nil)
		}
		return nil
	})
	if err == nil {
		studio.watchObs(context.Background(), true)
	}
	return err
}

func (studio *Studio) build(ctx context.Context) error {
	studio.lock.Lock()
	cameras := onStream(studio.cameras)
	address := studio.receiver.address
	large, delayMs := studio.large, studio.config.OverlayDelayMs
	free, strip := studio.config.beside()
	studio.lock.Unlock()
	builder := &builder{call: studio.director.Call, ctx: ctx, cameras: address, delayMs: delayMs,
		free: free, strip: strip, overlay: fmt.Sprintf("http://localhost:%d", DefaultPort)}
	if err := builder.build(cameras, large); err != nil {
		return err
	}
	studio.lock.Lock()
	studio.built, studio.arranged = buildKey(address, delayMs, free, strip, cameras), ""
	studio.lock.Unlock()
	return nil
}

// buildKey changes when the scenes have to be made again.
func buildKey(address string, delayMs int, free float64, strip bool, cameras []camera) string {
	key := fmt.Sprint(address, " ", delayMs, " ", free, strip)
	for _, camera := range cameras {
		key += " " + camera.Name + camera.View
	}
	return key
}

func arrangeKey(cameras []camera, large string) string {
	key := large
	for _, camera := range cameras {
		if camera.Live {
			key += " " + camera.Name
		}
	}
	return key
}

// Take puts a layout on air, with a camera where the layout has one. Without a camera, or a layout, the present one
// stays.
func (studio *Studio) Take(layout, name string) error {
	return studio.act(func(ctx context.Context) error { return studio.take(ctx, layout, name) })
}

func (studio *Studio) take(ctx context.Context, layout, name string) error {
	scene := studio.director.Status().Scene
	studio.lock.Lock()
	ready, cameras := studio.ready, onStream(studio.cameras)
	nowLayout, nowCamera := studio.onAir(scene)
	arranged := studio.arranged
	studio.lock.Unlock()
	if !ready {
		return errors.New("the scenes are not in OBS yet; press Set up OBS")
	}
	if layout == "" {
		if layout = nowLayout; layout != LayoutInsets {
			layout = LayoutFull
		}
	}
	if name == "" {
		if name = nowCamera; name == "" {
			name = firstLive(cameras)
		}
	}
	known := false
	for _, camera := range cameras {
		known = known || camera.Name == name
	}
	switch layout {
	case LayoutTitle:
		scene = titleScene
	case LayoutAll:
		scene = allScene
	case LayoutFull, LayoutInsets:
		if !known {
			return fmt.Errorf("there is no camera %q for the stream", name)
		}
		scene = cameraScene + name
		if layout == LayoutInsets {
			scene = insetScene
			if key := arrangeKey(cameras, name); key != arranged {
				if err := studio.arrange(ctx, cameras, name); err != nil {
					return err
				}
			}
		}
	default:
		return fmt.Errorf("there is no layout %q", layout)
	}
	if err := studio.show(ctx, scene); err != nil {
		return err
	}
	studio.lock.Lock()
	studio.large = name
	studio.sceneSince = studio.now()
	studio.lock.Unlock()
	return nil
}

// show puts a scene on air and waits until the Director has heard of it, so that what is asked next is not answered
// with the scene before.
func (studio *Studio) show(ctx context.Context, scene string) error {
	if err := studio.director.Call(ctx, "SetCurrentProgramScene", object{"sceneName": scene}, nil); err != nil {
		return err
	}
	for range 50 {
		if studio.director.Status().Scene == scene {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (studio *Studio) arrange(ctx context.Context, cameras []camera, large string) error {
	studio.lock.Lock()
	address := studio.receiver.address
	studio.lock.Unlock()
	builder := &builder{call: studio.director.Call, ctx: ctx, cameras: address,
		overlay: fmt.Sprintf("http://localhost:%d", DefaultPort)}
	if err := builder.look(); err != nil {
		return err
	}
	if err := builder.insets(cameras, large); err != nil {
		return err
	}
	studio.lock.Lock()
	studio.arranged, studio.large = arrangeKey(cameras, large), large
	studio.lock.Unlock()
	return nil
}

func firstLive(cameras []camera) string {
	for _, camera := range cameras {
		if camera.Live {
			return camera.Name
		}
	}
	if len(cameras) > 0 {
		return cameras[0].Name
	}
	return ""
}

// onAir says what a scene shows. It needs the lock.
func (studio *Studio) onAir(scene string) (layout, camera string) {
	if !studio.ready {
		return "", ""
	}
	switch scene {
	case titleScene:
		return LayoutTitle, ""
	case replayScene:
		return LayoutReplay, ""
	case allScene:
		return LayoutAll, ""
	case insetScene:
		return LayoutInsets, studio.large
	}
	if name, ok := cameraOf(scene); ok {
		return LayoutFull, name
	}
	return "", ""
}

// SetAuto turns the automatic choice of cameras on or off.
func (studio *Studio) SetAuto(on bool) error {
	studio.lock.Lock()
	defer studio.lock.Unlock()
	studio.config.Auto.On = on
	return studio.config.save(studio.path)
}

// SetTitle shows the title card with these words, and a countdown when minutes is more than nothing.
func (studio *Studio) SetTitle(title TitleConfig, minutes float64) error {
	if math.IsNaN(minutes) || minutes < 0 || minutes > 24*60 {
		return errors.New("the countdown is 0 minutes to a day")
	}
	studio.lock.Lock()
	studio.config.Title = title
	err := studio.config.check()
	if err == nil {
		err = studio.config.save(studio.path)
	}
	studio.titleUntil = time.Time{}
	if minutes > 0 {
		studio.titleUntil = studio.now().Add(time.Duration(minutes * float64(time.Minute)))
	}
	studio.lock.Unlock()
	if err != nil {
		return err
	}
	return studio.Take(LayoutTitle, "")
}

// SetMute turns one of the computer's sounds off or on.
func (studio *Studio) SetMute(name string, muted bool) error {
	studio.lock.Lock()
	known := false
	for _, input := range studio.sound {
		known = known || input.Name == name
	}
	studio.lock.Unlock()
	if !known {
		return fmt.Errorf("OBS has no sound %q", name)
	}
	err := studio.act(func(ctx context.Context) error {
		return studio.director.Call(ctx, "SetInputMute", object{"inputName": name, "inputMuted": muted}, nil)
	})
	if err == nil {
		studio.watchObs(context.Background(), true)
	}
	return err
}

// SetService says where OBS streams to. The key goes straight to OBS and is kept nowhere else.
func (studio *Studio) SetService(service, server, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("the stream key is empty")
	}
	kind, settings := "rtmp_common", object{"key": key}
	switch service {
	case "youtube":
		settings["service"], settings["server"] = "YouTube - RTMPS", "rtmps://a.rtmps.youtube.com:443/live2"
	case "twitch":
		settings["service"], settings["server"] = "Twitch", "auto"
	case "custom":
		if !strings.HasPrefix(server, "rtmp://") && !strings.HasPrefix(server, "rtmps://") {
			return errors.New("the server's address starts with rtmp:// or rtmps://")
		}
		kind, settings["server"] = "rtmp_custom", server
	default:
		return fmt.Errorf("there is no service %q", service)
	}
	err := studio.act(func(ctx context.Context) error {
		studio.lock.Lock()
		ready := studio.ready
		studio.lock.Unlock()
		if !ready {
			return errors.New("press Set up OBS first, so that the key goes into the Galaxia profile and not into yours")
		}
		if studio.director.Status().Streaming {
			return errors.New("the stream is live; end it first")
		}
		return studio.director.Call(ctx, "SetStreamServiceSettings",
			object{"streamServiceType": kind, "streamServiceSettings": settings}, nil)
	})
	if err == nil {
		studio.watchObs(context.Background(), true)
	}
	return err
}

// GoLive starts the stream, unless something is missing that would make it fail.
func (studio *Studio) GoLive() error {
	for _, check := range studio.checks() {
		if check.State == "bad" {
			return errors.New(check.Text)
		}
	}
	return studio.command(obs.CommandStartStream)
}

// EndStream stops it.
func (studio *Studio) EndStream() error { return studio.command(obs.CommandStopStream) }

// Record starts or stops one long recording.
func (studio *Studio) Record(on bool) error {
	if on {
		return studio.command(obs.CommandStartRecording)
	}
	return studio.command(obs.CommandStopRecording)
}

func (studio *Studio) command(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return studio.director.Command(ctx, name)
}

// check is one line of what has to be right before going live.
type check struct {
	State string `json:"state"` // good, note or bad; bad stops the stream from starting.
	Text  string `json:"text"`
	// Fix is what the page's button beside it does: a command, or "key", "cameras" or "quality" for a place on the page.
	Fix string `json:"fix,omitempty"`
}

func (studio *Studio) checks() []check {
	status := studio.director.Status()
	tiles, robotThere, robotProblem := studio.robot.readings()
	fms, fmsThere := studio.fms.state()
	wantsSignIn := studio.fms.wantsSignIn()
	studio.lock.Lock()
	defer studio.lock.Unlock()
	checks := []check{}
	add := func(good bool, otherwise, yes, no, fix string) {
		if good {
			checks = append(checks, check{State: "good", Text: yes})
		} else {
			checks = append(checks, check{State: otherwise, Text: no, Fix: fix})
		}
	}
	open := ""
	if studio.obsThere && studio.obsOpen.IsZero() {
		open = "open-obs"
	}
	noObs := "OBS is not connected."
	if !studio.obsThere {
		noObs = "OBS Studio is not installed on this computer."
	}
	add(status.Connected, "bad", "OBS is connected.", noObs, open)
	if status.Connected {
		add(studio.ready, "bad", "The scenes are in OBS.", "The scenes are not in OBS yet.", "set-up")
		add(studio.service.KeySet, "bad", "OBS has a stream key for "+studio.service.Name+".",
			"OBS does not know yet where to stream: it has no stream key.", "key")
	}
	live, dark, off := 0, []string{}, []string{}
	for _, camera := range studio.cameras {
		switch {
		case camera.Off:
			off = append(off, camera.Label)
		case camera.Live:
			live++
		case camera.State == "off":
			// Somebody turned it off, so nobody misses it.
		default:
			dark = append(dark, camera.Label)
		}
	}
	switch {
	case studio.cameraProblem != "":
		checks = append(checks, check{State: "note", Text: studio.cameraProblem})
	case live == 0:
		checks = append(checks, check{"note", "No camera is live, so viewers would see a black picture.", "cameras"})
	case len(dark) > 0:
		checks = append(checks, check{"note", fmt.Sprintf("%d of %d cameras are live. Off: %s.", live, live+len(dark),
			strings.Join(dark, ", ")), "cameras"})
	case live == 1:
		checks = append(checks, check{State: "good", Text: "The camera is live."})
	case live == 2:
		checks = append(checks, check{State: "good", Text: "Both cameras are live."})
	default:
		checks = append(checks, check{State: "good", Text: fmt.Sprintf("All %d cameras are live.", live)})
	}
	if studio.noBlur && len(studio.cameras) > 0 && studio.cameraProblem == "" {
		checks = append(checks, check{State: "note", Text: "Nothing is blurred on the stream: viewers see all that the cameras see."})
	}
	if faces := facesOnStream(studio.cameras); len(faces) > 0 {
		checks = append(checks, check{State: "note", Text: "Viewers see faces on " + strings.Join(faces, ", ") +
			". They are blurred in films only, not live."})
	}
	if len(off) > 0 {
		checks = append(checks, check{State: "note", Text: "Kept off the stream: " + strings.Join(off, ", ") + "."})
	}
	noFms := "No FMS at " + fms + ". Without it there is no match on the picture."
	switch {
	case !wantsSignIn:
	case studio.match != nil && studio.match.Connected:
		noFms = "The FMS wants a sign-in, and the camera program does not pass its events on. Update the camera program, " +
			"or no scene and no chapter follows the match."
	default:
		noFms = "The FMS wants a sign-in. Make an API token in it (Setup, Users) and give it to the camera " +
			"program: run galaxia-cameras-setup.exe again."
	}
	add(fmsThere, "note", "The FMS answers at "+fms+".", noFms, "")
	if wantsSignIn && studio.config.Fms.Show == MatchFms {
		checks = append(checks, check{State: "note",
			Text: "The FMS shows its display only after a sign-in, so viewers see the score strip in its place."})
	}
	switch {
	case !studio.config.Robot.Show || studio.config.Robot.Address == "" || len(tiles) == 0:
		// Nobody has asked for the robot's values.
	case robotProblem != "":
		checks = append(checks, check{State: "note", Text: robotProblem})
	default:
		arrived := 0
		for _, tile := range tiles {
			if tile.Kind != "" {
				arrived++
			}
		}
		add(robotThere && arrived == len(tiles), "note", "All robot values arrive.",
			fmt.Sprintf("%d of %d robot values arrive.", arrived, len(tiles)), "")
	}
	if studio.uploadRates == nil {
		checks = append(checks, check{"note", "The internet has not been tested since this program started.", "test-upload"})
	} else {
		result := judgeUpload(studio.uploadRates, studio.config.Quality)
		add(result.Enough, "note", result.Text, result.Text, "quality")
	}
	if studio.together != "" {
		checks = append(checks, check{"note", studio.together, "quality"})
	}
	if studio.diskKnown && studio.diskFree < littleSpace {
		checks = append(checks, check{State: "note", Text: fmt.Sprintf("Only %d GB are free on the disk that OBS records to. "+
			"Make room before a long recording.", studio.diskFree>>30)})
	}
	for _, input := range studio.sound {
		if !input.Muted {
			checks = append(checks, check{State: "note", Text: "Viewers hear " + input.Name + "."})
		}
	}
	return checks
}

// lookForObs notes whether OBS runs on this computer, though it is not connected.
func (studio *Studio) lookForObs() {
	studio.lock.Lock()
	open := isLocal(studio.config.Obs.Address)
	studio.lock.Unlock()
	if open {
		running, err := load.ObsRuns()
		open = running && err == nil
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	if !open {
		studio.obsOpen = time.Time{}
	} else if studio.obsOpen.IsZero() {
		studio.obsOpen = studio.now()
	}
}

// silentObs is what to say of an OBS that is open and not connected. The caller holds the lock.
func (studio *Studio) silentObs() string {
	switch {
	case studio.obsProblem == serverOff:
		return serverOffHelp + "."
	case studio.now().Sub(studio.obsOpen) < obsStarts:
		return "OBS is starting."
	}
	return "OBS is open, but does not answer. Look at its window: it may be asking something first, such as whether to " +
		"start in safe mode. If it asks nothing, close OBS and open it from here."
}

// watchObs keeps up with OBS once a second; thorough asks also for what changes seldom.
func (studio *Studio) watchObs(ctx context.Context, thorough bool) {
	status := studio.director.Status()
	studio.lock.Lock()
	studio.noteRecording(status)
	was := studio.wasConnected
	studio.wasConnected = status.Connected
	if status.Connected {
		studio.wasStreaming, studio.cutOff = status.Streaming, false
	} else if studio.wasStreaming {
		studio.wasStreaming, studio.cutOff = false, true
	}
	if status.Connected {
		studio.obsOpen = time.Time{}
	} else {
		studio.ready, studio.replayReady, studio.health = false, false, health{}
		studio.sound, studio.service = []soundInput{}, serviceState{}
	}
	if status.Scene != studio.lastScene {
		studio.lastScene, studio.sceneSince = status.Scene, studio.now()
	}
	studio.lock.Unlock()
	if !status.Connected {
		if thorough {
			studio.applyConfig() // OBS may have been given another password, or been installed, meanwhile.
			studio.lookForObs()
		}
		return
	}
	ask, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	call := studio.director.Call
	if thorough || !was {
		var collections struct {
			Current string `json:"currentSceneCollectionName"`
		}
		_ = call(ask, "GetSceneCollectionList", nil, &collections)
		sound, err := soundInputs(ask, call)
		var service struct {
			Type     string `json:"streamServiceType"`
			Settings struct {
				Service string `json:"service"`
				Server  string `json:"server"`
				Key     string `json:"key"`
			} `json:"streamServiceSettings"`
		}
		_ = call(ask, "GetStreamServiceSettings", nil, &service)
		studio.lock.Lock()
		changed := studio.ready != (collections.Current == collectionName)
		studio.ready = collections.Current == collectionName
		if err == nil {
			studio.sound = sound
		}
		studio.service = serviceState{Name: service.Settings.Service, KeySet: service.Settings.Key != ""}
		if studio.service.Name == "" {
			studio.service.Name = service.Settings.Server
		}
		studio.lock.Unlock()
		if changed {
			studio.applyConfig()
		}
	}
	studio.watchHealth(ask, status)

	studio.lock.Lock()
	ready := studio.ready
	free, strip := studio.config.beside()
	rebuild := ready && len(studio.cameras) > 0 && studio.built !=
		buildKey(studio.receiver.address, studio.config.OverlayDelayMs, free, strip, onStream(studio.cameras))
	studio.lock.Unlock()
	if !ready {
		return
	}
	if !was && !status.Streaming {
		// OBS may have opened these pages before this program, or the receiver, was there to serve them.
		studio.report("OBS's start", studio.RefreshPages)
	}
	if rebuild {
		studio.report("the camera list", func() error { return studio.act(studio.build) })
	}
	studio.keepReplayBuffer(ask, status)
	studio.chooseCamera(status)
}

// RefreshPages loads the overlay and the cameras' pages in OBS again.
func (studio *Studio) RefreshPages() error {
	return studio.act(func(ctx context.Context) error {
		var inputs struct {
			Inputs []struct {
				InputName string `json:"inputName"`
			} `json:"inputs"`
		}
		if err := studio.director.Call(ctx, "GetInputList", object{"inputKind": "browser_source"}, &inputs); err != nil {
			return err
		}
		for _, input := range inputs.Inputs {
			if input.InputName != overlayInput && !strings.HasPrefix(input.InputName, cameraSource) {
				continue
			}
			err := studio.director.Call(ctx, "PressInputPropertiesButton",
				object{"inputName": input.InputName, "propertyName": "refreshnocache"}, nil)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (studio *Studio) chooseCamera(status obs.Status) {
	studio.lock.Lock()
	layout, current := studio.onAir(status.Scene)
	cameras := onStream(studio.cameras)
	next := current
	if studio.config.Auto.On && !studio.replaying && (layout == LayoutFull || layout == LayoutInsets) {
		next = choose(preferNear(cameras, studio.nearness), current, studio.now().Sub(studio.sceneSince), studio.config.Auto)
	}
	again := layout == LayoutInsets && studio.arranged != arrangeKey(cameras, next)
	studio.lock.Unlock()
	if next != current || again {
		studio.report("the choice of camera", func() error { return studio.Take(layout, next) })
	}
}

func (studio *Studio) watchHealth(ctx context.Context, status obs.Status) {
	if !status.Streaming {
		studio.lock.Lock()
		studio.health = health{}
		studio.lock.Unlock()
		return
	}
	var stream struct {
		Reconnecting bool    `json:"outputReconnecting"`
		Congestion   float64 `json:"outputCongestion"`
		Duration     float64 `json:"outputDuration"`
		Bytes        float64 `json:"outputBytes"`
		Skipped      float64 `json:"outputSkippedFrames"`
		Total        float64 `json:"outputTotalFrames"`
	}
	var stats struct {
		Cpu float64 `json:"cpuUsage"`
		obsStats
	}
	if studio.director.Call(ctx, "GetStreamStatus", nil, &stream) != nil ||
		studio.director.Call(ctx, "GetStats", nil, &stats) != nil {
		return
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	began := studio.now().Add(-time.Duration(stream.Duration) * time.Millisecond)
	if studio.health.Verdict == "" && (stream.Duration < 10_000 || !studio.chapters.ofStream(began)) {
		studio.chapters = streamChapters{} // A new stream.
	}
	studio.health = studio.health.next(health{
		Seconds: int(stream.Duration / 1000), CpuPct: stats.Cpu, Reconnecting: stream.Reconnecting, bytes: stream.Bytes,
		skipped: stream.Skipped, total: stream.Total, stats: stats.obsStats, at: studio.now(), Congestion: stream.Congestion,
	}, qualities[studio.config.Quality].Bitrate)
}

// next works out the rates since the last look, smoothed over some seconds, and what they mean.
func (last health) next(now health, wanted int) health {
	now.WantedKbps = wanted
	now.DroppedTotal, now.SlowTotal = int(now.skipped), int(now.stats.Slow+now.stats.Unencoded)
	seconds := now.at.Sub(last.at).Seconds()
	if last.at.IsZero() || seconds <= 0 || now.bytes < last.bytes || now.total < last.total {
		now.Verdict = "good"
		return now
	}
	smooth := func(before, latest float64) float64 { return 0.8*before + 0.2*latest }
	now.Kbps = int((now.bytes - last.bytes) * 8 / 1000 / seconds)
	if last.Kbps > 0 {
		now.Kbps = int(smooth(float64(last.Kbps), float64(now.Kbps)))
	}
	now.DroppedPct = smooth(last.DroppedPct, share(now.skipped-last.skipped, now.total-last.total))
	now.SlowPct = smooth(last.SlowPct, now.stats.missed(last.stats))
	now.Verdict = "good"
	switch {
	case now.Reconnecting:
		now.Verdict, now.Advice = "bad", "The connection is lost; OBS is connecting again."
	case now.DroppedPct > 10:
		now.Verdict, now.Advice = "bad", fmt.Sprintf("The internet does not take %d kbit/s. Choose a lower quality.", wanted)
	case now.SlowPct > 10:
		now.Verdict, now.Advice = "bad", "This computer is too slow for the picture. Close other programs, or choose "+
			"a lower quality."
	case now.DroppedPct > 1:
		now.Verdict, now.Advice = "poor", "The internet drops some pictures. If it goes on, choose a lower quality before the next stream."
	case now.SlowPct > 2:
		now.Verdict, now.Advice = "poor", "This computer misses some pictures. Close other programs."
	}
	return now
}

// Preview is the picture on air, small.
func (studio *Studio) Preview() ([]byte, error) {
	studio.lock.Lock()
	if studio.preview != nil && studio.now().Sub(studio.previewAt) < 400*time.Millisecond {
		defer studio.lock.Unlock()
		return studio.preview, nil
	}
	studio.lock.Unlock()
	status := studio.director.Status()
	if !status.Connected || status.Scene == "" {
		return nil, errors.New("OBS is not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	var shot struct {
		Data string `json:"imageData"`
	}
	err := studio.director.Call(ctx, "GetSourceScreenshot", object{"sourceName": status.Scene, "imageFormat": "jpg",
		"imageWidth": 854, "imageHeight": 480, "imageCompressionQuality": 70}, &shot)
	if err != nil {
		return nil, err
	}
	_, encoded, _ := strings.Cut(shot.Data, ",")
	picture, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	studio.lock.Lock()
	studio.preview, studio.previewAt = picture, studio.now()
	studio.lock.Unlock()
	return picture, nil
}
