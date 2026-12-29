//go:build linux || darwin

package join

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// SystemAddresses changes addresses on Linux and macOS, with the system's own command. One made this way is in no setting: a
// restart forgets it, and so may a new connection to the Wi-Fi, after which the program gives it again.
type SystemAddresses struct {
	mutex  sync.Mutex
	looked time.Time
}

// NewAddresses is this system's.
func NewAddresses() Addresses { return &SystemAddresses{} }

const (
	// How long computers on the network have to answer. A Wi-Fi that saves power may hold a question back for a moment, so
	// it is asked twice, as RFC 5227 has it.
	arpWait = 700 * time.Millisecond
	// How often the network is asked whether another computer came with this one's address.
	lostEvery = 30 * time.Second
)

// Add gives the adapter the address, unless another computer has it. Neither system looks for that itself.
func (*SystemAddresses) Add(adapter net.Interface, address netip.Prefix) error {
	if hasPrefix(adapter, address) {
		return nil
	}
	if taken, _, err := taken(adapter, address.Addr()); err != nil {
		return err
	} else if taken {
		return ErrTaken
	}
	return changeAddress(adapter, address, true)
}

// Lost asks the network now and then, since these systems do not say that another computer came with the same address.
func (addresses *SystemAddresses) Lost(adapter net.Interface, address netip.Prefix) bool {
	addresses.mutex.Lock()
	defer addresses.mutex.Unlock()
	if time.Since(addresses.looked) < lostEvery {
		return false
	}
	addresses.looked = time.Now()
	taken, _, err := taken(adapter, address.Addr())
	return err == nil && taken
}

// Remove takes the address off again. One that is not there, as after a restart, is no error.
func (*SystemAddresses) Remove(adapter net.Interface, address netip.Prefix) error {
	if !hasPrefix(adapter, address) {
		return nil
	}
	return changeAddress(adapter, address, false)
}

func hasPrefix(adapter net.Interface, address netip.Prefix) bool {
	return slices.ContainsFunc(prefixes(adapter), func(have netip.Prefix) bool { return have.Addr() == address.Addr() })
}

func command(name string, arguments ...string) error {
	output, err := exec.Command(name, arguments...).CombinedOutput()
	if err != nil {
		return errors.New(name + ": " + strings.Join(strings.Fields(string(output)+" "+err.Error()), " "))
	}
	return nil
}

func taken(adapter net.Interface, address netip.Addr) (taken, everybody bool, err error) {
	if len(adapter.HardwareAddr) != 6 {
		return false, false, errors.New("the adapter " + adapter.Name + " is not one of a Wi-Fi or a cable")
	}
	var mutex sync.Mutex
	taken, everybody = isTaken(address, func(asked netip.Addr) []string {
		macs, problem := whoHas(adapter, asked)
		if problem != nil {
			mutex.Lock()
			err = problem
			mutex.Unlock()
		}
		return macs
	})
	return taken, everybody, err
}

// wire sends and reads whole packets on an adapter. A read returns nothing when its time is over.
type wire interface {
	send(packet []byte) error
	read(until time.Time) ([][]byte, error)
	close()
}

// whoHas asks the adapter's network who has an address, and returns the hardware addresses of all that answer. It says no
// address of its own (RFC 5227), so that no computer learns a wrong one from the question.
func whoHas(adapter net.Interface, address netip.Addr) ([]string, error) {
	line, err := openWire(adapter)
	if err != nil {
		return nil, errors.New("this computer could not ask the network who has " + address.String() + ": " + err.Error())
	}
	defer line.close()
	// Linux answers on every adapter for an address on any, so a computer that is on the network by cable and by Wi-Fi hears
	// itself.
	own := map[string]bool{}
	adapters, _ := net.Interfaces()
	for _, one := range adapters {
		own[one.HardwareAddr.String()] = true
	}
	var macs []string
	for range 2 {
		if err = line.send(arpQuestion(adapter.HardwareAddr, address)); err != nil {
			return nil, err
		}
		for until := time.Now().Add(arpWait); time.Now().Before(until); {
			packets, err := line.read(until)
			if err != nil {
				return nil, err
			}
			for _, packet := range packets {
				mac := arpOwner(packet, address)
				if mac != "" && !own[mac] && !slices.Contains(macs, mac) {
					macs = append(macs, mac)
				}
			}
		}
	}
	return macs, nil
}

const (
	arpRequest = 1
	arpReply   = 2
	arpLength  = 14 + 28
)

func arpQuestion(own net.HardwareAddr, address netip.Addr) []byte {
	return arpPacket(arpRequest, bytes.Repeat([]byte{0xff}, 6), own, netip.IPv4Unspecified(), make([]byte, 6), address)
}

func arpPacket(kind uint16, to, from net.HardwareAddr, sender netip.Addr, target net.HardwareAddr, asked netip.Addr) []byte {
	packet := make([]byte, 0, 60)
	packet = append(append(packet, to...), from...)
	// ARP, for Ethernet and IPv4.
	packet = append(packet, 0x08, 0x06, 0, 1, 0x08, 0, 6, 4)
	packet = binary.BigEndian.AppendUint16(packet, kind)
	packet = append(append(packet, from...), sender.AsSlice()...)
	packet = append(append(packet, target...), asked.AsSlice()...)
	return packet[:60] // The least an Ethernet packet has.
}

// arpOwner is the hardware address of whoever says in a packet that it has an address, or "". Another computer that asks
// for the address with nobody's name on it is about to take it, which counts too.
func arpOwner(packet []byte, address netip.Addr) string {
	if len(packet) < arpLength || !bytes.Equal(packet[12:20], []byte{0x08, 0x06, 0, 1, 0x08, 0, 6, 4}) {
		return ""
	}
	sender, asked := netip.AddrFrom4([4]byte(packet[28:32])), netip.AddrFrom4([4]byte(packet[38:42]))
	probes := binary.BigEndian.Uint16(packet[20:]) == arpRequest && sender.IsUnspecified() && asked == address
	if sender != address && !probes {
		return ""
	}
	return net.HardwareAddr(packet[22:28]).String()
}
