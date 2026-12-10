// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package field

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestDriverStationListenAddress(t *testing.T) {
	oldDevMode := network.DevMode
	t.Cleanup(
		func() {
			network.DevMode = oldDevMode
		},
	)

	network.DevMode = false
	assert.Equal(t, network.ServerIpAddress+":1750", listenAddress(1750))

	network.DevMode = true
	assert.Equal(t, ":1750", listenAddress(1750))
}

func TestListenFailure(t *testing.T) {
	oldServerIpAddress := network.ServerIpAddress
	t.Cleanup(
		func() {
			network.ServerIpAddress = oldServerIpAddress
		},
	)
	// An address reserved for documentation, so not one a field uses.
	network.ServerIpAddress = "192.0.2.1"

	// A port that is taken is a different failure, and advice about addresses would mislead.
	taken, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	assert.Nil(t, err)
	defer taken.Close()
	_, portTakenErr := net.ListenUDP("udp4", taken.LocalAddr().(*net.UDPAddr))
	assert.NotNil(t, portTakenErr)

	testCases := []struct {
		name    string
		err     error
		advised bool
	}{
		{
			"address this computer does not have",
			&net.OpError{Op: "listen", Net: "udp4", Err: os.NewSyscallError("bind", syscall.EADDRNOTAVAIL)},
			true,
		},
		{
			"the same on Windows",
			&net.OpError{Op: "listen", Net: "udp4", Err: os.NewSyscallError("bind", windowsAddressNotAvailable)},
			true,
		},
		{"port already taken", portTakenErr, false},
		{"not from the operating system", assert.AnError, false},
	}
	for _, testCase := range testCases {
		t.Run(
			testCase.name, func(t *testing.T) {
				message := listenFailure("UDP", testCase.err)
				assert.Contains(t, message, "Error opening driver station UDP socket: "+testCase.err.Error())
				if testCase.advised {
					assert.Contains(t, message, "does not have the address 192.0.2.1")
					assert.Contains(t, message, "static address 192.0.2.1")
					assert.Contains(t, message, "-dev")
				} else {
					assert.NotContains(t, message, "\n")
				}
			},
		)
	}

	// What the operating system itself answers for an address this computer does not have. A computer that has the
	// address, or is set up to allow listening on addresses it does not have, leaves nothing to check.
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1)})
	if err == nil {
		listener.Close()
		return
	}
	assert.Contains(t, listenFailure("UDP", err), "does not have the address 192.0.2.1")
}

func TestEncodeControlPacket(t *testing.T) {
	arena := setupTestArena(t)

	tcpConn := setupFakeTcpConnection(t)
	defer tcpConn.Close()
	dsConn, err := newDriverStationConnection(254, "R1", tcpConn, driverStationRoboRioUdpPort, false)
	assert.Nil(t, err)
	defer dsConn.close()

	data := dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[5])
	assert.Equal(t, byte(0), data[6])
	assert.Equal(t, byte(0), data[20])
	assert.Equal(t, byte(20), data[21])

	// Check the different alliance station values.
	dsConn.AllianceStation = "R2"
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(1), data[5])
	dsConn.AllianceStation = "R3"
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(2), data[5])
	dsConn.AllianceStation = "B1"
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(3), data[5])
	dsConn.AllianceStation = "B2"
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(4), data[5])
	dsConn.AllianceStation = "B3"
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(5), data[5])

	// Check packet count rollover.
	dsConn.packetCount = 255
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[0])
	assert.Equal(t, byte(255), data[1])
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(1), data[0])
	assert.Equal(t, byte(0), data[1])
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(1), data[0])
	assert.Equal(t, byte(1), data[1])
	dsConn.packetCount = 65535
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(255), data[0])
	assert.Equal(t, byte(255), data[1])
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[0])
	assert.Equal(t, byte(0), data[1])

	// Check different robot statuses.
	dsConn.Auto = true
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(2), data[3])

	dsConn.Enabled = true
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(6), data[3])

	dsConn.Auto = false
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(4), data[3])

	dsConn.EStop = true
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(132), data[3])

	dsConn.AStop = true
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(196), data[3])

	// Check different match types.
	arena.CurrentMatch.Type = model.Practice
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(1), data[6])
	arena.CurrentMatch.Type = model.Qualification
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(2), data[6])
	arena.CurrentMatch.Type = model.Playoff
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(3), data[6])

	// Check match numbers.
	arena.CurrentMatch.Type = model.Practice
	arena.CurrentMatch.TypeOrder = 42
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[7])
	assert.Equal(t, byte(42), data[8])
	arena.CurrentMatch.Type = model.Qualification
	arena.CurrentMatch.TypeOrder = 258
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(1), data[7])
	assert.Equal(t, byte(2), data[8])
	arena.CurrentMatch.Type = model.Playoff
	arena.CurrentMatch.TypeOrder = 13
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[7])
	assert.Equal(t, byte(13), data[8])

	// Check the countdown at different points during the match: it is the time left until the robots' state next
	// changes, and during the pause the length of the teleop that follows.
	arena.MatchState = InMatch
	arena.PhaseIndex = 0
	arena.MatchStartTime = time.Now().Add(-9 * time.Second)
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(11), data[21])
	arena.PhaseIndex = 1
	arena.MatchStartTime = time.Now().Add(-21 * time.Second)
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(140), data[21])
	arena.PhaseIndex = 3
	arena.MatchStartTime = time.Now().Add(-40500 * time.Millisecond)
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(123), data[21])
	arena.PhaseIndex = 7
	arena.MatchStartTime = time.Now().Add(-160 * time.Second)
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(3), data[21])
	arena.MatchState = PostMatch
	arena.PhaseIndex = -1
	arena.MatchStartTime = time.Now().Add(-180 * time.Second)
	data = dsConn.encodeControlPacket(arena, "")
	assert.Equal(t, byte(0), data[21])
}

func TestSendControlPacket(t *testing.T) {
	arena := setupTestArena(t)

	tcpConn := setupFakeTcpConnection(t)
	defer tcpConn.Close()
	dsConn, err := newDriverStationConnection(254, "R1", tcpConn, driverStationRoboRioUdpPort, false)
	assert.Nil(t, err)
	defer dsConn.close()

	// No real way of checking this since the destination IP is remote, so settle for there being no errors.
	err = dsConn.sendControlPacket(arena, "")
	assert.Nil(t, err)
}

func TestParseDsLogPacketUpdatesDsReportedStatus(t *testing.T) {
	dsConn := &DriverStationConnection{TeamId: 254}

	dsConn.parseDsLogPacket([]byte{0, 7, 22, 0, 0, 12, 128, 50, 0x30})
	assert.True(t, dsConn.DsReportedStatusValid)
	assert.True(t, dsConn.DsReportedAuto)
	assert.True(t, dsConn.DsReportedTeleop)
	assert.False(t, dsConn.DsReportedDisabled)
	assert.True(t, dsConn.DsReportedEnabled)

	dsConn.parseDsLogPacket([]byte{0, 7, 22, 0, 0, 12, 128, 50, 0x08})
	assert.True(t, dsConn.DsReportedStatusValid)
	assert.False(t, dsConn.DsReportedAuto)
	assert.False(t, dsConn.DsReportedTeleop)
	assert.True(t, dsConn.DsReportedDisabled)
	assert.False(t, dsConn.DsReportedEnabled)
}

func TestListenForDriverStations(t *testing.T) {
	arena := setupTestArena(t)
	serverAddress := startTestDriverStationServer(t, arena)

	// Connect with an invalid initial packet.
	tcpConn, err := net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		dataSend := [5]byte{0, 3, 29, 0, 0}
		tcpConn.Write(dataSend[:])
		var dataReceived [100]byte
		_, err = readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.NotNil(t, err)
		tcpConn.Close()
	}

	// Connect as a team not in the current match.
	tcpConn, err = net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		dataSend := [5]byte{0, 3, 24, 5, 223}
		tcpConn.Write(dataSend[:])
		var dataReceived [5]byte
		count, err := readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		assert.Equal(t, count, 5)
		assert.Equal(t, [5]byte{0, 3, 25, 0, 2}, dataReceived)
		tcpConn.Close()
	}

	// Connect as a team in the current match. The listener is running by now, so the arena is changed and read
	// under its lock from here on.
	arena.Do(func() {
		arena.assignTeam(1503, "B2")
	})

	// Connect as a team in the current match with a fragmented initial packet.
	tcpConn, err = net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		defer tcpConn.Close()
		dataSend := [5]byte{0, 3, 24, 5, 223}
		tcpConn.Write(dataSend[:1])
		tcpConn.Write(dataSend[1:5])
		var dataReceived [5]byte
		count, err := readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		assert.Equal(t, count, 5)
	}

	// Set event name
	arena.Do(func() {
		arena.EventSettings.TbaEventCode = "2026CC"
	})
	tcpConn, err = net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		defer tcpConn.Close()
		dataSend := [5]byte{0, 3, 24, 5, 223}
		tcpConn.Write(dataSend[:])
		var dataReceived [100]byte
		_, err := readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		// Read event name
		count, err := readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		assert.Equal(t, count, 6)
		assert.Equal(t, []byte{0, 4, 20, 2, 67, 67}, dataReceived[:6])
	}

	tcpConn, err = net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		defer tcpConn.Close()
		dataSend := [5]byte{0, 3, 24, 5, 223}
		tcpConn.Write(dataSend[:])
		var dataReceived [5]byte
		_, err = readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		assert.Equal(t, [5]byte{0, 3, 25, 4, 0}, dataReceived)

		dsConn := waitForDriverStationConnection(t, arena, "B2")
		if assert.NotNil(t, dsConn) {
			arena.Do(func() {
				assert.Equal(t, 1503, dsConn.TeamId)
				assert.Equal(t, "B2", dsConn.AllianceStation)
			})

			// Check that an unknown packet type gets ignored and a status packet gets decoded.
			dataSend = [5]byte{0, 3, 37, 0, 0}
			tcpConn.Write(dataSend[:])
		}
	}
}

func TestListenForDriverStations_NetworkSecurityIgnoresNonFieldIp(t *testing.T) {
	arena := setupTestArena(t)
	arena.EventSettings.NetworkSecurityEnabled = true
	arena.assignTeam(1503, "B2")
	serverAddress := startTestDriverStationServer(t, arena)

	tcpConn, err := net.Dial("tcp", serverAddress)
	if assert.Nil(t, err) {
		defer tcpConn.Close()

		dataSend := [5]byte{0, 3, 24, 5, 223}
		tcpConn.Write(dataSend[:])

		var dataReceived [5]byte
		_, err = readTaggedTcpPacket(tcpConn, dataReceived[:])
		assert.Nil(t, err)
		assert.Equal(t, [5]byte{0, 3, 25, 4, 0}, dataReceived)

		dsConn := waitForDriverStationConnection(t, arena, "B2")
		if assert.NotNil(t, dsConn) {
			arena.Do(func() {
				assert.Equal(t, "", dsConn.WrongStation)
			})
		}
	}
}

func TestNewDriverStationConnection_UdpPortSelection(t *testing.T) {
	tcpConn := setupFakeTcpConnection(t)
	defer tcpConn.Close()

	// Test with default settings (FMS port).
	dsConn, err := newDriverStationConnection(254, "R1", tcpConn, driverStationRoboRioUdpPort, false)
	assert.Nil(t, err)
	defer dsConn.close()
	assert.Contains(t, dsConn.udpAddrPort.String(), fmt.Sprintf(":%d", driverStationRoboRioUdpPort))

	tcpConnLite := setupFakeTcpConnection(t)
	defer tcpConnLite.Close()

	// Test with FMS Lite port enabled.
	dsConnLite, err := newDriverStationConnection(254, "R1", tcpConnLite, driverStationRoboRioUdpPortLite, false)
	assert.Nil(t, err)
	defer dsConnLite.close()
	assert.Contains(t, dsConnLite.udpAddrPort.String(), fmt.Sprintf(":%d", driverStationRoboRioUdpPortLite))
}

func TestNewDriverStationConnection_Ipv6Address(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	tcpConn := fakeRemoteAddrConn{
		Conn: clientConn,
		remoteAddr: &net.TCPAddr{
			IP:   net.ParseIP("::1"),
			Port: 1750,
		},
	}
	defer tcpConn.Close()

	dsConn, err := newDriverStationConnection(254, "R1", tcpConn, driverStationRoboRioUdpPort, false)
	assert.Nil(t, err)
	defer dsConn.close()
	assert.Equal(t, "::1", dsConn.udpAddrPort.Addr().String())
	assert.Equal(t, uint16(driverStationRoboRioUdpPort), dsConn.udpAddrPort.Port())
}

func setupFakeTcpConnection(t *testing.T) net.Conn {
	// Set up a fake TCP endpoint and connection to it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	defer l.Close()
	tcpConn, err := net.Dial("tcp", l.Addr().String())
	assert.Nil(t, err)
	return tcpConn
}

type fakeRemoteAddrConn struct {
	net.Conn
	remoteAddr net.Addr
}

func (conn fakeRemoteAddrConn) RemoteAddr() net.Addr {
	return conn.remoteAddr
}

func startTestDriverStationServer(t *testing.T, arena *Arena) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	t.Cleanup(
		func() {
			listener.Close()
		},
	)

	go arena.serveDriverStations(listener)
	return listener.Addr().String()
}

func waitForDriverStationConnection(t *testing.T, arena *Arena, station string) *DriverStationConnection {
	t.Helper()

	var dsConn *DriverStationConnection
	if !assert.Eventually(
		t,
		func() bool {
			arena.Do(func() {
				dsConn = arena.AllianceStations[station].DsConn
			})
			return dsConn != nil
		},
		time.Second,
		10*time.Millisecond,
	) {
		return nil
	}

	return dsConn
}

func TestDriverStationTeamIdFromRemoteAddr(t *testing.T) {
	for _, test := range []struct {
		address string
		team    int
		ok      bool
	}{
		{"10.2.54.5:1234", 254, true},
		{"10.0.1.5:1234", 1, true},
		{"10.99.99.21:1234", 9999, true},
		// The field network's own addresses belong to no team, as an address seen through a router that translates
		// them would not; nor does anything outside 10.0.0.0/8.
		{"10.0.100.2:1234", 0, false},
		{"10.12.150.5:1234", 0, false},
		{"192.168.1.20:1234", 0, false},
		{"[::1]:1234", 0, false},
	} {
		address, err := net.ResolveTCPAddr("tcp", test.address)
		if !assert.Nil(t, err, test.address) {
			continue
		}
		team, _, ok := driverStationTeamIdFromRemoteAddr(address)
		assert.Equal(t, test.ok, ok, test.address)
		if test.ok {
			assert.Equal(t, test.team, team, test.address)
		}
	}
}

func TestASilentConnectionDoesNotHoldUpDriverStations(t *testing.T) {
	arena := setupTestArena(t)
	serverAddress := startTestDriverStationServer(t, arena)

	// Something that connects to the driver station port and says nothing.
	silent, err := net.Dial("tcp", serverAddress)
	require.Nil(t, err)
	defer silent.Close()
	time.Sleep(50 * time.Millisecond)

	// A driver station that comes after it is answered at once, not after the silent one's read times out.
	tcpConn, err := net.Dial("tcp", serverAddress)
	require.Nil(t, err)
	defer tcpConn.Close()
	_, _ = tcpConn.Write([]byte{0, 3, 24, 5, 223})
	start := time.Now()
	var dataReceived [5]byte
	_, err = readTaggedTcpPacket(tcpConn, dataReceived[:])
	assert.Nil(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestADriverStationWaitingForItsMatchIsLetGoWhenItIsLoaded(t *testing.T) {
	arena := setupTestArena(t)
	serverAddress := startTestDriverStationServer(t, arena)

	// Team 1503's Driver Station connects before its match is loaded, is told to wait, and keeps the connection open,
	// sending keepalives as a Driver Station does.
	tcpConn, err := net.Dial("tcp", serverAddress)
	require.NoError(t, err)
	defer tcpConn.Close()
	_, err = tcpConn.Write([]byte{0, 3, 24, 5, 223})
	require.NoError(t, err)
	var dataReceived [5]byte
	_, err = readTaggedTcpPacket(tcpConn, dataReceived[:])
	require.NoError(t, err)
	assert.Equal(t, [5]byte{0, 3, 25, 0, 2}, dataReceived)
	_, err = tcpConn.Write([]byte{0, 1, 29})
	require.NoError(t, err)

	// Its match is loaded: the waiting connection is closed, so that the Driver Station connects again.
	arena.Do(func() {
		require.NoError(t, arena.assignTeam(1503, "B2"))
	})
	require.NoError(t, tcpConn.SetReadDeadline(time.Now().Add(2*time.Second)))
	_, err = tcpConn.Read(dataReceived[:])
	// Closed (EOF, or a reset when the keepalive was still unread), not still open until the deadline.
	var netErr net.Error
	if assert.Error(t, err) && errors.As(err, &netErr) {
		assert.False(t, netErr.Timeout(), "the waiting connection was left open")
	}
}
