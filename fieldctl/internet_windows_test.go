package fieldctl

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
)

// The internet turned on twice and off twice with the real netsh, on a computer that is thrown away. Two networks that
// exist only in documentation stand in for the internet's halves, so that the computer keeps its own internet.
func TestInternetOnThisComputer(t *testing.T) {
	if os.Getenv("GALAXIA_JOIN_TEST") == "" {
		t.Skip("changes this computer; set GALAXIA_JOIN_TEST=1 on one that is thrown away")
	}
	const adapter = "vEthernet (nat)"
	halves := []string{"198.51.100.0/24", "203.0.113.0/24"}
	own := powershell(t, "(Get-NetIPAddress -AddressFamily IPv4 -InterfaceAlias '"+adapter+"' | "+
		"Select-Object -First 1).IPAddress")
	network := own[:strings.LastIndex(own, ".")+1]
	routing := InternetRouting{Adapter: adapter, Gateway: network + "250", Router: network + "251"}
	servers := func() string {
		return powershell(t, "(Get-DnsClientServerAddress -AddressFamily IPv4 -InterfaceAlias '"+adapter+
			"').ServerAddresses -join ' '")
	}
	routes := func() string {
		return powershell(t, "(Get-NetRoute -PolicyStore ActiveStore -InterfaceAlias '"+adapter+"' | Where-Object NextHop "+
			"-in '"+routing.Gateway+"','"+routing.Router+"' | Sort-Object DestinationPrefix | "+
			"ForEach-Object { $_.DestinationPrefix + '>' + $_.NextHop }) -join ' '; exit 0")
	}
	pin := "10.0.0.0/8>" + routing.Gateway
	t.Cleanup(func() {
		_ = setInternetWindows(context.Background(), runQuiet, halves, routing, false)
		_, _ = runQuiet(context.Background(), "netsh", "interface", "ipv4", "delete", "route", "prefix=10.0.0.0/8",
			"interface="+adapter, "nexthop="+routing.Gateway)
	})

	// As the field computer was: a name server of its own, and the router on the list from the last time.
	for _, server := range []string{"192.0.2.53", routing.Router} {
		output, err := runQuiet(t.Context(), "netsh", "interface", "ipv4", "add", "dnsservers", "name="+adapter,
			"address="+server, "validate=no")
		require.NoError(t, err, output)
	}
	output, err := runQuiet(t.Context(), "netsh", "interface", "ipv4", "add", "dnsservers", "name="+adapter,
		"address="+routing.Router, "index=1", "validate=no")
	t.Logf("Windows about a name server that is there: %q, %v", output, err)
	require.Error(t, err)

	for range 2 {
		require.NoError(t, setInternetWindows(t.Context(), runQuiet, halves, routing, true))
		assert.Equal(t, routing.Router+" 192.0.2.53", servers())
		assert.Equal(t, pin+" "+halves[0]+">"+routing.Router+" "+halves[1]+">"+routing.Router, routes())
	}
	// A Windows in another language: its words for "already there" are not known, and "set" says it instead.
	foreign := func(ctx context.Context, name string, args ...string) (string, error) {
		output, err := runQuiet(ctx, name, args...)
		if err != nil {
			output = "?"
		}
		return output, err
	}
	require.NoError(t, setInternetWindows(t.Context(), foreign, halves, routing, true))
	for range 2 {
		require.NoError(t, setInternetWindows(t.Context(), runQuiet, halves, routing, false))
		assert.Equal(t, "192.0.2.53", servers())
		assert.Equal(t, pin, routes())
	}
}
