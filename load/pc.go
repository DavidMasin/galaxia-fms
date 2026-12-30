package load

import "time"

// Meter measures how busy this computer is.
type Meter struct{ busy, all time.Duration }

// NewMeter begins to measure.
func NewMeter() *Meter {
	meter := &Meter{}
	meter.busy, meter.all, _ = processor()
	return meter
}

// Percent is how much of all processors was in use since the last call; -1 when the system does not say.
func (meter *Meter) Percent() float64 {
	busy, all, err := processor()
	before := *meter
	meter.busy, meter.all = busy, all
	if err != nil || all <= before.all {
		return -1
	}
	return 100 * float64(busy-before.busy) / float64(all-before.all)
}
