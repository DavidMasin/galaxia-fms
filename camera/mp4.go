package camera

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// The cameras send a fragmented MP4, which plays as it comes. Many players cannot jump in such a file, or show how
// long it is, so a finished recording is written again as an ordinary MP4: the same pictures, with one table of where
// each of them is. Nothing is encoded again.

const (
	maxMoovBytes = 1 << 20
	// Of a sample's flags: it needs an earlier picture to be drawn.
	sampleNotSync = 0x10000
)

var errNotVideo = errors.New("not a video this can save")

// sample is one picture in a video file.
type sample struct {
	offset   int64
	size     uint32
	duration uint32
	shift    int32 // From when it is decoded to when it is shown.
	sync     bool  // Whole: a player can begin here.
}

// mp4Box is a part of an MP4: its kind, and what is in it without the header.
type mp4Box struct {
	kind string
	data []byte
}

func splitBoxes(data []byte) ([]mp4Box, error) {
	var boxes []mp4Box
	for len(data) > 0 {
		if len(data) < 8 {
			return nil, errNotVideo
		}
		size := int64(binary.BigEndian.Uint32(data))
		if size < 8 || size > int64(len(data)) {
			return nil, errNotVideo
		}
		boxes = append(boxes, mp4Box{string(data[4:8]), data[8:size]})
		data = data[size:]
	}
	return boxes, nil
}

func makeBox(kind string, parts ...[]byte) []byte {
	size := 8
	for _, part := range parts {
		size += len(part)
	}
	result := binary.BigEndian.AppendUint32(make([]byte, 0, size), uint32(size))
	result = append(result, kind...)
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

// boxAt goes down through boxes by their kinds.
func boxAt(data []byte, kinds ...string) []byte {
	for _, kind := range kinds {
		boxes, err := splitBoxes(data)
		if err != nil {
			return nil
		}
		data = nil
		for _, box := range boxes {
			if box.kind == kind {
				data = box.data
				break
			}
		}
		if data == nil {
			return nil
		}
	}
	return data
}

// fields reads big-endian numbers one after another, and remembers when there were too few.
type fields struct {
	data  []byte
	short bool
}

func (f *fields) uint32() uint32 {
	if len(f.data) < 4 {
		f.short = true
		return 0
	}
	value := binary.BigEndian.Uint32(f.data)
	f.data = f.data[4:]
	return value
}

func (f *fields) skip(bytes int) {
	if len(f.data) < bytes {
		f.short, f.data = true, nil
		return
	}
	f.data = f.data[bytes:]
}

// sampleDefaults are what holds for each picture of a fragment that does not say otherwise.
type sampleDefaults struct{ duration, size, flags uint32 }

// readMoof lists a fragment's pictures. at is where the moof box begins in the file.
func readMoof(moof []byte, at int64, defaults sampleDefaults) ([]sample, error) {
	traf := boxAt(moof, "traf")
	head := fields{data: boxAt(traf, "tfhd")}
	flags := head.uint32()
	head.skip(4) // The track.
	base := at
	if flags&0x1 != 0 {
		base = int64(head.uint32())<<32 | int64(head.uint32())
	}
	if flags&0x2 != 0 {
		head.skip(4)
	}
	for _, field := range []struct {
		flag  uint32
		value *uint32
	}{{0x8, &defaults.duration}, {0x10, &defaults.size}, {0x20, &defaults.flags}} {
		if flags&field.flag != 0 {
			*field.value = head.uint32()
		}
	}
	if head.short {
		return nil, errNotVideo
	}
	boxes, err := splitBoxes(traf)
	if err != nil {
		return nil, err
	}
	var samples []sample
	offset := base
	for _, part := range boxes {
		if part.kind != "trun" {
			continue
		}
		run := fields{data: part.data}
		flags, count := run.uint32(), run.uint32()
		if int64(count) > int64(maxBoxBytes) {
			return nil, errNotVideo
		}
		if flags&0x1 != 0 {
			offset = base + int64(int32(run.uint32()))
		}
		first := defaults.flags
		if flags&0x4 != 0 {
			first = run.uint32()
		}
		for i := range count {
			picture := sample{offset: offset, size: defaults.size, duration: defaults.duration}
			sampleFlags := defaults.flags
			if i == 0 {
				sampleFlags = first
			}
			if flags&0x100 != 0 {
				picture.duration = run.uint32()
			}
			if flags&0x200 != 0 {
				picture.size = run.uint32()
			}
			if flags&0x400 != 0 {
				sampleFlags = run.uint32()
			}
			if flags&0x800 != 0 {
				picture.shift = int32(run.uint32())
			}
			if run.short {
				return nil, errNotVideo
			}
			picture.sync = sampleFlags&sampleNotSync == 0
			samples = append(samples, picture)
			offset += int64(picture.size)
		}
	}
	return samples, nil
}

// readFragments reads the table of contents of a fragmented MP4. A file that ends in the middle, as a power cut leaves
// it, gives all the pictures that are whole.
func readFragments(file *os.File) (moov []byte, samples []sample, err error) {
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	var defaults sampleDefaults
	for at := int64(0); at+8 <= info.Size(); {
		var header [16]byte
		if _, err := file.ReadAt(header[:8], at); err != nil {
			return nil, nil, err
		}
		size, kind := int64(binary.BigEndian.Uint32(header[:4])), string(header[4:8])
		if size == 1 {
			if _, err := file.ReadAt(header[8:], at+8); err != nil {
				break
			}
			size = int64(binary.BigEndian.Uint64(header[8:]))
		}
		if size < 8 || at+size > info.Size() || at+size < at {
			break
		}
		if kind == "moov" && moov == nil || kind == "moof" {
			if size > maxMoovBytes {
				return nil, nil, errNotVideo
			}
			data := make([]byte, size-8)
			if _, err := file.ReadAt(data, at+8); err != nil {
				return nil, nil, err
			}
			if kind == "moov" {
				moov = data
				extends := fields{data: boxAt(moov, "mvex", "trex")}
				extends.skip(12)
				defaults = sampleDefaults{extends.uint32(), extends.uint32(), extends.uint32()}
			} else if moov != nil {
				found, err := readMoof(data, at, defaults)
				if err != nil {
					return nil, nil, err
				}
				samples = append(samples, found...)
			}
		}
		at += size
	}
	for len(samples) > 0 {
		last := samples[len(samples)-1]
		if last.offset >= 0 && last.offset+int64(last.size) <= info.Size() {
			break
		}
		samples = samples[:len(samples)-1]
	}
	return moov, samples, nil
}

// runs joins equal neighbours into (how many, value) pairs, as several of an MP4's tables want them.
func runs(samples []sample, value func(sample) uint32) []byte {
	var count uint32
	var table []byte
	for i, picture := range samples {
		if i > 0 && value(picture) == value(samples[i-1]) {
			binary.BigEndian.PutUint32(table[len(table)-8:], binary.BigEndian.Uint32(table[len(table)-8:])+1)
			continue
		}
		count++
		table = binary.BigEndian.AppendUint32(table, 1)
		table = binary.BigEndian.AppendUint32(table, value(picture))
	}
	return append(binary.BigEndian.AppendUint32(make([]byte, 4), count), table...)
}

// sampleTable is the stbl box for the pictures, which are all in one piece from dataAt on.
func sampleTable(descriptions []byte, samples []sample, dataAt int64) []byte {
	parts := [][]byte{
		makeBox("stsd", descriptions),
		makeBox("stts", runs(samples, func(picture sample) uint32 { return picture.duration })),
	}
	var syncs, sizes []byte
	shifted := false
	count := uint32(0)
	for i, picture := range samples {
		sizes = binary.BigEndian.AppendUint32(sizes, picture.size)
		shifted = shifted || picture.shift != 0
		if picture.sync {
			count++
			syncs = binary.BigEndian.AppendUint32(syncs, uint32(i+1))
		}
	}
	if shifted {
		// Version 1, where a shift can be negative.
		table := runs(samples, func(picture sample) uint32 { return uint32(picture.shift) })
		table[0] = 1
		parts = append(parts, makeBox("ctts", table))
	}
	number := func(values ...uint32) []byte {
		data := make([]byte, 4) // Version and flags.
		for _, value := range values {
			data = binary.BigEndian.AppendUint32(data, value)
		}
		return data
	}
	total := uint32(len(samples))
	parts = append(parts,
		makeBox("stss", number(count), syncs),
		makeBox("stsc", number(1, 1, total, 1)),
		makeBox("stsz", number(0, total), sizes),
		makeBox("co64", number(1, uint32(dataAt>>32), uint32(dataAt))),
	)
	return makeBox("stbl", parts...)
}

// withDuration changes the length that a header box says. at is where it is in the box's version 0 and version 1.
func withDuration(data []byte, duration uint64, at0, at1 int) ([]byte, error) {
	data = append([]byte(nil), data...)
	if len(data) >= at1+8 && data[0] == 1 {
		binary.BigEndian.PutUint64(data[at1:], duration)
	} else if len(data) >= at0+4 && data[0] == 0 {
		binary.BigEndian.PutUint32(data[at0:], uint32(min(duration, 1<<32-1)))
	} else {
		return nil, errNotVideo
	}
	return data, nil
}

// longMdhd gives a mdhd box room for a length that does not fit in 32 bits: a phone's video counts microseconds, which
// is too much after 71 minutes.
func longMdhd(data []byte, duration uint64) []byte {
	if duration < 1<<32 || len(data) < 20 || data[0] != 0 {
		return data
	}
	created, changed := binary.BigEndian.Uint32(data[4:]), binary.BigEndian.Uint32(data[8:])
	long := []byte{1, data[1], data[2], data[3]}
	long = binary.BigEndian.AppendUint64(long, uint64(created))
	long = binary.BigEndian.AppendUint64(long, uint64(changed))
	long = append(long, data[12:16]...)
	return append(append(long, make([]byte, 8)...), data[20:]...)
}

// timescale reads how many units a second a mvhd or mdhd box counts in.
func timescale(data []byte) uint64 {
	at := 12
	if len(data) > 0 && data[0] == 1 {
		at = 20
	}
	if len(data) < at+4 {
		return 0
	}
	return uint64(binary.BigEndian.Uint32(data[at:]))
}

// ordinaryMoov is the start of the finished file. It keeps what the camera's own start says about the video.
func ordinaryMoov(moov []byte, samples []sample, dataAt int64) ([]byte, error) {
	movieScale, mediaScale := timescale(boxAt(moov, "mvhd")), timescale(boxAt(moov, "trak", "mdia", "mdhd"))
	if movieScale == 0 || mediaScale == 0 {
		return nil, errNotVideo
	}
	var length uint64
	for _, picture := range samples {
		length += uint64(picture.duration)
	}
	movieLength := length * movieScale / mediaScale

	var rewrite func(kind string, data []byte) ([]byte, error)
	rewrite = func(kind string, data []byte) ([]byte, error) {
		var err error
		switch kind {
		case "mvhd":
			data, err = withDuration(data, movieLength, 16, 24)
		case "tkhd":
			data, err = withDuration(data, movieLength, 20, 28)
		case "mdhd":
			data, err = withDuration(longMdhd(data, length), length, 16, 24)
		case "stbl":
			descriptions := boxAt(data, "stsd")
			if descriptions == nil {
				return nil, errNotVideo
			}
			return sampleTable(descriptions, samples, dataAt), nil
		case "moov", "trak", "mdia", "minf":
			boxes, splitErr := splitBoxes(data)
			if splitErr != nil {
				return nil, splitErr
			}
			var parts [][]byte
			tracks := 0
			for _, part := range boxes {
				if part.kind == "trak" {
					tracks++
				}
				if part.kind == "mvex" || part.kind == "edts" {
					continue
				}
				written, partErr := rewrite(part.kind, part.data)
				if partErr != nil {
					return nil, partErr
				}
				parts = append(parts, written)
			}
			if tracks > 1 {
				return nil, fmt.Errorf("%w: it has more than pictures", errNotVideo)
			}
			return makeBox(kind, parts...), nil
		}
		return makeBox(kind, data), err
	}
	return rewrite("moov", moov)
}

// savedVideo is what is in a finished file.
type savedVideo struct {
	skipped float64 // Seconds at the start of what the camera sent that could not be drawn.
	seconds float64
	bytes   int64
}

// finishVideo writes the fragmented MP4 at from as an ordinary one at to.
func finishVideo(from, to string) (saved savedVideo, err error) {
	source, err := os.Open(from)
	if err != nil {
		return saved, err
	}
	defer source.Close()
	moov, samples, err := readFragments(source)
	if err != nil {
		return saved, err
	}
	scale := float64(timescale(boxAt(moov, "trak", "mdia", "mdhd")))
	// Whatever comes before the first whole picture cannot be drawn.
	for len(samples) > 0 && !samples[0].sync {
		saved.skipped += float64(samples[0].duration) / scale
		samples = samples[1:]
	}
	written, err := writeVideo(source, moov, samples, to)
	written.skipped = saved.skipped
	return written, err
}

// writeVideo writes pictures of a file, the first of them a whole one, as an ordinary MP4 at to.
func writeVideo(source *os.File, moov []byte, samples []sample, to string) (saved savedVideo, err error) {
	if len(samples) == 0 {
		return saved, errors.New("there are no whole pictures in it")
	}
	scale := float64(timescale(boxAt(moov, "trak", "mdia", "mdhd")))
	var bytes int64
	for _, picture := range samples {
		saved.seconds += float64(picture.duration) / scale
		bytes += int64(picture.size)
	}

	kind := makeBox("ftyp", []byte("isom\x00\x00\x02\x00isomiso2avc1mp41"))
	// The table does not change its size with the numbers in it, so its size can be found first.
	head, err := ordinaryMoov(moov, samples, 0)
	if err != nil {
		return saved, err
	}
	dataAt := int64(len(kind)+len(head)) + 16
	if head, err = ordinaryMoov(moov, samples, dataAt); err != nil {
		return saved, err
	}
	target, err := os.Create(to + ".new")
	if err != nil {
		return saved, err
	}
	defer func() {
		if closeErr := target.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(to+".new", to)
		}
		if err != nil {
			_ = os.Remove(to + ".new")
		}
	}()
	writer := bufio.NewWriterSize(target, 1<<20)
	_, _ = writer.Write(kind)
	_, _ = writer.Write(head)
	data := append([]byte{0, 0, 0, 1}, "mdat"...) // Its size follows in 64 bits.
	_, _ = writer.Write(binary.BigEndian.AppendUint64(data, uint64(bytes+16)))
	for i := 0; i < len(samples); {
		// Neighbours in the file are copied together.
		start, size := samples[i].offset, int64(0)
		for ; i < len(samples) && samples[i].offset == start+size; i++ {
			size += int64(samples[i].size)
		}
		if _, err = io.Copy(writer, io.NewSectionReader(source, start, size)); err != nil {
			return saved, err
		}
	}
	saved.bytes = dataAt + bytes
	if err = writer.Flush(); err != nil {
		return saved, err
	}
	// What it was made from is deleted afterwards, so it has to be on the disk also when the power goes.
	return saved, target.Sync()
}
