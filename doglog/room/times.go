package room

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// When each picture of a film is shown, read from its index. It is how a smaller copy is checked: a moment in the robot's
// log has to be the same moment in both.

const (
	mostIndexBytes = 64 << 20
	// A millisecond of rounding between two ways of counting time is nothing: pictures are 33 apart.
	sameWithin = 0.0015
)

var errNoTimes = errors.New("its index cannot be read")

// sameTimes says whether the copy has exactly the film's pictures, at the same times.
func sameTimes(film, smaller string) error {
	want, err := pictureTimes(film)
	if err != nil {
		return fmt.Errorf("the film: %w", err)
	}
	got, err := pictureTimes(smaller)
	if err != nil {
		return fmt.Errorf("the copy: %w", err)
	}
	if len(want) == 0 || len(want) != len(got) {
		return fmt.Errorf("the film has %d pictures and the copy %d", len(want), len(got))
	}
	for i := range want {
		if math.Abs(want[i]-got[i]) > sameWithin {
			return fmt.Errorf("picture %d is at %.3f s in the film and at %.3f s in the copy", i, want[i], got[i])
		}
	}
	return nil
}

// pictureTimes gives the time of each picture, in seconds since the film's start, in the order they are stored.
func pictureTimes(path string) ([]float64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	index, err := readIndex(file)
	if err != nil {
		return nil, err
	}
	movieScale := scaleOf(inside(index, "mvhd"))
	if track := pictures(index); track != nil {
		scale := scaleOf(inside(track, "mdia", "mdhd"))
		if scale == 0 || movieScale == 0 {
			return nil, errNoTimes
		}
		shift := editShift(inside(track, "edts", "elst"), scale, movieScale)
		lengths, err := runs(inside(track, "mdia", "minf", "stbl", "stts"))
		if err != nil {
			return nil, err
		}
		// Without this table every picture is shown when it is decoded.
		var later []uint32
		if table := inside(track, "mdia", "minf", "stbl", "ctts"); table != nil {
			if later, err = runs(table); err != nil || len(later) != len(lengths) {
				return nil, errNoTimes
			}
		}
		times, at := make([]float64, len(lengths)), int64(0)
		for i, length := range lengths {
			shown := at
			if later != nil {
				shown += int64(int32(later[i]))
			}
			times[i] = float64(shown)/scale + shift
			at += int64(length)
		}
		return times, nil
	}
	return nil, errNoTimes
}

// pictures gives the film's track with the pictures; nil without one.
func pictures(index []byte) []byte {
	for _, track := range all(index, "trak") {
		if handler := inside(track, "mdia", "hdlr"); len(handler) >= 12 && string(handler[8:12]) == "vide" {
			return track
		}
	}
	return nil
}

func readIndex(file *os.File) ([]byte, error) {
	for at := int64(0); ; {
		var header [16]byte
		if _, err := file.ReadAt(header[:8], at); err != nil {
			return nil, errNoTimes
		}
		size, begins := int64(binary.BigEndian.Uint32(header[:4])), int64(8)
		if size == 1 { // The size did not fit, and follows.
			if _, err := file.ReadAt(header[8:], at+8); err != nil {
				return nil, errNoTimes
			}
			size, begins = int64(binary.BigEndian.Uint64(header[8:])), 16
		}
		if size < begins {
			return nil, errNoTimes
		}
		if string(header[4:8]) == "moov" {
			if size > mostIndexBytes {
				return nil, errNoTimes
			}
			index := make([]byte, size-begins)
			if _, err := file.ReadAt(index, at+begins); err != nil && !errors.Is(err, io.EOF) {
				return nil, errNoTimes
			}
			return index, nil
		}
		at += size
	}
}

// all gives what is in every box of a kind.
func all(data []byte, kind string) (found [][]byte) {
	for len(data) >= 8 {
		size := int64(binary.BigEndian.Uint32(data))
		if size < 8 || size > int64(len(data)) {
			return found
		}
		if string(data[4:8]) == kind {
			found = append(found, data[8:size])
		}
		data = data[size:]
	}
	return found
}

func inside(data []byte, kinds ...string) []byte {
	for _, kind := range kinds {
		found := all(data, kind)
		if len(found) == 0 {
			return nil
		}
		data = found[0]
	}
	return data
}

// scaleOf gives the parts of a second that a header (mvhd, mdhd) counts in.
func scaleOf(header []byte) float64 {
	at := 12
	if len(header) > 0 && header[0] == 1 {
		at = 20
	}
	if len(header) < at+4 {
		return 0
	}
	return float64(binary.BigEndian.Uint32(header[at:]))
}

// runs spells out a table that says "so many times this value".
func runs(table []byte) (values []uint32, err error) {
	if len(table) < 8 {
		return nil, errNoTimes
	}
	count := int64(binary.BigEndian.Uint32(table[4:]))
	table = table[8:]
	if count*8 > int64(len(table)) {
		return nil, errNoTimes
	}
	for ; count > 0; count-- {
		many, value := binary.BigEndian.Uint32(table), binary.BigEndian.Uint32(table[4:])
		if int64(len(values))+int64(many) > mostIndexBytes/4 {
			return nil, errNoTimes
		}
		for range many {
			values = append(values, value)
		}
		table = table[8:]
	}
	return values, nil
}

// editShift is how much later than its first picture's own time a film begins, in seconds: a pause before it, or a part
// of it that is skipped.
func editShift(list []byte, scale, movieScale float64) (shift float64) {
	if len(list) < 8 {
		return 0
	}
	long, count := list[0] == 1, binary.BigEndian.Uint32(list[4:])
	list = list[8:]
	for ; count > 0; count-- {
		var length, begins int64
		if long {
			if len(list) < 20 {
				return shift
			}
			length, begins = int64(binary.BigEndian.Uint64(list)), int64(binary.BigEndian.Uint64(list[8:]))
			list = list[20:]
		} else {
			if len(list) < 12 {
				return shift
			}
			length, begins = int64(binary.BigEndian.Uint32(list)), int64(int32(binary.BigEndian.Uint32(list[4:])))
			list = list[12:]
		}
		if begins >= 0 {
			return shift - float64(begins)/scale
		}
		shift += float64(length) / movieScale
	}
	return shift
}
