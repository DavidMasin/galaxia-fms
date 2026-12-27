package camera

import (
	"bytes"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"image"
	"image/jpeg"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const testFocal = 1330.0 // Of pictures of 1280 x 720.

// hall is what a camera sees that hangs in the middle of a painted ball and is turned by so many degrees. room gives the
// paint: a flat picture of 80 degrees that is large enough for all turns.
func hall(tilt, pan, light float64, people uint64) image.Image {
	paint := newBigRoom(people)
	picture := image.NewGray(image.Rect(0, 0, 640, 360))
	m := turn{radians(tilt), radians(pan)}.matrix()
	for row := range 360 {
		for column := range 640 {
			u, v := (float64(column)-319.5)*2/testFocal, (float64(row)-179.5)*2/testFocal
			x, y, z := m[0][0]*u+m[0][1]*v+m[0][2], m[1][0]*u+m[1][1]*v+m[1][2], m[2][0]*u+m[2][1]*v+m[2][2]
			picture.Pix[row*picture.Stride+column] = uint8(min(paint(x/z, y/z)*light, 255))
		}
	}
	return picture
}

// newBigRoom paints boxes everywhere that a camera can be turned to, and other people each time.
func newBigRoom(people uint64) func(x, y float64) float64 {
	const cell = 0.05
	random := func(a, b int, salt uint64) float64 {
		h := (uint64(a+5000)*73856093 ^ uint64(b+5000)*19349663 ^ salt*83492791) * 0x9E3779B97F4A7C15
		return float64(h>>40) / (1 << 24)
	}
	return func(x, y float64) float64 {
		for i := range 3 {
			px := random(i, 1, people)*0.8 - 0.4
			if math.Abs(x-px) < 0.03 && y > -0.1 && y < 0.15 {
				return 20
			}
		}
		// Rows of boxes that are shifted, so that no turn looks like another one.
		b := int(math.Floor(y / cell))
		x += random(0, b, 9)
		a := int(math.Floor(x / cell))
		inX, inY := x/cell-float64(a), y/cell-float64(b)
		if inX > 0.3+0.6*random(a, b, 2) || inY > 0.4+0.5*random(a, b, 3) {
			return 110
		}
		return 40 + 180*random(a, b, 1)
	}
}

func TestFindTurn(t *testing.T) {
	t.Parallel()
	before := []aimScene{{newScene(hall(0, 0, 1, 1)), turn{}}}
	const focal = testFocal / 4
	for _, test := range []struct{ tilt, pan, light float64 }{
		{0, 0, 1}, {1, 0, 1}, {-3, 0.5, 0.6}, {8, -1, 1}, {-11, 2, 0.7}, {14, 3, 1},
	} {
		now := newScene(hall(test.tilt, test.pan, test.light, 5))
		began := time.Now()
		found, sure := findTurn(before, now, turn{}, focal, true)
		t.Logf("%+v: %v %.2f %.2f, %d of %d squares, %v", test, sure, degrees(found.tilt), degrees(found.pan), found.agree,
			found.squares, time.Since(began))
		assert.True(t, sure, "%+v", test)
		assert.InDelta(t, test.tilt, degrees(found.tilt), 0.3)
		assert.InDelta(t, test.pan, degrees(found.pan), 0.3)
	}
	// Another place altogether, and no light: nothing is said rather than something wrong.
	for name, picture := range map[string]image.Image{"dark": hall(0, 0, 0.001, 1), "elsewhere": hall(0, 45, 1, 1)} {
		_, sure := findTurn(before, newScene(picture), turn{}, focal, true)
		assert.False(t, sure, name)
	}
}

const testPlaces = `{"level": true, "cameras": {"gate": {"position": [0, 0, 3.5], "focal": 1330, "size": [1280, 720],
	"rotation": [[0, -0.5, 0.866], [-1, 0, 0], [0, -0.866, -0.5]]}}}`

func ask(receiver *Receiver, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://localhost:8791"+path, strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:5000"
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	receiver.ServeHTTP(recorder, request)
	return recorder
}

func TestAimFollowsACamera(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.NoError(t, err)
	see := func(tilt, light float64) {
		var data bytes.Buffer
		assert.NoError(t, jpeg.Encode(&data, hall(tilt, 0, light, uint64(10+tilt)), &jpeg.Options{Quality: 85}))
		receiver.mutex.Lock()
		receiver.feeds["gate"] = &feed{Name: "gate", Live: true, picture: data.Bytes()}
		receiver.mutex.Unlock()
		receiver.followAims(true)
	}
	type answer struct {
		Cameras map[string]struct {
			Known    bool
			Tilt     float64
			Focal    float64
			Position []float64
		}
		Drawing map[string]any
	}
	aims := func() (result answer) {
		response := ask(receiver, http.MethodGet, "/aim.json", "")
		assert.Equal(t, http.StatusOK, response.Code)
		assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		return result
	}
	see(0, 1)
	assert.Empty(t, aims().Cameras)
	assert.Equal(t, http.StatusNoContent, ask(receiver, http.MethodPost, "/api/aim", testPlaces).Code)
	assert.False(t, aims().Cameras["gate"].Known)
	see(0, 1)
	assert.True(t, aims().Cameras["gate"].Known)
	assert.Equal(t, []float64{0, 0, 3.5}, aims().Cameras["gate"].Position)
	see(7, 1)
	assert.InDelta(t, 7, aims().Cameras["gate"].Tilt, 0.3)
	see(7, 0.001)
	assert.False(t, aims().Cameras["gate"].Known, "in the dark")

	// A new start knows it still, and the same places again do not make it begin anew.
	receiver, err = NewReceiver(folder)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, ask(receiver, http.MethodPost, "/api/aim", testPlaces).Code)
	see(9, 1)
	assert.InDelta(t, 9, aims().Cameras["gate"].Tilt, 0.3)
	// Measured anew, it is counted from how it hangs now.
	assert.Equal(t, http.StatusNoContent,
		ask(receiver, http.MethodPost, "/api/aim", strings.Replace(testPlaces, "3.5", "3.6", 1)).Code)
	see(9, 1)
	assert.InDelta(t, 0, aims().Cameras["gate"].Tilt, 0.1)

	drawing := `{"perimeter": [{"x": 0, "y": 0}, {"x": 5, "y": 0}, {"x": 5, "y": 5}], "cameras": {"gate": {"x": 0, "y": 1}}}`
	assert.Equal(t, http.StatusNoContent, ask(receiver, http.MethodPost, "/api/aim", drawing).Code)
	assert.Len(t, aims().Drawing["perimeter"], 3)
	assert.Len(t, aims().Cameras, 1)
}

func TestAimKeepsAFewLights(t *testing.T) {
	t.Parallel()
	receiver, err := NewReceiver(t.TempDir())
	assert.NoError(t, err)
	one := &aimed{}
	at := time.Now()
	receiver.now = func() time.Time { at = at.Add(time.Second); return at }
	small := newScene(hall(0, 0, 1, 1))
	for i := range 7 {
		assert.NoError(t, receiver.addAimScene("gate", one, small, turn{radians(float64(i)), radians(-1.5)}))
	}
	loaded := receiver.loadAimScenes("gate")
	assert.Len(t, loaded, maxAimScenes)
	assert.Len(t, one.scenes, maxAimScenes)
	for i, want := range []float64{6, 5, 4, 0} {
		assert.InDelta(t, want, degrees(loaded[i].tilt), 0.001)
		assert.InDelta(t, want, degrees(one.scenes[i].tilt), 0.001)
		assert.InDelta(t, -1.5, degrees(loaded[i].pan), 0.001)
	}
}

func TestAimRefusesOtherFiles(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.NoError(t, err)
	for _, body := range []string{`[]`, `{}`, `{"cameras": {}}`, strings.Replace(testPlaces, "true", "false", 1),
		strings.Replace(testPlaces, `"gate"`, `"../x"`, 1), strings.Replace(testPlaces, "1330", "0", 1),
		`{"perimeter": [{"x": 1}], "cameras": {"gate": {"x": 1, "y": 1}}}`} {
		assert.Equal(t, http.StatusBadRequest, ask(receiver, http.MethodPost, "/api/aim", body).Code, body)
	}
	_, err = os.Stat(receiver.aimPath())
	assert.ErrorIs(t, err, os.ErrNotExist)
	// Not to other computers, whether they may look or not.
	request := httptest.NewRequest(http.MethodGet, "http://10.0.100.20:8791/aim.json", nil)
	request.RemoteAddr = "10.0.100.5:5000"
	receiver.Viewers, _ = ParseViewers("10.0.100.5")
	recorder := httptest.NewRecorder()
	receiver.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusForbidden, recorder.Code)
}
