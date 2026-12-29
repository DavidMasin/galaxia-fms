package nt4

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// The few MessagePack forms NetworkTables uses, written out by hand so the robot-side tools need no extra module.

var errShortMessage = errors.New("nt4: MessagePack data ends early")

func appendInt(b []byte, v int64) []byte {
	switch {
	case v >= 0 && v <= 0x7f:
		return append(b, byte(v))
	case v < 0 && v >= -32:
		return append(b, byte(int8(v)))
	case v >= 0 && v <= math.MaxUint32:
		return binary.BigEndian.AppendUint32(append(b, 0xce), uint32(v))
	case v >= 0:
		return binary.BigEndian.AppendUint64(append(b, 0xcf), uint64(v))
	case v >= math.MinInt32:
		return binary.BigEndian.AppendUint32(append(b, 0xd2), uint32(int32(v)))
	}
	return binary.BigEndian.AppendUint64(append(b, 0xd3), uint64(v))
}

func appendLength(b []byte, n int, fix byte, fixMax int, code16 byte) []byte {
	switch {
	case n <= fixMax:
		return append(b, fix|byte(n))
	case n <= math.MaxUint16:
		return binary.BigEndian.AppendUint16(append(b, code16), uint16(n))
	}
	return binary.BigEndian.AppendUint32(append(b, code16+1), uint32(n))
}

// appendValue writes one value. The Go type chooses the form: float64 is a double, float32 a float, and so on.
func appendValue(b []byte, value any) ([]byte, error) {
	switch v := value.(type) {
	case nil:
		return append(b, 0xc0), nil
	case bool:
		if v {
			return append(b, 0xc3), nil
		}
		return append(b, 0xc2), nil
	case int:
		return appendInt(b, int64(v)), nil
	case int64:
		return appendInt(b, v), nil
	case float32:
		return binary.BigEndian.AppendUint32(append(b, 0xca), math.Float32bits(v)), nil
	case float64:
		return binary.BigEndian.AppendUint64(append(b, 0xcb), math.Float64bits(v)), nil
	case string:
		return append(appendLength(b, len(v), 0xa0, 31, 0xda), v...), nil
	case []byte:
		if len(v) <= math.MaxUint8 {
			return append(append(b, 0xc4, byte(len(v))), v...), nil
		}
		return append(appendLength(b, len(v), 0, -1, 0xc5), v...), nil
	case []any:
		b = appendLength(b, len(v), 0x90, 15, 0xdc)
		for _, item := range v {
			var err error
			if b, err = appendValue(b, item); err != nil {
				return nil, err
			}
		}
		return b, nil
	case []float64:
		b = appendLength(b, len(v), 0x90, 15, 0xdc)
		for _, item := range v {
			b, _ = appendValue(b, item)
		}
		return b, nil
	}
	return nil, fmt.Errorf("nt4: cannot send a %T", value)
}

// decodeValue reads one value from the front of data and returns what is left. Integers come back as int64,
// both float sizes as float64, arrays as []any and maps as map[string]any.
func decodeValue(data []byte) (any, []byte, error) {
	return decodeNested(data, 0)
}

// mostNested is how deep lists and maps may be within each other. NetworkTables itself has lists of plain values only.
const mostNested = 32

var errTooDeep = errors.New("nt4: MessagePack data is nested too deep")

func decodeNested(data []byte, depth int) (any, []byte, error) {
	// Each level is a call within a call, and a sender chooses how many there are with a byte for each.
	if depth > mostNested {
		return nil, nil, errTooDeep
	}
	if len(data) == 0 {
		return nil, nil, errShortMessage
	}
	code, rest := data[0], data[1:]
	need := func(n int) ([]byte, error) {
		if n < 0 || len(rest) < n {
			return nil, errShortMessage
		}
		head := rest[:n]
		rest = rest[n:]
		return head, nil
	}
	unsigned := func(n int) (uint64, error) {
		head, err := need(n)
		if err != nil {
			return 0, err
		}
		var v uint64
		for _, c := range head {
			v = v<<8 | uint64(c)
		}
		return v, nil
	}
	sized := func(n int, make func([]byte) any) (any, []byte, error) {
		length, err := unsigned(n)
		if err != nil {
			return nil, nil, err
		}
		head, err := need(int(length))
		if err != nil {
			return nil, nil, err
		}
		return make(head), rest, nil
	}
	text := func(head []byte) any { return string(head) }
	bytes := func(head []byte) any { return append([]byte(nil), head...) }
	array := func(n int) (any, []byte, error) {
		items := make([]any, 0, min(n, 1024))
		for range n {
			item, left, err := decodeNested(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			items, rest = append(items, item), left
		}
		return items, rest, nil
	}
	object := func(n int) (any, []byte, error) {
		fields := map[string]any{}
		for range n {
			key, left, err := decodeNested(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			value, left, err := decodeNested(left, depth+1)
			if err != nil {
				return nil, nil, err
			}
			fields[fmt.Sprint(key)], rest = value, left
		}
		return fields, rest, nil
	}

	switch {
	case code <= 0x7f:
		return int64(code), rest, nil
	case code >= 0xe0:
		return int64(int8(code)), rest, nil
	case code >= 0xa0 && code <= 0xbf:
		head, err := need(int(code & 0x1f))
		return string(head), rest, err
	case code >= 0x90 && code <= 0x9f:
		return array(int(code & 0x0f))
	case code >= 0x80 && code <= 0x8f:
		return object(int(code & 0x0f))
	}
	switch code {
	case 0xc0:
		return nil, rest, nil
	case 0xc2, 0xc3:
		return code == 0xc3, rest, nil
	case 0xc4, 0xc5, 0xc6:
		return sized(1<<(code-0xc4), bytes)
	case 0xd9, 0xda, 0xdb:
		return sized(1<<(code-0xd9), text)
	case 0xca:
		v, err := unsigned(4)
		return float64(math.Float32frombits(uint32(v))), rest, err
	case 0xcb:
		v, err := unsigned(8)
		return math.Float64frombits(v), rest, err
	case 0xcc, 0xcd, 0xce, 0xcf:
		v, err := unsigned(1 << (code - 0xcc))
		return int64(v), rest, err
	case 0xd0:
		v, err := unsigned(1)
		return int64(int8(v)), rest, err
	case 0xd1:
		v, err := unsigned(2)
		return int64(int16(v)), rest, err
	case 0xd2:
		v, err := unsigned(4)
		return int64(int32(v)), rest, err
	case 0xd3:
		v, err := unsigned(8)
		return int64(v), rest, err
	case 0xdc, 0xdd:
		n, err := unsigned(2 << (code - 0xdc))
		if err != nil {
			return nil, nil, err
		}
		return array(int(n))
	case 0xde, 0xdf:
		n, err := unsigned(2 << (code - 0xde))
		if err != nil {
			return nil, nil, err
		}
		return object(int(n))
	}
	return nil, nil, fmt.Errorf("nt4: MessagePack code 0x%02x is not supported", code)
}

// DecodeMessagePack reads one MessagePack value, such as the raw value of a server's "$pub$" topic. It returns
// nil when data is not one.
func DecodeMessagePack(data []byte) any {
	value, _, err := decodeValue(data)
	if err != nil {
		return nil
	}
	return value
}
