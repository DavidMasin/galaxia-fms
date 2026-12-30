// Package blur makes a copy of a film in which parts of the picture, and the faces it finds, cannot be recognised. It
// knows nothing of cameras and recordings; those are in the package camera.
package blur

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
)

const (
	mostAreas = 20
	// An area smaller than this part of the picture's side is a slip of the hand, not an area.
	smallestSide = 0.005
)

// Area is a rectangle in a camera's picture, as fractions of its width and height from the top left.
type Area struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Settings are what somebody chose for one camera.
type Settings struct {
	Version string `json:"version"` // Another one after every change; "" when nobody has chosen anything.
	Faces   bool   `json:"faces"`
	// FacesLive: the camera may be on a livestream although the faces there are not blurred.
	FacesLive bool   `json:"faces_live"`
	Areas     []Area `json:"areas"`
}

// Any says whether there is anything to blur.
func (settings Settings) Any() bool { return settings.Faces || len(settings.Areas) > 0 }

// same leaves out what does not change the picture.
func (settings Settings) same(other Settings) bool {
	return settings.Faces == other.Faces && slices.Equal(settings.Areas, other.Areas)
}

type choices struct {
	Counter     int                 `json:"counter"` // The newest version given out.
	DeleteWhole bool                `json:"delete_whole"`
	Cameras     map[string]Settings `json:"cameras"`
}

// Choices are what was chosen for all cameras, kept in one file.
type Choices struct {
	path    string
	mutex   sync.Mutex
	chosen  choices
	problem error // The file is there and cannot be read: nobody knows what has to be blurred.
}

// ErrUnreadable is what everything ends in while the file cannot be read.
var ErrUnreadable = errors.New("what is to be blurred could not be read")

// Load reads the choices. A file that cannot be read is no reason to go on without blur; see For.
func Load(path string) *Choices {
	result := &Choices{path: path, chosen: choices{Cameras: map[string]Settings{}}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return result
	}
	if err == nil {
		err = json.Unmarshal(data, &result.chosen)
	}
	if err != nil {
		result.problem = fmt.Errorf("%w: %s: %w", ErrUnreadable, filepath.Base(path), err)
	}
	if result.chosen.Cameras == nil {
		result.chosen.Cameras = map[string]Settings{}
	}
	return result
}

// For gives a camera's settings. Whoever gets an error must not let any picture go.
func (choices *Choices) For(camera string) (Settings, error) {
	choices.mutex.Lock()
	defer choices.mutex.Unlock()
	settings := choices.chosen.Cameras[camera]
	settings.Areas = append([]Area{}, settings.Areas...)
	return settings, choices.problem
}

// All gives the settings of all cameras that have some.
func (choices *Choices) All() (map[string]Settings, error) {
	choices.mutex.Lock()
	defer choices.mutex.Unlock()
	result := map[string]Settings{}
	for name, settings := range choices.chosen.Cameras {
		settings.Areas = append([]Area{}, settings.Areas...)
		result[name] = settings
	}
	return result, choices.problem
}

// DeleteWhole says whether the film without blur goes once the blurred one is there.
func (choices *Choices) DeleteWhole() bool {
	choices.mutex.Lock()
	defer choices.mutex.Unlock()
	return choices.chosen.DeleteWhole && choices.problem == nil
}

// SetDeleteWhole changes that.
func (choices *Choices) SetDeleteWhole(yes bool) error {
	choices.mutex.Lock()
	defer choices.mutex.Unlock()
	if choices.problem != nil {
		return choices.problem
	}
	changed := choices.chosen
	changed.DeleteWhole = yes
	return choices.save(changed)
}

// Set changes one camera's settings and gives them their version. It also ends a state of not being able to read the
// file, as somebody has now looked at what is to be blurred.
func (choices *Choices) Set(camera string, settings Settings) (Settings, error) {
	if len(settings.Areas) > mostAreas {
		return Settings{}, fmt.Errorf("a camera has at most %d areas", mostAreas)
	}
	areas := make([]Area, len(settings.Areas))
	for i, area := range settings.Areas {
		right, bottom := min(area.X+area.Width, 1), min(area.Y+area.Height, 1)
		// In steps that nobody sees, so that the same area read and saved again is the same.
		even := func(value float64) float64 { return math.Round(value*1e4) / 1e4 }
		area.X, area.Y = even(max(area.X, 0)), even(max(area.Y, 0))
		area.Width, area.Height = even(right-area.X), even(bottom-area.Y)
		if !(area.Width >= smallestSide) || !(area.Height >= smallestSide) { // Also what is no number.
			return Settings{}, errors.New("an area is too small, or outside of the picture")
		}
		areas[i] = area
	}
	settings.Areas = areas
	choices.mutex.Lock()
	defer choices.mutex.Unlock()
	before, known := choices.chosen.Cameras[camera]
	changed := choices.chosen
	settings.Version = before.Version
	if !known || !before.same(settings) {
		changed.Counter++
		settings.Version = strconv.Itoa(changed.Counter)
	}
	changed.Cameras = map[string]Settings{camera: settings}
	for name, other := range choices.chosen.Cameras {
		if name != camera {
			changed.Cameras[name] = other
		}
	}
	return settings, choices.save(changed)
}

func (kept *Choices) save(changed choices) error {
	data, err := json.MarshalIndent(changed, "", "  ")
	if err == nil {
		err = os.WriteFile(kept.path+".new", data, 0o644)
	}
	if err == nil {
		err = os.Rename(kept.path+".new", kept.path)
	}
	if err == nil {
		kept.chosen, kept.problem = changed, nil
	}
	return err
}
