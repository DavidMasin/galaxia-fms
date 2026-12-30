package camera

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// watchBench is a receiver with cameras whose pictures and videos a test makes, in its own time.
type watchBench struct {
	*testing.T
	receiver *Receiver
	recorder *Recorder
	clock    *testClock
	cameras  map[string]*watchedTestCamera
}

type watchedTestCamera struct {
	*testCamera
	feed    *feed
	picture func(count int) []byte // Nil: it sends none.
	video   bool
	count   int
}

func newWatchBench(t *testing.T, names ...string) *watchBench {
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	receiver.now, receiver.Recorder = clock.now, recorder
	bench := &watchBench{t, receiver, recorder, clock, map[string]*watchedTestCamera{}}
	for _, name := range names {
		one := &feed{Name: name, Label: "Camera " + name}
		receiver.feeds[name] = one
		bench.cameras[name] = &watchedTestCamera{testCamera: plugIn(t, recorder, clock, name), feed: one,
			picture: noisy(90, 60), video: true}
	}
	return bench
}

// noisy pictures have this much light in them, more and less in stripes, and never the same noise.
func noisy(light, contrast int) func(int) []byte {
	return func(count int) []byte {
		random := rand.New(rand.NewPCG(1, uint64(count)))
		noise := 5
		if contrast >= 60 {
			noise = 24 // Something to see makes a larger file, as with a real camera.
		}
		return greyPicture(func(x, _ int) int { return light + contrast*(x/40%2) + random.IntN(noise) - noise/2 })
	}
}

func still(picture func(int) []byte) func(int) []byte { return func(int) []byte { return picture(0) } }

func greyPicture(light func(x, y int) int) []byte {
	picture := image.NewGray(image.Rect(0, 0, 320, 180))
	for y := range 180 {
		for x := range 320 {
			picture.SetGray(x, y, color.Gray{Y: uint8(min(255, max(0, light(x, y))))})
		}
	}
	var data bytes.Buffer
	_ = jpeg.Encode(&data, picture, &jpeg.Options{Quality: 80})
	return data.Bytes()
}

// pass lets some seconds go by, with everything that happens in each of them.
func (bench *watchBench) pass(seconds int) Light {
	for range seconds {
		bench.clock.add(time.Second)
		for name, camera := range bench.cameras {
			camera.count++
			if camera.video {
				bench.recorder.mutex.Lock()
				camera.tape = bench.recorder.tapes[name]
				bench.recorder.mutex.Unlock()
				for i := range 15 { // Four seconds of it are a video; after that it only fills the disk.
					camera.recorder.take(camera.tape, camera.pieces[(camera.count*15-15+i)%len(camera.pieces)])
				}
			}
			bench.receiver.mutex.Lock()
			camera.feed.Video = camera.video
			if camera.picture != nil {
				camera.feed.picture, camera.feed.LastSeen, camera.feed.Live = camera.picture(camera.count), bench.clock.now(), true
			} else if bench.clock.now().Sub(camera.feed.LastSeen) > staleAfter {
				camera.feed.Live, camera.feed.picture = false, nil
			}
			bench.receiver.mutex.Unlock()
		}
		bench.recorder.disk.flush()
		bench.receiver.Watch.look()
	}
	return bench.receiver.Watch.Light()
}

func codes(light Light) []string {
	found := []string{}
	for _, problem := range light.Problems {
		found = append(found, problem.Code)
	}
	return found
}

// passUntil gives how many seconds it took until the light was as wanted.
func (bench *watchBench) passUntil(wanted func(Light) bool) int {
	for seconds := 1; seconds <= 90; seconds++ {
		if light := bench.pass(1); wanted(light) {
			return seconds
		}
	}
	require.Fail(bench, "it never came", "%+v", bench.receiver.Watch.Light())
	return 0
}

func TestLightOfAGoodEvening(t *testing.T) {
	bench := newWatchBench(t, "left", "right")
	light := bench.pass(3)
	assert.Equal(t, LightOff, light.State, "there is no FMS here")
	assert.Equal(t, "Records only by hand", light.Text)

	_, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	light = bench.pass(2)
	assert.Equal(t, LightRecording, light.State)
	assert.Equal(t, "rec", light.Level)
	assert.True(t, light.Recording)
	assert.Equal(t, "Recording, 2 cameras", light.Text)
	assert.Empty(t, light.Problems)

	// Standing still before a plain wall for a long time, with the camera's noise, is no fault.
	bench.cameras["left"].picture = noisy(150, 15)
	light = bench.pass(60)
	assert.Equal(t, LightRecording, light.State, "%+v", light)

	require.NoError(t, bench.recorder.StopByHand())
	bench.recorder.finishing.Wait()
	light = bench.pass(1)
	assert.Regexp(t, `^Saved: 1 min 5 s, 2 cameras`, light.Text)
	require.NotNil(t, light.Saved)
	assert.False(t, light.Recording)
}

func TestSavedLineGoesAway(t *testing.T) {
	bench := newWatchBench(t, "left")
	bench.pass(1)
	recording, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	light := bench.pass(3)
	assert.Equal(t, "Recording, 1 camera", light.Text)
	require.NoError(t, bench.recorder.StopByHand())
	bench.recorder.finishing.Wait()
	light = bench.pass(1)
	assert.Equal(t, "Saved: 6 s, 1 camera", light.Text)
	assert.Equal(t, recording.Id, light.Saved.Id)
	assert.True(t, light.Saved.Whole)
	assert.Equal(t, LightOff, light.State)
	light = bench.pass(int(savedShown / time.Second))
	assert.Equal(t, "Records only by hand", light.Text)
	assert.Nil(t, light.Saved)
}

// The light is red for what is on the disk, and for nothing else.
func TestLightIsNotRedWhileNothingIsWritten(t *testing.T) {
	bench := newWatchBench(t, "left", "right")
	bench.pass(2)
	_, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	require.True(t, bench.pass(5).Recording)

	// The files stay as they are, whatever the recorder believes.
	real := bench.receiver.Watch.size
	bench.receiver.Watch.size = func(string) (int64, error) { return 1000, nil }
	seconds := bench.passUntil(func(light Light) bool { return !light.Recording })
	assert.LessOrEqual(t, seconds, 5)
	light := bench.receiver.Watch.Light()
	assert.Equal(t, LightWrong, light.State)
	assert.Equal(t, "warn", light.Level)
	assert.Equal(t, "Not recording. Nothing is written", light.Text)
	bench.receiver.Watch.size = func(string) (int64, error) { return 0, errors.New("gone") }
	assert.False(t, bench.pass(2).Recording)
	bench.receiver.Watch.size = real
	assert.Equal(t, LightRecording, bench.pass(1).State)

	// One of them only.
	bench.receiver.Watch.size = func(path string) (int64, error) {
		if filepath.Base(path) == "left.part" {
			return 1000, nil
		}
		return real(path)
	}
	assert.LessOrEqual(t, bench.passUntil(func(light Light) bool { return light.Level == lightAmber }), 5)
	light = bench.receiver.Watch.Light()
	assert.Equal(t, "Recording, 1 of 2 cameras. Camera left is not recorded", light.Text)
	assert.True(t, light.Recording)
}

func TestLightWhenTheDiskFills(t *testing.T) {
	bench := newWatchBench(t, "left")
	bench.pass(2)
	_, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	bench.pass(3)
	free := uint64(8 << 30)
	bench.recorder.freeSpace = func(string) (uint64, error) { return free, nil }
	bench.recorder.checkDisk()
	light := bench.pass(1)
	assert.Equal(t, "Recording, 1 camera. The disk is nearly full", light.Text)
	assert.Contains(t, light.Title, "8.0 GB free")
	free = 1 << 30
	bench.recorder.checkDisk()
	bench.recorder.mutex.Lock()
	bench.recorder.tick(bench.clock.now())
	bench.recorder.mutex.Unlock()
	bench.recorder.finishing.Wait()
	light = bench.pass(1)
	assert.False(t, light.Recording)
	assert.Equal(t, "Not recording. The disk is full", light.Text)
}

func TestLightWhenTheDiskDoesNotAnswer(t *testing.T) {
	bench := newWatchBench(t, "left")
	bench.pass(2)
	_, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	bench.pass(3)
	hold := make(chan struct{})
	bench.recorder.disk.add(func() { <-hold })
	assert.Eventually(t, func() bool {
		bench.clock.add(time.Second)
		bench.receiver.Watch.look()
		light := bench.receiver.Watch.Light()
		return !light.Recording && light.Text == "Not recording. The disk does not answer"
	}, 10*time.Second, 200*time.Millisecond)
	close(hold)

	// And when the watch itself hangs on the disk, its last word does not stand.
	assert.Equal(t, LightRecording, bench.pass(2).State)
	bench.clock.add(watchStuck + time.Second)
	light := bench.receiver.Watch.Light()
	assert.Equal(t, LightWrong, light.State)
	assert.False(t, light.Recording)
}

func TestLightOfACameraThatSeesNothing(t *testing.T) {
	for _, test := range []struct {
		name     string
		picture  func(int) []byte
		code     string
		text     string
		within   int
		alsoGood bool
	}{
		{name: "frozen", picture: still(noisy(90, 60)), code: "frozen", text: "Camera left is frozen", within: 6},
		{name: "black", picture: noisy(6, 0), code: "black", text: "Camera left is black", within: 5},
		{name: "black and always the same", picture: still(noisy(6, 0)), code: "black", text: "Camera left is black", within: 6},
		{name: "one colour", picture: noisy(128, 0), code: "black", text: "Camera left shows nothing", within: 13},
		{name: "dark", picture: noisy(16, 18), code: "dark", text: "Camera left is far too dark", within: 25},
		{name: "gone", picture: nil, code: "gone", text: "Camera left sends no pictures", within: 8},
		// None of these is a fault.
		{name: "an evening under weak lamps", picture: noisy(40, 25)},
		{name: "a grey wall", picture: noisy(128, 14)},
		{name: "a dark hall with a lit corner", picture: func(count int) []byte {
			return greyPicture(func(x, y int) int { return 10 + 90*(x/250) + (x*7+y*3+count)%4 })
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bench := newWatchBench(t, "left", "right")
			require.Empty(t, bench.pass(15).Problems)
			bench.cameras["left"].picture = test.picture
			if test.picture == nil {
				bench.cameras["left"].video = false
			}
			if test.code == "" {
				for range 60 {
					require.Empty(t, bench.pass(1).Problems)
				}
				return
			}
			seconds := bench.passUntil(func(light Light) bool { return len(light.Problems) > 0 && light.Problems[0].Code == test.code })
			assert.LessOrEqual(t, seconds, test.within)
			light := bench.receiver.Watch.Light()
			assert.Equal(t, LightWrong, light.State)
			assert.Equal(t, test.text, light.Text)
			assert.Equal(t, "left", light.Problems[0].Camera)
			assert.NotEmpty(t, light.Problems[0].Do)

			// It gets well again by itself.
			bench.cameras["left"].picture, bench.cameras["left"].video = noisy(90, 60), true
			assert.LessOrEqual(t, bench.passUntil(func(light Light) bool { return len(light.Problems) == 0 }), 14)
		})
	}
}

func TestLightWithoutCameras(t *testing.T) {
	bench := newWatchBench(t)
	assert.Equal(t, LightNone, bench.pass(3).State)

	// They are all gone: that is one thing, not one for each.
	bench = newWatchBench(t, "left", "right")
	bench.pass(2)
	for _, camera := range bench.cameras {
		camera.picture, camera.video = nil, false
	}
	light := bench.pass(10)
	assert.Equal(t, []string{"no_cameras"}, codes(light))
	assert.Equal(t, "No camera sends pictures", light.Text)

	// Some time after the start one that is known and never came is missed, and not before.
	bench = newWatchBench(t, "left", "right")
	bench.cameras["right"].picture, bench.cameras["right"].video = nil, false
	assert.Empty(t, bench.pass(30).Problems)
	assert.Equal(t, []string{"gone"}, codes(bench.pass(40)))

	// One that is turned off is not missed, and neither is a phone that was put away.
	bench.receiver.feeds["right"].reported.State = StateOff
	assert.Empty(t, bench.pass(1).Problems)
	bench.receiver.feeds["right"].reported.State = ""
	bench.receiver.feeds["right"].Kind = KindPhone
	assert.Empty(t, bench.pass(1).Problems)
}

func TestLightSaysWhatIsMissingInAFilm(t *testing.T) {
	bench := newWatchBench(t, "left", "right")
	bench.pass(4)
	_, err := bench.recorder.StartByHand("Run")
	require.NoError(t, err)
	bench.pass(1)
	bench.cameras["right"].picture = still(noisy(6, 0))
	bench.pass(3)
	require.NoError(t, bench.recorder.StopByHand())
	bench.recorder.finishing.Wait()
	light := bench.pass(1)
	assert.Equal(t, "Saved: 7 s, 2 cameras. Camera right showed nothing", light.Text)
	assert.False(t, light.Saved.Whole)
	assert.Equal(t, lightAmber, light.Level)
}

func TestSavedFilm(t *testing.T) {
	film := func(name string, at, seconds float64) *RecordedCamera {
		return &RecordedCamera{Name: name, File: "/x", StartsAt: at, Seconds: seconds}
	}
	three := map[string]string{"a": "A", "b": "B", "c": "C"}
	for _, test := range []struct {
		cameras []*RecordedCamera
		text    string
		whole   bool
	}{
		{[]*RecordedCamera{film("a", -3, 17), film("b", -2.5, 17), film("c", 0.5, 13)}, "Saved: 14 s, 3 cameras", true},
		{[]*RecordedCamera{film("a", -3, 17), film("b", -3, 17)}, "Saved: 14 s, 2 of 3 cameras. C has no film", false},
		{[]*RecordedCamera{film("a", -3, 17), film("b", -3, 5), film("b", 8, 6), film("c", -3, 17)},
			"Saved: 14 s, 3 cameras. B misses 6 s", false},
		{[]*RecordedCamera{film("a", -3, 17), film("b", -3, 17), {Name: "c", Problem: "Nothing was recorded"}},
			"Saved: 14 s, 2 of 3 cameras. C has no film", false},
		{nil, "Nothing was saved: no camera has a film", false},
	} {
		saved := savedFilm(&Recording{Seconds: 14, Cameras: test.cameras}, &watchedFilm{labels: three}, time.Now())
		assert.Equal(t, test.text, saved.Text)
		assert.Equal(t, test.whole, saved.Whole)
	}
}

func TestLightWhenAnEnableIsNotRecorded(t *testing.T) {
	bench := newWatchBench(t, "left")
	yes := true
	_, err := bench.recorder.choose(choicesChange{Enables: &yes})
	require.NoError(t, err)
	bench.receiver.Fms = &FmsFollower{match: &fmsMatch{}, records: true, recorder: bench.recorder}
	light := bench.pass(3)
	assert.Equal(t, LightReady, light.State)
	assert.Equal(t, "Ready, 1 camera", light.Text)
	for range 6 {
		bench.receiver.Watch.robotSays(true)
		light = bench.pass(1)
	}
	assert.Equal(t, []string{"no_film"}, codes(light))
	assert.Equal(t, "Not recording. The robot is enabled", light.Text)
	bench.receiver.Watch.robotSays(false)
	assert.Empty(t, bench.pass(1).Problems)

	bench.receiver.Fms.match, bench.receiver.Fms.problem = nil, "Nothing answers at 10.0.100.5"
	assert.Empty(t, bench.pass(5).Problems, "it may only be starting")
	light = bench.pass(10)
	assert.Equal(t, []string{"fms"}, codes(light))
	// What became of a film by hand is shown all the same, for its moment.
	bench.receiver.Watch.saved = &SavedFilm{Text: "Saved: 3 s, 1 camera", Whole: true, At: bench.clock.now()}
	light = bench.pass(1)
	assert.Equal(t, "Saved: 3 s, 1 camera", light.Text)
	assert.Empty(t, light.Level)
	assert.Contains(t, bench.pass(5).Text, "the FMS does not answer")
	no := false
	_, err = bench.recorder.choose(choicesChange{Enables: &no})
	require.NoError(t, err)
	bench.receiver.Fms.match = &fmsMatch{}
	assert.Equal(t, "Ready for matches, enables are not recorded", bench.pass(1).Text)
}

// An FMS that answers, but does not let this program in, is not one that is closed: other things help.
func TestLightWhenTheFmsWantsAToken(t *testing.T) {
	for _, test := range []struct {
		status          int
		token, hasMatch bool
		text, do        string
	}{
		{401, false, false, "Nothing starts by itself, the FMS wants a token", "Team role"},
		{403, true, true, "Enables are not recorded, the FMS token is wrong or has the wrong role", "Team role"},
		{404, true, true, "Enables are not recorded, the FMS is too old", "Update"},
		{500, false, false, "Nothing starts by itself, the FMS answers with an error", "again"},
		{0, false, false, "Nothing starts by itself, the FMS does not answer", "Open Galaxia FMS"},
	} {
		bench := newWatchBench(t, "left")
		yes := true
		_, err := bench.recorder.choose(choicesChange{Enables: &yes})
		require.NoError(t, err)
		answer := error(fmsRefusal{test.status, "Refused"})
		if test.status == 0 {
			answer = &url.Error{Op: "Get", URL: "http://fms", Err: io.EOF}
		}
		fms := &FmsFollower{records: true, recorder: bench.recorder, now: bench.clock.now}
		bench.receiver.Fms = fms
		if test.token {
			fms.token = "a token"
		}
		if test.hasMatch {
			fms.match = &fmsMatch{}
			bench.recorder.enablesProblem = enableProblem(answer)
			bench.receiver.Watch.robotRefused = refusedWith(answer)
		} else {
			require.True(t, fms.lost(answer))
		}
		light := bench.pass(15)
		assert.Equal(t, []string{"fms"}, codes(light))
		assert.Equal(t, test.text, light.Text)
		assert.Contains(t, light.Problems[0].Do, test.do)
		assert.Contains(t, light.Problems[0].Do, "press Record")
		assert.Equal(t, test.status == 0, strings.Contains(light.Title, "does not answer"))
	}
}

// DogLog that cannot be reached is told, and does not make a good recording look bad.
func TestLightWithoutDoglog(t *testing.T) {
	bench := newWatchBench(t, "left")
	health := DoglogHealth{Connected: true, Waiting: 3, Problem: "The internet does not answer."}
	bench.receiver.Watch.Doglog = func() DoglogHealth { return health }
	assert.Empty(t, bench.pass(60).Problems)
	bench.receiver.Watch.doglogBad = bench.clock.now().Add(-doglogGoneFor)
	light := bench.pass(1)
	assert.Equal(t, []string{"doglog"}, codes(light))
	assert.Equal(t, LightOff, light.State)
	assert.Contains(t, light.Title, "3 recordings wait")
	health.Problem = ""
	assert.Empty(t, bench.pass(1).Problems)
}

func TestServeLight(t *testing.T) {
	bench := newWatchBench(t, "left")
	bench.pass(2)
	ask := func(from, host string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/rec-light.json", nil)
		request.RemoteAddr, request.Host = from, host
		answer := httptest.NewRecorder()
		bench.receiver.ServeHTTP(answer, request)
		return answer
	}
	answer := ask("127.0.0.1:5000", "localhost:8791")
	require.Equal(t, http.StatusOK, answer.Code)
	var light map[string]any
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &light))
	assert.Equal(t, "off", light["state"])
	assert.Equal(t, []any{}, light["problems"])
	assert.Equal(t, http.StatusForbidden, ask("10.0.100.7:5000", "10.0.100.20:8791").Code)
}

// A file that another handle writes to has its new size at once, on Windows too.
func TestFileSizeOfAnOpenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.part")
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()
	for i := range 5 {
		_, err = file.Write(make([]byte, 5000))
		require.NoError(t, err)
		size, err := fileSize(path)
		require.NoError(t, err)
		assert.EqualValues(t, 5000*(i+1), size)
	}
}

func BenchmarkWatchSixCameras(b *testing.B) {
	t := &testing.T{}
	receiver, _ := NewReceiver(b.TempDir())
	recorder, clock := newTestRecorder(t, b.TempDir(), 0)
	receiver.now, receiver.Recorder = clock.now, recorder
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		receiver.feeds[name] = &feed{Name: name, Live: true, Video: true}
		receiver.Watch.eyeOf(name).looked = clock.now()
	}
	pictures := [][]byte{noisy(90, 60)(1), noisy(90, 60)(2)}
	for i := 0; b.Loop(); i++ {
		clock.add(time.Millisecond)
		for _, one := range receiver.feeds {
			one.picture, one.LastSeen = pictures[i%2], clock.now()
			receiver.Watch.eyes[one.Name].looked = clock.now() // As moved.go does it.
		}
		receiver.Watch.look()
	}
}

// What one look into a picture costs that moved.go does not do anyway.
func BenchmarkLookIntoAPicture(b *testing.B) {
	random := rand.New(rand.NewPCG(1, 1))
	picture := image.NewYCbCr(image.Rect(0, 0, 1280, 720), image.YCbCrSubsampleRatio420)
	for i := range picture.Y {
		picture.Y[i] = uint8(100 + i/1280/8%2*60 + random.IntN(9))
	}
	var data bytes.Buffer
	_ = jpeg.Encode(&data, picture, &jpeg.Options{Quality: 80})
	for b.Loop() {
		decoded, _ := jpeg.Decode(bytes.NewReader(data.Bytes()))
		newScene(decoded).nothing()
	}
}
