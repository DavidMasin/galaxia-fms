package join

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"net/netip"
	"slices"
	"time"
	"unsafe"
)

// WindowsAddresses changes addresses through Windows' own calls and not netsh, which would take the adapter off DHCP. An
// address made this way is in no setting: a restart, or the adapter going away, forgets it.
type WindowsAddresses struct{}

// NewAddresses is this system's.
func NewAddresses() Addresses { return WindowsAddresses{} }

var (
	ipHelper       = windows.NewLazySystemDLL("iphlpapi.dll")
	initializeRow  = ipHelper.NewProc("InitializeUnicastIpAddressEntry")
	createAddress  = ipHelper.NewProc("CreateUnicastIpAddressEntry")
	deleteAddress  = ipHelper.NewProc("DeleteUnicastIpAddressEntry")
	resolveAddress = ipHelper.NewProc("ResolveIpNetEntry2")
	duplicateWait  = 6 * time.Second
	errNotFinished = errors.New("Windows did not finish checking the address")
)

// Windows' words for how far its own check for a duplicate has come (NL_DAD_STATE).
const (
	stateDuplicate = 2
	statePreferred = 4
)

func row(adapter net.Interface, address netip.Prefix) *windows.MibUnicastIpAddressRow {
	var entry windows.MibUnicastIpAddressRow
	_, _, _ = initializeRow.Call(uintptr(unsafe.Pointer(&entry)))
	entry.InterfaceIndex = uint32(adapter.Index)
	entry.InterfaceLuid = 0
	inet := (*windows.RawSockaddrInet4)(unsafe.Pointer(&entry.Address))
	inet.Family, inet.Addr = windows.AF_INET, address.Addr().As4()
	entry.OnLinkPrefixLength = uint8(address.Bits())
	return &entry
}

// whoHas asks the adapter's network who has an address, and returns the hardware address of the one that answers, or "".
// That needs no address of this computer there. Windows waits three seconds for an answer.
func whoHas(adapter net.Interface, address netip.Addr) string {
	// MIB_IPNET_ROW2, which golang.org/x/sys does not have: Windows fills in the hardware address.
	var entry struct {
		Address        [28]byte
		InterfaceIndex uint32
		InterfaceLuid  uint64
		Physical       [32]byte
		PhysicalLength uint32
		State          uint32
		Flags          uint32
		Reachable      uint32
	}
	inet := (*windows.RawSockaddrInet4)(unsafe.Pointer(&entry.Address))
	inet.Family, inet.Addr = windows.AF_INET, address.As4()
	entry.InterfaceIndex = uint32(adapter.Index)
	if code, _, _ := resolveAddress.Call(uintptr(unsafe.Pointer(&entry)), 0); code != 0 {
		return ""
	}
	return net.HardwareAddr(entry.Physical[:min(entry.PhysicalLength, 32)]).String()
}

// An address for examples (RFC 5737), which no computer has.
var nobody = netip.MustParseAddr("192.0.2.1")

// Add gives the adapter the address, unless another computer has it. Windows asks the network by itself, but it can miss a
// computer that has only just come up, and that one then loses its address. So this asks first, and Windows after it.
func (WindowsAddresses) Add(adapter net.Interface, address netip.Prefix) error {
	if !there(adapter, address) {
		// Some routers answer for every address there is. Those say nothing about this one.
		if owner := whoHas(adapter, address.Addr()); owner != "" && owner != whoHas(adapter, nobody) {
			return ErrTaken
		}
	}
	entry := row(adapter, address)
	entry.SkipAsSource = 0
	code, _, _ := createAddress.Call(uintptr(unsafe.Pointer(entry)))
	if errno := windows.Errno(code); errno != 0 && errno != windows.ERROR_OBJECT_ALREADY_EXISTS {
		return fmt.Errorf("Windows: %w", errno)
	}
	for deadline := time.Now().Add(duplicateWait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		now := row(adapter, address)
		if err := windows.GetUnicastIpAddressEntry(now); err != nil {
			continue
		}
		switch now.DadState {
		case statePreferred:
			return nil
		case stateDuplicate:
			return errors.Join(ErrTaken, WindowsAddresses{}.Remove(adapter, address))
		}
	}
	return errors.Join(errNotFinished, WindowsAddresses{}.Remove(adapter, address))
}

// Lost asks Windows how the address stands now. Two computers that take one in the same moment both get it at first, and
// one of them loses it when it hears of the other; it stays in the list of addresses then, and does nothing.
func (WindowsAddresses) Lost(adapter net.Interface, address netip.Prefix) bool {
	now := row(adapter, address)
	return windows.GetUnicastIpAddressEntry(now) == nil && now.DadState == stateDuplicate
}

// Remove takes the address off again. One that is not there, as after a restart, is no error: Windows has more than one
// word for that, so it is asked whether the address is there.
func (WindowsAddresses) Remove(adapter net.Interface, address netip.Prefix) error {
	code, _, _ := deleteAddress.Call(uintptr(unsafe.Pointer(row(adapter, address))))
	if errno := windows.Errno(code); errno != 0 && there(adapter, address) {
		return fmt.Errorf("Windows: %w", errno)
	}
	return nil
}

func there(adapter net.Interface, address netip.Prefix) bool {
	addresses, err := adapter.Addrs()
	if err != nil {
		// Unless the whole adapter is gone, and the address with it, nobody can say.
		_, err = net.InterfaceByIndex(adapter.Index)
		return err == nil
	}
	return slices.ContainsFunc(addresses, func(one net.Addr) bool {
		prefix, err := netip.ParsePrefix(one.String())
		return err == nil && prefix.Addr() == address.Addr()
	})
}
