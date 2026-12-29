//go:build !windows

package join

import (
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strings"
)

// LinuxAddresses is for trying the program on a played network. It does not look for another computer with the address.
type LinuxAddresses struct{}

// NewAddresses is this system's.
func NewAddresses() Addresses { return LinuxAddresses{} }

func ip(arguments ...string) error {
	if output, err := exec.Command("ip", arguments...).CombinedOutput(); err != nil {
		return fmt.Errorf("ip: %s (%w)", strings.TrimSpace(string(output)), err)
	}
	return nil
}

func (LinuxAddresses) Add(adapter net.Interface, address netip.Prefix) error {
	return ip("address", "add", address.String(), "dev", adapter.Name)
}

func (LinuxAddresses) Lost(net.Interface, netip.Prefix) bool { return false }

func (LinuxAddresses) Remove(adapter net.Interface, address netip.Prefix) error {
	return ip("address", "del", address.String(), "dev", adapter.Name)
}
