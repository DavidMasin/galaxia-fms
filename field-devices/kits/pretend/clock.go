// The board's idea of the FMS's clock, and what a match clock shows (firmware/src/clock_face.h).

package pretend

import (
	"fmt"
	"math"
	"slices"
)

// fieldClock estimates the FMS's clock. The network can only make a message late, so the largest of the last eight
// differences is the best one. A wild one is ignored, unless three come in a row: then the clock really jumped.
type fieldClock struct {
	samples, wild []int64
	offset        int64
}

func (c *fieldClock) valid() bool { return len(c.samples) > 0 }

func (c *fieldClock) sample(offset int64) {
	if c.valid() && max(offset-c.offset, c.offset-offset) > 1000 {
		c.wild = append(c.wild, offset)
		if len(c.wild) < 3 {
			return
		}
		c.samples = c.wild
	} else {
		c.samples = append(c.samples, offset)
	}
	c.wild = nil
	c.samples = c.samples[max(0, len(c.samples)-8):]
	c.offset = slices.Max(c.samples)
}

// fieldState is the FMS's last word on the match.
type fieldState struct {
	State          string   `json:"state"`
	PhaseRemaining *float64 `json:"phase_remaining"`
	T0             int64    `json:"t0"`
	received       int64
	valid          bool
}

func (f *fieldState) left(now int64) float64 {
	if f.PhaseRemaining == nil {
		return math.NaN()
	}
	if f.State != "running" {
		return *f.PhaseRemaining
	}
	return max(0, *f.PhaseRemaining-float64(now-f.received)/1000)
}

// face is the text and the colour of a match clock. fms is false while the FMS is gone; toStart is NaN when the start
// is not known.
func face(fms bool, state string, left, toStart float64) (text, color string) {
	if !fms {
		return "----", "#603000"
	}
	seconds := math.NaN()
	switch state {
	case "countdown":
		seconds = toStart
	case "running", "timeout":
		seconds = left
	case "post":
		seconds = 0
	}
	color = "#ffffff"
	if state == "running" && left <= 10 {
		color = "#ffc000"
	}
	if math.IsNaN(seconds) {
		return "-:--", color
	}
	whole := int(min(max(math.Ceil(seconds), 0), 5999))
	return fmt.Sprintf("%d:%02d", whole/60, whole%60), color
}
