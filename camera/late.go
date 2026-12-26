package camera

import (
	"encoding/binary"
	"time"
)

// lateness works out how late a camera's video comes, from the video itself. Each picture in it has a time, counted by the
// camera's computer from the start of the video. The clocks of two computers differ, but the ones that came fastest tell
// what this computer's clock showed at that start; every later picture that takes longer than they did is late by the
// difference. What even the fastest needs is not in it: see leastLate.
type lateness struct {
	zero   time.Time     // When a picture with the time 0 would have come at the fastest; zero before the first.
	newest time.Duration // The newest picture's time in the video.
	at     time.Time     // When it came.
	late   time.Duration // Evened out over about a second.
	drift  time.Duration // Allowed in a second; clocksDrift when 0.
}

const (
	// leastLate is what a picture needs from the camera program to the receiver when nothing holds it up: ffmpeg gathers
	// two pictures for a piece of the video, and encodes them. Measured with pictures that have the time in them.
	leastLate = 70 * time.Millisecond

	// clocksDrift allows for a camera whose seconds are a little longer than this computer's. Without it such a camera
	// would seem to come later and later.
	clocksDrift = 200 * time.Microsecond // In a second.

	// A camera whose computer does not keep up falls behind without stopping, and its old pictures look like the field
	// now. Behind by more than tooFarBehind for longer than behindFor, it is started again, which brings it back to now.
	tooFarBehind = 3 * time.Second
	behindFor    = 5 * time.Second
	// behindDrift is more than any camera's clock is wrong, so that none is started again for that.
	behindDrift = 10 * time.Millisecond // In a second.
)

// came takes in that a picture with a time in the video came.
func (clock *lateness) came(now time.Time, picture time.Duration) {
	if clock.zero.IsZero() || picture < clock.newest || now.Sub(clock.at) > time.Minute {
		// The camera began again, with a time of its own.
		*clock = lateness{zero: now.Add(-picture), newest: picture, at: now, drift: clock.drift}
		return
	}
	since := now.Sub(clock.at)
	drift := clock.drift
	if drift == 0 {
		drift = clocksDrift
	}
	clock.zero = clock.zero.Add(time.Duration(since.Seconds() * float64(drift)))
	if zero := now.Add(-picture); zero.Before(clock.zero) {
		clock.zero = zero
	}
	late := now.Sub(clock.zero.Add(picture))
	share := min(since.Seconds(), 1)
	clock.late += time.Duration(share * float64(late-clock.late))
	clock.newest, clock.at = picture, now
}

// behind notices a video that ffmpeg itself makes too late, on the camera's own computer.
type behind struct {
	times pictureTimes
	clock lateness
	since time.Time // It has been too far behind; zero while it is not.
}

// tooLong takes in a piece of the video and says whether the camera has to be started again.
func (behind *behind) tooLong(now time.Time, piece []byte) bool {
	picture, ok := behind.times.newest(piece)
	if !ok {
		return false
	}
	behind.clock.drift = behindDrift
	behind.clock.came(now, picture)
	if behind.clock.late < tooFarBehind {
		behind.since = time.Time{}
		return false
	}
	if behind.since.IsZero() {
		behind.since = now
	}
	return now.Sub(behind.since) > behindFor
}

// pictureTimes reads the times in a video's pieces.
type pictureTimes struct {
	perSecond uint32
}

// newest gives the time of the last picture in a piece, as videoStream cuts them.
func (times *pictureTimes) newest(piece []byte) (time.Duration, bool) {
	if head := inside(piece, "moov", "trak", "mdia", "mdhd"); len(head) >= 16 {
		if head[0] == 1 && len(head) >= 24 {
			times.perSecond = binary.BigEndian.Uint32(head[20:])
		} else {
			times.perSecond = binary.BigEndian.Uint32(head[12:])
		}
		return 0, false
	}
	start, run := inside(piece, "moof", "traf", "tfdt"), inside(piece, "moof", "traf", "trun")
	if times.perSecond == 0 || len(start) < 8 || len(run) < 8 {
		return 0, false
	}
	at := uint64(binary.BigEndian.Uint32(start[4:]))
	if start[0] == 1 {
		if len(start) < 12 {
			return 0, false
		}
		at = binary.BigEndian.Uint64(start[4:])
	}
	usual := uint32(0)
	if head := inside(piece, "moof", "traf", "tfhd"); len(head) >= 8 {
		flags, place := binary.BigEndian.Uint32(head), 8
		for _, field := range []struct {
			flag uint32
			size int
		}{{1, 8}, {2, 4}} {
			if flags&field.flag != 0 {
				place += field.size
			}
		}
		if flags&8 != 0 && len(head) >= place+4 {
			usual = binary.BigEndian.Uint32(head[place:])
		}
	}
	flags, count, place := binary.BigEndian.Uint32(run), binary.BigEndian.Uint32(run[4:]), 8
	for _, flag := range []uint32{1, 4} {
		if flags&flag != 0 {
			place += 4
		}
	}
	each := 0
	for _, flag := range []uint32{0x100, 0x200, 0x400, 0x800} {
		if flags&flag != 0 {
			each += 4
		}
	}
	if count == 0 || count > 10000 || len(run) < place+each*int(count) {
		return 0, false
	}
	for i := range int(count) - 1 {
		if flags&0x100 != 0 {
			at += uint64(binary.BigEndian.Uint32(run[place+i*each:]))
		} else {
			at += uint64(usual)
		}
	}
	return time.Duration(float64(at) / float64(times.perSecond) * float64(time.Second)), true
}

// inside gives what is in a box in boxes, by their names from the outside in.
func inside(data []byte, names ...string) []byte {
	for len(data) >= 8 {
		size := binary.BigEndian.Uint32(data)
		if size < 8 || uint64(size) > uint64(len(data)) {
			return nil
		}
		if string(data[4:8]) == names[0] {
			if len(names) == 1 {
				return data[8:size]
			}
			return inside(data[8:size], names[1:]...)
		}
		data = data[size:]
	}
	return nil
}
