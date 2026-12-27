package discovery

import (
	"context"
	"encoding/binary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"strings"
	"testing"
	"time"
)

var testIp = net.IPv4(10, 0, 100, 5)

func testService() *Service {
	return &Service{Host: "galaxiafms", Type: "_galaxia-fms._tcp", Port: 8080, Describe: func() (string, []string) {
		return "St. Mary's 1a2b", []string{"id=1a2b3c", "name=St. Mary's"}
	}}
}

func query(id uint16, unicast bool, asked ...question) []byte {
	packet := make([]byte, 12)
	binary.BigEndian.PutUint16(packet, id)
	binary.BigEndian.PutUint16(packet[4:], uint16(len(asked)))
	for _, one := range asked {
		packet = appendName(packet, strings.Split(one.name, "."))
		packet = binary.BigEndian.AppendUint16(packet, one.kind)
		class := uint16(classIn)
		if unicast {
			class |= topBit
		}
		packet = binary.BigEndian.AppendUint16(packet, class)
	}
	return packet
}

// readRecords reads an answer back: the kinds and names of its records, with their data.
func readRecords(t *testing.T, packet []byte) (names []string, data map[uint16][]byte) {
	require.Greater(t, len(packet), 12)
	at := 12
	var err error
	for range binary.BigEndian.Uint16(packet[4:]) {
		_, at, err = readName(packet, at)
		require.Nil(t, err)
		at += 4
	}
	data = map[uint16][]byte{}
	for range binary.BigEndian.Uint16(packet[6:]) + binary.BigEndian.Uint16(packet[10:]) {
		var name string
		name, at, err = readName(packet, at)
		require.Nil(t, err)
		size := int(binary.BigEndian.Uint16(packet[at+8:]))
		data[binary.BigEndian.Uint16(packet[at:])] = packet[at+10 : at+10+size]
		names = append(names, name)
		at += 10 + size
	}
	assert.Equal(t, len(packet), at)
	return
}

func TestReply(t *testing.T) {
	service := testService()

	packet, unicast := service.reply(query(7, false, question{name: "GalaxiaFMS.local", kind: typeA}), testIp, false)
	names, data := readRecords(t, packet)
	assert.False(t, unicast)
	assert.Equal(t, []byte{0, 0}, packet[:2])
	assert.Equal(t, "galaxiafms.local", names[0])
	assert.Equal(t, []byte{10, 0, 100, 5}, data[typeA])

	// Looking for fields gives everything needed to connect to this one, at once.
	packet, unicast = service.reply(
		query(7, true, question{name: "_galaxia-fms._tcp.local", kind: typePtr}), testIp, false,
	)
	_, data = readRecords(t, packet)
	assert.True(t, unicast)
	assert.Equal(t, []byte{10, 0, 100, 5}, data[typeA])
	assert.Equal(t, uint16(8080), binary.BigEndian.Uint16(data[typeSrv][4:]))
	assert.Equal(t, "\x09id=1a2b3c\x0fname=St. Mary's", string(data[typeTxt]))
	assert.Equal(t, byte(len("St. Mary's 1a2b")), data[typePtr][0], "a dot in the name does not split it")

	// There is no IPv6 address, which is said rather than left open.
	packet, _ = service.reply(query(7, false, question{name: "galaxiafms.local", kind: typeAaaa}), testIp, false)
	_, data = readRecords(t, packet)
	assert.Contains(t, data, uint16(typeNsec))

	// An ordinary DNS client gets its id and question back.
	packet, unicast = service.reply(query(7, false, question{name: "galaxiafms.local", kind: typeA}), testIp, true)
	assert.True(t, unicast)
	assert.Equal(t, []byte{0, 7}, packet[:2])
	assert.Equal(t, uint16(1), binary.BigEndian.Uint16(packet[4:]))
	readRecords(t, packet)

	for _, other := range []question{
		{name: "printer.local", kind: typeA}, {name: "_ipp._tcp.local", kind: typePtr},
		{name: "galaxiafms.local", kind: typeTxt}, {name: "local", kind: typeAny},
	} {
		packet, _ = service.reply(query(7, false, other), testIp, false)
		assert.Nil(t, packet, other.name)
	}
	// Its own answers are not questions.
	answer, _ := service.reply(query(7, false, question{name: "galaxiafms.local", kind: typeA}), testIp, false)
	packet, _ = service.reply(answer, testIp, false)
	assert.Nil(t, packet)
}

func TestLongNamesAreCut(t *testing.T) {
	service := testService()
	service.Describe = func() (string, []string) { return strings.Repeat("ש", 40), nil }
	instance := service.records(testIp).service.name[0]
	assert.Equal(t, strings.Repeat("ש", 31), instance)
}

func FuzzReply(f *testing.F) {
	service := testService()
	f.Add(query(1, true, question{name: "_galaxia-fms._tcp.local", kind: typePtr}))
	f.Add([]byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 12, 0, 1, 0, 1})
	f.Add([]byte{0, 1, 0, 0, 255, 255, 0, 0, 0, 0, 0, 0, 1, 'a', 0xc0, 12})
	f.Fuzz(func(t *testing.T, packet []byte) {
		service.reply(packet, testIp, true)
		service.reply(packet, testIp, false)
	})
}

// Asks on this computer's own network, where there is one that can.
func TestAnnounce(t *testing.T) {
	var ip net.IP
	for _, network := range networks() {
		ip = network.address.IP
	}
	if ip == nil {
		t.Skip("this computer is on no network")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		testService().Announce(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()

	conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: ip}, group)
	if err != nil {
		t.Skip("this computer's network has no multicast")
	}
	conn.Close()
	asker, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	require.Nil(t, err)
	defer asker.Close()
	buffer := make([]byte, 9000)
	for range 10 {
		_, err = asker.WriteToUDP(query(7, false, question{name: "galaxiafms.local", kind: typeA}), group)
		if err != nil {
			t.Skip("this computer's network has no multicast")
		}
		asker.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		if size, _, err := asker.ReadFromUDP(buffer); err == nil {
			_, data := readRecords(t, buffer[:size])
			assert.Len(t, data[typeA], 4)
			return
		}
	}
	t.Skip("this computer does not hear its own multicast")
}
