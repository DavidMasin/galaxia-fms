package camera

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// A camera that was pushed or turned shows the field from another place than the one that was measured, and whatever
// uses the measured places is then wrong with nothing to say so. So each camera's picture is compared with a small one
// from when it was right: small squares with something to see in them are looked for near where they were. People and
// robots move some of them; a camera that moves, moves all.

const (
	sceneWidth  = 320
	patchSide   = 24
	searchRange = 16 // How far a square is looked for, in the small picture's pixels.
	// A square that is at most this far from where it was stands still.
	stillWithin = 1.0
	// The worst fit that still counts as the same square, 1 being the same picture.
	sameSquare = 0.85
	// Fewer squares than this say nothing.
	enoughSquares = 8

	compareEvery = 10 * time.Second
	// A person in front of the lens, or somebody who works on the camera, is not worth an alarm.
	movedAfter = 6
)

// scene is a small grey picture.
type scene struct {
	width, height int
	pixels        []float32
}

func newScene(picture image.Image) scene {
	bounds := picture.Bounds()
	step := float64(bounds.Dx()) / sceneWidth
	small := scene{width: sceneWidth, height: int(float64(bounds.Dy()) / step)}
	small.pixels = make([]float32, small.width*small.height)
	luma, _ := picture.(*image.YCbCr)
	for y := range small.height {
		for x := range small.width {
			// The mean of each small pixel's square, as single pixels are noisy.
			x0, x1 := bounds.Min.X+int(float64(x)*step), bounds.Min.X+max(int(float64(x+1)*step), int(float64(x)*step)+1)
			y0, y1 := bounds.Min.Y+int(float64(y)*step), bounds.Min.Y+max(int(float64(y+1)*step), int(float64(y)*step)+1)
			sum, count := 0, 0
			for py := y0; py < min(y1, bounds.Max.Y); py++ {
				for px := x0; px < min(x1, bounds.Max.X); px++ {
					if luma != nil {
						sum += int(luma.Y[luma.YOffset(px, py)])
					} else {
						r, g, b, _ := picture.At(px, py).RGBA()
						sum += int((299*r + 587*g + 114*b) / 1000 >> 8)
					}
					count++
				}
			}
			small.pixels[y*small.width+x] = float32(sum) / float32(max(count, 1))
		}
	}
	return small
}

func (small scene) png() ([]byte, error) {
	picture := image.NewGray(image.Rect(0, 0, small.width, small.height))
	for i, value := range small.pixels {
		picture.Pix[i] = uint8(value + 0.5)
	}
	var data bytes.Buffer
	err := png.Encode(&data, picture)
	return data.Bytes(), err
}

// statistics gives a square's mean and its spread: the length of what is left without the mean.
func (small scene) statistics(x, y int) (mean, spread float64) {
	sum, squares := 0.0, 0.0
	for row := range patchSide {
		for _, value := range small.pixels[(y+row)*small.width+x : (y+row)*small.width+x+patchSide] {
			sum += float64(value)
			squares += float64(value) * float64(value)
		}
	}
	const count = patchSide * patchSide
	mean = sum / count
	return mean, math.Sqrt(max(squares-sum*mean, 0))
}

// hasDetail says whether a square can be told from the ones beside it in every direction. A plain carpet or a single
// straight line cannot.
func (small scene) hasDetail(x, y int) bool {
	var xx, yy, xy float64
	for row := y + 1; row < y+patchSide-1; row++ {
		for column := x + 1; column < x+patchSide-1; column++ {
			at := row*small.width + column
			dx := float64(small.pixels[at+1] - small.pixels[at-1])
			dy := float64(small.pixels[at+small.width] - small.pixels[at-small.width])
			xx, yy, xy = xx+dx*dx, yy+dy*dy, xy+dx*dy
		}
	}
	weakest := (xx+yy)/2 - math.Sqrt((xx-yy)*(xx-yy)/4+xy*xy)
	return weakest/(patchSide*patchSide) > 12
}

// comparison is what became of the squares of an earlier picture.
type comparison struct {
	squares int     // That can be told apart.
	now     int     // The same in the new picture: few when it is dark or covered.
	found   int     // That are there now too.
	still   int     // That are where they were.
	shift   float64 // The usual distance of the found ones, as a part of the picture's width.
}

func compare(before, now scene) comparison {
	result := comparison{}
	if before.width != now.width || before.height != now.height {
		return result
	}
	shifts := []float64{}
	for y := searchRange; y+patchSide+searchRange <= before.height; y += patchSide {
		for x := searchRange; x+patchSide+searchRange <= before.width; x += patchSide {
			if now.hasDetail(x, y) {
				result.now++
			}
			if !before.hasDetail(x, y) {
				continue
			}
			result.squares++
			if dx, dy, fit := now.search(before, x, y); fit >= sameSquare {
				result.found++
				shift := math.Hypot(float64(dx), float64(dy))
				shifts = append(shifts, shift)
				if shift <= stillWithin {
					result.still++
				}
			}
		}
	}
	if len(shifts) > 0 {
		slices.Sort(shifts)
		result.shift = shifts[len(shifts)/2] / float64(before.width)
	}
	return result
}

// search looks for a square of before in this picture: at every second place first, and then around the best of them. The
// fit does not depend on how light the picture is.
func (small scene) search(before scene, x, y int) (bestX, bestY int, best float64) {
	mean, spread := before.statistics(x, y)
	best = -1
	try := func(dx, dy int) {
		if max(dx, -dx, dy, -dy) > searchRange {
			return
		}
		_, otherSpread := small.statistics(x+dx, y+dy)
		if otherSpread < 1 {
			return
		}
		product := 0.0
		for row := range patchSide {
			a := before.pixels[(y+row)*before.width+x:][:patchSide]
			b := small.pixels[(y+dy+row)*small.width+x+dx:][:patchSide]
			for i, value := range a {
				product += (float64(value) - mean) * float64(b[i])
			}
		}
		if fit := product / (spread * otherSpread); fit > best {
			bestX, bestY, best = dx, dy, fit
		}
	}
	for dy := -searchRange; dy <= searchRange; dy += 2 {
		for dx := -searchRange; dx <= searchRange; dx += 2 {
			try(dx, dy)
		}
	}
	roughX, roughY := bestX, bestY
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			try(roughX+dx, roughY+dy)
		}
	}
	return bestX, bestY, best
}

type verdict int

const (
	verdictUnknown verdict = iota // Too dark, too plain, or too much in the way.
	verdictStill
	verdictMoved
	verdictDifferent // As good as nothing of what was there: turned far away, perhaps.
)

func (result comparison) verdict() verdict {
	switch {
	case result.squares < enoughSquares || result.now < enoughSquares || result.now*3 < result.squares:
		return verdictUnknown
	case result.found < result.squares/5 && result.still < enoughSquares/2:
		return verdictDifferent
	case result.still*5 >= result.found*2 && result.still >= enoughSquares/2:
		return verdictStill
	case result.found >= enoughSquares && result.still*5 < result.found:
		return verdictMoved
	}
	return verdictUnknown
}

func (receiver *Receiver) scenePath(name string) string {
	return filepath.Join(receiver.folder, "right-place", name+".png")
}

// remember keeps a small grey copy of what the camera sees now as what it should see.
func (receiver *Receiver) remember(name string, picture []byte) error {
	decoded, err := jpeg.Decode(bytes.NewReader(picture))
	if err != nil {
		return err
	}
	data, err := newScene(decoded).png()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(receiver.scenePath(name)), 0o755); err != nil {
		return err
	}
	return replaceFile(receiver.scenePath(name), data)
}

func (receiver *Receiver) remembered(name string) (scene, error) {
	data, err := os.ReadFile(receiver.scenePath(name))
	if err != nil {
		return scene{}, err
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return scene{}, err
	}
	return newScene(picture), nil
}

// watchPlaces compares every live camera with what it should see, until stop is closed.
func (receiver *Receiver) watchPlaces(stop <-chan struct{}) {
	ticker := time.NewTicker(compareEvery)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			receiver.comparePlaces()
		}
	}
}

func (receiver *Receiver) comparePlaces() {
	receiver.mutex.Lock()
	pictures := map[string][]byte{}
	for name, one := range receiver.feeds {
		if one.Live && one.picture != nil {
			pictures[name] = one.picture
		}
	}
	receiver.mutex.Unlock()
	for name, picture := range pictures {
		before, err := receiver.remembered(name)
		if errors.Is(err, os.ErrNotExist) {
			// The first time that a camera is seen, wherever it is then is right.
			err = receiver.remember(name, picture)
		} else if err == nil {
			var decoded image.Image
			if decoded, err = jpeg.Decode(bytes.NewReader(picture)); err == nil {
				receiver.judgePlace(name, compare(before, newScene(decoded)))
			}
		}
		if err != nil {
			log.Printf("%s: cannot tell whether it moved: %v", name, err)
		}
	}
}

func (receiver *Receiver) judgePlace(name string, result comparison) {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	one := receiver.feeds[name]
	if one == nil {
		return
	}
	verdict := result.verdict()
	if verdict != one.verdict {
		one.verdict, one.verdicts = verdict, 0
	}
	one.verdicts++
	if one.verdicts != movedAfter {
		return
	}
	check := one.Check
	switch verdict {
	case verdictMoved:
		one.Check = fmt.Sprintf("It has moved: its picture is shifted by %.1f%% of its width.", 100*result.shift)
		one.movedInPicture = true
	case verdictDifferent:
		one.Check = "It sees something quite different from before."
		one.movedInPicture = true
	case verdictStill:
		// Somebody put it back. What a computer said about ports is for a person to clear.
		if one.movedInPicture {
			one.Check, one.movedInPicture = "", false
		}
	}
	if one.Check != check {
		if one.Check == "" {
			log.Printf("%s: it sees what it should again", name)
		} else {
			log.Printf("%s: %s", name, one.Check)
		}
		receiver.saveKnown()
	}
}
