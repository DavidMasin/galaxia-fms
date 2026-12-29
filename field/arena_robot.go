// The arena's side of the robot page: which robot is read, and when robots are left alone. Package robotdata does the
// rest. Nothing of the arena goes by what it says.

package field

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"log"
	"path/filepath"
	"time"
)

// robotFolder is where the recordings of the robot go, beside the database file.
const robotFolder = "robot"

func (arena *Arena) newRobot() {
	arena.Robot = robotdata.New(filepath.Join(filepath.Dir(arena.Database.Path), robotFolder), arena.Bus)
	arena.RobotNotifier = websocket.NewNotifier("robot", func() any { return arena.robotMessage() })
	arena.Robot.OnChange = arena.RobotNotifier.Notify
}

// robotMessage is the robot at a glance, without what only the page itself shows. It needs no lock of the arena.
func (arena *Arena) robotMessage() robotdata.Status {
	status := arena.Robot.Status()
	status.Console, status.Limits, status.Pins = nil, nil, nil
	return status
}

// letRobotRest leaves the robots alone while a match of the schedule is on: a team's bandwidth is its own then, and what
// its robot does is no business of the field. Test and practice matches are not such.
func (arena *Arena) letRobotRest() {
	scheduled := arena.CurrentMatch.Type == model.Qualification || arena.CurrentMatch.Type == model.Playoff
	arena.Robot.SetScheduled(scheduled)
	arena.Robot.SetResting(scheduled && (arena.MatchState == Countdown || arena.MatchState == InMatch))
}

// findRobotTeam finds the team whose robot is read until somebody chooses: the only one on the list, or else the one
// that the field app has for normal mode. A field app that does not answer leaves it as it was, as it may only be
// starting again.
func (arena *Arena) findRobotTeam(database *model.Database) {
	teams, err := database.GetAllTeams()
	if err != nil {
		log.Printf("The teams could not be read for the robot page: %v", err)
		return
	}
	if len(teams) == 1 {
		arena.Robot.SetDefaultTeam(teams[0].Id, robotdata.FromTeamList)
		return
	}
	if arena.AskFieldAppTeam != nil && arena.Robot.Settings().Team == 0 {
		if team, err := arena.AskFieldAppTeam(); err == nil && team > 0 {
			arena.Robot.SetDefaultTeam(team, robotdata.FromFieldApp)
			return
		}
	}
	if arena.Robot.Status().TeamFrom == robotdata.FromTeamList {
		arena.Robot.SetDefaultTeam(0, "") // It is not the only one on the list any more.
	}
}

// noteFieldForRobot puts what the field's devices see and do on the time line of the robot's recording, and tells it
// which practice run it belongs to.
func (arena *Arena) noteFieldForRobot() {
	events := arena.Bus.Subscribe([]string{"device.input", "device.output", "bench.run", "bench.result", "practice"}, 256)
	numbers := map[string]bool{} // Outputs that are switched by a number; the others by words.
	for event := range events.C {
		data, _ := event.Data.(map[string]any)
		switch event.Type {
		case "practice.started":
			driver, _ := data["driver"].(string)
			arena.Robot.SetPracticeRun(fmt.Sprint(data["run"]), driver)
			continue
		case "practice.ended":
			arena.Robot.SetPracticeRun("", "")
			continue
		case "bench.run": // A stopwatch between two of the field's sensors.
			if name, _ := data["name"].(string); name != "" {
				arena.fieldForRobot("stopwatch/"+name, data["seconds"], momentIn(data, event.Time))
			}
			continue
		case "bench.result": // Any measurement.
			if name, _ := data["name"].(string); name != "" && data["missed"] != true {
				arena.fieldForRobot("measurement/"+name, data["value"], momentIn(data, event.Time))
			}
			continue
		}
		id, _ := data["id"].(string)
		channel, _ := data["channel"].(string)
		if id == "" || channel == "" {
			continue
		}
		name, value := id+"/"+channel, data["value"]
		if event.Type == "device.output" {
			switch command, _ := data["command"].(*device.Command); {
			case command != nil && command.V != nil:
				numbers[name], value = true, *command.V
			case command != nil:
				words, err := json.Marshal(command)
				if err != nil {
					continue
				}
				value = string(words)
			case numbers[name]:
				value = 0.0
			default:
				value = "off"
			}
		}
		at := event.Time
		if event.Type == "device.input" {
			at, _ = bench.MomentOf(event)
		}
		arena.fieldForRobot(name, value, at)
	}
}

// momentIn is when a measurement ended.
func momentIn(data map[string]any, otherwise time.Time) time.Time {
	if at, ok := data["at"].(time.Time); ok {
		return at
	}
	return otherwise
}
