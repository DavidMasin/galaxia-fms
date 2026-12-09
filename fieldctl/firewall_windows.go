package fieldctl

import (
	"context"
	"fmt"
	"strings"
)

// The inbound rules the field needs, by the name they are made with: Galaxia's pages and API, driver stations,
// field devices, and this app.
var firewallRules = []struct{ name, protocol, ports string }{
	{"Galaxia FMS (web, devices)", "TCP", "8080,8083,1883,8770,1750"},
	{"Galaxia FMS (driver stations, beacon)", "UDP", "1160,8771"},
}

func (real *RealHardware) FirewallOpen(ctx context.Context) (bool, error) {
	for _, rule := range firewallRules {
		// Quietly: the app has no console, so each netsh would flash one up, and the checks run often.
		output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "show", "rule", "name="+rule.name)
		if err != nil || !strings.Contains(output, rule.ports) {
			return false, nil
		}
	}
	return true, nil
}

func (real *RealHardware) OpenFirewall(ctx context.Context) error {
	for _, rule := range firewallRules {
		_, _ = runQuiet(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+rule.name)
		output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "add", "rule", "name="+rule.name,
			"dir=in", "action=allow", "protocol="+rule.protocol, "localport="+rule.ports, "profile=any")
		if err != nil {
			return fmt.Errorf("netsh: %s (%v)", output, err)
		}
	}
	return nil
}

// openDnsFirewall lets the field network's phones ask this computer for names (dns.go), and nobody else.
func openDnsFirewall(ctx context.Context) error {
	const name = "Galaxia FMS (field Wi-Fi name lookups)"
	_, _ = runQuiet(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+name)
	output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "add", "rule", "name="+name, "dir=in",
		"action=allow", "protocol=UDP", "localport=53", "remoteip=localsubnet", "profile=any")
	if err != nil {
		return fmt.Errorf("netsh: %s (%v)", output, err)
	}
	return nil
}
