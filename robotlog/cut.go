package robotlog

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
)

// WPILib's data log: a header, then records that each have the number of an entry, a time in microseconds of the
// robot's clock and some bytes. Entry 0 says which entries begin, end or are described anew. The format is in
// datalog/doc/datalog.adoc of WPILib.
const (
	magic     = "WPILOG"
	wallClock = "systemTime" // The entry in which WPILib's logs say the wall clock now and then, in microseconds.

	controlStart    = 0
	controlFinish   = 1
	controlMetadata = 2

	// The largest record that is believed; anything above it means that the file is damaged.
	mostRecordBytes = 64 << 20
	mostHeaderBytes = 1 << 20
)

// ErrNotALog means that a file is no data log of WPILib's.
var ErrNotALog = errors.New("this is not a WPILib data log")

type record struct {
	entry   uint32
	atUs    int64
	payload []byte // Until the next record is read.
}

type reader struct {
	in      *bufio.Reader
	header  []byte
	payload []byte
}

func newReader(from io.Reader) (*reader, error) {
	in := bufio.NewReaderSize(from, 1<<18)
	head := make([]byte, 12)
	if _, err := io.ReadFull(in, head); err != nil || string(head[:6]) != magic {
		return nil, ErrNotALog
	}
	extra := binary.LittleEndian.Uint32(head[8:])
	if extra > mostHeaderBytes {
		return nil, ErrNotALog
	}
	header := append(head, make([]byte, extra)...)
	if _, err := io.ReadFull(in, header[12:]); err != nil {
		return nil, ErrNotALog
	}
	return &reader{in: in, header: header}, nil
}

// next gives the next record, or io.EOF at the end. A log of a robot that was switched off ends in the middle of a
// record; that is an end like any other.
func (reader *reader) next() (record, error) {
	sizes, err := reader.in.ReadByte()
	if err != nil {
		return record{}, err
	}
	var fields [3]uint64
	for i, count := range []int{int(sizes&3) + 1, int(sizes>>2&3) + 1, int(sizes>>4&7) + 1} {
		for shift := range count {
			one, err := reader.in.ReadByte()
			if err != nil {
				return record{}, io.EOF
			}
			fields[i] |= uint64(one) << (8 * shift)
		}
	}
	if sizes&0x80 != 0 || fields[1] > mostRecordBytes || fields[2] > math.MaxInt64 {
		return record{}, errors.New("the log is damaged")
	}
	size := int(fields[1])
	if cap(reader.payload) < size {
		reader.payload = make([]byte, size)
	}
	reader.payload = reader.payload[:size]
	if _, err := io.ReadFull(reader.in, reader.payload); err != nil {
		return record{}, io.EOF
	}
	return record{uint32(fields[0]), int64(fields[2]), reader.payload}, nil
}

func bytesFor(value uint64) int {
	count := 1
	for value >>= 8; value > 0; value >>= 8 {
		count++
	}
	return count
}

// writer writes records and remembers the first error, as bufio does.
type writer struct {
	out   *bufio.Writer
	count int64
}

func (writer *writer) bytes(data []byte) {
	_, _ = writer.out.Write(data)
	writer.count += int64(len(data))
}

func (writer *writer) record(entry uint32, atUs int64, payload []byte) {
	idBytes, sizeBytes, atBytes := bytesFor(uint64(entry)), bytesFor(uint64(len(payload))), bytesFor(uint64(atUs))
	head := []byte{byte(idBytes - 1 | (sizeBytes-1)<<2 | (atBytes-1)<<4)}
	for _, field := range []struct {
		value uint64
		count int
	}{{uint64(entry), idBytes}, {uint64(len(payload)), sizeBytes}, {uint64(atUs), atBytes}} {
		for i := range field.count {
			head = append(head, byte(field.value>>(8*i)))
		}
	}
	writer.bytes(head)
	writer.bytes(payload)
}

// entry is one name in a log between its start and its finish.
type entry struct {
	id      uint32
	start   []byte // The payloads of its control records.
	about   []byte // The newest description after the start, or nil.
	name    string
	kind    string
	watched bool

	last    []byte // Its value before the cut.
	lastAt  int64
	hasLast bool
	begun   bool // It is in the cut.
	valued  bool // A value of it is in the cut.
}

// lines are entries where each value is something that happened once. The one before the cut says nothing about it.
func (entry *entry) lines() bool {
	return slices.Contains([]string{"messages", "console", "NTConnection"}, entry.name)
}

// Watch looks at the values of a log on their way through Cut.
type Watch struct {
	Wants func(name, kind string) bool
	Value func(name, kind string, atUs int64, payload []byte) // The payload is only good during the call.
}

// Part is what Cut found.
type Part struct {
	Values  int64 // Between the two times.
	Bytes   int64
	BeginUs int64 // The first time in the file, and
	EndUs   int64 // the last.
	// WallUs is the robot's wall clock at the start of the cut, in microseconds since 1970, or 0 if the log does not say.
	WallUs int64
}

// Cut writes the part of a log from one time to another as a log of its own, on the same clock. It begins exactly at
// fromUs: whatever has a value from before has it there. A log whose end is cut off or damaged is read up to there.
func Cut(from io.Reader, to io.Writer, fromUs, toUs int64, watch Watch) (Part, error) {
	part := Part{BeginUs: math.MaxInt64}
	in, err := newReader(from)
	if err != nil {
		return part, err
	}
	out := &writer{out: bufio.NewWriterSize(to, 1<<18)}
	out.bytes(in.header)
	entries := map[uint32]*entry{}
	order := []*entry{} // As they started, so that a cut is the same each time.
	begin := func(entry *entry) {
		if entry.begun {
			return
		}
		entry.begun = true
		out.record(0, fromUs, entry.start)
		if entry.about != nil {
			out.record(0, fromUs, entry.about)
		}
	}
	carry := func(entry *entry) {
		if !entry.hasLast || entry.valued || entry.lines() {
			return
		}
		value := entry.last
		if entry.name == wallClock && len(value) == 8 {
			// This one goes on by itself: at the start of the cut it is later by as much.
			wall := int64(binary.LittleEndian.Uint64(value)) + fromUs - entry.lastAt
			value = binary.LittleEndian.AppendUint64(nil, uint64(wall))
		}
		begin(entry)
		entry.valued = true
		out.record(entry.id, fromUs, value)
	}
	inside := false
	// Records are only nearly in order, so the first one inside does not mean that no earlier one follows.
	enter := func() {
		if inside {
			return
		}
		inside = true
		for _, entry := range order {
			carry(entry)
		}
	}
	wallOff := int64(math.MaxInt64)
	for {
		record, err := in.next()
		if err != nil {
			break
		}
		if record.entry == 0 {
			if len(record.payload) < 5 {
				continue
			}
			id := binary.LittleEndian.Uint32(record.payload[1:])
			known := entries[id]
			switch record.payload[0] {
			case controlStart:
				name, kind, ok := startOf(record.payload)
				if !ok {
					continue
				}
				if known != nil {
					order = slices.DeleteFunc(order, func(one *entry) bool { return one == known })
				}
				entries[id] = &entry{id: id, start: slices.Clone(record.payload), name: name, kind: kind,
					watched: watch.Wants != nil && watch.Wants(name, kind)}
				order = append(order, entries[id])
			case controlMetadata:
				if known != nil {
					if known.about = slices.Clone(record.payload); known.begun {
						out.record(0, min(max(record.atUs, fromUs), toUs), known.about)
					}
				}
			case controlFinish:
				if known != nil {
					if known.begun {
						out.record(0, min(max(record.atUs, fromUs), toUs), record.payload)
					}
					delete(entries, id)
					order = slices.DeleteFunc(order, func(one *entry) bool { return one == known })
				}
			}
			continue
		}
		known := entries[record.entry]
		if known == nil {
			continue
		}
		part.BeginUs, part.EndUs = min(part.BeginUs, record.atUs), max(part.EndUs, record.atUs)
		if known.name == wallClock && known.kind == "int64" && len(record.payload) == 8 {
			// The nearest one counts: the wall clock may have been set in between.
			if off := max(record.atUs-fromUs, fromUs-record.atUs); off < wallOff {
				wallOff = off
				part.WallUs = int64(binary.LittleEndian.Uint64(record.payload)) + fromUs - record.atUs
			}
		}
		if known.watched {
			watch.Value(known.name, known.kind, record.atUs, record.payload)
		}
		switch {
		case record.atUs > toUs:
		case record.atUs >= fromUs:
			enter()
			begin(known)
			known.valued = true
			out.record(record.entry, record.atUs, record.payload)
			part.Values++
		case !known.hasLast || record.atUs >= known.lastAt:
			known.last, known.lastAt, known.hasLast = append(known.last[:0], record.payload...), record.atUs, true
			if inside {
				carry(known)
			}
		}
	}
	enter()
	part.Bytes = out.count
	return part, out.out.Flush()
}

func startOf(payload []byte) (name, kind string, ok bool) {
	rest := payload[5:]
	text := func() (string, bool) {
		if len(rest) < 4 {
			return "", false
		}
		length := uint64(binary.LittleEndian.Uint32(rest))
		if uint64(len(rest)-4) < length {
			return "", false
		}
		found := string(rest[4 : 4+length])
		rest = rest[4+length:]
		return found, true
	}
	if name, ok = text(); ok {
		kind, ok = text()
	}
	return strings.TrimSpace(name), kind, ok
}

// begins is the first time in the beginning of a log, or false if it says none.
func begins(head io.Reader) (int64, bool) {
	in, err := newReader(head)
	if err != nil {
		return 0, false
	}
	first, found := int64(math.MaxInt64), false
	for {
		record, err := in.next()
		if err != nil {
			return first, found
		}
		first, found = min(first, record.atUs), true
	}
}
