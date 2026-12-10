// The start gate: an optional button on the field that must be pressed before each match can start.

package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"log"
)

// startGateWaiting reports whether the start gate keeps the current match from starting: it is turned on and its
// button has not been pressed since the match was loaded or last started.
func (arena *Arena) startGateWaiting() bool {
	return arena.EventSettings.StartGateEnabled && !arena.StartGatePressed
}

// startGateConditions is the start condition the gate adds while it waits.
func (arena *Arena) startGateConditions() []string {
	if arena.startGateWaiting() {
		if arena.Devices != nil && !arena.Devices.FieldActionBound(device.ActionStartGate, device.ActionStartMatch) {
			// Nothing could ever press it: say where to fix that rather than wait for a press.
			return []string{"the start button is required (Settings > Field), but no device input is bound to " +
				"start_gate or start_match (Setup > Bindings)"}
		}
		return []string{"the start button on the field has not been pressed"}
	}
	return nil
}

// PressStartGate records a press of the start button, letting the loaded match start. A press counts only before a
// match; it is used up when the match starts, and forgotten when another match is loaded or the match is reset.
func (arena *Arena) PressStartGate() error {
	if !arena.EventSettings.StartGateEnabled {
		return fmt.Errorf("the start button is not turned on (Settings > Field)")
	}
	if arena.MatchState != PreMatch {
		return fmt.Errorf("the start button counts only before a match")
	}
	if !arena.StartGatePressed {
		arena.StartGatePressed = true
		log.Println("The start button was pressed.")
		arena.ArenaStatusNotifier.Notify()
	}
	return nil
}

// clearStartGate takes back a press of the start button, so that the next start needs another.
func (arena *Arena) clearStartGate() {
	if arena.StartGatePressed {
		arena.StartGatePressed = false
		arena.ArenaStatusNotifier.Notify()
	}
}
