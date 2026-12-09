//go:build !windows

package fieldctl

import "context"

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
