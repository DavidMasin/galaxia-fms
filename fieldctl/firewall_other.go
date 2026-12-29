//go:build !windows

package fieldctl

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// Away from Windows the firewall is left to the system; the checks take it as open.
func (real *RealHardware) FirewallOpen(ctx context.Context) (bool, error) {
	return true, nil
}

func (real *RealHardware) OpenFirewall(ctx context.Context) error {
	return nil
}

func openDnsFirewall(ctx context.Context) error {
	return nil
}

func (real *RealHardware) SetAccessFirewall(ctx context.Context, on bool) error {
	return nil
}

func (real *RealHardware) OpenJoinFirewall(ctx context.Context) error {
	return nil
}

func (real *RealHardware) Forwarding() bool {
	data, _ := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	return strings.TrimSpace(string(data)) == "1"
}

func (real *RealHardware) SetExtraAddress(ctx context.Context, adapter, ip string, on bool) error {
	verb := "del"
	if on {
		verb = "add"
	}
	output, err := runQuiet(ctx, "ip", "address", verb, ip+"/24", "dev", adapter)
	if err != nil && real.adapterHas(adapter, ip) != on {
		return fmt.Errorf("ip address: %s", output)
	}
	return nil
}
