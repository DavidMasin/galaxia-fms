// pretend-robot is a robot program that is not there: a NetworkTables server with the values of a small swerve robot, for
// trying the robot page without one. It enables itself for a while, again and again: autonomous, then driving. With each
// round its arm is tuned a little better, so that there is something to compare.
//
//	go run ./tools/pretend-robot
//
// Then, on the robot page, Settings: the address localhost:5810.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"time"
)

const pass = 20 * time.Millisecond

func pose(x, y, angle float64) []byte {
	data := []byte{}
	for _, value := range []float64{x, y, angle} {
		data = binary.LittleEndian.AppendUint64(data, math.Float64bits(value))
	}
	return data
}

func main() {
	listen := flag.String("listen", ":5810", "address to serve on")
	auto := flag.Duration("auto", 6*time.Second, "length of autonomous")
	teleop := flag.Duration("teleop", 14*time.Second, "length of driving")
	rest := flag.Duration("rest", 8*time.Second, "how long it stays disabled")
	flag.Parse()
	robot := nt4.NewServer()
	go func() { log.Fatal(http.ListenAndServe(*listen, robot)) }()
	log.Printf("A pretend robot serves NetworkTables on %s. Stop it with Ctrl+C.", *listen)

	robot.Set("/Robot/Metadata/ProjectName", "string", "", "pretend-robot")
	robot.Set("/Robot/Metadata/GitBranch", "string", "", "arm-tuning")
	robot.Set("/Robot/Metadata/BuildDate", "string", "", time.Now().Format("2006-01-02 15:04"))
	robot.Set("/.schema/struct:Rotation2d", "structschema", "", []byte("double value"))
	robot.Set("/.schema/struct:Translation2d", "structschema", "", []byte("double x;double y"))
	robot.Set("/.schema/struct:Pose2d", "structschema", "", []byte("Translation2d translation;Rotation2d rotation"))
	// What code with the field's library (sdk/robot) says of itself.
	robot.Set("/Galaxia/Uses/goal/beam", "string", "", "switch")
	robot.Set("/Galaxia/Uses/goal/strip", "string", "", "lamp")
	robot.Set("/Galaxia/Code/ProjectName", "string", "", "pretend-robot")
	robot.Set("/Galaxia/Code/GitBranch", "string", "", "arm-tuning")
	robot.Set("/Galaxia/Code/BuildDate", "string", "", time.Now().Format(time.RFC3339))
	robot.Set("/Galaxia/Code/BuiltOn", "string", "", "pretend-laptop")
	for i := range 40 {
		robot.Set(fmt.Sprintf("/Robot/Config/Constant%02d", i), "double", "", float64(i)/10)
	}

	const stats = "/Robot/SystemStats/"
	robot.Set("/Robot/DriverStation/Joystick0/Name", "string", "", "Pretend gamepad")
	robot.Set(stats+"CANBus/OffCount", "int", "", int64(0))
	robot.Set(stats+"Storage/Utilization", "double", "%", 41.0)
	robot.Set(stats+"CPUTempCelsius", "double", "C", 52.0)

	console := func(text string) {
		robot.Set("/Robot/Console", "string", "", time.Now().Format("15:04:05 ")+text+"\n")
	}
	arm, armSpeed, temp, x, y, heading, charge := 0.0, 0.0, 34.0, 2.0, 4.0, 0.0, 12.9
	for round := 0; ; round++ {
		gain := 0.6 + 0.25*float64(round%4)
		for _, folder := range []string{"/Robot/Metadata/", "/Galaxia/Code/"} {
			robot.Set(folder+"GitSHA", "string", "", fmt.Sprintf("%07x5d0c", 0xa41b20+round/2*4099))
			robot.Set(folder+"GitDirty", "string", "", []string{"All changes committed", "Uncommitted changes"}[round%2])
		}
		robot.Set("/Tuning/Arm/kP", "double", "", gain)
		console(fmt.Sprintf("Robot is disabled. Arm kP is %.2f", gain))
		total := *rest + *auto + *teleop
		mode := ""
		start := time.Now()
		for ticker := time.NewTicker(pass); ; <-ticker.C {
			elapsed := time.Since(start)
			if elapsed > total {
				ticker.Stop()
				break
			}
			now, word := "disabled", int64(0)
			if elapsed > *rest+*auto {
				now, word = "teleop", 1
			} else if elapsed > *rest {
				now, word = "auto", 3
			}
			if now != mode {
				mode = now
				robot.Set("/FMSInfo/FMSControlWord", "int", "", word|32)
				console("Mode: " + mode)
			}
			seconds := elapsed.Seconds()
			goal, drive := 0.0, 0.0
			if word != 0 {
				goal = []float64{20, 95, 60}[int(seconds/3)%3]
				drive = 1.6 + math.Sin(seconds*0.9)
			}
			volts := math.Max(-12, math.Min(12, gain*(goal-arm)-0.035*armSpeed))
			armSpeed += (volts*220 - armSpeed*6) * pass.Seconds()
			arm += armSpeed * pass.Seconds()
			current := math.Abs(volts)*3.2 + drive*22 + rand.Float64()*4
			temp += (current*0.012 - (temp-30)*0.018) * pass.Seconds() * 6
			charge -= current * 0.0000009
			battery := charge - current*0.028 + rand.Float64()*0.04
			heading += drive * 0.4 * pass.Seconds()
			x += math.Cos(heading) * drive * pass.Seconds()
			y += math.Sin(heading) * drive * pass.Seconds()

			// It shoots every four seconds while it drives, in a way that every reader sees.
			robot.Set("/Galaxia/Mark/shot", "boolean", "", mode == "teleop" && math.Mod(seconds, 4) < 0.3)
			robot.Set("/Robot/Arm/Angle", "double", "deg", arm)
			robot.Set("/Robot/Arm/Goal", "double", "deg", goal)
			robot.Set("/Robot/Arm/Volts", "double", "V", volts)
			robot.Set("/Robot/Arm/MotorTemp", "double", "C", temp)
			robot.Set("/Robot/Arm/AtGoal", "boolean", "", math.Abs(goal-arm) < 2)
			robot.Set("/Robot/Drive/Speed", "double", "m/s", drive)
			robot.Set("/Robot/Drive/Pose", "struct:Pose2d", "", pose(x, y, heading))
			robot.Set("/Robot/Drive/ModuleCurrents", "double[]", "A",
				[]float64{current / 4, current / 5, current / 6, current / 4.5})
			robot.Set(stats+"BatteryVoltage", "double", "V", battery)
			robot.Set(stats+"BrownedOut", "boolean", "", battery < 6.75)
			robot.Set(stats+"CANBus/Utilization", "double", "", 0.4+rand.Float64()*0.05)
			robot.Set(stats+"EpochTimeMicros", "int", "us", time.Now().UnixMicro())
			robot.Set("/Robot/LoopMs", "double", "ms", 6+rand.Float64()*5)
			alerts := []any{}
			if temp > 48 {
				alerts = append(alerts, "The arm motor is getting hot")
			}
			robot.Set("/SmartDashboard/Alerts/warnings", "string[]", "", alerts)
			robot.Set("/SmartDashboard/Alerts/errors", "string[]", "", []any{})
		}
	}
}
