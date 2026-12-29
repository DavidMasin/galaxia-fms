// The arena's side of the Programming page: what the field's devices do for the people who write robot code.

package field

import (
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/model"
	"time"
)

// newBench builds the bench. LoadSettings gives it the database, and Run starts it.
func (arena *Arena) newBench() {
	arena.Bench = bench.New(bench.Options{
		Devices: arena.Devices, Database: arena.Database, Bus: arena.Bus,
		Robot: benchRobot{arena}, Program: arena.robotProgram, Mark: arena.markForRobot,
	})
}

// robotProgram is what the robot says of its program, for the results of the Programming page.
func (arena *Arena) robotProgram() bench.Program {
	if arena.Robot == nil {
		return bench.Program{}
	}
	status := arena.Robot.Status()
	program := bench.Program{Connected: status.Connected}
	if code := status.Code; code != nil {
		program.Code = model.BenchCode{
			Version: code.Version, Branch: code.Branch, Changed: code.Changed, Built: code.Built,
		}
	}
	if status.Recording != nil {
		program.Recording = status.Recording.Id
	}
	return program
}

// markForRobot puts something that the field saw into the robot's recording. A Galaxia whose recordings have no such
// marks still has the sensors' values in them.
func (arena *Arena) markForRobot(text, source string, at time.Time, exact time.Duration) {
	if recorder, ok := any(arena.Robot).(interface {
		MarkField(text, source string, at time.Time, exact time.Duration)
	}); ok && arena.Robot != nil {
		recorder.MarkField(text, source, at, exact)
	}
}

// fieldForRobot puts a value of the field into the robot's recording, at the moment it came to be.
func (arena *Arena) fieldForRobot(name string, value any, at time.Time) {
	if recorder, ok := any(arena.Robot).(interface {
		FieldAt(name string, value any, at time.Time)
	}); ok {
		recorder.FieldAt(name, value, at)
		return
	}
	arena.Robot.Field(name, value)
}

// updateBench tells the bench about the field. It runs on every pass of the arena loop.
func (arena *Arena) updateBench() {
	official := arena.CurrentMatch != nil &&
		(arena.CurrentMatch.Type == model.Qualification || arena.CurrentMatch.Type == model.Playoff)
	arena.Bench.SetField(arena.motionStopReason(), official)
}

// teamNumbers are the teams on the team list. It is called without the arena's lock.
func (arena *Arena) teamNumbers() []int {
	database := arena.sharedDatabase.Load()
	if database == nil {
		return nil
	}
	teams, err := database.GetAllTeams()
	if err != nil {
		return nil
	}
	numbers := make([]int, len(teams))
	for i, team := range teams {
		numbers[i] = team.Id
	}
	return numbers
}

// benchRobot is the robot that the Robot page works on (package robotdata), so both pages mean the same one.
type benchRobot struct{ arena *Arena }

func (robot benchRobot) Team() int {
	if robot.arena.Robot == nil {
		return 0
	}
	return robot.arena.Robot.Team()
}

func (robot benchRobot) Address() string {
	if robot.arena.Robot == nil {
		return ""
	}
	return robot.arena.Robot.Address()
}
