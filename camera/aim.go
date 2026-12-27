package camera

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Which way should a camera be tilted to see more of the field? Its measured place says where it looked then, and how far
// it has been turned since is read from its picture, so that the page can say it while somebody turns it. The page works
// out the rest (static/aim.js). Kept in the receiver's folder:
//
//	aim/places.json                      where the cameras are, as positions/measure.py writes it
//	aim/drawing.json                     the drawn field
//	aim/<name>/<time>_<tilt>_<pan>.png   what it saw, and how far it was turned then, in thousandths of a degree

const (
	maxAimScenes = 4 // In several lights.
	// The squares are looked for this far apart, a little less than twice what one search covers.
	aimStep  = 4.5 * math.Pi / 180
	aimSteps = 7 // To each side: about 30 degrees.
	// While a page asks, and after that no longer, as looking for a camera that was turned far is work.
	aimWanted = 5 * time.Second
	aimAgain  = 5 * time.Second // After a whole search that found nothing.
)

// turn is how far a camera has been turned since it was measured, in radians. Down and right are positive.
type turn struct{ tilt, pan float64 }

type matrix [3][3]float64

// matrix gives the measured camera's coordinates from the turned one's: x to the right, y down, z forward.
func (by turn) matrix() matrix {
	st, ct := math.Sincos(by.tilt)
	sp, cp := math.Sincos(by.pan)
	return matrix{{cp, 0, sp}, {-st * sp, ct, st * cp}, {-ct * sp, -st, ct * cp}}
}

// seenAs draws what a camera turned like from saw as it would look when turned like to. Where from saw nothing it is -1.
func (small scene) seenAs(from, to turn, focal float64) scene {
	result := scene{width: small.width, height: small.height, pixels: make([]float32, len(small.pixels))}
	a, b := from.matrix(), to.matrix()
	var m matrix
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				m[i][j] += a[k][i] * b[k][j]
			}
		}
	}
	middleX, middleY := float64(small.width-1)/2, float64(small.height-1)/2
	for row := range small.height {
		for column := range small.width {
			u, v := (float64(column)-middleX)/focal, (float64(row)-middleY)/focal
			depth := m[2][0]*u + m[2][1]*v + m[2][2]
			x := (m[0][0]*u+m[0][1]*v+m[0][2])/depth*focal + middleX
			y := (m[1][0]*u+m[1][1]*v+m[1][2])/depth*focal + middleY
			at := row*small.width + column
			result.pixels[at] = -1
			if depth <= 0 || !(x > -0.01 && y > -0.01 && x < float64(small.width)-0.99 && y < float64(small.height)-0.99) {
				continue
			}
			x, y = max(x, 0), max(y, 0)
			left, top := int(x), int(y)
			right, below := min(left+1, small.width-1), min(top+1, small.height-1)
			dx, dy := float32(x)-float32(left), float32(y)-float32(top)
			upper := small.pixels[top*small.width+left]*(1-dx) + small.pixels[top*small.width+right]*dx
			lower := small.pixels[below*small.width+left]*(1-dx) + small.pixels[below*small.width+right]*dx
			result.pixels[at] = upper*(1-dy) + lower*dy
		}
	}
	return result
}

func (small scene) isWhole(x, y int) bool {
	for row := y; row < y+patchSide; row++ {
		for _, value := range small.pixels[row*small.width+x:][:patchSide] {
			if value < 0 {
				return false
			}
		}
	}
	return true
}

type match struct {
	turn
	squares int // Of the earlier picture that should be in the new one.
	found   int // That look the same somewhere near.
	agree   int // That are moved by the same.
}

// sure says that this is the turn. People hide squares, so many can be missing; but squares that are found where they are
// not only look alike, and those do not agree with each other.
func (one match) sure() bool {
	return one.agree >= enoughSquares && one.agree*5 >= one.found*3 && one.agree*5 >= one.squares
}

// matchNear corrects a guess of the turn by where the squares of the earlier picture are in the new one.
func matchNear(before scene, then turn, now scene, guess turn, focal float64) match {
	result := match{turn: guess}
	for range 3 {
		expected := before.seenAs(then, result.turn, focal)
		xs, ys := []int{}, []int{}
		result.squares = 0
		for y := searchRange; y+patchSide+searchRange <= now.height; y += patchSide {
			for x := searchRange; x+patchSide+searchRange <= now.width; x += patchSide {
				if !expected.isWhole(x, y) || !expected.hasDetail(x, y) {
					continue
				}
				result.squares++
				if dx, dy, fit := now.search(expected, x, y); fit >= sameSquare {
					xs, ys = append(xs, dx), append(ys, dy)
				}
			}
		}
		result.found, result.agree = len(xs), 0
		if len(xs) < enoughSquares {
			return result
		}
		middleX, middleY := median(xs), median(ys)
		sumX, sumY := 0, 0
		for i := range xs {
			if max(math.Abs(float64(xs[i]-middleX)), math.Abs(float64(ys[i]-middleY))) <= 2 {
				result.agree++
				sumX, sumY = sumX+xs[i], sumY+ys[i]
			}
		}
		if result.agree < enoughSquares {
			return result
		}
		// A camera that is tilted down sees everything further up.
		dx, dy := float64(sumX)/float64(result.agree), float64(sumY)/float64(result.agree)
		result.pan -= math.Atan(dx / focal)
		result.tilt -= math.Atan(dy / focal)
		if math.Hypot(dx, dy) < 0.5 {
			break
		}
	}
	return result
}

func median(values []int) int {
	sorted := slices.Sorted(slices.Values(values))
	return sorted[len(sorted)/2]
}

type aimScene struct {
	scene
	turn
}

// findTurn looks near the last known turn, and with everywhere all around it too.
func findTurn(scenes []aimScene, now scene, last turn, focal float64, everywhere bool) (match, bool) {
	var best match
	for _, one := range scenes {
		if found := matchNear(one.scene, one.turn, now, last, focal); found.sure() && found.agree > best.agree {
			best = found
		}
	}
	if best.sure() || !everywhere {
		return best, best.sure()
	}
	for _, one := range scenes {
		for _, pan := range []float64{0, -aimStep, aimStep} {
			for i := range 2*aimSteps + 1 {
				// The nearest first: 0, 1, -1, 2, -2 ...
				tilt := float64((i+1)/2) * aimStep
				if i%2 == 0 {
					tilt = -tilt
				}
				found := matchNear(one.scene, one.turn, now, turn{last.tilt + tilt, last.pan + pan}, focal)
				if found.sure() && found.agree > best.agree {
					best = found
				}
			}
			if best.sure() {
				return best, true
			}
		}
	}
	return best, false
}

// place is a camera in places.json.
type place struct {
	Position [3]float64 `json:"position"` // Metres, z up from the floor.
	Rotation matrix     `json:"rotation"` // World from camera.
	Focal    float64    `json:"focal"`    // Pixels.
	Size     [2]int     `json:"size"`
}

func (one place) isRight() bool {
	return one.Focal > 0 && one.Size[0] > 0 && one.Size[1] > 0 && one.Position[2] > 0 && one.Rotation != matrix{}
}

// aimed is what is known of a camera's turn.
type aimed struct {
	turn     turn
	sure     bool
	picture  *byte     // The first byte of the picture that it is from.
	searched time.Time // When it was last looked for everywhere, in vain.
	added    time.Time // The newest of the scenes, in this run.
	scenes   []aimScene
	loaded   bool
}

func (receiver *Receiver) aimPath(parts ...string) string {
	return filepath.Join(append([]string{receiver.folder, "aim"}, parts...)...)
}

// loadPlaces needs aimMutex.
func (receiver *Receiver) loadPlaces() {
	if receiver.places != nil {
		return
	}
	receiver.places = map[string]place{}
	data, err := os.ReadFile(receiver.aimPath("places.json"))
	if err == nil {
		err = json.Unmarshal(data, &receiver.places)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("Could not read where the cameras are: %v", err)
	}
}

// takePlaces is POST /api/aim: the file with the cameras' measured places, or the one with the drawn field.
func (receiver *Receiver) takePlaces(w http.ResponseWriter, r *http.Request) {
	// See takeReport.
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "send JSON with POST", http.StatusUnsupportedMediaType)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<18))
	if err != nil {
		http.Error(w, "the file is too large", http.StatusBadRequest)
		return
	}
	var kind struct {
		Perimeter []struct{ X, Y *float64 } `json:"perimeter"`
		Level     bool                      `json:"level"`
		Cameras   map[string]json.RawMessage
	}
	if json.Unmarshal(data, &kind) != nil || len(kind.Cameras) == 0 {
		http.Error(w, "this is neither positions.json nor field-map.json", http.StatusBadRequest)
		return
	}
	receiver.aimMutex.Lock()
	defer receiver.aimMutex.Unlock()
	if kind.Perimeter != nil {
		if len(kind.Perimeter) < 3 || slices.ContainsFunc(kind.Perimeter,
			func(p struct{ X, Y *float64 }) bool { return p.X == nil || p.Y == nil }) {
			http.Error(w, "the drawing has no closed perimeter", http.StatusBadRequest)
			return
		}
		err = receiver.keepAim("drawing.json", data)
	} else {
		if !kind.Level {
			http.Error(w, "these places do not say where the floor is: measure the cameras again", http.StatusBadRequest)
			return
		}
		places := map[string]place{}
		for name, one := range kind.Cameras {
			var read place
			if !ValidName(name) || json.Unmarshal(one, &read) != nil || !read.isRight() {
				http.Error(w, "the place of the camera "+name+" cannot be read", http.StatusBadRequest)
				return
			}
			places[name] = read
		}
		err = receiver.changePlaces(places)
		receiver.aimAsked = receiver.now() // So that what the cameras see now is taken at once.
	}
	if err != nil {
		log.Printf("Could not keep where the cameras are: %v", err)
		http.Error(w, "the file could not be kept: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (receiver *Receiver) keepAim(name string, data []byte) error {
	if err := os.MkdirAll(receiver.aimPath(), 0o755); err != nil {
		return err
	}
	return keepFile(receiver.aimPath(name), data)
}

// changePlaces needs aimMutex. A camera with another place than before begins anew: how it hangs now is how it was measured.
func (receiver *Receiver) changePlaces(places map[string]place) error {
	receiver.loadPlaces()
	data, err := json.MarshalIndent(places, "", "  ")
	if err != nil {
		return err
	}
	for name, one := range receiver.places {
		if places[name] != one {
			if err := os.RemoveAll(receiver.aimPath(name)); err != nil {
				return err
			}
			delete(receiver.aims, name)
		}
	}
	receiver.places = places
	return receiver.keepAim("places.json", data)
}

// loadAimScenes gives the newest first.
func (receiver *Receiver) loadAimScenes(name string) []aimScene {
	paths, _ := filepath.Glob(receiver.aimPath(name, "*.png"))
	slices.Sort(paths)
	slices.Reverse(paths)
	scenes := []aimScene{}
	for _, path := range paths {
		var at int64
		var tilt, pan int
		if _, err := fmt.Sscanf(filepath.Base(path), "%d_%d_%d.png", &at, &tilt, &pan); err != nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		picture, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			_ = os.Remove(path) // Cut off by a power cut.
			continue
		}
		scenes = append(scenes, aimScene{newScene(picture), turn{radians(float64(tilt) / 1000), radians(float64(pan) / 1000)}})
	}
	return scenes
}

func degrees(angle float64) float64 { return angle * 180 / math.Pi }
func radians(angle float64) float64 { return angle * math.Pi / 180 }

func (receiver *Receiver) addAimScene(name string, one *aimed, now scene, how turn) error {
	data, err := now.png()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(receiver.aimPath(name), 0o755); err != nil {
		return err
	}
	file := fmt.Sprintf("%013d_%d_%d.png", receiver.now().UnixMilli(), int(math.Round(degrees(how.tilt)*1000)),
		int(math.Round(degrees(how.pan)*1000)))
	if err := replaceFile(receiver.aimPath(name, file), data); err != nil {
		return err
	}
	one.added = receiver.now()
	one.scenes = append([]aimScene{{now, how}}, one.scenes...)
	paths, _ := filepath.Glob(receiver.aimPath(name, "*.png"))
	slices.Sort(paths)
	// The first one stays: it is from when the camera was measured, and has no error from the ones between.
	for len(paths) > maxAimScenes {
		_ = os.Remove(paths[1])
		paths = slices.Delete(paths, 1, 2)
	}
	if len(one.scenes) > maxAimScenes {
		one.scenes = slices.Delete(one.scenes, maxAimScenes-1, maxAimScenes)
	}
	return nil
}

// watchAims follows how far the measured cameras are turned, until stop is closed: every second while a page asks. In
// between it only takes in how the light changes, or a camera would not be known again in the evening.
func (receiver *Receiver) watchAims(stop <-chan struct{}) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for i := 0; ; i++ {
		select {
		case <-stop:
			return
		case <-ticker.C:
			receiver.aimMutex.Lock()
			wanted := receiver.now().Sub(receiver.aimAsked) < aimWanted
			receiver.aimMutex.Unlock()
			if wanted || i%40 == 0 {
				receiver.followAims(wanted)
			}
		}
	}
}

func (receiver *Receiver) followAims(wanted bool) {
	receiver.mutex.Lock()
	pictures := map[string][]byte{}
	for name, one := range receiver.feeds {
		if one.Live && one.picture != nil {
			pictures[name] = one.picture
		}
	}
	receiver.mutex.Unlock()
	receiver.aimMutex.Lock()
	receiver.loadPlaces()
	names := []string{}
	for name := range receiver.places {
		if pictures[name] != nil {
			names = append(names, name)
		}
	}
	receiver.aimMutex.Unlock()
	for _, name := range names {
		if err := receiver.followAim(name, pictures[name], wanted); err != nil {
			log.Printf("%s: cannot tell how it is turned: %v", name, err)
		}
	}
}

func (receiver *Receiver) followAim(name string, picture []byte, wanted bool) error {
	receiver.aimMutex.Lock()
	place, isPlaced := receiver.places[name]
	one := receiver.aims[name]
	if one == nil {
		one = &aimed{}
		receiver.aims[name] = one
	}
	if !one.loaded {
		one.scenes, one.loaded = receiver.loadAimScenes(name), true
		if len(one.scenes) > 0 {
			one.turn = one.scenes[0].turn
		}
	}
	scenes, last, wasSure := slices.Clone(one.scenes), one.turn, one.sure
	now := receiver.now()
	everywhere := wanted && now.Sub(one.searched) > aimAgain
	seen := one.picture == &picture[0]
	receiver.aimMutex.Unlock()
	if !isPlaced || seen {
		return nil
	}
	decoded, err := jpeg.Decode(bytes.NewReader(picture))
	if err != nil {
		return err
	}
	small := newScene(decoded)
	focal := place.Focal * sceneWidth / float64(place.Size[0])
	// Without the lock: a whole search can take seconds.
	found, sure := findTurn(scenes, small, last, focal, everywhere)

	receiver.aimMutex.Lock()
	defer receiver.aimMutex.Unlock()
	if receiver.aims[name] != one || receiver.places[name] != place {
		return nil // Measured anew in the meantime.
	}
	one.picture = &picture[0]
	if len(scenes) == 0 {
		if !small.saysEnough() {
			return nil // Too dark to be known again.
		}
		one.turn, one.sure = turn{}, true
		return receiver.addAimScene(name, one, small, turn{})
	}
	if one.sure = sure; !sure {
		if everywhere {
			one.searched = receiver.now()
		}
		return nil
	}
	one.turn, one.searched = found.turn, time.Time{}
	stands := wasSure && math.Hypot(found.tilt-last.tilt, found.pan-last.pan) < radians(0.2)
	newView := !slices.ContainsFunc(scenes, func(before aimScene) bool {
		return math.Hypot(found.tilt-before.tilt, found.pan-before.pan) < radians(3)
	})
	// Not too often, as each one is as wrong as the ones it was compared with, and a little more.
	newLight := found.agree*2 < found.squares && receiver.now().Sub(one.added) > 5*time.Minute
	if stands && (newView || newLight) {
		return receiver.addAimScene(name, one, small, found.turn)
	}
	return nil
}

func (small scene) saysEnough() bool {
	count := 0
	for y := searchRange; y+patchSide+searchRange <= small.height; y += patchSide {
		for x := searchRange; x+patchSide+searchRange <= small.width; x += patchSide {
			if small.hasDetail(x, y) {
				count++
			}
		}
	}
	return count >= enoughSquares
}

// showAims is GET /aim.json, for the page that says which way to tilt.
func (receiver *Receiver) showAims(w http.ResponseWriter) {
	type camera struct {
		place
		Known bool    `json:"known"` // Whether tilt and pan are how it is turned now.
		Tilt  float64 `json:"tilt"`  // Degrees since it was measured, down and right positive.
		Pan   float64 `json:"pan"`
	}
	answer := struct {
		Cameras map[string]camera `json:"cameras"`
		Drawing json.RawMessage   `json:"drawing"`
	}{Cameras: map[string]camera{}}
	receiver.aimMutex.Lock()
	receiver.aimAsked = receiver.now()
	receiver.loadPlaces()
	for name, place := range receiver.places {
		one := camera{place: place}
		if how := receiver.aims[name]; how != nil {
			one.Known, one.Tilt, one.Pan = how.sure, degrees(how.turn.tilt), degrees(how.turn.pan)
		}
		answer.Cameras[name] = one
	}
	if data, err := os.ReadFile(receiver.aimPath("drawing.json")); err == nil && json.Valid(data) {
		answer.Drawing = data
	}
	receiver.aimMutex.Unlock()
	answerJson(w, http.StatusOK, answer)
}
