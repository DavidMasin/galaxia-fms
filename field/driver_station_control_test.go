package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"io"
	"net"
	"testing"
	"time"
)

func TestDriverStationsInControlTurnsDriverStationsAway(t *testing.T) {
	arena := setupTestArena(t)
	assert.Nil(t, arena.SetDriverStationsInControl(true))

	fms, driverStation := net.Pipe()
	defer driverStation.Close()
	arena.acceptDriverStation(fms, []byte{0, 3, 24, 0x17, 0x63})
	_ = driverStation.SetReadDeadline(time.Now().Add(time.Second))
	_, err := driverStation.Read(make([]byte, 16))
	assert.ErrorIs(t, err, io.EOF)
	for _, station := range arena.AllianceStations {
		assert.Nil(t, station.DsConn)
	}

	settings, _ := arena.Database.GetEventSettings()
	assert.True(t, settings.DriverStationsInControl)
	assert.Nil(t, arena.SetDriverStationsInControl(false))
}

func TestMatchCanStartWithDriverStationsInControl(t *testing.T) {
	arena := setupTestArena(t)
	assert.Nil(t, arena.Database.CreateTeam(&model.Team{Id: 254}))
	assert.Nil(t, arena.assignTeam(254, "R1"))
	for _, stationId := range arena.activeStationIds() {
		if stationId != "R1" {
			arena.AllianceStations[stationId].Bypass = true
		}
	}
	assert.Contains(t, arena.checkCanStartMatch().Error(), "not all robots are connected or bypassed (254 in R1: driver station not connected)")

	// Galaxia turns the driver station away, so it can never see the robot through it: the robot counts once the
	// access point says its radio is linked.
	assert.Nil(t, arena.SetDriverStationsInControl(true))
	arena.EventSettings.NetworkSecurityEnabled = true
	assert.Contains(t, arena.checkCanStartMatch().Error(), "not all robots are connected or bypassed (254 in R1: field radio access point is unknown)")
	arena.AllianceStations["R1"].WifiStatus.RadioLinked = true
	assert.Nil(t, arena.checkCanStartMatch())

	// Without Galaxia setting up the access point there is nothing to see: a team in the station is enough.
	arena.EventSettings.NetworkSecurityEnabled = false
	arena.AllianceStations["R1"].WifiStatus.RadioLinked = false
	assert.Nil(t, arena.checkCanStartMatch())
	arena.AllianceStations["R1"].Team = nil
	assert.NotNil(t, arena.checkCanStartMatch())
}
