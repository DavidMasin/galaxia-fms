// The controller behind the field app: it watches what mode the field is in, and changes it, step by step, telling
// every open window (the field app's own and any driver station's) what it is doing.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"log"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Step states.
const (
	StepPending = "pending"
	StepRunning = "running"
	StepDone    = "done"
	StepSkipped = "skipped"
	StepFailed  = "failed"
	// Waiting for David to do something by hand and press Done.
	StepWaiting = "waiting"
)

// Step is one part of a mode change.
type Step struct {
	Id       string   `json:"id"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	State    string   `json:"state"`
	Progress float64  `json:"progress"` // 0 to 1, or -1 when not known
	Log      []string `json:"log"`
	Error    string   `json:"error,omitempty"`
	// What to do by hand, for a waiting step.
	Manual []string `json:"manual,omitempty"`
	run    func(ctx context.Context, step *Step) error
}

// Change is one mode change, under way or finished.
type Change struct {
	Target   string    `json:"target"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`
	State    string    `json:"state"` // running, done, failed, cancelled
	Steps    []*Step   `json:"steps"`
	// The mode the field was in before, which Undo puts it back to; "" when it could not tell.
	From string `json:"from,omitempty"`
	// This change puts the field back after another one failed.
	Undo bool `json:"undo,omitempty"`
}

// FieldState is what both apps show.
type FieldState struct {
	FieldName string `json:"fieldName"`
	// The mode the field looks to be in, from the radio; "" when it cannot tell.
	Mode     string       `json:"mode"`
	Modes    []ModeView   `json:"modes"`
	Radio    RadioView    `json:"radio"`
	Switch   SwitchView   `json:"switch"`
	Computer ComputerView `json:"computer"`
	Fms      FmsView      `json:"fms"`
	Change   *Change      `json:"change"`
	// Each station's driver station and robot link, from Galaxia, while it runs.
	Health    []StationHealth `json:"health,omitempty"`
	Simulated bool            `json:"simulated"`
	// Version is the installed version of this app, for the driver station app to compare with its own.
	Version  string    `json:"version,omitempty"`
	Checked  time.Time `json:"checked"`
	Stations []string  `json:"stations"`
	// The switch port each station's driver station computer plugs into, by role (red1..blue3), so the driver
	// station app can say where its cable goes.
	StationPorts map[string]int `json:"stationPorts,omitempty"`
	Automation   AutomationView `json:"automation"`
	// What the field is trying to reach, and how that is going; see links.go.
	Links []Link `json:"links"`
	// The internet through the field devices' Wi-Fi router; see internet.go.
	Internet InternetView `json:"internet"`
	// What is wrong now and what to do about it, the first to fix first; see problems.go.
	Problems []Problem `json:"problems,omitempty"`
	// The team whose robot the field radio serves in a mode for one team (normal mode).
	Team int `json:"team,omitempty"`
	// This computer's own address on the robot's network; see robotaddress.go.
	RobotAddress *RobotAddressView `json:"robotAddress,omitempty"`
}

type ModeView struct {
	Id          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Color       string `json:"color"`
	// Why the mode cannot be switched to yet, if it cannot.
	Blocker string `json:"blocker,omitempty"`
	// The driver stations enable their own robots; the FMS's stops do nothing.
	DriverStationsInControl bool `json:"driverStationsInControl,omitempty"`
	// The mode starts Galaxia and its driver stations connect to it; otherwise robots do not go through Galaxia.
	UsesFms bool `json:"usesFms,omitempty"`
}

type RadioView struct {
	Reachable bool   `json:"reachable"`
	Address   string `json:"address"`
	Version   string `json:"version"`
	Firmware  string `json:"firmware"` // "field access point", "radio (access point)", "radio (robot)"
	Linked    int    `json:"linked"`
	Detail    string `json:"detail"`
}

type SwitchView struct {
	Model    string `json:"model"`
	Driver   string `json:"driver"`
	Address  string `json:"address"`
	LastMode string `json:"lastMode"`
	Detail   string `json:"detail"`
	// The switch was last set for a mode whose VLANs differ from those of the mode the field is in.
	Behind bool `json:"behind,omitempty"`
}

type ComputerView struct {
	Adapter   string   `json:"adapter"`
	Addresses []string `json:"addresses"`
	Ok        bool     `json:"ok"`
	// The addresses the mode gives the adapter that it does not have.
	Missing []string `json:"missing,omitempty"`
}

type FmsView struct {
	Running bool   `json:"running"`
	Url     string `json:"url"`
	// Where a driver station reaches it, for the driver station app's stop panel.
	DriverStationUrl string `json:"driverStationUrl"`
}

type AutomationView struct {
	Recipes int `json:"recipes"`
}

// Controller owns the field's state.
type Controller struct {
	Profile   *Profile
	Hardware  Hardware
	Simulated bool

	mutex       sync.Mutex
	state       FieldState
	cancel      context.CancelFunc
	manualDone  chan string
	subscribers map[chan FieldState]struct{}
	// The switch's mode is only known from the app's own changes; it remembers the last one.
	lastSwitchMode string
	statePath      string
	// The network map; see networkmap.go.
	network networkState
	share   shareState
	// One look at or change to who can reach the robot at a time; see robotaccess.go.
	robotMutex sync.Mutex
	// What the robot said last about that, for the pages; see robotlist.go.
	robotList robotListState
	// Called when the robot's login or its host key was learned, to save the profile. Set before anything runs.
	RobotLoginChanged func()
	held              bool // The programs are about to close for an update; see hold.go.
	// What the field is trying to reach; see links.go.
	links links
	// What the field radio said last of the robots' links; see linkquality.go.
	robotLinks RobotLinks
	// What takes a while to find out about what is wrong; see problems.go.
	problems problemWatch
	// How that went over the whole event; see health.go.
	health *Health
	// From the last look at the field, for blocker: the modes whose firmware the radio already runs, and whether
	// Galaxia has a match under way. Guarded by mutex.
	radioReady   map[string]bool
	matchRunning bool
	// A firmware flash the radio took and that may still be under way (a change cancelled while it flashed): the
	// mode it is flashing to, and when it began. The next change waits for it. Guarded by mutex.
	flashTarget  string
	flashStarted time.Time
	// One look at the field at a time: one started earlier but slower would otherwise put back what it saw over
	// what a later one saw (the mode before a change, after the change has shown the new one).
	refreshMutex sync.Mutex
	// The internet: whether it is on, why it could not be, and the phones' name lookups. Guarded by mutex.
	internetOn    bool
	internetError string
	dns           *DnsRelay
	ipMacs        ipMacCache
	// Who has signed in on the field network; see access.go.
	Access *LoginAccess
	// The computers that keep others out; see computers.go.
	guards computerGuards
	// The driver station apps with a key; see driverstations.go.
	stations driverStations
	// The computers that come to work on the robot; see joining.go.
	joins joins
	// This computer's own address on the robot's network; see robotaddress.go.
	robotAddress robotAddressState
	// The name and the door of the page they start at; see joinname.go.
	shortName shortName
}

func NewController(profile *Profile, hardware Hardware, simulated bool) *Controller {
	controller := &Controller{
		Profile: profile, Hardware: hardware, Simulated: simulated, manualDone: make(chan string, 4),
		subscribers: map[chan FieldState]struct{}{}, dns: NewDnsRelay(),
	}
	controller.problems.again = make(chan struct{}, 1)
	controller.problems.asked = map[string]time.Time{}
	controller.statePath = profile.statePath()
	if data, err := os.ReadFile(controller.statePath); err == nil {
		controller.lastSwitchMode = strings.TrimSpace(string(data))
	}
	if data, err := os.ReadFile(controller.statePath + ".network"); err == nil {
		controller.network.applied = string(data)
	}
	controller.state.FieldName = profile.FieldName
	controller.state.Simulated = simulated
	controller.health = NewHealth(profile.healthPath(), time.Now())
	controller.Access = newAccess(controller)
	controller.guards.probe = guard.Probe
	controller.shortName.port, controller.shortName.secure = 80, 443
	if simulated {
		// The simulated field's addresses may be somebody's real ones.
		controller.guards.probe = func(context.Context, []string) []guard.Answer { return nil }
	}
	return controller
}

// Subscribe returns a channel of states, the first at once; cancel stops it.
func (controller *Controller) Subscribe() (<-chan FieldState, func()) {
	channel := make(chan FieldState, 8)
	controller.mutex.Lock()
	controller.subscribers[channel] = struct{}{}
	state := controller.snapshotLocked()
	controller.mutex.Unlock()
	channel <- state
	return channel, func() {
		controller.mutex.Lock()
		delete(controller.subscribers, channel)
		controller.mutex.Unlock()
	}
}

func (controller *Controller) snapshotLocked() FieldState {
	state := controller.state
	if state.Change != nil {
		change := *state.Change
		change.Steps = make([]*Step, len(state.Change.Steps))
		for i, step := range state.Change.Steps {
			copied := *step
			copied.Log = append([]string(nil), step.Log...)
			if len(copied.Log) > 200 {
				copied.Log = copied.Log[len(copied.Log)-200:]
			}
			change.Steps[i] = &copied
		}
		state.Change = &change
	}
	return state
}

// State returns the field's state as last seen.
func (controller *Controller) State() FieldState {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	return controller.snapshotLocked()
}

func (controller *Controller) publish() {
	controller.mutex.Lock()
	state := controller.snapshotLocked()
	for channel := range controller.subscribers {
		// Each state is whole, so a listener that has fallen behind needs only the newest: an older one waiting in
		// its channel makes way, rather than the newest being dropped and the page left showing an old state.
		select {
		case channel <- state:
		default:
			select {
			case <-channel:
			default:
			}
			select {
			case channel <- state:
			default:
			}
		}
	}
	controller.mutex.Unlock()
}

// update changes the state under the lock and tells everyone.
func (controller *Controller) update(change func(state *FieldState)) {
	controller.mutex.Lock()
	change(&controller.state)
	controller.mutex.Unlock()
	controller.publish()
}

// Run watches the field every few seconds until ctx ends, and the stations' health every second.
func (controller *Controller) Run(ctx context.Context) {
	go controller.watchNetwork(ctx)
	go controller.watchSwitch(ctx)
	go controller.watchProblems(ctx)
	go controller.health.KeepSaved(ctx)
	go controller.startInternet(ctx)
	go controller.Access.Run(ctx)
	go controller.watchRobotComputers(ctx)
	go controller.watchRobotAddress(ctx)
	go controller.runShortName(ctx)
	if controller.Simulated {
		go controller.simulateLaptop(ctx)
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			controller.refreshHealth(ctx)
		}
	}()
	for {
		controller.Refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// radioMatches says whether the radio, as it answered, is in the mode.
func radioMatches(mode *ModeConfig, status *RadioStatus) error {
	if mode.Radio.TeamAccessPoint == nil && !status.IsAccessPointFirmware() {
		return fmt.Errorf("the radio runs its ordinary firmware (%s)", status.Mode)
	}
	if mode.Radio.TeamAccessPoint != nil && status.IsAccessPointFirmware() {
		return fmt.Errorf("the radio runs the field access point firmware")
	}
	if mode.Radio.VersionContains != "" && !strings.Contains(status.Version, mode.Radio.VersionContains) {
		return fmt.Errorf("the radio's firmware is %q, not one with %q", status.Version, mode.Radio.VersionContains)
	}
	return nil
}

// Refresh looks at the field once.
func (controller *Controller) Refresh(ctx context.Context) {
	controller.refreshMutex.Lock()
	defer controller.refreshMutex.Unlock()
	profile := controller.Profile
	radio := RadioView{Detail: "No answer from the radio at any mode's address."}
	mode := ""
	seen := map[string]bool{}
	radioReady := map[string]bool{}
	var tried, failures []string
	var radioStatus *RadioStatus
	for _, id := range profile.ModeIds() {
		if address := profile.Modes[id].Radio.Address; address != "" && !seen[address] {
			seen[address] = true
			tried = append(tried, address)
		}
	}
	controller.checkingLink("radio", "radio", nonEmpty(profile.Radio.Model, "Field radio"), strings.Join(tried, ", "))
	for _, address := range tried {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		status, err := controller.Hardware.Radio(address).Status(checkCtx)
		cancel()
		if err != nil {
			failures = append(failures, address+": "+shortError(err))
			continue
		}
		radioStatus = status
		radio = RadioView{Reachable: true, Address: address, Version: status.Version}
		if status.IsAccessPointFirmware() {
			radio.Firmware = "Field access point firmware"
			for _, station := range status.StationStatuses {
				if station != nil && station.IsLinked {
					radio.Linked++
				}
			}
			radio.Detail = fmt.Sprintf("%d robot(s) linked", radio.Linked)
		} else {
			radio.Firmware = "Radio firmware, " + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(status.Mode,
				"TEAM_"), "_", " "))
			radio.Detail = fmt.Sprintf("Team %d", status.TeamNumber)
			if status.NetworkStatus6 != nil && status.NetworkStatus6.IsLinked {
				radio.Linked = 1
			}
		}
		// Modes that share the radio's firmware (FMS mode with or without the driver stations in control) are told
		// apart by asking Galaxia.
		for _, candidate := range profile.ModeIds() {
			if m := profile.Modes[candidate]; m.Radio.Address == address && radioMatches(m, status) == nil {
				radioReady[candidate] = true
			}
		}
		var dsControl *bool
		for _, candidate := range profile.ModeIds() {
			m := profile.Modes[candidate]
			if m.Radio.Address != address || radioMatches(m, status) != nil {
				continue
			}
			if mode == "" {
				mode = candidate
			}
			if m.Fms != "start" {
				break
			}
			if dsControl == nil {
				own, err := controller.Hardware.DriverStationControl(ctx)
				if err != nil {
					break
				}
				dsControl = &own
			}
			if *dsControl == m.DriverStationsInControl() {
				mode = candidate
				break
			}
		}
		break
	}
	addresses, _ := controller.Hardware.AdapterAddresses(profile.Adapter)
	computer := ComputerView{Adapter: profile.Adapter, Addresses: addresses}
	if m := profile.Modes[mode]; m != nil {
		computer.Missing = missingAddresses(m.Address, addresses)
		computer.Ok = len(computer.Missing) == 0
	}
	fms := FmsView{Running: controller.Hardware.FmsRunning(ctx), Url: profile.Fms.Url,
		DriverStationUrl: profile.Fms.DriverStationUrl}
	if m := profile.Modes[mode]; m != nil && !usesGalaxiaStations(m) && fms.Running && !controller.Busy() {
		// Galaxia can be started by hand, or kept from before, in a mode without it: it must not take the driver
		// stations, which would show the FMS and wait for it to enable their robots.
		_ = controller.turnDriverStationsAway(ctx, nil)
	}
	var health []StationHealth
	var clients *FmsClients
	matchRunning := false
	var fieldStatus *FieldStatus
	var fieldStatusErr error
	if fms.Running {
		if all, err := controller.Hardware.StationHealth(ctx); err == nil {
			health = stationsInUse(profile.Modes[mode], all)
		}
		clients, _ = controller.Hardware.FmsClients(ctx)
		if fieldStatus, fieldStatusErr = controller.Hardware.FieldStatus(ctx); fieldStatusErr != nil {
			fieldStatus = nil
		} else if fieldStatus != nil {
			matchRunning = fieldStatus.MatchRunning
		}
	}
	controller.trackField(profile.Modes[mode], radio, failures, fms)
	controller.trackDevices(clients)
	controller.trackCameras(clients)
	controller.mutex.Lock()
	lastSwitchMode := controller.lastSwitchMode
	controller.robotLinks = robotLinksOf(radioStatus, time.Now())
	controller.mutex.Unlock()
	controller.update(func(state *FieldState) {
		state.FieldName = profile.FieldName
		state.Mode = mode
		state.Radio = radio
		state.Computer = computer
		state.Fms = fms
		state.Health = health
		state.Checked = time.Now()
		state.Stations = StationRoles
		state.StationPorts = map[string]int{}
		for _, role := range StationRoles {
			if port := profile.Switch.Ports[role]; port > 0 {
				state.StationPorts[role] = port
			}
		}
		state.Switch = SwitchView{
			Model: profile.Switch.Model, Driver: profile.Switch.Driver, Address: profile.Switch.Address,
			LastMode: lastSwitchMode, Behind: switchBehind(profile, mode, lastSwitchMode),
		}
		if profile.Switch.Driver == "manual" {
			state.Switch.Detail = "Set by hand"
		}
		if profile.Switch.Driver == "hp1700" {
			state.Switch.Detail = "Set on its web page, checked over SNMP"
		}
		controller.radioReady, controller.matchRunning = radioReady, matchRunning
		state.Modes = nil
		for _, id := range profile.ModeIds() {
			m := profile.Modes[id]
			state.Modes = append(state.Modes, ModeView{
				Id: id, Title: m.Title, Description: m.Description, Color: m.Color,
				Blocker: controller.blocker(id, mode), DriverStationsInControl: m.DriverStationsInControl(),
				UsesFms: m.Fms == "start",
			})
		}
	})
	// The setup may have changed the field address or the router since the last look.
	controller.configureDns()
	internet := controller.internetView()
	problems := controller.lookForProblems(mode, radio, radioStatus, addresses, fms.Running, fieldStatus, fieldStatusErr,
		health, internet.Error)
	team := 0
	if m := profile.Modes[mode]; m != nil && m.Radio.TeamAccessPoint != nil {
		team = m.Radio.TeamAccessPoint.TeamNumber
	}
	controller.update(func(state *FieldState) {
		state.Internet = internet
		state.Problems = problems
		state.Team = team
	})
}

// usesGalaxiaStations says whether robots connect through Galaxia's stations in a mode: only where the mode starts
// Galaxia. In normal mode the robot links to the field radio as a plain access point and its driver station talks to
// it directly, so a match still loaded in a Galaxia left running would show robots waiting for ever. A mode not
// known yet (nil) is given the benefit of the doubt.
func usesGalaxiaStations(mode *ModeConfig) bool {
	return mode == nil || mode.Fms == "start"
}

// turnDriverStationsAway has a running Galaxia turn every driver station away, in a mode that does not use it. The
// FIRST Driver Station looks for an FMS at the field computer's address, which in normal mode it can still reach
// (the driver station computers keep a field address to see the field app), and would show the FMS and leave its
// robot for Galaxia to enable. Turned away, it runs on its own. step, when set, is the mode change's step to log to.
func (controller *Controller) turnDriverStationsAway(ctx context.Context, step *Step) error {
	own, err := controller.Hardware.DriverStationControl(ctx)
	if err != nil {
		return err
	}
	if own {
		return errSkip
	}
	if err = controller.Hardware.SetDriverStationControl(ctx, true); err != nil {
		return err
	}
	if step != nil {
		controller.log(step, "Galaxia turns driver stations away; each one enables its own robot.")
	} else {
		log.Println("Galaxia is running in a mode without it: driver stations are now turned away from it.")
	}
	return nil
}

// stationsInUse keeps the stations Galaxia's health is about in a mode: all of them where the mode uses Galaxia's
// stations, and otherwise only those whose driver station has connected to Galaxia all the same, which Galaxia then
// does control.
func stationsInUse(mode *ModeConfig, health []StationHealth) []StationHealth {
	if usesGalaxiaStations(mode) {
		return health
	}
	var kept []StationHealth
	for _, station := range health {
		if station.DriverStation {
			kept = append(kept, station)
		}
	}
	return kept
}

// refreshHealth reads the stations' health from Galaxia while it runs.
func (controller *Controller) refreshHealth(ctx context.Context) {
	controller.mutex.Lock()
	running := controller.state.Fms.Running
	mode := controller.Profile.Modes[controller.state.Mode]
	controller.mutex.Unlock()
	if !running {
		return
	}
	health, err := controller.Hardware.StationHealth(ctx)
	// Galaxia may still be running from FMS mode in normal mode, with a match loaded whose teams never connect to it.
	health = stationsInUse(mode, health)
	controller.trackRobots(health, err, mode != nil && mode.DriverStationsInControl())
	if err != nil {
		return
	}
	controller.update(func(state *FieldState) { state.Health = health })
}

// liveMatchRunning asks Galaxia, if it runs, whether a match is under way now.
func (controller *Controller) liveMatchRunning() bool {
	running, err := controller.liveMatchState()
	return err == nil && running
}

// liveMatchState asks Galaxia, if it runs, whether a match is under way now, and says when Galaxia runs but does not
// say (it wants a login the field app has no token for, say).
func (controller *Controller) liveMatchState() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if !controller.Hardware.FmsRunning(ctx) {
		return false, nil
	}
	status, err := controller.Hardware.FieldStatus(ctx)
	if err != nil {
		return false, err
	}
	return status != nil && status.MatchRunning, nil
}

// blocker says what keeps a mode change from starting, found before anything is touched. Running the mode the field
// is in again is never blocked: it only puts right what is not. The caller holds the mutex.
func (controller *Controller) blocker(target, current string) string {
	if target == current {
		return ""
	}
	if controller.matchRunning {
		// Moving the VLANs or flashing the radio would cut every robot off in the middle of the match.
		return "A match is running in Galaxia: wait for it to end, or abort it on Match Play."
	}
	if controller.Simulated || controller.radioReady[target] {
		// The radio already runs this mode's firmware, so no file is needed.
		return ""
	}
	if _, _, err := controller.Profile.Firmware(target); err != nil {
		return capitalize(err.Error()) + "."
	}
	return ""
}

// Busy says whether a mode change is under way.
func (controller *Controller) Busy() bool {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	return controller.state.Change != nil && controller.state.Change.State == "running"
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

func addressesMatch(want AddressMode, have []string) bool {
	return len(missingAddresses(want, have)) == 0
}

// missingAddresses lists the addresses a mode gives the adapter that it does not have.
func missingAddresses(want AddressMode, have []string) []string {
	if want.Kind != "static" {
		return nil
	}
	wanted := []string{want.Ip}
	for _, extra := range want.Extra {
		ip, _, _ := SplitAddress(extra)
		wanted = append(wanted, ip)
	}
	var missing []string
	for _, ip := range wanted {
		found := false
		for _, address := range have {
			if strings.HasPrefix(address, ip+"/") {
				found = true
			}
		}
		if !found {
			missing = append(missing, ip)
		}
	}
	return missing
}

// ErrBusy says a change is already under way.
var ErrBusy = errors.New("a mode change is already under way")

// Start begins a change to the target mode, unless one is under way.
func (controller *Controller) Start(target string) error {
	return controller.start(target, false)
}

// Undo puts the field back in the mode it was in before a change that failed or was cancelled. Steps that the
// failed change never reached find things already right and are skipped.
func (controller *Controller) Undo() error {
	controller.mutex.Lock()
	change := controller.state.Change
	controller.mutex.Unlock()
	if change == nil || (change.State != "failed" && change.State != "cancelled") {
		return errors.New("there is no failed change to undo")
	}
	if change.From == "" || change.From == change.Target {
		return errors.New("the mode before the change is not known; choose the mode to go back to")
	}
	return controller.start(change.From, true)
}

func (controller *Controller) start(target string, undo bool) error {
	mode := controller.Profile.Modes[target]
	if mode == nil {
		return fmt.Errorf("there is no mode %q", target)
	}
	// The match state the blocker goes by is as old as the last look at the field, a few seconds: a match started
	// since must still stop a change that would cut its robots off, so Galaxia is asked now.
	matchRunning, matchErr := controller.liveMatchState()
	controller.mutex.Lock()
	if matchErr != nil && controller.state.Mode != target {
		// Not knowing is not the same as no match: a change could cut the robots off in the middle of one.
		controller.mutex.Unlock()
		return fmt.Errorf("Galaxia is running, but the field app cannot tell whether a match is under way, so the "+
			"field is left as it is (%v). Close Galaxia, or fix that, and try again", matchErr)
	}
	if matchRunning {
		controller.matchRunning = true
	}
	if controller.held {
		controller.mutex.Unlock()
		return errHeld
	}
	if controller.state.Change != nil && controller.state.Change.State == "running" {
		controller.mutex.Unlock()
		return ErrBusy
	}
	if controller.network.apply.Running {
		// The Network tab is sending the switch its VLANs: two layouts must not be sent at once.
		controller.mutex.Unlock()
		return ErrBusy
	}
	// What the page shows as a blocker is refused here too, for the driver station app and for a page that has
	// not caught up, before anything is touched.
	if blocker := controller.blocker(target, controller.state.Mode); blocker != "" {
		controller.mutex.Unlock()
		return errors.New(blocker)
	}
	ctx, cancel := context.WithCancel(context.Background())
	controller.cancel = cancel
	change := &Change{Target: target, Started: time.Now(), State: "running", Steps: controller.plan(target),
		From: controller.state.Mode}
	if previous := controller.state.Change; undo && previous != nil {
		change.Undo = true
		change.From = previous.Target
	}
	controller.state.Change = change
	for len(controller.manualDone) > 0 {
		<-controller.manualDone
	}
	controller.mutex.Unlock()
	controller.publish()
	go controller.run(ctx, change)
	return nil
}

// Cancel stops a change between steps; a firmware upload already sent carries on in the radio.
func (controller *Controller) Cancel() {
	controller.mutex.Lock()
	cancel := controller.cancel
	controller.mutex.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ConfirmManual tells a waiting step that David has done its part. With no step waiting it does nothing, so that a
// second press cannot pile up and answer a later step.
func (controller *Controller) ConfirmManual(stepId string) {
	controller.mutex.Lock()
	waiting := false
	if change := controller.state.Change; change != nil && change.State == "running" {
		for _, step := range change.Steps {
			waiting = waiting || step.State == StepWaiting
		}
	}
	controller.mutex.Unlock()
	if !waiting {
		return
	}
	select {
	case controller.manualDone <- stepId:
	default:
	}
}

// DismissChange clears a finished change from the screen.
func (controller *Controller) DismissChange() {
	controller.update(func(state *FieldState) {
		if state.Change != nil && state.Change.State != "running" {
			state.Change = nil
		}
	})
}

func (controller *Controller) run(ctx context.Context, change *Change) {
	// The way to the robot closes before anything is touched: it is for normal mode only.
	controller.Access.relay.shut(ctx, "the field is changing mode")
	failed, cancelled := false, false
	for _, step := range change.Steps {
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		controller.update(func(*FieldState) { step.State = StepRunning; step.Progress = -1 })
		err := step.run(ctx, step)
		controller.update(func(*FieldState) {
			switch {
			case errors.Is(err, errSkip):
				step.State = StepSkipped
			case err != nil:
				step.State = StepFailed
				step.Error = err.Error()
				if ctx.Err() != nil && !errors.Is(err, errFlashingOn) {
					step.Error = "Cancelled."
				}
			default:
				step.State = StepDone
				step.Progress = 1
			}
		})
		if err != nil && !errors.Is(err, errSkip) {
			// A step that failed for its own reasons is a failure even if Cancel was pressed a moment later.
			failed, cancelled = true, ctx.Err() != nil
			break
		}
	}
	// Read the field again before the change is shown as finished, so that whoever sees it finished also sees the
	// mode it left the field in.
	controller.Refresh(context.Background())
	controller.update(func(state *FieldState) {
		change.Finished = time.Now()
		// Cancel pressed after the last step finished cancels nothing: the change is done.
		switch {
		case cancelled:
			change.State = "cancelled"
		case failed:
			change.State = "failed"
		default:
			change.State = "done"
		}
	})
	controller.showRobotAddress()
	controller.lookAgain()
}

// errSkip ends a step that had nothing to do.
var errSkip = errors.New("nothing to do")

func (controller *Controller) log(step *Step, format string, args ...any) {
	controller.update(func(*FieldState) {
		step.Log = append(step.Log, time.Now().Format("15:04:05")+"  "+fmt.Sprintf(format, args...))
	})
}

func (controller *Controller) setDetail(step *Step, detail string, progress float64) {
	controller.update(func(*FieldState) { step.Detail = detail; step.Progress = progress })
}

// switchBehind says whether the switch was last set for a mode whose VLANs differ from those of the mode the field
// is in, as when a change stopped after the radio but before the switch. Modes that share their VLANs (FMS mode and
// FMS mode with the driver stations in control) count as the same.
func switchBehind(profile *Profile, mode, lastSwitchMode string) bool {
	current, last := profile.Modes[mode], profile.Modes[lastSwitchMode]
	if current == nil || last == nil || mode == lastSwitchMode {
		return false
	}
	return !reflect.DeepEqual(current.Switch, last.Switch)
}
