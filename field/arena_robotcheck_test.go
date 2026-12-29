package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestRobotStation(t *testing.T) {
	arena := setupTestArena(t)
	arena.EventSettings.NetworkSecurityEnabled = true
	station := arena.AllianceStations["R1"]
	station.Team = &model.Team{Id: 254}
	station.DsConn = &DriverStationConnection{TeamId: 254, RobotLinked: true, MissedPacketCount: 7}
	station.EStop = true
	station.WifiStatus.TeamId, station.WifiStatus.RadioLinked, station.WifiStatus.SignalNoiseRatio = 254, true, 31

	told, radio := arena.robotStation(254)
	assert.Equal(t, &robotdata.Station{Linked: true, EStop: true, Lost: 7}, told)
	assert.Equal(t, &robotdata.Radio{Linked: true, SignalDb: 31}, radio)
	told, radio = arena.robotStation(1114)
	assert.Nil(t, told)
	assert.Nil(t, radio)

	// The radio still has the team of the match before.
	station.WifiStatus.TeamId = 1114
	_, radio = arena.robotStation(254)
	assert.Nil(t, radio)

	// In normal mode the field knows nothing of the robot, and cannot hold it.
	arena.EventSettings.DriverStationsInControl = true
	told, _ = arena.robotStation(254)
	assert.Nil(t, told)
}
