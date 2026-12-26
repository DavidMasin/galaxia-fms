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
			one.LateMS, one.Video = late, true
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

// TestNotLiveWithOldPictures follows a camera that falls behind, breaks off and comes again. All the time it has to say
// how old its newest picture is.
func TestNotLiveWithOldPictures(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	now := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	receiver.now = func() time.Time { return now }
	one := &feed{Name: "pi", Live: true, Video: true, LastSeen: now}
	receiver.feeds["pi"] = one
	seconds := 0.0 // Of the video.
	second := func(speed float64) feed {
		for range 10 {
			now = now.Add(100 * time.Millisecond)
			if speed > 0 {
				seconds += speed / 10
				one.clock.came(now, time.Duration(seconds*float64(time.Second)))
				one.LastSeen = now
			}
		}
		receiver.tidy()
		return receiver.status().Cameras[0]
	}
	for range 5 {
		seen := second(1)
		assert.True(t, seen.Live)
		assert.Less(t, seen.LateMS, 200)
	}
	for range 8 {
		second(1.0 / 3)
	}
	seen := second(1.0 / 3)
	assert.Greater(t, seen.LateMS, 4000)
	assert.False(t, seen.Live)
	assert.Equal(t, StateStarting, seen.State)
	assert.Contains(t, seen.Problem, "seconds old")
	// Its computer ends the video to start the camera again. Until it says so, nothing else is known here.
	one.Video = false
	for range 4 {
		before := seen.LateMS
		seen = second(0)
		assert.Greater(t, seen.LateMS, before+900)
		assert.False(t, seen.Live)
	}
	one.Video, seconds = true, 0
	second(1)
	seen = second(1)
	assert.True(t, seen.Live)
	assert.Less(t, seen.LateMS, 200)
	assert.Equal(t, StateLive, seen.State)

	for range 6 {
		second(1)
	}
	// A video that only breaks off for a moment is no reason to say anything.
	one.Video = false
	now = now.Add(800 * time.Millisecond)
	one.LastSeen = now
	receiver.tidy()
	seen = receiver.status().Cameras[0]
	assert.True(t, seen.Live)
	assert.Less(t, seen.LateMS, 300)
	assert.Empty(t, seen.Warning)
}
