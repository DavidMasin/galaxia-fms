package join

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"log"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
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
	setInterface   = ipHelper.NewProc("SetIpInterfaceEntry")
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

// whoAnswers is whoHas for isTaken. Windows passes on one answer only, so behind a router that answers for every address a
// computer that has this one may stay unseen here.
func whoAnswers(adapter net.Interface, address netip.Addr) []string {
	if mac := whoHas(adapter, address); mac != "" {
		return []string{mac}
	}
	return nil
}

// leftOff is for as long as this program runs, and a restart of the computer, which ends that, switches the check on again.
var leftOff atomic.Bool

// Add gives the adapter the address, unless another computer has it. Windows asks the network by itself, but it can miss a
// computer that has only just come up, and that one then loses its address. So this asks first, and Windows after it.
func (WindowsAddresses) Add(adapter net.Interface, address netip.Prefix) error {
	everybody := false
	if !there(adapter, address) {
		var taken bool
		if taken, everybody = isTaken(address.Addr(), func(asked netip.Addr) []string {
			return whoAnswers(adapter, asked)
		}); taken {
			return ErrTaken
		}
	}
	err := add(adapter, address)
	if !everybody || !errors.Is(err, ErrTaken) {
		return err
	}
	// Windows heard the router that answers for every address, and takes that for another computer. Its check is left out
	// for this one address, and is on again right after it.
	log.Printf("Something on %s answers for every address, so Windows' own check for %s is left out", adapter.Name, address)
	before, err := checksForDuplicates(adapter, 0)
	if err != nil {
		return fmt.Errorf("%w: a router on this network answers for every address (proxy ARP), and Windows did not leave "+
			"its check out: %w", ErrTaken, err)
	}
	err = add(adapter, address)
	var back error
	for range 5 {
		if _, back = checksForDuplicates(adapter, before); back == nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Printf("Windows' check for duplicate addresses on %s stays off until a restart: %v", adapter.Name, back)
	leftOff.Store(true)
	return err
}

// LeftOff says that Windows' own check for duplicate addresses could not be switched on again.
func (WindowsAddresses) LeftOff() bool { return leftOff.Load() }

// checksForDuplicates sets how often Windows asks before an adapter takes an address, until the next restart, and returns how
// often it did.
func checksForDuplicates(adapter net.Interface, times uint32) (before uint32, err error) {
	entry := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceIndex: uint32(adapter.Index)}
	if err = windows.GetIpInterfaceEntry(&entry); err != nil {
		return 0, err
	}
	before, entry.DadTransmits = entry.DadTransmits, times
	entry.SitePrefixLength = 0 // Windows gives one, and does not take it back for IPv4.
	if code, _, _ := setInterface.Call(uintptr(unsafe.Pointer(&entry))); code != 0 {
		return before, windows.Errno(code)
	}
	return before, nil
}

// add gives the adapter the address and waits until Windows has looked for another computer that has it.
func add(adapter net.Interface, address netip.Prefix) error {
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
