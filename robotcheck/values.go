// Whether the program says anything of its own. Without it a recording holds when the robot was enabled and little more, and
// nobody finds out before the evening is over.

package robotcheck

import (
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"math"
	"strings"
	"time"
)

// notItsOwn is what WPILib, DogLog and Galaxia say in any program, with no line of the team's.
var notItsOwn = []string{"/driverstation/", "/fmsinfo/", "/.schema/", "/sys/", "/galaxia/", "/field/", "/tunables/",
	"/robot/programstarttime", "/robot/wpilibversion", "/telemetry/doglog/", "/telemetry/datalogmanager/",
	"/telemetry/driverstation/", "/telemetry/alerts/", "/telemetry/metadata/", "/telemetry/radiostatus/", "/smartdashboard/alerts/"}

// Look judges the robot that recorder reads, with the link as it was during the last window.
func Look(recorder *robotdata.Recorder, window time.Duration) Result {
	facts := recorder.Facts(window)
	result := Judge(facts, time.Now())
	if !facts.Fresh {
		return result
	}
	values, _ := recorder.Values("", nil, math.MaxInt)
	return withValues(result, values)
}

// withValues adds to a check that the program says nothing of its own, if that is so.
func withValues(result Result, values []robotdata.ValueNow) Result {
	for _, value := range values {
		if isItsOwn(value.Name) {
			return result
		}
	}
	check := &checker{result: result}
	check.unknown("values", "The program's own values",
		"The program publishes none, so a recording holds when the robot was enabled and little else.",
		"Log what you want to see later, such as DogLog.log(\"Arm/Angle\", angle). docs/programming.md says how, under Logging.")
	check.sum()
	return check.result
}

func isItsOwn(name string) bool {
	name = "/" + strings.TrimPrefix(strings.ToLower(name), "/")
	for _, start := range notItsOwn {
		if strings.HasPrefix(name, start) {
			return false
		}
	}
	return !strings.Contains(name, "/.") // What dashboards keep for themselves.
}
