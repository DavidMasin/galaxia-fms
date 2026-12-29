// What the team's evening tries of the pages that came after 1.3.0, and of what passes between them. Each is tried when
// this Galaxia has its route, so the evening can be played while they come in one after the other.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// part begins a part of the evening if its route is there.
func (e *teamEvening) part(route, title string, play func()) {
	if !e.has(route) {
		fmt.Fprintf(e.out, "\n%s: not in this Galaxia (%s)\n", title, route)
		return
	}
	e.begin(title)
	play()
}

func (e *teamEvening) tonightsParts() {
	e.part("/api/v1/batteries", "The robot's batteries", e.batteries)
	e.part("/api/v1/robot/check", "A check before driving", e.robotCheck)
	e.part("/api/v1/robot/code", "Which code ran", e.codeJournal)
	e.part("/api/v1/practice/drills", "A drill", e.drill)
	e.part("/api/v1/notices", "Notices", e.notices)
	e.part("/displays/workshop", "The screen in the workshop", e.workshop)
	if e.has("/api/v1/bench") {
		e.begin("After all that")
		e.check("the gate still never moved", e.gateStays)
		e.check("the robot is as its driver station left it", says(e.programmer, "/api/v1/robot", false, 5*time.Second, "enabled"))
	}
}

func entry(all any, what func(any) bool) any {
	if i := slices.IndexFunc(list(all), what); i >= 0 {
		return list(all)[i]
	}
	return nil
}

func (e *teamEvening) batteries() {
	var id string
	e.must("a battery gets a name, and is said to be the one in the robot", func() error {
		answer, err := e.programmer.post("/api/v1/batteries", object{"name": "Seven"})
		if err != nil {
			return err
		}
		if answer, err = e.programmer.get("/api/v1/batteries"); err != nil {
			return err
		}
		made := entry(answer["batteries"], func(one any) bool { return at(one, "name") == "Seven" })
		if made == nil {
			return fmt.Errorf("it is not among %v", answer["batteries"])
		}
		id = fmt.Sprint(at(made, "id"))
		if _, err = e.programmer.post("/api/v1/batteries/current", object{"battery": id}); err != nil {
			return err
		}
		return says(e.programmer, "/api/v1/batteries", id, 0, "current", "battery")()
	})
	e.check("the next drive counts as a use of it", func() error {
		if _, err := e.drive(teleopWord, 2*time.Second); err != nil {
			return err
		}
		return within(15*time.Second, func() error {
			answer, err := e.programmer.get("/api/v1/batteries/" + id)
			if err == nil && len(list(answer["uses"])) != 1 {
				err = fmt.Errorf("its uses are %v", answer["uses"])
			}
			return err
		})
	})
	e.check("who only runs practice, and who did not sign in, does not see them", func() error {
		return errors.Join(
			refuses(403, "", func() (object, error) { return e.driver.get("/api/v1/batteries") })(),
			refuses(401, "", func() (object, error) { return e.nobody.get("/api/v1/batteries") })(),
		)
	})
}

func (e *teamEvening) robotCheck() {
	e.check("it says every line in words, with what to do where something is wrong", func() error {
		answer, err := e.programmer.get("/api/v1/robot/check?measure=1")
		if err != nil {
			return err
		}
		if len(list(answer["lines"])) == 0 {
			return fmt.Errorf("it is %v", answer)
		}
		for _, line := range list(answer["lines"]) {
			state := fmt.Sprint(at(line, "state"))
			if !slices.Contains([]string{"ok", "warn", "bad"}, state) || at(line, "words") == "" ||
				(state != "ok") != (at(line, "fix") != "") {
				return fmt.Errorf("a line is %v", line)
			}
		}
		return nil
	})
	e.check("it sees the robot's program and its battery", func() error {
		answer, err := e.programmer.get("/api/v1/robot/check")
		if err != nil {
			return err
		}
		for _, id := range []string{"code", "battery"} {
			if entry(answer["lines"], func(line any) bool { return at(line, "id") == id }) == nil {
				return fmt.Errorf("there is no line on %s: %v", id, answer)
			}
		}
		return nil
	})
	e.check("a check enables nothing", says(e.programmer, "/api/v1/robot", false, 0, "enabled"))
}

func (e *teamEvening) codeJournal() {
	e.check("it knows what runs now", says(e.programmer, "/api/v1/robot/code", "arm-faster", 5*time.Second, "running", "branch"))
	e.check("the evening's list has both, with their recordings and the practice run", func() error {
		return within(15*time.Second, func() error {
			answer, err := e.programmer.get("/api/v1/robot/code/journal?day=today")
			if err != nil {
				return err
			}
			first := entry(answer["entries"], func(one any) bool { return at(one, "branch") == "arm" })
			second := entry(answer["entries"], func(one any) bool { return at(one, "branch") == "arm-faster" })
			if len(list(at(first, "recordings"))) != 1 || len(list(at(second, "recordings"))) < 2 ||
				len(list(at(second, "runs"))) != len(e.runs) {
				return fmt.Errorf("the entries are %v", answer["entries"])
			}
			return nil
		})
	})
	e.check("the programmer notes what the code was about", func() error {
		answer, err := e.programmer.get("/api/v1/robot/code/journal?day=today")
		if err != nil {
			return err
		}
		if len(list(answer["entries"])) == 0 {
			return errors.New("there is no entry")
		}
		return done(e.programmer.send("PATCH", fmt.Sprintf("/api/v1/robot/code/journal/%v",
			at(list(answer["entries"])[0], "id")), object{"note": "tuned the arm"}))
	})
	if e.has("/tonight") {
		e.check("the evening's page and its PDF open for the mentor, and not for who did not sign in", func() error {
			for path, want := range map[string]string{"/tonight": "<html", "/reports/pdf/tonight": "%PDF"} {
				response, err := e.mentor.request(path)
				if err != nil {
					return err
				}
				data, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(data), want) {
					return fmt.Errorf("%s is %s, %.80q, %v", path, response.Status, data, err)
				}
				if response, err = e.nobody.request(path); err != nil {
					return err
				}
				response.Body.Close()
				if response.StatusCode == http.StatusOK {
					return fmt.Errorf("%s opens for everybody", path)
				}
			}
			return nil
		})
	}
}

// runDrill drives the drill with a press for each cycle, and gives the run.
func (e *teamEvening) runDrill(part string, cycles int, each time.Duration) (any, error) {
	if _, err := e.driver.post("/api/v1/practice/setup", object{
		"teams": object{"R1": ownTeam}, "part": part, "driver": "Noa",
	}); err != nil {
		return nil, err
	}
	if err := says(e.driver, "/api/v1/practice", "ready", 20*time.Second, "state")(); err != nil {
		return nil, err
	}
	if _, err := e.driver.post("/api/v1/practice/start", nil); err != nil {
		return nil, err
	}
	if err := says(e.driver, "/api/v1/practice", "running", 10*time.Second, "state")(); err != nil {
		return nil, err
	}
	state, err := e.driver.get("/api/v1/practice")
	if err != nil {
		return nil, err
	}
	for range cycles {
		time.Sleep(each)
		if _, err = e.driver.post("/api/v1/practice/mark", nil); err != nil {
			return nil, err
		}
	}
	var run any
	err = within(5*time.Second, func() error {
		answer, err := e.driver.get("/api/v1/practice")
		if err == nil && answer["state"] == "running" {
			err = errors.New("the drill does not end with its last cycle")
		}
		if err == nil {
			if run = answer["lastRun"]; at(run, "id") != state["runId"] {
				err = fmt.Errorf("the last run is %v", run)
			}
		}
		return err
	})
	e.runs = append(e.runs, fmt.Sprint(state["runId"]))
	return run, err
}

func (e *teamEvening) drill() {
	var part string
	e.must("a drill is made with no device: three cycles as fast as you can", func() error {
		if _, err := e.mayMakeDrills().post("/api/v1/practice/drills", object{
			"name": "Three cycles", "kind": "fastest", "cycles": 3, "minutes": 1, "counts": "press",
		}); err != nil {
			return err
		}
		state, err := e.driver.get("/api/v1/practice")
		if err != nil {
			return err
		}
		made := entry(state["parts"], func(one any) bool { return at(one, "name") == "Three cycles" })
		if made == nil {
			return fmt.Errorf("it is not among %v", state["parts"])
		}
		part = fmt.Sprint(at(made, "id"))
		return nil
	})
	e.must("the driver does it, and it ends with the last cycle", func() error {
		run, err := e.runDrill(part, 3, 700*time.Millisecond)
		if err == nil && at(run, "result") == nil {
			err = fmt.Errorf("the run is %v", run)
		}
		return err
	})
	e.check("a faster one is a personal best", func() error {
		run, err := e.runDrill(part, 3, 300*time.Millisecond)
		if err == nil && at(run, "standing", "best") != true {
			err = fmt.Errorf("the run is %v", run)
		}
		return err
	})
}

func (e *teamEvening) mayMakeDrills() *phone { return e.driver }

func (e *teamEvening) noticed(who *phone, key string) (bool, error) {
	answer, err := who.get("/api/v1/notices")
	return entry(answer["notices"], func(one any) bool { return at(one, "key") == key && at(one, "overAt") == nil }) != nil, err
}

// waitingIsTold is asked while the laptop waits.
func (e *teamEvening) waitingIsTold() error {
	return within(15*time.Second, func() error {
		mentor, err := e.noticed(e.mentor, "computers.waiting")
		programmer, err2 := e.noticed(e.programmer, "computers.waiting")
		if err = errors.Join(err, err2); err == nil && (!mentor || programmer) {
			err = fmt.Errorf("mentor %v, programmer %v", mentor, programmer)
		}
		return err
	})
}

func (e *teamEvening) notices() {
	e.check("a low battery is told to the programmers, and not to who may not see the robot", func() error {
		e.code.charge(11.2)
		defer e.code.charge(12.6)
		if err := within(50*time.Second, func() error {
			there, err := e.noticed(e.programmer, "robot.battery")
			if err == nil && !there {
				err = errors.New("there is none")
			}
			return err
		}); err != nil {
			return err
		}
		there, err := e.noticed(e.driver, "robot.battery")
		if err == nil && there {
			err = errors.New("the driver gets it, who may not see the robot")
		}
		return err
	})
}

func (code *robotCode) charge(volts float64) {
	code.mu.Lock()
	defer code.mu.Unlock()
	code.battery = volts
}

func (e *teamEvening) workshop() {
	e.check("it opens with no sign-in", func() error {
		response, err := e.nobody.request("/displays/workshop?displayId=100")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return errors.New(response.Status)
		}
		return nil
	})
	e.check("it names no person to everybody", func() error {
		said := make(chan string, 64)
		closed, end, err := e.nobody.listen("/displays/workshop/websocket?displayId=100", func(kind string, data json.RawMessage) {
			if kind == "workshop" {
				select {
				case said <- string(data):
				default:
				}
			}
		})
		if err != nil {
			return err
		}
		defer end()
		select {
		case text := <-said:
			for _, name := range []string{"Noa", "mentor", "programmer", "Owner"} {
				if strings.Contains(text, name) {
					return fmt.Errorf("it says %s: %s", name, text)
				}
			}
			return nil
		case err = <-closed:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("it says nothing")
		}
	})
}
