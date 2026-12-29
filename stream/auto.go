// Choosing a camera without a person.

package stream

import "time"

const (
	// Below this nothing is really moving, and there is no reason to leave a camera.
	quiet = 15
	// Another camera has to show this many times more to take over, or two that see the same robot would alternate.
	muchMore = 1.5
)

// choose names the camera that should be on air: the one with the most movement, without jumping between cameras.
func choose(cameras []camera, current string, onFor time.Duration, config AutoConfig) string {
	var now, best *camera
	for i := range cameras {
		one := &cameras[i]
		if !one.Live {
			continue
		}
		if one.Name == current {
			now = one
		} else if best == nil || one.Activity > best.Activity {
			best = one
		}
	}
	if best == nil {
		return current
	}
	if now == nil {
		return best.Name // The camera on air went off: do not wait.
	}
	if onFor < time.Duration(config.HoldSec)*time.Second || best.Activity < quiet {
		return current
	}
	if float64(best.Activity) > muchMore*float64(now.Activity) {
		return best.Name
	}
	if onFor >= time.Duration(config.LongSec)*time.Second && 2*best.Activity >= now.Activity {
		return best.Name
	}
	return current
}
