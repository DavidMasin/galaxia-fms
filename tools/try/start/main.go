// start-trying starts the unmerged work on one PC: Galaxia FMS, Galaxia Field with a pretend field, and a pretend robot
// with three pretend cameras. It installs nothing, and everything the programs keep is in the folder "data" beside it. It is only for the package to
// try, on a branch that is never merged.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const fms = "http://127.0.0.1:8080"

// ports are the ones the programs need, and whose they are.
var ports = []struct {
	port int
	name string
}{{8080, "Galaxia FMS"}, {8770, "Galaxia Field"}, {1883, "Galaxia FMS"}, {5810, "a robot simulation"}, {8791, "the camera program"}}

const manifest = `{"manifest":{"proto":1,"id":"goal","name":"Pretend goal","channels":[
	{"id":"line","dir":"in","type":"digital","name":"Start line"},
	{"id":"beam","dir":"in","type":"digital","name":"Beam in the goal"},
	{"id":"balls","dir":"in","type":"counter","name":"Balls"},
	{"id":"strip","dir":"out","type":"led_strip","name":"Light strip","pixels":30},
	{"id":"lamp","dir":"out","type":"relay","name":"Lamp"},
	{"id":"screen","dir":"out","type":"display","name":"Screen"}]}}`

const stopwatch = `{"id":"","name":"Line to goal","start":{"device":"goal","channel":"line"},
	"stop":{"device":"goal","channel":"beam"},"longestSec":60}`

func main() {
	noWindow := flag.Bool("no-window", false, "Do not open the programs' windows, for a test")
	flag.Parse()
	if err := run(*noWindow); err != nil {
		fmt.Printf("\nThis did not work: %v\nPress Enter to close.\n", err)
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}

func run(noWindow bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	folder := filepath.Dir(exe)
	data := filepath.Join(folder, "data")
	if err = os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	fmt.Println("Galaxia, NOT MERGED, only to try. A pretend field, robot and three cameras on this PC.")
	fmt.Println("Nothing is installed. What it keeps is in the folder data beside this program.")
	fmt.Println()
	input := bufio.NewReader(os.Stdin)
	for busy := busyPorts(); len(busy) > 0; busy = busyPorts() {
		fmt.Printf("Already running here: %s.\nClose its windows, wait a moment, and press Enter.\n", strings.Join(busy, ", "))
		if _, err = input.ReadString('\n'); err != nil {
			return errors.New("the ports are in use")
		}
	}

	var started []*exec.Cmd
	stop := func() {
		for _, command := range started {
			_ = command.Process.Kill()
		}
	}
	defer stop()
	start := func(name string, arguments ...string) (*exec.Cmd, error) {
		program := filepath.Join(folder, name)
		if runtime.GOOS == "windows" {
			program += ".exe"
		}
		if noWindow && name != "pretend-robot" && name != "galaxia-camera" {
			arguments = append(arguments, "-no-window")
		}
		command := exec.Command(program, arguments...)
		command.Dir = folder
		// The windows keep their browser data and keys under this folder, apart from an installed Galaxia's.
		command.Env = append(os.Environ(), "LOCALAPPDATA="+filepath.Join(data, "windows"),
			"APPDATA="+filepath.Join(data, "windows"))
		output, err := os.Create(filepath.Join(data, name+".out.log"))
		if err != nil {
			return nil, err
		}
		command.Stdout, command.Stderr = output, output
		if err = command.Start(); err != nil {
			return nil, fmt.Errorf("%s does not start: %w", name, err)
		}
		started = append(started, command)
		return command, nil
	}
	galaxia, err := start("galaxia-fms", "-dev", "-simulate-access-point", "-data", data)
	if err != nil {
		return err
	}
	closed := make(chan struct{})
	go func() {
		_ = galaxia.Wait()
		close(closed)
	}()
	if _, err = start("pretend-robot", "-listen", "127.0.0.1:5810", "-rest", "40s", "-logs", filepath.Join(data, "robot-logs")); err != nil {
		return err
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(300 * time.Millisecond) {
		if response, err := http.Get(fms + "/api/v1/games"); err == nil {
			response.Body.Close()
			break
		}
		select {
		case <-closed:
			return fmt.Errorf("Galaxia FMS closed at once: see %s", filepath.Join(data, "galaxia-fms.out.log"))
		default:
		}
		if time.Now().After(deadline) {
			return errors.New("Galaxia FMS does not answer after a minute")
		}
	}
	if err = prepare(filepath.Join(data, "prepared")); err != nil {
		fmt.Printf("The pretend goal and robot are not set up: %v\n", err)
	}
	if _, err = start("galaxia-field", "-simulate", "-profile", filepath.Join(data, "galaxia-field-simulated.yaml")); err != nil {
		return err
	}
	// Three cameras that are not there. It films none of this computer's own, and only this computer can open it.
	if _, err = start("galaxia-camera", "demo", "-cameras", "3", "-folder", filepath.Join(data, "cameras"),
		"-receive-options", "-address 127.0.0.1 -phone-port 0 -keep-gb 5 -fms "+fms+" -field-app http://127.0.0.1:8770"); err != nil {
		return err
	}
	fmt.Println("Ready. Galaxia FMS and Galaxia Field each have a window; Galaxia FMS is also at http://localhost:8080")
	fmt.Println("The films: http://localhost:8791/recordings/library . The robot is enabled by itself once a minute, and each time is filmed.")
	fmt.Println("Go on with what-to-try-first.md. To stop, close this window: that closes them all.")

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go openFilms(noWindow)
	go passes()
	go followMode()
	select {
	case <-closed:
	case <-signals:
	}
	return nil
}

func busyPorts() []string {
	var busy []string
	for _, wanted := range ports {
		// Something may listen on one address only, so asking for all of them is not enough on Windows.
		connection, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", wanted.port), 500*time.Millisecond)
		if err == nil {
			connection.Close()
		} else if listener, listenErr := net.Listen("tcp", fmt.Sprintf(":%d", wanted.port)); listenErr == nil {
			listener.Close()
			continue
		}
		busy = append(busy, fmt.Sprintf("%s (port %d)", wanted.name, wanted.port))
	}
	return busy
}

// prepare sets up the team, the pretend robot's address and the pretend goal, once: afterwards only the goal, which lives
// in the FMS's memory, is connected again.
func prepare(mark string) error {
	if err := send(http.MethodPost, "/setup/devices/virtual/create", manifest); err != nil {
		return err
	}
	if _, err := os.Stat(mark); err == nil {
		return nil
	}
	response, err := http.PostForm(fms+"/setup/teams", url.Values{"teamNumbers": {"5987"}})
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode >= 400 {
		return fmt.Errorf("the team: %s", response.Status)
	}
	for _, step := range [][3]string{
		{http.MethodPost, "/api/v1/devices/goal/approve", "{}"},
		{http.MethodPost, "/api/v1/bench/stopwatches", stopwatch},
		{http.MethodPatch, "/api/v1/robot/settings",
			`{"team":5987,"address":"localhost:5810","pins":["/Robot/Arm/Angle","/Robot/Arm/Goal"]}`},
		{http.MethodPost, "/api/v1/batteries", `{"name":"Seven"}`},
		{http.MethodPost, "/api/v1/batteries", `{"name":"Eight"}`},
		{http.MethodPost, "/api/v1/batteries", `{"name":"Nine"}`},
		{http.MethodPost, "/api/v1/batteries/current", `{"battery":"1"}`},
	} {
		if err = send(step[0], step[1], step[2]); err != nil {
			return err
		}
	}
	return os.WriteFile(mark, nil, 0o644)
}

// followMode tells Galaxia FMS who holds the robots. The field app does it on a real field, and not from a pretend one.
func followMode() {
	for last := (*bool)(nil); ; time.Sleep(time.Second) {
		response, err := http.Get("http://127.0.0.1:8770/api/state")
		if err != nil {
			continue
		}
		var state struct {
			Mode  string
			Modes []struct {
				Id                      string
				DriverStationsInControl bool
				UsesFms                 bool
			}
		}
		err = json.NewDecoder(response.Body).Decode(&state)
		response.Body.Close()
		if err != nil {
			continue
		}
		for _, mode := range state.Modes {
			control := mode.DriverStationsInControl || !mode.UsesFms
			if mode.Id != state.Mode || last != nil && *last == control {
				continue
			}
			if send(http.MethodPost, "/setup/field/driver_station_control", fmt.Sprintf(`{"enabled":%t}`, control)) == nil {
				last = &control
			}
		}
	}
}

// passes lets a pretend robot cross the start line and score, again and again, a little faster or slower each time.
func passes() {
	set := func(channel string, value int) {
		_ = send(http.MethodPost, "/setup/devices/virtual/goal/input", fmt.Sprintf(`{"channel":%q,"value":%d}`, channel, value))
	}
	for {
		set("line", 1)
		time.Sleep(500 * time.Millisecond)
		set("line", 0)
		time.Sleep(1500*time.Millisecond + rand.N(1200*time.Millisecond))
		set("beam", 1)
		_ = send(http.MethodPost, "/setup/devices/virtual/goal/input", `{"channel":"balls","add":1}`)
		time.Sleep(300 * time.Millisecond)
		set("beam", 0)
		time.Sleep(6 * time.Second)
	}
}

// client does not follow the way to the sign-in page: with accounts made, each pass would count there as a wrong password.
var client = http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func send(method, path, body string) error {
	request, err := http.NewRequest(method, fms+path, bytes.NewBufferString(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 300 {
		return nil
	}
	text, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	var problem struct{ Error string }
	if json.Unmarshal(text, &problem) == nil && problem.Error != "" {
		return fmt.Errorf("%s: %s", path, problem.Error)
	}
	return fmt.Errorf("%s: %s", path, response.Status)
}

// openFilms opens the page of the films, which is what this package is for, once the first one is there.
func openFilms(noWindow bool) {
	for ; ; time.Sleep(time.Second) {
		response, err := http.Get("http://127.0.0.1:8791/recordings.json")
		if err != nil {
			continue
		}
		var list struct {
			Recordings []struct {
				GoingOn bool `json:"going_on"`
			}
		}
		err = json.NewDecoder(response.Body).Decode(&list)
		response.Body.Close()
		if err != nil || len(list.Recordings) == 0 || list.Recordings[len(list.Recordings)-1].GoingOn {
			continue
		}
		if fmt.Println("The first film is there."); !noWindow && runtime.GOOS == "windows" {
			_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://localhost:8791/recordings/library").Start()
		}
		return
	}
}
