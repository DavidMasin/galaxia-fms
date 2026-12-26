// The arena's side of the moving parts on the field: every stop there is also stops whatever moves.

package field

import (
	"fmt"
	"sort"
	"strings"
)

// updateMotionStop tells the device manager what stops all movement right now. It runs on every pass of the arena
// loop, right after the stops themselves are handled, and does not depend on the automations: with those broken or
// switched off, a stop button still stops every motor.
func (arena *Arena) updateMotionStop() {
	arena.Devices.SetMotionStop(arena.motionStopReason())
}

func (arena *Arena) motionStopReason() string {
	if arena.Devices.Stops().FieldStop || (arena.Plc.IsEnabled() && arena.Plc.GetFieldEStop()) {
		return "the field stop is pressed"
	}
	var stopped []string
	for stationId, station := range arena.AllianceStations {
		if station.EStop {
			stopped = append(stopped, stationId)
		}
	}
	if len(stopped) > 0 {
		sort.Strings(stopped)
		return fmt.Sprintf("an emergency stop is pressed (%s)", strings.Join(stopped, ", "))
	}
	if arena.Devices.Faulted() {
		return "a stop button's device has a fault"
	}
	return ""
}
