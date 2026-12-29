// Runs are kept in WPILib's own data log format, so that AdvantageScope opens them as they are. The format is described
// in datalog/doc/datalog.adoc of WPILib.

package robotdata

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

const (
	logExtraHeader = `{"program":"Galaxia FMS"}`
	// The largest record that is believed; anything above it means that the file is damaged.
	maxRecordBytes = 64 << 20
	startRecord    = 0
)

var errNotALog = errors.New("this is not a WPILib data log")

// logTypes are the names that the log format has for the types of NetworkTables. The others are called the same.
var logTypes = map[string]string{"int": "int64", "int[]": "int64[]"}

// logEncoder writes a log into memory; whoever has it brings the bytes to the disk.
type logEncoder struct {
	buffer []byte
	ids    map[string]uint32
	kinds  map[string]string
}

func newLogEncoder() *logEncoder {
	encoder := &logEncoder{ids: map[string]uint32{}, kinds: map[string]string{}}
	encoder.buffer = append(encoder.buffer, "WPILOG\x00\x01"...)
	encoder.buffer = appendText(encoder.buffer, logExtraHeader)
	return encoder
}

func appendText(b []byte, text string) []byte {
	return append(binary.LittleEndian.AppendUint32(b, uint32(len(text))), text...)
}

// bytesFor is how many bytes a number takes, at least one.
func bytesFor(value uint64) int {
	count := 1
	for value >>= 8; value > 0; value >>= 8 {
		count++
	}
	return count
}

func (encoder *logEncoder) record(id uint32, atUs int64, payload []byte) {
	at := uint64(max(atUs, 0))
	idBytes, sizeBytes, atBytes := bytesFor(uint64(id)), bytesFor(uint64(len(payload))), bytesFor(at)
	encoder.buffer = append(encoder.buffer, byte(idBytes-1|(sizeBytes-1)<<2|(atBytes-1)<<4))
	for _, field := range []struct {
		value uint64
		count int
	}{{uint64(id), idBytes}, {uint64(len(payload)), sizeBytes}, {at, atBytes}} {
		for i := range field.count {
			encoder.buffer = append(encoder.buffer, byte(field.value>>(8*i)))
		}
	}
	encoder.buffer = append(encoder.buffer, payload...)
}

// add writes one value, and before the first one of a name what it is. A value that does not fit its type
// is left out, and so is one of a name that had another type before.
func (encoder *logEncoder) add(name, kind string, atUs int64, value any) {
	payload, ok := logPayload(kind, value)
	if !ok {
		return
	}
	id, known := encoder.ids[name]
	if known && encoder.kinds[name] != kind {
		return
	}
	if !known {
		encoder.kinds[name] = kind
		id = uint32(len(encoder.ids) + 1)
		encoder.ids[name] = id
		if other, ok := logTypes[kind]; ok {
			kind = other
		}
		start := binary.LittleEndian.AppendUint32([]byte{startRecord}, id)
		start = appendText(appendText(appendText(start, name), kind), `{"source":"NT"}`)
		encoder.record(0, atUs, start)
	}
	encoder.record(id, atUs, payload)
}

// logPayload is a value of a NetworkTables type as the log has it.
func logPayload(kind string, value any) ([]byte, bool) {
	switch kind {
	case "boolean":
		flag, ok := value.(bool)
		return appendFlag(nil, flag), ok
	case "int":
		number, ok := asFloat(value)
		if whole, exact := value.(int64); exact {
			return binary.LittleEndian.AppendUint64(nil, uint64(whole)), true
		}
		return binary.LittleEndian.AppendUint64(nil, uint64(int64(number))), ok
	case "double":
		number, ok := asFloat(value)
		return binary.LittleEndian.AppendUint64(nil, math.Float64bits(number)), ok
	case "float":
		number, ok := asFloat(value)
		return binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(number))), ok
	case "string", "json":
		text, ok := value.(string)
		return []byte(text), ok
	case "boolean[]", "int[]", "double[]", "float[]", "string[]":
		items, ok := value.([]any)
		if !ok {
			return nil, false
		}
		payload := []byte{}
		if kind == "string[]" {
			payload = binary.LittleEndian.AppendUint32(payload, uint32(len(items)))
		}
		for _, item := range items {
			one, ok := logPayload(kind[:len(kind)-2], item)
			if !ok {
				return nil, false
			}
			if kind == "string[]" {
				payload = binary.LittleEndian.AppendUint32(payload, uint32(len(one)))
			}
			payload = append(payload, one...)
		}
		return payload, true
	}
	raw, ok := value.([]byte) // Structs, their schemas, and whatever else travels as bytes.
	return raw, ok
}

func appendFlag(b []byte, flag bool) []byte {
	if flag {
		return append(b, 1)
	}
	return append(b, 0)
}

func asFloat(value any) (float64, bool) {
	switch value := value.(type) {
	case float64:
		return value, true
	case int64:
		return float64(value), true
	}
	return 0, false
}

// logEntry is a name in a log with its type, by the log's words.
type logEntry struct {
	name string
	kind string
}

// readLog hands every value of a log to handle, in the order of the file. wanted says which names are of interest; the
// others are skipped without reading them. A log that ends in the middle of a record, as after a power cut, is read up to
// there.
func readLog(reader io.Reader, wanted func(entry logEntry) bool, handle func(entry logEntry, atUs int64, value any)) error {
	in := bufio.NewReaderSize(reader, 1<<18)
	head := make([]byte, 12)
	if _, err := io.ReadFull(in, head); err != nil || string(head[:6]) != "WPILOG" {
		return errNotALog
	}
	if _, err := in.Discard(int(binary.LittleEndian.Uint32(head[8:]))); err != nil {
		return errNotALog
	}
	entries, skipped := map[uint32]logEntry{}, map[uint32]bool{}
	var payload []byte
	for {
		sizes, err := in.ReadByte()
		if err != nil {
			return nil
		}
		var fields [3]uint64
		for i, count := range []int{int(sizes&3) + 1, int(sizes>>2&3) + 1, int(sizes>>4&7) + 1} {
			for shift := range count {
				one, err := in.ReadByte()
				if err != nil {
					return nil
				}
				fields[i] |= uint64(one) << (8 * shift)
			}
		}
		id, size, atUs := uint32(fields[0]), fields[1], int64(fields[2])
		if size > maxRecordBytes {
			return errors.New("the log is damaged")
		}
		if id != 0 && skipped[id] {
			if _, err := in.Discard(int(size)); err != nil {
				return nil
			}
			continue
		}
		if uint64(cap(payload)) < size {
			payload = make([]byte, size)
		}
		payload = payload[:size]
		if _, err := io.ReadFull(in, payload); err != nil {
			return nil
		}
		if id == 0 {
			if entryId, entry, ok := readStart(payload); ok {
				entries[entryId], skipped[entryId] = entry, !wanted(entry)
			}
			continue
		}
		if entry, ok := entries[id]; ok {
			if value, ok := logValue(entry.kind, payload); ok {
				handle(entry, atUs, value)
			}
		}
	}
}

func readStart(payload []byte) (uint32, logEntry, bool) {
	if len(payload) < 5 || payload[0] != startRecord {
		return 0, logEntry{}, false
	}
	id, rest := binary.LittleEndian.Uint32(payload[1:]), payload[5:]
	name, rest, ok := readText(rest)
	if !ok {
		return 0, logEntry{}, false
	}
	kind, _, ok := readText(rest)
	return id, logEntry{name, kind}, ok
}

func readText(b []byte) (string, []byte, bool) {
	if len(b) < 4 {
		return "", nil, false
	}
	length := uint64(binary.LittleEndian.Uint32(b))
	if uint64(len(b)-4) < length {
		return "", nil, false
	}
	return string(b[4 : 4+length]), b[4+length:], true
}

// logValue is a value of the log as the NetworkTables client would have given it. It does not keep payload.
func logValue(kind string, payload []byte) (any, bool) {
	items := func(size int, one string) (any, bool) {
		list := make([]any, 0, len(payload)/size)
		for ; len(payload) >= size; payload = payload[size:] {
			value, _ := logValue(one, payload[:size])
			list = append(list, value)
		}
		return list, true
	}
	switch kind {
	case "boolean":
		return len(payload) > 0 && payload[0] != 0, len(payload) > 0
	case "int64":
		if len(payload) < 8 {
			return nil, false
		}
		return int64(binary.LittleEndian.Uint64(payload)), true
	case "double":
		if len(payload) < 8 {
			return nil, false
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(payload)), true
	case "float":
		if len(payload) < 4 {
			return nil, false
		}
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(payload))), true
	case "string", "json":
		return string(payload), true
	case "boolean[]":
		return items(1, "boolean")
	case "int64[]":
		return items(8, "int64")
	case "double[]":
		return items(8, "double")
	case "float[]":
		return items(4, "float")
	case "string[]":
		if len(payload) < 4 {
			return nil, false
		}
		list := []any{}
		rest := payload[4:]
		for len(rest) > 0 {
			text, left, ok := readText(rest)
			if !ok {
				return nil, false
			}
			list, rest = append(list, text), left
		}
		return list, true
	}
	return append([]byte(nil), payload...), true
}
