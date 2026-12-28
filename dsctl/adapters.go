package dsctl

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// Adapter is one of this computer's network adapters, as the driver station's checks need it.
type Adapter struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Windows' own number for it, which its settings are changed by.
	Index int `json:"index"`
	// A cable goes into it (not Wi-Fi, nor one a program made), and the other end of the cable is on.
	Cable   bool `json:"cable"`
	Plugged bool `json:"plugged"`
	// It asks the network for its address (DHCP). Only Windows says; Fixed is false where it is not known.
	Fixed bool `json:"fixed"`
	// IPv4 only: "10.0.100.20/24".
	Addresses []string `json:"addresses"`
	Gateway   string   `json:"gateway"`
	Dns       []string `json:"dns"`
}

// FixedAddress is an adapter's settings typed in by hand, kept so that they can be put back after the adapter has
// been set to get its address by itself.
type FixedAddress struct {
	Adapter   string   `yaml:"adapter" json:"adapter"`
	Addresses []string `yaml:"addresses" json:"addresses"`
	Gateway   string   `yaml:"gateway,omitempty" json:"gateway"`
	Dns       []string `yaml:"dns,omitempty" json:"dns"`
}

var errNoAddresses = errors.New("there are no addresses to put back")

// splitAddress reads "10.0.100.20/24" as an address and its mask in dots. Whatever is not an IPv4 address with a
// mask is refused, since both end up on a command line.
func splitAddress(text string) (ip, mask string, err error) {
	address, network, err := net.ParseCIDR(text)
	if err != nil || address.To4() == nil {
		return "", "", fmt.Errorf("%q is not an address with its mask", text)
	}
	return address.String(), net.IP(network.Mask).String(), nil
}

// The netsh commands of each change, for the adapter with an index. Windows numbers adapters, so that no name, which
// may hold anything, reaches a command line.

func automaticAddressCommands(index int) []string {
	return []string{
		fmt.Sprintf("interface ipv4 set interface interface=%d dhcpstaticipcoexistence=disabled", index),
		fmt.Sprintf("interface ipv4 set address name=%d source=dhcp", index),
		fmt.Sprintf("interface ipv4 set dnsservers name=%d source=dhcp", index),
	}
}

func fixedAddressCommands(index int, fixed FixedAddress) ([]string, error) {
	if len(fixed.Addresses) == 0 {
		return nil, errNoAddresses
	}
	var commands []string
	for i, address := range fixed.Addresses {
		ip, mask, err := splitAddress(address)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			commands = append(commands, fmt.Sprintf("interface ipv4 add address name=%d address=%s mask=%s", index, ip,
				mask))
			continue
		}
		gateway := "none"
		if parsed := net.ParseIP(fixed.Gateway); parsed != nil && parsed.To4() != nil {
			gateway = parsed.String()
		}
		commands = append(commands, fmt.Sprintf("interface ipv4 set address name=%d source=static address=%s mask=%s "+
			"gateway=%s", index, ip, mask, gateway))
	}
	first := true
	for _, server := range fixed.Dns {
		parsed := net.ParseIP(server)
		if parsed == nil || parsed.To4() == nil {
			continue
		}
		if first {
			commands = append(commands, fmt.Sprintf("interface ipv4 set dnsservers name=%d source=static address=%s "+
				"validate=no", index, parsed))
		} else {
			commands = append(commands, fmt.Sprintf("interface ipv4 add dnsservers name=%d address=%s validate=no",
				index, parsed))
		}
		first = false
	}
	return commands, nil
}

// addAddressCommands gives the adapter one more address and leaves the ones it has, the network's own included.
func addAddressCommands(index int, address string, fixed bool) ([]string, error) {
	ip, mask, err := splitAddress(address)
	if err != nil {
		return nil, err
	}
	var commands []string
	if !fixed {
		commands = append(commands, fmt.Sprintf("interface ipv4 set interface interface=%d "+
			"dhcpstaticipcoexistence=enabled", index))
	}
	return append(commands, fmt.Sprintf("interface ipv4 add address name=%d address=%s mask=%s", index, ip, mask)), nil
}

// SetAutomaticAddress has the adapter ask the network for its address. Windows asks the person to allow it.
func SetAutomaticAddress(adapter Adapter) error {
	return runNetsh(automaticAddressCommands(adapter.Index))
}

// SetFixedAddress gives the adapter addresses typed in before.
func SetFixedAddress(adapter Adapter, fixed FixedAddress) error {
	commands, err := fixedAddressCommands(adapter.Index, fixed)
	if err != nil {
		return err
	}
	return runNetsh(commands)
}

// AddAddress gives the adapter one more address.
func AddAddress(adapter Adapter, address string) error {
	commands, err := addAddressCommands(adapter.Index, address, adapter.Fixed)
	if err != nil {
		return err
	}
	return runNetsh(commands)
}

// The makers of adapters no cable goes into, as Windows describes them.
var notCableDescriptions = []string{"virtual", "hyper-v", "vmware", "tap-", "wintun", "wireguard", "tailscale", "vpn",
	"bluetooth", "loopback", "npcap", "wi-fi", "wireless", "ndis"}

func cableDescription(description string) bool {
	description = strings.ToLower(description)
	for _, part := range notCableDescriptions {
		// A phone sharing its internet over USB is "Remote NDIS", which is no field cable either.
		if strings.Contains(description, part) {
			return false
		}
	}
	return true
}
