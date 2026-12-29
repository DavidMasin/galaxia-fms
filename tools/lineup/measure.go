package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
)

// change is a moment at which the light went on or off, in seconds.
type change struct {
	at float64
	on bool
}

var shown = regexp.MustCompile(`pts_time:\s*([-\d.]+).*?mean:\[(\d+)`)

// changesInFilm looks at every picture of a film. The times are those that a player shows, from 0.
func changesInFilm(path string) ([]change, error) {
	command := exec.Command("ffmpeg", "-hide_banner", "-nostats", "-i", path, "-fps_mode", "passthrough", "-vf",
		"scale=16:16:flags=area,format=gray,showinfo", "-f", "null", "-")
	said, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg could not read %s: %w: %s", path, err, said[max(0, len(said)-500):])
	}
	var changes []change
	before, first := false, true
	for _, line := range bytes.Split(said, []byte("\n")) {
		found := shown.FindSubmatch(line)
		if found == nil {
			continue
		}
		at, _ := strconv.ParseFloat(string(found[1]), 64)
		shade, _ := strconv.Atoi(string(found[2]))
		if on := shade > 128; on != before || first {
			if !first {
				changes = append(changes, change{at, on})
			}
			before, first = on, false
		}
	}
	if first {
		return nil, errors.New("the film has no pictures")
	}
	return changes, nil
}

// changesInLog finds a yes or no by its name in a WPILib log, in seconds since the earliest value of the log. That is what
// DogLog Studio does; it is written here once more, so that a mistake in doglog/timing is not measured with itself.
func changesInLog(log []byte, name string) ([]change, error) {
	if len(log) < 12 || string(log[:6]) != "WPILOG" {
		return nil, errors.New("this is not a WPILib log")
	}
	rest := log[12+binary.LittleEndian.Uint32(log[8:]):]
	number := func(size int) uint64 {
		value := uint64(0)
		for i := range size {
			value |= uint64(rest[i]) << (8 * i)
		}
		rest = rest[size:]
		return value
	}
	var wanted uint64
	earliest := math.Inf(1)
	var changes []change
	for len(rest) > 0 {
		sizes := int(rest[0])
		if rest = rest[1:]; len(rest) < sizes&3+sizes>>2&3+sizes>>4&7+3 {
			break
		}
		entry, size, at := number(sizes&3+1), number(sizes>>2&3+1), float64(number(sizes>>4&7+1))/1e6
		if uint64(len(rest)) < size {
			break
		}
		payload := rest[:size]
		rest = rest[size:]
		if entry == 0 {
			if payload[0] == 0 && bytes.HasPrefix(payload[9:], []byte(name)) &&
				int(binary.LittleEndian.Uint32(payload[5:])) == len(name) {
				wanted = uint64(binary.LittleEndian.Uint32(payload[1:]))
			}
			continue
		}
		earliest = min(earliest, at)
		if entry == wanted {
			on := payload[0] != 0
			if len(changes) == 0 || changes[len(changes)-1].on != on {
				changes = append(changes, change{at, on})
			}
		}
	}
	if len(changes) < 2 {
		return nil, fmt.Errorf("the log has no changes of %s", name)
	}
	for i := range changes {
		changes[i].at -= earliest
	}
	return changes[1:], nil // The first is only how it was at the start.
}

// errorsOf compares what the film shows with what the log says, in milliseconds: more than 0 when the film shows it too
// late. missing are the changes in the film that the log does not have near them.
func errorsOf(film, log []change, offset float64) (late []float64, missing int) {
	const near = 0.45 // Less than between two changes of the light.
	for _, one := range film {
		best := math.Inf(1)
		for _, other := range log {
			if off := one.at - (other.at + offset); one.on == other.on && math.Abs(off) < math.Abs(best) {
				best = off
			}
		}
		if math.Abs(best) > near {
			missing++
			continue
		}
		late = append(late, best*1000)
	}
	return late, missing
}

func middle(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	return sorted[len(sorted)/2]
}
