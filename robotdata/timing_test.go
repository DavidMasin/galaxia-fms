package robotdata

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/DavidMasin/galaxia-fms/nt4"
)

type clockLink struct {
	link
	zero   time.Time
	within time.Duration
}

func (link *clockLink) LocalTime(us int64) time.Time {
	return link.zero.Add(time.Duration(us) * time.Microsecond)
}
func (link *clockLink) ClockWithin() time.Duration { return link.within }

func TestTimingGetsSurerUntilTheEnd(t *testing.T) {
	_ = (link)((*nt4.Client)(nil))
	zero := time.Date(2027, 1, 5, 18, 0, 0, 0, time.UTC)
	client := &clockLink{zero: zero, within: 20 * time.Millisecond}
	recorder, recording := &Recorder{client: client}, &Recording{StartUs: 5e6}
	told := func() (time.Duration, float64) {
		recorder.timed(recording)
		return recording.Timing.StartedAt.Sub(zero.Add(5 * time.Second)), recording.Timing.WithinMs
	}
	off, within := told()
	assert.Zero(t, off)
	assert.Equal(t, 20.0, within)

	client.zero, client.within = zero.Add(12*time.Millisecond), 1500*time.Microsecond
	off, within = told()
	assert.Equal(t, 12*time.Millisecond, off)
	assert.Equal(t, 1.5, within)

	client.within = 9 * time.Millisecond
	_, within = told()
	assert.Equal(t, 1.5, within, "a worse one changes nothing")
	client.zero, client.within = zero.Add(time.Hour), time.Millisecond
	off, _ = told()
	assert.Equal(t, 12*time.Millisecond, off, "and neither does a clock that was set in between")
}
