//go:build linux || darwin

package join

import (
	"encoding/binary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestReadingArp(t *testing.T) {
	own, other := net.HardwareAddr{2, 0, 0, 0, 0, 1}, net.HardwareAddr{2, 0, 0, 0, 0, 2}
	address, another := netip.MustParseAddr("10.59.87.220"), netip.MustParseAddr("10.59.87.221")
	question := arpQuestion(own, address)
	assert.Len(t, question, 60)
	assert.Equal(t, own.String(), arpOwner(question, address), "whoever asks with nobody's name is about to take it")
	assert.Empty(t, arpOwner(question, another))
	reply := arpPacket(arpReply, own, other, address, own, netip.IPv4Unspecified())
	assert.Equal(t, other.String(), arpOwner(reply, address))
	assert.Empty(t, arpOwner(reply, another))
	assert.Empty(t, arpOwner(reply[:30], address))
	asks := arpPacket(arpRequest, own, other, another, make([]byte, 6), address)
	assert.Empty(t, arpOwner(asks, address), "one with a name of its own only looks for whoever has it")
	reply[13] = 0
	assert.Empty(t, arpOwner(reply, address), "not ARP")
}

// newWire makes two adapters that are connected with each other, on a computer that is thrown away.
func newWire(t *testing.T) (here, there net.Interface) {
	if os.Getenv("GALAXIA_JOIN_TEST") == "" {
		t.Skip("changes this computer and needs root; set GALAXIA_JOIN_TEST=1 on one that is thrown away")
	}
	names, steps := [2]string{"gjhere", "gjthere"}, [][]string{{"ip", "link", "add", "gjhere", "type", "veth", "peer", "name",
		"gjthere"}, {"ip", "link", "set", "gjhere", "up"}, {"ip", "link", "set", "gjthere", "up"}}
	ends := [][]string{{"ip", "link", "del", "gjhere"}}
	if runtime.GOOS == "darwin" {
		names = [2]string{"feth70", "feth71"}
		steps = [][]string{{"ifconfig", "feth70", "create"}, {"ifconfig", "feth71", "create"},
			{"ifconfig", "feth70", "peer", "feth71"}, {"ifconfig", "feth70", "up"}, {"ifconfig", "feth71", "up"}}
		ends = [][]string{{"ifconfig", "feth70", "destroy"}, {"ifconfig", "feth71", "destroy"}}
	}
	t.Cleanup(func() {
		for _, end := range ends {
			_ = exec.Command(end[0], end[1:]...).Run()
		}
	})
	for _, step := range steps {
		output, err := exec.Command(step[0], step[1:]...).CombinedOutput()
		require.NoError(t, err, "%v: %s", step, output)
	}
	time.Sleep(500 * time.Millisecond)
	for i, adapter := range []*net.Interface{&here, &there} {
		found, err := net.InterfaceByName(names[i])
		require.NoError(t, err)
		*adapter = *found
	}
	return here, there
}

// TestAddressesOfThisSystem gives a real adapter an address, with other computers played on the other end of its wire.
func TestAddressesOfThisSystem(t *testing.T) {
	here, there := newWire(t)
	line, err := openWire(there)
	require.NoError(t, err)
	defer line.close()
	var mutex sync.Mutex
	owners := map[string]net.HardwareAddr{} // Who answers for an address; "" for every one.
	set := func(address string, mac net.HardwareAddr) {
		mutex.Lock()
		defer mutex.Unlock()
		owners[address] = mac
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			packets, _ := line.read(time.Now().Add(100 * time.Millisecond))
			for _, packet := range packets {
				if len(packet) < arpLength || binary.BigEndian.Uint16(packet[20:]) != arpRequest {
					continue
				}
				asked, asker := netip.AddrFrom4([4]byte(packet[38:42])), net.HardwareAddr(packet[22:28])
				mutex.Lock()
				for _, name := range []string{asked.String(), ""} {
					if mac := owners[name]; mac != nil {
						_ = line.send(arpPacket(arpReply, asker, mac, asked, asker, netip.IPv4Unspecified()))
					}
				}
				mutex.Unlock()
			}
		}
	}()

	addresses := &SystemAddresses{}
	address := netip.MustParsePrefix("10.59.87.220/24")
	has := func() bool { return hasPrefix(here, address) }
	set("10.59.87.220", net.HardwareAddr{2, 0, 0, 0, 0, 2})
	assert.ErrorIs(t, addresses.Add(here, address), ErrTaken)
	assert.False(t, has())
	set("", net.HardwareAddr{2, 0, 0, 0, 0, 9})
	assert.ErrorIs(t, addresses.Add(here, address), ErrTaken, "also behind a router that answers for every address")
	set("10.59.87.220", nil)
	require.NoError(t, addresses.Add(here, address), "a router that answers for every address has none of them")
	assert.True(t, has())
	require.NoError(t, addresses.Add(here, address), "one that is there already stays")
	assert.False(t, addresses.Lost(here, address))
	set("10.59.87.220", net.HardwareAddr{2, 0, 0, 0, 0, 2})
	assert.False(t, addresses.Lost(here, address), "it is not asked every time")
	addresses.looked = time.Time{}
	assert.True(t, addresses.Lost(here, address))
	require.NoError(t, addresses.Remove(here, address))
	assert.False(t, has())
	require.NoError(t, addresses.Remove(here, address), "taking off what is not there is no error")
}
