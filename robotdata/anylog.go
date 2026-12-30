package robotdata

import (
	"io"
	"strings"
)

// What package logfile needs to read a log that somebody brings, with the words that this package has for a robot.

// Entry is a name in a log with its type, by the log's words.
type Entry struct {
	Name string
	Kind string
}

// Part is one thing in a value that can be shown by itself: all of it, or one number out of it.
type Part struct {
	Name  string
	Kind  string // number, flag or text.
	Value any    // float64, bool or string.
}

// PartMark is between the name of a value and that of a part of it.
const PartMark = partMark

// ReadLog hands every value of a WPILib log to handle, in the order of the file. wanted says which names are of
// interest. A log that ends in the middle is read up to there; one that is damaged gives an error after what came before.
func ReadLog(reader io.Reader, wanted func(entry Entry) bool, handle func(entry Entry, atUs int64, value any)) error {
	return readLog(reader, func(entry logEntry) bool { return wanted(Entry{entry.name, entry.kind}) },
		func(entry logEntry, atUs int64, value any) { handle(Entry{entry.name, entry.kind}, atUs, value) })
}

// PartsOf splits a value into what can be shown; bytes that nobody here can read give nothing.
func PartsOf(entry Entry, value any) []Part {
	parts := partsOf(entry.Name, entry.Kind, value)
	result := make([]Part, len(parts))
	for i, one := range parts {
		result[i] = Part{one.name, one.kind, one.value}
	}
	return result
}

// KnowsStruct says whether PartsOf can read this type of struct.
func KnowsStruct(kind string) bool {
	return structParts[strings.TrimSuffix(kind, "[]")] != nil
}

// Control is whether a robot was enabled, and as what (ModeAuto, ModeTeleop or ModeTest).
type Control struct {
	Enabled bool
	Mode    string
}

// ControlOf reads WPILib's control word, the whole number up to 2026 and the struct since.
func ControlOf(kind string, value any) (Control, bool) {
	var state controlState
	switch value := value.(type) {
	case int64:
		state = oldControl(value)
	case []byte:
		if kind == "struct:ControlWord" {
			state = newControl(value)
		}
	}
	return Control{state.enabled, state.mode}, state.known
}

// Take keeps what a program says of itself in a version file, and says whether this was such a value.
func (code *Code) Take(name string, value any) bool { return code.take(name, value) }

// ByTopic sorts names as people look for them, and the parts of a value by their number.
func ByTopic(a, b string) int { return byTopic(a, b) }
