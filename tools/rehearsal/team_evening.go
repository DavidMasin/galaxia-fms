// The evening of the team itself, which is what the field is used for most: normal mode, no schedule, a robot whose
// driver station has it. A programmer's new laptop is let in, the robot's program is read and recorded, the field's
// sensors and lamps work for robot code, and then a driver practises:
//
//	sudo go run ./tools/rehearsal -team
//
// Like the other evening on a network (evening.go) it needs Linux and root, and nothing leaves the computer. The robot is
// only its network: a place for code, and a program's NetworkTables. Galaxia cannot stop such a robot, and has to say so.

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// The programs of the team's evening.
var teamEveningPrograms = []string{".", "./cmd/galaxia-field", "./cmd/galaxia-join"}

const (
	ownTeam      = 9991
	robotAddress = "10.99.91.2"
	joinPagePort = 8775
)

type teamEvening struct {
	*evening
	robot      *computer
	joiner     *program
	code       *robotCode
	programmer *phone // Works on the robot, and may let nobody in.
	mentor     *phone // May let computers in.
	driver     *phone // Runs practice.
	key        string // The laptop's.
	runs       []string
}

func playTeamEvening(repository, programs string, out io.Writer) (findings []finding, err error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return nil, errNoNetwork
	}
	folder, err := os.MkdirTemp("", "galaxia-team-evening-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	plugged, err := newWiring(folder)
	if err != nil {
		return nil, err
	}
	defer plugged.close()
	e := &teamEvening{evening: &evening{programs: programs, rehearsal: &rehearsal{
		out: out, boards: map[string]*board{}, robots: map[string]*robot{}, live: map[string]int{},
	}}}
	for i, one := range []struct {
		to        **computer
		name      string
		addresses []string
	}{
		{&e.field, "field", []string{fieldAddress, "192.168.69.5"}},
		{&e.radio, "radio", []string{"192.168.69.1"}},
		{&e.robot, "robot", []string{robotAddress}},
		{&e.laptop, "laptop", []string{"10.0.100.60"}},
		{&e.visitor, "visitor", []string{"10.0.100.70"}},
	} {
		if *one.to, err = plugged.add(one.name, byte(i+1), one.addresses...); err != nil {
			return nil, err
		}
	}
	// In normal mode nothing leads from the field's network to the robot's: a computer needs an address there.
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
		if e.joiner != nil {
			e.joiner.kill()
		}
	}()
	defer func() {
		findings = e.findings
		if stop := recover(); stop != nil {
			if _, ours := stop.(given); !ours {
				panic(stop)
			}
			e.check("the evening comes to its end", func() error { return errors.New("it had to stop here") })
			findings = e.findings
			for name, one := range e.programsRunning() {
				fmt.Fprintf(out, "\nThe last lines of the %s:\n%s\n", name, lastLines(one.output.String(), 15))
			}
		}
	}()
	e.switchOn()
	e.newLaptop()
	e.robotPage()
	e.sensorsForCode()
	e.practise()
	e.tonightsParts()
	e.powerCut()
	e.goHome()
	return e.findings, nil
}

func (e *teamEvening) programsRunning() map[string]*program {
	programs := e.running()
	if e.joiner != nil {
		programs["laptop's program"] = e.joiner
	}
	return programs
}

// makeTeam makes the database of a field with one team and no schedule.
func (f *fms) makeTeam() error {
	db, err := model.OpenDatabase(filepath.Join(f.folder, "event.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	settings, err := db.GetEventSettings()
	if err != nil {
		return err
	}
	settings.Name, settings.GameId, settings.CountdownMode = "Our field", rehearsalGame, model.CountdownGame
	settings.TbaDownloadEnabled = false
	settings.DeviceMqttPort, settings.DeviceMqttWsPort = f.mqttPort, 0
	return errors.Join(db.UpdateEventSettings(settings), db.CreateTeam(&model.Team{Id: ownTeam, Nickname: "Our team"}))
}

// normalRadio is the field radio as a plain access point for the robot.
func normalRadio() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(object{
			"version": fieldctl.RadioFirmwareVersion, "status": "ACTIVE", "mode": "TEAM_ACCESS_POINT", "teamNumber": ownTeam,
			"networkStatus6": object{"isLinked": true, "ssid": fmt.Sprint(ownTeam)},
		})
	})
}

// robotCode is the robot's program, as far as anybody on the network sees it.
type robotCode struct {
	mu      sync.Mutex
	tables  *nt4.Server
	word    int64
	battery float64
	stop    chan struct{}
	done    sync.WaitGroup
}

func newRobotCode() *robotCode {
	code := &robotCode{stop: make(chan struct{}), battery: 12.6}
	code.deploy("a41b205c0d", "arm")
	code.done.Add(1)
	go func() {
		defer code.done.Done()
		for {
			select {
			case <-code.stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			code.mu.Lock()
			battery := code.battery
			if code.word != 0 {
				battery -= 1.5
			}
			code.tables.Set("/FMSInfo/FMSControlWord", "int", "", code.word|32)
			code.tables.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", battery+float64(time.Now().UnixMilli()%7)/100)
			code.mu.Unlock()
		}
	}()
	return code
}

// deploy puts other code on the robot: its program starts again, and every connection to it is lost.
func (code *robotCode) deploy(version, branch string) {
	code.mu.Lock()
	defer code.mu.Unlock()
	old := code.tables
	code.tables, code.word = nt4.NewServer(), 0
	for name, value := range map[string]string{
		"ProjectName": "our-robot", "GitSHA": version, "GitBranch": branch, "GitDirty": "All changes committed",
		"BuildDate": time.Now().Format("2006-01-02 15:04:05"),
	} {
		code.tables.Set("/Robot/Metadata/"+name, "string", "", value)
	}
	if old != nil {
		old.DropAll()
	}
}

func (code *robotCode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	code.now().ServeHTTP(w, r)
}

func (code *robotCode) now() *nt4.Server {
	code.mu.Lock()
	defer code.mu.Unlock()
	return code.tables
}

const (
	disabledWord = 0
	teleopWord   = 1
	autoWord     = 3
)

// becomes is the driver, who enables or disables the robot on the Driver Station.
func (code *robotCode) becomes(word int64) {
	code.mu.Lock()
	defer code.mu.Unlock()
	code.word = word
}

func (code *robotCode) end() {
	close(code.stop)
	code.done.Wait()
}

// has says whether this Galaxia has a page or a route: the parts of an evening come one after the other.
func (e *teamEvening) has(path string) bool {
	response, err := e.admin.request(path)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	// An unknown page is the first page.
	page, _ := io.ReadAll(response.Body)
	return response.StatusCode != http.StatusNotFound && (path == "/" || !strings.Contains(string(page), "home-title"))
}

func (p *phone) request(path string) (*http.Response, error) {
	request, err := http.NewRequest("GET", "http://"+p.address()+path, nil)
	if err != nil {
		return nil, err
	}
	if p.token != "" {
		request.Header.Set("Authorization", "Bearer "+p.token)
	}
	return p.client().Do(request)
}

func (e *teamEvening) switchOn() {
	e.begin("The team's own field, in normal mode")
	e.code = newRobotCode()
	e.must("the radio is the robot's access point, and the robot is on", func() error {
		quiet := func(listener net.Listener) {
			for {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				connection.Close()
			}
		}
		return errors.Join(
			e.radio.listen(80, func(listener net.Listener) { _ = http.Serve(listener, normalRadio()) }),
			e.robot.listen(5810, func(listener net.Listener) { _ = http.Serve(listener, e.code) }),
			e.robot.listen(22, quiet), // Where code goes to.
		)
	})
	e.must("the FMS starts, and the first account is made there", func() error {
		if err := e.fms.start(); err != nil {
			return err
		}
		answer, err := e.here(e.field, e.fms.httpPort).post("/api/v1/auth/setup", object{
			"username": "owner", "password": "a-long-password", "name": "Owner", "device": "Rehearsal",
		})
		if err == nil {
			e.admin = &phone{fms: e.fms, who: "owner", from: e.laptop, token: fmt.Sprint(answer["token"])}
		}
		return err
	})
	e.nobody = &phone{fms: e.fms, who: "nobody", from: e.laptop}
	e.must("a programmer, a mentor and a driver get accounts", func() error {
		robot := object{"robot": true, "robot_code": true, "devices": true}
		for _, one := range []struct {
			name, role string
			may        object
			to         **phone
		}{
			{"programmer", "read-only", robot, &e.programmer},
			{"mentor", "read-only", object{"robot": true, "robot_code": true, "let_in": true}, &e.mentor},
			{"driver", "operator", object{}, &e.driver},
		} {
			answer, err := e.admin.post("/api/v1/accounts", object{
				"username": one.name, "password": "a-long-password", "name": one.name, "role": one.role,
			})
			if err != nil {
				return fmt.Errorf("%s: %w", one.name, err)
			}
			if _, err = e.admin.send("PATCH", fmt.Sprintf("/api/v1/accounts/%v", at(answer, "account", "id")),
				object{"permissions": one.may}); err != nil {
				return fmt.Errorf("%s, account %v: %w", one.name, answer, err)
			}
			if *one.to, err = e.signIn(one.name); err != nil {
				return fmt.Errorf("%s: %w", one.name, err)
			}
		}
		e.viewer = e.programmer
		return nil
	})
	e.must("the field app starts, and sees normal mode", func() error {
		profile := fieldctl.DefaultProfile()
		profile.SetPath(filepath.Join(e.fms.folder, "galaxia-field.yaml"))
		profile.Adapter, profile.Fms.Exe = "eth0", filepath.Join(e.fms.folder, "galaxia-fms")
		profile.Switch.Model = "A switch that is set by hand"
		profile.RobotRadio.TeamNumber, profile.RobotRadio.WpaKey6 = ownTeam, "rehearsal9991"
		if err := profile.Save(); err != nil {
			return err
		}
		if err := e.start(&e.fieldApp, e.field, "galaxia-field", "-no-window", "-profile", profile.Path()); err != nil {
			return err
		}
		return says(e.atField(), "/api/state", "normal", 15*time.Second, "mode")()
	})
	e.must("so the driver stations are in control, and Galaxia knows that", func() error {
		return within(15*time.Second, func() error { return e.inControl(true) })
	})
	e.check("the first page is the programmers', as nobody made a schedule", says(e.admin, "/api/v1/field-use", "programming", 0, "use"))
}

// A computer that was never here

func (e *teamEvening) atLaptop() *phone { return e.here(e.laptop, joinPagePort) }

func (e *teamEvening) laptopIs(what string, is func(join.Status) bool) func() error {
	return func() error {
		return within(30*time.Second, func() error {
			data, err := e.atLaptop().fetch("/api/status")
			if err != nil {
				return err
			}
			var status join.Status
			if err = json.Unmarshal(data, &status); err != nil {
				return err
			}
			if !is(status) {
				return fmt.Errorf("it is not %s: %s", what, data)
			}
			return nil
		})
	}
}

func (e *teamEvening) laptopStatus() (join.Status, error) {
	var status join.Status
	data, err := e.atLaptop().fetch("/api/status")
	if err == nil {
		err = json.Unmarshal(data, &status)
	}
	return status, err
}

func (e *teamEvening) newLaptop() {
	e.begin("A laptop that was never here")
	robot := robotAddress + ":5810"
	e.check("it cannot reach the robot", func() error {
		if e.laptop.opens(robot) == nil {
			return errors.New("it does")
		}
		return nil
	})
	e.check("the page for it opens with no sign-in, at the field app and by Galaxia's own address", func() error {
		asked := &phone{fms: e.fms, from: e.laptop}
		response, err := asked.request("/join")
		if err != nil {
			return err
		}
		response.Body.Close()
		to := response.Header.Get("Location")
		if to != fmt.Sprintf("http://%s:%d/join", fieldAddress, fieldAppPort) {
			return fmt.Errorf("%s leads to %q", response.Status, to)
		}
		page, err := (&phone{fms: e.fms, from: e.laptop, at: fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)}).fetch("/join")
		if err == nil && !strings.Contains(strings.ToLower(string(page)), "robot") {
			err = fmt.Errorf("the page is %.200s", page)
		}
		return err
	})
	var waiting object
	e.must("its program asks, and shows the same code as Who can reach what", func() error {
		if err := e.start(&e.joiner, e.laptop, "galaxia-join", "run", "-folder",
			filepath.Join(e.laptop.folder, "join")); err != nil {
			return err
		}
		return within(30*time.Second, func() error {
			computers, err := e.mentor.get("/api/v1/computers")
			if err != nil {
				return err
			}
			if len(list(computers["waiting"])) != 1 {
				return fmt.Errorf("%d computers wait", len(list(computers["waiting"])))
			}
			waiting, _ = list(computers["waiting"])[0].(object)
			here, err := e.laptopStatus()
			if err == nil && (here.Code == "" || here.Code != waiting["code"]) {
				err = fmt.Errorf("the laptop shows %q and the page %v", here.Code, waiting["code"])
			}
			return err
		})
	})
	if e.has("/api/v1/notices") {
		e.check("a notice tells the mentor that it waits, and not the programmer, who may not let it in", e.waitingIsTold)
	}
	e.key = fmt.Sprint(waiting["key"])
	letIn := func(who *phone, code string) (object, error) {
		return who.post("/api/v1/computers/"+url.PathEscape(e.key), object{
			"letIn": true, "code": code, "wants": waiting["wants"], "ends": "tonight",
		})
	}
	code := fmt.Sprint(waiting["code"])
	e.check("a programmer without that right, somebody who did not sign in, and a wrong code do not let it in", func() error {
		return errors.Join(
			refuses(403, "", func() (object, error) { return letIn(e.programmer, code) })(),
			refuses(401, "", func() (object, error) { return letIn(e.nobody, code) })(),
			refuses(400, "code", func() (object, error) { return letIn(e.mentor, "WRNG-CODE") })(),
			func() error {
				status, err := e.laptopStatus()
				if err == nil && status.State != join.Asking {
					err = fmt.Errorf("it is %q", status.State)
				}
				return err
			}(),
		)
	})
	e.must("the mentor lets it in for tonight", func() error {
		if _, err := letIn(e.mentor, code); err != nil {
			return err
		}
		return e.laptopIs("in", func(status join.Status) bool { return status.State == join.In })()
	})
	e.check("it has no address before somebody at it compared the code", func() error {
		status, err := e.laptopStatus()
		if err == nil && (status.Address != "" || e.laptop.opens(robot) == nil) {
			err = fmt.Errorf("it has %q", status.Address)
		}
		return err
	})
	e.must("then it has one, and reaches the robot for code and for dashboards", func() error {
		status, err := e.laptopStatus()
		if err != nil {
			return err
		}
		if _, err = e.atLaptop().post("/api/confirm", object{"key": status.Key}); err != nil {
			return err
		}
		if err = e.laptopIs("at the robot", func(status join.Status) bool {
			return join.GivenAddress(status.Address, ownTeam) && status.Deploy && status.Dashboard
		})(); err != nil {
			return err
		}
		return e.laptop.opens(robot)
	})
	e.check("another computer still does not", func() error {
		if e.visitor.opens(robot) == nil {
			return errors.New("it does")
		}
		return nil
	})
}

// The robot's program, read and recorded

func (e *teamEvening) recordings() ([]any, error) {
	answer, err := e.programmer.get("/api/v1/robot/recordings")
	return list(answer["recordings"]), err
}

// drive enables the robot for a while on its driver station and waits for the recording that this makes.
func (e *teamEvening) drive(word int64, how time.Duration) (object, error) {
	var before []any
	// Enabled again soon, the robot goes on in the recording before.
	if err := within(10*time.Second, func() (err error) {
		if before, err = e.recordings(); err == nil && len(before) > 0 && at(before[0], "goingOn") == true {
			err = errors.New("the last recording goes on")
		}
		return err
	}); err != nil {
		return nil, err
	}
	e.code.becomes(word)
	time.Sleep(how)
	e.code.becomes(disabledWord)
	var made object
	err := within(20*time.Second, func() error {
		after, err := e.recordings()
		if err != nil {
			return err
		}
		if len(after) != len(before)+1 {
			return fmt.Errorf("there are %d recordings after %d", len(after), len(before))
		}
		if made, _ = after[0].(object); made["goingOn"] == true {
			return errors.New("the recording goes on")
		}
		return nil
	})
	return made, err
}

// reachRobot gives the field computer an address on the robot's network, which Galaxia needs to read the robot's program.
func (e *teamEvening) reachRobot() {
	state, err := e.atField().get("/api/state")
	if err != nil || state["robotAddress"] == nil { // An older field app leaves that to a person.
		e.must("somebody gives the field computer an address by hand", func() error {
			return errors.Join(err, ip("-n", e.field.name, "addr", "add", "10.99.91.250/24", "dev", "eth0"))
		})
		return
	}
	e.check("before the button is pressed, Galaxia does not reach the robot", func() error {
		return errors.Join(
			says(e.atField(), "/api/state", false, 0, "robotAddress", "on")(),
			says(e.programmer, "/api/v1/robot", false, 0, "connected")(),
		)
	})
	press := object{"on": true}
	e.check("another computer cannot press it", func() error {
		visitor := &phone{fms: e.fms, from: e.visitor, at: fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)}
		return refuses(403, "", func() (object, error) { return visitor.post("/api/robot-address", press) })()
	})
	e.must("Reach the robot is pressed on the field computer, and the robot answers", func() error {
		if _, err := e.atField().post("/api/robot-address", press); err != nil {
			return err
		}
		return errors.Join(
			says(e.atField(), "/api/state", true, 15*time.Second, "robotAddress", "on")(),
			says(e.atField(), "/api/state", true, 15*time.Second, "robotAddress", "answers")(),
		)
	})
}

func (e *teamEvening) robotPage() {
	e.begin("Working on the robot")
	e.reachRobot()
	e.must("Galaxia reads the robot's program, and says which code runs", func() error {
		return errors.Join(
			says(e.programmer, "/api/v1/robot", true, 30*time.Second, "connected")(),
			says(e.programmer, "/api/v1/robot", "arm", 5*time.Second, "code", "branch")(),
			says(e.programmer, "/api/v1/robot", false, 5*time.Second, "enabled")(),
		)
	})
	var first object
	e.must("the driver station enables it, and that makes a recording", func() (err error) {
		first, err = e.drive(teleopWord, 3*time.Second)
		if err == nil && (at(first, "code", "branch") != "arm" || first["batteryLow"] == nil) {
			err = fmt.Errorf("it has no code or battery: %v", first)
		}
		return err
	})
	e.must("other code comes on the robot, and the next recording has it", func() error {
		e.code.deploy("b77c11aa22", "arm-faster")
		if err := says(e.programmer, "/api/v1/robot", "arm-faster", 30*time.Second, "code", "branch")(); err != nil {
			return err
		}
		second, err := e.drive(autoWord, 3*time.Second)
		if err == nil && at(second, "code", "branch") != "arm-faster" {
			err = fmt.Errorf("it has %v", second["code"])
		}
		return err
	})
	e.check("a note on a recording stays, and its log can be taken along", func() error {
		id := fmt.Sprint(first["id"])
		if _, err := e.programmer.send("PATCH", "/api/v1/robot/recordings/"+id, object{"note": "the first try"}); err != nil {
			return err
		}
		log, err := e.programmer.request("/api/v1/robot/recordings/" + id + "/log.wpilog")
		if err != nil {
			return err
		}
		defer log.Body.Close()
		data, err := io.ReadAll(log.Body)
		if err == nil && !strings.HasPrefix(string(data), "WPILOG") {
			err = fmt.Errorf("the log is %s with %d bytes", log.Status, len(data))
		}
		return errors.Join(err, says(e.programmer, "/api/v1/robot/recordings/"+id, "the first try", 0, "note")())
	})
	e.check("who only runs practice does not see into the robot", refuses(403, "", func() (object, error) {
		return e.driver.get("/api/v1/robot/recordings")
	}))
}

// The field's electronics for robot code

const testDevice = "goal"

func (e *teamEvening) breaksBeam(on bool) error {
	value := 0.0
	if on {
		value = 1
	}
	return done(e.programmer.post("/setup/devices/virtual/"+testDevice+"/input", object{"channel": "beam", "value": value}))
}

func (e *teamEvening) benchItem(kind, channel string) (any, error) {
	status, err := e.programmer.get("/api/v1/bench")
	if err != nil {
		return nil, err
	}
	for _, one := range list(status[kind]) {
		if at(one, "device") == testDevice && at(one, "channel") == channel {
			return one, nil
		}
	}
	return nil, fmt.Errorf("there is no %s among the %s", channel, kind)
}

func (e *teamEvening) sensorsForCode() {
	e.begin("The field's sensors and lamps for robot code")
	e.must("the programmer makes a device with a sensor, lights and a motor", func() error {
		if _, err := e.programmer.post("/setup/devices/virtual/create", object{"manifest": object{
			"id": testDevice, "name": "Goal", "channels": []object{
				{"id": "beam", "dir": "in", "type": "digital", "name": "Beam"},
				{"id": "strip", "dir": "out", "type": "led_strip", "pixels": 10, "name": "Strip"},
				{"id": "gate", "dir": "out", "type": "relay", "name": "Gate", "moving": true},
			},
		}}); err != nil {
			return err
		}
		return done(e.programmer.post("/api/v1/devices/"+testDevice+"/approve", nil))
	})
	e.must("a broken beam is counted", func() error {
		if err := errors.Join(e.breaksBeam(false), e.breaksBeam(true), e.breaksBeam(false)); err != nil {
			return err
		}
		return within(3*time.Second, func() error {
			beam, err := e.benchItem("sensors", "beam")
			if err == nil && at(beam, "count") != 1.0 {
				err = fmt.Errorf("it is %v", beam)
			}
			return err
		})
	})
	e.must("the sensors are shared with the robot", func() error {
		if _, err := e.programmer.post("/api/v1/bench/robot", object{"on": true}); err != nil {
			return err
		}
		if err := says(e.programmer, "/api/v1/bench", true, 15*time.Second, "robot", "connected")(); err != nil {
			return err
		}
		return within(5*time.Second, func() error {
			if len(e.code.now().Writes()) < 5 {
				return errors.New("the robot was told nothing")
			}
			return nil
		})
	})
	e.check("robot code lights the strip once it may, and not before", func() error {
		strip := "/Galaxia/Ask/" + testDevice + "/strip"
		e.code.now().Set(strip, "string", "", "green")
		if err := within(5*time.Second, func() error {
			one, err := e.benchItem("outputs", "strip")
			if err == nil && (at(one, "robotAsks") != "green" || at(one, "problem") == "") {
				err = fmt.Errorf("it is %v", one)
			}
			return err
		}); err != nil {
			return err
		}
		if _, err := e.programmer.post("/api/v1/bench/outputs/"+testDevice+"/strip/robot", object{"may": true}); err != nil {
			return err
		}
		return within(5*time.Second, func() error {
			one, err := e.benchItem("outputs", "strip")
			if err == nil && (at(one, "shows") == nil || at(one, "problem") != "") {
				err = fmt.Errorf("it is %v", one)
			}
			return err
		})
	})
	e.check("nothing moves the gate from there: not a hand, and not robot code", e.gateStays)
	e.check("who only runs practice cannot switch anything there", refuses(403, "", func() (object, error) {
		return e.driver.post("/api/v1/bench/outputs/"+testDevice+"/strip", object{"value": "red"})
	}))
}

func (e *teamEvening) gateStays() error {
	path := "/api/v1/bench/outputs/" + testDevice + "/gate"
	e.code.now().Set("/Galaxia/Ask/"+testDevice+"/gate", "boolean", "", true)
	return errors.Join(
		refuses(409, "", func() (object, error) { return e.admin.post(path, object{"value": true}) })(),
		refuses(409, "", func() (object, error) { return e.admin.post(path+"/robot", object{"may": true}) })(),
		stays(time.Second, func() error {
			info, err := e.admin.get("/api/v1/devices/" + testDevice)
			if err != nil {
				return err
			}
			text, _ := json.Marshal(info)
			gate, err := e.benchItem("outputs", "gate")
			if err == nil && at(gate, "shows", "on") == true {
				return fatal{fmt.Errorf("it is on: %v, %s", gate, text)}
			}
			return nil
		})(),
	)
}

// Driving

func (e *teamEvening) practise() {
	e.begin("Driver practice, as a clock")
	e.must("the driver sets up driving alone, and nothing waits for the robot", func() error {
		if _, err := e.driver.post("/api/v1/practice/setup", object{
			"teams": object{"R1": ownTeam}, "part": "driving", "driver": "Noa",
		}); err != nil {
			return err
		}
		return errors.Join(
			says(e.driver, "/api/v1/practice", "ready", 10*time.Second, "state")(),
			says(e.driver, "/api/v1/practice", false, 0, "robotsHeld")(),
		)
	})
	var run string
	e.must("a run starts by a press, and drives nothing", func() error {
		if _, err := e.driver.post("/api/v1/practice/start", nil); err != nil {
			return err
		}
		if err := says(e.driver, "/api/v1/practice", "running", 10*time.Second, "state")(); err != nil {
			return err
		}
		state, err := e.driver.get("/api/v1/practice")
		if err != nil {
			return err
		}
		run = fmt.Sprint(state["runId"])
		return says(e.programmer, "/api/v1/robot", false, 0, "enabled")()
	})
	e.must("the driver enables the robot on the driver station meanwhile, and a press marks a moment", func() error {
		e.code.becomes(teleopWord)
		time.Sleep(1500 * time.Millisecond)
		_, err := e.driver.post("/api/v1/practice/mark", nil)
		time.Sleep(time.Second)
		return err
	})
	e.check("the stop says that it stopped no robot, and the robot goes on", func() error {
		answer, err := e.driver.post("/api/v1/stop", object{"target": "match"})
		if err == nil && answer["stopped"] != false {
			err = fmt.Errorf("it answers %v", answer)
		}
		return errors.Join(err, says(e.programmer, "/api/v1/robot", true, 0, "enabled")())
	})
	e.must("the run ends, and is in the list with its driver", func() error {
		if state, err := e.driver.get("/api/v1/practice"); err != nil || state["state"] == "running" {
			if _, err = e.driver.post("/api/v1/practice/stop", nil); err != nil {
				return err
			}
		}
		e.code.becomes(disabledWord)
		return within(10*time.Second, func() error {
			runs, err := e.driver.get("/api/v1/practice/runs")
			if err != nil {
				return err
			}
			for _, one := range list(runs["runs"]) {
				if fmt.Sprint(at(one, "id")) == run {
					if at(one, "driver") != "Noa" || len(list(at(one, "marks"))) != 1 {
						return fatal{fmt.Errorf("it is %v", one)}
					}
					e.runs = append(e.runs, run)
					return nil
				}
			}
			return fmt.Errorf("run %s is not among %v", run, runs["runs"])
		})
	})
	e.check("the robot's recording belongs to that run", func() error {
		return within(20*time.Second, func() error {
			answer, err := e.programmer.get("/api/v1/robot/recordings?run=" + run)
			if err != nil {
				return err
			}
			found := list(answer["recordings"])
			if len(found) != 1 || at(found[0], "driver") != "Noa" {
				return fmt.Errorf("the recordings of run %s are %v", run, found)
			}
			return nil
		})
	})
	e.check("no other run starts by itself", stays(3*time.Second, func() error {
		state, err := e.driver.get("/api/v1/practice")
		if err == nil && slices.Contains([]string{"countdown", "running"}, fmt.Sprint(state["state"])) {
			err = fatal{fmt.Errorf("it is %v", state["state"])}
		}
		return err
	}))
}

// powerCut kills both programs of the field computer.
func (e *teamEvening) powerCut() {
	e.begin("The field computer loses its power")
	e.must("both programs start again", func() error {
		e.fms.kill()
		e.fieldApp.kill()
		if err := e.fms.start(); err != nil {
			return err
		}
		if err := e.start(&e.fieldApp, e.field, "galaxia-field", "-no-window", "-profile",
			filepath.Join(e.fms.folder, "galaxia-field.yaml")); err != nil {
			return err
		}
		return says(e.atField(), "/api/state", "normal", 15*time.Second, "mode")()
	})
	e.check("the laptop is still let in, with no new yes", func() error {
		return errors.Join(
			e.laptopIs("at the robot", func(status join.Status) bool {
				return status.State == join.In && status.Network == join.Open && status.Deploy
			})(),
			e.laptop.opens(robotAddress+":5810"),
		)
	})
	if state, err := e.atField().get("/api/state"); err == nil && state["robotAddress"] != nil {
		e.check("the field app sees by itself whether the computer still reaches the robot", func() error {
			return within(15*time.Second, func() error {
				state, err := e.atField().get("/api/state")
				if on := e.field.opens(robotAddress+":5810") == nil; err == nil && at(state, "robotAddress", "on") != on {
					err = fmt.Errorf("it says %v, and the computer reaches it: %v", state["robotAddress"], on)
				}
				return err
			})
		})
		if at(state, "robotAddress", "on") != true {
			if _, err = e.atField().post("/api/robot-address", object{"on": true}); err != nil {
				e.check("and gives the address again by a press", func() error { return err })
			}
		}
	}
	e.check("Galaxia reads the robot again, and shares the sensors again", func() error {
		return errors.Join(
			says(e.programmer, "/api/v1/robot", true, 30*time.Second, "connected")(),
			says(e.programmer, "/api/v1/bench", true, 15*time.Second, "robot", "connected")(),
			within(15*time.Second, func() error { return e.inControl(true) }),
		)
	})
	e.check("the recordings and the runs are all there", func() error {
		recordings, err := e.recordings()
		if err != nil {
			return err
		}
		runs, err := e.driver.get("/api/v1/practice/runs")
		if err == nil && (len(recordings) < 3 || len(list(runs["runs"])) != len(e.runs)) {
			err = fmt.Errorf("there are %d recordings and %d runs", len(recordings), len(list(runs["runs"])))
		}
		return err
	})
}

func (e *teamEvening) goHome() {
	e.begin("The end of the evening")
	e.check("the laptop is taken off, and loses the robot within seconds", func() error {
		if _, err := e.mentor.post("/api/v1/computers/"+url.PathEscape(e.key), object{"letIn": false, "confirm": true}); err != nil {
			return err
		}
		return within(20*time.Second, func() error {
			if e.laptop.opens(robotAddress+":5810") == nil {
				return errors.New("it still reaches the robot")
			}
			return nil
		})
	})
	programs := e.programsRunning()
	for _, name := range slices.SortedFunc(func(yield func(string) bool) {
		for name := range programs {
			if !yield(name) {
				return
			}
		}
	}, cmp.Compare) {
		e.check("the "+name+" is still there and wrote of no crash", func() error {
			return errors.Join(programs[name].ended(), programs[name].crashed())
		})
	}
}
