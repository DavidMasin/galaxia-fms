package camera

import (
	"bytes"
	"github.com/stretchr/testify/assert"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"
)

// room is a pretend room with boxes of different greys, seen by a camera that is shifted by dx, dy pixels and turned by
// roll radians (in pixels of 1280 x 720, drawn at half that), in another light, with people who stand somewhere else each time.
func room(dx, dy, roll, light float64, people uint64) image.Image {
	picture := image.NewRGBA(image.Rect(0, 0, 640, 360))
	boxes := rand.New(rand.NewPCG(7, 7))
	type box struct{ x, y, w, h, grey float64 }
	things := []box{}
	for range 150 {
		things = append(things, box{boxes.Float64()*1600 - 160, boxes.Float64()*1000 - 140, 30 + boxes.Float64()*120,
			30 + boxes.Float64()*100, 40 + boxes.Float64()*180})
	}
	walk := rand.New(rand.NewPCG(people, 3))
	persons := []box{}
	for range 4 {
		persons = append(persons, box{walk.Float64() * 1200, walk.Float64() * 400, 90, 300, 20})
	}
	noise := rand.New(rand.NewPCG(people, 5))
	sin, cos := math.Sincos(roll)
	for row := range 360 {
		for column := range 640 {
			x, y := 2*column, 2*row
			cx, cy := float64(x)-640, float64(y)-360
			rx, ry := cos*cx-sin*cy+640+dx, sin*cx+cos*cy+360+dy
			grey := 120.0
			for _, one := range things {
				if rx >= one.x && rx < one.x+one.w && ry >= one.y && ry < one.y+one.h {
					grey = one.grey
				}
			}
			for _, one := range persons {
				if float64(x) >= one.x && float64(x) < one.x+one.w && float64(y) >= one.y && float64(y) < one.y+one.h {
					grey = one.grey
				}
			}
			value := uint8(min(max(grey*light+noise.NormFloat64()*4, 0), 255))
			picture.SetRGBA(column, row, color.RGBA{value, value, value, 255})
		}
	}
	return picture
}

func TestCompare(t *testing.T) {
	before := newScene(room(0, 0, 0, 1, 1))
	for _, test := range []struct {
		name string
		now  image.Image
		want verdict
	}{
		{"the same, with other people", room(0, 0, 0, 1, 2), verdictStill},
		{"half the light", room(0, 0, 0, 0.5, 3), verdictStill},
		{"pushed a little", room(14, 0, 0, 1, 4), verdictMoved},
		{"pushed down, in less light", room(0, 30, 0, 0.6, 5), verdictMoved},
		{"rolled by 2 degrees", room(0, 0, 0.035, 1, 6), verdictMoved},
		{"turned far away", room(500, 300, 0, 1, 7), verdictDifferent},
		{"the lights are off", room(0, 0, 0, 0.03, 8), verdictUnknown},
	} {
		result := compare(before, newScene(test.now))
		assert.Equal(t, test.want, result.verdict(), "%s: %+v", test.name, result)
	}
	plain := newScene(image.NewGray(image.Rect(0, 0, 1280, 720)))
	assert.Equal(t, verdictUnknown, compare(plain, before).verdict())
}

func TestReceiverNoticesAMovedCamera(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	show := func(picture image.Image, times int) string {
		var data bytes.Buffer
		assert.Nil(t, jpeg.Encode(&data, picture, nil))
		request(receiver, "POST", "/picture?name=pi", "10.0.100.207", "x", data.Bytes())
		for range times {
			receiver.comparePlaces()
		}
		return receiver.status().Cameras[0].Check
	}
	right, pushed := room(0, 0, 0, 1, 1), room(40, 10, 0, 1, 2)
	assert.Empty(t, show(right, movedAfter+1))
	assert.Empty(t, show(pushed, movedAfter-1))
	assert.Contains(t, show(pushed, 1), "moved")
	assert.Empty(t, show(right, movedAfter))
	assert.Contains(t, show(pushed, movedAfter), "moved")
	// A person says that it is right where it is now.
	sendJSON(t, receiver, "POST", "/api/cameras/pi", "127.0.0.1", "localhost:8791", map[string]any{"checked": true})
	assert.Empty(t, show(pushed, movedAfter+1))
}
