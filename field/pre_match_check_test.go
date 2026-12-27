package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func TestStationCheck(t *testing.T) {
	arena := setupTestArena(t)
	assert.Nil(t, arena.Database.CreateTeam(&model.Team{Id: 254}))
	assert.Nil(t, arena.assignTeam(254, "R1"))
	station := arena.AllianceStations["R1"]

	// A station with no team, and one that is bypassed, are left out.
	assert.Equal(t, "off", arena.StationChecks()["R2"].Light)
	station.Bypass = true
	assert.Equal(t, "off", arena.StationChecks()["R1"].Light)
	assert.NotNil(t, arena.StationChecks()["R1"].Items)
	station.Bypass = false

	// Nothing connected.
	check := arena.StationChecks()["R1"]
	assert.Equal(t, "red", check.Light)
	assert.Contains(t, check.Problems(), "Driver station: not connected")

	// Everything linked, with a good battery.
	station.DsConn = &DriverStationConnection{TeamId: 254, DsLinked: true, RadioLinked: true, RobotLinked: true,
		BatteryVoltage: 12.6}
	check = arena.StationChecks()["R1"]
	assert.Equal(t, "green", check.Light, check.Problems())
	assert.Equal(t, []string{"Driver station", "Robot radio", "Robot", "Battery"}, itemNames(check))

	// A low battery, against the default 12 V and then a setting of 11.5 V, and with the battery check left out.
	station.DsConn.BatteryVoltage = 11.8
	check = arena.StationChecks()["R1"]
	assert.Equal(t, "red", check.Light)
	assert.Equal(t, []string{"Battery: 11.8 V, needs 12.0 V"}, check.Problems())
	arena.EventSettings.PreMatchMinBatteryVolts = 11.5
	assert.Equal(t, "green", arena.StationChecks()["R1"].Light)
	arena.EventSettings.PreMatchMinBatteryVolts = 0
	assert.Equal(t, []string{"Driver station", "Robot radio", "Robot"}, itemNames(arena.StationChecks()["R1"]))
	arena.EventSettings.PreMatchMinBatteryVolts = 12

	// A linked robot with no voltage reading at all is not a flat battery.
	station.DsConn.BatteryVoltage = 0
	assert.Equal(t, []string{"Battery: no reading from the Driver Station or the robot"},
		arena.StationChecks()["R1"].Problems())

	// A driver station in the wrong station.
	station.DsConn.BatteryVoltage = 12.6
	station.DsConn.WrongStation = "B2"
	assert.Equal(t, []string{"Driver station: team 254 belongs in B2"}, arena.StationChecks()["R1"].Problems())
	station.DsConn.WrongStation = ""

	// The field's access point, when Galaxia sets it up: not active, the wrong firmware, then right.
	arena.EventSettings.NetworkSecurityEnabled = true
	arena.accessPoint.Status = "ERROR"
	assert.Equal(t, []string{"Field radio: access point is error"}, arena.StationChecks()["R1"].Problems())
	arena.accessPoint.Status = "ACTIVE"
	arena.accessPoint.Version = "VH-109_2.0.1"
	assert.Equal(t, []string{"Field radio: firmware VH-109_2.0.1, expected AP_PRACTICE"},
		arena.StationChecks()["R1"].Problems())
	arena.accessPoint.Version = "VH-109_AP_PRACTICE_1.2.9"
	assert.Equal(t, []string{"Field radio: team 254's network is not set up yet"},
		arena.StationChecks()["R1"].Problems())
	station.WifiStatus.TeamId = 254
	assert.Equal(t, "green", arena.StationChecks()["R1"].Light)

	// With driver stations in control, only the access point's view of the robot's radio is checked.
	arena.EventSettings.DriverStationsInControl = true
	station.DsConn = nil
	check = arena.StationChecks()["R1"]
	assert.Equal(t, []string{"Field radio", "Robot radio"}, itemNames(check))
	assert.Equal(t, "red", check.Light)
	station.WifiStatus.RadioLinked = true
	assert.Equal(t, "green", arena.StationChecks()["R1"].Light)
}

func TestPreMatchCheckRequiredToStart(t *testing.T) {
	arena := setupTestArena(t)
	assert.Nil(t, arena.Database.CreateTeam(&model.Team{Id: 254}))
	assert.Nil(t, arena.assignTeam(254, "R1"))
	for _, stationId := range arena.activeStationIds() {
		if stationId != "R1" {
			arena.AllianceStations[stationId].Bypass = true
		}
	}
	arena.AllianceStations["R1"].DsConn = &DriverStationConnection{TeamId: 254, DsLinked: true, RadioLinked: true,
		RobotLinked: true, BatteryVoltage: 11}

	// The check is advice unless it is required.
	assert.Nil(t, arena.checkCanStartMatch())
	arena.EventSettings.PreMatchCheckRequired = true
	err := arena.checkCanStartMatch()
	if assert.NotNil(t, err) {
		assert.True(t, strings.Contains(err.Error(), "R1 fails the pre-match check (Battery: 11.0 V, needs 12.0 V)"),
			err.Error())
	}
	arena.AllianceStations["R1"].DsConn.BatteryVoltage = 12.5
	assert.Nil(t, arena.checkCanStartMatch())
}

func itemNames(check *StationCheck) []string {
	var names []string
	for _, item := range check.Items {
		names = append(names, item.Name)
	}
	return names
}
