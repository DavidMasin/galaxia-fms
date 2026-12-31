package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	agentTick = 2 * time.Second
	// The camera list is read again this often while a camera is missing, in case Windows did not say that it came.
	relistAfter = 30 * time.Second
)

// fieldNetwork is where the field's computers are. A receiver is taken without asking only from there: a computer
// that is also on the venue's Wi-Fi must not send the field's pictures to somebody else's receiver.
var fieldNetwork = netip.MustParsePrefix("10.0.100.0/24")

// usualReceiver is the driver station PC. A receiver from before there was finding does not answer, so it is looked for
// there.
const usualReceiver = "10.0.100.20:8791"

// Agent runs one computer's cameras for good: it finds the receiver, uses every camera that is plugged in, and starts
// again whatever stops. It has a page for setting it up, on this computer only.
type Agent struct {
	FFmpeg  string
	Program string // This program, for running the receiver.
	Folder  string // For the settings.
	// Autostart gives whether the program starts with the computer, and SetAutostart changes it; nil where something
	// else sees to that.
	Autostart    func() bool
	SetAutostart func(bool) error
	// OpenFirewall lets the cameras' pictures in.
	OpenFirewall func() error
	// FirewallIsOpen says whether they get in now.
	FirewallIsOpen func() bool
	// PiFolder has the files for a Raspberry Pi's card; empty when they did not come along. Keys gives the public
	// SSH keys that may sign in on it, so that a Pi that hangs somewhere high can be looked into from this computer.
	PiFolder string
	Keys     func() []string

	mutex    sync.Mutex
	settings Settings
	key      *ComputerKey
	waiting  time.Time // When a receiver last said that nobody has let this computer in.
	devices  []Device
	listed   time.Time
	mark     string
	relist   int
	running  map[string]*runningCamera
	found    []Found
	finding  bool
	older    string    // Where a receiver from before there was finding is, as long as no other is found.
	reached  time.Time // When a receiver last answered.
	health   Health
	unlocked map[string]failedLock // By name.
	quit     context.CancelFunc
	wake     chan struct{}
	listing  func() []Device
	// networkCameras are those that were found last, and findCameras finds them.
	networkCameras []NetworkCamera
	findCameras    func(context.Context) []NetworkCamera
	looking        sync.Mutex
}

type runningCamera struct {
	sender  *Sender
	cancel  context.CancelFunc
	done    chan struct{}
	servers []string
}

// NewAgent reads the settings.
func NewAgent(ffmpeg, folder string) (*Agent, error) {
	agent := &Agent{FFmpeg: ffmpeg, Folder: folder, running: map[string]*runningCamera{}, unlocked: map[string]failedLock{},
		findCameras: FindNetworkCameras, wake: make(chan struct{}, 1),
		relist: 1}
	agent.listing = func() []Device { return Devices(ffmpeg) }
	settings, err := LoadSettings(agent.settingsPath())
	if err != nil {
		return nil, err
	}
	if agent.key, err = newComputerKey(settings.ID, settings.Key); err != nil {
		return nil, err
	}
	agent.settings = settings
	return agent, settings.save(agent.settingsPath())
}

func (agent *Agent) settingsPath() string { return filepath.Join(agent.Folder, "settings.json") }

// Change changes the settings and saves them, unless change returns an error.
func (agent *Agent) Change(change func(*Settings) error) error {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	settings := agent.settings
	settings.Cameras = slices.Clone(settings.Cameras)
	if err := change(&settings); err != nil {
		return err
	}
	if err := settings.save(agent.settingsPath()); err != nil {
		return fmt.Errorf("the settings could not be saved: %w", err)
	}
	agent.settings = settings
	select {
	case agent.wake <- struct{}{}:
	default:
	}
	return nil
}

// Run works until the context ends or Quit is called.
func (agent *Agent) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	agent.mutex.Lock()
	agent.quit = cancel
	agent.mutex.Unlock()
	var parts sync.WaitGroup
	parts.Go(func() { agent.keepReceiver(ctx) })
	parts.Go(func() { agent.keepReporting(ctx) })
	parts.Go(func() { agent.watchHealth(ctx) })
	for ctx.Err() == nil {
		agent.list()
		agent.findReceiver(ctx)
		agent.reconcile(ctx)
		tellWatchdog()
		select {
		case <-ctx.Done():
		case <-agent.wake:
		case <-time.After(agentTick):
		}
	}
	parts.Wait()
	agent.mutex.Lock()
	running := agent.running
	agent.running = map[string]*runningCamera{}
	agent.mutex.Unlock()
	for _, one := range running {
		<-one.done
	}
}

// Quit ends Run.
func (agent *Agent) Quit() {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	if agent.quit != nil {
		agent.quit()
	}
}

// list looks at what is plugged in when that may have changed.
func (agent *Agent) list() {
	mark := devicesMark()
	agent.mutex.Lock()
	missing := len(agent.devices) == 0 || slices.ContainsFunc(agent.settings.Cameras, func(camera CameraSettings) bool {
		return camera.On && !agent.pluggedIn(camera)
	})
	if mark != agent.mark {
		// A camera can take a few seconds from being plugged in to being usable.
		agent.mark, agent.relist = mark, 4
	}
	due := agent.relist > 0 || missing && time.Since(agent.listed) > relistAfter
	agent.relist = max(agent.relist-1, 0)
	agent.mutex.Unlock()
	if !due {
		return
	}
	devices := agent.listing()
	agent.mutex.Lock()
	agent.devices, agent.listed = devices, time.Now()
	settings := agent.settings
	settings.Cameras = slices.Clone(settings.Cameras)
	agent.mutex.Unlock()
	if settings.adopt(devices) {
		_ = agent.Change(func(settings *Settings) error {
			settings.adopt(devices)
			return nil
		})
	}
}

// pluggedIn is for a camera of this computer's own; what is elsewhere shows only when it is tried. Call it with the
// lock.
func (agent *Agent) pluggedIn(camera CameraSettings) bool {
	if camera.Kind != KindUSB && camera.Kind != KindPi {
		return true
	}
	return slices.ContainsFunc(agent.devices, func(device Device) bool { return device.ID == camera.ID })
}

// servers are the receivers to send to. Call it with the lock.
func (agent *Agent) servers() []string {
	servers := []string{}
	for _, address := range agent.settings.To {
		servers = append(servers, WithPort(address))
	}
	if agent.settings.Receive {
		own := WithPort("127.0.0.1")
		if !slices.Contains(servers, own) {
			servers = append(servers, own)
		}
	} else if len(servers) == 0 && agent.settings.ReceiverAt != "" {
		servers = append(servers, agent.settings.ReceiverAt)
	} else if len(servers) == 0 && agent.older != "" {
		servers = append(servers, agent.older)
	}
	return servers
}

// WithPort puts the receiver's usual port behind an address that has none.
func WithPort(address string) string {
	address = strings.TrimSpace(address)
	if _, _, err := net.SplitHostPort(address); err != nil {
		return net.JoinHostPort(address, strconv.Itoa(DefaultPort))
	}
	return address
}

// findReceiver looks for the receiver while there is none, or while the known one does not answer.
func (agent *Agent) findReceiver(ctx context.Context) {
	agent.mutex.Lock()
	needed := !agent.settings.Receive && len(agent.settings.To) == 0 &&
		(agent.older != "" || time.Since(agent.reached) > 10*time.Second)
	if !needed || agent.finding {
		agent.mutex.Unlock()
		return
	}
	agent.finding = true
	agent.mutex.Unlock()
	go func() {
		found := Find(ctx)
		older := ""
		if len(found) == 0 && isOlderReceiver(ctx, usualReceiver) {
			older = usualReceiver
		}
		agent.mutex.Lock()
		agent.found, agent.older = found, older
		current, at := agent.settings.Receiver, agent.settings.ReceiverAt
		agent.mutex.Unlock()
		if chosen, ok := chooseReceiver(current, found); ok && (chosen.ID != current.ID || chosen.Address != at) {
			log.Printf("Sending to %s at %s", chosen.Computer, chosen.Address)
			_ = agent.Change(func(settings *Settings) error {
				settings.Receiver, settings.ReceiverAt = chosen, chosen.Address
				return nil
			})
		}
		select {
		case <-ctx.Done():
		case <-time.After(8 * time.Second):
		}
		agent.mutex.Lock()
		agent.finding = false
		agent.mutex.Unlock()
	}()
}

// isOlderReceiver says whether a receiver from before there was finding is at an address: it answers other computers with
// this sentence.
func isOlderReceiver(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/status.json", nil)
	if err != nil {
		return false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(response.Body, 200))
	return response.StatusCode == http.StatusForbidden && strings.Contains(string(text), "the pictures can only be seen")
}

// chooseReceiver keeps to the receiver that was used before, wherever it is now. Without one it takes the only one
// there is on the field's network; between several a person has to choose.
func chooseReceiver(current Found, found []Found) (Found, bool) {
	onField := []Found{}
	for _, one := range found {
		if current.ID != "" && one.ID == current.ID {
			return one, true
		}
		address, err := netip.ParseAddrPort(one.Address)
		if err == nil && (fieldNetwork.Contains(address.Addr()) || address.Addr().IsLoopback()) {
			onField = append(onField, one)
		}
	}
	if current.ID == "" && len(onField) == 1 {
		return onField[0], true
	}
	return Found{}, false
}

// reconcile starts and stops cameras until what runs is what the settings say.
func (agent *Agent) reconcile(ctx context.Context) {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	servers := agent.servers()
	wanted := map[string]CameraSettings{}
	for _, camera := range agent.settings.Cameras {
		if camera.On && agent.pluggedIn(camera) && len(servers) > 0 {
			wanted[camera.Name] = camera
		}
	}
	for name, one := range agent.running {
		camera, ok := wanted[name]
		if !ok || one.sender.Source != (Source{camera.Kind, camera.ID}) || one.sender.Rate != agent.settings.Rate ||
			!slices.Equal(one.servers, servers) {
			one.cancel()
		}
		select {
		case <-one.done:
			delete(agent.running, name)
		default:
		}
	}
	for name, camera := range wanted {
		// One that is still ending keeps its place, as it may still hold the camera.
		source := Source{camera.Kind, camera.ID}
		if agent.running[name] != nil || agent.uses(source) {
			continue
		}
		sender := &Sender{Name: name, Servers: servers, FFmpeg: agent.FFmpeg, Rate: agent.settings.Rate,
			Source: source, Key: agent.key, Began: func() { agent.began(name) }}
		sender.setState(StateStarting, "")
		cameraContext, cancel := context.WithCancel(ctx)
		one := &runningCamera{sender: sender, cancel: cancel, done: make(chan struct{}), servers: servers}
		agent.running[name] = one
		log.Printf("%s: using %s", name, camera.Device)
		go func() {
			defer close(one.done)
			defer cancel()
			sender.Run(cameraContext)
		}()
	}
}

func (agent *Agent) uses(source Source) bool {
	for _, one := range agent.running {
		if one.sender.Source == source {
			return true
		}
	}
	return false
}

// state says how a camera is doing, with what this computer knows beside what its sender knows. Call it with the lock.
func (agent *Agent) state(camera CameraSettings) SenderState {
	switch one := agent.running[camera.Name]; {
	case !camera.On:
		return SenderState{State: StateOff}
	case !agent.pluggedIn(camera):
		return SenderState{State: StateUnplugged, Problem: "The camera is not plugged in."}
	case len(agent.servers()) == 0:
		return SenderState{State: StateStarting, Problem: "Looking for the driver station PC."}
	case one == nil:
		return SenderState{State: StateStarting}
	default:
		state := one.sender.State()
		if state.State != StateLive || time.Since(state.Delivered) < 10*time.Second {
			return state
		}
		if strings.Contains(state.Refused, nameTaken) {
			state.State = StateError
			state.Problem = "A camera on another computer is also called " + camera.Name + ". Give one of them another name."
		} else if strings.Contains(state.Refused, notLetIn) {
			state.State = StateError
			state.Problem = "The driver station PC has not let this computer in yet. Open the cameras page there and press Let it in."
		} else if state.Refused != "" {
			state.State, state.Problem = StateError, whyNotTaken(state.Refused)
		}
		return state
	}
}

// whyNotTaken is for a picture that did not get to the driver station PC, by its answer or by what kept it away.
func whyNotTaken(refused string) string {
	switch {
	case strings.Contains(refused, tooManyCameras):
		return "The driver station PC has as many cameras as it can take. Remove one there that is not used any more."
	case strings.Contains(refused, notSaved):
		return "The driver station PC cannot save the pictures. Look whether its disk is full."
	case strings.Contains(refused, onlyFromTheField):
		return "The driver station PC takes pictures only from the field's network. Connect this computer to it."
	}
	return "The driver station PC does not answer. Is it on, and on this network?"
}

// Report is what a computer tells the receiver about itself and its cameras every few seconds.
type Report struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Version string         `json:"version,omitempty"`
	Health  Health         `json:"health"`
	Cameras []ReportCamera `json:"cameras"`
}

// ReportCamera is one camera in a Report.
type ReportCamera struct {
	Name   string `json:"name"`
	Kind   Kind   `json:"kind"`
	Device string `json:"device"`
	// MovedAt is when it was last found on another port.
	MovedAt time.Time `json:"moved_at,omitzero"`
	Locked  bool      `json:"locked,omitempty"`
	CanLock bool      `json:"can_lock,omitempty"`
	SenderState
}

// Command is what the receiver's page asks of a computer. The computer asks for them with each report, so nothing has
// to reach it from outside.
type Command struct {
	Camera  string `json:"camera"`
	On      *bool  `json:"on,omitempty"`
	Restart bool   `json:"restart,omitempty"`
	Lock    *bool  `json:"lock,omitempty"` // Keep the exposure and focus as they are now, or let the camera choose.
	Remove  bool   `json:"remove,omitempty"`
	AddURL  string `json:"add_url,omitempty"`
}

func (agent *Agent) report() Report {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	name, _ := os.Hostname()
	report := Report{ID: agent.settings.ID, Name: name, Version: Version(), Health: agent.health, Cameras: []ReportCamera{}}
	for _, camera := range agent.settings.Cameras {
		if camera.Allowed {
			report.Cameras = append(report.Cameras, ReportCamera{Name: camera.Name, Kind: camera.Kind,
				Device: camera.Device, MovedAt: camera.MovedAt,
				Locked: len(camera.Locked) > 0, CanLock: lockable(camera.Kind), SenderState: agent.state(camera)})
		}
	}
	return report
}

func (agent *Agent) keepReporting(ctx context.Context) {
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}}
	for {
		agent.mutex.Lock()
		servers := agent.servers()
		agent.mutex.Unlock()
		report, _ := json.Marshal(agent.report())
		var sending sync.WaitGroup
		for _, server := range servers {
			sending.Go(func() {
				commands, err := sendReport(ctx, client, server, report, agent.key)
				if errors.Is(err, errNotLetIn) {
					agent.mutex.Lock()
					agent.reached, agent.waiting = time.Now(), time.Now()
					agent.mutex.Unlock()
				}
				if err != nil {
					return
				}
				agent.mutex.Lock()
				agent.reached = time.Now()
				agent.mutex.Unlock()
				for _, command := range commands {
					if err := agent.Do(command); err != nil {
						log.Printf("%s: %v", command.Camera, err)
					}
				}
			})
		}
		sending.Wait()
		select {
		case <-ctx.Done():
			return
		case <-time.After(agentTick):
		}
	}
}

var errNotLetIn = errors.New(notLetIn)

func sendReport(ctx context.Context, client *http.Client, server string, report []byte, key *ComputerKey) ([]Command, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+server+"/computer",
		bytes.NewReader(report))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := key.post(client, request, report)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var answer struct {
		Commands []Command `json:"commands"`
	}
	if response.StatusCode == http.StatusForbidden {
		if text, _ := io.ReadAll(io.LimitReader(response.Body, 300)); strings.Contains(string(text), notLetIn) {
			return nil, errNotLetIn
		}
	}
	if response.StatusCode != http.StatusOK {
		// A receiver from before there were reports is there all the same.
		return nil, nil
	}
	return answer.Commands, json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&answer)
}

// Do carries out a command from the receiver or from this computer's own page.
func (agent *Agent) Do(command Command) error {
	if command.AddURL != "" {
		return agent.AddNetworkCamera(command.AddURL, command.Camera)
	}
	if command.Restart {
		agent.mutex.Lock()
		defer agent.mutex.Unlock()
		if one := agent.running[command.Camera]; one != nil {
			one.cancel()
			return nil
		}
		return errors.New("this camera is not running")
	}
	if command.Lock != nil {
		return agent.lockCamera(command.Camera, *command.Lock)
	}
	return agent.Change(func(settings *Settings) error {
		camera := settings.camera(command.Camera)
		if camera == nil || !camera.Allowed {
			return errors.New("there is no such camera on this computer")
		}
		if command.On != nil {
			camera.On = *command.On
		}
		if command.Remove {
			if agent.pluggedIn(*camera) && (camera.Kind == KindUSB || camera.Kind == KindPi) {
				// It would be found again at once.
				camera.On, camera.Allowed = false, false
				return nil
			}
			settings.Cameras = slices.DeleteFunc(settings.Cameras, func(one CameraSettings) bool {
				return one.Name == command.Camera
			})
		}
		return nil
	})
}

// lockCamera keeps a camera's exposure and focus at what they are now, or lets it choose them by itself again.
func (agent *Agent) lockCamera(name string, on bool) error {
	agent.mutex.Lock()
	camera := CameraSettings{}
	if one := agent.settings.camera(name); one != nil {
		camera = *one
	}
	running := agent.running[name]
	agent.mutex.Unlock()
	if !lockable(camera.Kind) {
		return errNoControls
	}
	task := controlsTask{Do: unlock, Camera: camera.ID}
	if on {
		task.Do = lockNow
		// Without pictures it has chosen nothing yet.
		if running == nil || running.sender.State().State != StateLive {
			return errors.New("the camera gives no picture now, so there is nothing to keep")
		}
	}
	locked, problem := task.do(agent.Program)
	log.Printf("%s: %s: %v %v", name, task.Do, locked, problem)
	if on && problem != nil {
		return problem
	}
	agent.mutex.Lock()
	delete(agent.unlocked, name)
	agent.mutex.Unlock()
	// One that does not answer is not locked again either, so it chooses by itself after it was unplugged.
	return errors.Join(problem, agent.Change(func(settings *Settings) error {
		if one := settings.camera(name); one != nil {
			one.Locked = locked
		}
		return nil
	}))
}

// failedLock is a camera that would not be locked again.
type failedLock struct {
	times   int
	problem string
}

// began locks a camera again that has begun to give pictures: it may have been without power.
func (agent *Agent) began(name string) {
	agent.mutex.Lock()
	camera := CameraSettings{}
	if one := agent.settings.camera(name); one != nil {
		camera = *one
	}
	failed := agent.unlocked[name]
	agent.mutex.Unlock()
	if len(camera.Locked) == 0 || !lockable(camera.Kind) || failed.times >= 2 {
		return // A driver that fails twice may be what stops the pictures.
	}
	_, err := controlsTask{Do: lockAgain, Camera: camera.ID, Controls: camera.Locked}.do(agent.Program)
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	if err == nil {
		delete(agent.unlocked, name)
		return
	}
	log.Printf("%s: %v", name, err)
	agent.unlocked[name] = failedLock{failed.times + 1, err.Error()}
}

// AddNetworkCamera adds a camera that is reached by an address. The name is optional.
func (agent *Agent) AddNetworkCamera(address, name string) error {
	return agent.addNetworkCamera(address, name, withoutPassword(address))
}

func (agent *Agent) addNetworkCamera(address, name, device string) error {
	if err := CheckNetworkAddress(address); err != nil {
		return err
	}
	if name != "" && !ValidName(name) {
		return errors.New("a name is 1-30 small letters, digits and dashes")
	}
	return agent.Change(func(settings *Settings) error {
		for _, camera := range settings.Cameras {
			if camera.ID == address {
				return errors.New("this camera is there already, as " + camera.Name)
			}
		}
		if name == "" {
			name = settings.freeName("network")
		} else if settings.camera(name) != nil {
			return errors.New("a camera is already called " + name)
		}
		settings.Cameras = append(settings.Cameras, CameraSettings{Name: name, Kind: KindNetwork, ID: address,
			Device: device, On: true, Allowed: true})
		return nil
	})
}

// keepReceiver runs the receiver as a program of its own while the settings say so: neither of the two then takes the
// other along when it fails.
func (agent *Agent) keepReceiver(ctx context.Context) {
	for ctx.Err() == nil {
		agent.mutex.Lock()
		settings := agent.settings
		agent.mutex.Unlock()
		if settings.Receive {
			arguments := append([]string{"receive", "-until-input-ends", "-folder", settings.ReceiveFolder},
				settings.ReceiveOptions...)
			KeepRunning(ctx, func() bool {
				agent.mutex.Lock()
				defer agent.mutex.Unlock()
				return agent.settings.Receive && agent.settings.ReceiveFolder == settings.ReceiveFolder &&
					slices.Equal(agent.settings.ReceiveOptions, settings.ReceiveOptions)
			}, agent.Program, arguments...)
		}
		select {
		case <-ctx.Done():
		case <-time.After(agentTick):
		}
	}
}

// KeepRunning runs a program again and again, while wanted. It is asked to end by the end of its input, so that it can
// tidy up, and is stopped when it does not.
func KeepRunning(ctx context.Context, wanted func() bool, program string, arguments ...string) {
	keepRunning(ctx, wanted, log.Writer(), program, arguments...)
}

// keepRunning gives output what the program writes.
func keepRunning(ctx context.Context, wanted func() bool, output io.Writer, program string, arguments ...string) {
	for ctx.Err() == nil && wanted() {
		started := time.Now()
		command := exec.Command(program, arguments...)
		command.Stdout, command.Stderr = output, output
		input, err := command.StdinPipe()
		if err == nil {
			err = startChild(command)
		}
		if err == nil {
			ended := make(chan error, 1)
			go func() { ended <- command.Wait() }()
			err = waitWhile(ctx, wanted, ended, func() {
				_ = input.Close()
				time.AfterFunc(5*time.Second, func() { _ = command.Process.Kill() })
			})
		}
		if ctx.Err() != nil || !wanted() {
			return
		}
		log.Printf("%s stopped: %v. Starting it again.", filepath.Base(program), err)
		wait := 2 * time.Second
		if time.Since(started) < 10*time.Second {
			wait = 15 * time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func waitWhile(ctx context.Context, wanted func() bool, ended <-chan error, stop func()) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	stopped := false
	done := ctx.Done()
	for {
		select {
		case err := <-ended:
			return err
		case <-done:
			done = nil
		case <-ticker.C:
		}
		if !stopped && (ctx.Err() != nil || !wanted()) {
			stopped = true
			stop()
		}
	}
}

// Look takes one picture with a camera that is not in use, so that a person can see which one it is.
func (agent *Agent) Look(ctx context.Context, name string) ([]byte, error) {
	agent.mutex.Lock()
	camera := agent.settings.camera(name)
	if camera == nil {
		agent.mutex.Unlock()
		return nil, errors.New("there is no such camera")
	}
	source := Source{camera.Kind, camera.ID}
	if one := agent.running[name]; one != nil {
		agent.mutex.Unlock()
		if picture := one.sender.Newest(); picture != nil {
			return picture, nil
		}
		return nil, errors.New("no picture yet")
	}
	agent.mutex.Unlock()
	agent.looking.Lock() // Two cameras on one USB port can be too much at once.
	defer agent.looking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var lastError error
	for _, way := range source.inputs(runtime.GOOS, 30) {
		if len(way.producer) > 0 {
			return nil, errors.New("turn the camera on to see it")
		}
		arguments := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"}, way.arguments...)
		// The first pictures of many cameras are dark.
		arguments = append(arguments, "-vf", "select='gte(n,10)',scale=480:-2", "-frames:v", "1", "-f", "image2pipe",
			"-c:v", "mjpeg", "pipe:1")
		command := exec.CommandContext(ctx, agent.FFmpeg, arguments...)
		var picture bytes.Buffer
		var problem tail
		command.Stdout, command.Stderr = &picture, &problem
		command.WaitDelay = 2 * time.Second
		if err := startChild(command); err != nil {
			return nil, err
		}
		_ = command.Wait()
		if picture.Len() > 0 {
			return picture.Bytes(), nil
		}
		_, sentence := explain(source, errors.New(string(problem)))
		lastError = errors.New(sentence)
	}
	return nil, lastError
}

// RunChild runs a program that ends together with this one, and gives its exit code.
func RunChild(ctx context.Context, program string, arguments ...string) (int, error) {
	command := exec.CommandContext(ctx, program, arguments...)
	command.Stdout, command.Stderr = log.Writer(), log.Writer()
	if err := startChild(command); err != nil {
		return 0, err
	}
	err := command.Wait()
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		return ended.ExitCode(), nil
	}
	return 0, err
}
