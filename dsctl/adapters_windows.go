package dsctl

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"path/filepath"
	"strings"
	"unsafe"
)

const (
	ifTypeEthernet   = 6
	adapterDhcpFlag  = 0x4 // IP_ADAPTER_DHCP_ENABLED
	ifOperStatusUp   = 1
	maxAdaptersBytes = 1 << 20
)

// Adapters lists this computer's network adapters.
func Adapters() ([]Adapter, error) {
	size := uint32(16 << 10)
	var buffer []byte
	for {
		buffer = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS|
			windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST, 0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0])), &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || size > maxAdaptersBytes {
			return nil, fmt.Errorf("Windows does not list its network adapters: %w", err)
		}
	}
	if size == 0 {
		return nil, nil
	}
	var adapters []Adapter
	for entry := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0])); entry != nil; entry = entry.Next {
		if entry.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		description := windows.UTF16PtrToString(entry.Description)
		adapter := Adapter{Name: windows.UTF16PtrToString(entry.FriendlyName), Description: description,
			Index: int(entry.IfIndex), Plugged: entry.OperStatus == ifOperStatusUp,
			Cable: entry.IfType == ifTypeEthernet && cableDescription(description),
			Fixed: entry.Flags&adapterDhcpFlag == 0}
		for unicast := entry.FirstUnicastAddress; unicast != nil; unicast = unicast.Next {
			if ip := unicast.Address.IP().To4(); ip != nil {
				adapter.Addresses = append(adapter.Addresses, fmt.Sprintf("%s/%d", ip, unicast.OnLinkPrefixLength))
			}
		}
		for gateway := entry.FirstGatewayAddress; gateway != nil && adapter.Gateway == ""; gateway = gateway.Next {
			if ip := gateway.Address.IP().To4(); ip != nil {
				adapter.Gateway = ip.String()
			}
		}
		for server := entry.FirstDnsServerAddress; server != nil; server = server.Next {
			if ip := server.Address.IP().To4(); ip != nil {
				adapter.Dns = append(adapter.Dns, net.IP(ip).String())
			}
		}
		adapters = append(adapters, adapter)
	}
	return adapters, nil
}

// runNetsh runs the commands one after the other as an administrator: Windows asks the person first. It does not
// say how they went, so whoever asked looks at the adapter afterwards.
func runNetsh(commands []string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	netsh := filepath.Join(system, "netsh.exe")
	lines := make([]string, len(commands))
	for i, command := range commands {
		lines[i] = netsh + " " + command
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(filepath.Join(system, "cmd.exe"))
	arguments, err := windows.UTF16PtrFromString("/c " + strings.Join(lines, " & "))
	if err != nil {
		return err
	}
	if err = windows.ShellExecute(0, verb, file, arguments, nil, windows.SW_HIDE); err != nil {
		return fmt.Errorf("Windows did not allow the change (press Yes when it asks): %w", err)
	}
	return nil
}
