// The pre-match check: one ready light per station, worked out from what the FMS can see of the driver station,
// the robot, its battery and the field's access point.

package field

import (
	"fmt"
	"strings"
)

// StationCheck is the pre-match check of one station.
type StationCheck struct {
	// Light is "green" when every item passes, "red" when one fails, and "off" for a station that is bypassed or
	// has no team, which the check leaves alone.
	Light string
	Items []StationCheckItem
}

// StationCheckItem is one thing the check looks at.
type StationCheckItem struct {
	Name   string
	Ok     bool
	Detail string // What was seen, such as "12.4 V" or "not linked".
}

// Ready reports whether the station passes, or is left out of the check.
func (check *StationCheck) Ready() bool {
	return check.Light != "red"
}

// Problems describes each failing item, as "Battery: 11.2 V, needs 12.0 V".
func (check *StationCheck) Problems() []string {
	var problems []string
	for _, item := range check.Items {
		if !item.Ok {
			problems = append(problems, fmt.Sprintf("%s: %s", item.Name, item.Detail))
		}
	}
	return problems
}

// StationChecks runs the pre-match check on every station the game uses. The caller holds the arena's lock.
func (arena *Arena) StationChecks() map[string]*StationCheck {
	checks := make(map[string]*StationCheck)
	for _, stationId := range arena.activeStationIds() {
		checks[stationId] = arena.stationCheck(stationId)
	}
	return checks
}

func (arena *Arena) stationCheck(stationId string) *StationCheck {
	station := arena.AllianceStations[stationId]
	// The list is never null, as programs that read it go through it.
	check := &StationCheck{Light: "off", Items: []StationCheckItem{}}
	if station.Bypass || station.Team == nil {
		return check
	}
	settings := arena.EventSettings
	add := func(name string, ok bool, detail string) {
		check.Items = append(check.Items, StationCheckItem{Name: name, Ok: ok, Detail: detail})
	}

	// The field's access point, when Galaxia sets it up: running, on the expected firmware, with this team's network.
	if settings.NetworkSecurityEnabled {
		status, version := arena.accessPoint.GetStatus(), arena.accessPoint.GetVersion()
		switch {
		case status != "ACTIVE":
			add("Field radio", false, fmt.Sprintf("access point is %s", strings.ToLower(status)))
		case settings.PreMatchApFirmware != "" &&
			!strings.Contains(strings.ToUpper(version), strings.ToUpper(settings.PreMatchApFirmware)):
			seen := version
			if seen == "" {
				seen = "no version reported"
			}
			add("Field radio", false, fmt.Sprintf("firmware %s, expected %s", seen, settings.PreMatchApFirmware))
		case station.WifiStatus.TeamId != station.Team.Id:
			add("Field radio", false, fmt.Sprintf("team %d's network is not set up yet", station.Team.Id))
		default:
			add("Field radio", true, version)
		}
	}

	dsConn := station.DsConn
	if settings.DriverStationsInControl {
		// Driver stations are turned away, so the FMS sees only what the access point says of the robot's radio.
		if settings.NetworkSecurityEnabled {
			add("Robot radio", station.WifiStatus.RadioLinked, linked(station.WifiStatus.RadioLinked))
		}
		check.finish()
		return check
	}

	switch {
	case dsConn == nil || !dsConn.DsLinked:
		add("Driver station", false, "not connected")
	case dsConn.WrongStation != "":
		add("Driver station", false, fmt.Sprintf("team %d belongs in %s", dsConn.TeamId, dsConn.WrongStation))
	default:
		add("Driver station", true, "connected")
	}
	radioLinked := station.WifiStatus.RadioLinked || (dsConn != nil && dsConn.RadioLinked)
	add("Robot radio", radioLinked, linked(radioLinked))
	robotLinked := dsConn != nil && dsConn.RobotLinked
	add("Robot", robotLinked, linked(robotLinked))
	if settings.PreMatchMinBatteryVolts > 0 {
		switch {
		case !robotLinked:
			add("Battery", false, "no reading without the robot")
		case dsConn.BatteryVoltage <= 0:
			// Linked, but neither the Driver Station nor the robot's system server gave a voltage: not a flat
			// battery, and not one that can be passed either.
			add("Battery", false, "no reading from the Driver Station or the robot")
		case dsConn.BatteryVoltage < settings.PreMatchMinBatteryVolts:
			add("Battery", false, fmt.Sprintf("%.1f V, needs %.1f V", dsConn.BatteryVoltage,
				settings.PreMatchMinBatteryVolts))
		default:
			add("Battery", true, fmt.Sprintf("%.1f V", dsConn.BatteryVoltage))
		}
	}
	check.finish()
	return check
}

// finish sets the light from the items.
func (check *StationCheck) finish() {
	check.Light = "green"
	for _, item := range check.Items {
		if !item.Ok {
			check.Light = "red"
		}
	}
}

func linked(ok bool) string {
	if ok {
		return "linked"
	}
	return "not linked"
}

// preMatchCheckConditions are the start conditions the check adds when it is required: one per failing station.
func (arena *Arena) preMatchCheckConditions() []string {
	if !arena.EventSettings.PreMatchCheckRequired || arena.practiceWithoutRobots() {
		return nil
	}
	var conditions []string
	for _, stationId := range arena.activeStationIds() {
		check := arena.stationCheck(stationId)
		if !check.Ready() {
			conditions = append(conditions, fmt.Sprintf("%s fails the pre-match check (%s)", stationId,
				strings.Join(check.Problems(), "; ")))
		}
	}
	return conditions
}
