package annotate

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
)

type read struct {
	kinds  map[string]string
	values map[string][]sample
	first  int64
}

// readBack reads a log with every kind that this package writes, and doubles as raw bytes.
func readBack(t *testing.T, log []byte) read {
	result := read{map[string]string{}, map[string][]sample{}, -1}
	names := map[uint32]string{}
	at := 12 + int(binary.LittleEndian.Uint32(log[8:]))
	number := func(count int) (value uint64) {
		for i := range count {
			value |= uint64(log[at+i]) << (8 * i)
		}
		at += count
		return value
	}
	for at < len(log) {
		sizes := log[at]
		at++
		id, size := uint32(number(int(sizes&3)+1)), int(number(int(sizes>>2&3)+1))
		time := int64(number(int(sizes>>4&7) + 1))
		payload := log[at : at+size]
		at += size
		if id == 0 {
			if payload[0] == 0 {
				name := nameIn(payload)
				about := binary.LittleEndian.Uint32(payload[1:])
				_, taken := names[about]
				require.False(t, taken, "two entries have one number")
				names[about] = name
				rest := payload[startBytes+4+len(name):]
				result.kinds[name] = string(rest[4 : 4+binary.LittleEndian.Uint32(rest)])
			}
			continue
		}
		if result.first < 0 || time < result.first {
			result.first = time
		}
		var value any
		switch name := names[id]; result.kinds[name] {
		case "string":
			value = string(payload)
		case "boolean":
			value = payload[0] == 1
		case "string[]":
			list := []string{}
			for rest := payload[4:]; len(rest) > 0; {
				length := binary.LittleEndian.Uint32(rest)
				list, rest = append(list, string(rest[4:4+length])), rest[4+length:]
			}
			value = list
		}
		result.values[names[id]] = append(result.values[names[id]], sample{time, value})
	}
	return result
}

func robotLog() []byte {
	var log bytes.Buffer
	log.WriteString("WPILOG\x00\x01\x02\x00\x00\x00{}")
	out := bufio.NewWriter(&log)
	writeEntry(out, 7, entry{"NT:/Galaxia/Code/GitBranch", []sample{{100_000_000, "main"}, {130_000_000, "main"}}})
	_ = out.Flush()
	return log.Bytes()
}

var notes = Notes{
	StartUs: 103_000_000, Seconds: 30,
	Marks:     []Text{{20, "it\nshook"}, {5, ""}, {-60, ""}},
	Modes:     []Text{{0, "Autonomous"}, {15, "Driving"}},
	Practice:  []Text{{0, "Autonomous"}},
	Match:     []Text{{0, "Shift 1"}},
	Batteries: []Text{{0, "Battery 3"}},
	Codes:     []Code{{At: 0, Commit: "1a2b3c4d5", Branch: "arm", Changed: true}},
	Limits:    []Text{{12, "/Arm/Current"}},
	Cameras: []Camera{
		{"Stage/left", []Span{{-3, 10}, {14, 33}}}, {"Whole", []Span{{-3, 12}, {12.2, 33}}}, {"Gone", nil},
		{"Late", []Span{{8, 33}}},
	},
}

func annotated(t *testing.T, log []byte, notes Notes) []byte {
	var out bytes.Buffer
	require.NoError(t, Write(&out, bytes.NewReader(log), notes))
	return out.Bytes()
}

func TestNotesInLog(t *testing.T) {
	log := robotLog()
	made := annotated(t, log, notes)
	assert.True(t, bytes.HasPrefix(made, log), "what was in the log stays as it is")
	found := readBack(t, made)
	assert.EqualValues(t, 100_000_000, found.first, "an earlier value would move every film")

	const at0 = 103_000_000
	values := func(name string) []sample { return found.values[Prefix+name] }
	assert.Equal(t, []sample{{100_000_000, "Mark 1"}, {at0 + 5e6, "Mark 2"}, {at0 + 20e6, "Mark 3: it shook"}}, values("Mark"))
	assert.Equal(t, []sample{{at0, "Autonomous"}, {at0 + 15e6, "Driving"}}, values("Mode"))
	assert.Equal(t, []sample{{at0, "Battery 3"}}, values("Battery"))
	assert.Equal(t, []sample{{at0, "1a2b3c4d5"}}, values("Code/Commit"))
	assert.Equal(t, []sample{{at0, true}}, values("Code/NotCommitted"))
	assert.Equal(t, []sample{{100_000_000, true}, {at0 + 10e6, false}, {at0 + 14e6, true}}, values("Filmed/Stage-left"))
	assert.Equal(t, []sample{{100_000_000, true}}, values("Filmed/Whole"))
	assert.Equal(t, []sample{{100_000_000, true}, {at0, false}}, values("Filmed/Gone"))
	assert.Equal(t, []sample{{100_000_000, true}, {at0, false}, {at0 + 8e6, true}}, values("Filmed/Late"))
	assert.Equal(t, []sample{{100_000_000, "Alerts"}}, values("Alerts/.type"))
	assert.Equal(t, "string[]", found.kinds[Prefix+"Alerts/warnings"])
	warnings := values("Alerts/warnings")
	assert.Equal(t, sample{100_000_000, []string{"Mark 1"}}, warnings[0])
	assert.Equal(t, []string{"No film from Gone"}, warnings[len(warnings)-2].value)
	assert.Empty(t, warnings[len(warnings)-1].value)
}

func TestSameNotesSameLog(t *testing.T) {
	log := robotLog()
	made := annotated(t, log, notes)
	assert.Equal(t, made, annotated(t, log, notes))
	assert.Equal(t, made, annotated(t, made, notes), "made again from its own result")
	assert.Equal(t, log, annotated(t, made, Notes{}), "nothing of ours stays")

	other := notes
	other.Marks = notes.Marks[:2]
	assert.NotEqual(t, notes.Fingerprint(), other.Fingerprint())
	assert.Equal(t, notes.Fingerprint(), Notes(notes).Fingerprint())
}

func TestOddLogs(t *testing.T) {
	log := robotLog()
	broken := append(bytes.Clone(log), 0x7f, 7, 0, 0)
	assert.Equal(t, annotated(t, log, notes), annotated(t, broken, notes), "a log that breaks off")

	empty := []byte("WPILOG\x00\x01\x00\x00\x00\x00")
	assert.Equal(t, empty, annotated(t, empty, notes), "a log without a value")

	for _, no := range []string{"", "WPILOG", "MP4 and not a log"} {
		assert.Error(t, Write(&bytes.Buffer{}, strings.NewReader(no), notes))
	}
}

// With GALAXIA_ANNOTATED set, the log is written there, to be opened with other programs.
func TestWriteForOthers(t *testing.T) {
	path := os.Getenv("GALAXIA_ANNOTATED")
	if path == "" {
		t.Skip("GALAXIA_ANNOTATED is not set")
	}
	require.NoError(t, os.WriteFile(path, annotated(t, robotLog(), notes), 0o644))
}
