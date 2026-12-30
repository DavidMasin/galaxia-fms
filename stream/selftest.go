// Trying everything once without going live, so that the page can say what does not work before anybody watches.

package stream

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	testRecordSec = 6
	longestHeld   = 15 * time.Second
	// OBS's browser needs some seconds for its first pages.
	longestLoading = 20 * time.Second
	littleSpace    = 20 << 30 // Some hours of recordings.
	// A picture whose brightest and darkest parts differ by less than this shows nothing.
	blank = 8
)

// selfTest is what the page shows of the last test.
type selfTest struct {
	Running string  `json:"running,omitempty"` // What is being tried now.
	Results []check `json:"results"`
}

var errMatchBegan = errors.New("a match or a stream has begun")

// StartSelfTest begins the test, which takes about half a minute. It is seen in OBS but never by viewers.
func (studio *Studio) StartSelfTest() error {
	if !studio.director.Status().Connected {
		return errors.New("OBS is not connected")
	}
	if studio.busy() {
		return errors.New("something is on air, recorded or played now; test again afterwards")
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	if !studio.ready {
		return errors.New("the scenes are not in OBS yet; press Set up OBS")
	}
	if studio.test.Running != "" {
		return errors.New("the test is already running")
	}
	studio.test = selfTest{Running: "The cameras", Results: []check{}}
	go studio.runSelfTest()
	return nil
}

func (studio *Studio) runSelfTest() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, step := range []struct {
		name string
		try  func(context.Context) []check
	}{
		{"The cameras", studio.testCameras}, {"The overlay", studio.testOverlay}, {"The disk", studio.testDisk},
		{"A recording and a replay", studio.testRecording}, {"The internet", studio.testInternet},
	} {
		if studio.matchOrStream() {
			studio.tested("", check{State: "note", Text: "The test ended early: " + errMatchBegan.Error() + "."})
			return
		}
		studio.tested(step.name)
		studio.tested(step.name, step.try(ctx)...)
	}
	studio.tested("")
}

func (studio *Studio) tested(running string, results ...check) {
	studio.lock.Lock()
	defer studio.lock.Unlock()
	studio.test.Running = running
	studio.test.Results = append(slices.Clip(studio.test.Results), results...)
}

func (studio *Studio) matchOrStream() bool {
	streaming := studio.director.Status().Streaming
	studio.lock.Lock()
	defer studio.lock.Unlock()
	return streaming || studio.match != nil && studio.match.Running
}

// shot is a picture of a source as OBS has it now, whether or not it is on air.
func (studio *Studio) shot(ctx context.Context, source string) ([]byte, error) {
	var shot struct {
		Data string `json:"imageData"`
	}
	err := studio.director.Call(ctx, "GetSourceScreenshot", object{"sourceName": source, "imageFormat": "jpg",
		"imageWidth": 640, "imageHeight": 360, "imageCompressionQuality": 90}, &shot)
	if err != nil {
		return nil, err
	}
	_, encoded, _ := strings.Cut(shot.Data, ",")
	return base64.StdEncoding.DecodeString(encoded)
}

func (studio *Studio) testCameras(ctx context.Context) []check {
	studio.lock.Lock()
	cameras := onStream(studio.cameras)
	studio.lock.Unlock()
	results, seen := []check{}, 0
	loaded := time.Now().Add(longestLoading)
	for _, camera := range cameras {
		if text := lateText(camera, studio.Config().OverlayDelayMs); text != "" {
			results = append(results, check{State: "note", Text: text})
		}
		if !camera.Live {
			results = append(results, check{State: "note", Text: strings.TrimSpace(camera.Label + " is off. " + camera.Problem)})
			continue
		}
		first, err := studio.shot(ctx, cameraSource+camera.Name)
		for err == nil && isBlank(first) && time.Now().Before(loaded) {
			time.Sleep(500 * time.Millisecond)
			first, err = studio.shot(ctx, cameraSource+camera.Name)
		}
		time.Sleep(time.Second)
		second, again := studio.shot(ctx, cameraSource+camera.Name)
		if err = errors.Join(err, again); err != nil {
			results = append(results, check{State: "bad", Text: "OBS gives no picture of " + camera.Label + "."})
			continue
		}
		studio.lock.Lock()
		own := studio.pictures[camera.Name]
		studio.lock.Unlock()
		if problem := judgeShots(first, second, own); problem != "" {
			results = append(results, check{State: "bad", Text: camera.Label + " " + problem})
			continue
		}
		seen++
	}
	if seen > 0 {
		results = append(results, check{State: "good", Text: fmt.Sprintf("OBS shows %d of %d cameras, and they move.", seen, len(cameras))})
	} else if len(results) == 0 {
		results = append(results, check{State: "note", Text: "There is no camera for the stream."})
	}
	return results
}

// lateText warns when a camera's picture comes later than the overlay on it even before OBS has drawn it.
func lateText(camera camera, overlayMs int) string {
	if !camera.Live || camera.LateMs <= float64(overlayMs) {
		return ""
	}
	if overlayMs < maxDelayMs {
		return fmt.Sprintf("%s arrives %.0f ms late, so the clock and the score run ahead of its picture. "+
			"Raise Overlay later by.", camera.Label, camera.LateMs)
	}
	return fmt.Sprintf("%s arrives %.0f ms late, more than the overlay can wait. Look at its network.", camera.Label,
		camera.LateMs)
}

// judgeShots says what is wrong with a camera in OBS, from two pictures of it there and the camera's own.
func judgeShots(first, second, own []byte) string {
	if isBlank(first) && isBlank(second) {
		if own != nil && isBlank(own) {
			return "is dark. Is its lens covered, or the light off?"
		}
		return "is black in OBS, though the camera is live. Press Load the pages in OBS again."
	}
	// Every camera has some noise, so that two pictures are never the same.
	if bytes.Equal(first, second) {
		return "stands still in OBS. Press Load the pages in OBS again."
	}
	return ""
}

func isBlank(picture []byte) bool {
	decoded, _, err := image.Decode(bytes.NewReader(picture))
	if err != nil {
		return true
	}
	brightness := shrink(decoded)[:gridWidth*gridHeight]
	return slices.Max(brightness)-slices.Min(brightness) < blank
}

func (studio *Studio) testOverlay(context.Context) []check {
	for loaded := time.Now().Add(longestLoading); studio.overlays.Load() == 0 && time.Now().Before(loaded); {
		time.Sleep(500 * time.Millisecond)
	}
	if studio.overlays.Load() == 0 {
		return []check{{State: "bad", Text: "The overlay is not open in OBS, so there is no match or robot on the picture. Press Load " +
			"the pages in OBS again."}}
	}
	return []check{{State: "good", Text: "The overlay is open in OBS."}}
}

func (studio *Studio) testDisk(ctx context.Context) []check {
	if !isLocal(studio.Config().Obs.Address) {
		return nil
	}
	var folder struct {
		Path string `json:"recordDirectory"`
	}
	if studio.director.Call(ctx, "GetRecordDirectory", nil, &folder) != nil {
		return nil
	}
	free, err := freeSpace(folder.Path)
	if err != nil {
		return []check{{State: "bad", Text: "OBS records to " + folder.Path + ", and that folder cannot be used."}}
	}
	text := fmt.Sprintf("%d GB are free for recordings in %s.", free>>30, folder.Path)
	if free < littleSpace {
		return []check{{State: "note", Text: "Only " + text}}
	}
	return []check{{State: "good", Text: text}}
}

// testRecording makes a short recording with a replay in it, and removes what it made.
func (studio *Studio) testRecording(ctx context.Context) []check {
	before := studio.director.Status().LastFile
	if err := studio.Record(true); err != nil {
		return []check{{State: "bad", Text: "OBS does not record: " + err.Error() + "."}}
	}
	studio.lock.Lock()
	studio.replayFile = ""
	studio.lock.Unlock()
	ready := false
	time.Sleep(time.Second) // Its start is work of its own.
	effort := studio.beginEffort(ctx)
	time.Sleep((testRecordSec - 1) * time.Second)
	results := studio.judgeEffort(ctx, effort)
	for range 10 {
		studio.lock.Lock()
		ready = studio.replayReady
		studio.lock.Unlock()
		if ready || ctx.Err() != nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	switch err := studio.Replay(); {
	case !ready:
		results = append(results, check{State: "bad", Text: "OBS keeps no replay. Look in its Galaxia profile whether the replay buffer is on."})
	case err != nil:
		results = append(results, check{State: "bad", Text: "A replay does not work: " + err.Error() + "."})
	default:
		results = append(results, check{State: "good", Text: "A replay was played."})
	}
	if status := studio.director.Status(); status.RecordingMatch != "" {
		return results // A match began meanwhile and records now.
	}
	if err := studio.Record(false); err != nil {
		return append(results, check{State: "bad", Text: "OBS does not stop recording: " + err.Error() + "."})
	}
	file := ""
	for range 20 {
		if file = studio.director.Status().LastFile; file != before {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if file == before || file == "" {
		return append(results, check{State: "bad", Text: "OBS did not say where it put the recording."})
	}
	if !isLocal(studio.Config().Obs.Address) {
		return append(results, check{State: "good", Text: "OBS made a recording."})
	}
	made, err := os.Stat(file)
	if err != nil || made.Size() < 10_000 {
		return append(results, check{State: "bad", Text: "The recording " + file + " is missing or empty."})
	}
	// Only this test's own files: their names were not there before, and they are no match's.
	studio.lock.Lock()
	replay := studio.replayFile
	studio.lock.Unlock()
	if err := removeSoon(longestHeld, file, replay); err != nil {
		return append(results, check{State: "note", Text: "A recording was made, but it could not be removed: " + err.Error() + "."})
	}
	studio.lock.Lock()
	studio.removedFile = file
	studio.lock.Unlock()
	return append(results, check{State: "good", Text: "A recording was made, and removed again."})
}

// removeSoon removes files that OBS may still hold: on Windows for some seconds after it has said that they are done.
func removeSoon(longest time.Duration, files ...string) error {
	until := time.Now().Add(longest)
	for _, file := range files {
		for file != "" {
			err := os.Remove(file)
			if err == nil || errors.Is(err, os.ErrNotExist) {
				break
			}
			if time.Now().After(until) {
				return err
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	return nil
}

func (studio *Studio) testInternet(context.Context) []check {
	if err := studio.TestUpload(); err != nil {
		return []check{{State: "bad", Text: "The internet: " + err.Error() + "."}}
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	result := judgeUpload(studio.uploadRates, studio.config.Quality)
	if !result.Enough {
		return []check{{State: "bad", Text: result.Text}}
	}
	return []check{{State: "good", Text: result.Text}}
}
