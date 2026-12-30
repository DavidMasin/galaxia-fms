// When a recording began, more exactly than by when it was heard of: a film is laid beside it by that.

package robotdata

import "time"

// Timing lays the robot's clock, which a log's times are in, on this computer's.
type Timing struct {
	StartedAt time.Time `json:"startedAt"` // When the robot's clock showed StartUs, by this computer's clock.
	WithinMs  float64   `json:"withinMs"`  // How far that can be off.
}

// timed notes how the clocks lie at the start of a recording, and better at its end: with every answer of the robot the
// comparison becomes surer. When this computer's clock was set in between, the one of the start is right, as the films'
// times are from before that too. The mutex is held.
func (recorder *Recorder) timed(recording *Recording) {
	if recorder.client == nil {
		return
	}
	timing := Timing{StartedAt: recorder.client.LocalTime(recording.StartUs).UTC()}
	timing.WithinMs = round(max(recorder.client.ClockWithin().Seconds()*1000, 0), 10)
	if before := recording.Timing; before != nil {
		moved := timing.StartedAt.Sub(before.StartedAt).Abs().Seconds() * 1000
		if moved > before.WithinMs+timing.WithinMs || timing.WithinMs > before.WithinMs {
			return
		}
	}
	recording.Timing = &timing
}
