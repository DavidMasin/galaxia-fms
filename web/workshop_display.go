// The workshop screen: a display for the TV in the room on programming and practice evenings. It shows the robot, its
// battery and code, the practice clock and what needs somebody, by what the field is used for.
//
// Like every display it asks nobody to sign in, so what it is sent is chosen here, field by field: no names of people,
// no text that people or the robot's program wrote freely, and nothing of a robot at an event, where other teams look
// at it too. It only shows, and changes nothing.
//
// Some of it comes from routes that this Galaxia may not have. It asks for those as any program would, and leaves out
// what is not there.

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	workshopPeriod = 500 * time.Millisecond
	// The page counts silence longer than a few of these as a lost connection, and then says nothing about the robot.
	workshopHeartbeat = 2 * time.Second
	// How often the field app and the other parts of Galaxia are asked, and how long one round may take.
	workshopAskPeriod = 3 * time.Second
	workshopAskLimit  = 5 * time.Second
	// What was learned from them is not shown for longer than this without a new answer.
	workshopAskedLasts = 15 * time.Second
	workshopMostLines  = 5
	// How long a sentence from another part of Galaxia may be.
	workshopMostLetters = 120
	// How long a run is still shown on a field that is not there for practice.
	workshopRunLasts = 5 * time.Minute
)

// workshopMessage is everything on the screen. A part that is null has no tile.
type workshopMessage struct {
	Now       time.Time          `json:"now"`
	Clock     string             `json:"clock"` // As the field's computer shows it: a TV's own is often wrong.
	Use       string             `json:"use"`
	Robot     *workshopRobot     `json:"robot"`
	Code      *workshopCode      `json:"code"`
	Battery   *workshopBattery   `json:"battery"`
	Check     *workshopCheck     `json:"check"`
	Practice  *workshopPractice  `json:"practice"`
	Match     string             `json:"match"` // What is on the field, at an event.
	Devices   *workshopDevices   `json:"devices"`
	Cameras   *workshopCameras   `json:"cameras"`
	Computers *workshopComputers `json:"computers"`
	Join      *workshopJoin      `json:"join"`
}

type workshopRobot struct {
	Team      int      `json:"team"`
	Connected bool     `json:"connected"`
	Age       float64  `json:"age"`     // Seconds since the robot last said anything.
	Enabled   *bool    `json:"enabled"` // Null when it is not known.
	Mode      string   `json:"mode"`
	EStop     bool     `json:"eStop"`
	Resting   bool     `json:"resting"`
	Problem   string   `json:"problem"`
	Battery   *float64 `json:"battery"`
	Low       bool     `json:"low"`    // The battery, at rest.
	Alerts    int      `json:"alerts"` // Warnings and errors of its program, whose words are the program's own.
}

type workshopCode struct {
	Version string     `json:"version"`
	Branch  string     `json:"branch"`
	Changed bool       `json:"changed"`
	Since   *time.Time `json:"since"`
}

type workshopBattery struct {
	Name   string `json:"name"`
	Advice string `json:"advice"`
	Urgent bool   `json:"urgent"`
}

type workshopLine struct {
	State string `json:"state"`
	Words string `json:"words"`
}

type workshopCheck struct {
	Lines    []workshopLine `json:"lines"` // Those that are not ok, the worst first.
	Total    int            `json:"total"`
	Wrong    int            `json:"wrong"`
	NotKnown int            `json:"notKnown"`
}

type workshopPractice struct {
	State        string           `json:"state"`
	RobotsHeld   bool             `json:"robotsHeld"`
	Part         string           `json:"part"`
	Phase        string           `json:"phase"`
	RemainingSec float64          `json:"remainingSec"`
	StartsAt     *time.Time       `json:"startsAt"` // While it counts down to the start.
	Marks        int              `json:"marks"`
	WaitingFor   []string         `json:"waitingFor"`
	Drill        *workshopDrill   `json:"drill"` // Nil for a part of the match.
	Last         *workshopLastRun `json:"last"`
}

type workshopDrill struct {
	Count   int    `json:"count"`
	Goal    int    `json:"goal"`   // 0 for as many as fit.
	Target  string `json:"target"` // Where to drive to now.
	Problem string `json:"problem"`
}

type workshopLastRun struct {
	EndedAt    time.Time       `json:"endedAt"`
	Part       string          `json:"part"`
	Seconds    float64         `json:"seconds"`
	Stopped    bool            `json:"stopped"`
	Marks      int             `json:"marks"`
	MinBattery float64         `json:"minBattery"`
	Scores     []workshopScore `json:"scores"`
	Result     string          `json:"result"` // What a drill came to.
}

type workshopScore struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type workshopDevices struct {
	Total int      `json:"total"`
	Quiet []string `json:"quiet"`
	More  int      `json:"more"` // Quiet ones that are not named.
}

type workshopComputers struct {
	LetIn   int `json:"letIn"`
	Here    int `json:"here"`
	Waiting int `json:"waiting"`
}

type workshopJoin struct {
	Url   string `json:"url"`
	Words string `json:"words"`
}

// workshopAsked is what the field app and the parts of Galaxia that are asked over their routes said last.
type workshopAsked struct {
	at        time.Time
	code      *workshopCode
	battery   *workshopBattery
	check     *workshopCheck
	computers *workshopComputers
	join      *workshopJoin
}

// workshopScreens collects what is shown, once for all screens and only while there is one.
type workshopScreens struct {
	*Web
	routes *routeMux

	mutex    sync.Mutex // Guards the rest, and what the notifier sends.
	notifier *websocket.Notifier
	message  *workshopMessage
	asked    workshopAsked
	watching int
	work     sync.WaitGroup // What collects.
	stop     context.CancelFunc
}

func (web *Web) addWorkshopRoutes(mux *routeMux) *workshopScreens {
	screens := &workshopScreens{Web: web, routes: mux}
	screens.notifier = websocket.NewNotifier("workshop", func() any { return screens.message })
	screens.notifier.SetProducerLocker(&screens.mutex)
	mux.HandleFunc("GET /displays/workshop", web.workshopDisplayHandler)
	mux.HandleFunc("GET /displays/workshop/websocket", screens.websocketHandler)
	return screens
}

func (web *Web) workshopDisplayHandler(w http.ResponseWriter, r *http.Request) {
	if !web.enforceDisplayConfiguration(w, r, nil) {
		return
	}
	template, err := web.parseFiles("templates/workshop_display.html")
	if err == nil {
		err = template.ExecuteTemplate(w, "workshop_display.html", struct {
			*model.EventSettings
			FieldName string
		}{web.arena.EventSettings, web.fieldInfo().Name})
	}
	if err != nil {
		handleWebErr(w, err)
	}
}

func (screens *workshopScreens) websocketHandler(w http.ResponseWriter, r *http.Request) {
	display, err := screens.registerDisplay(r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer screens.arena.MarkDisplayDisconnected(display.DisplayConfiguration.Id)
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	defer screens.watch()()
	ws.HandleNotifiers(display.Notifier, screens.notifier, screens.arena.ReloadDisplaysNotifier)
}

// watch collects while at least one screen is open. What it returns ends that for one screen.
func (screens *workshopScreens) watch() func() {
	screens.mutex.Lock()
	defer screens.mutex.Unlock()
	if screens.watching++; screens.watching == 1 {
		ctx, stop := context.WithCancel(context.Background())
		screens.stop = stop
		// What a screen showed before is not how things are now.
		screens.message, screens.asked = nil, workshopAsked{}
		screens.work.Go(func() { screens.collect(ctx) })
		screens.work.Go(func() { screens.ask(ctx) })
	}
	return func() {
		screens.mutex.Lock()
		defer screens.mutex.Unlock()
		if screens.watching--; screens.watching == 0 {
			screens.stop()
		}
	}
}

// every calls what is given at once and then each period, until the context ends.
func every(ctx context.Context, period time.Duration, look func()) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for ctx.Err() == nil {
		look()
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (screens *workshopScreens) collect(ctx context.Context) {
	var last []byte
	var sent time.Time
	every(ctx, workshopPeriod, func() {
		message := screens.lookForWorkshop()
		screens.mutex.Lock()
		defer screens.mutex.Unlock()
		if ctx.Err() != nil {
			return
		}
		if asked := screens.asked; message.Use != model.UseEvent && time.Since(asked.at) < workshopAskedLasts {
			message.addAsked(asked)
		}
		encoded, err := json.Marshal(message)
		if err != nil {
			log.Printf("Workshop screen: %v", err)
			return
		}
		now := time.Now()
		message.Now = now
		screens.message = message
		if !bytes.Equal(encoded, last) || now.Sub(sent) >= workshopHeartbeat {
			last, sent = encoded, now
			screens.notifier.Notify()
		}
	})
}

func (message *workshopMessage) addAsked(asked workshopAsked) {
	message.Battery, message.Check = asked.battery, asked.check
	message.Computers, message.Join = asked.computers, asked.join
	if message.Robot == nil || !message.Robot.Connected {
		message.Check = nil // What was wrong with a robot that is off now says nothing.
	}
	if asked.code != nil && message.Robot != nil && message.Robot.Connected {
		if message.Code == nil {
			message.Code = asked.code
		} else if sameVersion(message.Code.Version, asked.code.Version) {
			message.Code.Since = asked.code.Since
		}
	}
}

// sameVersion compares two commits, of which either may be shortened.
func sameVersion(one, other string) bool {
	one, other = strings.TrimSuffix(one, "…"), strings.TrimSuffix(other, "…")
	return one == other || one != "" && other != "" && (strings.HasPrefix(one, other) || strings.HasPrefix(other, one))
}

// lookForWorkshop gathers what this program knows by itself.
func (web *Web) lookForWorkshop() *workshopMessage {
	message := &workshopMessage{Clock: time.Now().Format("15:04")}
	web.arena.Do(func() {
		if message.Use = web.fieldUse(); message.Use == model.UseEvent {
			message.Match = web.arena.CurrentMatch.LongName
		}
		message.Practice = web.workshopPractice(message.Use)
	})
	message.Devices, message.Cameras = web.workshopDevices(), web.workshopCameras()
	if message.Use != model.UseEvent {
		message.Robot, message.Code = web.workshopRobot()
	}
	return message
}

func (web *Web) workshopRobot() (*workshopRobot, *workshopCode) {
	status := web.arena.Robot.Status()
	robot := &workshopRobot{
		Team: status.Team, Connected: status.Connected, Enabled: status.Enabled, Mode: status.Mode, EStop: status.EStop,
		Resting: status.Resting, Problem: status.Problem,
	}
	if status.Age != nil {
		robot.Age = *status.Age
	}
	if status.Battery != nil {
		battery := math.Round(*status.Battery*10) / 10
		robot.Battery = &battery
		// A battery always sags while the robot drives.
		robot.Low = status.Enabled != nil && !*status.Enabled && battery < model.DefaultPreMatchMinBatteryVolts
	}
	if status.Enabled != nil {
		for _, alert := range status.Alerts {
			if alert.Level != "info" {
				robot.Alerts++
			}
		}
	}
	if status.Code == nil || !status.Connected {
		return robot, nil
	}
	return robot, codeForWorkshop(status.Code.Version, status.Code.Branch, status.Code.Changed)
}

// codeForWorkshop gives what a program says of its version, cut to what a version and a branch need: it could say
// anything.
func codeForWorkshop(version, branch string, changed bool) *workshopCode {
	code := &workshopCode{Version: cutText(version, 12), Branch: cutText(branch, 40), Changed: changed}
	if code.Version == "" && code.Branch == "" {
		return nil
	}
	return code
}

// cutText keeps the beginning of a text, on one line.
func cutText(text string, most int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	runes = slices.DeleteFunc(runes, func(letter rune) bool { return !unicode.IsPrint(letter) })
	if len(runes) <= most {
		return string(runes)
	}
	return string(runes[:most]) + "…"
}

func (web *Web) workshopDevices() *workshopDevices {
	devices := &workshopDevices{Quiet: []string{}}
	for _, info := range web.arena.Devices.Devices() {
		if info.BuiltIn || info.State != model.DeviceApproved {
			continue
		}
		devices.Total++
		if info.Online {
			continue
		}
		if len(devices.Quiet) == workshopMostLines {
			devices.More++
			continue
		}
		devices.Quiet = append(devices.Quiet, info.Name)
	}
	if devices.Total == 0 {
		return nil
	}
	return devices
}

// workshopPractice is driver practice without the names of who drives. Outside practice evenings it is there only
// during a run and for a while after it. The arena's lock is held.
func (web *Web) workshopPractice(use string) *workshopPractice {
	practice := web.arena.Practice()
	running := practice.State == "countdown" || practice.State == "running"
	if use != model.UsePractice && !running {
		run := practice.LastRun
		if run == nil || !practice.Active || time.Since(runEnd(run)) > workshopRunLasts {
			return nil
		}
	}
	view := &workshopPractice{
		State: practice.State, RobotsHeld: practice.RobotsHeld, Phase: practice.Phase, RemainingSec: practice.RemainingSec,
		Marks: len(practice.Marks), WaitingFor: []string{}, Last: web.workshopLastRun(practice),
	}
	if practice.State == "countdown" {
		view.StartsAt = practice.StartedAt
	}
	if practice.State == "waiting" {
		view.WaitingFor = append(view.WaitingFor, practice.WaitingFor[:min(len(practice.WaitingFor), 3)]...)
	}
	for _, part := range practice.Parts {
		if part.Id == practice.Part {
			view.Part = cutText(part.Name, 40)
		}
	}
	view.addDrill(practice)
	return view
}

// addDrill adds how a drill goes and what the last one came to, where this Galaxia has drills. It reads the practice
// message as a page would, and takes nothing that says who drove or how well that is for them.
func (view *workshopPractice) addDrill(practice any) {
	var message struct {
		Drill *struct {
			Count, Goal int
			Target      struct{ Name string }
			Problem     string
		}
		LastRun struct{ Result struct{ Text string } }
	}
	encoded, err := json.Marshal(practice)
	if err != nil || json.Unmarshal(encoded, &message) != nil {
		return
	}
	if drill := message.Drill; drill != nil {
		view.Drill = &workshopDrill{
			drill.Count, drill.Goal, cutText(drill.Target.Name, 40), cutText(drill.Problem, workshopMostLetters),
		}
	}
	if view.Last != nil {
		view.Last.Result = cutText(message.LastRun.Result.Text, 40)
	}
}

func runEnd(run *model.PracticeRun) time.Time {
	return run.StartedAt.Add(time.Duration(run.Seconds * float64(time.Second)))
}

func (web *Web) workshopLastRun(practice *field.PracticeMessage) *workshopLastRun {
	run := practice.LastRun
	if run == nil {
		return nil
	}
	last := &workshopLastRun{
		EndedAt: runEnd(run), Part: cutText(run.PartName, 40), Seconds: run.Seconds, Stopped: run.Stopped,
		Marks: len(run.Marks), MinBattery: run.MinBattery, Scores: []workshopScore{},
	}
	if run.GameId != web.arena.Game.ID {
		return last // The alliances were another game's.
	}
	for index, alliance := range web.arena.Game.Alliances.List {
		score, scored := run.Score[alliance.ID]
		if scored && slices.ContainsFunc(web.arena.AllianceStationIds(index), func(station string) bool {
			return run.Teams[station] != 0
		}) {
			last.Scores = append(last.Scores, workshopScore{alliance.Name, score})
		}
	}
	return last
}

// ask asks the field app and the other parts of Galaxia, away from the rest: any of them may take a while.
func (screens *workshopScreens) ask(ctx context.Context) {
	every(ctx, workshopAskPeriod, func() {
		var use, port string
		var addresses []string
		screens.arena.Do(func() { use = screens.fieldUse() })
		if use == model.UseEvent {
			return
		}
		asked := workshopAsked{}
		round, cancel := context.WithTimeout(ctx, workshopAskLimit)
		defer cancel()
		asked.code = screens.askCode(round)
		asked.battery = screens.askBattery(round)
		asked.check = screens.askCheck(round)
		var computers fieldctl.RobotComputers
		if askFieldApp(round, "GET", "/api/robot-computers", nil, &computers) == nil {
			asked.computers = countComputers(computers)
			addresses = localIpv4Addresses()
			port = strconv.Itoa(fieldctl.FieldAppPort)
			page := net.JoinHostPort(deviceHostCandidates("", addresses)[0], port) + "/join"
			asked.join = &workshopJoin{Url: "http://" + page, Words: page}
			var join struct{ Page, Short string }
			if screens.askOwn(round, "/api/v1/join", &join) && isWebAddress(join.Page) {
				asked.join = &workshopJoin{Url: join.Page, Words: page}
				if join.Short != "" {
					asked.join.Words = join.Short
				}
			}
		}
		asked.at = time.Now()
		screens.mutex.Lock()
		defer screens.mutex.Unlock()
		if ctx.Err() == nil {
			screens.asked = asked
		}
	})
}

func isWebAddress(text string) bool {
	address, err := url.Parse(text)
	return err == nil && address.Host != "" && (address.Scheme == "http" || address.Scheme == "https")
}

func countComputers(computers fieldctl.RobotComputers) *workshopComputers {
	count := &workshopComputers{LetIn: len(computers.Computers), Waiting: len(computers.Waiting)}
	for _, computer := range computers.Computers {
		if computer.Here {
			count.Here++
		}
	}
	return count
}

func (screens *workshopScreens) askCode(ctx context.Context) *workshopCode {
	var answer struct {
		Running *struct {
			Version, Branch string
			Changed         bool
			Starts          []time.Time
		}
	}
	if !screens.askOwn(ctx, "/api/v1/robot/code", &answer) || answer.Running == nil {
		return nil
	}
	running := answer.Running
	code := codeForWorkshop(running.Version, running.Branch, running.Changed)
	if code != nil && len(running.Starts) > 0 {
		code.Since = &running.Starts[len(running.Starts)-1]
	}
	return code
}

func (screens *workshopScreens) askBattery(ctx context.Context) *workshopBattery {
	var answer struct {
		Current *struct{ Name string }
		Advice  struct{ Level, Words string }
	}
	if !screens.askOwn(ctx, "/api/v1/batteries", &answer) {
		return nil
	}
	battery := &workshopBattery{Urgent: answer.Advice.Level == "now"}
	if answer.Current != nil {
		battery.Name = cutText(answer.Current.Name, 20)
	}
	if answer.Advice.Level != "" {
		battery.Advice = cutText(answer.Advice.Words, workshopMostLetters)
	}
	return battery
}

// workshopCheckLines are the lines of the robot check whose words are Galaxia's own. Of any other one, which may name a
// person or a computer, or say what the program wrote, the screen has the name only.
var workshopCheckLines = []string{
	"robot", "stop", "driver_station", "battery", "brownouts", "can", "loop", "radio", "delay", "lost", "clock", "disk",
}

func (screens *workshopScreens) askCheck(ctx context.Context) *workshopCheck {
	var answer struct {
		Lines    []struct{ Id, Name, State, Words string }
		NotKnown []struct{}
	}
	if !screens.askOwn(ctx, "/api/v1/robot/check", &answer) || len(answer.Lines) == 0 {
		return nil
	}
	check := &workshopCheck{Lines: []workshopLine{}, Total: len(answer.Lines), NotKnown: len(answer.NotKnown)}
	for _, state := range []string{"bad", "warn"} {
		for _, line := range answer.Lines {
			if line.State != state {
				continue
			}
			check.Wrong++
			if len(check.Lines) < workshopMostLines {
				words := line.Name
				if slices.Contains(workshopCheckLines, line.Id) {
					words = strings.TrimPrefix(line.Name+": "+line.Words, ": ")
				}
				check.Lines = append(check.Lines, workshopLine{line.State, cutText(words, workshopMostLetters)})
			}
		}
	}
	return check
}

// workshopReader is under what askOwn's requests carry who asks. Only code of this package can put it there.
type workshopReader struct{}

// askOwn reads one of Galaxia's own routes, as somebody who may watch and may see the robot. It returns false when this
// Galaxia has no such route or it has nothing to say.
func (screens *workshopScreens) askOwn(ctx context.Context, path string, answer any) bool {
	if !slices.Contains(screens.routes.patterns, "GET "+path) {
		return false
	}
	who := &identity{
		Name: "workshop screen", Role: model.RoleReadOnly, Token: true,
		Permissions: []model.Permission{model.PermView, model.PermRobot},
	}
	request, err := http.NewRequestWithContext(context.WithValue(ctx, workshopReader{}, who), "GET", path, nil)
	if err != nil {
		return false
	}
	said := &keptAnswer{header: http.Header{}, status: http.StatusOK}
	screens.routes.ServeHTTP(said, request)
	if said.status != http.StatusOK {
		return false
	}
	if err = json.Unmarshal(said.body.Bytes(), answer); err != nil {
		log.Printf("Workshop screen: the answer of %s does not read: %v", path, err)
		return false
	}
	return true
}

// keptAnswer is an http.ResponseWriter that keeps what a handler answers.
type keptAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (answer *keptAnswer) Header() http.Header            { return answer.header }
func (answer *keptAnswer) WriteHeader(status int)         { answer.status = status }
func (answer *keptAnswer) Write(data []byte) (int, error) { return answer.body.Write(data) }
