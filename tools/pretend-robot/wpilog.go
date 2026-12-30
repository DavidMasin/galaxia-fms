// The file that a robot program writes on the robot, as WPILib's DataLogManager does it: one file for each start of the
// program, under a passing name until a Driver Station is there. Written after WPILib 2027.1-1.0-beta and 2026.1.1, and
// compared with a file of the real one (testdata/). The format is in datalog/doc/datalog.adoc of WPILib.

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	flushEvery     = 250 * time.Millisecond // As WPILib. What came since is lost with the robot's power.
	namedAfter     = time.Second            // The Driver Station has to be there for so long,
	matchNameAfter = 5 * time.Second        // and an FMS, before the file is called after them.
	sysTimeEvery   = 5 * time.Second
	fileTime       = "20060102_150405"
)

// logNames are what the file calls the types that NetworkTables calls otherwise.
var logNames = map[string]string{"int": "int64", "int[]": "int64[]"}

// robotLog is the file. A nil one takes everything and writes nothing.
type robotLog struct {
	folder  string
	prefix  string // "WPILIB_" from 2027 on, "FRC_" before.
	name    string
	file    *os.File
	pending []byte
	flushed time.Time
	entries map[string]uint32
}

// newRobotLog begins a file. As on the robot, files of starts that never saw a Driver Station go.
func newRobotLog(folder string, year int) (*robotLog, error) {
	log := &robotLog{folder: folder, prefix: "WPILIB_", entries: map[string]uint32{}, flushed: time.Now()}
	if year < 2027 {
		log.prefix = "FRC_"
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	old, err := filepath.Glob(filepath.Join(folder, log.prefix+"TBD_*.wpilog"))
	if err != nil {
		return nil, err
	}
	for _, file := range old {
		if err := os.Remove(file); err != nil {
			return nil, err
		}
	}
	log.name = fmt.Sprintf("%sTBD_%016x.wpilog", log.prefix, rand.Uint64())
	log.pending = append(log.pending, "WPILOG\x00\x01\x00\x00\x00\x00"...)
	log.file, err = os.Create(filepath.Join(folder, log.name))
	return log, err
}

// rename gives the file another name. It is closed for that, because Windows renames no open file.
func (log *robotLog) rename(name string) error {
	if log == nil || name == log.name {
		return nil
	}
	if err := log.flush(); err != nil {
		return err
	}
	if err := log.file.Close(); err != nil {
		return err
	}
	from, to := filepath.Join(log.folder, log.name), filepath.Join(log.folder, name)
	if err := os.Rename(from, to); err != nil {
		return err
	}
	file, err := os.OpenFile(to, os.O_APPEND|os.O_WRONLY, 0)
	log.file, log.name = file, name
	return err
}

func (log *robotLog) flush() error {
	if log == nil {
		return nil
	}
	_, err := log.file.Write(log.pending)
	log.pending, log.flushed = log.pending[:0], time.Now()
	return err
}

// start tells of a name before its first value. The time is that of the telling, and may be later than the value's.
func (log *robotLog) start(name, kind, metadata string, atUs int64) uint32 {
	if log == nil {
		return 0
	}
	if id, known := log.entries[name]; known {
		return id
	}
	id := uint32(len(log.entries) + 1)
	log.entries[name] = id
	if other, ok := logNames[kind]; ok {
		kind = other
	}
	payload := binary.LittleEndian.AppendUint32([]byte{0}, id)
	for _, text := range []string{name, kind, metadata} {
		payload = append(binary.LittleEndian.AppendUint32(payload, uint32(len(text))), text...)
	}
	log.record(0, atUs, payload)
	return id
}

func (log *robotLog) add(name, kind, metadata string, atUs int64, value any) {
	if log == nil {
		return
	}
	log.record(log.start(name, kind, metadata, atUs), atUs, payloadOf(value))
}

func (log *robotLog) record(id uint32, atUs int64, payload []byte) {
	bytes := func(value uint64) []byte {
		count := 1
		for rest := value >> 8; rest > 0; rest >>= 8 {
			count++
		}
		return binary.LittleEndian.AppendUint64(nil, value)[:count]
	}
	entry, size, at := bytes(uint64(id)), bytes(uint64(len(payload))), bytes(uint64(atUs))
	log.pending = append(log.pending, byte(len(entry)-1|(len(size)-1)<<2|(len(at)-1)<<4))
	for _, part := range [][]byte{entry, size, at, payload} {
		log.pending = append(log.pending, part...)
	}
}

func payloadOf(value any) []byte {
	switch value := value.(type) {
	case bool:
		if value {
			return []byte{1}
		}
		return []byte{0}
	case int64:
		return binary.LittleEndian.AppendUint64(nil, uint64(value))
	case float64:
		return binary.LittleEndian.AppendUint64(nil, math.Float64bits(value))
	case string:
		return []byte(value)
	case []byte:
		return value
	case []float64:
		payload := []byte{}
		for _, one := range value {
			payload = append(payload, payloadOf(one)...)
		}
		return payload
	case []any: // Of texts only.
		payload := binary.LittleEndian.AppendUint32(nil, uint32(len(value)))
		for _, one := range value {
			text := one.(string)
			payload = append(binary.LittleEndian.AppendUint32(payload, uint32(len(text))), text...)
		}
		return payload
	}
	panic(fmt.Sprintf("no value of the pretend robot is a %T", value))
}

// lastingName is what the file is called once the Driver Station is there, and match, such as "DEMO_P3", when an FMS said it.
func (log *robotLog) lastingName(at time.Time, match string) string {
	return strings.TrimSuffix(log.prefix+at.UTC().Format(fileTime)+"_"+match, "_") + ".wpilog"
}
