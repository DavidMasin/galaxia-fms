package fieldctl

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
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
		if err != nil || !firewallRuleHasPorts(output, rule.ports) {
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

// The rules of access by login: the sign-in page (and the secure port, which only turns browsers away quickly), name
// lookups, the robot's ports on the address it has on the field network, and the robot keys' tunnel.
const (
	accessTcpRule = "Galaxia FMS (sign-in and robot, TCP)"
	accessUdpRule = "Galaxia FMS (sign-in and robot, UDP)"
)

func (real *RealHardware) SetAccessFirewall(ctx context.Context, on bool) error {
	for _, rule := range []struct{ name, protocol, ports string }{
		{accessTcpRule, "TCP", "80,443," + robotPortList()},
		{accessUdpRule, "UDP", fmt.Sprintf("53,%d", robotTunnelPort)},
	} {
		_, _ = runQuiet(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+rule.name)
		if !on {
			continue
		}
		output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "add", "rule", "name="+rule.name, "dir=in",
			"action=allow", "protocol="+rule.protocol, "localport="+rule.ports, "remoteip=localsubnet", "profile=any",
			"program="+ownProgram())
		if err != nil {
			return fmt.Errorf("netsh: %s (%v)", output, err)
		}
	}
	return nil
}

// OpenJoinFirewall lets the field's network come to the door of the page for new computers and ask for its name
// (joinname.go).
func (real *RealHardware) OpenJoinFirewall(ctx context.Context) error {
	for _, rule := range []struct{ name, protocol, ports string }{
		{"Galaxia FMS (join.local, TCP)", "TCP", "80,443"},
		{"Galaxia FMS (join.local, UDP)", "UDP", "5353"},
	} {
		_, _ = runQuiet(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+rule.name)
		output, err := runQuiet(ctx, "netsh", "advfirewall", "firewall", "add", "rule", "name="+rule.name, "dir=in",
			"action=allow", "protocol="+rule.protocol, "localport="+rule.ports, "remoteip=localsubnet", "profile=any",
			"program="+ownProgram())
		if err != nil {
			return fmt.Errorf("netsh: %s (%v)", output, err)
		}
	}
	return nil
}

func ownProgram() string {
	path, err := os.Executable()
	if err != nil {
		return "any"
	}
	return path
}

// Forwarding says whether Windows is set to pass traffic between this computer's networks.
func (real *RealHardware) Forwarding() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`,
		registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("IPEnableRouter")
	return err == nil && value != 0
}

// SetExtraAddress adds or removes an address that Windows never sends from by itself, and that a restart forgets.
func (real *RealHardware) SetExtraAddress(ctx context.Context, adapter, ip string, on bool) error {
	arguments := []string{"interface", "ipv4", "delete", "address", "name=" + adapter, "address=" + ip, "store=active"}
	if on {
		arguments = []string{"interface", "ipv4", "add", "address", "name=" + adapter, "address=" + ip,
			"mask=255.255.255.0", "store=active", "skipassource=true"}
	}
	output, err := runQuiet(ctx, "netsh", arguments...)
	if err != nil && real.adapterHas(adapter, ip) != on {
		return fmt.Errorf("netsh: %s", output)
	}
	return nil
}
