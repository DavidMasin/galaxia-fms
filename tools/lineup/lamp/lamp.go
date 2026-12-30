// Package lamp is a lamp and a camera that looks at it, both of which are not there: a motion JPEG over HTTP, as phones
// and small cameras send it, that is white while the lamp is on. With it can be measured how a film lies beside a log.
package lamp

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"sync"
	"time"
)

const picturesASecond = 30

// Lamp is off until somebody sets it.
type Lamp struct {
	mutex   sync.Mutex
	on      bool
	covered time.Time // Until then the camera gives nothing.
	dropped chan struct{}
	white   []byte
	black   []byte
}

// New makes one.
func New() *Lamp {
	picture := func(shade uint8) []byte {
		all := image.NewGray(image.Rect(0, 0, 640, 360))
		draw.Draw(all, all.Bounds(), image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
		var data bytes.Buffer
		_ = jpeg.Encode(&data, all, nil) // Into memory, of a size that JPEG has.
		return data.Bytes()
	}
	return &Lamp{white: picture(235), black: picture(20), dropped: make(chan struct{})}
}

// Set turns the lamp on or off.
func (lamp *Lamp) Set(on bool) {
	lamp.mutex.Lock()
	defer lamp.mutex.Unlock()
	lamp.on = on
}

// Drop pulls the camera's plug for a time.
func (lamp *Lamp) Drop(gone time.Duration) {
	lamp.mutex.Lock()
	defer lamp.mutex.Unlock()
	lamp.covered = time.Now().Add(gone)
	close(lamp.dropped)
	lamp.dropped = make(chan struct{})
}

func (lamp *Lamp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	lamp.mutex.Lock()
	gone, dropped := time.Now().Before(lamp.covered), lamp.dropped
	lamp.mutex.Unlock()
	if gone {
		http.Error(w, "the camera is not plugged in", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=picture")
	ticker := time.NewTicker(time.Second / picturesASecond)
	defer ticker.Stop()
	for {
		lamp.mutex.Lock()
		picture := lamp.black
		if lamp.on {
			picture = lamp.white
		}
		lamp.mutex.Unlock()
		_, err := fmt.Fprintf(w, "--picture\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n%s\r\n",
			len(picture), picture)
		if err != nil {
			return
		}
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-dropped:
			return
		case <-ticker.C:
		}
	}
}
