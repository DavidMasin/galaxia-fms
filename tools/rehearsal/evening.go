// The evening on a network: every program of the field, each on a computer of its own, with everything switched on that
// says who may do what. Sign-in is required, the driver station's app is let in by its key, its computer has a guard,
// people lose and get back rights while a match runs, and pages of other sites try what they can. Then two robots play:
//
//	sudo go run ./tools/rehearsal -network
//
// It needs Linux and root. Nothing leaves the computer: the field's network is inside it.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/network"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// The programs of the evening, by the folder they are built from.
var eveningPrograms = []string{
	".", "./cmd/galaxia-field", "./cmd/galaxia-ds", "./cmd/galaxia-guard", "./cmd/galaxia-camera", "./cmd/galaxia-stream",
}

const (
	fieldAppPort  = 8770
	stationPort   = 8780 // The driver station app's own page.
	streamPort    = 8792
	cameraPort    = 8791
	sharedPort    = 445 // What somebody would open on another computer.
	otherSite     = "http://somewhere-else.example"
	guardedWithin = 20 * time.Second // The map, the guard and the rule go round every five seconds.
)

type evening struct {
	*rehearsal
	programs string

	field, radio, station, partner, cameras, laptop, visitor, desk *computer
	fieldApp, stationApp, guard, camera, stream                    *program

	nobody *phone // At the laptop.
	button *board // The field stop, at the desk.
	key    string // The driver station app's.

}

// errNoNetwork says that this computer cannot have others inside it.
var errNoNetwork = errors.New("the evening on a network needs Linux and root")

func buildPrograms(repository, folder string, packages []string, race bool) error {
	arguments := []string{"build", "-o", folder + string(filepath.Separator)}
	if race {
		arguments = append(arguments, "-race")
	}
	build := exec.Command("go", append(arguments, packages...)...)
	build.Dir = repository
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("the programs do not build: %v\n%s", err, output)
	}
	return nil
}

func playEvening(repository, programs string, out io.Writer) (findings []finding, err error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return nil, errNoNetwork
	}
	folder, err := os.MkdirTemp("", "galaxia-evening-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	plugged, err := newWiring(folder)
	if err != nil {
		return nil, err
	}
	defer plugged.close()
	e := &evening{programs: programs, rehearsal: &rehearsal{
		out: out, boards: map[string]*board{}, robots: map[string]*robot{}, live: map[string]int{},
	}}
	for i, one := range []struct {
		to        **computer
		name      string
		addresses []string
	}{
		{&e.field, "field", []string{fieldAddress, "192.168.69.5"}},
		{&e.radio, "radio", []string{"10.0.100.2"}},
		{&e.station, "station", []string{"10.99.91.20"}},
		{&e.partner, "partner", []string{"10.99.94.20"}},
		{&e.cameras, "cameras", []string{"10.0.100.30"}},
		{&e.laptop, "laptop", []string{"10.0.100.60"}},
		{&e.visitor, "visitor", []string{"10.0.100.70"}},
		{&e.desk, "desk", []string{"10.0.100.41"}},
	} {
		if *one.to, err = plugged.add(one.name, byte(i+1), one.addresses...); err != nil {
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
	if err = errors.Join(e.fms.makeFolder(repository), e.fms.makeEvent(false)); err != nil {
		return nil, err
	}

	defer e.close()
	defer func() {
		findings = e.findings
		if stop := recover(); stop != nil {
			if _, ours := stop.(given); !ours {
				panic(stop)
			}
			e.check("the evening comes to its end", func() error { return errors.New("it had to stop here") })
			findings = e.findings
			for name, one := range e.running() {
				fmt.Fprintf(out, "\nThe last lines of the %s:\n%s\n", name, lastLines(one.output.String(), 15))
			}
		}
	}()
	e.switchOn()
	e.letIn()
	e.guardComputer()
	e.byAddress()
	e.powerCut()
	e.firstMatch()
	e.offTheList()
	e.secondMatch()
	e.breakAndQueue()
	e.everyProgram()
	e.afterwards()
	return e.findings, nil
}

// running are the programs by what people call them.
func (e *evening) running() map[string]*program {
	programs := map[string]*program{"FMS": &e.fms.program}
	for name, one := range map[string]*program{
		"field app": e.fieldApp, "driver station app": e.stationApp, "guard": e.guard, "camera program": e.camera,
		"stream program": e.stream,
	} {
		if one != nil {
			programs[name] = one
		}
	}
	return programs
}

func (e *evening) close() {
	e.rehearsal.close()
	for _, one := range e.running() {
		one.kill()
	}
}

func (e *evening) start(to **program, on *computer, name string, arguments ...string) error {
	started, err := on.start(filepath.Join(e.programs, name), arguments...)
	*to = started
	return err
}

// Who asks whom

// here is somebody at the computer who opens a program's own page there.
func (e *evening) here(on *computer, port int) *phone {
	return &phone{fms: e.fms, who: on.name, from: on, at: fmt.Sprintf("127.0.0.1:%d", port)}
}

func (e *evening) atField() *phone   { return e.here(e.field, fieldAppPort) }
func (e *evening) atStation() *phone { return e.here(e.station, stationPort) }

// fetch asks for something that is no object, or no JSON at all.
func (p *phone) fetch(path string) ([]byte, error) {
	response, err := p.client().Get("http://" + p.address() + path)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(response.Body)
}

// says waits until an answer has a value at a place.
func says(who *phone, path string, want any, timeout time.Duration, place ...string) func() error {
	return func() error {
		return within(timeout, func() error {
			answer, err := who.get(path)
			if err != nil {
				return err
			}
			if got := at(answer, place...); got != want {
				return fmt.Errorf("%s is %v and not %v", strings.Join(place, "."), got, want)
			}
			return nil
		})
	}
}

func (e *evening) signIn(username string) (*phone, error) {
	answer, err := e.nobody.post("/api/v1/auth/login", object{
		"username": username, "password": "a-long-password", "device": "Rehearsal",
	})
	if err != nil {
		return nil, err
	}
	return &phone{fms: e.fms, who: username, from: e.laptop, token: fmt.Sprint(answer["token"])}, nil
}

// teamComes invites the team's own people, who make their accounts with their codes, and tries what each may not do.
func (e *evening) teamComes() error {
	team := map[string]*phone{}
	for _, role := range []string{"mentor", "programmer", "driver"} {
		var invite any
		if role == "mentor" { // Alone: a sheet goes round.
			answer, err := e.admin.post("/api/v1/invites", object{"role": role})
			if err != nil {
				return fmt.Errorf("the invite of the %s: %w", role, err)
			}
			invite = answer
		} else {
			answer, err := e.admin.post("/api/v1/invites/team", object{"role": role, "names": []string{role}})
			if err != nil {
				return fmt.Errorf("the invite of the %s: %w", role, err)
			}
			invite = answer["invites"].([]any)[0]
		}
		var err error
		if _, err = e.nobody.post("/api/v1/auth/join", object{
			"code": at(invite.(object), "code"), "username": role, "password": "a-long-password",
			"device": "Rehearsal",
		}); err != nil {
			return fmt.Errorf("the account of the %s: %w", role, err)
		}
		if team[role], err = e.signIn(role); err != nil {
			return err
		}
	}
	if _, err := team["mentor"].get("/api/v1/computers"); err != nil {
		return fmt.Errorf("a mentor may let computers in: %w", err)
	}
	for _, try := range []struct{ who, method, path string }{
		{"mentor", "GET", "/api/v1/accounts"}, {"programmer", "GET", "/api/v1/computers"},
		{"programmer", "POST", "/api/v1/match/start"}, {"programmer", "POST", "/api/v1/devices/field-stop/approve"},
		{"driver", "POST", "/api/v1/match/start"}, {"driver", "GET", "/api/v1/computers"},
	} {
		if err := refuses(403, "", func() (object, error) {
			return team[try.who].send(try.method, try.path, nil)
		})(); err != nil {
			return fmt.Errorf("the %s, %s: %w", try.who, try.path, err)
		}
	}
	return nil
}

func (e *evening) switchOn() {
	e.begin("Every program on a computer of its own")
	e.must("the field radio answers", func() error {
		return e.radio.listen(80, func(listener net.Listener) { _ = http.Serve(listener, pretendRadio()) })
	})
	e.must("the FMS starts on the field computer", e.fms.start)
	e.must("the first account is made there, and logins are on from then", func() error {
		first := e.here(e.field, e.fms.httpPort)
		answer, err := first.post("/api/v1/auth/setup", object{
			"username": "owner", "password": "a-long-password", "name": "Owner", "device": "Rehearsal",
		})
		if err != nil {
			return err
		}
		e.admin = &phone{fms: e.fms, who: "owner", from: e.laptop, token: fmt.Sprint(answer["token"])}
		return says(e.admin, "/api/v1/field", true, 0, "signInRequired")()
	})
	e.nobody = &phone{fms: e.fms, who: "nobody", from: e.laptop}
	e.must("the crew gets accounts and signs in at the laptop", func() error {
		for role, to := range map[string]**phone{
			"technician": &e.technician, "operator": &e.operator, "read-only": &e.viewer,
		} {
			if _, err := e.admin.post("/api/v1/accounts", object{
				"username": role, "password": "a-long-password", "name": role, "role": role,
			}); err != nil {
				return fmt.Errorf("%s: %w", role, err)
			}
			account, err := e.signIn(role)
			if err != nil {
				return fmt.Errorf("%s: %w", role, err)
			}
			*to = account
		}
		return nil
	})

	e.must("the field app starts beside the FMS, and sees the field in FMS mode", func() error {
		profile := fieldctl.DefaultProfile()
		profile.SetPath(filepath.Join(e.fms.folder, "galaxia-field.yaml"))
		profile.Adapter, profile.Fms.Exe = "eth0", filepath.Join(e.fms.folder, "galaxia-fms")
		profile.Switch.Model = "A switch that is set by hand" // The app takes the default for one that it can read.
		profile.RobotRadio.TeamNumber, profile.RobotRadio.WpaKey6 = rehearsalTeams[0], "rehearsal9991"
		if err := profile.Save(); err != nil {
			return err
		}
		if err := e.start(&e.fieldApp, e.field, "galaxia-field", "-no-window", "-profile",
			filepath.Join(e.fms.folder, "galaxia-field.yaml")); err != nil {
			return err
		}
		return says(e.atField(), "/api/state", "fms", 15*time.Second, "mode")()
	})
	e.must("the FMS lets the field app in though nobody signed in there", func() error {
		return within(10*time.Second, func() error {
			state, err := e.atField().get("/api/state")
			if err == nil && len(list(state["health"])) != 6 {
				err = fmt.Errorf("it knows of %d stations", len(list(state["health"])))
			}
			return err
		})
	})
	e.check("a mentor, a programmer and a driver who were invited may do what is theirs", e.teamComes)
	e.must("the driver station's app starts on its computer and finds the field", func() error {
		settings := "station: R1\nfield: 10.0.100.5:8770\ndevice_id: ds-red1\n"
		path := filepath.Join(e.station.folder, "galaxia-ds.yaml")
		if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
			return err
		}
		if err := e.start(&e.stationApp, e.station, "galaxia-ds", "-no-window", "-settings", path); err != nil {
			return err
		}
		return says(e.atStation(), "/api/state", true, 10*time.Second, "field", "found")()
	})
	e.must("the cameras' computer gets a token and starts its two programs", func() error {
		token, err := e.makeToken("Cameras", model.RoleReadOnly)
		if err != nil {
			return err
		}
		if err = e.start(&e.camera, e.cameras, "galaxia-camera", "receive", "-folder",
			filepath.Join(e.cameras.folder, "pictures"), "-fms", e.fms.address(), "-fms-token", token,
			"-phone-port", "0"); err != nil {
			return err
		}
		return e.start(&e.stream, e.cameras, "galaxia-stream")
	})
	e.must("the field stop button at the desk is let in and gets its job", func() error {
		if err := e.plugInFieldStop(); err != nil {
			return err
		}
		if err := within(5*time.Second, func() error { return e.boardIs("pending") }); err != nil {
			return err
		}
		if _, err := e.technician.post("/api/v1/devices/field-stop/approve", nil); err != nil {
			return err
		}
		if err := within(5*time.Second, func() error { return e.boardIs("ready") }); err != nil {
			return err
		}
		return done(e.technician.send("PUT", "/api/v1/devices/field-stop/channels/field_stop/job", object{"job": "field_stop"}))
	})
}

// pretendRadio is the field radio in FMS mode, with every team's robot linked.
func pretendRadio() http.Handler {
	pretend := network.NewSimulatedAccessPoint()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, err := pretend.RoundTrip(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		data, _ := io.ReadAll(answer.Body)
		if r.URL.Path == "/status" {
			// The firmware's name, by which the field app knows the mode.
			var status object
			_ = json.Unmarshal(data, &status)
			status["version"] = "VH-109_AP_PRACTICE_1.2.9"
			data, _ = json.Marshal(status)
		}
		w.WriteHeader(answer.StatusCode)
		_, _ = w.Write(data)
	})
}

// plugInFieldStop starts the button. A ready-made device opens its connection itself, so it gets a way to the FMS that
// comes out at the desk.
func (e *evening) plugInFieldStop() error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go func() {
		for {
			inside, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer inside.Close()
				outside, err := e.desk.dial(context.Background(), "tcp4", fmt.Sprintf("%s:%d", fieldAddress, e.fms.mqttPort))
				if err != nil {
					return
				}
				defer outside.Close()
				go func() {
					_, _ = io.Copy(outside, inside)
					outside.Close()
				}()
				_, _ = io.Copy(inside, outside)
			}()
		}
	}()
	e.button, err = newBoard(wanted{"field-stop", "field-stop", "field"}, listener.Addr().(*net.TCPAddr).Port)
	if err == nil {
		e.boards["field-stop"] = e.button
	}
	return err
}

func (e *evening) boardIs(state string) error {
	if is := e.button.state(); is != state {
		return fmt.Errorf("it is %s and not %s", is, state)
	}
	return nil
}

var tokenOnPage = regexp.MustCompile(`id="newToken" value="([^"]+)"`)

// makeToken makes an API token on the accounts page, which shows it once.
func (e *evening) makeToken(name string, role model.Role) (string, error) {
	form := url.Values{"name": {name}, "role": {string(role)}}
	request, err := http.NewRequest("POST", "http://"+e.fms.address()+"/setup/tokens", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Authorization", "Bearer "+e.admin.token)
	response, err := e.admin.client().Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	page, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	found := tokenOnPage.FindSubmatch(page)
	if found == nil {
		return "", fmt.Errorf("the page (%s) shows no token", response.Status)
	}
	return string(found[1]), nil
}

// Changing the field from the driver station

// fieldIs waits for the FMS itself to say who has the robots, and for the field app to be done with the change.
func (e *evening) fieldIs(mode string, stationsInControl bool) error {
	return errors.Join(
		within(25*time.Second, func() error {
			state, err := e.atField().get("/api/state")
			if err != nil {
				return err
			}
			change := state["change"]
			if at(change, "target") != mode || at(change, "state") != "done" {
				if at(change, "state") == "failed" {
					return fatal{fmt.Errorf("the change failed: %v", change)}
				}
				return fmt.Errorf("the change to %v is %v", at(change, "target"), at(change, "state"))
			}
			return nil
		}),
		e.inControl(stationsInControl),
	)
}

func (e *evening) inControl(stations bool) error {
	return says(e.admin, "/setup/field/status", stations, 0, "driverStationsInControl")()
}

func (e *evening) changeMode(mode string) (object, error) {
	return e.atStation().post("/api/field/mode", object{"mode": mode})
}

// stationAt is the driver station app as the field computer has it on its list.
func (e *evening) stationAt() (object, error) {
	data, err := e.atField().fetch("/api/driver-stations")
	if err != nil {
		return nil, err
	}
	var stations []object
	if err = json.Unmarshal(data, &stations); err != nil {
		return nil, fmt.Errorf("%w: %s", err, data)
	}
	if len(stations) != 1 {
		return nil, fmt.Errorf("%d driver stations are on the list", len(stations))
	}
	return stations[0], nil
}

func (e *evening) letIn() {
	e.begin("The driver station is let in by its key")
	var code string
	e.must("its app asks, and both computers show the same code", func() error {
		return within(10*time.Second, func() error {
			there, err := e.stationAt()
			if err != nil {
				return err
			}
			here, err := e.atStation().get("/api/state")
			if err != nil {
				return err
			}
			e.key, code = fmt.Sprint(there["key"]), fmt.Sprint(there["code"])
			if there["state"] != "asking" || at(here, "key", "state") != "asking" || there["code"] == "" ||
				there["code"] != at(here, "key", "code") {
				return fmt.Errorf("the field has %v and %v, the driver station %v", there["state"], there["code"], here["key"])
			}
			return nil
		})
	})
	e.check("until then it cannot change the field", func() error {
		return errors.Join(
			// What it is told to do has the code to look for there.
			refuses(502, "with the code "+code, func() (object, error) { return e.changeMode("fms-ds") })(),
			e.inControl(false),
		)
	})
	e.must("somebody at the field computer lets it in, and it notices", func() error {
		// The answer is the list.
		body := bytes.NewReader(fmt.Appendf(nil, `{"action": "accept", "key": %q}`, e.key))
		response, err := e.field.client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/driver-stations", fieldAppPort),
			"application/json", body)
		if err != nil {
			return err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return errors.New(response.Status)
		}
		return says(e.atStation(), "/api/state", "in", 15*time.Second, "key", "state")()
	})
	e.must("it hands the robots to the driver stations, and the FMS follows", func() error {
		if _, err := e.changeMode("fms-ds"); err != nil {
			return err
		}
		// The switch is set by hand here, which somebody at the field computer says is done.
		if err := within(20*time.Second, func() error {
			state, err := e.atField().get("/api/state")
			if err != nil {
				return err
			}
			for _, step := range list(at(state, "change", "steps")) {
				if at(step, "id") == "switch" && at(step, "state") == "waiting" {
					return done(e.atField().post("/api/confirm", object{"step": "switch"}))
				}
			}
			return errors.New("the field app does not ask about the switch")
		}); err != nil {
			return err
		}
		return e.fieldIs("fms-ds", true)
	})
	e.check("another computer on the network cannot take them back", func() error {
		visitor := &phone{fms: e.fms, from: e.visitor, at: fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)}
		return errors.Join(
			refuses(403, "sign in", func() (object, error) { return visitor.post("/api/mode", object{"mode": "fms"}) })(),
			e.inControl(true),
		)
	})
	e.must("it gives them back to the FMS", func() error {
		if _, err := e.changeMode("fms"); err != nil {
			return err
		}
		return e.fieldIs("fms", false)
	})
	e.must("its stop buttons go through the FMS to its own station", func() error {
		return errors.Join(
			says(e.atStation(), "/api/panel", "fms", 15*time.Second, "panel", "route")(),
			says(e.atStation(), "/api/panel", true, 0, "panel", "bound")(),
		)
	})
}

// A computer that others may not open

func (e *evening) shared() string { return fmt.Sprintf("%s:%d", e.station.ip, sharedPort) }

func (e *evening) guardComputer() {
	e.begin("The driver station's computer is guarded")
	guardFolder := filepath.Join(e.station.folder, "guard")
	e.must("before that everybody can open it", func() error {
		if err := e.station.listen(sharedPort, func(listener net.Listener) {
			for {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				connection.Close()
			}
		}); err != nil {
			return err
		}
		return errors.Join(e.laptop.opens(e.shared()), e.visitor.opens(e.shared()))
	})
	var code, key string
	e.must("its guard asks, and shows the same code as the page Who can reach what", func() error {
		if err := e.start(&e.guard, e.station, "galaxia-guard", "run", "-folder", guardFolder, "-field",
			fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)); err != nil {
			return err
		}
		return within(guardedWithin, func() error {
			page, err := e.admin.get("/api/v1/access")
			if err != nil {
				return err
			}
			asking := list(at(page, "network", "asking"))
			if len(asking) != 1 {
				return fmt.Errorf("%d computers ask (%v)", len(asking), page["devicesError"])
			}
			code, key = fmt.Sprint(at(asking[0], "code")), fmt.Sprint(at(asking[0], "key"))
			status, err := guard.ReadStatus(guardFolder)
			if err == nil && (status.Code != code || at(asking[0], "mac") != e.station.mac) {
				err = fmt.Errorf("the page has %v, the guard %s", asking[0], status.Code)
			}
			return err
		})
	})
	e.must("it is let in on the page, and the code confirmed at the computer", func() error {
		if _, err := e.admin.post("/api/v1/access/asking/"+url.PathEscape(key), object{"letIn": true}); err != nil {
			return err
		}
		if err := guard.Confirm(guardFolder, code); err != nil {
			return err
		}
		return within(guardedWithin, func() error {
			status, err := guard.ReadStatus(guardFolder)
			if err == nil && (status.State != guard.In || !status.Confirmed) {
				err = fmt.Errorf("it is %+v", status)
			}
			return err
		})
	})
	e.must("the page lets only the laptop open it, and that holds", func() error {
		if err := e.setAccess(e.station, object{
			"things": object{fieldctl.ReachComputers: guard.Chosen}, "computersFrom": []string{e.laptop.mac},
		}); err != nil {
			return err
		}
		return within(guardedWithin, func() error {
			if e.visitor.opens(e.shared()) == nil {
				return errors.New("the other computer still gets in")
			}
			return nil
		})
	})
	e.check("the laptop still opens it, and no other computer", e.onlyLaptopOpens)
}

func (e *evening) onlyLaptopOpens() error {
	if err := e.laptop.opens(e.shared()); err != nil {
		return fmt.Errorf("the laptop: %w", err)
	}
	for _, one := range []*computer{e.visitor, e.cameras} {
		if one.opens(e.shared()) == nil {
			return fmt.Errorf("%s gets in", one.name)
		}
	}
	return nil
}

func (e *evening) setAccess(about *computer, change object) error {
	return done(e.admin.send("PATCH", "/api/v1/access/devices/"+url.PathEscape(about.mac), change))
}

// Computers known by their address, and pages of other sites

// reads asks for the match from the visitor's computer, and corrects adds up a corrected score there, which changes
// nothing and needs the right to correct results. Nobody signs in on it.
func (e *evening) reads() (object, error) {
	return (&phone{fms: e.fms, from: e.visitor}).get("/api/v1/match")
}

func (e *evening) corrects(site string) (object, error) {
	return (&phone{fms: e.fms, from: e.visitor, site: site}).post("/match_review/current/summary", object{})
}

func (e *evening) byAddress() {
	e.begin("A computer that nobody signs in on")
	e.check("it may watch, and is sent to the sign-in for more", func() error {
		return errors.Join(
			done(e.reads()), refuses(http.StatusTemporaryRedirect, "", func() (object, error) { return e.corrects("") })(),
		)
	})
	e.must("the page Who can reach what makes it a scorer", func() error {
		if err := e.setAccess(e.visitor, object{"things": object{fieldctl.ReachGalaxia: "scorer"}}); err != nil {
			return err
		}
		return within(guardedWithin, func() error { return done(e.corrects("")) })
	})
	e.check("the FMS's own page there works", func() error {
		return done(e.corrects("http://" + e.fms.address()))
	})
	e.check("a page of another site that is open there cannot use that", refuses(403, "other sites",
		func() (object, error) { return e.corrects(otherSite) }))
	e.check("nor can a site whose name leads to the field, which the browser takes for the field's own page", func() error {
		page := phone{fms: e.fms, from: e.visitor, site: otherSite, name: strings.TrimPrefix(otherSite, "http://")}
		app := page
		app.at = fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)
		return errors.Join(
			refuses(http.StatusMisdirectedRequest, "not a name of this field", func() (object, error) {
				return page.post("/match_review/current/summary", object{})
			})(),
			refuses(403, "not a name of this field", func() (object, error) { return app.get("/api/state") })(),
		)
	})
	e.check("nor can such a page join the queue, which is open to everybody", func() error {
		here := &phone{fms: e.fms, from: e.laptop, site: otherSite}
		return refuses(403, "other sites", func() (object, error) { return here.post("/queue/join", object{}) })()
	})
	e.must("the page keeps it out", func() error {
		if err := e.setAccess(e.visitor, object{"preset": "out"}); err != nil {
			return err
		}
		return within(guardedWithin, refuses(403, "not let into Galaxia", e.reads))
	})
	e.check("the field app keeps it out too", func() error {
		visitor := &phone{fms: e.fms, from: e.visitor, at: fmt.Sprintf("%s:%d", fieldAddress, fieldAppPort)}
		return refuses(403, "", func() (object, error) { return visitor.get("/api/state") })()
	})
	// The switch is one that says nothing here, so the field only knows that it cannot tell what the computer is.
	e.check("the driver station's computer cannot be kept out, since its stops go through the FMS", func() error {
		err := e.setAccess(e.station, object{"things": object{fieldctl.ReachGalaxia: "blocked"}})
		if err == nil || !strings.Contains(err.Error(), "cannot be kept out") {
			return fmt.Errorf("the answer is %v", err)
		}
		return e.stopsLinked()
	})
}

func (e *evening) powerCut() {
	e.begin("The FMS goes down and comes back")
	e.must("the FMS starts again", func() error {
		e.fms.kill()
		return e.fms.start()
	})
	back := time.Now()
	// The FMS forgets what computers may do when it goes down; the field app sees that and says it again.
	e.check("the computer that was kept out before is soon kept out again", func() error {
		return within(15*time.Second, refuses(403, "not let into Galaxia", e.reads))
	})
	e.check("nobody can change anything without a sign-in", func() error {
		return errors.Join(
			refuses(401, "", func() (object, error) { return e.nobody.post("/api/v1/match/start", object{}) })(),
			done(e.operator.get("/api/v1/match")),
		)
	})
	e.check("every program comes back by itself", func() error {
		return errors.Join(
			within(15*time.Second, func() error { return e.boardIs("ready") }),
			says(e.atStation(), "/api/panel", "fms", 15*time.Second, "panel", "route")(),
			e.camerasReport(back),
			says(e.here(e.cameras, streamPort), "/state.json", true, 15*time.Second, "fms", "connected")(),
		)
	})
	e.check("the guard still lets in the laptop alone", e.onlyLaptopOpens)
}

// Matches

// ready waits until the driver station app says how things stand between it and the robot.
func (e *evening) ready(want bool) func() error {
	return func() error {
		return within(12*time.Second, func() error {
			state, err := e.atStation().get("/api/state")
			if err != nil {
				return err
			}
			if at(state, "ready", "ready") != want {
				return fmt.Errorf("ready is %v: %v", at(state, "ready", "ready"), at(state, "ready", "title"))
			}
			return nil
		})
	}
}

func (e *evening) starts() {
	e.check("the operator starts the match", func() error {
		for _, robot := range e.robots {
			robot.forget()
		}
		return within(5*time.Second, func() error { return done(e.operator.post("/api/v1/match/start", object{})) })
	})
	e.must("both robots are enabled in autonomous", func() error {
		return errors.Join(e.reaches("in_match", "auto", 5*time.Second)(), e.drives(time.Second, "R1", "B1")())
	})
	e.must("and in teleop", func() error {
		return errors.Join(e.reaches("in_match", "teleop", 6*time.Second)(), e.drives(time.Second, "R1", "B1")())
	})
}

// atOnce does something that has to stop robots, right after one of the packets that a driver station gets every half
// second whatever happens. The next of those is far away then, so an order that only came with it would be late. Orders
// may be lost on Wi-Fi, so a changed one is also sent again.
func (e *evening) atOnce(station string, stop func() error) func() error {
	const soon, again = 200 * time.Millisecond, 350 * time.Millisecond
	return func() error {
		robot := e.robots[station]
		if !robot.now().enabled {
			return errors.New("the robot was not enabled, so this shows nothing")
		}
		var last time.Time
		if err := within(3*time.Second, func() error {
			heard := robot.since(time.Now().Add(-650 * time.Millisecond))
			if len(heard) < 2 || time.Since(heard[len(heard)-1].at) > 40*time.Millisecond ||
				heard[len(heard)-1].at.Sub(heard[len(heard)-2].at) < 400*time.Millisecond {
				return errors.New("the regular packets do not come")
			}
			last = heard[len(heard)-1].at
			return nil
		}); err != nil {
			return err
		}
		if err := stop(); err != nil {
			return err
		}
		time.Sleep(time.Until(last.Add(again)))
		stopped := 0
		for _, one := range robot.since(last) {
			if one.enabled {
				continue
			}
			if stopped == 0 && one.at.Sub(last) > soon {
				return fmt.Errorf("the robot heard of it after %v", one.at.Sub(last).Round(time.Millisecond))
			}
			stopped++
		}
		if stopped < 3 {
			return fmt.Errorf("the robot was told %d times, and not 3, within %v", stopped, again)
		}
		return nil
	}
}

func (e *evening) stationStops() error {
	answer, err := e.atStation().post("/api/stop", object{"kind": "estop"})
	if err == nil && answer["route"] != "fms" {
		err = fmt.Errorf("the stop went by way of %v", answer["route"])
	}
	return err
}

func (e *evening) mayRunMatches(may bool) error {
	accounts, err := e.admin.get("/api/v1/accounts")
	if err != nil {
		return err
	}
	for _, account := range list(accounts["accounts"]) {
		if at(account, "username") == "operator" {
			return done(e.admin.send("PATCH", fmt.Sprintf("/api/v1/accounts/%v", at(account, "id")),
				object{"permissions": object{"run_matches": may}}))
		}
	}
	return fmt.Errorf("there is no operator among %v", accounts)
}

func (e *evening) firstMatch() {
	e.begin("A match, with rights that change")
	e.must("the operator puts two teams into a test match and bypasses the empty stations", func() error {
		if _, err := e.operator.post("/api/v1/match/load", object{"data": object{"matchId": 0}}); err != nil {
			return err
		}
		if _, err := e.operator.post("/api/v1/match/teams", object{"data": object{
			"Red1": rehearsalTeams[0], "Blue1": rehearsalTeams[3],
		}}); err != nil {
			return err
		}
		return done(e.operator.post("/api/v1/match/bypass_empty", object{}))
	})
	e.check("the driver station's app says that it is not ready, as the robot is off", func() error {
		return within(12*time.Second, func() error {
			state, err := e.atStation().get("/api/state")
			if err != nil {
				return err
			}
			if next := fmt.Sprint(at(state, "ready", "next")); at(state, "ready", "ready") != false ||
				next != "robot-computer" { // The access point says that the radio is there.
				return fmt.Errorf("it says %v, and next comes %s", at(state, "ready", "title"), next)
			}
			return nil
		})
	})
	e.must("the operator has looked at the stop buttons that were unlinked while the FMS did not have the robots", func() error {
		return e.clearFaults(e.operator)
	})
	e.must("both driver stations reach the FMS, one from behind its guard", func() error {
		for station, one := range map[string]struct {
			team int
			on   *computer
		}{"R1": {rehearsalTeams[0], e.station}, "B1": {rehearsalTeams[3], e.partner}} {
			robot, err := newRobot(one.team, one.on)
			if err != nil {
				return err
			}
			e.robots[station] = robot
		}
		return e.allLinked()
	})
	e.check("and the app says that it is ready", e.ready(true))
	e.starts()
	e.check("the field cannot be switched from under a match", refuses(502, "match", func() (object, error) {
		return e.changeMode("fms-ds")
	}))
	e.check("the operator loses the right to run matches, and at once cannot end this one", func() error {
		closed, end, err := e.operator.listen("/api/v1/app/live", func(string, json.RawMessage) {})
		if err != nil {
			return err
		}
		defer end()
		if err = e.mayRunMatches(false); err != nil {
			return err
		}
		if err = refuses(403, "", func() (object, error) {
			return e.operator.post("/api/v1/match/abort", object{})
		})(); err != nil {
			return err
		}
		select {
		case <-closed:
			return nil
		case <-time.After(2 * time.Second):
			return errors.New("the connection opened with the old rights stays open")
		}
	})
	e.check("the match goes on for both robots all the same", stays(time.Second, e.drives(0, "R1", "B1")))
	e.check("the driver station's app stops its own robot at once, from behind the guard", e.atOnce("R1", e.stationStops))
	e.check("and no other robot", stays(600*time.Millisecond, e.drives(0, "B1")))
	e.must("the operator gets the right back and ends the match, which stops the other robot at once", func() error {
		if err := e.mayRunMatches(true); err != nil {
			return err
		}
		return errors.Join(
			e.atOnce("B1", func() error { return done(e.operator.post("/api/v1/match/abort", object{})) })(),
			e.reaches("post_match", "", 3*time.Second)(),
		)
	})
}

func (e *evening) offTheList() {
	e.begin("The driver station is taken off the list")
	e.must("somebody at the field computer takes it off, and its app says so", func() error {
		body := bytes.NewReader(fmt.Appendf(nil, `{"action": "remove", "key": %q}`, e.key))
		response, err := e.field.client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/driver-stations", fieldAppPort),
			"application/json", body)
		if err != nil {
			return err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return errors.New(response.Status)
		}
		return says(e.atStation(), "/api/state", "asking", 15*time.Second, "key", "state")()
	})
	e.check("it cannot change the field any more", func() error {
		return errors.Join(
			refuses(502, "let this computer in first", func() (object, error) { return e.changeMode("fms-ds") })(),
			e.inControl(false),
		)
	})
}

func (e *evening) secondMatch() {
	e.begin("The same teams again")
	e.must("one command posts the score and puts the same teams on the field", func() error {
		if _, err := e.operator.post("/api/v1/match/commit_again", object{}); err != nil {
			return err
		}
		if err := errors.Join(e.reaches("pre_match", "", 5*time.Second)(), e.allLinked()); err != nil {
			return err
		}
		match, err := e.match()
		if err != nil {
			return err
		}
		for _, robot := range list(match["robots"]) {
			if empty := at(robot, "team") == 0.0; at(robot, "bypassed") != empty {
				return fmt.Errorf("the stations are %v", match["robots"])
			}
		}
		return nil
	})
	e.check("nothing starts by itself", stays(2*time.Second, e.reaches("pre_match", "", 0)))
	e.starts()
	e.check("the driver station that is off the list still stops its robot at once", e.atOnce("R1", e.stationStops))
	e.check("the field stop button stops the other one at once, and ends the match", func() error {
		return errors.Join(
			e.atOnce("B1", func() error { return e.button.hit("field_stop", true) })(),
			e.reaches("post_match", "", 3*time.Second)(),
		)
	})
	e.must("the button is let go, and somebody has looked at it", func() error {
		return errors.Join(e.button.hit("field_stop", false), e.clearFaults(e.operator))
	})
}

// clearFaults says that somebody has looked at every device that needed it, which starting a match waits for.
func (e *evening) clearFaults(who *phone) error {
	return within(2*time.Second, func() error { return done(who.post("/api/v1/match/clear_faults", object{})) })
}

func (e *evening) breakAndQueue() {
	e.begin("A break, and the practice queue")
	e.must("the operator posts the score and starts a timeout", func() error {
		return errors.Join(
			done(e.operator.post("/api/v1/match/commit", object{})),
			e.reaches("pre_match", "", 5*time.Second)(),
			done(e.operator.post("/api/v1/match/timeout", object{"data": object{"durationSec": 60, "description": "Pause"}})),
			e.reaches("timeout", "", 2*time.Second)(),
		)
	})
	e.check("somebody leans on the field stop button, and the timeout goes on", func() error {
		return errors.Join(
			e.button.hit("field_stop", true), stays(1500*time.Millisecond, e.reaches("timeout", "", 0))(),
			e.button.hit("field_stop", false),
		)
	})
	e.must("the operator ends the timeout and loads an empty test match", func() error {
		return errors.Join(
			e.clearFaults(e.operator),
			done(e.operator.post("/api/v1/match/abort", object{})),
			within(15*time.Second, func() error {
				return done(e.operator.post("/api/v1/match/load", object{"data": object{"matchId": 0}}))
			}),
			e.reaches("pre_match", "", 5*time.Second)(),
		)
	})
	e.check("the queue loads a match by itself when two teams have joined, and does not start it", func() error {
		if err := e.operator.submit("/practice/queue/options", url.Values{"auto": {"true"}, "teams": {"2"}}); err != nil {
			return err
		}
		for i, team := range []int{rehearsalTeams[0], rehearsalTeams[3]} {
			if err := e.nobody.submit("/queue/join", url.Values{"team": {fmt.Sprint(team)}}); err != nil {
				return err
			}
			match, err := e.match()
			if err != nil {
				return err
			}
			if loaded := at(match, "match", "shortName") == "P1"; loaded != (i == 1) {
				return fmt.Errorf("after %d teams %v is on the field", i+1, at(match, "match", "shortName"))
			}
		}
		return stays(1500*time.Millisecond, e.loads("P1"))()
	})
}

func (e *evening) stopsLinked() error {
	return says(e.atStation(), "/api/panel", "fms", 0, "panel", "route")()
}

func (e *evening) everyProgram() {
	e.begin("Every program still gets through to the FMS")
	since := time.Now()
	e.check("the camera program reports, and follows the match", func() error {
		return errors.Join(e.camerasReport(since),
			says(e.here(e.cameras, cameraPort), "/fms.json", e.matchName(), 5*time.Second, "match")())
	})
	e.check("the stream program hears the FMS, and shows the match", func() error {
		stream := e.here(e.cameras, streamPort)
		return errors.Join(
			says(stream, "/state.json", true, 10*time.Second, "fms", "connected")(),
			says(stream, "/state.json", e.matchName(), 10*time.Second, "fms", "match", "match")(),
		)
	})
	e.check("the stops of the driver station's app are linked", e.stopsLinked)
	e.check("the field app reads and changes the FMS", func() error {
		page, err := e.admin.get("/api/v1/access")
		if err == nil && (page["devicesError"] != "" || page["network"] == nil) {
			err = fmt.Errorf("the FMS and the field app do not reach each other: %v", page["devicesError"])
		}
		if err != nil {
			return err
		}
		if problems := list(at(page, "network", "problems")); slices.ContainsFunc(problems, func(one any) bool {
			return strings.Contains(fmt.Sprint(one), "Galaxia")
		}) {
			return fmt.Errorf("the field app says %v", problems)
		}
		return nil
	})
	e.check("an account that was made for a while ends by itself, with what it had open", e.accountEnds)
	e.check("with watching closed to who does not sign in, the stream program still hears the FMS", func() error {
		if _, err := e.admin.send("PATCH", "/api/v1/field", object{"openReading": false}); err != nil {
			return err
		}
		return errors.Join(
			refuses(401, "", func() (object, error) { return e.nobody.get("/api/v1/match") })(),
			// It notices the closed connection first.
			stays(2*time.Second, func() error { return nil })(),
			says(e.here(e.cameras, streamPort), "/state.json", true, 15*time.Second, "fms", "connected")(),
			says(e.here(e.cameras, streamPort), "/state.json", e.matchName(), 10*time.Second, "fms", "match", "match")(),
		)
	})
	e.check("the button at the desk is linked", func() error { return e.boardIs("ready") })
	e.check("a browser that signed in works, but not for a page of another site", e.browser)
}

// accountEnds makes an account with a few seconds to live. The FMS looks for ended ones every ten seconds.
func (e *evening) accountEnds() error {
	const lives = 3 * time.Second
	if _, err := e.admin.post("/api/v1/accounts", object{
		"username": "guest", "password": "a-long-password", "name": "Guest", "role": "scorer",
		"ends": time.Now().Add(lives).Format(time.RFC3339Nano),
	}); err != nil {
		return err
	}
	guest, err := e.signIn("guest")
	if err != nil {
		return err
	}
	closed, end, err := guest.listen("/api/v1/app/live", func(string, json.RawMessage) {})
	if err != nil {
		return err
	}
	defer end()
	select {
	case <-closed:
	case <-time.After(lives + 12*time.Second):
		return errors.New("what it had open stays open")
	}
	if _, err = e.signIn("guest"); err == nil {
		return errors.New("it can sign in again")
	}
	return refuses(401, "", func() (object, error) { return guest.get("/api/v1/match") })()
}

// matchName is what people call the match on the field.
func (e *evening) matchName() any {
	match, err := e.match()
	if err != nil {
		return err
	}
	return at(match, "match", "longName")
}

// camerasReport waits for a report of the cameras' computer that came after a moment.
func (e *evening) camerasReport(since time.Time) error {
	return within(12*time.Second, func() error {
		cameras, err := e.viewer.get("/api/v1/cameras")
		if err != nil {
			return err
		}
		for _, receiver := range list(cameras["receivers"]) {
			seen, _ := time.Parse(time.RFC3339, fmt.Sprint(at(receiver, "lastSeen")))
			if at(receiver, "address") == e.cameras.ip && seen.After(since) {
				return nil
			}
		}
		return fmt.Errorf("there is no new report among %v", cameras["receivers"])
	})
}

// browser signs in on the FMS's page at the laptop, with a cookie as browsers do.
func (e *evening) browser() error {
	own := "http://" + e.fms.address()
	ask := func(path, site, contentType, body string, cookies []*http.Cookie) (*http.Response, error) {
		request, err := http.NewRequest("POST", own+path, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		request.Header.Set("Content-Type", contentType)
		request.Header.Set("Origin", site)
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		response, err := e.laptop.client.Do(request)
		if err == nil {
			response.Body.Close()
		}
		return response, err
	}
	form := url.Values{"username": {"operator"}, "password": {"a-long-password"}}.Encode()
	signedIn, err := ask("/login", own, "application/x-www-form-urlencoded", form, nil)
	if err != nil {
		return err
	}
	if len(signedIn.Cookies()) == 0 {
		return fmt.Errorf("the sign-in gave no cookie: %s", signedIn.Status)
	}
	for site, want := range map[string]int{own: http.StatusOK, otherSite: http.StatusForbidden} {
		answer, err := ask("/api/v1/match/test_name", site, "application/json", `{"data": "Demo"}`, signedIn.Cookies())
		if err != nil {
			return err
		}
		if answer.StatusCode != want {
			return fmt.Errorf("a page of %s got %s and not %d", site, answer.Status, want)
		}
	}
	return nil
}

func (e *evening) afterwards() {
	e.begin("Afterwards")
	e.check("the activity log names who changed what computers can reach, and who took the right away", func() error {
		log, err := e.admin.get("/api/v1/audit?limit=500")
		if err != nil {
			return err
		}
		for _, action := range []string{"access.guard", "access.device", "accounts.change"} {
			if !slices.ContainsFunc(list(log["entries"]), func(entry any) bool {
				return at(entry, "action") == action && at(entry, "who") == "owner"
			}) {
				return fmt.Errorf("there is no %s of the owner", action)
			}
		}
		return nil
	})
	programs := e.running()
	for _, name := range slices.Sorted(maps.Keys(programs)) {
		one := programs[name]
		e.check("the "+name+" is still there and wrote of no crash", func() error {
			return errors.Join(one.ended(), one.crashed())
		})
	}
}
