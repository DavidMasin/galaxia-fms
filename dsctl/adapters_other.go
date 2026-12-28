//go:build !windows

package dsctl

import (
	"errors"
	"net"
	"strings"
)

// Adapters lists this computer's network adapters. Away from Windows, whether an address is fixed is not known.
func Adapters() ([]Adapter, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var adapters []Adapter
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		adapter := Adapter{Name: iface.Name, Index: iface.Index, Plugged: iface.Flags&net.FlagRunning != 0,
			Cable: strings.HasPrefix(iface.Name, "e") && len(iface.HardwareAddr) > 0}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil {
				adapter.Addresses = append(adapter.Addresses, network.String())
			}
		}
		adapters = append(adapters, adapter)
	}
	return adapters, nil
}

func runNetsh(commands []string) error {
	return errors.New("this computer's address is only set on Windows; set it by hand here")
}
