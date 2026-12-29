// The strip: one slim line along the top of the driver station screen on a programming or practice evening, with what
// matters beside an editor and a dashboard: the robot, its battery, the code that runs, the field's sensors, the practice
// clock, and how long this computer may still reach the robot. And what the screen is arranged for, which goes by what the
// field is used for.
//
// The strip only shows. It has no stop on it: the stops are the stop panel's and the Driver Station's, and a second red
// button somewhere else would only be missed. What Galaxia does not say, or keeps for people who sign in, is left out or
// said in words.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// How old an answer of Galaxia may be before the strip no longer goes by it.
	stripFresh = 4 * time.Second
	// What the field is used for changes seldom.
	useEvery = 10 * time.Second
	// From when on the end of this computer's access is something to act on, and to be warned of.
	accessSoon  = 24 * time.Hour
	accessClose = time.Hour
)

// stationStrip is what the strip has read, and its window.
type stationStrip struct {
	mutex    sync.Mutex
	robot    *galaxiaRobot
	practice *galaxiaPractice
	sensors  []galaxiaDevice
	// When each of these was read.
	robotAt, practiceAt, sensorsAt time.Time
	// Galaxia shows the robot to people who sign in only.
	robotClosed bool
	useAt       time.Time

	// Held while the window opens or closes: a press on Arrange and the app's own start can fall together.
	windowMutex sync.Mutex
	window      *desktop.Window
	release     func()
	place       dsctl.Rect
}

// The parts of Galaxia's answers (docs/openapi.yaml) that the strip shows. Galaxia before 1.3.0 has none of them.
type galaxiaRobot struct {
	Team      int      `json:"team"`
	Connected bool     `json:"connected"`
	Resting   bool     `json:"resting"`
	Enabled   *bool    `json:"enabled"`
	Mode      string   `json:"mode"`
	EStop     bool     `json:"eStop"`
	Battery   *float64 `json:"battery"`
	Code      *struct {
		Version string `json:"version"`
		Branch  string `json:"branch"`
		Changed bool   `json:"changed"`
		Built   string `json:"built"`
	} `json:"code"`
}

type galaxiaPractice struct {
	Active       bool    `json:"active"`
	State        string  `json:"state"`
	Phase        string  `json:"phase"`
	Driver       string  `json:"driver"`
	RemainingSec float64 `json:"remainingSec"`
}

type galaxiaDevice struct {
	Id       string `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Online   bool   `json:"online"`
	Firmware string `json:"firmware"`
	Channels []struct {
		Id     string `json:"id"`
		Name   string `json:"name"`
		Dir    string `json:"dir"`
		Type   string `json:"type"`
		Unit   string `json:"unit"`
		Safety bool   `json:"safety"`
		Value  any    `json:"value"`
	} `json:"channels"`
}

// stripItem is one thing on the strip, in words.
type stripItem struct {
	// robot, battery, code, sensor, practice or access.
	Kind string `json:"kind"`
	// What it is, small, and what it says.
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
	// "", "on" (enabled, a sensor that is on), "off", "warn" or "bad". It is never the only thing that says it.
	Level string `json:"level,omitempty"`
	// More, for a mouse that rests on it.
	Title string `json:"title,omitempty"`
	// The page of Galaxia that a press opens, as this app's own address.
	Link string `json:"link,omitempty"`
	// A press asks the field for more time.
	Ask bool `json:"ask,omitempty"`
	// The field wants to know that this was on the screen.
	Tell bool `json:"tell,omitempty"`
}

// stripFacts is what the strip is worked out from.
type stripFacts struct {
	now         time.Time
	team        int
	checks      checkFacts
	reach       reachView
	robot       *galaxiaRobot
	robotClosed bool
	practice    *galaxiaPractice
	practiceAt  time.Time
	sensors     []galaxiaDevice
	deviceId    string
}

func stripItems(facts stripFacts) []stripItem {
	items := []stripItem{facts.robotItem()}
	for _, item := range []*stripItem{facts.batteryItem(), facts.practiceItem(), facts.codeItem(), facts.accessItem()} {
		if item != nil {
			items = append(items, *item)
		}
	}
	return append(items, facts.sensorItems()...)
}

// said is what the robot said of itself, if it did just now and it is this driver station's robot.
func (facts stripFacts) said() *galaxiaRobot {
	if robot := facts.robot; robot != nil && robot.Connected && (facts.team == 0 || robot.Team == facts.team) {
		return robot
	}
	return nil
}

func (facts stripFacts) robotItem() stripItem {
	item := stripItem{Kind: "robot", Label: "Robot", Link: "/robot"}
	if facts.team > 0 {
		item.Label = fmt.Sprintf("Robot %d", facts.team)
	}
	if robot := facts.said(); robot != nil && robot.Enabled != nil {
		item.Title = "As the robot said a moment ago. Look at the Driver Station before you go near it."
		mode := map[string]string{"auto": "autonomous", "teleop": "driving", "test": "test"}[robot.Mode]
		switch {
		case robot.EStop:
			item.Text, item.Level = "E-stopped", "bad"
		case *robot.Enabled:
			item.Text, item.Level = strings.TrimSuffix("Enabled, "+mode, ", "), "on"
		default:
			item.Text, item.Level = "Disabled", "off"
		}
		return item
	}
	if !facts.checks.field.Found {
		item.Text, item.Level, item.Link = "Field not found", "warn", ""
		item.Title = facts.checks.field.Error
		return item
	}
	probe, health := facts.checks.robot, facts.checks.health(facts.checks.settings.Station)
	mode := facts.checks.mode()
	throughFms := mode != nil && mode.UsesFms
	linked := throughFms && health != nil && health.RobotLinked
	mine := facts.team > 0 && probe.team == facts.team
	switch {
	case linked || mine && probe.program:
		// It runs, and nobody here can say more. That it may be enabled is what matters.
		item.Text, item.Level = "On, may be enabled", "warn"
		item.Title = "Galaxia does not hear from the robot whether it is enabled. The Driver Station shows it."
		if facts.robotClosed {
			item.Title = "Galaxia shows the robot's state to people who sign in only. On the field computer, in Galaxia " +
				"Field, Access, this computer can get a role that may reach the robot."
		}
	case mine && probe.computer:
		item.Text, item.Level = "On, no code runs", "warn"
	case facts.team == 0:
		item.Text, item.Title = "Not known", "The field app does not say which team is here."
	default:
		item.Text, item.Title = "Does not answer", "Switched off, still starting, or this computer has no way to it."
	}
	return item
}

func (facts stripFacts) batteryItem() *stripItem {
	volts := 0.0
	if robot := facts.said(); robot != nil && robot.Battery != nil {
		volts = *robot.Battery
	} else if mode := facts.checks.mode(); mode != nil && mode.UsesFms {
		if health := facts.checks.health(facts.checks.settings.Station); health != nil && health.RobotLinked {
			volts = health.Battery
		}
	}
	if volts <= 0 { // No reading, not a flat battery.
		return nil
	}
	item := &stripItem{Kind: "battery", Label: "Battery", Text: fmt.Sprintf("%.1f V", volts)}
	// The stop panel's own limits (panel.js).
	switch {
	case volts < 11:
		item.Level, item.Text = "bad", item.Text+", low"
	case volts < 12:
		item.Level = "warn"
	}
	return item
}

var commitId = regexp.MustCompile(`^[0-9a-f]{8,40}$`)

func (facts stripFacts) codeItem() *stripItem {
	robot := facts.said()
	if robot == nil || robot.Code == nil || robot.Code.Version == "" && robot.Code.Branch == "" {
		return nil
	}
	version := robot.Code.Version
	if commitId.MatchString(version) {
		version = version[:7] // As git and GitHub show it.
	}
	item := &stripItem{Kind: "code", Label: "Code", Text: strings.TrimSpace(robot.Code.Branch + " " + version),
		Link: "/robot"}
	if robot.Code.Built != "" {
		item.Title = "Built " + robot.Code.Built + "."
	}
	if robot.Code.Changed {
		item.Text += ", changed"
		item.Title = strings.TrimSpace(item.Title + " Built with changes that were not committed.")
	}
	return item
}

func (facts stripFacts) practiceItem() *stripItem {
	practice := facts.practice
	if practice == nil || !practice.Active {
		return nil
	}
	item := &stripItem{Kind: "practice", Label: "Practice", Link: "/practice"}
	remaining := practice.RemainingSec
	switch practice.State {
	case "running":
		remaining -= facts.now.Sub(facts.practiceAt).Seconds()
		item.Label, item.Level = nonEmpty(practice.Phase, "Practice"), "on"
		item.Text = clock(remaining)
	case "countdown":
		item.Text, item.Level = "Starts now", "on"
	case "over":
		item.Text = "Run over"
	default:
		item.Text = clock(remaining) + ", not started"
	}
	if practice.Driver != "" {
		item.Text += ", " + practice.Driver
	}
	return item
}

// clock writes seconds as people read a match clock: rounded up, so that it shows 0:00 only at the end.
func clock(seconds float64) string {
	whole := int(math.Ceil(max(0, seconds)))
	return fmt.Sprintf("%d:%02d", whole/60, whole%60)
}

func (facts stripFacts) accessItem() *stripItem {
	joined := facts.reach.Join
	if joined == nil || joined.State != join.In || !joined.Confirmed || joined.Until == nil {
		return nil // Not let in, or without an end, as driver stations are.
	}
	left, ending := joined.Until.Sub(facts.now), facts.reach.Ending
	if ending != nil && ending.Over {
		return &stripItem{Kind: "access", Label: "Robot access", Level: "warn", Tell: !ending.Seen, Title: ending.Text,
			Ask: facts.reach.More == moreCan, Text: "is over. Disable the robot: it ends by " + ending.Latest.Local().Format("15:04")}
	}
	if left <= 0 {
		return nil // Galaxia Join says so itself in a moment.
	}
	item := &stripItem{Kind: "access", Label: "Robot access", Text: "ends in " + inWords(left),
		Title: "This computer reaches the robot until " + joined.Until.Local().Format("Monday 15:04") +
			". Then its address is taken off, and a robot driven from here stops."}
	if ending != nil {
		item.Tell, item.Title = !ending.Seen, nonEmpty(ending.Text, item.Title)
	}
	if left > accessSoon {
		return item
	}
	if left <= accessClose {
		item.Level = "warn"
	}
	switch facts.reach.More {
	case moreCan:
		item.Ask = true
	case moreAsked:
		item.Text += ", more is asked for"
	case moreNo:
		item.Text += ", the field said no to more"
	default:
		item.Title += " For longer, ask whoever runs the field."
	}
	return item
}

func inWords(left time.Duration) string {
	switch {
	case left > 48*time.Hour:
		return fmt.Sprintf("%d days", int(left.Hours()/24))
	case left >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(left.Hours()))
	case left >= time.Hour:
		return "1 hour"
	case left < time.Minute:
		return "less than a minute"
	}
	return fmt.Sprintf("%d min", int(left.Minutes()))
}

// sensorItems are the inputs of the field's devices, the ones that turn on and off first. The stop buttons of the field and
// of driver station apps are devices too, and are not for watching here.
func (facts stripFacts) sensorItems() []stripItem {
	var switches, others []stripItem
	for _, device := range facts.sensors {
		if device.State != "approved" || device.Firmware == "galaxia-ds" || device.Id == facts.deviceId {
			continue
		}
		inputs := 0
		for _, channel := range device.Channels {
			if channel.Dir == "in" && !channel.Safety {
				inputs++
			}
		}
		for _, channel := range device.Channels {
			if channel.Dir != "in" || channel.Safety {
				continue
			}
			item := stripItem{Kind: "sensor", Label: device.Name, Link: "/programming",
				Title: device.Id + "/" + channel.Id}
			if inputs > 1 || device.Name == "" {
				item.Label = strings.TrimSpace(device.Name + " " + nonEmpty(channel.Name, channel.Id))
			}
			value, isNumber := channel.Value.(float64)
			switch {
			case !device.Online:
				item.Text, item.Level = "not connected", "warn"
			case channel.Value == nil:
				item.Text = "nothing yet"
			case channel.Type == "digital" && isNumber:
				item.Text, item.Level = "off", "off"
				if value != 0 {
					item.Text, item.Level = "on", "on"
				}
			case isNumber:
				item.Text = strings.TrimSpace(fmt.Sprintf("%g %s", math.Round(value*100)/100, channel.Unit))
			default:
				item.Text = fmt.Sprint(channel.Value)
			}
			if channel.Type == "digital" {
				switches = append(switches, item)
			} else {
				others = append(others, item)
			}
		}
	}
	return append(switches, others...)
}

// stripState is the strip as its page shows it.
func (a *app) stripState() []stripItem {
	a.mutex.Lock()
	facts := stripFacts{now: time.Now(), deviceId: a.settings.DeviceId,
		checks: checkFacts{settings: *a.settings, field: a.field, robot: a.robot}}
	a.mutex.Unlock()
	facts.team, facts.reach = facts.checks.team(), a.reachState()
	strip := &a.strip
	strip.mutex.Lock()
	defer strip.mutex.Unlock()
	if facts.now.Sub(strip.robotAt) < stripFresh {
		facts.robot = strip.robot
	}
	if facts.now.Sub(strip.practiceAt) < stripFresh {
		facts.practice, facts.practiceAt = strip.practice, strip.practiceAt
	}
	if facts.now.Sub(strip.sensorsAt) < stripFresh {
		facts.sensors = strip.sensors
	}
	facts.robotClosed = strip.robotClosed
	return stripItems(facts)
}

// runStrip reads from Galaxia what the strip shows, while there is a strip, and what the field is used for.
func (a *app) runStrip(ctx context.Context) {
	for {
		a.readGalaxia(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (a *app) readGalaxia(ctx context.Context) {
	a.mutex.Lock()
	fms := ""
	if a.field.Found && a.field.State != nil && a.field.State.Fms.Running {
		fms = a.field.State.Fms.DriverStationUrl
	}
	a.mutex.Unlock()
	if fms == "" {
		return
	}
	strip := &a.strip
	strip.mutex.Lock()
	askUse := time.Since(strip.useAt) > useEvery
	strip.mutex.Unlock()
	if askUse {
		a.readUse(ctx, fms)
	}
	if !a.stripShown() {
		return
	}
	var group sync.WaitGroup
	read := func(path string, answer any, take func(status int)) {
		group.Add(1)
		go func() {
			defer group.Done()
			status := a.askGalaxia(ctx, fms, path, answer)
			strip.mutex.Lock()
			defer strip.mutex.Unlock()
			take(status)
		}()
	}
	var robot galaxiaRobot
	read("/api/v1/robot", &robot, func(status int) {
		strip.robotClosed = status == http.StatusUnauthorized || status == http.StatusForbidden
		if status == http.StatusOK {
			strip.robot, strip.robotAt = &robot, time.Now()
		}
	})
	var practice galaxiaPractice
	read("/api/v1/practice", &practice, func(status int) {
		if status == http.StatusOK {
			strip.practice, strip.practiceAt = &practice, time.Now()
		}
	})
	// The devices, and not the Programming page's own list: whoever asks for that one counts as somebody at that page, for
	// whom lights switched by hand stay on.
	var devices struct{ Devices []galaxiaDevice }
	read("/api/v1/devices", &devices, func(status int) {
		if status == http.StatusOK {
			strip.sensors, strip.sensorsAt = devices.Devices, time.Now()
		}
	})
	group.Wait()
}

// readUse keeps what the field is used for, also over a restart: the screen is arranged at the start, before the field has
// been heard, and in normal mode Galaxia may be closed.
func (a *app) readUse(ctx context.Context, fms string) {
	var answer struct{ Use string }
	status := a.askGalaxia(ctx, fms, "/api/v1/field-use", &answer)
	if status == 0 {
		return
	}
	a.strip.mutex.Lock()
	a.strip.useAt = time.Now()
	a.strip.mutex.Unlock()
	if status != http.StatusOK || !slices.Contains([]string{"programming", "practice", "event"}, answer.Use) {
		return // Galaxia before 1.3.0 has no such question, or it wants a sign-in.
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.settings.FieldUse == answer.Use {
		return
	}
	a.settings.FieldUse = answer.Use
	if err := a.settings.save(); err != nil {
		log.Printf("Keeping what the field is used for: %v", err)
	}
}

// askGalaxia reads one thing, and gives the status of the answer, or 0 without one that reads.
func (a *app) askGalaxia(ctx context.Context, fms, path string, answer any) int {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(fms, "/")+path, nil)
	if err != nil {
		return 0
	}
	response, err := a.client.Do(request)
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(answer) != nil {
		return 0
	}
	return response.StatusCode
}

// layoutAuto goes by what the field is used for; the other choices are dsctl's kinds.
const layoutAuto = ""

// layoutKind is what the screen is to be arranged for: as chosen, or by what the field is used for. A field that never said
// is arranged as for a match, as this app always did.
func (s *settings) layoutKind() string {
	if s.Layout != layoutAuto {
		return s.Layout
	}
	switch s.FieldUse {
	case "programming":
		return dsctl.KindProgramming
	case "practice":
		return dsctl.KindPractice
	}
	return dsctl.KindMatch
}

func validLayout(layout string) bool {
	return slices.Contains([]string{layoutAuto, dsctl.KindMatch, dsctl.KindPractice, dsctl.KindProgramming}, layout)
}

func (a *app) stripShown() bool {
	a.strip.windowMutex.Lock()
	defer a.strip.windowMutex.Unlock()
	return a.strip.window != nil || !dsctl.Supported // Away from Windows its page is opened by hand.
}

// stripPlace is where the strip is now, or nothing.
func (a *app) stripPlace() dsctl.Rect {
	a.strip.windowMutex.Lock()
	defer a.strip.windowMutex.Unlock()
	return a.strip.place
}

// openStrip shows the strip where the layout puts it. Without a line of its own in the layout there is none.
func (a *app) openStrip(place dsctl.Rect) {
	strip := &a.strip
	strip.windowMutex.Lock()
	defer strip.windowMutex.Unlock()
	if strip.window != nil && strip.place == place && dsctl.FindWindowByTitle(dsctl.StripTitle) != nil {
		return
	}
	strip.closeLocked()
	if place.Height == 0 || !desktop.NativeAvailable() {
		// A browser's window has a title bar as high as the strip.
		return
	}
	window, err := desktop.Open(desktop.Options{Title: dsctl.StripTitle,
		URL:    fmt.Sprintf("http://localhost:%d/strip.html", a.port),
		Placed: true, X: place.X, Y: place.Y, Width: place.Width, Height: place.Height})
	if err != nil {
		log.Printf("Opening the strip: %v", err)
		return
	}
	strip.window, strip.release, strip.place = window, func() {}, place
	if shown := dsctl.FindWindowByTitle(dsctl.StripTitle); shown != nil && window.Native() {
		shown.Frameless()
		if strip.release, err = shown.Dock(place); err != nil {
			log.Printf("The strip can be covered by other windows: %v", err)
		}
	}
	go func() {
		<-window.Done() // Closed past this app, such as with Alt+F4: its line goes back all the same.
		strip.windowMutex.Lock()
		defer strip.windowMutex.Unlock()
		if strip.window == window {
			strip.release()
			strip.window, strip.release, strip.place = nil, nil, dsctl.Rect{}
		}
	}()
}

func (a *app) closeStrip() {
	a.strip.windowMutex.Lock()
	defer a.strip.windowMutex.Unlock()
	a.strip.closeLocked()
}

// closeLocked gives the strip's line back first: Windows keeps it free for a window that is gone.
func (strip *stationStrip) closeLocked() {
	if strip.window == nil {
		return
	}
	strip.release()
	strip.window.Close()
	strip.window, strip.release, strip.place = nil, nil, dsctl.Rect{}
}

func (a *app) stripRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/strip", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, map[string]any{"items": a.stripState()})
	})
	mux.HandleFunc("POST /api/strip/hide", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
		go a.closeStrip() // The answer first: the page that asked goes with it.
	})
}

// galaxiaPages are the pages of Galaxia that open from here. Each asks for a sign-in itself where the field has accounts.
var galaxiaPages = []string{"practice", "robot", "programming"}
