package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/netip"
	"testing"
	"time"
)

// listeningDriverStation puts a driver station in a station and returns a function that reads the next packet the
// field sent it, or nil if there is none.
func listeningDriverStation(t *testing.T, arena *Arena, stationId string, teamId int) func() []byte {
	loopback := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
	socket, err := net.ListenUDP("udp4", loopback)
	require.Nil(t, err)
	t.Cleanup(func() { socket.Close() })
	if arena.DriverStationUdpSocket == nil {
		arena.DriverStationUdpSocket, err = net.ListenUDP("udp4", loopback)
		require.Nil(t, err)
		t.Cleanup(func() { arena.DriverStationUdpSocket.Close() })
	}
	station := arena.AllianceStations[stationId]
	station.Team = &model.Team{Id: teamId}
	station.Bypass = false
	station.DsConn = &DriverStationConnection{
		TeamId: teamId, AllianceStation: stationId, newDs: true, RobotLinked: true,
		lastPacketTime: time.Now().Add(time.Hour),
		udpAddrPort:    netip.MustParseAddrPort(socket.LocalAddr().String()),
	}
	return func() []byte {
		data := make([]byte, 1500)
		require.Nil(t, socket.SetReadDeadline(time.Now().Add(20*time.Millisecond)))
		count, err := socket.Read(data)
		if err != nil {
			return nil
		}
		return data[:count]
	}
}

// A stop must not wait for the next packet to be due, which can be half a second away.
func TestStopsReachTheRobotsAtOnce(t *testing.T) {
	const enabledBit, eStopBit = 0x04, 0x80
	for _, test := range []struct {
		name  string
		stop  func(arena *Arena) error
		eStop bool
		all   bool // Whether it stops the other robots too.
	}{
		{"e-stop", func(arena *Arena) error { return arena.EStop("R1") }, true, false},
		{"bypass", func(arena *Arena) error { return arena.ToggleBypass("R1") }, false, false},
		{"abort", func(arena *Arena) error { return arena.AbortMatch() }, false, true},
		{"e-stop button", func(arena *Arena) error {
			arena.Plc = &FakePlc{isEnabled: true, redEStops: [3]bool{true}}
			return nil
		}, true, false},
		{"field stop button", func(arena *Arena) error {
			arena.Plc = &FakePlc{isEnabled: true, fieldEStop: true}
			return nil
		}, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			arena := setupTestArena(t)
			readyAllStations(arena)
			stopped := listeningDriverStation(t, arena, "R1", 254)
			other := listeningDriverStation(t, arena, "B1", 1114)
			require.Nil(t, arena.StartMatch())
			arena.Update()
			arena.dsRepeatsLeft = 0
			packet := stopped()
			require.NotNil(t, packet)
			require.NotZero(t, packet[3]&enabledBit)
			require.NotNil(t, other())
			arena.Update()
			require.Nil(t, stopped(), "no packet is due yet")

			require.Nil(t, test.stop(arena))
			arena.Update()
			packet = stopped()
			require.NotNil(t, packet)
			assert.Zero(t, packet[3]&enabledBit)
			assert.Equal(t, test.eStop, packet[3]&eStopBit != 0)
			packet = other()
			require.NotNil(t, packet)
			assert.Equal(t, test.all, packet[3]&enabledBit == 0)

			// It is said again soon, in case the packet was lost, and then no more often than usual.
			for range dsPacketRepeats {
				arena.Update()
				assert.Nil(t, stopped())
				arena.lastDsPacketTime = time.Now().Add(-dsPacketRepeatMs * time.Millisecond)
				arena.Update()
				packet = stopped()
				require.NotNil(t, packet)
				assert.Zero(t, packet[3]&enabledBit)
			}
			arena.lastDsPacketTime = time.Now().Add(-dsPacketRepeatMs * time.Millisecond)
			arena.Update()
			assert.Nil(t, stopped())
		})
	}
}

// When the field's network goes away, packets cannot be sent at all; the robots must not go on looking connected.
func TestLinksAreLostWhenPacketsCannotBeSent(t *testing.T) {
	arena := setupTestArena(t)
	readyAllStations(arena)
	listeningDriverStation(t, arena, "R1", 254)
	dsConn := arena.AllianceStations["R1"].DsConn
	dsConn.DsLinked, dsConn.lastPacketTime = true, time.Now().Add(-2*time.Second)
	arena.DriverStationUdpSocket.Close()
	assert.NotNil(t, dsConn.update(arena, ""))
	assert.False(t, dsConn.DsLinked)
	assert.False(t, dsConn.RobotLinked)
}

// What is repeated is what holds at that moment and not the order as it was first sent, and every packet has the next
// number, so an order can never be followed by an older one.
func TestARepeatIsNeverAnOlderOrder(t *testing.T) {
	const enabledBit = 0x04
	arena := setupTestArena(t)
	readyAllStations(arena)
	received := listeningDriverStation(t, arena, "R1", 254)
	require.Nil(t, arena.StartMatch())
	arena.Update()
	packet := received()
	require.NotNil(t, packet)
	number := int(packet[0])<<8 | int(packet[1])
	next := func(enabled bool) {
		t.Helper()
		packet := received()
		require.NotNil(t, packet)
		assert.Equal(t, enabled, packet[3]&enabledBit != 0)
		number++
		assert.Equal(t, number, int(packet[0])<<8|int(packet[1]))
	}
	repeat := func() {
		arena.lastDsPacketTime = time.Now().Add(-dsPacketRepeatMs * time.Millisecond)
		arena.Update()
	}

	// Taken out, let back in and stopped, each before the order before it has been repeated as often as it would be.
	require.Nil(t, arena.ToggleBypass("R1"))
	arena.Update()
	next(false)
	repeat()
	next(false)
	require.Nil(t, arena.ToggleBypass("R1"))
	arena.Update()
	next(true)
	require.Nil(t, arena.EStop("R1"))
	arena.Update()
	next(false)
	for range dsPacketRepeats {
		repeat()
		next(false)
	}
}
