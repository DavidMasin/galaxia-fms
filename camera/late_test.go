package camera

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLateness(t *testing.T) {
	start := time.Now()
	clock := &lateness{}
	at := func(second float64) time.Duration { return time.Duration(second * float64(time.Second)) }
	send := func(from, to, late float64) {
		for picture := from; picture < to; picture += 1.0 / 15 {
			clock.came(start.Add(at(picture+late)), at(picture))
		}
	}
	send(0, 10, 0.3)
	assert.InDelta(t, 0, clock.late.Seconds(), 0.005, "what is always there cannot be seen")
	assert.WithinDuration(t, start.Add(at(0.3)), clock.zero, 5*time.Millisecond)
	send(10, 20, 0.8)
	assert.InDelta(t, 0.5, clock.late.Seconds(), 0.01)
	assert.WithinDuration(t, start.Add(at(0.3)), clock.zero, 5*time.Millisecond, "the pictures are as old as they are")
	send(20, 30, 0.2)
	assert.InDelta(t, 0, clock.late.Seconds(), 0.005, "faster than any before")

	// ffmpeg began again, with a time from 0.
	clock.came(start.Add(at(100)), 0)
	assert.Zero(t, clock.late)
	assert.WithinDuration(t, start.Add(at(100)), clock.zero, 0)

	// A camera whose seconds are 0.01 % too long, for an hour.
	clock = &lateness{}
	for second := range 3600 {
		clock.came(start.Add(at(float64(second)*1.0001)), at(float64(second)))
	}
	assert.Less(t, clock.late, 10*time.Millisecond)
}

func TestPictureTimes(t *testing.T) {
	video := &fragments{}
	start, err := video.start(1280, 720, testConfiguration)
	assert.Nil(t, err)
	times := pictureTimes{}
	_, ok := times.newest(start)
	assert.False(t, ok)
	piece := video.add([]frame{{at: 5e6}, {at: 5.04e6}, {at: 5.1e6}, {at: 5.2e6}})
	newest, ok := times.newest(piece)
	assert.True(t, ok)
	assert.Equal(t, 100*time.Millisecond, newest, "the fourth is held back")

	// As ffmpeg writes them: one length for all pictures, and the sizes in the table.
	fromFFmpeg := box("moof", box("traf", box("tfhd", numbers(0x20038, 1, 512, 7628, 0x1010000)),
		box("tfdt", numbers(1<<24, 0, 1024)), box("trun", numbers(0x201, 2, 116, 7628, 7237))))
	times.perSecond = 15360
	newest, ok = times.newest(fromFFmpeg)
	assert.True(t, ok)
	assert.Equal(t, 100*time.Millisecond, newest)

	for cut := range fromFFmpeg {
		times.newest(fromFFmpeg[:cut])
	}
	for i := range fromFFmpeg {
		broken := append([]byte{}, fromFFmpeg...)
		broken[i] = 0xff
		times.newest(broken)
	}
}

func TestLateWarning(t *testing.T) {
	one := &feed{Name: "pi"}
	run := func(late, seconds int) string {
		for range seconds {
			one.LateMS = late
			one.warnWhenLate()
		}
		return one.Warning
	}
	assert.Empty(t, run(100, 20))
	assert.Empty(t, run(2000, 4), "a hiccup")
	assert.Empty(t, run(100, 1))
	assert.Contains(t, run(2000, 5), "2.0 seconds late")
	assert.Contains(t, run(1500, 1), "1.5 seconds late")
	assert.NotEmpty(t, run(600, 10), "not well yet")
	assert.NotEmpty(t, run(100, 4))
	assert.Empty(t, run(100, 1))
	run(2000, 5)
	assert.Empty(t, run(0, 1), "no video, no lateness")
}
