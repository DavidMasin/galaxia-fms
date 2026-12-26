package camera

import (
	"encoding/binary"
	"errors"
	"slices"
)

// ticksPerSecond is the clock of the videos made here: microseconds, as browsers count.
const ticksPerSecond = 1_000_000

// frame is one encoded H.264 picture, its parts each after their length.
type frame struct {
	at   uint64 // Microseconds, from some start.
	key  bool   // It can be shown without the ones before it.
	data []byte
}

// fragments writes encoded pictures as a fragmented MP4, the form in which videoStream takes a live video.
type fragments struct {
	number  uint32
	started bool
	first   uint64
	held    *frame // How long a picture is shown is known when the next one comes.
}

// start is what comes first. avcC is the H.264 decoder configuration, as a browser's encoder gives it.
func (video *fragments) start(width, height uint16, avcC []byte) ([]byte, error) {
	if len(avcC) < 7 || avcC[0] != 1 || len(avcC) > 1024 || width == 0 || height == 0 {
		return nil, errors.New("not the start of an H.264 video")
	}
	matrix := numbers(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000)
	size := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, width), height)
	avc1 := box("avc1", numbers(0, 1, 0, 0, 0, 0), size, numbers(0x480000, 0x480000, 0), []byte{0, 1}, make([]byte, 32),
		[]byte{0, 24, 0xff, 0xff}, box("avcC", avcC))
	table := box("stbl", box("stsd", numbers(0, 1), avc1), box("stts", numbers(0, 0)), box("stsc", numbers(0, 0)),
		box("stsz", numbers(0, 0, 0)), box("stco", numbers(0, 0)))
	media := box("minf", box("vmhd", numbers(1, 0, 0)), box("dinf", box("dref", numbers(0, 1), box("url ", numbers(1)))),
		table)
	track := box("trak",
		box("tkhd", numbers(3, 0, 0, 1, 0, 0, 0, 0, 0, 0), matrix, numbers(uint32(width)<<16, uint32(height)<<16)),
		box("mdia", box("mdhd", numbers(0, 0, 0, ticksPerSecond, 0, 0x55c40000)),
			box("hdlr", numbers(0, 0), []byte("vide"), make([]byte, 13)), media))
	return append(box("ftyp", []byte("iso5"), numbers(512), []byte("iso5iso6mp41avc1")),
		box("moov", box("mvhd", numbers(0, 0, 0, 1000, 0, 0x10000, 0x1000000, 0, 0), matrix, make([]byte, 24),
			numbers(2)), track, box("mvex", box("trex", numbers(0, 1, 1, 0, 0, 0))))...), nil
}

// add gives the next piece of the video: the pictures so far without the newest, or nothing when there is none yet.
func (video *fragments) add(frames []frame) []byte {
	if video.held != nil {
		frames = append([]frame{*video.held}, frames...)
	}
	// A picture that is not later than the one before it would run the clock backwards.
	last, some := uint64(0), false
	frames = slices.DeleteFunc(slices.Clone(frames), func(one frame) bool {
		if !video.started {
			video.started, video.first = true, one.at
		} else if some && one.at <= last {
			return true
		}
		last, some = one.at, true
		return false
	})
	if len(frames) == 0 {
		return nil
	}
	video.held = &frames[len(frames)-1]
	if frames = frames[:len(frames)-1]; len(frames) == 0 {
		return nil
	}
	video.number++
	samples, data := []byte{}, []byte{}
	for i, one := range frames {
		next := video.held.at
		if i+1 < len(frames) {
			next = frames[i+1].at
		}
		flags := uint32(0x1010000) // Needs the ones before it.
		if one.key {
			flags = 0x2000000
		}
		samples = append(samples, numbers(uint32(next-one.at), uint32(len(one.data)), flags)...)
		data = append(data, one.data...)
	}
	moof := func(offset uint32) []byte {
		return box("moof", box("mfhd", numbers(0, video.number)), box("traf", box("tfhd", numbers(0x20000, 1)),
			box("tfdt", numbers(1<<24), binary.BigEndian.AppendUint64(nil, frames[0].at-video.first)),
			box("trun", numbers(0x701, uint32(len(frames)), offset), samples)))
	}
	return append(moof(uint32(len(moof(0))+8)), box("mdat", data)...)
}

func box(kind string, parts ...[]byte) []byte {
	content := slices.Concat(parts...)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(content)+8)), kind...), content...)
}

func numbers(values ...uint32) []byte {
	result := []byte{}
	for _, value := range values {
		result = binary.BigEndian.AppendUint32(result, value)
	}
	return result
}
