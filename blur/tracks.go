package blur

import (
	"cmp"
	"math"
	"slices"
)

// A face is not found in every picture it is in. So what was found is joined into tracks, and a track is blurred in every
// picture between two finds, and for a while before the first and after the last one.

const (
	// Pictures are searched this often.
	lookEvery = 0.12
	// Sure enough for a place where the same face was found again, and for one where it was seen once.
	sureAgain, sureOnce = 0.35, 0.6
	// Two finds this far apart in time can be the same face, with the place in between.
	longestGap = 1.5
	// So long before the first find and after the last one the place is blurred too.
	holdFor = 0.7
	// How much larger than the face what is blurred is: hair, ears and chin belong to how a person is known.
	larger = 1.7
)

// find is one face in one picture.
type find struct {
	Box
	at float64 // Seconds since the film's start.
}

type track []find

// center is where a box is in the middle.
func (box Box) center() (x, y float64) { return box.X + box.Width/2, box.Y + box.Height/2 }

// tracker joins finds, which come in the order of time.
type tracker struct {
	open, done []track
}

func (all *tracker) add(at float64, boxes []Box) {
	var still []track
	for _, one := range all.open {
		if at-one[len(one)-1].at > longestGap {
			all.done = append(all.done, one)
		} else {
			still = append(still, one)
		}
	}
	all.open = still
	// The closest pairs first, or in a group one face would take its neighbour's track.
	type pair struct {
		track, box int
		distance   float64
	}
	var pairs []pair
	for i, one := range all.open {
		last := one[len(one)-1]
		lastX, lastY := last.center()
		for k, box := range boxes {
			x, y := box.center()
			distance, ratio := math.Hypot(x-lastX, y-lastY)/math.Sqrt(last.Width*box.Width), last.Width/box.Width
			// Somebody who runs covers some six faces' widths a second.
			if distance < 1+6*(at-last.at) && ratio < 2 && ratio > 0.5 {
				pairs = append(pairs, pair{i, k, distance})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int { return cmp.Compare(a.distance, b.distance) })
	went, joined := make([]bool, len(all.open)), make([]bool, len(boxes))
	for _, one := range pairs {
		if !went[one.track] && !joined[one.box] {
			went[one.track], joined[one.box] = true, true
			all.open[one.track] = append(all.open[one.track], find{boxes[one.box], at})
		}
	}
	for k, box := range boxes {
		if !joined[k] {
			all.open = append(all.open, track{{box, at}})
		}
	}
}

// finish gives the tracks that are believed.
func (all *tracker) finish() []track {
	var believed []track
	for _, one := range append(all.done, all.open...) {
		surest := 0.0
		for _, found := range one {
			surest = max(surest, found.Score)
		}
		if surest >= sureOnce || len(one) >= 4 && surest >= 0.45 {
			believed = append(believed, one)
		}
	}
	return believed
}

// places are the boxes to blur at a moment.
func places(tracks []track, at float64) []Box {
	var result []Box
	for _, one := range tracks {
		first, last := one[0], one[len(one)-1]
		if at < first.at-holdFor || at > last.at+holdFor {
			continue
		}
		var box Box
		away := 0.0 // Seconds to the nearest find: the longer, the less it is known where the face is.
		switch {
		case at <= first.at:
			box, away = first.Box, first.at-at
		case at >= last.at:
			box, away = last.Box, at-last.at
		default:
			for i := 1; i < len(one); i++ {
				if before, after := one[i-1], one[i]; at <= after.at {
					part := (at - before.at) / (after.at - before.at)
					mix := func(a, b float64) float64 { return a + (b-a)*part }
					box = Box{X: mix(before.X, after.X), Y: mix(before.Y, after.Y),
						Width: mix(before.Width, after.Width), Height: mix(before.Height, after.Height)}
					away = min(at-before.at, after.at-at)
					break
				}
			}
		}
		x, y := box.center()
		size := larger + 1.5*away
		width, height := box.Width*size, box.Height*size
		result = append(result, Box{X: x - width/2, Y: y - height/2, Width: width, Height: height})
	}
	return result
}
