package fieldctl

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// sourceFor is the address this computer would use to reach another one, or "". It sends nothing.
func sourceFor(ip string) string {
	connection, err := net.Dial("udp4", net.JoinHostPort(ip, "9"))
	if err != nil {
		return ""
	}
	defer connection.Close()
	return connection.LocalAddr().(*net.UDPAddr).IP.String()
}

func powershell(t *testing.T, script string) string {
	t.Helper()
	output, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	require.NoError(t, err, "%s: %s", script, output)
	return strings.TrimSpace(string(output))
}

// The button on a real Windows, on the adapters of a computer that is thrown away: one with a fixed address, as the field
// computer has, and one that gets its address by DHCP.
func TestRobotAddressOnThisComputer(t *testing.T) {
	if os.Getenv("GALAXIA_JOIN_TEST") == "" {
		t.Skip("changes this computer; set GALAXIA_JOIN_TEST=1 on one that is thrown away")
	}
	dhcp := powershell(t, "(Get-NetIPInterface -AddressFamily IPv4 -Dhcp Enabled -ConnectionState Connected | "+
		"Where-Object InterfaceAlias -notlike 'Loopback*' | Select-Object -First 1).InterfaceAlias")
	for _, adapter := range []string{"vEthernet (nat)", dhcp} {
		t.Run(adapter, func(t *testing.T) {
			_, err := net.InterfaceByName(adapter)
			require.NoError(t, err)
			profile := DefaultProfile()
			profile.Adapter = adapter
			real := &RealHardware{Profile: profile}
			addresses := func() []string {
				have, err := real.AdapterAddresses(adapter)
				require.NoError(t, err)
				slices.Sort(have)
				return have
			}
			kept := func() string {
				return powershell(t, "(Get-NetIPAddress -AddressFamily IPv4 -PolicyStore PersistentStore "+
					"-ErrorAction SilentlyContinue | Sort-Object IPAddress).IPAddress -join ' '; exit 0")
			}
			origin := func() string {
				return powershell(t, "(Get-NetIPInterface -AddressFamily IPv4 -InterfaceAlias '"+adapter+"').Dhcp")
			}
			before, keptBefore, originBefore := addresses(), kept(), origin()
			t.Logf("%v, in the settings %q, DHCP %s", before, keptBefore, originBefore)

			const ip = "10.59.87.250"
			require.NoError(t, real.TakeRobotAddress(adapter, ip))
			assert.Contains(t, addresses(), ip+"/24")
			assert.False(t, real.RobotAddressLost(adapter, ip))
			assert.NotContains(t, kept(), ip, "a restart forgets it")
			// Everything else goes on as before. The way to the robot is tried below: nobody is at its address here.
			own := netip.MustParsePrefix(before[0])
			assert.Equal(t, own.Addr().String(), sourceFor(own.Masked().Addr().Next().Next().Next().String()))
			assert.NotEqual(t, ip, sourceFor("192.0.2.1"))

			require.NoError(t, real.DropRobotAddress(t.Context(), adapter, ip, false))
			require.NoError(t, real.DropRobotAddress(t.Context(), adapter, ip, true), "one that is gone is no error")
			assert.Equal(t, before, addresses())
			assert.Equal(t, keptBefore, kept())
			assert.Equal(t, originBefore, origin())
		})
	}

	// A robot that is switched on after the button was pressed: a container at its address, on a network of its own that this
	// computer has no other address on.
	t.Run("a robot", func(t *testing.T) {
		const ip, robot = "10.59.87.250", "10.59.87.2"
		docker := func(arguments ...string) {
			output, err := exec.Command("docker", arguments...).CombinedOutput()
			require.NoError(t, err, "docker %v: %s", arguments, output)
		}
		docker("network", "create", "-d", "nat", "--subnet", "10.59.87.0/24", "--gateway", "10.59.87.1", "robot")
		t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", "robot").Run() })
		adapter := powershell(t, "(Get-NetIPAddress -IPAddress 10.59.87.1).InterfaceAlias")
		real := &RealHardware{Profile: DefaultProfile()}
		require.NoError(t, real.DropRobotAddress(t.Context(), adapter, "10.59.87.1", true))
		require.NoError(t, real.TakeRobotAddress(adapter, ip))
		t.Cleanup(func() { _ = real.DropRobotAddress(context.Background(), adapter, ip, true) })
		look := func(when string) string {
			from := sourceFor(robot)
			t.Logf("%s: to the robot from %s; neighbours: %s", when, from, powershell(t, "(Get-NetNeighbor -IPAddress "+robot+
				" -ErrorAction SilentlyContinue | ForEach-Object { \"$($_.InterfaceAlias) $($_.State)\" }) -join ', '; exit 0"))
			return from
		}
		ask := func() { real.RobotAnswers(t.Context(), ip, net.JoinHostPort(robot, "22")) }
		look("the robot is off")
		ask()
		look("asked while it is off")
		docker("run", "-d", "--name", "robot", "--network", "robot", "--ip", robot,
			"mcr.microsoft.com/windows/nanoserver:ltsc2025", "ping", "-t", "127.0.0.1")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "robot").Run() })
		look("the robot is on")
		// Galaxia connects without choosing an address, and has to go out of this adapter now.
		assert.Eventually(t, func() bool { ask(); return strings.HasPrefix(sourceFor(robot), "10.59.87.") },
			30*time.Second, time.Second)
		look("asked again")
		t.Log(powershell(t, "Get-NetIPAddress -AddressFamily IPv4 | Format-Table IPAddress, InterfaceAlias, AddressState | "+
			"Out-String -Width 200"))
	})

	t.Run("typed by hand", func(t *testing.T) {
		const adapter, ip = "vEthernet (nat)", "10.59.87.250"
		real := &RealHardware{Profile: DefaultProfile()}
		output, err := exec.Command("netsh", "interface", "ipv4", "add", "address", adapter, ip, "255.255.255.0").CombinedOutput()
		require.NoError(t, err, "%s", output)
		require.Eventually(t, func() bool { return real.adapterHas(adapter, ip) }, 20*time.Second, 200*time.Millisecond)
		require.NoError(t, real.DropRobotAddress(t.Context(), adapter, ip, true))
		assert.False(t, real.adapterHas(adapter, ip))
		assert.NotContains(t, powershell(t, "(Get-NetIPAddress -PolicyStore PersistentStore -ErrorAction "+
			"SilentlyContinue).IPAddress -join ' '; exit 0"), ip, "it does not come back with a restart")
	})
}
