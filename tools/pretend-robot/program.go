// What a robot program with DogLog says, and by which names: over NetworkTables, and into its own file.

package main

import (
	"encoding/binary"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"reflect"
	"time"
)

const (
	controlSchema = "uint64 opModeHash:56;enum{unknown=0,autonomous=1,teleoperated=2,utility=3} uint64 robotMode:2;" +
		"bool enabled:1;bool eStop:1;bool fmsAttached:1;bool dsAttached:1;"
	fromNt = "NT"
)

// program publishes and logs. The rules differ from one year to the next:
//
//   - 2027: DogLog's values are on NetworkTables under /Telemetry/, whether an FMS is attached or not, and the file has all of
//     NetworkTables with "NT:" before the name.
//   - 2026: they are under /Robot/, on NetworkTables only while no FMS is attached (what was said last stays there), and in
//     the file under the same name. Nothing else of NetworkTables is in the file.
type program struct {
	server *nt4.Server
	log    *robotLog
	year   int
	fms    bool
	last   map[string]any
}

// dog is DogLog.log(key, value, unit).
func (program *program) dog(key, kind, unit string, value any) (atUs int64) {
	if program.year >= 2027 {
		return program.publish("/Telemetry/"+key, kind, unit, value, map[string]any{"mutable": false, "source": "DogLog"})
	}
	name := "/Robot/" + key
	if program.same(name, value) {
		return program.server.TimeUs()
	}
	atUs = program.server.TimeUs()
	if !program.fms {
		atUs = program.server.Set(name, kind, unit, value)
	}
	metadata := map[string]any{"source": "DogLog"}
	if unit != "" {
		metadata["unit"] = unit
	}
	program.log.add(name, kind, asJson(metadata), atUs, value)
	return atUs
}

// network is a value that WPILib or another library publishes on NetworkTables.
func (program *program) network(name, kind, unit string, value any) (atUs int64) {
	return program.publish(name, kind, unit, value, map[string]any{})
}

// publish says a value if it is another one than before. WPILib does not repeat one either.
func (program *program) publish(name, kind, unit string, value any, properties map[string]any) (atUs int64) {
	if program.same(name, value) {
		return program.server.TimeUs()
	}
	atUs = program.server.Set(name, kind, unit, value)
	if program.year >= 2027 {
		if unit != "" {
			properties["unit"] = unit
		}
		if kind == "structschema" {
			properties["retained"] = true
		}
		program.log.add("NT:"+name, kind, asJson(map[string]any{"properties": properties, "source": fromNt}), atUs, value)
	}
	return atUs
}

func (program *program) same(name string, value any) bool {
	before, known := program.last[name]
	if known && reflect.DeepEqual(before, value) {
		return true
	}
	program.last[name] = value
	return false
}

// control says whether the robot is enabled and as what, the way WPILib does. withCaptureDs(true) puts it into the file
// once more.
func (program *program) control(mode string, enabled bool) (atUs int64) {
	if program.year < 2027 {
		word := int64(32)
		if enabled {
			word |= 1
		}
		if mode == "auto" {
			word |= 2
		}
		if program.fms {
			word |= 16
		}
		atUs = program.network("/FMSInfo/FMSControlWord", "int", "", word)
		program.log.add("DS:enabled", "boolean", "", atUs, enabled)
		program.log.add("DS:autonomous", "boolean", "", atUs, mode == "auto")
		return atUs
	}
	word := uint64(1) << 61
	if enabled {
		word |= 1 << 58
	}
	if program.fms {
		word |= 1 << 60
	}
	if mode == "auto" {
		word |= 1 << 56
	} else {
		word |= 2 << 56
	}
	bytes := binary.LittleEndian.AppendUint64(nil, word)
	atUs = program.network("/DriverStation/ControlWord", "struct:ControlWord", "", bytes)
	program.log.add("DS:controlWord", "struct:ControlWord", "", atUs, bytes)
	return atUs
}

// opMode says which of the driver station's op modes is chosen, as WPILib does since 2027. The control word's hash of it stays
// 0 here. A program without op modes says an empty name.
func (program *program) opMode(name string) {
	if program.year < 2027 {
		return
	}
	atUs := program.network("/DriverStation/OpMode", "string", "", name)
	program.log.add("DS:opMode", "string", "", atUs, name)
}

// chooser is the list of autonomous programs on the dashboard: SendableChooser until 2026, Selectable since.
func (program *program) chooser(name string, choices []any, chosen string) {
	path, kind := "/Tunables/"+name+"/", "Selectable"
	if program.year < 2027 {
		path, kind = "/SmartDashboard/"+name+"/", "String Chooser"
		program.network(path+"active", "string", "", chosen)
	}
	program.network(path+".type", "string", "", kind)
	program.network(path+"options", "string[]", "", choices)
	program.network(path+"default", "string", "", choices[0])
	program.network(path+"selected", "string", "", chosen)
}

// begin is what is said once, long before the robot is enabled. match is as in the file's name, or empty.
func (program *program) begin(event string, matchType, matchNumber int64) {
	robot, log := program.server, program.log
	if program.year >= 2027 {
		// The program publishes these a moment before the file begins, so the file tells of them later than their time is.
		started := robot.Set("/Robot/ProgramStartTime", "int", "", robot.TimeUs()*1000)
		version := robot.Set("/Robot/WPILibVersion", "string", "", "2027.1-1.0-beta")
		time.Sleep(30 * time.Millisecond)
		const plain = `{"properties":{},"source":"NT"}`
		now := robot.TimeUs()
		log.start("NT:/Robot/ProgramStartTime", "int", plain, now)
		log.add("NT:/Robot/ProgramStartTime", "int", plain, started, started*1000)
		log.start("NT:/Robot/WPILibVersion", "string", plain, now)
		log.add("NT:/Robot/WPILibVersion", "string", plain, version, "2027.1-1.0-beta")
		program.network("/DriverStation/EventName", "string", "", event)
		program.network("/DriverStation/MatchNumber", "int", "", matchNumber)
		program.network("/DriverStation/MatchType", "int", "", matchType)
		program.network("/.schema/struct:ControlWord", "structschema", "", []byte(controlSchema))
		log.add("/.schema/struct:ControlWord", "structschema", "", robot.TimeUs(), []byte(controlSchema))
		program.dog("DogLog/Options", "string", "", "DogLogOptions[captureDs=true, logExtras=true, captureConsole=true]")
		program.dog("Metadata/SerialNumber", "string", "", "pretend")
	}
	log.start("messages", "string", "", robot.TimeUs())
	log.start("systemTime", "int", `{"source":"DataLogManager","format":"time_t_us"}`, robot.TimeUs())
}

func asJson(value any) string {
	text, _ := json.Marshal(value)
	return string(text)
}
