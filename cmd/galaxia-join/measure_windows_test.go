package main

import (
	"encoding/hex"
	"fmt"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// TestMeasureDuplicates only measures how Windows sees that somebody has an address; it goes again with the fix.
func TestMeasureDuplicates(t *testing.T) {
	onlyThrownAway(t)
	helper := windows.NewLazySystemDLL("iphlpapi.dll")
	call := func(name string, entry *windows.MibUnicastIpAddressRow) windows.Errno {
		code, _, _ := helper.NewProc(name).Call(uintptr(unsafe.Pointer(entry)))
		return windows.Errno(code)
	}
	row := func(index int, address netip.Addr, bits int) *windows.MibUnicastIpAddressRow {
		var entry windows.MibUnicastIpAddressRow
		_ = call("InitializeUnicastIpAddressEntry", &entry)
		entry.InterfaceIndex, entry.InterfaceLuid = uint32(index), 0
		inet := (*windows.RawSockaddrInet4)(unsafe.Pointer(&entry.Address))
		inet.Family, inet.Addr = windows.AF_INET, address.As4()
		entry.OnLinkPrefixLength = uint8(bits)
		return &entry
	}
	begin := time.Now()
	say := func(format string, values ...any) {
		t.Log(fmt.Sprintf("%6.2f ", time.Since(begin).Seconds()) + fmt.Sprintf(format, values...))
	}
	add := func(what string, index int, address netip.Addr, bits int) {
		start := time.Now()
		entry := row(index, address, bits)
		entry.SkipAsSource = 0
		line := fmt.Sprintf("create %v:", call("CreateUnicastIpAddressEntry", entry))
		last := int32(-1)
		for time.Since(start) < 4500*time.Millisecond {
			now := row(index, address, bits)
			state := int32(-2)
			if err := windows.GetUnicastIpAddressEntry(now); err == nil {
				state = int32(now.DadState)
			}
			if state != last {
				line += fmt.Sprintf(" %.2fs=%d", time.Since(start).Seconds(), state)
				last = state
			}
			time.Sleep(20 * time.Millisecond)
		}
		_ = call("DeleteUnicastIpAddressEntry", row(index, address, bits))
		say("ADD %s %s", what, line)
	}
	// MIB_IPNET_ROW2: the address (28 bytes), index (4), LUID (8), physical address (32), its length (4), state (4), ...
	ask := func(what string, index int, address netip.Addr, source netip.Addr) {
		var entry [88]byte
		as4 := address.As4()
		entry[0] = windows.AF_INET
		copy(entry[4:], as4[:])
		*(*uint32)(unsafe.Pointer(&entry[28])) = uint32(index)
		var from [28]byte
		from[0] = windows.AF_INET
		fromPointer := uintptr(0)
		if source.IsValid() {
			as4 = source.As4()
			copy(from[4:], as4[:])
			fromPointer = uintptr(unsafe.Pointer(&from))
		}
		start := time.Now()
		code, _, _ := helper.NewProc("ResolveIpNetEntry2").Call(uintptr(unsafe.Pointer(&entry)), fromPointer)
		length := *(*uint32)(unsafe.Pointer(&entry[72]))
		say("ASK %s: %v, %s, state %d, %.2fs", what, windows.Errno(code), hex.EncodeToString(entry[40:40+min(length, 8)]),
			*(*uint32)(unsafe.Pointer(&entry[76])), time.Since(start).Seconds())
	}

	container := do(t, "docker", "run", "-d", "--user", "ContainerAdministrator", "mcr.microsoft.com/windows/nanoserver:ltsc2025",
		"ping", "-t", "127.0.0.1")
	container = container[strings.LastIndex(container, "\n")+1:]
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() })
	begin = time.Now()
	taken := netip.MustParseAddr(do(t, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", container))
	gateway := do(t, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}", container)
	inside := func() string {
		output, _ := exec.Command("docker", "exec", container, "ipconfig", "/all").CombinedOutput()
		found := ""
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, "IPv4 Address") {
				found += strings.TrimSpace(line[strings.Index(line, ":")+1:]) + " "
			}
		}
		return found
	}
	var index int
	all, err := net.Interfaces()
	require.NoError(t, err)
	for _, one := range all {
		for _, address := range addressesOf(t, &one) {
			if strings.HasPrefix(address, gateway+"/") {
				index = one.Index
			}
		}
	}
	own := netip.MustParseAddr(gateway)
	hand, free := netip.MustParseAddr("10.59.87.230"), netip.MustParseAddr("10.59.87.231")
	for i := range 4 {
		say("inside: %s", inside())
		add(fmt.Sprint("taken ", i), index, taken, 20)
	}
	output, err := exec.Command("docker", "exec", container, "netsh", "interface", "ipv4", "show", "interfaces").CombinedOutput()
	say("netsh inside: %v %s", err, output)
	output, err = exec.Command("docker", "exec", container, "netsh", "interface", "ipv4", "add", "address", "vEthernet (Ethernet)",
		hand.String(), "255.255.255.0").CombinedOutput()
	say("by hand: %v %s", err, output)
	time.Sleep(4 * time.Second)
	say("inside: %s", inside())
	for i := range 3 {
		ask(fmt.Sprint("taken ", i), index, taken, netip.Addr{})
		ask("by hand", index, hand, netip.Addr{})
		ask("by hand from own", index, hand, own)
		ask("free", index, free, netip.Addr{})
		add("by hand", index, hand, 24)
		add("free", index, free, 24)
		add("taken again", index, taken, 20)
	}
	for _, one := range all {
		if one.Index != index && one.Flags&net.FlagLoopback == 0 && one.Flags&net.FlagUp != 0 {
			ask("free on "+one.Name, one.Index, free, netip.Addr{})
			add("free on "+one.Name, one.Index, free, 24)
		}
	}
}
