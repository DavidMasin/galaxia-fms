// Package logfile reads a robot's log that somebody brings: when the robot was enabled in it, what time of day that was,
// and its values. The file is read as it comes, once for a look at all of it and once for each stretch that is shown, so
// that its size does not matter.
package logfile

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"io"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// The camera program makes one film of a robot that is enabled again so soon, so it is one stretch here too.
	sameEnable = 5 * time.Second
	// The flags of one change are written one after the other, not at once.
	oneChange = 60 * time.Millisecond
	// A robot writes all the time, so a value that is further from the one before has a time that cannot be.
	longestGap   = 24 * time.Hour
	enoughApart  = 100
	mostEnables  = 10000
	mostNames    = 20000
	mostUnread   = 20
	ntPrefix     = "NT:"
	schemaPrefix = "/.schema/struct:"
	schemaKind   = "structschema"
	ownProgram   = "Galaxia FMS"
	longestStart = 1 << 20 // Of what a log says about itself at its start.
)

// ErrNotALog is for a file of another kind.
var ErrNotALog = errors.New("This is not a WPILib log. The robot writes them with the ending .wpilog")

// Mode is what the robot was from a moment on: robotdata's modes, or "disabled".
type Mode struct {
	Mode string
	AtUs int64
}

// Enable is a time that the robot was enabled, with the short breaks in it, as between autonomous and driving.
type Enable struct {
	StartUs, EndUs int64
	Modes          []Mode
}

// Seconds is its length.
func (enable Enable) Seconds() float64 { return float64(enable.EndUs-enable.StartUs) / 1e6 }

// Name is a value that the log has.
type Name struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // number or flag.
}

// ClockSource is where the time of day in a log is from.
type ClockSource string

const (
	ClockNone  ClockSource = ""
	ClockName  ClockSource = "name"  // Only the file's name says it, and that is when the robot met its Driver Station.
	ClockRobot ClockSource = "robot" // The robot wrote down the time of day, by its own clock.
	ClockField ClockSource = "field" // Galaxia did, by the clock of the FMS's computer.
)

type anchor struct{ atUs, wallUs int64 }

// Log is what a look at all of a file found.
type Log struct {
	Bytes   int64
	FirstUs int64
	LastUs  int64
	Enables []Enable
	// NeverEnabled: it was not, or the log does not say so. All of the log is the one stretch then, without modes.
	NeverEnabled bool
	Names        []Name   // Numbers and flags.
	Unread       []string // Types that nobody here can read, and that are left out.
	Damaged      bool     // A part of it could not be read, or has times that cannot be.
	Clock        ClockSource
	Code         robotdata.Code

	anchors []anchor
	layouts map[string]layout // Of the structs in it that robotdata does not know.
	direct  map[string]bool   // Names that the program logged itself; the copy that NetworkTables has is left out.
}

// Wall is the time of day at a moment of the log; its zero when nothing says it.
func (found *Log) Wall(atUs int64) time.Time {
	if len(found.anchors) == 0 {
		return time.Time{}
	}
	// The robot is told the time only after a while. What it wrote last is what counts, and near it is better than far.
	last := found.anchors[len(found.anchors)-1]
	best := last
	for _, one := range found.anchors {
		if abs(one.atUs-atUs) < abs(best.atUs-atUs) && abs((one.wallUs-one.atUs)-(last.wallUs-last.atUs)) < 2e6 {
			best = one
		}
	}
	return time.UnixMicro(best.wallUs + atUs - best.atUs)
}

func abs(value int64) int64 { return max(value, -value) }

// clock finds the times in a log that cannot be. It believes the values that agree with each other, so that one wrong time
// at the start does not spoil all of the log.
type clock struct {
	lastUs, apartUs int64
	apart           int
}

// believes says whether a time can be, and whether everything before it was wrong instead.
func (clock *clock) believes(atUs int64) (ok, anew bool) {
	near := func(otherUs int64) bool { return abs(atUs-otherUs) <= longestGap.Microseconds() }
	switch {
	case atUs < 0:
		return false, false
	case atUs == 0: // Some programs give what they write at the start no time.
		return true, false
	case clock.lastUs == 0 || near(clock.lastUs):
		clock.lastUs, clock.apart = atUs, 0
		return true, false
	}
	if clock.apart == 0 || !near(clock.apartUs) {
		clock.apart = 0
	}
	clock.apart++
	clock.apartUs = atUs
	if clock.apart < enoughApart {
		return false, false
	}
	clock.lastUs, clock.apart = atUs, 0
	return true, true
}

// countingReader counts, and ends early when somebody has seen enough.
type countingReader struct {
	io.Reader
	bytes  int64
	enough bool
}

func (reader *countingReader) Read(data []byte) (int, error) {
	if reader.enough {
		return 0, io.EOF
	}
	count, err := reader.Reader.Read(data)
	reader.bytes += int64(count)
	return count, err
}

// begin reads what a log says about itself, and gives a reader for all of it.
func begin(from io.Reader) (about string, reader io.Reader, err error) {
	head := make([]byte, 12)
	if _, err := io.ReadFull(from, head); err != nil || string(head[:6]) != "WPILOG" {
		return "", nil, ErrNotALog
	}
	length := binary.LittleEndian.Uint32(head[8:])
	if length > longestStart {
		return "", nil, ErrNotALog
	}
	extra := make([]byte, length)
	if _, err := io.ReadFull(from, extra); err != nil {
		return "", nil, ErrNotALog
	}
	return string(extra), io.MultiReader(bytes.NewReader(append(head, extra...)), from), nil
}

// Look reads all of a log. name is that of the file, which can say when it was made.
func Look(from io.Reader, name string) (*Log, error) {
	counting := &countingReader{Reader: from}
	about, reader, err := begin(counting)
	if err != nil {
		return nil, err
	}
	found := &Log{layouts: map[string]layout{}, direct: map[string]bool{}, FirstUs: math.MaxInt64}
	names, schemas := map[string]string{}, map[string]string{}
	type longest struct {
		kind string
		size int
	}
	seen, unknown := map[string]int{}, map[string]longest{}
	controls := controls{}
	var clockRank int
	var times clock
	err = robotdata.ReadLog(reader, func(robotdata.Entry) bool { return true },
		func(entry robotdata.Entry, atUs int64, value any) {
			if entry.Kind == schemaKind {
				if data, ok := value.([]byte); ok {
					if _, of, ok := strings.Cut(entry.Name, schemaPrefix); ok {
						schemas[of] = string(data)
					}
				}
				return // They can have a time of their own, or none.
			}
			ok, anew := times.believes(atUs)
			if !ok {
				found.Damaged = true
				return
			}
			if anew {
				found.FirstUs, found.LastUs, found.anchors, clockRank = math.MaxInt64, 0, nil, 0
				controls.places = nil
			}
			if atUs > 0 {
				found.FirstUs, found.LastUs = min(found.FirstUs, atUs), max(found.LastUs, atUs)
			}
			controls.take(entry, atUs, value)
			if wall, rank := wallOf(entry, value); rank > 0 && rank >= clockRank {
				if rank > clockRank {
					clockRank, found.anchors = rank, nil
				}
				found.anchor(atUs, wall)
			}
			size := sizeOf(value)
			if before, known := seen[entry.Name]; known && size <= before {
				return
			}
			seen[entry.Name] = size
			shown, direct := strings.CutPrefix(entry.Name, ntPrefix)
			if hidden(shown) {
				return
			}
			if !direct {
				found.direct[shown] = true
			}
			found.Code.Take(shown, value)
			if _, isBytes := value.([]byte); isBytes && !robotdata.KnowsStruct(entry.Kind) {
				unknown[shown] = longest{entry.Kind, size}
				return
			}
			for _, part := range robotdata.PartsOf(robotdata.Entry{Name: shown, Kind: entry.Kind}, value) {
				if part.Kind != "text" && len(names) < mostNames {
					names[part.Name] = part.Kind
				}
			}
		})
	if err != nil {
		found.Damaged = true
	}
	found.Bytes = counting.bytes
	if found.FirstUs > found.LastUs {
		found.FirstUs = found.LastUs
	}
	for name, one := range unknown {
		if kind, isStruct := strings.CutPrefix(strings.TrimSuffix(one.kind, "[]"), "struct:"); isStruct {
			if layout, ok := layoutOf(schemas, kind, 0); ok {
				found.layouts[kind] = layout
			}
		}
		parts := found.structParts(name, one.kind, make([]byte, one.size))
		if parts == nil && one.size > 0 && len(found.Unread) < mostUnread && !slices.Contains(found.Unread, one.kind) {
			found.Unread = append(found.Unread, one.kind)
		}
		for _, part := range parts {
			if len(names) < mostNames {
				names[part.Name] = part.Kind
			}
		}
	}
	slices.Sort(found.Unread)
	for name, kind := range names {
		found.Names = append(found.Names, Name{name, kind})
	}
	slices.SortFunc(found.Names, func(a, b Name) int { return robotdata.ByTopic(a.Name, b.Name) })
	if found.Enables = controls.enables(found.LastUs); len(found.Enables) == 0 {
		found.NeverEnabled, found.Enables = true, []Enable{{StartUs: found.FirstUs, EndUs: found.LastUs}}
	}
	switch {
	case len(found.anchors) > 0 && strings.Contains(about, ownProgram):
		found.Clock = ClockField
	case len(found.anchors) > 0:
		found.Clock = ClockRobot
	default:
		if at, ok := timeInName(name); ok {
			found.Clock, found.anchors = ClockName, []anchor{{found.FirstUs, at.UnixMicro()}}
		}
	}
	return found, nil
}

// hidden names are what a server says about itself, and what dashboards keep for themselves.
func hidden(name string) bool {
	return strings.HasPrefix(name, "$") || strings.Contains(name, "/.") || name == "systemTime"
}

func sizeOf(value any) int {
	switch value := value.(type) {
	case []any:
		return len(value)
	case []byte:
		return len(value)
	}
	return 0
}

const mostAnchors = 5000

func (found *Log) anchor(atUs int64, wallUs int64) {
	if len(found.anchors) >= mostAnchors { // One in two is as good.
		kept := found.anchors[:0]
		for i, one := range found.anchors {
			if i%2 == 0 {
				kept = append(kept, one)
			}
		}
		found.anchors = kept
	}
	// The first after a while is enough: some programs write it in every loop.
	if last := len(found.anchors) - 1; last >= 0 && atUs-found.anchors[last].atUs < 1e6 &&
		abs(wallUs-atUs-found.anchors[last].wallUs+found.anchors[last].atUs) < 1e5 {
		return
	}
	found.anchors = append(found.anchors, anchor{atUs, wallUs})
}

// wallOf is the time of day in microseconds, if this value is one, and how much it is to be believed.
func wallOf(entry robotdata.Entry, value any) (int64, int) {
	number, ok := value.(int64)
	if !ok || number < 1577836800e6 { // Before 2020 it is a clock that nobody has set.
		return 0, 0
	}
	if entry.Name == "systemTime" { // From WPILib's own log.
		return number, 2
	}
	if strings.HasSuffix(strings.ToLower(entry.Name), "/epochtimemicros") {
		return number, 1
	}
	return 0, 0
}

var namedTime = regexp.MustCompile(`(20\d\d)-?(\d\d)-?(\d\d)[_T ](\d\d)-?(\d\d)-?(\d\d)`)

// timeInName is the UTC time that WPILib puts into a file's name.
func timeInName(name string) (time.Time, bool) {
	parts := namedTime.FindStringSubmatch(filepath.Base(name))
	if parts == nil {
		return time.Time{}, false
	}
	at, err := time.Parse("20060102150405", strings.Join(parts[1:], ""))
	return at, err == nil
}

// controls collects when the robot was enabled, from every place that says it, and takes the best one in the end.
type controls struct {
	places map[string]*place
}

type place struct {
	rank    int
	flags   map[string]bool // For those that write one flag for each thing.
	changes []change
}

type change struct {
	atUs  int64
	state robotdata.Control
}

func (controls *controls) take(entry robotdata.Entry, atUs int64, value any) {
	name, copied := strings.CutPrefix(entry.Name, ntPrefix)
	lower := "/" + strings.ToLower(strings.TrimPrefix(name, "/"))
	leaf := lower[strings.LastIndexAny(lower, "/:")+1:]
	folder := lower[:len(lower)-len(leaf)]
	rank := 0
	var state robotdata.Control
	at := func(rank int) *place {
		if controls.places == nil {
			controls.places = map[string]*place{}
		}
		if controls.places[folder] == nil {
			controls.places[folder] = &place{rank: rank, flags: map[string]bool{}}
		}
		return controls.places[folder]
	}
	var where *place
	switch {
	case leaf == "fmscontrolword" || leaf == "controlword":
		var ok bool
		if state, ok = robotdata.ControlOf(entry.Kind, value); !ok {
			return
		}
		if rank = 3; copied {
			rank = 1 // It comes some time after.
		}
		where = at(rank)
	case strings.HasSuffix(folder, "/ds:") || strings.HasSuffix(folder, "/driverstation/"):
		flag, ok := value.(bool)
		if !ok || leaf != "enabled" && leaf != "autonomous" && leaf != "test" {
			return
		}
		if rank = 2; strings.HasSuffix(folder, "/ds:") {
			rank = 4 // WPILib's own.
		}
		where = at(rank)
		where.flags[leaf] = flag
		if _, known := where.flags["enabled"]; !known {
			return
		}
		state = robotdata.Control{Enabled: where.flags["enabled"], Mode: robotdata.ModeTeleop}
		if where.flags["autonomous"] {
			state.Mode = robotdata.ModeAuto
		} else if where.flags["test"] {
			state.Mode = robotdata.ModeTest
		}
	default:
		return
	}
	last := len(where.changes) - 1
	if last >= 0 && where.changes[last].state == state {
		return
	}
	if last >= 0 && atUs-where.changes[last].atUs < oneChange.Microseconds() {
		where.changes[last].state = state
		if last > 0 && where.changes[last-1].state == state {
			where.changes = where.changes[:last]
		}
		return
	}
	where.changes = append(where.changes, change{atUs, state})
}

func (controls *controls) enables(endUs int64) []Enable {
	var best []Enable
	rank := 0
	for _, folder := range slices.Sorted(maps.Keys(controls.places)) {
		place := controls.places[folder]
		if enables := place.enables(endUs); len(enables) > 0 && place.rank > rank {
			best, rank = enables, place.rank
		}
	}
	return best
}

func (place *place) enables(endUs int64) []Enable {
	var enables []Enable
	on := false
	for i, change := range place.changes {
		until := endUs
		if i+1 < len(place.changes) {
			until = place.changes[i+1].atUs
		}
		until = max(until, change.atUs)
		if !change.state.Enabled {
			if on {
				last := &enables[len(enables)-1]
				last.Modes = append(last.Modes, Mode{"disabled", change.atUs})
			}
			on = false
			continue
		}
		last := len(enables) - 1
		if last < 0 || !on && change.atUs-enables[last].EndUs > sameEnable.Microseconds() {
			if len(enables) == mostEnables {
				break
			}
			enables = append(enables, Enable{StartUs: change.atUs})
			last++
		}
		mode := cmp.Or(change.state.Mode, robotdata.ModeTeleop)
		enables[last].Modes = append(enables[last].Modes, Mode{mode, change.atUs})
		enables[last].EndUs = until
		on = true
	}
	return enables
}

// structParts reads a struct, or a list of them, by the description in the log; nil without one.
func (found *Log) structParts(name, kind string, data []byte) []robotdata.Part {
	plain, isStruct := strings.CutPrefix(kind, "struct:")
	if !isStruct {
		return nil
	}
	plain, isList := strings.CutSuffix(plain, "[]")
	layout, ok := found.layouts[plain]
	if !ok {
		return nil
	}
	parts := []robotdata.Part{}
	for i := 0; len(data) >= layout.size && i < mostItems; i++ {
		prefix := name + robotdata.PartMark
		if isList {
			prefix += itoa(i) + "."
		}
		for _, field := range layout.fields {
			value, kind := field.read(data), "number"
			if _, isFlag := value.(bool); isFlag {
				kind = "flag"
			}
			parts = append(parts, robotdata.Part{Name: prefix + field.name, Kind: kind, Value: value})
		}
		if data = data[layout.size:]; !isList {
			break
		}
	}
	return parts
}
