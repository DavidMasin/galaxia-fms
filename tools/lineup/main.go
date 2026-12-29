// lineup measures how well films lie beside the robot's log, from the pictures themselves and not from the reckoning.
//
//	go run ./tools/lineup
//
// plays a short evening on this computer with the real FMS and the real camera program: a pretend robot turns a light on
// and off and says so on NetworkTables, and a pretend camera films that light. One film is ordinary, in one the robot's
// program starts again, and in one the camera drops out. It then says for each film, and for a smaller copy of it, by how
// many milliseconds it lies wrong beside the log. It needs Go and ffmpeg, and takes about two minutes.
//
//	go run ./tools/lineup -film front.mp4 -log field.wpilog -offset 3.2 -light NT:/Telemetry/Moment/Light
//
// does that for one film and one log that there are already.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DavidMasin/galaxia-fms/doglog/timing"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/DavidMasin/galaxia-fms/tools/lineup/lamp"
)

const (
	light = "/Pretend/Light"
	// Of the clocks, the film's pictures and the network on one computer, together.
	mostMs = 100
)

func main() {
	film := flag.String("film", "", "a film to measure, instead of playing the evening")
	logPath := flag.String("log", "", "the log beside it")
	offset := flag.Float64("offset", 0, "the film's offset in seconds, as DogLog has it")
	name := flag.String("light", "NT:"+light, "the yes or no in the log that the film shows as a light")
	keep := flag.String("keep", "", "a folder in which the evening's films and logs stay")
	flag.Parse()
	log.SetFlags(log.Ltime)
	if *film != "" {
		data, err := os.ReadFile(*logPath)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := measure(filepath.Base(*film), *film, data, *name, *offset); err != nil {
			log.Fatal(err)
		}
		return
	}
	folder := *keep
	if folder == "" {
		var err error
		if folder, err = os.MkdirTemp("", "galaxia-lineup-"); err != nil {
			log.Fatal(err)
		}
	}
	err := play(folder)
	if *keep == "" {
		_ = os.RemoveAll(folder)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func measure(title, film string, data []byte, name string, offset float64) (float64, error) {
	inFilm, err := changesInFilm(film)
	if err != nil {
		return 0, err
	}
	inLog, err := changesInLog(data, name)
	if err != nil {
		return 0, err
	}
	late, missing := errorsOf(inFilm, inLog, offset)
	if len(late) < 2 || missing > len(late)/4 {
		return 0, fmt.Errorf("%s: %d of %d changes of the light are not in the log near their moment", title, missing,
			len(inFilm))
	}
	worst := max(slices.Max(late), -slices.Min(late))
	log.Printf("%-34s offset %+8.3f s   %2d changes   %+4.0f ms in the middle   from %+4.0f to %+4.0f   %d not found",
		title, offset, len(late), middle(late), slices.Min(late), slices.Max(late), missing)
	return worst, nil
}

type evening struct {
	folder   string
	fms, eye string
	programs []*exec.Cmd
	lamp     *lamp.Lamp
	robot    *nt4.Server
	robotAt  string
	listener net.Listener
	running  *http.Server
}

func freePort() int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func play(folder string) error {
	e := &evening{folder: folder, lamp: lamp.New(), robotAt: fmt.Sprintf("localhost:%d", freePort())}
	defer func() {
		for _, program := range e.programs {
			_ = program.Process.Signal(os.Interrupt)
		}
		for _, program := range e.programs {
			_ = program.Wait()
		}
	}()
	if err := e.start(); err != nil {
		return err
	}
	if err := e.drive(); err != nil {
		return err
	}
	return e.compare()
}

func (e *evening) run(program string, arguments ...string) error {
	command := exec.Command(filepath.Join(e.folder, program), arguments...)
	command.Dir = e.folder
	output, err := os.Create(filepath.Join(e.folder, fmt.Sprintf("%s-%d.log", program, len(e.programs))))
	if err != nil {
		return err
	}
	command.Stdout, command.Stderr = output, output
	if err := command.Start(); err != nil {
		return err
	}
	e.programs = append(e.programs, command)
	return nil
}

func (e *evening) start() error {
	log.Print("Building the FMS and the camera program")
	built := make(chan error, 2)
	for name, source := range map[string]string{"galaxia-fms": ".", "galaxia-camera": "./cmd/galaxia-camera"} {
		go func() {
			said, err := exec.Command("go", "build", "-o", filepath.Join(e.folder, name), source).CombinedOutput()
			if err != nil {
				err = fmt.Errorf("%s was not built: %w: %s", name, err, said)
			}
			built <- err
		}()
	}
	if err := errors.Join(<-built, <-built); err != nil {
		return err
	}
	fmsPort, eyePort, pagePort := freePort(), freePort(), freePort()
	e.fms, e.eye = fmt.Sprintf("http://localhost:%d", fmsPort), fmt.Sprintf("http://localhost:%d", eyePort)
	camera, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go func() { _ = http.Serve(camera, e.lamp) }()
	settings, _ := json.Marshal(map[string]any{"id": "lineup", "name": "light", "set_up": true,
		"to": []string{fmt.Sprintf("127.0.0.1:%d", eyePort)}, "cameras": []any{map[string]any{"name": "light",
			"kind": "network", "id": fmt.Sprintf("http://%s/", camera.Addr()), "device": "A pretend camera", "on": true,
			"allowed": true}}})
	if err := os.MkdirAll(filepath.Join(e.folder, "camera"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(e.folder, "camera", "settings.json"), settings, 0o600); err != nil {
		return err
	}
	e.boot()
	if err := errors.Join(
		e.run("galaxia-fms", "-dev", "-no-window", "-port", fmt.Sprint(fmsPort), "-data", filepath.Join(e.folder, "fms")),
		e.run("galaxia-camera", "receive", "-folder", filepath.Join(e.folder, "pictures"), "-port", fmt.Sprint(eyePort),
			"-address", "127.0.0.1", "-fms", e.fms, "-phone-port", "0"),
		e.run("galaxia-camera", "run", "-settings", filepath.Join(e.folder, "camera"), "-page-port", fmt.Sprint(pagePort)),
	); err != nil {
		return err
	}
	if err := within(30*time.Second, "the FMS takes the robot's address", func() bool {
		return send("PATCH", e.fms+"/api/v1/robot/settings", map[string]any{"address": e.robotAt}) == nil
	}); err != nil {
		return err
	}
	if err := within(30*time.Second, "every enable is recorded", func() bool {
		return send("POST", e.eye+"/recordings/choices", map[string]any{"enables": true}) == nil
	}); err != nil {
		return err
	}
	return within(40*time.Second, "the robot is connected and the camera is live", func() bool {
		var robot struct {
			Connected bool  `json:"connected"`
			Enabled   *bool `json:"enabled"`
		}
		return get(e.fms+"/api/v1/robot", &robot) == nil && robot.Connected && robot.Enabled != nil && e.cameraIsLive()
	})
}

func (e *evening) cameraIsLive() bool {
	var status struct {
		Cameras []struct {
			Live  bool `json:"live"`
			Video bool `json:"video"`
		} `json:"cameras"`
	}
	return get(e.eye+"/status.json", &status) == nil && len(status.Cameras) == 1 && status.Cameras[0].Live &&
		status.Cameras[0].Video
}

// boot starts the robot's program, with a clock that begins now.
func (e *evening) boot() {
	if e.running != nil {
		_ = e.running.Close()
		e.robot.DropAll()
	}
	e.robot = nt4.NewServer()
	e.robot.Set("/FMSInfo/FMSControlWord", "int", "", int64(32))
	e.robot.Set(light, "boolean", "", false)
	e.lamp.Set(false)
	server := &http.Server{Addr: e.robotAt, Handler: e.robot}
	e.running = server
	go func() {
		for !errors.Is(server.ListenAndServe(), http.ErrServerClosed) {
			time.Sleep(50 * time.Millisecond)
		}
	}()
}

// enabled lets the robot be enabled for a time, and turns the light on and off meanwhile, never twice in the same rhythm.
func (e *evening) enabled(word int64, length time.Duration) {
	e.robot.Set("/FMSInfo/FMSControlWord", "int", "", word|32)
	end := time.Now().Add(length)
	for on := true; time.Now().Before(end); on = !on {
		e.robot.Set(light, "boolean", "", on)
		e.lamp.Set(on)
		time.Sleep(time.Second + time.Duration(rand.IntN(700))*time.Millisecond)
	}
}

func (e *evening) disabled(length time.Duration) {
	e.robot.Set("/FMSInfo/FMSControlWord", "int", "", int64(32))
	e.robot.Set(light, "boolean", "", false)
	e.lamp.Set(false)
	time.Sleep(length)
}

func (e *evening) drive() error {
	// The comparison of the clocks and the camera's own are better after some seconds, as on a real evening.
	time.Sleep(8 * time.Second)
	log.Print("The robot drives: autonomous, then driving")
	e.enabled(3, 4*time.Second)
	e.enabled(1, 6*time.Second)
	e.disabled(12 * time.Second)

	log.Print("The robot drives, and its program starts again in between")
	e.enabled(1, 6*time.Second)
	e.boot()
	time.Sleep(4500 * time.Millisecond)
	e.enabled(1, 6*time.Second)
	e.disabled(12 * time.Second)

	log.Print("The robot drives, and the camera drops out in between")
	e.enabled(1, 6*time.Second)
	e.lamp.Drop(1500 * time.Millisecond)
	e.enabled(1, 14*time.Second)
	e.disabled(9 * time.Second)
	return nil
}

type recording struct {
	Id        string   `json:"id"`
	GoingOn   bool     `json:"going_on"`
	RobotData bool     `json:"robot_data"`
	Robots    []string `json:"robots"`
	Cameras   []struct {
		File string `json:"file"`
	} `json:"cameras"`
}

func (e *evening) compare() error {
	var list struct {
		Recordings []recording `json:"recordings"`
	}
	if err := within(60*time.Second, "three recordings are finished and have the robot's values", func() bool {
		return get(e.eye+"/recordings.json", &list) == nil && len(list.Recordings) == 3 &&
			!slices.ContainsFunc(list.Recordings, func(one recording) bool { return one.GoingOn || !one.RobotData })
	}); err != nil {
		return err
	}
	slices.SortFunc(list.Recordings, func(a, b recording) int { return strings.Compare(a.Id, b.Id) })
	worst, films, restarted := 0.0, 0, false
	for i, one := range list.Recordings {
		var plan timing.Plan
		address := e.eye + "/recordings/" + url.PathEscape(one.Id)
		if err := get(address+"/timing.json", &plan); err != nil {
			return err
		}
		var joined bytes.Buffer
		if err := plan.Join(&joined, func(robot string) (io.ReadCloser, error) {
			answer, err := http.Get(e.fms + "/api/v1/robot/recordings/" + robot + "/log.wpilog")
			if err != nil {
				return nil, err
			}
			return answer.Body, nil
		}); err != nil {
			return err
		}
		logPath := filepath.Join(e.folder, fmt.Sprintf("%d-field.wpilog", i+1))
		if err := os.WriteFile(logPath, joined.Bytes(), 0o644); err != nil {
			return err
		}
		if start, err := timing.Start(bytes.NewReader(joined.Bytes())); err != nil || start != plan.ZeroUs {
			return fmt.Errorf("the joined log begins at %d and not at %d: %w", start, plan.ZeroUs, err)
		}
		for _, part := range plan.Parts {
			restarted = restarted || part.Restarted
		}
		log.Printf("Film %d: %d recordings of the robot in one log", i+1, len(plan.Parts))
		for _, camera := range one.Cameras {
			if camera.File == "" {
				continue
			}
			file, _ := url.PathUnescape(camera.File[strings.LastIndex(camera.File, "/")+1:])
			offset := plan.Film(file)
			film := filepath.Join(e.folder, "pictures", "recordings", one.Id, file)
			late, err := measure(file, film, joined.Bytes(), "NT:"+light, offset.Seconds)
			if err != nil {
				return err
			}
			log.Printf("    said to be within %d ms, sure: %t. %s", offset.WithinMs, offset.Sure, offset.Why)
			small := filepath.Join(e.folder, fmt.Sprintf("%d-small-%s", i+1, file))
			if said, err := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", film, "-vf", "scale=-2:480",
				"-fps_mode", "vfr", "-c:v", "libx264", "-preset", "veryfast", "-crf", "30", "-bf", "0", "-movflags",
				"+faststart", small).CombinedOutput(); err != nil {
				return fmt.Errorf("the smaller copy: %w: %s", err, said)
			}
			lateSmall, err := measure("  its smaller copy", small, joined.Bytes(), "NT:"+light, offset.Seconds)
			if err != nil {
				return err
			}
			worst, films = max(worst, late, lateSmall), films+1
		}
	}
	switch {
	case !restarted:
		return errors.New("the start of the robot's program in between was not noticed")
	case films < 4:
		return fmt.Errorf("there are %d films and not 4", films)
	case worst > mostMs || math.IsNaN(worst):
		return fmt.Errorf("a film lies wrong by %.0f ms; %d are allowed", worst, mostMs)
	}
	log.Printf("All %d films lie right, the worst change of the light is off by %.0f ms", films, worst)
	return nil
}

func within(limit time.Duration, what string, true func() bool) error {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if true() {
			return nil
		}
	}
	return fmt.Errorf("within %v it did not happen that %s", limit, what)
}

func get(address string, into any) error {
	answer, err := http.Get(address)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return errors.New(answer.Status)
	}
	return json.NewDecoder(answer.Body).Decode(into)
}

func send(method, address string, what any) error {
	data, _ := json.Marshal(what)
	request, err := http.NewRequest(method, address, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return errors.New(answer.Status)
	}
	return nil
}
