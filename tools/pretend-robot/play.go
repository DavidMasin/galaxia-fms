// One round of the pretend robot after the other: at rest, autonomous, driving.

package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"log"
	"math"
	"math/rand/v2"
	"strconv"
	"time"
)

// robot is the program with what it moves.
type robot struct {
	*program
	options options
	started time.Time
	named   bool // The file has the name of the time, and
	matched bool // that of the match.
	sysTime time.Time
	lit     bool

	arm, armSpeed, temp, x, y, heading, charge float64
}

func newProgram(options options) (*robot, error) {
	options.fms = options.fms || options.match != ""
	clock := options.up
	if options.year < 2027 {
		clock = 0 // It began anew with each start of the program.
	}
	robot := &robot{program: &program{server: nt4.NewServerAt(clock), year: options.year, fms: options.fms,
		last: map[string]any{}}, options: options, temp: 34, x: 2, y: 4, charge: 12.9}
	if options.logs != "" {
		var err error
		if robot.log, err = newRobotLog(options.logs, options.year); err != nil {
			return nil, err
		}
	}
	robot.started, robot.sysTime = time.Now(), time.Now()
	event, matchType, number := "", 0, 0
	if parts := matchName.FindStringSubmatch(options.match); parts != nil {
		event = parts[1]
		matchType = map[string]int{"P": 1, "Q": 2, "E": 3}[parts[2]]
		number, _ = strconv.Atoi(parts[3])
	}
	robot.begin(event, int64(matchType), int64(number))
	robot.introduce()
	return robot, nil
}

// introduce says what stays as it is.
func (robot *robot) introduce() {
	robot.network("/.schema/struct:Rotation2d", "structschema", "", []byte("double value"))
	robot.network("/.schema/struct:Translation2d", "structschema", "", []byte("double x;double y"))
	robot.network("/.schema/struct:Pose2d", "structschema", "", []byte("Translation2d translation;Rotation2d rotation"))
	// What code with the field's library (sdk/robot) says of itself.
	robot.network("/Galaxia/Uses/goal/beam", "string", "", "switch")
	robot.network("/Galaxia/Uses/goal/strip", "string", "", "lamp")
	robot.network("/Galaxia/Code/ProjectName", "string", "", "pretend-robot")
	robot.network("/Galaxia/Code/GitBranch", "string", "", "arm-tuning")
	robot.network("/Galaxia/Code/BuildDate", "string", "", time.Now().Format(time.RFC3339))
	robot.network("/Galaxia/Code/BuiltOn", "string", "", "pretend-laptop")
	for i := range 40 {
		robot.dog(fmt.Sprintf("Config/Constant%02d", i), "double", "", float64(i)/10)
	}
	if robot.year >= 2027 {
		return
	}
	// AdvantageKit and older programs say these. With DogLog of 2027 they are in the file only.
	robot.dog("Metadata/ProjectName", "string", "", "pretend-robot")
	robot.dog("Metadata/GitBranch", "string", "", "arm-tuning")
	robot.dog("Metadata/BuildDate", "string", "", time.Now().Format("2006-01-02 15:04"))
	robot.dog("DriverStation/Joystick0/Name", "string", "", "Pretend gamepad")
	robot.dog("SystemStats/CANBus/OffCount", "int", "", int64(0))
	robot.dog("SystemStats/Storage/Utilization", "double", "%", 41.0)
	robot.dog("SystemStats/CPUTempCelsius", "double", "C", 52.0)
}

// autos are the autonomous programs it has. Each round runs the next one.
var autos = []any{"Two pieces left", "Three pieces right"}

// print is what the program prints. From 2027 on nobody hears it over the network.
func (robot *robot) print(text string) {
	text = time.Now().Format("15:04:05 ") + text + "\n"
	if robot.year < 2027 {
		robot.dog("Console", "string", "", text)
		return
	}
	robot.log.add("console", "string", "", robot.server.TimeUs(), text)
}

// play is one round.
func (robot *robot) play(round int) error {
	gain := 0.6 + 0.25*float64(round%4)
	version := fmt.Sprintf("%07x5d0c", 0xa41b20+round/2*4099)
	dirty := []string{"All changes committed", "Uncommitted changes"}[round%2]
	robot.network("/Galaxia/Code/GitSHA", "string", "", version)
	robot.network("/Galaxia/Code/GitDirty", "string", "", dirty)
	if robot.year < 2027 {
		robot.dog("Metadata/GitSHA", "string", "", version)
		robot.dog("Metadata/GitDirty", "string", "", dirty)
		robot.network("/Tuning/Arm/kP", "double", "", gain)
	} else {
		robot.network("/Tunables/Arm/kP", "double", "", gain) // DogLog.tunable("Arm/kP", ...)
	}
	robot.print(fmt.Sprintf("Robot is disabled. Arm kP is %.2f", gain))

	chosen := autos[round%len(autos)].(string)
	robot.chooser("Auto Mode", autos, chosen)

	rest, auto := robot.options.rest, robot.options.auto
	total, mode, start := rest+auto+robot.options.teleop, "", time.Now()
	for ticker := time.NewTicker(pass); ; <-ticker.C {
		elapsed := time.Since(start)
		if elapsed > total {
			ticker.Stop()
			return nil
		}
		now := "disabled"
		if elapsed > rest+auto {
			now = "teleop"
		} else if elapsed > rest {
			now = "auto"
		}
		if now != mode {
			mode = now
			which := mode
			if mode == "disabled" {
				which = "auto" // The Driver Station has it chosen already.
			}
			if which == "auto" {
				robot.opMode(chosen)
			} else {
				robot.opMode("Driving")
			}
			robot.control(which, mode != "disabled")
			if mode == "auto" {
				robot.dog("Auto", "string", "", chosen)
			}
			robot.print("Mode: " + mode)
		}
		robot.light(elapsed - rest)
		robot.move(gain, elapsed.Seconds(), mode)
		if err := robot.keepFile(); err != nil {
			return err
		}
	}
}

// light flashes when the robot is enabled and every now and then after it. enabled is for how long it has been, and
// below 0 while it is not.
func (robot *robot) light(enabled time.Duration) {
	if every := robot.options.flash; enabled >= 0 && every > 0 {
		enabled %= max(every, 2*flashLasts)
	}
	on := enabled >= 0 && enabled < flashLasts
	robotUs := robot.dog("Moment/Light", "boolean", "", on)
	if on != robot.lit {
		robot.lit = on
		onFlash(time.Now(), robotUs, on)
	}
}

func (robot *robot) move(gain, seconds float64, mode string) {
	goal, drive := 0.0, 0.0
	if mode != "disabled" {
		goal = []float64{20, 95, 60}[int(seconds/3)%3]
		drive = 1.6 + math.Sin(seconds*0.9)
	}
	volts := math.Max(-12, math.Min(12, gain*(goal-robot.arm)-0.035*robot.armSpeed))
	robot.armSpeed += (volts*220 - robot.armSpeed*6) * pass.Seconds()
	robot.arm += robot.armSpeed * pass.Seconds()
	current := math.Abs(volts)*3.2 + drive*22 + rand.Float64()*4
	robot.temp += (current*0.012 - (robot.temp-30)*0.018) * pass.Seconds() * 6
	robot.charge -= current * 0.0000009
	battery := robot.charge - current*0.028 + rand.Float64()*0.04
	robot.heading += drive * 0.4 * pass.Seconds()
	robot.x += math.Cos(robot.heading) * drive * pass.Seconds()
	robot.y += math.Sin(robot.heading) * drive * pass.Seconds()

	// It shoots every four seconds while it drives, in a way that every reader sees.
	robot.network("/Galaxia/Mark/shot", "boolean", "", mode == "teleop" && math.Mod(seconds, 4) < 0.3)
	robot.dog("Arm/Angle", "double", "deg", robot.arm)
	robot.dog("Arm/Goal", "double", "deg", goal)
	robot.dog("Arm/Volts", "double", "V", volts)
	robot.dog("Arm/MotorTemp", "double", "C", robot.temp)
	robot.dog("Arm/AtGoal", "boolean", "", math.Abs(goal-robot.arm) < 2)
	robot.dog("Drive/Speed", "double", "m/s", drive)
	robot.dog("Drive/Pose", "struct:Pose2d", "", pose(robot.x, robot.y, robot.heading))
	robot.dog("Drive/ModuleCurrents", "double[]", "A", []float64{current / 4, current / 5, current / 6, current / 4.5})
	robot.dog("SystemStats/BatteryVoltage", "double", "volts", battery)
	robot.dog("SystemStats/BrownedOut", "boolean", "", battery < 6.75)
	robot.dog("LoopMs", "double", "ms", 6+rand.Float64()*5)
	alerts := []any{}
	if robot.temp > 48 {
		alerts = append(alerts, "The arm motor is getting hot")
	}
	if robot.year >= 2027 {
		robot.dog("Alerts/warnings", "string[]", "", alerts)
		robot.dog("Alerts/errors", "string[]", "", []any{})
		return
	}
	robot.dog("SystemStats/CANBus/Utilization", "double", "", 0.4+rand.Float64()*0.05)
	robot.dog("SystemStats/EpochTimeMicros", "int", "us", time.Now().UnixMicro())
	robot.network("/SmartDashboard/Alerts/warnings", "string[]", "", alerts)
	robot.network("/SmartDashboard/Alerts/errors", "string[]", "", []any{})
}

// keepFile gives the robot's own file its names, the time of day, and what was said since the last time.
func (robot *robot) keepFile() error {
	if robot.log == nil {
		return nil
	}
	now, on := time.Now(), time.Since(robot.started)
	before := robot.log.name
	if !robot.named && on > namedAfter {
		robot.named = true
		if err := robot.log.rename(robot.log.lastingName(now, "")); err != nil {
			return err
		}
	}
	if !robot.matched && robot.options.match != "" && on > matchNameAfter {
		robot.matched = true
		if err := robot.log.rename(robot.log.lastingName(now, robot.options.match)); err != nil {
			return err
		}
	}
	if robot.log.name != before {
		log.Printf("The robot's own file is %s.", robot.log.name)
	}
	if now.Sub(robot.sysTime) >= sysTimeEvery {
		robot.sysTime = now
		robot.log.add("systemTime", "int", "", robot.server.TimeUs(), time.Now().UnixMicro())
	}
	if now.Sub(robot.log.flushed) >= flushEvery {
		return robot.log.flush()
	}
	return nil
}
