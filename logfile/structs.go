package logfile

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
)

// A log has the description of every struct in it, so that any of them can be read: "double x;Rotation2d angle".

const (
	mostFields   = 64 // Numbers of one struct.
	deepestNests = 8
	mostItems    = 16 // Of an array, as robotdata does it.
)

var sizes = map[string]int{"bool": 1, "char": 1, "int8": 1, "uint8": 1, "int16": 2, "uint16": 2, "int32": 4, "uint32": 4,
	"int64": 8, "uint64": 8, "float": 4, "float32": 4, "double": 8, "float64": 8}

// field is one number in a struct's bytes.
type field struct {
	name string
	kind string
	at   int
	// bits is not zero for a number that shares its bytes with others.
	bits, shift int
}

type layout struct {
	fields []field
	size   int
}

// layoutOf works out where a struct's numbers are. It gives false for one that is not described, or not understood: half
// of an understanding would show wrong numbers.
func layoutOf(schemas map[string]string, name string, depth int) (layout, bool) {
	schema, ok := schemas[name]
	if !ok || depth > deepestNests {
		return layout{}, false
	}
	var result layout
	bitsUsed, bitsSize := 0, 0 // Of the bytes that small numbers share, which begin at result.size - bitsSize.
	for declaration := range strings.SplitSeq(schema, ";") {
		declaration = strings.TrimSpace(declaration)
		if strings.HasPrefix(declaration, "enum") {
			_, after, found := strings.Cut(declaration, "}")
			if !found {
				return layout{}, false
			}
			declaration = strings.TrimSpace(after)
		}
		if declaration == "" {
			continue
		}
		space := strings.IndexAny(declaration, " \t\n")
		if space < 0 {
			return layout{}, false
		}
		kind, member := declaration[:space], strings.TrimSpace(declaration[space:])
		if before, width, isBits := strings.Cut(member, ":"); isBits {
			bits, err := strconv.Atoi(strings.TrimSpace(width))
			size := sizes[kind]
			if err != nil || size == 0 || bits < 1 || bits > size*8 || kind == "float" || kind == "double" {
				return layout{}, false
			}
			// They share their bytes with the one before if it is as large and has room; a bool goes into any.
			if bitsSize == 0 || bitsUsed+bits > bitsSize*8 || kind != "bool" && size != bitsSize {
				result.size += size
				bitsUsed, bitsSize = 0, size
			}
			result.fields = append(result.fields, field{strings.TrimSpace(before), kind, result.size - bitsSize,
				bits, bitsUsed})
			result.fields[len(result.fields)-1].kind = kindOfBits(kind, bitsSize)
			bitsUsed += bits
			continue
		}
		bitsUsed, bitsSize = 0, 0
		count, isArray := 1, false
		if before, length, found := strings.Cut(member, "["); found {
			var err error
			if count, err = strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(length), "]"))); err != nil ||
				count < 1 || count > 1<<16 {
				return layout{}, false
			}
			member, isArray = strings.TrimSpace(before), true
		}
		one := layout{fields: []field{{kind: kind}}, size: sizes[kind]}
		if one.size == 0 {
			if one, ok = layoutOf(schemas, kind, depth+1); !ok {
				return layout{}, false
			}
		}
		if one.size*count > 1<<20 {
			return layout{}, false
		}
		for i := range min(count, mostItems) {
			if kind == "char" {
				break // Text, which has no place on a graph.
			}
			name := member
			if isArray {
				name += "." + strconv.Itoa(i)
			}
			for _, inner := range one.fields {
				inner.at += result.size + i*one.size
				if inner.name = strings.TrimSuffix(name+"."+inner.name, "."); len(result.fields) < mostFields {
					result.fields = append(result.fields, inner)
				}
			}
		}
		result.size += one.size * count
	}
	return result, result.size > 0
}

// kindOfBits names what the shared bytes are read as; a bool keeps its name, for the graph.
func kindOfBits(kind string, size int) string {
	if kind == "bool" {
		return "bool" + strconv.Itoa(size*8)
	}
	return kind
}

// read gives a field's number or flag.
func (field field) read(data []byte) any {
	data = data[field.at:]
	switch field.kind {
	case "float", "float32":
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(data)))
	case "double", "float64":
		return math.Float64frombits(binary.LittleEndian.Uint64(data))
	}
	size := sizes[field.kind]
	flag := strings.HasPrefix(field.kind, "bool")
	if flag {
		size = 1
		if bits, err := strconv.Atoi(field.kind[4:]); err == nil {
			size = bits / 8
		}
	}
	var number uint64
	for i := range size {
		number |= uint64(data[i]) << (8 * i)
	}
	bits := size * 8
	if field.bits > 0 {
		number, bits = number>>field.shift&(1<<field.bits-1), field.bits
	}
	if flag {
		return number != 0
	}
	if strings.HasPrefix(field.kind, "int") {
		return float64(int64(number<<(64-bits)) >> (64 - bits))
	}
	return float64(number)
}
