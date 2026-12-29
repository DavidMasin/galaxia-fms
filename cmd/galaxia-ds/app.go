package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/look"
	"github.com/DavidMasin/galaxia-fms/update"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var uiFiles embed.FS

type app struct {
	settings *settings
	port     int
	panel    *dsctl.StopPanel
	client   *http.Client

	mutex      sync.Mutex
	field      fieldView
	discovered map[string]fieldctl.Beacon
	heard      map[string]time.Time
	// The discovered address that last answered, kept while it does: the field computer broadcasts from each of
	// its addresses, and only some of them are reachable from here.
	answered  string
	arranged  *arrangement
	arranging sync.Mutex // One at a time: the app's own start and a press can fall together.
	lastJoin  string
	panelView *desktop.Window
	// The stop panel's problem, and apart from it the warning that this computer has the FMS computer's address:
	// both can hold at once (that address keeps the panel from reaching Galaxia), so the page shows both.
	message  string
	conflict string
	// When the field app last answered, for the update's question whether a match may be running.
	lastFound time.Time
	// Where Galaxia is, as the field app last said; see mayChangeAddress.
	lastFms string
	updater *update.Updater
	version string // The installed version, or "".
	key     stationKey
	reach   robotReach
	// Whether everything is ready to drive, and what the robot answered last; see check.go.
	ready readiness
	robot robotProbe
	strip stationStrip
}

// fieldView is the field app as this driver station sees it.
type fieldView struct {
	Address string               `json:"address"`
	Found   bool                 `json:"found"`
	Error   string               `json:"error"`
	State   *fieldctl.FieldState `json:"state"`
}

// arrangement is the last layout applied, which "keep arranged" holds the windows to.
type arrangement struct {
	Monitor dsctl.Monitor `json:"monitor"`
	Layout  dsctl.Layout  `json:"layout"`
	Kind    string        `json:"kind"`
	At      time.Time     `json:"at"`
}

func newApp(settings *settings, port int) *app {
	a := &app{
		settings: settings, port: port, panel: dsctl.NewStopPanel(settings.DeviceId, settings.Token),
		client: &http.Client{Timeout: 4 * time.Second}, discovered: map[string]fieldctl.Beacon{},
		heard: map[string]time.Time{},
	}
	a.reach.prepare()
	return a
}

func (a *app) run(ctx context.Context) {
	go func() {
		_ = fieldctl.Listen(ctx, func(beacon fieldctl.Beacon) {
			if !takeBeacon(beacon, localNetworks()) {
				return
			}
			a.mutex.Lock()
			a.discovered[beacon.Address] = beacon
			a.heard[beacon.Address] = time.Now()
			a.mutex.Unlock()
		})
	}()
	go a.panel.Run(ctx, a.joinField)
	go a.runKey(ctx)
	go a.runReach(ctx)
	go a.checkLoop(ctx)
	go a.runStrip(ctx)
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		a.pollField(ctx)
		a.keepArranged()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *app) fieldAddress() string {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	return a.fieldAddressLocked()
}

// errNoField is why there is no field app to talk to. Its beacon is a broadcast, which stays inside one network:
// a driver station in a station's VLAN in FMS mode does not hear it, and needs the address typed in. Windows'
// firewall also drops it when the app was let through on private networks only, as the field network, having no
// internet, is usually counted as public.
var errNoField = errors.New("no field app heard on this network yet: type its address (the FMS computer's, " +
	"port 8770) if this driver station is on a station's own network, and check that Windows' firewall lets " +
	"galaxia-ds in on public networks")

// defaultFieldAddress is the field app on the FMS computer's usual address, tried when no beacon has been heard.
var defaultFieldAddress = net.JoinHostPort("10.0.100.5", strconv.Itoa(fieldctl.FieldAppPort))

// fieldCandidates lists the addresses to try for the field app, best first: the one typed in, or else the one that
// last answered, then those on a network of this computer, then the most recently heard, or with none heard the
// FMS computer's usual address. The caller holds the mutex.
func (a *app) fieldCandidates(local []*net.IPNet) []string {
	if a.settings.Field != "" {
		return []string{a.settings.Field}
	}
	a.forgetQuietFieldsLocked(time.Now())
	var candidates []string
	for address := range a.discovered {
		candidates = append(candidates, address)
	}
	if len(candidates) == 0 {
		// Nothing heard: the beacon is a broadcast, which a station's own network in FMS mode does not pass and
		// Windows' firewall drops on a public network. The FMS computer's usual address is still reached directly.
		return []string{defaultFieldAddress}
	}
	onLocal := func(address string) bool {
		host, _, err := net.SplitHostPort(address)
		ip := net.ParseIP(host)
		if err != nil || ip == nil {
			return false
		}
		for _, network := range local {
			if network.Contains(ip) {
				return true
			}
		}
		return false
	}
	rank := func(address string) int {
		switch {
		case address == a.answered:
			return 0
		case onLocal(address):
			return 1
		}
		return 2
	}
	sort.Slice(candidates, func(i, j int) bool {
		first, second := candidates[i], candidates[j]
		if rank(first) != rank(second) {
			return rank(first) < rank(second)
		}
		if !a.heard[first].Equal(a.heard[second]) {
			return a.heard[first].After(a.heard[second])
		}
		return first < second
	})
	return candidates
}

// takeBeacon says whether a field app's beacon is one to join. A simulated field app counts only on this computer
// (the one-computer simulation): one on another computer of the field network is someone trying the app, and the
// real driver stations must not follow it.
func takeBeacon(beacon fieldctl.Beacon, local []*net.IPNet) bool {
	if !beacon.Simulated {
		return true
	}
	host, _, err := net.SplitHostPort(beacon.Address)
	ip := net.ParseIP(host)
	if err != nil || ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, network := range local {
		if network.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// forgetQuietAfter is how long a field app's address is kept without its beacon (sent every two seconds): one that
// was closed, moved or simulated for a while is dropped from the list and from the addresses tried.
const forgetQuietAfter = 15 * time.Second

// forgetQuietFieldsLocked drops the field app addresses not heard for a while. The caller holds the mutex.
func (a *app) forgetQuietFieldsLocked(now time.Time) {
	for address, heard := range a.heard {
		if now.Sub(heard) > forgetQuietAfter {
			delete(a.heard, address)
			delete(a.discovered, address)
		}
	}
	for address := range a.discovered {
		if _, ok := a.heard[address]; !ok {
			delete(a.discovered, address)
		}
	}
}

// localNetworks lists this computer's IPv4 networks.
func localNetworks() []*net.IPNet {
	var networks []*net.IPNet
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil {
			networks = append(networks, network)
		}
	}
	return networks
}

// refusal is the field app's answer when it does not do what it was asked.
type refusal struct {
	status  int
	message string
}

func (refused *refusal) Error() string { return refused.message }

func (a *app) fieldRequest(ctx context.Context, method, path string, body any, result any) error {
	return a.fieldRequestAt(ctx, a.fieldAddress(), method, path, body, result)
}

func (a *app) fieldRequestAt(ctx context.Context, address, method, path string, body any, result any) error {
	if address == "" {
		return errNoField
	}
	var sent []byte
	if body != nil {
		sent, _ = json.Marshal(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://"+address+path, bytes.NewReader(sent))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	update.Announce(request, a.version, a.settings.DeviceId)
	a.mutex.Lock() // the key can be changed from the page while the field is polled
	key := a.settings.FieldKey
	a.mutex.Unlock()
	if key != "" {
		request.Header.Set("X-Field-Key", key)
	}
	if method != http.MethodGet {
		a.sign(request, address, path, sent)
	}
	response, err := a.client.Do(request)
	if err != nil {
		return fmt.Errorf("the field app at %s does not answer", address)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if response.StatusCode/100 != 2 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &problem)
		return &refusal{response.StatusCode, nonEmpty(problem.Error, response.Status)}
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			return fmt.Errorf("what answers at %s is not the field app (its answer could not be read)", address)
		}
	}
	return nil
}

func (a *app) pollField(ctx context.Context) {
	a.mutex.Lock()
	candidates := a.fieldCandidates(localNetworks())
	typed := a.settings.Field != ""
	a.mutex.Unlock()
	state := &fieldctl.FieldState{}
	err := errNoField
	address := ""
	for i, candidate := range candidates {
		if i >= 3 {
			break // a poll should not take long; the others get their turn once these are forgotten
		}
		state = &fieldctl.FieldState{}
		if err = a.fieldRequestAt(ctx, candidate, http.MethodGet, "/api/state", nil, state); err == nil {
			completeOlderState(state)
			address = candidate
			break
		}
		if candidate == defaultFieldAddress && len(candidates) == 1 && !typed {
			// Only the guess was tried: what helps is why nothing was heard.
			err = errNoField
		}
		if address == "" {
			address = candidate
		}
	}
	a.mutex.Lock()
	if err == nil {
		a.lastFound = time.Now()
		a.lastFms = nonEmpty(state.Fms.DriverStationUrl, a.lastFms)
		if a.settings.Field == "" {
			a.answered = address
		}
	}
	a.mutex.Unlock()
	view := fieldView{Address: address, Found: err == nil}
	if err != nil {
		view.Error = err.Error()
	} else {
		view.State = state
	}
	a.mutex.Lock()
	a.field = view
	a.mutex.Unlock()
	conflict := ""
	if err == nil {
		conflict = addressConflict(state.Fms.DriverStationUrl, address, hasLocalAddress)
	}
	a.mutex.Lock()
	a.conflict = conflict
	station := a.settings.Station
	fmsUrl := stopsThroughFms(state, err, station)
	if fmsUrl == "" && strings.HasPrefix(a.message, stopPanelProblem) {
		// The stops no longer go through Galaxia, so joining it no longer matters.
		a.message = ""
	}
	a.mutex.Unlock()
	a.panel.SetFms(fmsUrl)
}

// completeOlderState fills in what a field app up to version 1.1.3 does not say: which of its modes run the FMS. Without
// it the stops would go to the space bar during matches.
func completeOlderState(state *fieldctl.FieldState) {
	if slices.ContainsFunc(state.Modes, func(mode fieldctl.ModeView) bool { return mode.UsesFms }) {
		return
	}
	for i, mode := range state.Modes {
		state.Modes[i].UsesFms = mode.Id == "fms" || mode.Id == "fms-ds"
	}
}

// stopsThroughFms is the FMS address the stop panel sends its stops to, or "" for the Driver Station's space bar.
// The stops go through the FMS only while it runs and enables this station's robot: not with the driver stations in
// control, and not in a mode without Galaxia (normal mode, Galaxia left running) unless this station's driver
// station has connected to it all the same.
func stopsThroughFms(state *fieldctl.FieldState, err error, station string) string {
	if err != nil || !state.Fms.Running || (state.Change != nil && state.Change.State == "running") {
		return ""
	}
	var mode *fieldctl.ModeView
	for i := range state.Modes {
		if state.Modes[i].Id == state.Mode {
			mode = &state.Modes[i]
		}
	}
	if mode != nil && mode.DriverStationsInControl {
		return ""
	}
	if mode != nil && !mode.UsesFms {
		connected := false
		for _, health := range state.Health {
			if strings.EqualFold(health.Station, station) && health.DriverStation {
				connected = true
			}
		}
		if !connected {
			return ""
		}
	}
	return state.Fms.DriverStationUrl
}

// addressConflictProblem begins the message shown when this computer has the FMS computer's address.
const addressConflictProblem = "This computer has "

// addressConflict says, when this computer has the address the FMS computer is reached at while the field app is on
// another computer, that it must come off: the one-computer simulation adds it, until a restart or
// simulation-address.ps1 -Remove, and on the real field it takes the FMS computer's address. hasAddress says whether
// this computer has an address.
func addressConflict(driverStationUrl, fieldAddress string, hasAddress func(string) bool) string {
	parsed, err := url.Parse(driverStationUrl)
	if err != nil || parsed.Hostname() == "" || net.ParseIP(parsed.Hostname()) == nil {
		return ""
	}
	fmsIp := parsed.Hostname()
	fieldHost, _, err := net.SplitHostPort(fieldAddress)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(fieldHost); ip == nil || ip.IsLoopback() || hasAddress(fieldHost) || !hasAddress(fmsIp) {
		return ""
	}
	return addressConflictProblem + fmsIp + ", the FMS computer's address, left from the simulation: run " +
		"simulation-address.ps1 -Remove as administrator (or restart), or driver stations and devices may not reach " +
		"the FMS."
}

// hasLocalAddress says whether one of this computer's network adapters has the address.
func hasLocalAddress(address string) bool {
	for _, network := range localNetworks() {
		if network.IP.String() == address {
			return true
		}
	}
	return false
}

// stopPanelProblem begins the message shown when the stop panel could not join Galaxia.
const stopPanelProblem = "Stop panel: "

// joinField asks the field app to approve the stop panel and bind it to this station, once per station.
func (a *app) joinField() {
	a.mutex.Lock()
	key := a.settings.Station + "@" + a.fieldAddressLocked()
	if panel := a.panel.State(); a.lastJoin == key && panel.Approved && panel.Bound {
		a.mutex.Unlock()
		return
	}
	station := a.settings.Station
	a.mutex.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var joined struct {
		SharedWith []string `json:"sharedWith"`
	}
	err := a.fieldRequest(ctx, http.MethodPost, "/api/ds/join",
		fieldctl.StopPanel{DeviceId: a.settings.DeviceId, Station: station}, &joined)
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if err != nil {
		a.message = stopPanelProblem + err.Error()
		log.Printf("Joining the field: %v", err)
		a.panel.SetBound(false)
		return
	}
	a.panel.SetBound(true)
	a.lastJoin = key
	a.message = ""
	if len(joined.SharedWith) > 0 {
		// Each driver station app starts on R1: one left there stops another station's robot, not its own.
		a.message = fmt.Sprintf("%sthe stop panel of %s is also on %s: set each driver station app to the "+
			"station it plays at.", stopPanelProblem, strings.Join(joined.SharedWith, ", "), station)
	}
}

func (a *app) fieldAddressLocked() string {
	if a.settings.Field != "" {
		return a.settings.Field
	}
	if _, ok := a.discovered[a.answered]; ok {
		return a.answered
	}
	if candidates := a.fieldCandidates(localNetworks()); len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

// chosenMonitor is the screen in the settings, or the first one that is not the main screen.
func (a *app) chosenMonitor(monitors []dsctl.Monitor) (dsctl.Monitor, error) {
	if len(monitors) == 0 {
		return dsctl.Monitor{}, fmt.Errorf("Windows reports no screens")
	}
	for _, monitor := range monitors {
		if monitor.Id == a.settings.Monitor {
			return monitor, nil
		}
	}
	for _, monitor := range monitors {
		if !monitor.Primary {
			return monitor, nil
		}
	}
	return monitors[0], nil
}

// layoutFor says how to arrange a screen, with the strip's line on it as if it were not taken yet.
func (a *app) layoutFor(monitor dsctl.Monitor, monitors []dsctl.Monitor, settings settings) (dsctl.Monitor,
	dsctl.LayoutOptions) {
	options := dsctl.LayoutOptions{PanelWidth: settings.PanelWidth, Kind: settings.layoutKind()}
	if !settings.LeaveEditor {
		options.Others = monitors
	}
	return monitor.WithStrip(a.stripPlace()), options
}

// arrange starts what is missing and puts the windows on the chosen screen.
func (a *app) arrange() error {
	a.arranging.Lock()
	defer a.arranging.Unlock()
	monitors, err := dsctl.Monitors()
	if err != nil {
		return err
	}
	monitor, err := a.chosenMonitor(monitors)
	if err != nil {
		return err
	}
	a.mutex.Lock()
	settings := *a.settings
	a.mutex.Unlock()
	var problems []string
	dsPath := nonEmpty(a.settings.DriverStation, dsctl.FindDriverStation())
	ds, err := dsctl.EnsureRunning(dsPath, 20*time.Second, dsctl.DriverStationNames(dsPath)...)
	if err != nil {
		problems = append(problems, err.Error())
	}
	monitor, options := a.layoutFor(monitor, monitors, settings)
	if ds != nil {
		// The Driver Station keeps its own size; the rest is fitted around it. Minimized or maximized, its size is
		// not its own until it is restored.
		ds.Restore()
		size := ds.Rect()
		options.DriverStation = dsctl.Rect{Width: size.Width, Height: size.Height}
	}
	layout := dsctl.ComputeLayout(monitor, options)
	a.openStrip(layout.Strip)
	if ds != nil {
		ds.Place(layout.DriverStation)
	}
	if options.Kind == dsctl.KindProgramming && settings.ProgrammingScope {
		path := nonEmpty(settings.AdvantageScope, dsctl.FindAdvantageScope())
		scope, err := dsctl.EnsureRunning(path, 20*time.Second, dsctl.AdvantageScopeNames(path)...)
		if err != nil {
			problems = append(problems, strings.Replace(err.Error(), dsctl.AdvantageScopeNames(path)[0], "AdvantageScope", 1))
		} else {
			scope.Place(layout.Dashboard)
		}
	} else if err := a.placeElastic(ds != nil, layout.Dashboard); err != nil {
		problems = append(problems, err.Error())
	}
	if options.Kind == dsctl.KindProgramming && !settings.LeaveEditor {
		placeEditor(layout, monitors)
	}
	a.openPanel(layout.Panel)
	a.mutex.Lock()
	a.arranged = &arrangement{Monitor: monitor, Layout: layout, Kind: options.Kind, At: time.Now()}
	a.mutex.Unlock()
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// placeEditor puts an open code editor in its place. One that is on its own screen already stays as it is, maximized or
// beside something else.
func placeEditor(layout dsctl.Layout, monitors []dsctl.Monitor) {
	editor := dsctl.FindEditor()
	if editor == nil {
		return
	}
	for _, monitor := range monitors {
		if monitor.Id == layout.EditorMonitor && isOn(editor.Rect(), monitor.Bounds) {
			return
		}
	}
	editor.Place(layout.Editor)
}

// isOn says whether the middle of a window is on a screen.
func isOn(window, screen dsctl.Rect) bool {
	x, y := window.X+window.Width/2, window.Y+window.Height/2
	return x >= screen.X && x <= screen.Right() && y >= screen.Y && y <= screen.Bottom()
}

func (a *app) placeElastic(dsRuns bool, place dsctl.Rect) error {
	// The Driver Station often starts the dashboard itself; give it a moment before starting another.
	elastic := dsctl.FindWindow(dsctl.ElasticExe)
	for i := 0; elastic == nil && dsRuns && i < 8; i++ {
		time.Sleep(500 * time.Millisecond)
		elastic = dsctl.FindWindow(dsctl.ElasticExe)
	}
	if elastic == nil {
		var err error
		elastic, err = dsctl.EnsureRunning(nonEmpty(a.settings.Elastic, dsctl.FindElastic()), 20*time.Second,
			dsctl.ElasticExe)
		if err != nil {
			return err
		}
	}
	elastic.Place(place)
	return nil
}

// openPanel shows the stop panel where the layout puts it, opening its window if it has none.
func (a *app) openPanel(place dsctl.Rect) {
	if window := dsctl.FindWindowByTitle(dsctl.PanelTitle); window != nil {
		window.Place(place)
		return
	}
	view, err := desktop.Open(desktop.Options{Title: dsctl.PanelTitle,
		URL:    fmt.Sprintf("http://localhost:%d/panel.html", a.port),
		Placed: true, X: place.X, Y: place.Y, Width: place.Width, Height: place.Height})
	if err == nil {
		a.mutex.Lock()
		a.panelView = view
		a.mutex.Unlock()
		// Browsers place app windows themselves at first, and Place allows for the invisible resize borders; put it
		// right once it shows.
		go func() {
			for i := 0; i < 20; i++ {
				time.Sleep(300 * time.Millisecond)
				if window := dsctl.FindWindowByTitle(dsctl.PanelTitle); window != nil {
					window.Place(place)
					return
				}
			}
		}()
	}
}

// keepArranged puts back a window that moved off its place, or a program that was restarted.
func (a *app) keepArranged() {
	a.mutex.Lock()
	arranged := a.arranged
	keep := a.settings.KeepArranged
	dsPath := a.settings.DriverStation
	dashboards := []string{dsctl.ElasticExe}
	if arranged != nil && arranged.Kind == dsctl.KindProgramming && a.settings.ProgrammingScope {
		dashboards = dsctl.AdvantageScopeNames(a.settings.AdvantageScope)
	}
	a.mutex.Unlock()
	if arranged == nil || !keep || !dsctl.Supported || time.Since(arranged.At) < 3*time.Second {
		return
	}
	for _, item := range []struct {
		window *dsctl.Window
		place  dsctl.Rect
	}{
		{dsctl.FindWindow(dsctl.DriverStationNames(dsPath)...), arranged.Layout.DriverStation},
		{dsctl.FindWindow(dashboards...), arranged.Layout.Dashboard},
		{dsctl.FindWindowByTitle(dsctl.PanelTitle), arranged.Layout.Panel},
	} {
		if item.window == nil {
			continue
		}
		now := item.window.Rect()
		// Only a window that left the screen is put back, so a quick look elsewhere is not fought over.
		if !isOn(now, arranged.Monitor.Bounds) {
			item.window.Place(item.place)
		}
	}
}

// closePanel closes the stop panel's window, and the strip, when the app closes.
func (a *app) closePanel() {
	a.closeStrip()
	a.mutex.Lock()
	view := a.panelView
	a.mutex.Unlock()
	if view != nil {
		view.Close()
	}
}

// identify shows each screen's number on it for a few seconds.
func (a *app) identify() error {
	monitors, err := dsctl.Monitors()
	if err != nil {
		return err
	}
	for i, monitor := range monitors {
		size := 260
		x := monitor.Bounds.X + (monitor.Bounds.Width-size)/2
		y := monitor.Bounds.Y + (monitor.Bounds.Height-size)/2
		view, err := desktop.Open(desktop.Options{Title: fmt.Sprintf("Screen %d", i+1),
			URL: fmt.Sprintf("http://localhost:%d/identify.html?n=%d&name=%s",
				a.port, i+1, strings.ReplaceAll(monitor.Name, " ", "%20")),
			Placed: true, X: x, Y: y, Width: size, Height: size})
		if err == nil {
			go func() {
				time.Sleep(3500 * time.Millisecond)
				view.Close()
			}()
		}
	}
	return nil
}

type appState struct {
	Settings  *settings              `json:"settings"`
	Monitors  []dsctl.Monitor        `json:"monitors"`
	Chosen    string                 `json:"chosen"`
	Preview   dsctl.Layout           `json:"preview"`
	Arranged  *arrangement           `json:"arranged"`
	Field     fieldView              `json:"field"`
	Panel     dsctl.PanelState       `json:"panel"`
	Programs  map[string]programView `json:"programs"`
	Message   string                 `json:"message"`
	Supported bool                   `json:"supported"`
	Fields    []fieldctl.Beacon      `json:"fields"`
	Key       keyView                `json:"key"`
	Reach     reachView              `json:"reach"`
	Ready     readiness              `json:"ready"`
	// What Arrange would arrange the screen for now.
	Kind string `json:"kind"`
}

type programView struct {
	Path    string `json:"path"`
	Running bool   `json:"running"`
}

func (a *app) state() appState {
	monitors, _ := dsctl.Monitors()
	chosen, _ := a.chosenMonitor(monitors)
	dsPath := nonEmpty(a.settings.DriverStation, dsctl.FindDriverStation())
	ds := dsctl.FindWindow(dsctl.DriverStationNames(dsPath)...)
	a.mutex.Lock()
	settings := *a.settings
	a.mutex.Unlock()
	screen, options := a.layoutFor(chosen, monitors, settings)
	if ds != nil {
		size := ds.Rect()
		options.DriverStation = dsctl.Rect{Width: size.Width, Height: size.Height}
	}
	scopePath := nonEmpty(settings.AdvantageScope, dsctl.FindAdvantageScope())
	a.mutex.Lock()
	defer a.mutex.Unlock()
	a.forgetQuietFieldsLocked(time.Now())
	var fields []fieldctl.Beacon
	for _, beacon := range a.discovered {
		fields = append(fields, beacon)
	}
	return appState{
		Settings: a.settings, Monitors: monitors, Chosen: chosen.Id, Preview: dsctl.ComputeLayout(screen, options),
		Arranged: a.arranged, Field: a.field, Panel: a.panel.State(), Message: strings.TrimSpace(a.conflict + " " + a.message),
		Supported: dsctl.Supported, Fields: fields, Key: a.keyState(), Reach: a.reachState(),
		Ready: a.ready, Kind: options.Kind,
		Programs: map[string]programView{
			"driverStation": {Path: dsPath, Running: ds != nil},
			"elastic": {Path: nonEmpty(a.settings.Elastic, dsctl.FindElastic()),
				Running: dsctl.FindWindow(dsctl.ElasticExe) != nil},
			"advantageScope": {Path: scopePath,
				Running: dsctl.FindWindow(dsctl.AdvantageScopeNames(scopePath)...) != nil},
		},
	}
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	ui, _ := fs.Sub(uiFiles, "ui")
	mux.Handle("GET /", http.FileServer(http.FS(ui)))
	mux.HandleFunc("GET /base.css", fieldctl.BaseCssHandler)
	look.Handle(mux, "/")
	a.reachRoutes(mux)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, a.state())
	})
	// The field app's practice timer, opened from here with the field key it needs to start and stop it.
	mux.HandleFunc("GET /timer", func(w http.ResponseWriter, r *http.Request) {
		address := a.fieldAddress()
		if address == "" {
			writeError(w, http.StatusServiceUnavailable, "the field app is not found yet")
			return
		}
		a.mutex.Lock()
		key := a.settings.FieldKey
		a.mutex.Unlock()
		target := "http://" + address + "/timer.html"
		if key != "" {
			target += "?key=" + url.QueryEscape(key)
		}
		http.Redirect(w, r, target, http.StatusFound)
	})
	for _, page := range galaxiaPages {
		mux.HandleFunc("GET /"+page, func(w http.ResponseWriter, r *http.Request) {
			a.mutex.Lock()
			fms := a.lastFms
			a.mutex.Unlock()
			if fms == "" {
				writeError(w, http.StatusServiceUnavailable, "Galaxia is not found yet")
				return
			}
			http.Redirect(w, r, strings.TrimRight(fms, "/")+"/"+page, http.StatusFound)
		})
	}
	a.stripRoutes(mux)
	mux.HandleFunc("GET /api/panel", func(w http.ResponseWriter, r *http.Request) {
		a.mutex.Lock()
		field := a.field
		station, ready := a.settings.Station, a.ready
		a.mutex.Unlock()
		writeJson(w, http.StatusOK, map[string]any{"panel": a.panel.State(), "station": station, "field": field,
			"ready": ready})
	})
	mux.HandleFunc("POST /api/checks/fix/{fix}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.fixCheck(r.Context(), r.PathValue("fix")); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var update settings
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&update); err != nil {
			writeError(w, http.StatusBadRequest, "the settings do not read")
			return
		}
		station, ok := normalizeStation(update.Station)
		if !ok {
			writeError(w, http.StatusBadRequest, "the station is R1, R2, R3, B1, B2 or B3")
			return
		}
		update.Station = station
		if !validLayout(update.Layout) {
			writeError(w, http.StatusBadRequest, "the layout is programming, practice or match, or empty to go by the field")
			return
		}
		a.mutex.Lock()
		stationChanged := update.Station != a.settings.Station
		a.settings.Monitor, a.settings.Station = update.Monitor, update.Station
		a.settings.StationUnchosen = update.StationUnchosen
		a.settings.Field = normalizeFieldAddress(update.Field)
		a.settings.DriverStation, a.settings.Elastic = update.DriverStation, update.Elastic
		a.settings.PanelWidth = update.PanelWidth
		a.settings.Layout, a.settings.LeaveEditor = update.Layout, update.LeaveEditor
		a.settings.ProgrammingScope, a.settings.AdvantageScope = update.ProgrammingScope, update.AdvantageScope
		a.settings.ArrangeOnStart, a.settings.KeepArranged = update.ArrangeOnStart, update.KeepArranged
		if stationChanged {
			// Until the field app has moved the stops, they are bound to the station this was before.
			a.lastJoin = ""
			a.panel.SetBound(false)
		}
		err := a.settings.save()
		a.mutex.Unlock()
		if stationChanged {
			go a.joinField()
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJson(w, http.StatusOK, a.state())
	})
	mux.HandleFunc("POST /api/field-key", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Key *string `json:"key"`
		}
		// A request that cannot be read, or that names no key, must not wipe the saved key.
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request); err != nil || request.Key == nil {
			writeError(w, http.StatusBadRequest, "send the field key as {\"key\": \"...\"}")
			return
		}
		a.mutex.Lock()
		a.settings.FieldKey = *request.Key
		err := a.settings.save()
		a.mutex.Unlock()
		if err != nil {
			// The key works until the app closes, but would be gone at the next start.
			writeError(w, http.StatusInternalServerError, "the field key is in use but could not be saved: "+
				err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/arrange", func(w http.ResponseWriter, r *http.Request) {
		if err := a.arrange(); err != nil {
			writeJson(w, http.StatusOK, map[string]string{"warning": err.Error()})
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/identify", func(w http.ResponseWriter, r *http.Request) {
		if err := a.identify(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Kind string `json:"kind"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request)
		route, err := a.panel.Press(request.Kind)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("%s pressed, sent by %s", strings.ToUpper(request.Kind), route)
		writeJson(w, http.StatusOK, map[string]string{"route": route})
	})
	mux.HandleFunc("POST /api/field/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if action != "mode" && action != "cancel" && action != "dismiss" {
			writeError(w, http.StatusNotFound, "unknown action")
			return
		}
		var body any
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		var result any
		if err := a.changeField(r.Context(), "/api/"+action, body, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJson(w, http.StatusOK, result)
	})
	if a.updater != nil {
		a.updater.Register(mux, func(handler http.HandlerFunc) http.HandlerFunc { return handler })
	}
	return localOnly(mux)
}

// localOnly answers this app's own pages and no other. A web page elsewhere cannot drive it through the browser under
// another host name (DNS rebinding), and neither can a page that another program on this computer serves, such as the
// development server of a dashboard: its address is localhost too, on another port.
func localOnly(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
		origin := r.Header.Get("Origin")
		if host != "localhost" && host != "127.0.0.1" || origin != "" && origin != "http://"+r.Host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// A browser says where a request comes from even when it leaves the origin out. Pages may still link here.
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && site != "" && site != "same-origin" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// Nor may one show the stop buttons inside itself, where a press would be meant for something else.
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		handler.ServeHTTP(w, r)
	})
}

func writeJson(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJson(w, status, map[string]string{"error": message})
}

func nonEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// normalizeFieldAddress turns what was typed for the field app's address into host:port: a pasted page address
// ("http://10.0.100.5:8770/") loses its scheme and path, and an address without a port gets the field app's.
func normalizeFieldAddress(typed string) string {
	address := strings.TrimSpace(typed)
	if address == "" {
		return ""
	}
	if i := strings.Index(address, "://"); i >= 0 {
		address = address[i+3:]
	}
	if i := strings.IndexAny(address, "/?#"); i >= 0 {
		address = address[:i]
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		address = net.JoinHostPort(strings.Trim(address, "[]"), strconv.Itoa(fieldctl.FieldAppPort))
	}
	return address
}
