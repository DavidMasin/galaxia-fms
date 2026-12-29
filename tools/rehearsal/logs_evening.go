// The evening of enables, which is what an evening of programming is: the robot is enabled again and again, three cameras
// film each time, and every log goes to the team's own storage with its films and is registered in DogLog's Cloud. In the
// middle of it the driver station PC loses its power, the internet goes, DogLog's key is changed, and somebody goes live:
//
//	sudo go run ./tools/rehearsal -logs               (a short evening of eight enables)
//	sudo go run ./tools/rehearsal -logs -enables 40   (a whole one)
//
// Like the other evenings on a network (evening.go) it needs Linux and root, and nothing leaves the computer: the Cloud,
// the storage and the stream are pretended. It needs ffmpeg for the cameras.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The programs of the evening of enables.
var logsEveningPrograms = []string{".", "./cmd/galaxia-field", "./cmd/galaxia-ds", "./cmd/galaxia-camera"}

const (
	filmingCameras = 3
	// Less than five seconds after the last one, an enable goes on in the same film.
	betweenEnables = 8 * time.Second
	// The film begins before the enable, and the robot's values are asked for some seconds after it.
	filmsWithin = 90 * time.Second
	// The robot shows this value for a moment in each enable, so that somebody can find the moment in log and film. Its name
	// is as DogLog's library publishes one.
	flashValue = "/Telemetry/Flash"
)

// enabled is one time the robot was enabled, as the driver knows it.
type enabled struct {
	begin, end time.Time
	flash      time.Time // When it showed the value that is looked for in log and film.
	what       string    // What else went on, for whoever reads that something is missing.
	broken     bool      // The driver station PC was off for a part of it.
}

type logsEvening struct {
	*teamEvening
	count   int
	token   string // The camera program's.
	live    atomic.Bool
	enables []enabled
	before  int              // How many of them were before DogLog was set up.
	cloud   *pretendInternet // Nil while the programs have no DogLog.
}

func playLogsEvening(count int) func(repository, programs string, out io.Writer) ([]finding, error) {
	return func(repository, programs string, out io.Writer) (findings []finding, err error) {
		if runtime.GOOS != "linux" || os.Geteuid() != 0 {
			return nil, errNoNetwork
		}
		if _, err = exec.LookPath("ffmpeg"); err != nil {
			return nil, errors.New("the evening of enables needs ffmpeg, for its cameras")
		}
		folder, err := os.MkdirTemp("", "galaxia-logs-evening-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(folder)
		plugged, err := newWiring(folder)
		if err != nil {
			return nil, err
		}
		defer plugged.close()
		e := &logsEvening{count: count, teamEvening: &teamEvening{evening: &evening{programs: programs, rehearsal: &rehearsal{
			out: out, boards: map[string]*board{}, robots: map[string]*robot{}, live: map[string]int{},
		}}}}
		for i, one := range []struct {
			to        **computer
			name      string
			addresses []string
		}{
			{&e.field, "field", []string{fieldAddress, "192.168.69.5"}},
			{&e.radio, "radio", []string{"192.168.69.1"}},
			{&e.robot, "robot", []string{robotAddress}},
			{&e.station, "station", []string{"10.0.100.20", "10.99.91.20"}},
			{&e.laptop, "laptop", []string{"10.0.100.60"}},
			{&e.visitor, "visitor", []string{"10.0.100.70"}},
		} {
			if *one.to, err = plugged.add(one.name, byte(i+1), one.addresses...); err != nil {
				return nil, err
			}
		}
		for _, one := range []*computer{e.field, e.laptop, e.visitor} {
			if err = ip("-n", one.name, "route", "del", "10.99.0.0/16"); err != nil {
				return nil, err
			}
		}
		e.fms = &fms{
			binary: filepath.Join(programs, "galaxia-fms"), folder: filepath.Join(e.field.folder, "galaxia"), httpPort: 8080,
			mqttPort: 1883, on: e.field, program: program{output: new(logBuffer)},
		}
		if err = os.Mkdir(e.fms.folder, 0o755); err != nil {
			return nil, err
		}
		if err = errors.Join(e.fms.makeFolder(repository), e.fms.makeTeam()); err != nil {
			return nil, err
		}
		defer func() {
			if e.code != nil {
				e.code.end()
			}
			e.close()
		}()
		defer func() {
			findings = e.findings
			if stop := recover(); stop != nil {
				if _, ours := stop.(given); !ours {
					panic(stop)
				}
				e.check("the evening comes to its end", func() error { return errors.New("it had to stop here") })
				findings = e.findings
				for name, one := range e.running() {
					fmt.Fprintf(out, "\nThe last lines of the %s:\n%s\n", name, lastLines(one.output.String(), 15))
				}
			}
		}()
		e.switchOn()
		e.reachRobot()
		e.camerasOn()
		e.connect()
		e.allEnables()
		e.everyFilm()
		e.inTheCloud()
		e.blurred()
		e.lookBack()
		e.deleteOne()
		e.withoutBlur()
		e.everythingThere()
		return e.findings, nil
	}
}

// The driver station PC

func (e *logsEvening) atCameras() *phone { return e.here(e.station, cameraPort) }

func (e *logsEvening) filmsFolder() string { return filepath.Join(e.station.folder, "field-cameras") }

func (e *logsEvening) startCameras() error {
	return e.start(&e.camera, e.station, "galaxia-camera", "demo", "-cameras", strconv.Itoa(filmingCameras),
		"-folder", e.filmsFolder(),
		"-receive-options", "-phone-port 0 -fms "+e.fms.address()+" -fms-token "+e.token)
}

func (e *logsEvening) camerasLive() error {
	return within(30*time.Second, func() error {
		if err := e.camera.ended(); err != nil {
			return err
		}
		status, err := e.atCameras().get("/cameras.json")
		if err != nil {
			return err
		}
		live := 0
		for _, one := range list(status["cameras"]) {
			if at(one, "live") == true {
				live++
			}
		}
		if live < filmingCameras {
			return fmt.Errorf("%d cameras are live: %v", live, status)
		}
		return nil
	})
}

func (e *logsEvening) camerasOn() {
	e.begin("The driver station PC, with three cameras")
	e.must("Galaxia reads the robot", says(e.programmer, "/api/v1/robot", true, 30*time.Second, "connected"))
	e.code.now().Set(flashValue, "boolean", "", false)
	e.must("a pretended stream program answers there", func() error {
		return e.station.listen(streamPort, func(listener net.Listener) {
			_ = http.Serve(listener, http.HandlerFunc(e.pretendStream))
		})
	})
	e.must("the camera program starts with a token of its own, and its cameras are live", func() (err error) {
		if e.token, err = e.makeToken("Cameras", model.RoleProgrammer); err != nil {
			return err
		}
		if err = os.Setenv("GALAXIA_DOGLOG_API", fmt.Sprintf("http://127.0.0.1:%d", cloudPort)); err != nil {
			return err
		}
		return errors.Join(e.startCameras(), e.camerasLive())
	})
	e.check("it records every enable from the start, without anybody choosing that", func() error {
		return says(e.atCameras(), "/recordings.json", true, 0, "choices", "enables")()
	})
	e.must("every enable is recorded", func() error {
		_, err := e.atCameras().post("/recordings/choices", object{"enables": true})
		time.Sleep(4 * time.Second) // The choice is looked at every two, and a film needs three before its enable.
		return errors.Join(err, says(e.atCameras(), "/recordings.json", "", 15*time.Second, "enables_problem")())
	})
}

// pretendStream answers as galaxia-stream does, as far as others ask it.
func (e *logsEvening) pretendStream(w http.ResponseWriter, _ *http.Request) {
	live := e.live.Load()
	health := object{"seconds": 0, "kbps": 0, "dropped_percent": 0, "slow_percent": 0, "cpu_percent": 9, "verdict": ""}
	if live {
		health = object{
			"seconds": 60, "kbps": 6000, "dropped_percent": 0, "slow_percent": 0, "cpu_percent": 20, "verdict": "good",
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(object{
		"obs": object{"connected": true, "installed": true, "streaming": live}, "health": health,
	})
}

// The enables

func (e *logsEvening) enable(what string, meanwhile func() error) error {
	one := enabled{begin: time.Now(), what: what}
	e.code.becomes(autoWord)
	time.Sleep(time.Second)
	one.flash = time.Now()
	e.code.now().Set(flashValue, "boolean", "", true)
	time.Sleep(200 * time.Millisecond)
	e.code.now().Set(flashValue, "boolean", "", false)
	var err error
	if meanwhile != nil {
		one.broken = true
		err = meanwhile()
	}
	e.code.becomes(teleopWord)
	time.Sleep(1800 * time.Millisecond)
	e.code.becomes(disabledWord)
	one.end = time.Now()
	e.enables = append(e.enables, one)
	time.Sleep(betweenEnables)
	return err
}

func (e *logsEvening) someEnables(count int, what string) func() error {
	return func() error {
		for range count {
			if err := e.enable(what, nil); err != nil {
				return err
			}
		}
		return errors.Join(e.camera.ended(), e.fms.ended())
	}
}

func (e *logsEvening) allEnables() {
	part := max(1, e.count/5)
	e.begin(fmt.Sprintf("The robot is enabled %d times", 5*part+1))
	e.must("with everything well", e.someEnables(part, "all well"))
	e.check("while the driver station PC loses its power and comes back", func() error {
		return e.enable("the camera program was killed and started again", func() error {
			e.camera.kill()
			return errors.Join(e.startCameras(), e.camerasLive())
		})
	})
	e.check("after that", e.someEnables(part, "after the power cut"))
	e.internet(false)
	e.check("while there is no internet", e.someEnables(part, "no internet"))
	e.internet(true)
	if e.cloud != nil {
		e.check("DogLog's key is changed, and one of its answers is lost", func() error {
			return errors.Join(e.cloud.newKey(), e.cloud.stumble())
		})
	}
	e.check("with the old key refused", e.someEnables(part, "DogLog's key was changed"))
	e.live.Store(true)
	e.cloud.streamBegins()
	e.check("while a stream is live", e.someEnables(part, "a stream was live"))
	e.check("nothing big is sent while the stream is live", e.cloud.streamUndisturbed)
	e.live.Store(false)
}

func (e *logsEvening) internet(there bool) {
	if e.cloud != nil {
		e.cloud.there.Store(there)
	}
}

// What came of them

// film is a recording as the camera program tells it.
type film struct {
	Id      string    `json:"id"`
	Kind    string    `json:"kind"`
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"`
	GoingOn bool      `json:"going_on"`
	Robots  []string  `json:"robots"`
	Cameras []struct {
		Name     string  `json:"name"`
		File     string  `json:"file"`
		Bytes    int64   `json:"bytes"`
		StartsAt float64 `json:"starts_at"`
		Seconds  float64 `json:"seconds"`
		Problem  string  `json:"problem"`
	} `json:"cameras"`
	DogLog struct {
		State   string `json:"state"`
		Run     string `json:"run"`
		Problem string `json:"problem"`
	} `json:"doglog"`
}

func (one film) end() time.Time {
	return one.Started.Add(time.Duration(one.Seconds * float64(time.Second)))
}

func (e *logsEvening) films() ([]film, error) {
	data, err := e.atCameras().fetch("/recordings.json")
	if err != nil {
		return nil, err
	}
	var answer struct {
		Recordings []film `json:"recordings"`
	}
	if err = json.Unmarshal(data, &answer); err != nil {
		return nil, err
	}
	films := slices.DeleteFunc(answer.Recordings, func(one film) bool { return one.Kind != "enable" })
	slices.SortFunc(films, func(a, b film) int { return a.Started.Compare(b.Started) })
	return films, nil
}

// of gives the films of one enable: those that were running at some moment of it.
func (one enabled) of(films []film) (found []film) {
	for _, film := range films {
		if film.Started.Before(one.end) && film.end().After(one.begin) {
			found = append(found, film)
		}
	}
	return found
}

func (e *logsEvening) eachEnable(ask func(one enabled, films []film) error) func() error {
	return func() error {
		films, err := e.films()
		if err != nil {
			return err
		}
		var problems []error
		for i, one := range e.enables {
			if err := ask(one, one.of(films)); err != nil {
				problems = append(problems, fmt.Errorf("enable %d (%s): %w", i+1, one.what, err))
			}
		}
		return errors.Join(problems...)
	}
}

func (e *logsEvening) everyFilm() {
	e.begin("Every enable has its films and its log on the driver station PC")
	e.check("the last film is finished, and has its robot recordings", func() error {
		return within(filmsWithin, func() error {
			films, err := e.films()
			if err != nil {
				return err
			}
			for _, one := range films {
				if one.GoingOn || len(one.Robots) == 0 {
					return fmt.Errorf("%s goes on: %v, robot recordings: %v", one.Id, one.GoingOn, one.Robots)
				}
			}
			return nil
		})
	})
	e.check("one recording for each enable, and none that nobody enabled", func() error {
		films, err := e.films()
		if err != nil {
			return err
		}
		claimed := map[string]int{}
		problems := []error{e.eachEnable(func(one enabled, films []film) error {
			for _, film := range films {
				claimed[film.Id]++
			}
			if len(films) == 1 || one.broken && len(films) == 2 {
				return nil
			}
			return fmt.Errorf("it has %d recordings", len(films))
		})()}
		for _, one := range films {
			if claimed[one.Id] != 1 {
				problems = append(problems, fmt.Errorf("recording %s has %d enables", one.Id, claimed[one.Id]))
			}
		}
		return errors.Join(problems...)
	})
	e.check("each has the film of every camera, from before the enable to after it", e.eachEnable(
		func(one enabled, films []film) error {
			if one.broken {
				return nil // Looked at below.
			}
			for _, film := range films {
				return film.whole(one)
			}
			return nil
		}))
	e.check("of the one with the power cut, what was filmed before and after it is there", e.eachEnable(
		func(one enabled, films []film) error {
			if !one.broken {
				return nil
			}
			for _, film := range films {
				for _, camera := range film.Cameras {
					if camera.File == "" || camera.Seconds <= 0 {
						return fmt.Errorf("%s in %s: %v", camera.Name, film.Id, camera)
					}
				}
			}
			if len(films) < 2 {
				return fmt.Errorf("there are only %d recordings of it", len(films))
			}
			return nil
		}))
	e.check("every film can be played to its end", e.playFilms)
	e.check("each has a log with the robot's enable in it", e.eachEnable(func(one enabled, films []film) error {
		for _, film := range films {
			for _, id := range film.Robots {
				if err := e.robotRecordingOf(one, id); err != nil {
					return fmt.Errorf("robot recording %s: %w", id, err)
				}
			}
		}
		return nil
	}))
}

// whole says whether every camera filmed all of an enable.
func (one film) whole(robot enabled) error {
	cameras := map[string]bool{}
	for _, camera := range one.Cameras {
		begin := one.Started.Add(time.Duration(camera.StartsAt * float64(time.Second)))
		end := begin.Add(time.Duration(camera.Seconds * float64(time.Second)))
		if camera.File != "" && begin.Before(robot.begin) && end.After(robot.end) {
			cameras[camera.Name] = true
		}
	}
	if len(cameras) != filmingCameras {
		return fmt.Errorf("%s has all of it from %d cameras: %+v", one.Id, len(cameras), one.Cameras)
	}
	return nil
}

func (e *logsEvening) robotRecordingOf(one enabled, id string) error {
	about, err := e.programmer.get("/api/v1/robot/recordings/" + id)
	if err != nil {
		return err
	}
	begin, err := time.Parse(time.RFC3339Nano, fmt.Sprint(about["started"]))
	if err != nil {
		return err
	}
	if off := begin.Sub(one.begin).Seconds(); math.Abs(off) > 5 {
		return fmt.Errorf("it begins %.1f s after the enable", off)
	}
	response, err := e.programmer.request("/api/v1/robot/recordings/" + id + "/log.wpilog")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	log, err := io.ReadAll(response.Body)
	if err == nil && (!strings.HasPrefix(string(log), "WPILOG") || !strings.Contains(string(log), "Flash")) {
		err = fmt.Errorf("the log is %s, %d bytes, or has no %s", response.Status, len(log), flashValue)
	}
	return err
}

// playFilms reads every picture of every film, a few at a time.
func (e *logsEvening) playFilms() error {
	paths, err := filepath.Glob(filepath.Join(e.filmsFolder(), "recordings", "*", "*.mp4"))
	if err != nil {
		return err
	}
	if len(paths) < filmingCameras*len(e.enables) {
		return fmt.Errorf("there are only %d films", len(paths))
	}
	problems := make([]error, len(paths))
	var playing sync.WaitGroup
	free := make(chan struct{}, runtime.NumCPU())
	for i, path := range paths {
		playing.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			output, err := exec.Command("ffmpeg", "-v", "error", "-threads", "1", "-i", path, "-f", "null", "-").CombinedOutput()
			if err != nil || len(output) > 0 {
				problems[i] = fmt.Errorf("%s: %v: %.300s", strings.TrimPrefix(path, e.filmsFolder()), err, output)
			}
		})
	}
	playing.Wait()
	return errors.Join(problems...)
}

// lookBack opens the pages of the viewer, as the driver station app shows them.
func (e *logsEvening) lookBack() {
	e.begin("Looking back")
	films, err := e.films()
	if err != nil || len(films) == 0 {
		e.check("there is something to look at", func() error { return errors.Join(err, errors.New("no recording")) })
		return
	}
	last := films[len(films)-1]
	for _, page := range []struct{ what, path string }{
		{"the last recording beside the robot's values", "/recordings/review?id=" + url.QueryEscape(last.Id)},
		{"the library", "/recordings/library"},
		{"the last recording in the grid", "/recordings/grid?id=" + url.QueryEscape(last.Id)},
		{"the grid live", "/recordings/grid?live=1"},
		{"opening a log file", "/recordings/open"},
		{"the evening's timeline", "/recordings/timeline.json"},
	} {
		if e.missing(page.path) {
			e.notYet(page.what + " (" + page.path + ")")
			continue
		}
		e.check(page.what+" opens on the driver station PC", func() error {
			response, err := e.atCameras().request(page.path)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err == nil && (response.StatusCode != http.StatusOK || len(body) < 50) {
				err = fmt.Errorf("%s: %.200s", response.Status, body)
			}
			return err
		})
		e.check("and not on another computer", func() error {
			outside := &phone{fms: e.fms, from: e.visitor, at: e.station.ip + ":" + strconv.Itoa(cameraPort)}
			response, err := outside.request(page.path)
			if err != nil {
				return nil // The demo listens on this computer only.
			}
			defer response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return errors.New("it opens")
			}
			return nil
		})
	}
	e.check("a film gives the browser any part of itself", func() error {
		request, err := http.NewRequest("GET", "http://"+e.atCameras().address()+last.Cameras[0].File, nil)
		if err != nil {
			return err
		}
		request.Header.Set("Range", "bytes=1000-1999")
		response, err := e.station.client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if part, err := io.ReadAll(response.Body); err != nil || response.StatusCode != http.StatusPartialContent || len(part) != 1000 {
			return fmt.Errorf("%s with %d bytes: %v", response.Status, len(part), err)
		}
		return nil
	})
}

func (e *logsEvening) missing(path string) bool {
	response, err := e.atCameras().request(path)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusNotFound
}

// notYet says that a part is in none of these programs, which is neither good nor a fault.
func (e *logsEvening) notYet(what string) {
	fmt.Fprintf(e.out, "  --   not in these programs: %s\n", what)
}

func (e *logsEvening) everythingThere() {
	e.begin("The end of the evening")
	for name, one := range e.running() {
		e.check("the "+name+" is still there and wrote of no crash", func() error {
			return errors.Join(one.ended(), one.crashed())
		})
	}
}
