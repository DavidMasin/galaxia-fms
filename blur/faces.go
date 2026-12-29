package blur

import (
	"cmp"
	"math"
	"slices"
)

// Box is a place in a picture, in pixels.
type Box struct {
	X, Y, Width, Height float64
	Score               float64 // How sure the finder is that it is a face, up to 1.
}

func (box Box) overlap(other Box) float64 {
	width := min(box.X+box.Width, other.X+other.Width) - max(box.X, other.X)
	height := min(box.Y+box.Height, other.Y+other.Height) - max(box.Y, other.Y)
	if width <= 0 || height <= 0 {
		return 0
	}
	both := width * height
	return both / (box.Width*box.Height + other.Width*other.Height - both)
}

// Finder finds faces in pictures of one size. It is for one goroutine; several finders can work at the same time.
type Finder struct {
	net           *network
	memory        scratch
	width, height int
}

// NewFinder makes one for pictures of a size, which has to be even.
func NewFinder(width, height int) (*Finder, error) {
	net, err := loadNetwork()
	return &Finder{net: net, memory: scratch{free: map[int][][]float32{}}, width: width, height: height}, err
}

// Find gives the faces in a picture in the form yuv420p of which the finder is at least so sure.
func (finder *Finder) Find(picture []byte, least float64) []Box {
	up := func(side int) int { return (side + 31) / 32 * 32 }
	colours := finder.memory.take(3, up(finder.width), up(finder.height))
	clear(colours.data)
	finder.bgr(picture, colours)
	levels := finder.net.run(&finder.memory, colours)
	finder.memory.give(colours)
	var found []Box
	for _, level := range levels {
		step := float64(level.step)
		width := level.class.width
		places := func(k, i int) float64 { return float64(level.place.data[k*len(level.class.data)+i]) }
		for i, class := range level.class.data {
			score := math.Sqrt(sigmoid(class) * sigmoid(level.object.data[i]))
			if score < least {
				continue
			}
			x, y := (float64(i%width)+places(0, i))*step, (float64(i/width)+places(1, i))*step
			w, h := math.Exp(places(2, i))*step, math.Exp(places(3, i))*step
			if x < float64(finder.width) && y < float64(finder.height) {
				found = append(found, Box{x - w/2, y - h/2, w, h, score})
			}
		}
		for _, used := range []*planes{level.class, level.object, level.place} {
			finder.memory.give(used)
		}
	}
	// Many spots find the same face: the surest one counts.
	slices.SortFunc(found, func(a, b Box) int { return cmp.Compare(b.Score, a.Score) })
	var kept []Box
	for _, box := range found {
		if !slices.ContainsFunc(kept, func(better Box) bool { return better.overlap(box) > 0.3 }) {
			kept = append(kept, box)
		}
	}
	return kept
}

func sigmoid(value float32) float64 { return 1 / (1 + math.Exp(-float64(value))) }

// bgr writes a yuv420p picture as the colours that the network was taught with: blue, green, red, 0 to 255.
func (finder *Finder) bgr(picture []byte, to *planes) {
	size := finder.width * finder.height
	half := (finder.width + 1) / 2
	us, vs := picture[size:], picture[size+half*((finder.height+1)/2):]
	for y := range finder.height {
		line := picture[y*finder.width : (y+1)*finder.width]
		u, v := us[y/2*half:], vs[y/2*half:]
		blue, green, red := to.row(0, y), to.row(1, y), to.row(2, y)
		for x, luma := range line {
			l, a, b := 1.164*(float32(luma)-16), float32(u[x/2])-128, float32(v[x/2])-128
			blue[x] = min(max(l+2.018*a, 0), 255)
			green[x] = min(max(l-0.391*a-0.813*b, 0), 255)
			red[x] = min(max(l+1.596*b, 0), 255)
		}
	}
}
