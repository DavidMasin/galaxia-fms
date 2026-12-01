package field

import (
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
