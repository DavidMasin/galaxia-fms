package field

import (
	"bytes"
	"context"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// A Driver Station status packet for team 254 with the robot linked and the given voltage bytes.
func statusPacket(volts byte, fraction byte) []byte {
	return []byte{0, 0, 0, 0x20, 0, 254, volts, fraction}
}

func TestVoltageComesFromTheRobotWhenTheDriverStationHasNone(t *testing.T) {
	robot := nt4.NewTestServer(t)
	publisherClient, err := nt4.Dial(context.Background(), robot.Address(), "robot")
	require.NoError(t, err)
	defer publisherClient.Close()
	battery, err := publisherClient.Publish(robotVoltageTopic, "double")
	require.NoError(t, err)
	require.NoError(t, battery.Set(12.5))

	arena := setupTestArena(t)
	dsConn := &DriverStationConnection{TeamId: 254, robotVoltage: &robotVoltageReader{address: robot.Address()}}
	defer dsConn.close()
	arena.AllianceStations["R1"].Team = &model.Team{Id: 254}
	arena.AllianceStations["R1"].DsConn = dsConn

	// The Driver Station's own number wins when it has one, and the robot is not asked.
	arena.handleDsUdpPacket(statusPacket(11, 128), 8)
	assert.Equal(t, 11.5, dsConn.BatteryVoltage)
	assert.False(t, dsConn.robotVoltage.running)

	assert.Eventually(t, func() bool {
		require.NoError(t, battery.Set(12.5))
		arena.handleDsUdpPacket(statusPacket(0, 0), 8)
		return dsConn.BatteryVoltage == 12.5
	}, 5*time.Second, 20*time.Millisecond)
}

func TestNoRobotVoltageMeansZero(t *testing.T) {
	// Nothing listens here, as on a robot with no system server.
	reader := &robotVoltageReader{address: "127.0.0.1:1"}
	defer reader.close()
	assert.Equal(t, 0.0, reader.latest())
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 0.0, reader.latest())
}

func TestTheRobotAddressFollowsTheTeamNumber(t *testing.T) {
	assert.Equal(t, "10.59.87.2:6810", robotVoltageAddress(5987))
	assert.Equal(t, "10.2.54.2:6810", robotVoltageAddress(254))
}

func TestASteadyRobotVoltageStays(t *testing.T) {
	robot := nt4.NewTestServer(t)
	publisherClient, err := nt4.Dial(context.Background(), robot.Address(), "robot")
	require.NoError(t, err)
	defer publisherClient.Close()
	battery, err := publisherClient.Publish(robotVoltageTopic, "double")
	require.NoError(t, err)
	reader := &robotVoltageReader{address: robot.Address()}
	defer reader.close()

	// One value and then nothing, as ntcore sends a battery that does not change.
	assert.Eventually(t, func() bool {
		require.NoError(t, battery.Set(12.25))
		return reader.latest() == 12.25
	}, 5*time.Second, 20*time.Millisecond)
	time.Sleep(2500 * time.Millisecond)
	assert.Equal(t, 12.25, reader.latest())
}

func TestTheVoltageGoesWithTheRobotLink(t *testing.T) {
	arena := setupTestArena(t)
	dsConn := &DriverStationConnection{TeamId: 254}
	arena.AllianceStations["R1"].Team = &model.Team{Id: 254}
	arena.AllianceStations["R1"].DsConn = dsConn

	arena.handleDsUdpPacket(statusPacket(12, 0), 8)
	assert.Equal(t, 12.0, dsConn.BatteryVoltage)
	// The Driver Station is still there but the robot is not: its last voltage is not kept.
	arena.handleDsUdpPacket([]byte{0, 0, 0, 0x10, 0, 254, 12, 0}, 8)
	assert.False(t, dsConn.RobotLinked)
	assert.Equal(t, 0.0, dsConn.BatteryVoltage)
}

func TestAStrayDriverStationIsLoggedOnceAMinute(t *testing.T) {
	arena := setupTestArena(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	for i := 0; i < 50; i++ {
		arena.handleDsUdpPacket(statusPacket(12, 0), 8)
	}
	assert.Equal(t, 1, strings.Count(logged.String(), "Failed to find DS for UDP packet with teamid 254"))

	arena.unknownDsLogged[254] = time.Now().Add(-unknownDsLogLimit)
	arena.handleDsUdpPacket(statusPacket(12, 0), 8)
	assert.Equal(t, 2, strings.Count(logged.String(), "teamid 254"))
}
