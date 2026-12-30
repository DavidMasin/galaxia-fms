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
	around := func(x, y int) {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				try(x+dx, y+dy)
			}
		}
	}
	if around(0, 0); best > 0.9 {
		return bestX, bestY, best // Still there, as nearly always: no need to look further.
	}
	for dy := -searchRange; dy <= searchRange; dy += 2 {
		for dx := -searchRange; dx <= searchRange; dx += 2 {
			try(dx, dy)
		}
	}
	around(bestX, bestY)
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

// maxScenes is how many small pictures are kept for a camera. The same place looks different at noon, in the evening and
// under lamps, so a new one is added while the camera is seen to stand still and the light changes.
const maxScenes = 8

func (receiver *Receiver) scenePaths(name string) []string {
	paths, _ := filepath.Glob(filepath.Join(receiver.folder, "right-place", name, "*.png"))
	slices.Sort(paths)
	return paths
}

// remember keeps a small grey copy of what the camera sees now as what it should see. With anew, the camera has another
// place now and the copies from before are thrown away.
func (receiver *Receiver) remember(name string, picture []byte, anew bool) error {
	decoded, err := jpeg.Decode(bytes.NewReader(picture))
	if err != nil {
		return err
	}
	return receiver.rememberScene(name, newScene(decoded), anew)
}

func (receiver *Receiver) rememberScene(name string, now scene, anew bool) error {
	data, err := now.png()
	if err != nil {
		return err
	}
	paths := receiver.scenePaths(name)
	keep := maxScenes - 1
	if anew {
		keep = 0
	}
	for len(paths) > keep {
		_ = os.Remove(paths[0])
		paths = paths[1:]
	}
	folder := filepath.Join(receiver.folder, "right-place", name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	return replaceFile(filepath.Join(folder, receiver.now().Format("20060102-150405.000")+".png"), data)
}

// compareScenes gives the comparison that says most for the camera standing still.
func (receiver *Receiver) compareScenes(name string, now scene) (comparison, error) {
	var best comparison
	paths := receiver.scenePaths(name)
	if len(paths) == 0 {
		return best, os.ErrNotExist
	}
	slices.Reverse(paths) // The newest light is the likeliest.
	for i, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return best, err
		}
		picture, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			_ = os.Remove(path) // Cut off by a power cut.
			return best, err
		}
		if result := compare(newScene(picture), now); i == 0 || result.better(best) {
			best = result
		}
		if best.verdict() == verdictStill && !best.looksOther() {
			break
		}
	}
	return best, nil
}

func (result comparison) better(other comparison) bool {
	a, b := result.verdict(), other.verdict()
	if a != b {
		rank := []verdict{verdictUnknown, verdictDifferent, verdictMoved, verdictStill}
		return slices.Index(rank, a) > slices.Index(rank, b)
	}
	return result.still > other.still
}

// looksOther says that the camera stands still for sure, but that the light has made the picture another one: soon it may
// not be known any more.
func (result comparison) looksOther() bool {
	return result.verdict() == verdictStill && result.shift == 0 && result.still*10 < result.squares*6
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
		if one.Live && one.picture != nil && one.Kind != KindPhone { // A phone is moved all the time.
			pictures[name] = one.picture
		}
	}
	receiver.mutex.Unlock()
	for name, picture := range pictures {
		decoded, err := jpeg.Decode(bytes.NewReader(picture))
		if err == nil {
			now := newScene(decoded)
			receiver.Watch.lookedAt(name, now)
			var result comparison
			if result, err = receiver.compareScenes(name, now); errors.Is(err, os.ErrNotExist) {
				// The first time that a camera is seen, wherever it is then is right.
				err = receiver.rememberScene(name, now, true)
			} else if err == nil {
				if receiver.judgePlace(name, result) && result.looksOther() {
					err = receiver.rememberScene(name, now, false)
				}
			}
		}
		if err != nil {
			log.Printf("%s: cannot tell whether it moved: %v", name, err)
		}
	}
}

// judgePlace says whether the camera has stood still for a while.
func (receiver *Receiver) judgePlace(name string, result comparison) bool {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	one := receiver.feeds[name]
	if one == nil {
		return false
	}
	verdict := result.verdict()
	if verdict != one.verdict {
		one.verdict, one.verdicts = verdict, 0
	}
	one.verdicts++
	if one.verdicts != movedAfter {
		return verdict == verdictStill && one.verdicts > movedAfter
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
	return verdict == verdictStill
}

// CompareFiles says what the receiver would think of a camera that saw the first picture and then the second.
func CompareFiles(before, now string) (string, error) {
	scenes := []scene{}
	for _, path := range []string{before, now} {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		picture, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		scenes = append(scenes, newScene(picture))
	}
	result := compare(scenes[0], scenes[1])
	words := map[verdict]string{verdictUnknown: "cannot tell", verdictStill: "still", verdictMoved: "moved",
		verdictDifferent: "another view"}
	return fmt.Sprintf("%-12s %d of %d squares found, %d in place, shifted by %.1f %% of the width", words[result.verdict()],
		result.found, result.squares, result.still, result.shift*100), nil
}
