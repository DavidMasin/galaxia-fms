package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/autostart"
	"github.com/DavidMasin/galaxia-fms/camera"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// firstSettings are for a computer that was not set up yet; once it is, what people chose there counts.
type firstSettings struct {
	name, to, cameras *string
	receive           *bool
	port              *int
}

func addFirstSettings(flags *flag.FlagSet) firstSettings {
	return firstSettings{
		name:    flags.String("name", "", "the first time: what to call the cameras here, such as field-pc"),
		to:      flags.String("to", "", "the first time: address of the computer that receives, instead of finding it"),
		cameras: flags.String("cameras", "", "the first time: \"all\" to use every camera without asking"),
		receive: flags.Bool("receive", false, "the first time: this computer receives the pictures"),
		port:    flags.Int("page-port", camera.AgentPort, "port of the camera setup page"),
	}
}

func (first firstSettings) arguments() []string {
	arguments := []string{"-name", *first.name, "-to", *first.to, "-cameras", *first.cameras,
		"-page-port", strconv.Itoa(*first.port)}
	if *first.receive {
		arguments = append(arguments, "-receive")
	}
	return arguments
}

func (first firstSettings) apply(settings *camera.Settings) error {
	if settings.SetUp {
		return nil
	}
	if *first.name != "" {
		if !camera.ValidName(*first.name) {
			return errors.New("a name is 1-30 small letters, digits and dashes")
		}
		settings.Name = *first.name
	}
	if *first.to != "" {
		settings.To = strings.Split(*first.to, ",")
	}
	settings.SetUp = *first.cameras == "all"
	settings.Receive = settings.Receive || *first.receive
	return nil
}

var errAlreadyRunning = errors.New("it is running already on this computer")

// run is one computer's cameras, and the receiver where that is wanted, until it is stopped.
func run(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("run", flag.ExitOnError)
	first := addFirstSettings(flags)
	folder := flags.String("settings", camera.SettingsFolder(), "folder for the settings")
	_ = flags.Parse(arguments)
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	agent, err := camera.NewAgent(ffmpeg, *folder)
	if err != nil {
		return err
	}
	if agent.Program, err = os.Executable(); err != nil {
		return err
	}
	if folder := filepath.Join(filepath.Dir(agent.Program), "pi"); isThere(filepath.Join(folder, "install.sh")) {
		agent.PiFolder = folder
	}
	agent.Keys = publicKeys
	prepareAgent(agent)
	if err := agent.Change(first.apply); err != nil {
		return err
	}
	listener, err := camera.ServeAgent(agent, strconv.Itoa(*first.port))
	if err != nil {
		return errAlreadyRunning
	}
	defer listener.Close()
	log.Printf("This computer's code, for letting it in on the receiving one: %s", agent.Code())
	log.Printf("Set it up on this computer at http://localhost:%d", *first.port)
	agent.Run(ctx)
	return nil
}

// keep runs "run" again whenever it fails, and the livestream program where there is one. It has no window; what they
// all say goes to a file.
func keep(ctx context.Context, arguments []string) error {
	folder := camera.SettingsFolder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	file, err := camera.RotateLog(filepath.Join(folder, "log.txt"))
	if err != nil {
		return err
	}
	defer file.Close()
	log.SetOutput(file)
	log.SetFlags(log.LstdFlags)
	log.Print("Started")
	self, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var others sync.WaitGroup
	stream := filepath.Join(filepath.Dir(self), streamProgram)
	if isThere(stream) {
		others.Go(func() { camera.KeepRunning(ctx, func() bool { return true }, stream) })
	}
	for ctx.Err() == nil {
		code, err := camera.RunChild(ctx, self, append([]string{"run"}, arguments...)...)
		if err == nil && (code == 0 || code == exitAlreadyRunning) {
			break
		}
		log.Printf("It stopped (%d, %v). Starting it again.", code, err)
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
	cancel()
	others.Wait()
	log.Print("Ended")
	return nil
}

const (
	streamProgram      = "galaxia-stream.exe"
	exitAlreadyRunning = 3
)

// start sets a Windows computer up: it copies the program to the user's own folder, where it stays when a thumb drive
// is pulled out, starts it without a window, lets it start with Windows, and opens its setup page.
func start(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("start", flag.ExitOnError)
	first := addFirstSettings(flags)
	hidden := flags.Bool("hidden", false, "only start it, without opening the page")
	_ = flags.Parse(arguments)
	if runtime.GOOS != "windows" {
		return errors.New("on this system use: galaxia-camera run")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	folder := filepath.Join(camera.SettingsFolder(), "program")
	installed := filepath.Join(folder, "galaxia-camera.exe")
	page := "http://localhost:" + strconv.Itoa(*first.port)
	if !strings.EqualFold(self, installed) {
		_, err := os.Stat(filepath.Join(camera.SettingsFolder(), "settings.json"))
		firstTime := errors.Is(err, os.ErrNotExist)
		fmt.Println("Putting the camera program on this computer...")
		if _, err := findFFmpeg(); err != nil {
			return err
		}
		if err := endRunning(page); err != nil {
			return err
		}
		if err := install(self, folder); err != nil {
			return err
		}
		if firstTime {
			if err := setAutostart(installed, true); err != nil {
				fmt.Println("It will not start with Windows:", err)
			}
		}
	}
	if !answers(page) {
		if err := autostart.Detached(installed, append([]string{"keep"}, first.arguments()...)...); err != nil {
			return err
		}
		for tries := 0; !answers(page); tries++ {
			if tries > 60 {
				return fmt.Errorf("it did not start. The reason may be in %s",
					filepath.Join(camera.SettingsFolder(), "log.txt"))
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	if *hidden {
		return nil
	}
	if *first.receive {
		fmt.Println("Windows may ask for permission to let the cameras in. Say yes.")
		if err := tell(page, `{"receive": true}`); err != nil {
			fmt.Println(err)
			time.Sleep(5 * time.Second)
		}
	}
	return openPage(page)
}

// runValue is this program's name among what starts with Windows.
const runValue = "Galaxia cameras"

func setAutostart(program string, on bool) error {
	if on {
		return autostart.Set(runValue, `"`+program+`" start -hidden`)
	}
	return autostart.Remove(runValue)
}

// install copies the program and what belongs to it, unless it is there already.
func install(self, folder string) error {
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	if err := copyFile(self, filepath.Join(folder, "galaxia-camera.exe")); err != nil {
		return err
	}
	if err := copyFile(ffmpeg, filepath.Join(folder, "ffmpeg.exe")); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(folder, "pi"), 0o755); err != nil {
		return err
	}
	others := []string{streamProgram}
	pi, _ := os.ReadDir(filepath.Join(filepath.Dir(self), "pi"))
	for _, file := range pi {
		if file.Type().IsRegular() {
			others = append(others, filepath.Join("pi", file.Name()))
		}
	}
	for _, name := range others {
		if from := filepath.Join(filepath.Dir(self), name); isThere(from) {
			if err := copyFile(from, filepath.Join(folder, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// publicKeys gives this user's public SSH keys, and makes the first one when there is none.
func publicKeys() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	folder := filepath.Join(home, ".ssh")
	found, _ := filepath.Glob(filepath.Join(folder, "*.pub"))
	if len(found) == 0 && os.MkdirAll(folder, 0o700) == nil {
		path := filepath.Join(folder, "id_ed25519")
		command := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", path)
		camera.HideWindow(command)
		if err := command.Run(); err != nil {
			log.Printf("Nobody will be able to sign in on the Raspberry Pi: %v", err)
			return nil
		}
		found = []string{path + ".pub"}
	}
	keys := []string{}
	for _, path := range found {
		if data, err := os.ReadFile(path); err == nil {
			keys = append(keys, strings.TrimSpace(string(data)))
		}
	}
	return keys
}

// card makes a Raspberry Pi's SD card from the command line; the setup page does the same.
func card(arguments []string) error {
	flags := flag.NewFlagSet("card", flag.ExitOnError)
	made := camera.Card{Country: "IL", Timezone: "Asia/Jerusalem"}
	flags.StringVar(&made.Drive, "drive", "", "the card's drive, such as E:\\; found when there is only one")
	flags.StringVar(&made.Name, "name", "pi", "what to call the camera")
	flags.StringVar(&made.WiFi, "wifi", "", "the Wi-Fi's name, without a cable")
	flags.StringVar(&made.WiFiPassword, "wifi-password", "", "the Wi-Fi's password")
	flags.BoolVar(&made.Protect, "protect", false, "write nothing but settings later, so that a pulled plug does no harm")
	_ = flags.Parse(arguments)
	if made.Drive == "" {
		cards := camera.FindCards()
		if len(cards) != 1 {
			return fmt.Errorf("found %d cards with Raspberry Pi OS; choose one with -drive", len(cards))
		}
		made.Drive = cards[0]
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	made.Keys = publicKeys()
	if err := made.Write(filepath.Join(filepath.Dir(self), "pi")); err != nil {
		return err
	}
	fmt.Println("The card is ready. Put it in the Raspberry Pi, plug the camera and the network in, and turn it on.")
	fmt.Println("The first start takes about ten minutes and needs the internet.")
	return nil
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	// Under another name first, so that a copy that was cut off is never run.
	target, err := os.Create(to + ".new")
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// A program that has just ended can be held for a moment, by a virus scanner for example.
	for range 20 {
		if err = os.Rename(to+".new", to); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("could not replace %s: %w", to, err)
}

var pageClient = &http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{}}

// answers says whether the setup page is there. Something else on its port is not.
func answers(page string) bool {
	response, err := pageClient.Get(page + "/state.json")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var state struct {
		Program bool `json:"galaxia_camera"`
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&state) == nil && state.Program
}

func tell(page, what string) error {
	response, err := pageClient.Post(page+"/do", "application/json", bytes.NewReader([]byte(what)))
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

// endRunning ends the copy that runs now, so that it can be replaced.
func endRunning(page string) error {
	if !answers(page) {
		return nil
	}
	if err := tell(page, `{"quit": true}`); err != nil {
		return err
	}
	for range 40 {
		time.Sleep(500 * time.Millisecond)
		if !answers(page) {
			// It ends its cameras after its page.
			time.Sleep(time.Second)
			return nil
		}
	}
	return errors.New("the camera program that runs now does not stop. Restart the computer and try again")
}

func openPage(page string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", page).Start()
}

// demo is a receiver with simulated cameras, for working on whatever uses the cameras without any.
func demo(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("demo", flag.ExitOnError)
	count := flags.Int("cameras", 3, "how many simulated cameras, 1 to 16")
	videos := flags.String("videos", "", "video files to show instead of test pictures, with commas between")
	port := flags.Int("port", camera.DefaultPort, "the receiver's port")
	folder := flags.String("folder", "", "where the pictures go; a temporary folder when empty")
	options := flags.String("receive-options", "", "more options for the receiver, with spaces between")
	_ = flags.Parse(arguments)
	if *count < 1 || *count > 16 {
		return errors.New("-cameras is 1 to 16")
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	if *folder == "" {
		if *folder, err = os.MkdirTemp("", "galaxia-camera-demo"); err != nil {
			return err
		}
		defer os.RemoveAll(*folder)
	}
	sources := []string{}
	for i := range *count {
		sources = append(sources, strconv.Itoa(i))
	}
	if *videos != "" {
		sources = strings.Split(*videos, ",")
	}
	settings, err := os.MkdirTemp("", "galaxia-camera-settings")
	if err != nil {
		return err
	}
	defer os.RemoveAll(settings)
	agent, err := camera.NewAgent(ffmpeg, settings)
	if err != nil {
		return err
	}
	if err := agent.Change(func(settings *camera.Settings) error {
		settings.ID = "demo" // The same each time, or the cameras of a kept folder would seem to be on another computer.
		settings.SetUp, settings.AddPlugged = true, false
		settings.To = []string{"127.0.0.1:" + strconv.Itoa(*port)}
		for i, source := range sources {
			settings.Cameras = append(settings.Cameras, camera.CameraSettings{Name: "demo-" + strconv.Itoa(i+1),
				Kind: camera.KindSimulated, ID: source, Device: "Simulated camera", On: true, Allowed: true})
		}
		return nil
	}); err != nil {
		return err
	}
	var working sync.WaitGroup
	defer working.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	working.Go(func() { agent.Run(ctx) })
	// For this computer only, so that no firewall asks.
	return receive(ctx, append([]string{"-address", "127.0.0.1", "-folder", *folder, "-port", strconv.Itoa(*port)},
		strings.Fields(*options)...))
}
