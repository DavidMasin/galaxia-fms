// The cameras: which there are, from the camera receiver, and how much moves in front of each.

package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // The receiver's pictures.
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const maxPictureBytes = 4 << 20

// camera is one camera as the receiver lists it.
type camera struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Live     bool   `json:"live"`
	Problem  string `json:"problem,omitempty"`
	State    string `json:"state,omitempty"`
	Order    int    `json:"order"`
	View     string `json:"view"`
	Picture  string `json:"picture"`
	Activity int    `json:"activity"` // How much moves in the picture, 0 to 100.
	// How long after it was taken a picture reaches the receiver. The camera's own delay and OBS's come on top.
	LateMs float64 `json:"late_ms,omitempty"`
	Off    bool    `json:"off"` // Kept off the stream.
	// Faces are to be blurred in this camera's films. Live nothing finds them.
	Faces bool `json:"faces,omitempty"`
}

// receiver asks the camera receiver on this computer. Never through a proxy.
type receiver struct {
	client  *http.Client
	address string
}

func newReceiver(address string) *receiver {
	return &receiver{address: address, client: &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}}
}

func (receiver *receiver) get(ctx context.Context, path string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, receiver.address+path, nil)
	if err != nil {
		return nil, err
	}
	response, err := receiver.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, statusError(response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, limit))
}

type statusError int

func (code statusError) Error() string {
	return fmt.Sprintf("the answer was %d %s", int(code), http.StatusText(int(code)))
}

// list gives the cameras in the order a person put them in. A receiver from before the list existed gives its status,
// which has the same names in it.
func (receiver *receiver) list(ctx context.Context) ([]camera, error) {
	data, err := receiver.get(ctx, "/cameras.json", 1<<20)
	if status, ok := err.(statusError); ok && status == http.StatusNotFound {
		data, err = receiver.get(ctx, "/status.json", 1<<20)
	}
	if err != nil {
		return nil, err
	}
	var answer struct {
		Cameras []camera `json:"cameras"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("the camera receiver's list cannot be read: %w", err)
	}
	cameras := []camera{}
	for _, one := range answer.Cameras {
		if one.Name == "" {
			continue
		}
		if one.Label == "" {
			one.Label = one.Name
		}
		if !strings.HasPrefix(one.View, "/") {
			one.View = "/watch/" + url.PathEscape(one.Name)
		}
		if !strings.HasPrefix(one.Picture, "/") {
			one.Picture = "/picture/" + url.PathEscape(one.Name)
		}
		cameras = append(cameras, one)
	}
	sort.SliceStable(cameras, func(i, j int) bool {
		if cameras[i].Order != cameras[j].Order {
			return cameras[i].Order < cameras[j].Order
		}
		return cameras[i].Name < cameras[j].Name
	})
	return cameras, nil
}

const (
	gridWidth, gridHeight = 64, 36
	// A point counts as moving when its brightness or colour changes by more than the noise of a cheap camera in poor
	// light.
	movingBy = 14
	// This part of the picture moving counts as 100. A robot across the field covers about a hundredth of it.
	fullActivity = 0.05
)

// motion measures how much moves in one camera's pictures, from one picture to the next.
type motion struct {
	last  []int
	level float64
}

func (motion *motion) add(picture []byte) error {
	decoded, _, err := image.Decode(bytes.NewReader(picture))
	if err != nil {
		return err
	}
	points := shrink(decoded)
	if motion.last != nil {
		motion.level = 0.5*motion.level + 0.5*moved(motion.last, points)
	}
	motion.last = points
	return nil
}

// shrink gives the brightness and the two colours of a grid of small areas, 0 to 255: first all brightnesses, then all
// blues, then all reds.
func shrink(picture image.Image) []int {
	bounds := picture.Bounds()
	const areas = gridWidth * gridHeight
	points := make([]int, 3*areas)
	fast, _ := picture.(*image.YCbCr)
	for i := range areas {
		x, y := i%gridWidth, i/gridWidth
		var sum [3]int
		// Sixteen points in each area are enough to average the noise out.
		for part := range 16 {
			px := bounds.Min.X + (bounds.Dx()*(4*x+part%4)+bounds.Dx()/2)/(4*gridWidth)
			py := bounds.Min.Y + (bounds.Dy()*(4*y+part/4)+bounds.Dy()/2)/(4*gridHeight)
			px, py = min(px, bounds.Max.X-1), min(py, bounds.Max.Y-1)
			var point color.YCbCr
			if fast != nil {
				point = fast.YCbCrAt(px, py)
			} else {
				point = color.YCbCrModel.Convert(picture.At(px, py)).(color.YCbCr)
			}
			sum[0] += int(point.Y)
			sum[1] += int(point.Cb)
			sum[2] += int(point.Cr)
		}
		for channel := range sum {
			points[channel*areas+i] = sum[channel] / 16
		}
	}
	return points
}

// moved is the part of the picture that changed, 0 to 1. Colour counts too: a red bumper can be exactly as bright as
// the carpet. A change of the whole picture, as when the camera sets its exposure again or a cloud passes, is taken
// out first.
func moved(before, after []int) float64 {
	const areas = gridWidth * gridHeight
	var changed [areas]bool
	count := 0
	for channel := range 3 {
		before, after := before[channel*areas:][:areas], after[channel*areas:][:areas]
		total := 0
		for i := range after {
			total += after[i] - before[i]
		}
		shift := total / areas
		for i := range after {
			change := after[i] - before[i] - shift
			if (change > movingBy || change < -movingBy) && !changed[i] {
				changed[i] = true
				count++
			}
		}
	}
	return float64(count) / areas
}

func (motion *motion) activity() int {
	return min(100, int(100*motion.level/fullActivity+0.5))
}
