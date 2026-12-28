// The rehearsal itself: what the people, the robots and the devices of a field do on an evening of matches, and what
// has to come of it. Everything goes through the doors people and devices use: the app's API with a sign-in, MQTT, and
// the driver station protocol.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// finding is one thing that was looked at.
type finding struct {
	Part string        // Which part of the rehearsal.
	What string        // What should be so.
	Err  error         // Why it is not.
	Took time.Duration // How long it took.
}

type rehearsal struct {
	out      io.Writer
	fms      *fms
	findings []finding
	part     string

	admin, technician, operator, referee, team, viewer *phone

	boards map[string]*board
	stage  *stage
	robots map[string]*robot

	mu   sync.Mutex
	live map[string]int // How many messages of each kind the viewer's phone got.
}

// given ends the rehearsal: what follows cannot be tried without it.
type given struct{ err error }

// check notes whether something is as it should be, and goes on either way.
func (r *rehearsal) check(what string, ask func() error) bool {
	begin := time.Now()
	err := ask()
	one := finding{Part: r.part, What: what, Err: err, Took: time.Since(begin)}
	r.findings = append(r.findings, one)
	mark := "ok  "
	if err != nil {
		mark = "FAIL"
	}
	fmt.Fprintf(r.out, "  %s %s (%.2f s)\n", mark, what, one.Took.Seconds())
	if err != nil {
		fmt.Fprintf(r.out, "       %s\n", strings.ReplaceAll(err.Error(), "\n", "\n       "))
	}
	return err == nil
}

// must is check for what the rest needs.
func (r *rehearsal) must(what string, ask func() error) {
	if !r.check(what, ask) {
		panic(given{r.findings[len(r.findings)-1].Err})
	}
}

func (r *rehearsal) begin(part string) {
	r.part = part
	fmt.Fprintf(r.out, "\n%s\n", part)
}

// rehearse plays the whole evening on the program and returns everything it looked at.
func rehearse(repository, binary string, out io.Writer) (findings []finding, err error) {
	folder, err := os.MkdirTemp("", "galaxia-rehearsal-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	r := &rehearsal{out: out, boards: map[string]*board{}, robots: map[string]*robot{}, live: map[string]int{}}
	if r.fms, err = prepareFms(repository, binary, folder); err != nil {
		return nil, err
	}
	defer r.close()
	defer func() {
		findings = r.findings
		if stop := recover(); stop != nil {
			if _, ours := stop.(given); !ours {
				panic(stop)
			}
			r.check("the rehearsal comes to its end", func() error { return errors.New("it had to stop here") })
			findings = r.findings
			fmt.Fprintf(out, "\nThe last lines of the FMS:\n%s\n", lastLines(r.fms.output.String(), 25))
		}
	}()
	r.setUp()
	r.wholeMatch()
	r.dropOuts()
	r.between()
	r.openGate()
	r.stops()
	r.byHand()
	r.powerCut()
	r.practiceEvening()
	r.afterwards()
	return r.findings, nil
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(lines[max(0, len(lines)-count):], "\n")
}

func (r *rehearsal) close() {
	if r.stage != nil {
		r.stage.close()
	}
	for _, robot := range r.robots {
		robot.close()
	}
	r.fms.kill()
	for _, board := range r.boards {
		board.Close()
	}
}

// Small questions

func done(_ object, err error) error { return err }

// refuses is right when the FMS said no with this status, and with these words in its reason.
func refuses(status int, words string, ask func() (object, error)) func() error {
	return func() error {
		_, err := ask()
		var no *refused
		switch {
		case err == nil:
			return errors.New("it was allowed")
		case !errors.As(err, &no):
			return err
		case no.status != status:
			return fmt.Errorf("it was refused with %v and not with %d", no, status)
		case !strings.Contains(no.message, words):
			return fmt.Errorf("the reason %q says nothing about %q", no.message, words)
		}
		return nil
	}
}

// at reads a value inside an answer: at(answer, "match", "id").
func at(value any, path ...string) any {
	for _, key := range path {
		fields, _ := value.(object)
		value = fields[key]
	}
	return value
}

func list(value any) []any {
	items, _ := value.([]any)
	return items
}

func (r *rehearsal) match() (object, error) { return r.viewer.get("/api/v1/match") }

// reaches waits for the match to be in a state, and in a phase if one is named.
func (r *rehearsal) reaches(state, phase string, timeout time.Duration) func() error {
	return func() error {
		return within(timeout, func() error {
			match, err := r.match()
			if err != nil {
				return err
			}
			if match["state"] != state || phase != "" && match["phaseId"] != phase {
				return fmt.Errorf("it is %v %v and not %s %s", match["state"], match["phaseId"], state, phase)
			}
			return nil
		})
	}
}

func (r *rehearsal) score(alliance string) (float64, error) {
	match, err := r.match()
	if err != nil {
		return 0, err
	}
	score, ok := at(match, "score", "alliances", alliance, "score").(float64)
	if !ok {
		return 0, fmt.Errorf("the match has no score of %s", alliance)
	}
	return score, nil
}

func (r *rehearsal) scores(red, blue float64) func() error {
	return func() error {
		return within(2*time.Second, func() error {
			gotRed, err := r.score("red")
			if err != nil {
				return err
			}
			gotBlue, err := r.score("blue")
			if err == nil && (gotRed != red || gotBlue != blue) {
				err = fmt.Errorf("the score is %g to %g and not %g to %g", gotRed, gotBlue, red, blue)
			}
			return err
		})
	}
}

func (r *rehearsal) lights(device, channel string, on bool, timeout time.Duration) func() error {
	return func() error {
		return within(timeout, func() error {
			if seen := r.boards[device].sees(channel); (seen["on"] == true) != on {
				return fmt.Errorf("%s/%s shows %v", device, channel, seen)
			}
			return nil
		})
	}
}

// drives waits until exactly the robots at these stations are enabled.
func (r *rehearsal) drives(timeout time.Duration, stations ...string) func() error {
	return func() error {
		return within(timeout, func() error {
			var wrong []string
			for station, robot := range r.robots {
				if want := strings.Contains(strings.Join(stations, " "), station); robot.now().enabled != want {
					wrong = append(wrong, fmt.Sprintf("%s enabled: %t", station, !want))
				}
			}
			if len(wrong) > 0 {
				return errors.New(strings.Join(wrong, ", "))
			}
			return nil
		})
	}
}

// stays is right when something is so all the time.
func stays(length time.Duration, ask func() error) func() error {
	return func() error {
		for begin := time.Now(); time.Since(begin) < length; time.Sleep(20 * time.Millisecond) {
			if err := ask(); err != nil {
				return fmt.Errorf("after %.2f s: %w", time.Since(begin).Seconds(), err)
			}
		}
		return nil
	}
}

func (r *rehearsal) still() error {
	if r.stage.moving() {
		return errors.New("the stage moves")
	}
	return nil
}

func (r *rehearsal) stageMoves(timeout time.Duration) func() error {
	return func() error {
		return within(timeout, func() error {
			if !r.stage.moving() {
				control, _ := r.viewer.get("/api/v1/automations")
				return fmt.Errorf("the stage stands still; moving parts: %v; lock: %v", control["movingParts"], control["lock"])
			}
			return nil
		})
	}
}

// stopsStage does something that has to stop the stage, and is right if the stage stood still soon enough.
func (r *rehearsal) stopsStage(limit time.Duration, do func() error) func() error {
	return func() error {
		if !r.stage.moving() {
			return errors.New("the stage was not moving, so this shows nothing")
		}
		begin := time.Now()
		if err := do(); err != nil {
			return err
		}
		if err := within(limit+time.Second, r.still); err != nil {
			return err
		}
		if took := r.stage.lastMoved().Sub(begin); took > limit {
			return fmt.Errorf("the stage moved for another %v, more than %v", took.Round(time.Millisecond), limit)
		}
		return nil
	}
}

func (r *rehearsal) allowMotion(who *phone) error {
	return done(who.post("/api/v1/device-motion/allow", nil))
}

func (r *rehearsal) motionLocked() error {
	control, err := r.viewer.get("/api/v1/automations")
	if err == nil && control["lock"] == nil {
		err = errors.New("moving parts are free to move")
	}
	return err
}

// pass lets pieces go through a goal, one at a time.
func (r *rehearsal) pass(goal string, pieces int) error {
	for range pieces {
		if err := r.boards[goal].press("count", "+1"); err != nil {
			return err
		}
		time.Sleep(60 * time.Millisecond)
	}
	return nil
}

func (r *rehearsal) pressStart() error {
	button := r.boards["start"]
	if err := button.press("button", 1); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	return button.press("button", 0)
}

// startMatch does what the crew does before each match and starts it.
func (r *rehearsal) startMatch() {
	r.check("the start button counts, and the operator starts the match", func() error {
		if err := r.pressStart(); err != nil {
			return err
		}
		for _, robot := range r.robots {
			robot.forget()
		}
		return within(3*time.Second, func() error { return done(r.operator.post("/api/v1/match/start", object{})) })
	})
	r.must("the match counts down", r.reaches("countdown", "", time.Second))
}

// load puts a match on the field.
func (r *rehearsal) load(name string) error {
	matches, err := r.operator.get("/api/v1/matches")
	if err != nil {
		return err
	}
	for _, match := range list(matches["matches"]) {
		if at(match, "shortName") == name {
			_, err = r.operator.post("/api/v1/match/load", object{"data": object{"matchId": at(match, "id")}})
			if err != nil {
				return err
			}
			return r.loads(name)()
		}
	}
	return fmt.Errorf("there is no match %s", name)
}

func (r *rehearsal) loads(name string) func() error {
	return func() error {
		return within(5*time.Second, func() error {
			match, err := r.match()
			if err == nil && (at(match, "match", "shortName") != name || match["state"] != "pre_match") {
				err = fmt.Errorf("%v is on the field, %v", at(match, "match", "shortName"), match["state"])
			}
			return err
		})
	}
}

// The parts of the evening

func (r *rehearsal) setUp() {
	r.begin("Setting up")
	r.must("the FMS starts", r.fms.start)
	nobody := &phone{fms: r.fms, who: "nobody"}

	r.must("the first account is made, and logins are on from then", func() error {
		answer, err := nobody.post("/api/v1/auth/setup", object{
			"username": "owner", "password": "a-long-password", "name": "Owner", "device": "Rehearsal",
		})
		if err != nil {
			return err
		}
		r.admin = &phone{fms: r.fms, who: "owner", token: fmt.Sprint(answer["token"])}
		field, err := nobody.get("/api/v1/field")
		if err == nil && field["signInRequired"] != true {
			err = errors.New("the pages are open to everybody")
		}
		return err
	})
	r.must("the crew gets accounts and signs in", func() error {
		for _, account := range []struct {
			to   **phone
			role string
			team int
		}{
			{&r.technician, "technician", 0}, {&r.operator, "operator", 0}, {&r.referee, "referee", 0},
			{&r.team, "team", rehearsalTeams[0]}, {&r.viewer, "read-only", 0},
		} {
			if _, err := r.admin.post("/api/v1/accounts", object{
				"username": account.role, "password": "a-long-password", "name": account.role, "role": account.role,
				"team": account.team,
			}); err != nil {
				return fmt.Errorf("%s: %w", account.role, err)
			}
			answer, err := nobody.post("/api/v1/auth/login", object{
				"username": account.role, "password": "a-long-password", "device": "Rehearsal",
			})
			if err != nil {
				return fmt.Errorf("%s: %w", account.role, err)
			}
			*account.to = &phone{fms: r.fms, who: account.role, token: fmt.Sprint(answer["token"])}
		}
		return nil
	})
	r.listenLive()

	r.must("the boards find the FMS and wait to be let in", func() error {
		for _, want := range fieldDevices {
			board, err := newBoard(want, r.fms.mqttPort)
			if err != nil {
				return err
			}
			r.boards[want.id] = board
		}
		var err error
		if r.stage, err = newStage(r.boards["stage"]); err != nil {
			return err
		}
		return r.allBoards("pending", 5*time.Second)
	})
	r.check("without a sign-in nothing can be changed", func() error {
		for _, path := range []string{
			"/api/v1/stop", "/api/v1/match/start", "/api/v1/devices/horn/approve", "/api/v1/device-motion/allow",
			"/api/v1/automations/pause",
		} {
			if err := refuses(401, "", func() (object, error) { return nobody.post(path, object{"target": "match"}) })(); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return nil
	})
	r.check("a viewer cannot change anything either", func() error {
		for _, path := range []string{
			"/api/v1/stop", "/api/v1/match/start", "/api/v1/devices/horn/approve", "/api/v1/device-motion/allow",
			"/api/v1/automations/pause", "/setup/automation/save",
		} {
			if err := refuses(403, "", func() (object, error) { return r.viewer.post(path, object{"target": "match"}) })(); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return nil
	})
	r.must("the technician lets every board in", func() error {
		for _, want := range fieldDevices {
			if _, err := r.technician.post("/api/v1/devices/"+want.id+"/approve", nil); err != nil {
				return fmt.Errorf("%s: %w", want.id, err)
			}
		}
		return r.allBoards("ready", 5*time.Second)
	})
	r.must("the technician gives the boards their jobs", func() error {
		for _, job := range []struct {
			channel, job string
			answers      object
		}{
			{"stop-r1/channels/estop", "estop", object{"station": "R1"}},
			{"stop-r1/channels/astop", "astop", object{"station": "R1"}},
			{"stop-b1/channels/estop", "estop", object{"station": "B1"}},
			{"stop-b1/channels/astop", "astop", object{"station": "B1"}},
			{"field-stop/channels/field_stop", "field_stop", nil},
			{"start/channels/button", "start_gate", nil},
			{"start/channels/lamp", "lamp", object{"when": "start_gate"}},
			{"goal-red/channels/count", "count", object{"element": "balls", "alliance": "red"}},
			{"goal-blue/channels/count", "count", object{"element": "balls", "alliance": "blue"}},
			{"stop-r1/channels/lamp", "lamp", object{"when": "running"}},
		} {
			if _, err := r.technician.send(
				"PUT", "/api/v1/devices/"+job.channel+"/job", object{"job": job.job, "answers": job.answers},
			); err != nil {
				return fmt.Errorf("%s: %w", job.channel, err)
			}
		}
		return nil
	})
	r.must("the technician adds the ready-made automations", func() error {
		for _, one := range []struct {
			id      string
			answers object
		}{
			{"gate-closed", object{"switch": "gate/gate"}},
			{"horn-start-end", object{"output": "horn/horn", "seconds": 1}},
			{"last-seconds", object{"output": "stack/amber", "seconds": 4}},
			{"flash-on-score", object{"output": "goal-red/light", "alliance": "red", "seconds": 0.5}},
			{"flash-on-score", object{"output": "goal-blue/light", "alliance": "blue", "seconds": 0.5}},
			{"stop-light", object{"output": "stack/red"}},
			{"safe-to-enter-light", object{"output": "stack/green"}},
			{"move-at-moment", object{
				"event": "phase.teleop.start", "output": "stage/open", "seconds": 4, "switch": "stage/opened",
			}},
			{"back-to-start", object{"output": "stage/close", "switch": "stage/closed", "seconds": 4}},
		} {
			answer, err := r.technician.post("/setup/automation/templates/"+one.id, object{"answers": one.answers})
			if err != nil {
				return fmt.Errorf("%s: %w", one.id, err)
			}
			if problems := list(answer["problems"]); len(problems) > 0 {
				return fmt.Errorf("%s: %v", one.id, problems)
			}
		}
		return nil
	})
	r.check("a match played inside the FMS finds nothing wrong", func() error {
		result, err := r.technician.post("/setup/automation/dry_run", object{"pressAll": true})
		if err != nil {
			return err
		}
		if problems := list(result["problems"]); len(problems) > 0 {
			return fmt.Errorf("%v", problems)
		}
		for _, output := range list(result["outputs"]) {
			if at(output, "output") == "stage/open" && len(list(at(output, "spans"))) > 0 {
				return nil
			}
		}
		return errors.New("the stage did not move in it")
	})

	r.must("the driver stations look for the FMS", func() error {
		for i, station := range []string{"R1", "R2", "R3", "B1", "B2"} {
			robot, err := newRobot(rehearsalTeams[i])
			if err != nil {
				return err
			}
			r.robots[station] = robot
		}
		return nil
	})
	r.must("the operator loads the first match and bypasses the empty station", func() error {
		if err := r.load("Q1"); err != nil {
			return err
		}
		return r.bypassEmpty()
	})
	r.must("every robot is linked", r.allLinked)

	r.check("a match does not start with the field gate open", func() error {
		return within(3*time.Second, refuses(409, "gate is open", func() (object, error) {
			return r.operator.post("/api/v1/match/start", object{})
		}))
	})
	r.must("the gate is closed, and the match waits for the start button", func() error {
		if err := r.boards["gate"].press("gate", 1); err != nil {
			return err
		}
		if err := r.boards["gate"].press("gate2", 1); err != nil {
			return err
		}
		return within(2*time.Second, func() error {
			_, err := r.operator.post("/api/v1/match/start", object{})
			switch {
			case err == nil:
				return fatal{errors.New("it started without the button")}
			case strings.Contains(err.Error(), "gate is open") || !strings.Contains(err.Error(), "start button"):
				return err
			}
			return nil
		})
	})
	r.check("the button's lamp says that it is waited for", r.lights("start", "lamp", true, time.Second))
	r.check("a technician and a referee may not start a match", func() error {
		for _, who := range []*phone{r.technician, r.referee, r.team} {
			if err := refuses(403, "", func() (object, error) { return who.post("/api/v1/match/start", object{}) })(); err != nil {
				return fmt.Errorf("%s: %w", who.who, err)
			}
		}
		return nil
	})
	r.check("moving parts are locked after the FMS started", r.motionLocked)
	r.must("the technician lets them move", func() error { return r.allowMotion(r.technician) })
}

// listenLive has the viewer's phone follow everything, as the app does.
func (r *rehearsal) listenLive() {
	r.check("the app's live connection opens", func() error {
		_, _, err := r.viewer.listen("/api/v1/app/live", func(kind string, _ json.RawMessage) {
			r.mu.Lock()
			r.live[kind]++
			r.mu.Unlock()
		})
		return err
	})
}

func (r *rehearsal) allBoards(state string, timeout time.Duration) error {
	return within(timeout, func() error {
		for _, want := range fieldDevices {
			if is := r.boards[want.id].state(); is != state {
				return fmt.Errorf("%s is %s and not %s", want.id, is, state)
			}
		}
		return nil
	})
}

func (r *rehearsal) allLinked() error {
	return within(8*time.Second, func() error {
		match, err := r.match()
		if err != nil {
			return err
		}
		linked := 0
		for _, one := range list(match["robots"]) {
			if at(one, "connected") == true {
				linked++
			}
		}
		if linked != len(r.robots) {
			return fmt.Errorf("%d of %d robots are linked", linked, len(r.robots))
		}
		return nil
	})
}

func (r *rehearsal) bypassEmpty() error {
	return done(r.operator.post("/api/v1/match/bypass", object{"data": "B3"}))
}

func (r *rehearsal) wholeMatch() {
	r.begin("A whole match")
	everyone := []string{"R1", "R2", "R3", "B1", "B2"}
	r.startMatch()
	r.check("no robot moves during the countdown", r.drives(0))
	r.must("the match starts", r.reaches("in_match", "auto", 4*time.Second))
	r.check("the robots are enabled", r.drives(time.Second, everyone...))
	r.check("the horn sounds", r.lights("horn", "horn", true, time.Second))
	r.check("three pieces for red and one for blue in autonomous", func() error {
		return errors.Join(r.pass("goal-red", 3), r.pass("goal-blue", 1))
	})
	r.check("red's goal flashes", r.lights("goal-red", "light", true, time.Second))
	r.check("they count double", r.scores(6, 2))
	r.check("the horn stops by itself", r.lights("horn", "horn", false, 2*time.Second))
	r.check("the timer shows the time left", func() error {
		if text := fmt.Sprint(r.boards["timer"].sees("clock")["text"]); !strings.HasPrefix(text, "0:") {
			return fmt.Errorf("it shows %q", text)
		}
		return nil
	})
	r.check("an output cannot be tried by hand during the match", func() error {
		return refuses(400, "", func() (object, error) {
			return r.technician.post("/api/v1/devices/stack/channels/blue/show", nil)
		})()
	})
	r.check("a job cannot be changed during the match", func() error {
		return refuses(400, "", func() (object, error) {
			return r.technician.send("DELETE", "/api/v1/devices/goal-red/channels/count/job", nil)
		})()
	})
	r.check("the stage does not move in autonomous", r.still)
	r.must("teleop comes", r.reaches("in_match", "teleop", 9*time.Second))
	r.check("the stage rises by itself", r.stageMoves(time.Second))
	r.check("the stage stops at its end switch", func() error {
		return within(stageTravel+time.Second, func() error {
			if r.stage.moving() || r.stage.position() < stageTravel {
				return fmt.Errorf("it is at %v of %v, moving: %t", r.stage.position(), stageTravel, r.stage.moving())
			}
			return nil
		})
	})
	r.check("four pieces for red and two for blue in teleop", func() error {
		return errors.Join(r.pass("goal-red", 4), r.pass("goal-blue", 2))
	})
	r.check("the score is right", r.scores(10, 4))
	r.check("the lamp blinks in the last seconds", r.lights("stack", "amber", true, 10*time.Second))
	r.must("the match comes to its end", r.reaches("post_match", "", 14*time.Second))
	r.check("every robot is disabled", r.drives(time.Second))
	r.check("the horn sounds again", r.lights("horn", "horn", true, time.Second))
	r.check("the lamp of the last seconds goes off", r.lights("stack", "amber", false, 2*time.Second))
	r.check("every robot drove in both periods, and the bypassed one in none", func() error {
		for station, robot := range r.robots {
			if auto, teleop := robot.drove(); !auto || !teleop {
				return fmt.Errorf("%s: autonomous %t, teleop %t", station, auto, teleop)
			}
		}
		return nil
	})
	r.check("the referee says that the field is safe, and the green lamp is lit", func() error {
		if _, err := r.referee.post("/api/v1/field_control/signal", object{"signal": "field_reset"}); err != nil {
			return err
		}
		return r.lights("stack", "green", true, 2*time.Second)()
	})
	r.check("the stage cannot be put back while people may be inside", func() error {
		_, _ = r.technician.post("/api/v1/automations/back/run", nil)
		return stays(500*time.Millisecond, r.still)()
	})
	r.check("the operator posts the score", func() error {
		return done(r.operator.post("/api/v1/match/commit", object{}))
	})
	r.must("the next match is on the field", r.loads("Q2"))
	r.check("the result is stored as it was played", func() error {
		matches, err := r.viewer.get("/api/v1/matches")
		if err != nil {
			return err
		}
		for _, match := range list(matches["matches"]) {
			if at(match, "shortName") != "Q1" {
				continue
			}
			result, err := r.viewer.get(fmt.Sprintf("/api/v1/matches/%v", at(match, "id")))
			if err != nil {
				return err
			}
			red, blue := at(result, "computed", "alliances", "red", "score"), at(result, "computed", "alliances", "blue", "score")
			if red != 10.0 || blue != 4.0 {
				return fmt.Errorf("the stored score is %v to %v: %v", red, blue, result["computed"])
			}
			return nil
		}
		return errors.New("the match is not in the list")
	})
	r.putBack(r.operator)
}

// putBack closes the field again and has a person put the stage back to its start.
func (r *rehearsal) putBack(who *phone) {
	r.check("the "+who.who+" puts the stage back to its start", func() error {
		if r.stage.position() == 0 {
			return errors.New("the stage is at its start already, so this shows nothing")
		}
		if _, err := who.post("/api/v1/field_control/signal", object{"signal": "field_closed"}); err != nil {
			return err
		}
		// Pressed again until it goes: the automations hear of the end of a stop, and of a board that is back, a
		// moment after everything else.
		pressed := time.Time{}
		return within(stageTravel+4*time.Second, func() error {
			if r.stage.position() == 0 && !r.stage.moving() {
				return nil
			}
			var err error
			if !r.stage.moving() && time.Since(pressed) > 500*time.Millisecond {
				pressed = time.Now()
				_, err = who.post("/api/v1/automations/back/run", nil)
			}
			control, _ := r.viewer.get("/api/v1/automations")
			return fmt.Errorf("it is at %v (%v); %v", r.stage.position(), err, control["notices"])
		})
	})
}

func (r *rehearsal) dropOuts() {
	r.begin("Boards drop out in a match")
	r.check("the operator bypasses the empty station again", r.bypassEmpty)
	r.startMatch()
	r.must("the match starts", r.reaches("in_match", "auto", 4*time.Second))
	r.check("a counter that loses the network counts on, and the pieces are added when it is back", func() error {
		red := r.boards["goal-red"]
		if err := errors.Join(r.pass("goal-red", 1), r.scores(2, 0)(), red.fault("network", true), r.pass("goal-red", 2)); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
		if err := red.fault("network", false); err != nil {
			return err
		}
		return r.scores(6, 0)()
	})
	r.must("teleop comes", r.reaches("in_match", "teleop", 9*time.Second))
	r.check("the stage rises", r.stageMoves(time.Second))
	r.check("its board loses its power, and the stage stands still", r.stopsStage(100*time.Millisecond, func() error {
		return r.boards["stage"].fault("power", true)
	}))
	r.check("the crew is told", func() error {
		return within(5*time.Second, func() error {
			control, err := r.viewer.get("/api/v1/automations")
			if err == nil && len(list(control["notices"])) == 0 {
				err = errors.New("there is no notice about it")
			}
			return err
		})
	})
	r.check("the board comes back, and the stage does not start again by itself", func() error {
		if err := r.boards["stage"].fault("power", false); err != nil {
			return err
		}
		if err := within(5*time.Second, func() error {
			if state := r.boards["stage"].state(); state != "ready" {
				return fmt.Errorf("the board is %s", state)
			}
			return nil
		}); err != nil {
			return err
		}
		return stays(time.Second, r.still)()
	})
	r.check("the match went on for everybody", r.drives(0, "R1", "R2", "R3", "B1", "B2"))
	r.check("a stop box that loses the network stops its robot, and only that one", func() error {
		if err := r.boards["stop-b1"].fault("network", true); err != nil {
			return err
		}
		return r.drives(2*time.Second, "R1", "R2", "R3", "B2")()
	})
	r.check("a team may not stop another team's robot", refuses(403, "", func() (object, error) {
		return r.team.post("/api/v1/stop", object{"target": "R2"})
	}))
	r.check("a team stops its own robot from the app", func() error {
		if _, err := r.team.post("/api/v1/stop", object{"target": "R1"}); err != nil {
			return err
		}
		return r.drives(time.Second, "R2", "R3", "B2")()
	})
	r.must("the match comes to its end", r.reaches("post_match", "", 16*time.Second))
	r.check("the operator posts the score", func() error {
		return done(r.operator.post("/api/v1/match/commit", object{}))
	})
	r.must("the next match is on the field", r.loads("Q3"))
	r.check("it cannot start without the stop box", func() error {
		return errors.Join(r.bypassEmpty(), r.pressStart(), refuses(409, "stop-b1", func() (object, error) {
			return r.operator.post("/api/v1/match/start", object{})
		})())
	})
	r.check("the box is back, and the technician clears its fault", func() error {
		if err := r.boards["stop-b1"].fault("network", false); err != nil {
			return err
		}
		return within(20*time.Second, func() error {
			return done(r.technician.post("/api/v1/devices/stop-b1/clear-faults", nil))
		})
	})
	r.check("moving parts stay locked until somebody lets them move", r.motionLocked)
	r.check("the operator lets them move", func() error {
		return within(2*time.Second, func() error { return r.allowMotion(r.operator) })
	})
	r.putBack(r.technician)
}

// between is what happens between two matches: things break, are replaced and are tried out.
func (r *rehearsal) between() {
	r.begin("Between matches")
	r.check("a stage without power is not put back, and the reason is said", func() error {
		if err := r.boards["stage"].fault("power", true); err != nil {
			return err
		}
		if err := r.boards["stage"].fault("power", false); err != nil {
			return err
		}
		// The board is starting: the FMS has lost it, or has only just found it again.
		if err := within(10*time.Second, func() error {
			if state := r.boards["stage"].state(); state != "ready" {
				return fmt.Errorf("the board is %s", state)
			}
			return nil
		}); err != nil {
			return err
		}
		_, _ = r.technician.post("/api/v1/automations/back/run", nil)
		return within(time.Second, func() error {
			control, err := r.viewer.get("/api/v1/automations")
			if err != nil {
				return err
			}
			notices := list(control["notices"])
			if len(notices) == 0 {
				return errors.New("there is no notice")
			}
			last := fmt.Sprint(at(notices[len(notices)-1], "text"))
			if !strings.Contains(last, "did not start") {
				last = fmt.Sprint(at(notices[0], "text"))
			}
			if !strings.Contains(last, "connected") && !strings.Contains(last, "offline") {
				return fmt.Errorf("the reason given is not that the board has only just connected: %q", last)
			}
			return nil
		})
	})
	began := r.check("a rehearsal without robots starts once the start button was pressed", func() error {
		_, first := r.operator.post("/setup/automation/rehearsal", nil)
		if first == nil {
			return nil
		}
		if err := r.pressStart(); err != nil {
			return err
		}
		time.Sleep(100 * time.Millisecond)
		if _, err := r.operator.post("/setup/automation/rehearsal", nil); err != nil {
			return fmt.Errorf("first: %v; after the button was pressed: %w", first, err)
		}
		return nil
	})
	if began {
		r.check("no robot is enabled in it", func() error {
			if err := r.reaches("in_match", "auto", 4*time.Second)(); err != nil {
				return err
			}
			return stays(time.Second, r.drives(0))()
		})
		_, _ = r.operator.post("/api/v1/match/abort", object{})
	}
	r.check("a broken goal counter is replaced by a new board, which counts for the same goal", func() error {
		r.boards["goal-red"].Close()
		board, err := newBoard(wanted{"goal-red-2", "goal-counter", "red"}, r.fms.mqttPort)
		if err != nil {
			return err
		}
		r.boards["goal-red"] = board
		if err = r.goalState("pending"); err != nil {
			return err
		}
		// The board is pending a moment before the FMS has taken what it says it has.
		if err = within(2*time.Second, func() error {
			return done(r.technician.get("/api/v1/devices/goal-red/replacement/goal-red-2"))
		}); err != nil {
			return fmt.Errorf("the plan: %w", err)
		}
		if _, err = r.technician.post("/api/v1/devices/goal-red/replacement/goal-red-2", object{}); err != nil {
			return err
		}
		return r.goalState("ready")
	})
	r.check("the match on the field is the one that was there", func() error {
		_, _ = r.operator.post("/api/v1/match/discard", object{})
		if err := r.load("Q3"); err != nil {
			return err
		}
		return r.bypassEmpty()
	})
}

// openGate tries to start a match again and again with the field gate open, while the automations and with them the
// field checks are loaded anew. No moment may come in which the FMS does not know of the gate.
func (r *rehearsal) openGate() {
	r.begin("The gate is open")
	r.must("the gate is opened, and no match starts", func() error {
		return errors.Join(r.pressStart(), r.boards["gate"].press("gate", 0), within(2*time.Second, refuses(
			409, "gate is open", func() (object, error) { return r.operator.post("/api/v1/match/start", object{}) },
		)))
	})
	r.check("none starts while the automations are saved, ten times", r.neverStarts(func() error {
		data, err := r.technician.get("/setup/automation/data")
		if err != nil {
			return err
		}
		rules := list(at(data, "config", "automations"))
		if len(rules) == 0 {
			return errors.New("there is no automation to save")
		}
		for range 10 {
			if _, err = r.technician.post("/setup/automation/save", object{
				"previous": at(rules[0], "id"), "automation": rules[0],
			}); err != nil {
				return err
			}
			time.Sleep(100 * time.Millisecond)
		}
		return nil
	}))
	r.check("none starts while the game is changed, there and back three times", r.neverStarts(func() error {
		for range 3 {
			for _, game := range []string{otherGame, rehearsalGame} {
				if err := r.playGame(game); err != nil {
					return err
				}
				time.Sleep(300 * time.Millisecond)
			}
		}
		return nil
	}))
	r.check("none starts while the FMS dies and is started again, three times", r.neverStarts(func() error {
		for range 3 {
			r.fms.kill()
			if err := r.fms.start(); err != nil {
				return err
			}
			time.Sleep(500 * time.Millisecond)
		}
		return nil
	}))
	r.must("every board is back by itself", func() error { return r.allBoards("ready", 35*time.Second) })
	r.listenLive()
	r.must("the match is on the field again", func() error {
		return errors.Join(r.load("Q3"), r.bypassEmpty(), r.allLinked())
	})
	r.check("the gate is closed, and only the start button is waited for", func() error {
		if err := r.boards["gate"].press("gate", 1); err != nil {
			return err
		}
		return within(3*time.Second, func() error {
			_, err := r.operator.post("/api/v1/match/start", object{})
			if err == nil {
				return fatal{errors.New("it started without the button")}
			}
			if strings.Contains(err.Error(), "field check") || !strings.Contains(err.Error(), "start button") {
				return err
			}
			return nil
		})
	})
}

// neverStarts does something while several phones try to start the match all the time. It is right if every answer
// names a field check: one without it means that nothing but chance kept the match from starting.
func (r *rehearsal) neverStarts(do func() error) func() error {
	return func() error {
		var mu sync.Mutex
		var wrong error
		answers, gaps := 0, 0
		over := make(chan struct{})
		var phones sync.WaitGroup
		for range 4 {
			phones.Go(func() {
				for {
					select {
					case <-over:
						return
					case <-time.After(time.Millisecond):
					}
					_, err := r.operator.post("/api/v1/match/start", object{})
					var no *refused
					if err != nil && !errors.As(err, &no) {
						continue // The FMS is not running.
					}
					mu.Lock()
					answers++
					if err == nil || !strings.Contains(no.message, "field check: ") {
						gaps++
						if err == nil {
							wrong = errors.New("a match started")
						} else if wrong == nil {
							wrong = fmt.Errorf("the gate was not among the reasons: %w", err)
						}
					}
					mu.Unlock()
				}
			})
		}
		err := do()
		close(over)
		phones.Wait()
		if wrong != nil {
			// A match that started also gets in the way of what was being done.
			return errors.Join(fmt.Errorf("%d of %d tries: %w", gaps, answers, wrong), err)
		}
		if err == nil && answers < 100 {
			err = fmt.Errorf("only %d tries were answered, so this shows little", answers)
		}
		return err
	}
}

// playGame has the admin choose the game, as the settings page does.
func (r *rehearsal) playGame(id string) error {
	if err := r.admin.submit("/setup/settings", url.Values{"gameId": {id}, "startGateEnabled": {"on"}}); err != nil {
		return err
	}
	data, err := r.technician.get("/setup/automation/data")
	if err == nil && data["game"] != id { // Its name, which is its id here.
		err = fmt.Errorf("the game is %v and not %s", data["game"], id)
	}
	return err
}

func (r *rehearsal) goalState(state string) error {
	return within(5*time.Second, func() error {
		if is := r.boards["goal-red"].state(); is != state {
			return fmt.Errorf("the new board is %s and not %s", is, state)
		}
		return nil
	})
}

// byHand is a match in which the crew does by hand what usually goes by itself.
func (r *rehearsal) byHand() {
	r.begin("By hand in a match")
	r.check("the operator ends the match that runs", func() error {
		return done(r.operator.post("/api/v1/match/abort", object{}))
	})
	r.discard("Q3")
	r.clearFault("stop-r1")
	r.check("moving parts may move", func() error {
		return within(2*time.Second, func() error { return r.allowMotion(r.technician) })
	})
	r.putBack(r.technician)
	r.startMatch()
	r.must("the match starts", r.reaches("in_match", "auto", 4*time.Second))
	r.check("an A-stop button stops its robot in autonomous, and no other", func() error {
		if err := r.boards["stop-r1"].hit("astop", true); err != nil {
			return err
		}
		return r.drives(time.Second, "R2", "R3", "B1", "B2")()
	})
	r.check("the button is let go", func() error { return r.boards["stop-r1"].hit("astop", false) })
	r.check("its fault can be cleared", func() error { return r.clear("stop-r1") })
	r.check("the operator lets the stage move again", func() error {
		return within(2*time.Second, func() error { return r.allowMotion(r.operator) })
	})
	r.must("teleop comes", r.reaches("in_match", "teleop", 7*time.Second))
	r.check("the robot drives again", r.drives(time.Second, "R1", "R2", "R3", "B1", "B2"))
	r.check("the stage rises", r.stageMoves(time.Second))
	r.check("the referee pauses the automations, and the stage stands still", r.stopsStage(300*time.Millisecond, func() error {
		return done(r.referee.post("/api/v1/automations/pause", nil))
	}))
	r.check("the operator lets them go on, and the stage waits to be asked", func() error {
		if _, err := r.operator.post("/api/v1/automations/resume", nil); err != nil {
			return err
		}
		return stays(500*time.Millisecond, r.still)()
	})
	r.check("the technician holds the button, and the stage rises", func() error {
		return within(time.Second, func() error {
			if _, err := r.hold(1); err != nil {
				return err
			}
			time.Sleep(100 * time.Millisecond)
			return r.stageMoves(0)()
		})
	})
	r.check("the phone is gone, and the stage stands still", r.stopsStage(900*time.Millisecond, func() error { return nil }))
	r.check("every output is switched off", func() error {
		if _, err := r.referee.post("/api/v1/field_control/outputs", object{"off": true}); err != nil {
			return err
		}
		_, _ = r.hold(1)
		return errors.Join(r.lights("stop-r1", "lamp", false, time.Second)(), stays(300*time.Millisecond, r.still)())
	})
	r.check("pieces still count, for the replaced counter too", func() error {
		return errors.Join(r.pass("goal-red", 2), r.scores(2, 0)())
	})
	r.check("the outputs are given back, and only lamps come on", func() error {
		if _, err := r.technician.post("/api/v1/field_control/outputs", object{"off": false}); err != nil {
			return err
		}
		return errors.Join(r.lights("stop-r1", "lamp", true, time.Second)(), stays(300*time.Millisecond, r.still)())
	})
	r.check("the replaced goal flashes in its alliance's colour", func() error {
		return errors.Join(r.pass("goal-red", 1), r.lights("goal-red", "light", true, 500*time.Millisecond)())
	})
	r.check("a stop box whose program hangs stops its robot", func() error {
		if err := r.boards["stop-b1"].fault("hang", true); err != nil {
			return err
		}
		return r.drives(2*time.Second, "R1", "R2", "R3", "B2")()
	})
	r.check("the operator ends the match", func() error {
		return errors.Join(done(r.operator.post("/api/v1/match/abort", object{})), r.drives(time.Second)())
	})
	r.discard("Q3")
	r.check("the box is well again", func() error { return r.boards["stop-b1"].fault("hang", false) })
	r.clearFault("stop-b1")
}

func (r *rehearsal) hold(level float64) (object, error) {
	return r.technician.post("/api/v1/devices/stage/channels/open/move", object{"level": level})
}

func (r *rehearsal) stops() {
	r.begin("Stops")
	r.startMatch()
	r.check("the referee's app stops the countdown, and no robot moves", func() error {
		if _, err := r.referee.post("/api/v1/stop", object{"target": "match"}); err != nil {
			return err
		}
		if err := r.reaches("pre_match", "", time.Second)(); err != nil {
			return err
		}
		if err := stays(2*time.Second, r.drives(0))(); err != nil {
			return err
		}
		for station, robot := range r.robots {
			if auto, teleop := robot.drove(); auto || teleop {
				return fmt.Errorf("%s was enabled", station)
			}
		}
		return nil
	})

	r.toMovingStage("the field stop button")
	r.check("the field stop button stops the stage", r.stopsStage(300*time.Millisecond, func() error {
		return r.boards["field-stop"].hit("field_stop", true)
	}))
	r.check("and every robot, and ends the match", func() error {
		return errors.Join(r.drives(150*time.Millisecond)(), r.reaches("post_match", "", time.Second)())
	})
	r.check("the warning light is on while it is pressed", r.lights("stack", "red", true, time.Second))
	r.check("nobody can let the stage move while it is pressed", refuses(409, "field stop", func() (object, error) {
		return r.technician.post("/api/v1/device-motion/allow", nil)
	}))
	r.check("the button is let go, and the warning light goes off", func() error {
		return errors.Join(
			r.boards["field-stop"].hit("field_stop", false), r.lights("stack", "red", false, 2*time.Second)(),
		)
	})
	r.discard("Q3")
	r.check("the next match waits until somebody has looked at the button that was pressed", func() error {
		return errors.Join(r.pressStart(), refuses(409, "field-stop", func() (object, error) {
			return r.operator.post("/api/v1/match/start", object{})
		})())
	})
	r.clearFault("field-stop")

	r.toMovingStage("the app")
	r.check("the technician's app stops the stage", r.stopsStage(300*time.Millisecond, func() error {
		return done(r.technician.post("/api/v1/stop", object{"target": "match"}))
	}))
	r.check("and every robot, and ends the match", func() error {
		return errors.Join(r.drives(150*time.Millisecond)(), r.reaches("post_match", "", time.Second)())
	})
	r.check("the stage stays where it is", stays(time.Second, r.still))
	r.discard("Q3")

	r.toMovingStage("a team's button")
	r.check("a team's E-stop button stops the stage too", r.stopsStage(300*time.Millisecond, func() error {
		return r.boards["stop-r1"].hit("estop", true)
	}))
	r.check("and its own robot, and no other", r.drives(150*time.Millisecond, "R2", "R3", "B1", "B2"))
	r.check("the button is let go, and the robot stays stopped for the match", func() error {
		return errors.Join(
			r.boards["stop-r1"].hit("estop", false), stays(500*time.Millisecond, r.drives(0, "R2", "R3", "B1", "B2"))(),
		)
	})
}

func (r *rehearsal) clearFault(device string) {
	r.check("the technician clears the fault of "+device, func() error { return r.clear(device) })
}

func (r *rehearsal) clear(device string) error {
	return within(2*time.Second, func() error {
		return done(r.technician.post("/api/v1/devices/"+device+"/clear-faults", nil))
	})
}

// toMovingStage plays a match up to the moment the stage moves.
func (r *rehearsal) toMovingStage(what string) {
	r.part = "Stops: " + what
	r.check("moving parts may move", func() error {
		return within(2*time.Second, func() error { return r.allowMotion(r.technician) })
	})
	if r.stage.position() > 0 {
		r.putBack(r.technician)
	}
	r.startMatch()
	r.must("teleop comes", r.reaches("in_match", "teleop", 12*time.Second))
	r.must("the stage rises", r.stageMoves(time.Second))
	time.Sleep(200 * time.Millisecond)
}

// discard throws the stopped match away; the same match is then played again.
func (r *rehearsal) discard(name string) {
	r.must("the operator throws the match away and gets it again", func() error {
		if _, err := r.operator.post("/api/v1/match/discard", object{}); err != nil {
			return err
		}
		return errors.Join(r.loads(name)(), r.bypassEmpty())
	})
}

func (r *rehearsal) powerCut() {
	r.begin("The FMS dies in a match and is started again")
	r.toMovingStage("a power cut of the FMS")
	r.part = "The FMS dies in a match and is started again"
	r.check("the stage stops when the FMS dies", r.stopsStage(time.Second, func() error {
		r.fms.kill()
		return nil
	}))
	r.check("lamps and lights go off", func() error {
		return errors.Join(
			r.lights("stop-r1", "lamp", false, 3*time.Second)(), r.lights("stack", "amber", false, 3*time.Second)(),
		)
	})
	r.must("the FMS starts again", r.fms.start)
	r.check("the crew is still signed in", func() error {
		for _, who := range []*phone{r.admin, r.technician, r.operator, r.referee, r.team, r.viewer} {
			if _, err := who.get("/api/v1/auth"); err != nil {
				return fmt.Errorf("%s: %w", who.who, err)
			}
			if _, err := who.get("/api/v1/match"); err != nil {
				return fmt.Errorf("%s: %w", who.who, err)
			}
		}
		return nil
	})
	r.must("every board is back by itself", func() error { return r.allBoards("ready", 35*time.Second) })
	r.check("the stage did not move", stays(time.Second, r.still))
	r.check("moving parts are locked", r.motionLocked)
	r.listenLive()
	r.must("the match that was cut off is on the field again", func() error {
		return errors.Join(r.load("Q3"), r.bypassEmpty(), r.allLinked())
	})
	r.toMovingStage("after the power cut")
	r.part = "The FMS dies in a match and is started again"
	r.check("pieces count from zero", func() error {
		return errors.Join(r.pass("goal-red", 1), r.scores(1, 0)())
	})
	r.must("the match comes to its end", r.reaches("post_match", "", 16*time.Second))
}

// practiceEvening goes from one match to the next with the commands that are there to save presses.
func (r *rehearsal) practiceEvening() {
	r.begin("One practice match after another")
	r.check("the operator posts the score", func() error {
		return done(r.operator.post("/api/v1/match/commit", object{}))
	})
	teams := object{}
	for i, station := range []string{"Red1", "Red2", "Red3", "Blue1", "Blue2"} {
		teams[station] = rehearsalTeams[i]
	}
	r.must("five teams are put into a test match", func() error {
		if _, err := r.operator.post("/api/v1/match/load", object{"data": object{"matchId": 0}}); err != nil {
			return err
		}
		return done(r.operator.post("/api/v1/match/teams", object{"data": teams}))
	})
	r.must("the empty station is bypassed", func() error {
		return errors.Join(done(r.operator.post("/api/v1/match/bypass_empty", object{})), r.allLinked())
	})
	r.practiceMatch()
	r.must("one command posts the score and puts the same teams on the field", func() error {
		return errors.Join(done(r.operator.post("/api/v1/match/commit_again", object{})),
			r.reaches("pre_match", "", 5*time.Second)(), r.allLinked())
	})
	r.check("nothing starts by itself", stays(2*time.Second, r.reaches("pre_match", "", 0)))
	r.practiceMatch()

	r.check("the queue is told to load matches of two teams by itself", func() error {
		return r.operator.submit("/practice/queue/options", url.Values{"auto": {"true"}, "teams": {"2"}})
	})
	r.check("the operator posts the score, and the field is empty", func() error {
		return errors.Join(done(r.operator.post("/api/v1/match/commit", object{})),
			r.reaches("pre_match", "", 5*time.Second)())
	})
	r.check("the second team that joins from a phone brings the match, which does not start", func() error {
		nobody := &phone{fms: r.fms, who: "nobody"}
		for i, team := range rehearsalTeams[:2] {
			if err := nobody.submit("/queue/join", url.Values{"team": {fmt.Sprint(team)}}); err != nil {
				return err
			}
			match, err := r.match()
			if err != nil {
				return err
			}
			if loaded := at(match, "match", "shortName") == "P1"; loaded != (i == 1) {
				return fmt.Errorf("after %d teams %v is on the field", i+1, at(match, "match", "shortName"))
			}
		}
		return stays(2*time.Second, r.loads("P1"))()
	})
	r.check("the same teams come back when asked for", func() error {
		if _, err := r.operator.post("/api/v1/match/load", object{"data": object{"matchId": 0}}); err != nil {
			return err
		}
		return errors.Join(done(r.operator.post("/api/v1/match/same_teams", object{})), r.allLinked())
	})
}

// practiceMatch starts the match on the field, and the operator ends it in autonomous.
func (r *rehearsal) practiceMatch() {
	r.check("moving parts may move", func() error {
		return within(2*time.Second, func() error { return r.allowMotion(r.technician) })
	})
	if r.stage.position() > 0 {
		r.putBack(r.technician)
	}
	r.startMatch()
	r.must("the match starts", r.reaches("in_match", "auto", 4*time.Second))
	r.check("the robots are enabled", r.drives(time.Second, "R1", "R2", "R3", "B1", "B2"))
	r.must("the operator ends the match", func() error {
		return errors.Join(done(r.operator.post("/api/v1/match/abort", object{})),
			r.reaches("post_match", "", 3*time.Second)())
	})
}

func (r *rehearsal) afterwards() {
	r.begin("Afterwards")
	r.check("the activity log names who stopped the match", func() error {
		log, err := r.admin.get("/api/v1/audit?limit=500")
		if err != nil {
			return err
		}
		for _, entry := range list(log["entries"]) {
			if at(entry, "action") == "stop.estop" && at(entry, "detail") == "match" && at(entry, "who") == "technician" {
				return nil
			}
		}
		return errors.New("the technician's stop is not in it")
	})
	r.check("the phone that followed got every kind of message", func() error {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, kind := range []string{"arenaStatus", "matchTime", "matchLoad", "realtimeScore", "scorePosted", "deviceFaults"} {
			if r.live[kind] == 0 {
				return fmt.Errorf("it got no %s: %v", kind, r.live)
			}
		}
		return nil
	})
	r.check("a phone that is signed out loses its live connection", func() error {
		closed, end, err := r.referee.listen("/api/v1/app/live", func(string, json.RawMessage) {})
		if err != nil {
			return err
		}
		defer end()
		if _, err = r.referee.post("/api/v1/auth/logout", nil); err != nil {
			return err
		}
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			return errors.New("it still gets everything after 5 seconds")
		}
		return refuses(401, "", func() (object, error) { return r.referee.post("/api/v1/stop", object{"target": "match"}) })()
	})
	r.check("both directions of the stage's motor were never on together", func() error {
		if r.stage.everBoth() {
			return errors.New("they were")
		}
		return nil
	})
	r.check("the FMS wrote of no crash", func() error {
		for _, line := range strings.Split(r.fms.output.String(), "\n") {
			for _, bad := range []string{"panic", "DATA RACE", "fatal error"} {
				if strings.Contains(line, bad) {
					return errors.New(line)
				}
			}
		}
		return nil
	})
}
