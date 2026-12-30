// The page, the overlays, and the addresses that the page and other programs on this computer use.

package stream

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/look"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

//go:embed static
var staticFiles embed.FS

// Handler serves the page and the overlays to this computer only.
func (studio *Studio) Handler() http.Handler {
	files, _ := fs.Sub(staticFiles, "static")
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, files, name) }
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page("index.html"))
	mux.HandleFunc("GET /overlay", page("overlay.html"))
	look.Handle(mux, "/static/")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(files)))
	mux.HandleFunc("GET /state.json", func(w http.ResponseWriter, r *http.Request) { answer(w, studio.State()) })
	mux.HandleFunc("GET /config.json", func(w http.ResponseWriter, r *http.Request) { answer(w, studio.Config()) })
	mux.HandleFunc("GET /topics.json", func(w http.ResponseWriter, r *http.Request) { answer(w, studio.robot.list()) })
	mux.HandleFunc("GET /overlay/events", studio.overlayEvents)
	mux.HandleFunc("GET /preview.jpg", func(w http.ResponseWriter, r *http.Request) {
		picture, err := studio.Preview()
		sendPicture(w, picture, err)
	})
	mux.HandleFunc("GET /camera/{name}", func(w http.ResponseWriter, r *http.Request) {
		studio.lock.Lock()
		picture := studio.pictures[r.PathValue("name")]
		studio.lock.Unlock()
		var err error
		if picture == nil {
			err = errors.New("no picture from this camera")
		}
		sendPicture(w, picture, err)
	})
	mux.HandleFunc("POST /command", studio.takeCommand)
	mux.HandleFunc("POST /config", func(w http.ResponseWriter, r *http.Request) {
		config := studio.Config()
		if !read(w, r, &config) {
			return
		}
		if err := studio.SetConfig(config); err != nil {
			refuse(w, err)
			return
		}
		answer(w, studio.Config())
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !fromHere(r) {
			http.Error(w, "this page can only be used on the computer that it runs on", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && ownPage(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		} else if origin != "" {
			http.Error(w, "not from another site", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// fromHere is whether the request comes from this computer and asks for it by its own name. A page on the internet
// that points its own name at 127.0.0.1 does not.
func fromHere(r *http.Request) bool {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !address.Addr().Unmap().IsLoopback() {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	return err == nil && (host == "localhost" || host == "127.0.0.1")
}

// ownPage is whether a page belongs to one of the camera programs on this computer.
func ownPage(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1") {
		return false
	}
	return parsed.Port() == fmt.Sprint(DefaultPort) || parsed.Port() == "8791"
}

func answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func refuse(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func sendPicture(w http.ResponseWriter, picture []byte, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(picture)
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	// Browsers do not send this type from another site without asking first.
	if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); kind != "application/json" {
		http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(into); err != nil {
		http.Error(w, "that cannot be read: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func (studio *Studio) takeCommand(w http.ResponseWriter, r *http.Request) {
	var order struct {
		Command string  `json:"command"`
		Camera  string  `json:"camera"`
		Layout  string  `json:"layout"`
		On      bool    `json:"on"`
		Confirm bool    `json:"confirm"`
		Heading string  `json:"heading"`
		Text    string  `json:"text"`
		Minutes float64 `json:"minutes"`
		Input   string  `json:"input"`
		Service string  `json:"service"`
		Server  string  `json:"server"`
		Key     string  `json:"key"`
	}
	if !read(w, r, &order) {
		return
	}
	var err error
	switch order.Command {
	case "camera":
		// Someone who picks a camera wants to see it, not to have it changed again a moment later.
		if err = studio.Take(order.Layout, order.Camera); err == nil {
			err = studio.SetAuto(false)
		}
	case "layout":
		err = studio.Take(order.Layout, order.Camera)
	case "off-stream":
		err = studio.KeepOff(order.Camera, order.On)
	case "auto":
		if err = studio.SetAuto(order.On); err == nil && order.On {
			state := studio.State()
			if state.Layout != LayoutFull && state.Layout != LayoutInsets && state.Obs.Connected {
				err = studio.Take(LayoutFull, "")
			}
		}
	case "title":
		err = studio.SetTitle(TitleConfig{Heading: order.Heading, Text: order.Text}, order.Minutes)
	case "replay":
		err = studio.startReplay()
	case "record":
		err = studio.Record(order.On)
	case "go-live":
		if !order.Confirm {
			err = errors.New("going live has to be confirmed")
		} else {
			err = studio.GoLive()
		}
	case "end-stream":
		err = studio.EndStream()
	case "set-up":
		err = studio.SetUp()
	case "open-obs":
		if err = openObs(); err == nil {
			studio.applyConfig()
			studio.lookForObs()
		}
	case "refresh":
		err = studio.RefreshPages()
	case "mute":
		err = studio.SetMute(order.Input, order.On)
	case "test-everything":
		err = studio.StartSelfTest()
	case "test-upload":
		err = studio.TestUpload()
	case "service":
		err = studio.SetService(order.Service, order.Server, order.Key)
	default:
		err = fmt.Errorf("there is no command %q", order.Command)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	answer(w, studio.State())
}

// startReplay answers as soon as the replay has begun or failed; it goes on by itself.
func (studio *Studio) startReplay() error {
	done := make(chan error, 1)
	go func() { done <- studio.Replay() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		go func() { studio.report("the replay button", func() error { return <-done }) }()
		return nil
	}
}

// State is what the page shows.
type State struct {
	Obs           obsState     `json:"obs"`
	Ready         bool         `json:"ready"`
	Layout        string       `json:"layout"`
	Camera        string       `json:"camera"`
	Auto          bool         `json:"auto"`
	Replaying     bool         `json:"replaying"`
	ReplayReady   bool         `json:"replay_ready"`
	Cameras       []camera     `json:"cameras"`
	CameraProblem string       `json:"camera_problem,omitempty"`
	Sound         []soundInput `json:"sound"`
	Service       serviceState `json:"service"`
	Health        health       `json:"health"`
	LastFilm      string       `json:"last_film,omitempty"`
	FilmProblem   string       `json:"film_problem,omitempty"`
	Chapters      string       `json:"chapters,omitempty"`
	Checks        []check      `json:"checks"`
	Test          selfTest     `json:"test"`
	Upload        *upload      `json:"upload,omitempty"` // The last test of the internet connection.
	TestingUpload bool         `json:"testing_upload"`
	Fms           fmsState     `json:"fms"`
	Robot         robotState   `json:"robot"`
}

type obsState struct {
	Connected      bool   `json:"connected"`
	Installed      bool   `json:"installed"`
	Open           bool   `json:"open"` // It runs here, and is not connected.
	Version        string `json:"version,omitempty"`
	Problem        string `json:"problem,omitempty"`
	Scene          string `json:"scene"`
	Streaming      bool   `json:"streaming"`
	Recording      bool   `json:"recording"`
	RecordingMatch string `json:"recording_match,omitempty"`
	LastFile       string `json:"last_file,omitempty"`
}

type fmsState struct {
	Address   string      `json:"address"`
	Connected bool        `json:"connected"`
	SignIn    bool        `json:"sign_in"` // It wants one.
	DrivesObs bool        `json:"drives_obs"`
	Match     *matchState `json:"match,omitempty"`
}

type robotState struct {
	Connected bool      `json:"connected"`
	Problem   string    `json:"problem,omitempty"`
	Tiles     []reading `json:"tiles"`
}

// State gives everything that the page shows.
func (studio *Studio) State() State {
	status := studio.director.Status()
	checks := studio.checks()
	tiles, robotThere, robotProblem := studio.robot.readings()
	fms, fmsThere := studio.fms.state()
	studio.lock.Lock()
	defer studio.lock.Unlock()
	state := State{
		Obs: obsState{Connected: status.Connected, Installed: studio.obsThere || status.Connected,
			Version: status.ObsVersion, Problem: status.Problem,
			Scene: status.Scene, Streaming: status.Streaming, Recording: status.Recording,
			RecordingMatch: status.RecordingMatch, LastFile: status.LastFile},
		Ready: studio.ready, Auto: studio.config.Auto.On, Replaying: studio.replaying, ReplayReady: studio.replayReady,
		Cameras: append([]camera{}, studio.cameras...), CameraProblem: studio.cameraProblem,
		Sound: append([]soundInput{}, studio.sound...), Service: studio.service, Health: studio.health, Checks: checks,
		Chapters: chapterText(studio.chapters.List), LastFilm: studio.lastFilm,
		FilmProblem: studio.filmProblem, Test: studio.test,
		Fms:   fmsState{Address: fms, Connected: fmsThere, SignIn: studio.fms.wantsSignIn(), Match: studio.match},
		Robot: robotState{Connected: robotThere, Problem: robotProblem, Tiles: tiles},
	}
	if state.TestingUpload = studio.testingUpload; studio.uploadRates != nil {
		result := judgeUpload(studio.uploadRates, studio.config.Quality)
		state.Upload = &result
	}
	if status.LastFile == studio.removedFile {
		state.Obs.LastFile = ""
	}
	if studio.match != nil {
		state.Fms.DrivesObs = studio.match.DrivesObs
	}
	state.Obs.Open = !status.Connected && !studio.obsOpen.IsZero()
	if state.Obs.Open {
		state.Obs.Problem = studio.silentObs()
	} else if studio.obsProblem != "" && !status.Connected {
		state.Obs.Problem = studio.obsProblem
	} else if strings.Contains(status.Problem, "refused") && isLocal(studio.config.Obs.Address) {
		// Nothing listens there, in the words of Windows or of Linux.
		state.Obs.Problem = "OBS is closed."
	} else if strings.Contains(status.Problem, "connection to OBS was lost") {
		state.Obs.Problem = "OBS stopped answering."
	}
	if studio.cutOff {
		what := "Open it, then go live again."
		if state.Obs.Open {
			what = state.Obs.Problem
		}
		state.Obs.Problem = "OBS went away during the stream, so viewers see nothing new. " + what
	}
	state.Layout, state.Camera = studio.onAir(status.Scene)
	return state
}

// overlayState is what the overlay draws.
type overlayState struct {
	Scene string        `json:"scene"` // title, replay, or anything else for the cameras.
	Title *overlayTitle `json:"title,omitempty"`
	Show  string        `json:"show"`
	Fms   string        `json:"fms,omitempty"` // The FMS's display to put in a frame.
	Match *matchState   `json:"match,omitempty"`
	Robot []reading     `json:"robot,omitempty"`
}

type overlayTitle struct {
	Heading string     `json:"heading"`
	Text    string     `json:"text"`
	Until   *time.Time `json:"until,omitempty"`
}

func (studio *Studio) overlay() overlayState {
	status := studio.director.Status()
	tiles, robotThere, _ := studio.robot.readings()
	fms, fmsThere := studio.fms.state()
	studio.lock.Lock()
	defer studio.lock.Unlock()
	layout, _ := studio.onAir(status.Scene)
	state := overlayState{Scene: layout, Show: studio.config.Fms.Show}
	if layout == LayoutTitle {
		state.Title = &overlayTitle{Heading: studio.config.Title.Heading, Text: studio.config.Title.Text}
		if !studio.titleUntil.IsZero() {
			until := studio.titleUntil
			state.Title.Until = &until
		}
	}
	practice := studio.match != nil && studio.match.Practice
	if practice && state.Show == MatchFms {
		state.Show = MatchStrip // The FMS's display knows nothing of the practice timer.
	}
	if state.Show == MatchFms && studio.fms.wantsSignIn() {
		state.Show = MatchStrip // Its display would be a sign-in page.
	}
	if state.Show == MatchFms && fmsThere {
		state.Fms = fms + "/displays/audience?" + url.Values{"displayId": {"galaxia-stream"},
			"nickname": {"Live stream"}, "background": {"transparent"}, "countdown": {"overlay"},
			"sound": {fmt.Sprint(studio.config.Fms.Sound)}}.Encode()
	}
	if state.Show == MatchStrip && studio.match != nil && (studio.match.Connected || practice) {
		state.Match = studio.match
	}
	if studio.config.Robot.Show && robotThere {
		for _, tile := range tiles {
			if tile.Kind != "" {
				state.Robot = append(state.Robot, tile)
			}
		}
	}
	return state
}

// overlayEvents sends the overlay what it draws, whenever that changes.
func (studio *Studio) overlayEvents(w http.ResponseWriter, r *http.Request) {
	control := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	if strings.Contains(r.UserAgent(), "OBS/") {
		studio.overlays.Add(1)
		defer studio.overlays.Add(-1)
	}
	var last []byte
	quietFor := 0
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	every(ctx, 100*time.Millisecond, func() {
		studio.robot.sample(time.Now())
		data, err := json.Marshal(studio.overlay())
		if err != nil {
			return
		}
		quietFor++
		if bytes.Equal(data, last) && quietFor < 50 {
			return
		}
		last, quietFor = data, 0
		_ = control.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || control.Flush() != nil {
			cancel()
		}
	})
}

// Answers says that this program runs already on this computer, and not another one on the same port.
func Answers() bool {
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	response, err := client.Get(fmt.Sprintf("http://localhost:%d/state.json", DefaultPort))
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var state struct {
		Layout *string `json:"layout"`
	}
	return json.NewDecoder(response.Body).Decode(&state) == nil && state.Layout != nil
}
