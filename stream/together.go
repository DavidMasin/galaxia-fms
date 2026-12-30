// Whether this computer can stream and record the cameras at once, found out before anybody watches.

package stream

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
)

const (
	// More missed pictures than this are seen, and a processor busier than this has nothing left for a match.
	mostMissed = 2.0
	mostBusy   = 85.0
	// A camera this late has a computer or a network that does not keep up.
	mostLateMs = 1500
)

// effort measures what OBS and the computer do over some seconds.
type effort struct {
	meter  *load.Meter
	before obsStats
}

type obsStats struct {
	Slow      float64 `json:"renderSkippedFrames"`
	Rendered  float64 `json:"renderTotalFrames"`
	Unencoded float64 `json:"outputSkippedFrames"` // Drawn in time, but the encoder had no time for them.
	Encoded   float64 `json:"outputTotalFrames"`
}

// share is a part in percent.
func share(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return 100 * max(0, part) / whole
}

// missed is the share of pictures that this computer was too slow for since before.
func (now obsStats) missed(before obsStats) float64 {
	return max(share(now.Slow-before.Slow, now.Rendered-before.Rendered),
		share(now.Unencoded-before.Unencoded, now.Encoded-before.Encoded))
}

func (studio *Studio) beginEffort(ctx context.Context) *effort {
	effort := &effort{meter: load.NewMeter()}
	if studio.director.Call(ctx, "GetStats", nil, &effort.before) != nil {
		return nil
	}
	return effort
}

// judgeEffort ends the measurement. While OBS records, it does the same work as for a stream. The recordings of the
// cameras add next to nothing to that: they are written to the disk as they come.
func (studio *Studio) judgeEffort(ctx context.Context, effort *effort) []check {
	var now obsStats
	if effort == nil || studio.director.Call(ctx, "GetStats", nil, &now) != nil {
		return nil
	}
	busy := effort.meter.Percent()
	if !isLocal(studio.Config().Obs.Address) {
		busy = -1 // OBS works on another one.
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	late := ""
	for _, camera := range studio.cameras {
		if camera.Live && camera.LateMs > mostLateMs {
			late = camera.Label
		}
	}
	result := judgeTogether(now.missed(effort.before), busy, late)
	if studio.together = ""; result.State != "good" {
		studio.together = result.Text
	}
	return []check{result}
}

func judgeTogether(missed, busy float64, late string) check {
	const what = "A stream and the recordings at once are too much for this computer: "
	const help = " Close other programs, choose a lower quality, or stream from another computer. The recordings go first."
	switch {
	case missed > mostMissed:
		return check{State: "bad", Text: what + fmt.Sprintf("OBS missed %.0f%% of its pictures.", missed) + help}
	case late != "":
		return check{State: "bad", Text: what + "the video of " + late + " comes late meanwhile." + help}
	case busy > mostBusy:
		return check{State: "note", Text: fmt.Sprintf("A stream and the recordings at once keep %.0f%% of this computer's "+
			"processor busy, so there is little left for a match.", busy) + help}
	case busy < 0:
		return check{State: "good", Text: "OBS keeps up while it records, and so it does while it streams."}
	}
	return check{State: "good", Text: fmt.Sprintf("This computer can stream and record at once: %.0f%% of its processor "+
		"is free meanwhile.", 100-busy)}
}
