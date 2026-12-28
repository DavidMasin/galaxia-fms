package main

import (
	"bufio"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"testing"
)

func TestOnlyRobotsMayAsk(t *testing.T) {
	for address, want := range map[string]bool{
		"10.0.100.80": true, "10.0.100.82": true, "10.0.100.98": true, "::ffff:10.0.100.82": true,
		"10.0.100.79": false, "10.0.100.99": false, "10.0.100.20": false, "10.59.87.2": false, "127.0.0.1": false,
	} {
		assert.Equal(t, want, isRobot(netip.MustParseAddr(address)), address)
	}
}

func TestOnlyTailscaleIsPassedOn(t *testing.T) {
	relay := relay{allowed: ".tailscale.com"}
	for target, want := range map[string]bool{
		"controlplane.tailscale.com:443": true, "derp4.Tailscale.com:443": true,
		"controlplane.tailscale.com:22": false, "example.com:443": false, "nottailscale.com:443": false,
		"tailscale.com.example.com:443": false, "192.200.0.101:443": false, "controlplane.tailscale.com": false,
	} {
		assert.Equal(t, want, relay.allows(target), target)
	}
}

func TestRelayPassesBothWays(t *testing.T) {
	server, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	go func() {
		for {
			connection, err := server.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(connection, connection) }()
		}
	}()
	var stranger atomic.Bool
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	relay := &relay{
		robot: func(netip.Addr) bool { return !stranger.Load() }, allowed: ".tailscale.com",
		dial: func(string) (net.Conn, error) { return net.Dial("tcp4", server.Addr().String()) },
	}
	go func() { _ = relay.serve(listener) }()
	ask := func(target string) (net.Conn, *bufio.Reader, int) {
		connection, err := net.Dial("tcp4", listener.Addr().String())
		require.NoError(t, err)
		t.Cleanup(func() { connection.Close() })
		// The first bytes for the server can come right behind the request.
		fmt.Fprintf(connection, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\nhello", target, target)
		reader := bufio.NewReader(connection)
		response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
		if err != nil {
			return connection, reader, 0
		}
		return connection, reader, response.StatusCode
	}

	_, reader, status := ask("controlplane.tailscale.com:443")
	require.Equal(t, http.StatusOK, status)
	answer := make([]byte, 5)
	_, err = io.ReadFull(reader, answer)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(answer))

	_, _, status = ask("example.com:443")
	assert.Equal(t, http.StatusForbidden, status)
	stranger.Store(true)
	_, _, status = ask("controlplane.tailscale.com:443")
	assert.Zero(t, status, "anybody else gets no answer")
}
