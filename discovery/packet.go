// The part of DNS packets that multicast DNS needs (RFC 1035 and 6762): reading the questions of a query and writing
// an answer.

package discovery

import (
	"encoding/binary"
	"errors"
	"net"
	"strings"
)

const (
	typeA    = 1
	typePtr  = 12
	typeTxt  = 16
	typeAaaa = 28
	typeSrv  = 33
	typeNsec = 47
	typeAny  = 255

	classIn = 1
	// In a question, asks for the answer to be sent to the asker only; in a record, says that it is the only one.
	topBit = 1 << 15

	maxLabel = 63
)

var errPacket = errors.New("not a DNS packet")

// question is one name somebody asks about.
type question struct {
	name    string // With its dots and without the last one, as sent.
	kind    uint16
	unicast bool
}

// readQuery returns the id and questions of a query. An answer, which is also sent to everybody, has none.
func readQuery(packet []byte) (id uint16, questions []question, err error) {
	if len(packet) < 12 {
		return 0, nil, errPacket
	}
	id = binary.BigEndian.Uint16(packet)
	if packet[2]&0xf8 != 0 {
		return id, nil, nil // An answer, or something other than a plain query.
	}
	count := int(binary.BigEndian.Uint16(packet[4:]))
	at := 12
	for range count {
		var name string
		if name, at, err = readName(packet, at); err != nil {
			return id, nil, err
		}
		if at+4 > len(packet) {
			return id, nil, errPacket
		}
		kind, class := binary.BigEndian.Uint16(packet[at:]), binary.BigEndian.Uint16(packet[at+2:])
		at += 4
		if class&^topBit == classIn || class&^topBit == typeAny {
			questions = append(questions, question{name: name, kind: kind, unicast: class&topBit != 0})
		}
	}
	return id, questions, nil
}

// readName reads the name at an offset, following the pointers names are shortened with, and returns where what
// comes after it starts.
func readName(packet []byte, at int) (string, int, error) {
	var labels []string
	end, length := -1, 0
	// Every pointer leads further back, so that a name cannot go round in circles.
	limit := len(packet)
	for {
		if at >= len(packet) {
			return "", 0, errPacket
		}
		size := int(packet[at])
		switch {
		case size == 0:
			if end < 0 {
				end = at + 1
			}
			return strings.Join(labels, "."), end, nil
		case size&0xc0 == 0xc0:
			if at+1 >= len(packet) {
				return "", 0, errPacket
			}
			target := (size&0x3f)<<8 | int(packet[at+1])
			if end < 0 {
				end = at + 2
			}
			if target >= limit || target >= at {
				return "", 0, errPacket
			}
			at, limit = target, target
		case size > maxLabel || at+1+size > len(packet):
			return "", 0, errPacket
		default:
			if length += size + 1; length > 255 {
				return "", 0, errPacket
			}
			labels = append(labels, string(packet[at+1:at+1+size]))
			at += 1 + size
		}
	}
}

// record is one thing an answer says. Its name is given as labels, as the name of a service may have dots in it.
type record struct {
	name   []string
	kind   uint16
	unique bool
	ttl    uint32
	data   []byte
}

func appendName(packet []byte, labels []string) []byte {
	for _, label := range labels {
		packet = append(packet, byte(len(label)))
		packet = append(packet, label...)
	}
	return append(packet, 0)
}

// writeAnswer writes a packet with the answers and what the asker is likely to ask next. The id and questions are only
// for an asker that does not speak multicast DNS.
func writeAnswer(id uint16, questions []question, answers, extra []record) []byte {
	packet := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(packet, id)
	binary.BigEndian.PutUint16(packet[2:], 0x8400) // An answer by whom the name belongs to.
	binary.BigEndian.PutUint16(packet[4:], uint16(len(questions)))
	binary.BigEndian.PutUint16(packet[6:], uint16(len(answers)))
	binary.BigEndian.PutUint16(packet[10:], uint16(len(extra)))
	for _, asked := range questions {
		packet = appendName(packet, strings.Split(asked.name, "."))
		packet = binary.BigEndian.AppendUint16(packet, asked.kind)
		packet = binary.BigEndian.AppendUint16(packet, classIn)
	}
	for _, records := range [][]record{answers, extra} {
		for _, r := range records {
			class := uint16(classIn)
			if r.unique && len(questions) == 0 {
				class |= topBit
			}
			packet = appendName(packet, r.name)
			packet = binary.BigEndian.AppendUint16(packet, r.kind)
			packet = binary.BigEndian.AppendUint16(packet, class)
			packet = binary.BigEndian.AppendUint32(packet, r.ttl)
			packet = binary.BigEndian.AppendUint16(packet, uint16(len(r.data)))
			packet = append(packet, r.data...)
		}
	}
	return packet
}

func addressRecord(host []string, ip net.IP) record {
	return record{name: host, kind: typeA, unique: true, ttl: hostTtl, data: ip.To4()}
}

// noOtherAddress says that the host has an IPv4 address and nothing else, so that nobody waits for an IPv6 one.
func noOtherAddress(host []string) record {
	return record{
		name: host, kind: typeNsec, unique: true, ttl: hostTtl, data: append(appendName(nil, host), 0, 1, 0x40),
	}
}

func pointerRecord(name, target []string) record {
	return record{name: name, kind: typePtr, ttl: serviceTtl, data: appendName(nil, target)}
}

func serviceRecord(name, host []string, port int) record {
	data := binary.BigEndian.AppendUint16(make([]byte, 4), uint16(port))
	return record{name: name, kind: typeSrv, unique: true, ttl: hostTtl, data: appendName(data, host)}
}

func textRecord(name []string, texts []string) record {
	var data []byte
	for _, text := range texts {
		text = shorten(text, 255)
		data = append(data, byte(len(text)))
		data = append(data, text...)
	}
	if len(data) == 0 {
		data = []byte{0}
	}
	return record{name: name, kind: typeTxt, unique: true, ttl: serviceTtl, data: data}
}

// shorten cuts a text to a number of bytes, between two characters.
func shorten(text string, size int) string {
	if len(text) <= size {
		return text
	}
	for size > 0 && text[size]&0xc0 == 0x80 {
		size--
	}
	return text[:size]
}
