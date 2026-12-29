package camera

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// recordSome leaves a finished recording of one camera, with a whole picture every second.
func recordSome(t *testing.T, recorder *Recorder, clock *testClock, name string, pieces int) Recording {
	camera := plugIn(t, recorder, clock, "pi")
	_, err := recorder.StartByHand(name)
	require.NoError(t, err)
	camera.send(pieces)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	recorder.mutex.Lock()
	delete(recorder.tapes, "pi")
	recorder.mutex.Unlock()
	recorder.checkDisk()
	return recorder.List().Recordings[0]
}

func askPreview(recorder *Recorder, target string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	recorder.ServeHTTP(answer, httptest.NewRequest("GET", target, nil))
	return answer
}

func makePreviews(t *testing.T, recorder *Recorder, ffmpeg string) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		recorder.MakePreviews(ctx, ffmpeg, nil)
		close(done)
	}()
	stop = func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func realFFmpeg(t *testing.T) string {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("there is no ffmpeg here")
	}
	return ffmpeg
}

func TestAFinishedFilmGetsSmallPictures(t *testing.T) {
	ffmpeg, folder := realFFmpeg(t), t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	recording := recordSome(t, recorder, clock, "Drive", 50)
	id := url.PathEscape(recording.Id)
	// Until something makes them, everything else is there.
	require.Equal(t, 404, askPreview(recorder, "/recordings/"+id+"/thumb.jpg").Code)
	stop := makePreviews(t, recorder, ffmpeg)
	require.Eventually(t, func() bool { return askPreview(recorder, "/recordings/"+id+"/thumb.jpg").Code == 200 },
		20*time.Second, 50*time.Millisecond)

	thumb, _, err := image.Decode(askPreview(recorder, "/recordings/"+id+"/thumb.jpg").Body)
	require.NoError(t, err)
	assert.Equal(t, previewWide, thumb.Bounds().Dx())
	var strip struct {
		State string
		Films []previewFilm
	}
	answer := askPreview(recorder, "/recordings/"+id+"/strip?camera=pi")
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &strip))
	require.Equal(t, "ready", strip.State)
	require.Len(t, strip.Films, 1)
	film := strip.Films[0]
	assert.Equal(t, film.Times, film.Whole, "a short film has a small picture of each whole one")
	assert.Greater(t, len(film.Times), 2)
	seconds := 0.0
	for _, run := range film.Pictures {
		seconds += run[0] * run[1]
	}
	assert.InDelta(t, film.Seconds, seconds, 1e-6)
	sheet, _, err := image.Decode(askPreview(recorder, film.Picture).Body)
	require.NoError(t, err)
	assert.Equal(t, film.Width*film.Columns, sheet.Bounds().Dx())
	assert.Equal(t, film.Height, sheet.Bounds().Dy())
	assert.Empty(t, readStrip(t, recorder, id, "?camera=other").Films)
	assert.Equal(t, 404, askPreview(recorder, "/recordings/"+id+"/strip.jpg?film=..%2Frecording").Code)
	assert.Equal(t, 404, askPreview(recorder, "/recordings/no%20such/strip").Code)

	// When one is missing, all are made again.
	require.NoError(t, os.Remove(filepath.Join(folder, recording.Id, "preview-pi.jpg")))
	assert.Equal(t, 404, askPreview(recorder, film.Picture).Code)
	require.Eventually(t, func() bool { return askPreview(recorder, film.Picture).Code == 200 }, 20*time.Second, 50*time.Millisecond)

	// When a film is to be blurred, its pictures are gone until it is.
	stop()
	before, beforeFilm, blur := filmsToPreview, blurredFilm, previewWaits
	defer func() { filmsToPreview, blurredFilm = before, beforeFilm }()
	filmsToPreview = func(recorder *Recorder, id string) (*Recording, map[string]string) {
		recording, _ := before(recorder, id)
		return recording, map[string]string{"pi": blur}
	}
	blurredFilm = func(recorder *Recorder, id string, film *RecordedCamera, _ string) (string, error) {
		return beforeFilm(recorder, id, film, "")
	}
	assert.Equal(t, 404, askPreview(recorder, "/recordings/"+id+"/thumb.jpg").Code)
	assert.ErrorIs(t, recorder.makePreview(t.Context(), ffmpeg, &recording), errPreviewBlur)
	blur = "blur 2"
	assert.Equal(t, 404, askPreview(recorder, film.Picture).Code)
	require.NoError(t, recorder.makePreview(t.Context(), ffmpeg, &recording))
	assert.Equal(t, 200, askPreview(recorder, film.Picture).Code)

	recorder.checkDisk()
	assert.Greater(t, recorder.List().UsedBytes, recording.Cameras[0].Bytes+int64(1000), "they count")
	require.NoError(t, recorder.Delete(recording.Id))
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))
	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	for _, entry := range left {
		assert.NotContains(t, entry.Name(), "preview")
	}
}

func readStrip(t *testing.T, recorder *Recorder, id, query string) (strip struct {
	State, Why string
	Films      []previewFilm
}) {
	require.NoError(t, json.Unmarshal(askPreview(recorder, "/recordings/"+id+"/strip"+query).Body.Bytes(), &strip))
	return strip
}

func TestABrokenFilmIsTriedOnce(t *testing.T) {
	ffmpeg, folder := realFFmpeg(t), t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	recording := recordSome(t, recorder, clock, "Drive", 40)
	id := url.PathEscape(recording.Id)
	film := filepath.Join(folder, recording.Id, "pi.mp4")
	for name, spoil := range map[string]func() error{
		"empty": func() error { return os.WriteFile(film, nil, 0o644) },
		"cut":   func() error { return os.Truncate(film, 3000) },
		"gone":  func() error { return os.Remove(film) },
	} {
		require.NoError(t, os.WriteFile(film, []byte("not a film, but long enough to look at"), 0o644))
		require.NoError(t, spoil(), name)
		stop := makePreviews(t, recorder, ffmpeg)
		require.Eventually(t, func() bool { return strings.HasPrefix(readStrip(t, recorder, id, "").Why, "pi: ") },
			10*time.Second, 20*time.Millisecond, name)
		strip := readStrip(t, recorder, id, "")
		assert.Equal(t, "none", strip.State, name)
		require.Len(t, strip.Films, 1, name)
		assert.Empty(t, strip.Films[0].Whole, name)
		next, _ := recorder.nextPreview()
		assert.Nil(t, next, name)
		stop()
		recorder.previews = previewWork{} // As after the program started again.
	}
}

func TestSmallPicturesWaitForWhatMattersMore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it needs a shell")
	}
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	first := recordSome(t, recorder, clock, "First", 40)
	clock.add(time.Minute)
	second := recordSome(t, recorder, clock, "Second", 40)
	slow := filepath.Join(t.TempDir(), "ffmpeg")
	require.NoError(t, os.WriteFile(slow, []byte("#!/bin/sh\necho x >> \"$0.began\"\nexec sleep 30\n"), 0o755))

	next, asked := recorder.nextPreview()
	assert.Equal(t, second.Id, next.Id, "the newest first")
	assert.False(t, asked)
	recorder.previews.running, recorder.previews.done, recorder.previews.failed = true, map[string]bool{}, map[string]string{}
	assert.Equal(t, 404, askPreview(recorder, "/recordings/"+url.PathEscape(first.Id)+"/thumb.jpg").Code)
	next, asked = recorder.nextPreview()
	assert.Equal(t, first.Id, next.Id, "what somebody looks at comes before that")
	assert.True(t, asked)

	stop := makePreviews(t, recorder, slow)
	require.Eventually(t, func() bool { _, err := os.Stat(slow + ".began"); return err == nil }, 10*time.Second, 10*time.Millisecond)
	// A robot is enabled in the middle.
	plugIn(t, recorder, clock, "pi")
	_, err := recorder.StartByHand("Third")
	require.NoError(t, err)
	began := time.Now()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(folder, "preview.part")); return err != nil },
		5*time.Second, 5*time.Millisecond)
	assert.Less(t, time.Since(began), 2*time.Second)
	time.Sleep(2 * previewEvery)
	data, err := os.ReadFile(slow + ".began")
	require.NoError(t, err)
	assert.Equal(t, "x\n", string(data), "nothing begins while something is recorded")
	stop()
	next, _ = recorder.nextPreview()
	assert.NotNil(t, next, "it is made later")
	require.NoError(t, recorder.StopByHand())
}

func TestAStreamIsLeftAlone(t *testing.T) {
	for state, wants := range map[string]bool{
		`{"obs":{"connected":true,"streaming":false}}`: false,
		`{"obs":{"connected":true,"streaming":true}}`:  true,
		`{"obs":{"connected":false,"open":true}}`:      true,
		`{"obs":{"connected":true,"recording":true}}`:  true,
		`not JSON`: false,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, state) }))
		assert.Equal(t, wants, streamsNow(t.Context(), server.URL), state)
		server.Close()
		assert.False(t, streamsNow(t.Context(), server.URL), "no stream program")
	}
}

func TestSmallPicturesOverALongFilm(t *testing.T) {
	var samples []sample
	for i := range 3 * 3600 * 30 {
		samples = append(samples, sample{duration: 512, sync: i%30 == 0})
	}
	chosen, times := previewSamples(samples, 15360)
	require.Len(t, chosen, mostPreviews)
	assert.Equal(t, 0.0, times[0])
	assert.Equal(t, 3*3600-1.0, times[len(times)-1])
	for i := 1; i < len(times); i++ {
		assert.InDelta(t, 109, times[i]-times[i-1], 1.1)
	}
	chosen, times = previewSamples(samples[1:20], 15360)
	assert.Empty(t, chosen, "no whole picture")
	assert.Empty(t, times)
}

// ppm is a grey picture with a white square in it, as ffmpeg writes it.
func ppm(background byte, square int) []byte {
	const wide, high = 320, 180
	data := fmt.Appendf(nil, "P6\n%d %d\n255\n", wide, high)
	for y := range high {
		for x := range wide {
			value := background
			if square >= 0 && x >= square && x < square+32 && y >= 80 && y < 112 {
				value = 250
			}
			data = append(data, value, value, value)
		}
	}
	return data
}

func TestThePictureForTheListShowsWhatMoves(t *testing.T) {
	for name, test := range map[string]struct {
		pictures [][]byte
		at       float64
	}{
		"something drives by": {[][]byte{ppm(90, -1), ppm(90, -1), ppm(90, -1), ppm(90, 40), ppm(90, 160), ppm(90, -1), ppm(90, -1)}, 3},
		"the light goes on":   {[][]byte{ppm(20, -1), ppm(20, -1), ppm(120, 40), ppm(120, 40), ppm(120, 40), ppm(120, 40)}, 3},
		"the exposure moves":  {[][]byte{ppm(20, -1), ppm(50, -1), ppm(20, -1), ppm(80, -1)}, 2},
		"nothing":             {[][]byte{ppm(90, 0), ppm(90, 0), ppm(90, 0)}, 1},
		"one picture":         {[][]byte{ppm(90, 0)}, 0},
		"ends early":          {[][]byte{ppm(90, 0), ppm(90, 0)}, 1},
	} {
		times := make([]float64, len(test.pictures))
		for i := range times {
			times[i] = float64(i)
		}
		if name == "ends early" {
			times = append(times, 2, 3, 4)
		}
		film, err := layOut(bufio.NewReader(bytes.NewReader(bytes.Join(test.pictures, nil))), times)
		require.NoError(t, err, name)
		assert.Equal(t, test.at, film.at, name)
		assert.Len(t, film.about.Times, len(test.pictures), name)
		assert.NotNil(t, film.picture, name)
	}
	for _, wrong := range []string{"", "P6\n99999 99999\n255\n", "P6\n320 180\n255\nshort", "something else"} {
		_, err := layOut(bufio.NewReader(bytes.NewReader([]byte(wrong))), []float64{0})
		assert.Error(t, err, wrong)
	}
}

func TestAPlayerGetsAFilmInParts(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	recording := recordSome(t, recorder, clock, "Drive", 40)
	path := filepath.Join(folder, recording.Id, "pi.mp4")
	require.NoError(t, os.Truncate(path, 3<<20))
	get := func(wanted, what string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", recording.Cameras[0].File, nil)
		if wanted != "" {
			request.Header.Set("Range", wanted)
		}
		request.Header.Set("Sec-Fetch-Dest", what)
		answer := httptest.NewRecorder()
		recorder.ServeHTTP(answer, request)
		return answer
	}
	answer := get("bytes=0-", "video")
	assert.Equal(t, 206, answer.Code)
	assert.Equal(t, "bytes 0-1048575/3145728", answer.Header().Get("Content-Range"))
	assert.Equal(t, "bytes 3000000-3145727/3145728", get("bytes=3000000-", "video").Header().Get("Content-Range"))
	assert.Equal(t, "bytes 5-9/3145728", get("bytes=5-9", "video").Header().Get("Content-Range"))
	assert.Equal(t, "bytes 3145718-3145727/3145728", get("bytes=-10", "video").Header().Get("Content-Range"))
	assert.Equal(t, 3<<20, get("", "document").Body.Len(), "somebody who saves it gets all of it")
	assert.Equal(t, "bytes 5-3145727/3145728", get("bytes=5-", "document").Header().Get("Content-Range"))
}

// A phone's pictures do not come evenly.
func TestTheTableOfAnUnevenFilm(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	recording := recordSome(t, recorder, clock, "Drive", 40)
	path := filepath.Join(folder, recording.Id, "pi.mp4")
	source, err := os.Open(path)
	require.NoError(t, err)
	moov, samples, err := readFinished(source)
	require.NoError(t, err)
	scale := binary.BigEndian.Uint32(boxAt(moov, "trak", "mdia", "mdhd")[12:])
	samples[1].duration = scale
	uneven := filepath.Join(folder, "uneven.mp4")
	saved, err := writeVideo(source, moov, samples, uneven)
	require.NoError(t, err)
	require.NoError(t, source.Close())
	table := readFilmTable(uneven)
	require.Len(t, table.Pictures, 3)
	assert.Equal(t, [2]float64{1, 1}, table.Pictures[1])
	last := table.Pictures[2]
	assert.InDelta(t, saved.seconds, table.Pictures[0][1]+1+last[0]*last[1], 1e-6)
}
