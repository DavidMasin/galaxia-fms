package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The computers of a field, for the camera programs.
const (
	driverStation = "ds"
	fieldComputer = "field"
	otherComputer = "other"
)

var computers = []string{driverStation, fieldComputer, otherComputer}

// usualAddresses are the addresses that the field's computers have.
var usualAddresses = map[string]string{"10.0.100.20": driverStation, "10.0.100.5": fieldComputer}

// choices are what a person chooses in the window.
type choices struct {
	Computer string `json:"computer"`
	Token    string `json:"token"` // Of the FMS, or "" to leave it as it is.
}

func (chosen choices) check() error {
	if !slices.Contains(computers, chosen.Computer) {
		return errors.New("choose which computer this is")
	}
	if chosen.Token != "" && (chosen.Computer != driverStation || strings.ContainsFunc(chosen.Token, func(r rune) bool {
		return r <= ' ' || r > '~'
	})) {
		return errors.New("the FMS token does not read: copy it from the FMS again, without spaces")
	}
	return nil
}

// arguments are those of start-receiver.bat, start-camera.bat, and a double click on galaxia-camera.exe.
func (chosen choices) arguments() []string {
	arguments := []string{"start", "-hidden"}
	switch chosen.Computer {
	case driverStation:
		arguments = append(arguments, "-receive")
	case fieldComputer:
		arguments = append(arguments, "-name", "field-pc", "-cameras", "all")
	}
	return arguments
}

// outcome is what the window says in the end.
type outcome struct {
	Text    string `json:"text"`
	Warning string `json:"warning"`
	Code    string `json:"code"` // To compare on the driver station computer.
	Page    string `json:"page"`
}

// Job is one installation.
type Job struct {
	Programs string // Where the folder goes that this program carries.
	settings string // Of the camera program, which keeps its installed copy there too.
	archive  *zip.Reader

	mutex sync.Mutex
	step  string
	done  *outcome
}

var (
	setupPage   = "http://localhost:" + strconv.Itoa(camera.AgentPort)
	camerasPage = "http://localhost:" + strconv.Itoa(camera.DefaultPort)
	// Longer than Windows leaves its question about the firewall open.
	client = &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{DisableKeepAlives: true}}
)

func (job *Job) say(step string) {
	job.mutex.Lock()
	defer job.mutex.Unlock()
	job.step = step
}

// installed is the copy that runs, which galaxia-camera makes of itself.
func (job *Job) installed() string {
	return filepath.Join(job.settings, "program", "galaxia-camera.exe")
}

func (job *Job) run(chosen choices) error {
	if err := chosen.check(); err != nil {
		return err
	}
	if open := job.strangers(); len(open) > 0 {
		return fmt.Errorf("an older camera program runs from %s: close its window first", strings.Join(open, " and "))
	}
	job.say("Unpacking the camera programs")
	if err := unpack(job.archive, job.Programs); err != nil {
		return fmt.Errorf("the camera programs could not be unpacked: %w", err)
	}
	job.say("Starting the camera program")
	if err := start(filepath.Join(job.Programs, "galaxia-camera.exe"), chosen.arguments()...); err != nil {
		return err
	}
	if chosen.Token != "" {
		job.say("Giving it the FMS token")
		if err := job.giveToken(chosen.Token); err != nil {
			return fmt.Errorf("the FMS token could not be saved: %w", err)
		}
	}
	state, err := readState()
	if err != nil {
		return err
	}
	done := &outcome{Page: setupPage}
	receive := chosen.Computer == driverStation
	if receive {
		done.Page = camerasPage
		job.say("Windows asks for permission to let the cameras in: press Yes. If you do not see the question, " +
			"look for a flashing shield in the taskbar")
	}
	if receive || state.Receive {
		if err := tell(map[string]bool{"receive": receive}); err != nil {
			done.Warning = sentence(err.Error()) + " Until then only the cameras of this computer are shown. Press Try again " +
				"and answer Windows' question with Yes."
		}
	}
	if err := makeShortcuts(job, receive); err != nil {
		done.Warning = strings.TrimSpace(done.Warning + " The shortcuts could not be made: " + sentence(err.Error()))
	}
	switch {
	case receive:
		done.Text = "The camera program runs and starts with Windows. Now run this setup program on the field computer."
	default:
		done.Text = "The camera program runs and starts with Windows."
		// It needs no letting in where it was let in before.
		if state, err = readState(); err == nil && !state.Reached {
			done.Code = state.Code
		}
	}
	job.mutex.Lock()
	defer job.mutex.Unlock()
	job.done = done
	return nil
}

// unpack puts the files in the folder. What else is there stays: measuring the cameras' places leaves its files there.
func unpack(archive *zip.Reader, folder string) error {
	for _, file := range archive.File {
		name, inside := strings.CutPrefix(file.Name, "galaxia-cameras/")
		if !inside || !filepath.IsLocal(filepath.FromSlash(path.Clean(name))) {
			return fmt.Errorf("%s does not belong there", file.Name)
		}
		if name == "" || file.FileInfo().IsDir() {
			continue
		}
		if err := unpackFile(file, filepath.Join(folder, filepath.FromSlash(name))); err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(file *zip.File, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	return write(to, 0o755, in)
}

// write puts a file in its place only when it is whole.
func write(to string, mode os.FileMode, from io.Reader) error {
	out, err := os.OpenFile(to+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, from)
	if err = errors.Join(err, out.Close()); err != nil {
		_ = os.Remove(to + ".new")
		return err
	}
	// A virus scanner can hold a program that was there for a moment.
	for range 20 {
		if err = os.Rename(to+".new", to); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// start has the camera program start itself without a window. What it says is the reason when it does not.
func start(program string, arguments ...string) error {
	command := exec.Command(program, arguments...)
	camera.HideWindow(command)
	output, err := command.CombinedOutput()
	if err != nil {
		said := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(output)), "Press Enter to close this window."))
		return fmt.Errorf("the camera program did not start: %w. %s", err, said)
	}
	return nil
}

// state is what this program needs of the setup page's state.json.
type state struct {
	Program bool   `json:"galaxia_camera"`
	Receive bool   `json:"receive"`
	Reached bool   `json:"reached"`
	Code    string `json:"code"`
}

func readState() (state, error) {
	var now state
	response, err := client.Get(setupPage + "/state.json")
	if err != nil {
		return now, fmt.Errorf("the camera program does not answer: %w", err)
	}
	defer response.Body.Close()
	if err = json.NewDecoder(response.Body).Decode(&now); err != nil || !now.Program {
		return now, errors.New("another program answers in place of the camera program")
	}
	return now, nil
}

func tell(what any) error {
	body, err := json.Marshal(what)
	if err != nil {
		return err
	}
	response, err := client.Post(setupPage+"/do", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		text, _ := io.ReadAll(io.LimitReader(response.Body, 500))
		return errors.New(strings.TrimSpace(string(text)))
	}
	return nil
}

// giveToken puts the FMS's token among the receiver's options. The settings are changed while the program is ended, as it
// would write its own over them otherwise.
func (job *Job) giveToken(token string) error {
	if err := tell(map[string]bool{"quit": true}); err != nil {
		return err
	}
	// The cameras page is a program of its own and ends after the setup page; the next one needs its port.
	for tries := 0; listens(setupPage) || listens(camerasPage); tries++ {
		if tries > 60 {
			return errors.New("the camera program does not end. Restart the computer and run this again")
		}
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(time.Second)
	changed := setToken(filepath.Join(job.settings, "settings.json"), token)
	// Also when that failed: the cameras ran before and have to run now.
	return errors.Join(changed, start(job.installed(), "start", "-hidden"))
}

func listens(page string) bool {
	connection, err := net.DialTimeout("tcp", strings.TrimPrefix(page, "http://"), time.Second)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

const (
	tokenOption = "-fms-token"
	optionsKey  = "receive_options"
)

// setToken changes that option in the camera program's settings and nothing else, also not what this program does not know.
func setToken(file, token string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	settings := map[string]json.RawMessage{}
	var before []string
	if err = json.Unmarshal(data, &settings); err != nil {
		return err
	}
	if raw := settings[optionsKey]; raw != nil {
		if err = json.Unmarshal(raw, &before); err != nil {
			return err
		}
	}
	options := []string{}
	for i := 0; i < len(before); i++ {
		name, _, joined := strings.Cut(strings.Replace(before[i], "--", "-", 1), "=")
		if name != tokenOption {
			options = append(options, before[i])
		} else if !joined {
			i++ // Its value.
		}
	}
	if settings[optionsKey], err = json.Marshal(append(options, tokenOption, token)); err != nil {
		return err
	}
	if data, err = json.MarshalIndent(settings, "", "  "); err != nil {
		return err
	}
	return write(file, 0o600, bytes.NewReader(data))
}

// before says which computer this was set up as, or "".
func (job *Job) before() string {
	data, err := os.ReadFile(filepath.Join(job.settings, "settings.json"))
	var settings struct {
		Name    string `json:"name"`
		SetUp   bool   `json:"set_up"`
		Receive bool   `json:"receive"`
	}
	switch {
	case err != nil || json.Unmarshal(data, &settings) != nil:
		return ""
	case settings.Receive:
		return driverStation
	case settings.SetUp && settings.Name == "field-pc":
		return fieldComputer
	case settings.SetUp:
		return otherComputer
	}
	return ""
}

// byAddress says which computer of the field has this one's address, or "".
func byAddress(addresses []net.Addr) string {
	found := ""
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		if computer := usualAddresses[network.IP.String()]; computer != "" {
			if found != "" && found != computer {
				return "" // One computer plays the whole field, as when trying it at home.
			}
			found = computer
		}
	}
	return found
}
