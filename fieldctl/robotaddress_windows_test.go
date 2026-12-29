package fieldctl

import (
	"github.com/DavidMasin/galaxia-fms/join"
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
			began := time.Now()
			if err = real.TakeRobotAddress(adapter, ip); err != nil {
				// What Windows made of it, with the address on once more and more time.
				device, prefix, _ := robotAddressOn(adapter, ip)
				again := join.NewAddresses().Add(*device, prefix)
				for second := range 4 {
					t.Logf("%d: added again: %v, to the robot from %s\n%s", second, again, sourceFor("10.59.87.2"), powershell(t,
						"Get-NetAdapter | Format-Table Name, ifIndex, Status, MediaConnectionState | Out-String -Width 200; "+
							"Get-NetIPAddress -AddressFamily IPv4 | Format-Table IPAddress, PrefixLength, ifIndex, AddressState, SkipAsSource | Out-String -Width 200; "+
							"Get-NetRoute -AddressFamily IPv4 | Format-Table DestinationPrefix, NextHop, ifIndex, RouteMetric, InterfaceMetric, State | Out-String -Width 200; "+
							"Find-NetRoute -RemoteIPAddress 10.59.87.2 -ErrorAction SilentlyContinue | Out-String -Width 200; exit 0"))
					time.Sleep(5 * time.Second)
				}
				_ = join.NewAddresses().Remove(*device, prefix)
			}
			require.NoError(t, err)
			t.Logf("on after %v", time.Since(began).Round(10*time.Millisecond))
			assert.Contains(t, addresses(), ip+"/24")
			assert.False(t, real.RobotAddressLost(adapter, ip))
			assert.NotContains(t, kept(), ip, "a restart forgets it")
			// Galaxia connects without choosing an address, and Windows has to choose this one for the robot, and the
			// computer's own for everything else.
			assert.Equal(t, ip, sourceFor("10.59.87.2"))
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
