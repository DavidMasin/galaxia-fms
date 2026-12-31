package camera

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field-devices/follow"
	"github.com/DavidMasin/galaxia-fms/field-devices/tracker"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// The field in 3D: a program in Python (field-devices/tracker) finds the robots and the balls in the live video, and the
// page shows them. This puts the program on the computer, runs it while it is turned on, and stands between it and the
// page. The program only looks. It gets no way to the robot, and nothing here starts the follow program, which drives.
//
//	/field3d               the page
//	/field3d/status.json   whether it is set up and runs, and what can be chosen
//	/field3d/do            POST: set up, on, off, another game, a recording in place of the live cameras
//	/field3d/state, /field3d/game.json, /field3d/name   the running program's
//	/field3d/robots/       a drawing of the team's own robot, when somebody put one there
//
// Kept in the receiver's folder, under tracker:
//
//	settings.json          whether it is on, and the game
//	games/<name>.json      games that were added here; one with the name of an own one counts in its place
//	robots/<name>.json,.bin
//	runs/<time>.json       the path of each robot in each match or practice run

const (
	trackerPort = "8799"
	// A recording is shown for a page. Without one the live cameras come back.
	trackerPageGone = 30 * time.Second
	// The libraries are about 100 MB.
	trackerSetupLimit = 30 * time.Minute
)

var (
	gameName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{0,39}$`)
	robotFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}\.(json|bin)$`)
)

type trackerSettings struct {
	On   bool   `json:"on"`
	Game string `json:"game"` // "" for the newest.
}

// Tracker runs the program that follows robots and balls.
type Tracker struct {
	receiver *Receiver
	program  string // The folder for the program and its Python.
	folder   string // The folder for what belongs to the field.
	port     string // Where the program answers.
	cameras  string // Where the program gets the video from: this receiver.

	mutex     sync.Mutex
	settings  trackerSettings
	recording string // The one that is shown in place of the live cameras.
	settingUp string // What it does now; "" when it does not.
	problem   string
	asked     time.Time // When a page last asked.
	wake      chan struct{}
	ctx       context.Context // Ends with Run.
	setups    sync.WaitGroup
}

// trackerRun is what the program is started with. With another one it starts again.
type trackerRun struct{ game, recording, positions, drawing string }

// NewTracker keeps the program in one folder, and what belongs to the field in the receiver's. port is the receiver's.
func NewTracker(ctx context.Context, receiver *Receiver, program, port string) *Tracker {
	one := &Tracker{receiver: receiver, program: program, folder: filepath.Join(receiver.folder, "tracker"),
		port: trackerPort, cameras: "127.0.0.1:" + port, wake: make(chan struct{}, 1), ctx: ctx}
	data, err := os.ReadFile(filepath.Join(one.folder, "settings.json"))
	if err == nil {
		err = json.Unmarshal(data, &one.settings)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("3D field: its settings cannot be read, it stays off: %v", err)
		one.settings = trackerSettings{}
	}
	return one
}

func (one *Tracker) python() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(one.program, "python", "Scripts", "python.exe")
	}
	return filepath.Join(one.program, "python", "bin", "python")
}

// wantedLibraries is what the file "ready" says once this version's libraries are there.
func wantedLibraries() string {
	data, _ := tracker.Program.ReadFile("requirements.txt")
	sum := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r"), nil))
	return hex.EncodeToString(sum[:])
}

func (one *Tracker) isSetUp() bool {
	data, err := os.ReadFile(filepath.Join(one.program, "ready"))
	return err == nil && string(data) == wantedLibraries()
}

// putFiles writes the program as this version has it.
func (one *Tracker) putFiles() error {
	for _, files := range []fs.FS{tracker.Program, follow.Files} {
		if err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
			target := filepath.Join(one.program, "program", filepath.FromSlash(path))
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			data, err := fs.ReadFile(files, path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o644)
		}); err != nil {
			return err
		}
	}
	return nil
}

// findPython gives the command of a Python that is new enough.
func findPython(ctx context.Context) ([]string, error) {
	tries := [][]string{{"python3"}, {"python"}}
	if runtime.GOOS == "windows" {
		tries = [][]string{{"py", "-3"}, {"python"}}
	}
	for _, try := range tries {
		command := exec.CommandContext(ctx, try[0], append(slices.Clone(try[1:]), "-c",
			"import sys; sys.exit(sys.version_info < (3, 12))")...)
		HideWindow(command)
		if command.Run() == nil {
			return try, nil
		}
	}
	return nil, errors.New("Python 3.12 or newer is not on this computer. Install it from python.org, then press " +
		"Set it up again")
}

// setUp makes a Python of its own for the program, with the libraries. It needs the internet, once.
func (one *Tracker) setUp(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, trackerSetupLimit)
	defer cancel()
	if one.isSetUp() {
		return nil
	}
	say := func(text string) {
		one.mutex.Lock()
		defer one.mutex.Unlock()
		one.settingUp = text
	}
	python, err := findPython(ctx)
	if err != nil {
		return err
	}
	if err := one.putFiles(); err != nil {
		return err
	}
	run := func(program string, arguments ...string) error {
		var said lastLine
		command := exec.CommandContext(ctx, program, arguments...)
		command.Stdout, command.Stderr = &said, &said
		if err := startChild(command); err != nil {
			return err
		}
		if err := command.Wait(); err != nil {
			return fmt.Errorf("%s (%w)", said.text(), err)
		}
		return nil
	}
	say("Making room for it")
	// Begun anew, so that nothing of a stopped or older one is left.
	folder := filepath.Join(one.program, "python")
	if err := errors.Join(os.RemoveAll(filepath.Join(one.program, "ready")), os.RemoveAll(folder)); err != nil {
		return err
	}
	if err := run(python[0], append(slices.Clone(python[1:]), "-m", "venv", folder)...); err != nil {
		return fmt.Errorf("its Python could not be made: %w", err)
	}
	say("Downloading its libraries, about 100 MB")
	if err := run(one.python(), "-m", "pip", "install", "--disable-pip-version-check", "--no-input", "--only-binary",
		":all:", "-r", filepath.Join(one.program, "program", "requirements.txt")); err != nil {
		return fmt.Errorf("the libraries did not come. Does this computer have the internet? %w", err)
	}
	say("Trying it")
	if err := run(one.python(), filepath.Join(one.program, "program", "field_tracker.py"), "--help"); err != nil {
		return fmt.Errorf("it does not start on this computer: %w", err)
	}
	return keepFile(filepath.Join(one.program, "ready"), []byte(wantedLibraries()))
}

// lastLine passes everything on to the log, and keeps the last line that says something.
type lastLine struct {
	mutex sync.Mutex
	part  []byte
	last  string
	news  func(string)
}

func (last *lastLine) Write(data []byte) (int, error) {
	_, _ = log.Writer().Write(data)
	last.mutex.Lock()
	defer last.mutex.Unlock()
	last.part = append(last.part, data...)
	for {
		line, rest, found := bytes.Cut(last.part, []byte("\n"))
		if !found {
			break
		}
		last.part = rest
		last.take(line)
	}
	if len(last.part) > 1<<16 {
		last.part = nil
	}
	return len(data), nil
}

func (last *lastLine) take(line []byte) {
	if text := strings.TrimSpace(strings.ToValidUTF8(string(line), "?")); text != "" {
		last.last = text
		if last.news != nil {
			last.news(text)
		}
	}
}

func (last *lastLine) text() string {
	last.mutex.Lock()
	defer last.mutex.Unlock()
	last.take(last.part)
	last.part = nil
	return last.last
}

// games gives the names of the games there are, oldest first when they are called after their years.
func (one *Tracker) games() []string {
	names := []string{}
	add := func(entries []fs.DirEntry) {
		for _, entry := range entries {
			name, isGame := strings.CutSuffix(entry.Name(), ".json")
			if isGame && gameName.MatchString(name) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	own, _ := tracker.Program.ReadDir("games")
	added, _ := os.ReadDir(filepath.Join(one.folder, "games"))
	add(own)
	add(added)
	slices.Sort(names)
	return names
}

// game needs mutex.
func (one *Tracker) game() string {
	games := one.games()
	if slices.Contains(games, one.settings.Game) {
		return one.settings.Game
	}
	return games[len(games)-1]
}

func (one *Tracker) gamePath(name string) string {
	path := filepath.Join(one.folder, "games", name+".json")
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return filepath.Join(one.program, "program", "games", name+".json")
}

// places gives the measured places as the program reads them, and the drawing of the field; "" for what is not there.
func (one *Tracker) places() (positions, drawing string) {
	receiver := one.receiver
	receiver.aimMutex.Lock()
	defer receiver.aimMutex.Unlock()
	receiver.loadPlaces()
	if len(receiver.places) > 0 {
		data, _ := json.Marshal(map[string]any{"level": true, "cameras": receiver.places})
		positions = string(data)
	}
	data, _ := os.ReadFile(receiver.aimPath("drawing.json"))
	return positions, string(data)
}

// wanted is what should run now; nil for nothing.
func (one *Tracker) wanted() *trackerRun {
	one.mutex.Lock()
	defer one.mutex.Unlock()
	if one.recording != "" && time.Since(one.asked) > trackerPageGone {
		one.recording = ""
	}
	if one.settingUp != "" || !one.settings.On && one.recording == "" || !one.isSetUp() {
		return nil
	}
	positions, drawing := one.places()
	if positions == "" {
		return nil
	}
	return &trackerRun{one.game(), one.recording, positions, drawing}
}

// Run keeps the program running while it is turned on.
func (one *Tracker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if run := one.wanted(); run != nil {
			arguments, err := one.prepare(*run)
			if err == nil {
				output := &lastLine{news: one.heard}
				keepRunning(ctx, func() bool {
					now := one.wanted()
					return now != nil && *now == *run
				}, output, one.python(), arguments...)
				one.heard("")
				continue
			}
			one.heard(err.Error())
		}
		select {
		case <-ctx.Done():
		case <-one.wake:
		case <-time.After(2 * time.Second):
		}
	}
	one.setups.Wait()
}

// heard takes a line that the program wrote. When it is well it names the cameras that it follows, and nothing after.
func (one *Tracker) heard(line string) {
	one.mutex.Lock()
	defer one.mutex.Unlock()
	if one.problem = line; strings.HasPrefix(line, "Following ") {
		one.problem = ""
	}
}

func (one *Tracker) prepare(run trackerRun) ([]string, error) {
	if err := one.putFiles(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(one.folder, 0o755); err != nil {
		return nil, err
	}
	positions, drawing := filepath.Join(one.program, "positions.json"), filepath.Join(one.program, "drawing.json")
	if err := errors.Join(keepFile(positions, []byte(run.positions)),
		keepFile(drawing, []byte(run.drawing))); err != nil {
		return nil, err
	}
	arguments := []string{"-X", "utf8", "-u", filepath.Join(one.program, "program", "field_tracker.py"),
		"--until-input-ends", "--port", one.port, "--receiver", one.cameras, "--positions", positions,
		"--game", one.gamePath(run.game), "--runs", filepath.Join(one.folder, "runs")}
	if run.drawing != "" {
		arguments = append(arguments, "--map", drawing)
	}
	if run.recording != "" {
		arguments = append(arguments, "--recording", filepath.Join(one.receiver.Recorder.folder, run.recording))
	}
	return arguments, nil
}

type trackerStatus struct {
	SetUp     bool     `json:"set_up"`
	SettingUp string   `json:"setting_up"` // What it does now.
	On        bool     `json:"on"`
	Problem   string   `json:"problem"`
	Places    bool     `json:"places"`  // The cameras' places were measured and given.
	Drawing   bool     `json:"drawing"` // And the drawing of the field.
	Games     []string `json:"games"`
	Game      string   `json:"game"`
	Recording string   `json:"recording"`
}

func (one *Tracker) status() trackerStatus {
	positions, drawing := one.places()
	one.mutex.Lock()
	defer one.mutex.Unlock()
	one.asked = time.Now()
	return trackerStatus{one.isSetUp(), one.settingUp, one.settings.On, one.problem, positions != "", drawing != "",
		one.games(), one.game(), one.recording}
}

// trackerWish is what a person pressed on the page.
type trackerWish struct {
	SetUp     bool    `json:"set_up"`
	On        *bool   `json:"on"`
	Game      *string `json:"game"`
	Recording *string `json:"recording"` // "" for the live cameras.
}

// do does it.
func (one *Tracker) do(asked trackerWish) error {
	if asked.Recording != nil && *asked.Recording != "" {
		recorder := one.receiver.Recorder
		if recorder == nil {
			return errors.New("this program keeps no recordings")
		}
		if err := recorder.canBeFollowed(*asked.Recording); err != nil {
			return err
		}
	}
	one.mutex.Lock()
	defer one.mutex.Unlock()
	settings := one.settings
	if asked.On != nil {
		settings.On = *asked.On
	}
	if asked.Game != nil {
		if !slices.Contains(one.games(), *asked.Game) {
			return errors.New("there is no such game")
		}
		settings.Game = *asked.Game
	}
	if settings != one.settings {
		data, _ := json.MarshalIndent(settings, "", "  ")
		if err := os.MkdirAll(one.folder, 0o755); err != nil {
			return err
		}
		if err := keepFile(filepath.Join(one.folder, "settings.json"), data); err != nil {
			return err
		}
		one.settings = settings
	}
	if asked.Recording != nil {
		one.recording, one.asked = *asked.Recording, time.Now()
	}
	if asked.SetUp && one.settingUp == "" {
		one.settingUp, one.problem = "Looking for Python", ""
		one.setups.Go(func() {
			err := one.setUp(one.ctx)
			if err != nil {
				log.Printf("3D field: %v", err)
			}
			one.mutex.Lock()
			defer one.mutex.Unlock()
			if one.settingUp = ""; err != nil {
				one.problem = err.Error()
			}
		})
	}
	select {
	case one.wake <- struct{}{}:
	default:
	}
	return nil
}

// canBeFollowed says why a recording cannot be shown in 3D; nil when it can.
func (recorder *Recorder) canBeFollowed(id string) error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	switch recording := recorder.find(id); {
	case recording == nil:
		return errors.New("there is no such recording")
	case recording.GoingOn:
		return errors.New("it is still being recorded")
	}
	return nil
}

var trackerTypes = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json", ".bin": "application/octet-stream"}

// serve answers what is under /field3d, for this computer only: ServeHTTP lets no other here.
func (one *Tracker) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/field3d"), "/")
	give := func(data []byte, err error) {
		kind := trackerTypes[filepath.Ext(path)]
		if err != nil || kind == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(data)
	}
	if r.Method == http.MethodPost {
		// See takeReport.
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "send JSON with POST", http.StatusUnsupportedMediaType)
			return
		}
		switch path {
		case "do":
			var asked trackerWish
			if json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&asked) != nil {
				http.Error(w, "this is not JSON", http.StatusBadRequest)
				return
			}
			if err := one.do(asked); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			answerJson(w, http.StatusOK, one.status())
		case "name":
			one.ask(w, r, path)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "only GET and POST", http.StatusMethodNotAllowed)
		return
	}
	switch {
	case path == "":
		path = "field3d.html"
		give(tracker.Web.ReadFile("web/field3d.html"))
	case path == "status.json":
		answerJson(w, http.StatusOK, one.status())
	case path == "state", path == "game.json":
		one.ask(w, r, path)
	case strings.HasPrefix(path, "robots/"):
		name := strings.TrimPrefix(path, "robots/")
		if !robotFile.MatchString(name) {
			http.NotFound(w, r)
			return
		}
		give(os.ReadFile(filepath.Join(one.folder, "robots", name)))
	default:
		give(tracker.Web.ReadFile("web/" + path))
	}
}

// ask passes a request on to the running program.
func (one *Tracker) ask(w http.ResponseWriter, r *http.Request, path string) {
	request, err := http.NewRequestWithContext(r.Context(), r.Method, "http://127.0.0.1:"+one.port+"/"+path,
		io.LimitReader(r.Body, 1000))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	request.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	request.ContentLength = r.ContentLength
	response, err := followClient.Do(request)
	if err != nil {
		http.Error(w, "it does not run", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}
