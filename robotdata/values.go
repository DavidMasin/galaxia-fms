package robotdata

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
)

const (
	// A list is shown as single values up to this many, enough for the modules and joints of a robot.
	mostParts = 16
	// Between the name of a topic and the part of its value, as in "/Robot/Pose#x".
	partMark = "#"
)

// structParts are the numbers in WPILib's small structs that people want to see on a graph. An angle is in radians on
// the robot and in degrees here.
var structParts = map[string][]struct {
	name   string
	at     int
	degree bool
}{
	"struct:Pose2d":               {{"x", 0, false}, {"y", 8, false}, {"degrees", 16, true}},
	"struct:Transform2d":          {{"x", 0, false}, {"y", 8, false}, {"degrees", 16, true}},
	"struct:Translation2d":        {{"x", 0, false}, {"y", 8, false}},
	"struct:Rotation2d":           {{"degrees", 0, true}},
	"struct:ChassisSpeeds":        {{"vx", 0, false}, {"vy", 8, false}, {"degrees/s", 16, true}},
	"struct:SwerveModuleState":    {{"speed", 0, false}, {"degrees", 8, true}},
	"struct:SwerveModulePosition": {{"distance", 0, false}, {"degrees", 8, true}},
}

// part is one thing that can be shown by itself: a whole topic, or one number out of it.
type part struct {
	name  string
	kind  string // number, flag or text.
	value any    // float64, bool or string.
}

// partsOf splits a value into what can be shown. Bytes that nobody here can read give nothing.
func partsOf(name, kind string, value any) []part {
	switch value := value.(type) {
	case bool:
		return []part{{name, "flag", value}}
	case string:
		return []part{{name, "text", value}}
	case float64, int64:
		number, _ := asFloat(value)
		return []part{{name, "number", number}}
	case []any:
		if kind == "string[]" {
			lines := make([]string, 0, len(value))
			for _, item := range value {
				line, _ := item.(string)
				lines = append(lines, line)
			}
			return []part{{name, "text", strings.Join(lines, "\n")}}
		}
		parts := []part{}
		for i, item := range value {
			if i == mostParts {
				break
			}
			parts = append(parts, partsOf(name+partMark+strconv.Itoa(i), "", item)...)
		}
		return parts
	case []byte:
		return structPartsOf(name, kind, value)
	}
	return nil
}

func structPartsOf(name, kind string, data []byte) []part {
	one, isList := strings.CutSuffix(kind, "[]")
	fields := structParts[one]
	if fields == nil {
		return nil
	}
	size := fields[len(fields)-1].at + 8
	parts := []part{}
	for i := 0; len(data) >= size && i < mostParts; i++ {
		prefix := name + partMark
		if isList {
			prefix += strconv.Itoa(i) + "."
		}
		for _, field := range fields {
			number := math.Float64frombits(binary.LittleEndian.Uint64(data[field.at:]))
			if field.degree {
				number *= 180 / math.Pi
			}
			parts = append(parts, part{prefix + field.name, "number", number})
		}
		if data = data[size:]; !isList {
			break
		}
	}
	return parts
}

// topicOf is the topic that a part belongs to.
func topicOf(name string) string {
	topic, _, _ := strings.Cut(name, partMark)
	return topic
}

// hidden topics are what a server says about itself, and what dashboards and data types keep for themselves.
func hidden(name string) bool {
	return strings.HasPrefix(name, "$") || strings.Contains(name, "/.")
}

// showable is a number as JSON can have it. Not a number and infinity are not known.
func showable(value any) any {
	if number, ok := value.(float64); ok && (math.IsNaN(number) || math.IsInf(number, 0)) {
		return nil
	}
	return value
}
