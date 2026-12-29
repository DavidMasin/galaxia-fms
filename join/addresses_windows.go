package join

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"net/netip"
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

// Add gives the adapter the address, and waits until Windows has asked the network whether somebody has it.
func (WindowsAddresses) Add(adapter net.Interface, address netip.Prefix) error {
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

// Remove takes the address off again.
func (WindowsAddresses) Remove(adapter net.Interface, address netip.Prefix) error {
	code, _, _ := deleteAddress.Call(uintptr(unsafe.Pointer(row(adapter, address))))
	if errno := windows.Errno(code); errno != 0 && errno != windows.ERROR_NOT_FOUND {
		return fmt.Errorf("Windows: %w", errno)
	}
	return nil
}
