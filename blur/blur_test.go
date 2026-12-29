package blur

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blur.json")
	choices := Load(path)
	none, err := choices.For("left")
	require.NoError(t, err)
	assert.False(t, none.Any())

	first, err := choices.Set("left", Settings{Areas: []Area{{-0.1, 0.5, 0.3, 0.9}}})
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float64{0, 0.5, 0.2, 0.5}, []float64{first.Areas[0].X, first.Areas[0].Y, first.Areas[0].Width, first.Areas[0].Height}, 1e-9)
	assert.Equal(t, "1", first.Version)
	same, err := choices.Set("left", Settings{Areas: first.Areas, FacesLive: true})
	require.NoError(t, err)
	assert.Equal(t, "1", same.Version, "the stream's tick changes no film")
	other, err := choices.Set("right", Settings{Faces: true})
	require.NoError(t, err)
	assert.Equal(t, "2", other.Version)
	off, err := choices.Set("right", Settings{})
	require.NoError(t, err)
	assert.Equal(t, "3", off.Version, "a version is never given twice")
	require.NoError(t, choices.SetDeleteWhole(true))

	again := Load(path)
	assert.True(t, again.DeleteWhole())
	left, err := again.For("left")
	require.NoError(t, err)
	assert.Equal(t, same, left)

	for _, area := range []Area{{0.5, 0.5, 0, 0.2}, {1.2, 0, 0.3, 0.3}, {math.NaN(), 0, 0.5, 0.5}, {0.1, 0.1, -0.05, 0.4}} {
		_, err := choices.Set("left", Settings{Areas: []Area{area}})
		assert.Error(t, err, area)
	}
	_, err = choices.Set("left", Settings{Areas: make([]Area, 21)})
	assert.Error(t, err)
}

func TestABrokenFileIsNotNothingToBlur(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blur.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"cameras": {"left`), 0o644))
	choices := Load(path)
	_, err := choices.For("left")
	assert.ErrorIs(t, err, ErrUnreadable)
	assert.Error(t, choices.SetDeleteWhole(true))
	_, err = choices.Set("left", Settings{Faces: true})
	require.NoError(t, err)
	_, err = choices.For("right")
	assert.NoError(t, err)
}

func TestCoverLeavesNothingToRead(t *testing.T) {
	const width, height = 320, 180
	picture := make([]byte, width*height*3/2)
	rand.New(rand.NewSource(1)).Read(picture)
	before := append([]byte{}, picture...)
	coverAll(picture, width, height, []Area{{0.25, 0.25, 0.5, 0.5}}, []Box{{X: -20, Y: -20, Width: 40, Height: 40}, {X: 310, Y: 170, Width: 50, Height: 50}})
	covered := func(x, y int) bool {
		return x >= 80 && x < 240 && y >= 45 && y < 135 || x < 20 && y < 20 || x >= 310 && y >= 170
	}
	changed, steepest := 0, 0.0
	for y := range height {
		for x := range width {
			at := y*width + x
			if !covered(x, y) {
				// Of a border at an odd place the next pixel is covered too.
				if !covered(x+1, y) && !covered(x-1, y) && !covered(x, y+1) && !covered(x, y-1) {
					require.Equal(t, before[at], picture[at], "%d, %d", x, y)
				}
				continue
			}
			if before[at] != picture[at] {
				changed++
			}
			if x > 81 && x < 239 && covered(x-1, y) {
				steepest = max(steepest, math.Abs(float64(picture[at])-float64(picture[at-1])))
			}
		}
	}
	assert.Greater(t, changed, 14000)
	assert.Less(t, steepest, 8.0, "single pixels can still be told apart")
	// Areas at the edge, and as large as the picture.
	coverAll(picture, width, height, []Area{{0, 0, 1, 1}, {0.99, 0.99, 0.01, 0.01}}, nil)
}

func TestTracks(t *testing.T) {
	face := func(x, y, score float64) Box { return Box{x, y, 20, 20, score} }
	all := &tracker{}
	for i := range 20 {
		at := float64(i) * 0.1
		var boxes []Box
		if i < 5 || i > 10 { // Not found for half a second, while it moves on.
			boxes = append(boxes, face(100+float64(i)*10, 50, 0.5))
		}
		boxes = append(boxes, face(130, 100, 0.9)) // Beside its way.
		if i == 3 {
			boxes = append(boxes, face(400, 300, 0.4)) // Once, and hardly like a face.
		}
		all.add(at, boxes)
	}
	tracks := all.finish()
	require.Len(t, tracks, 2)
	covers := func(at, x, y float64) bool {
		for _, box := range places(tracks, at) {
			if x >= box.X && x <= box.X+box.Width && y >= box.Y && y <= box.Y+box.Height {
				return true
			}
		}
		return false
	}
	for i := range 20 {
		assert.True(t, covers(float64(i)*0.1, 110+float64(i)*10, 60), "picture %d", i)
	}
	assert.True(t, covers(1.9+0.5, 300, 60), "it is held a while after the last find")
	assert.False(t, covers(1.9+0.8, 300, 60))
	assert.False(t, covers(0.3, 410, 310))
}
