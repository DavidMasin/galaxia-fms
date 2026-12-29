package camera

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/blur"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func needFFmpeg(t *testing.T) string {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("needs ffmpeg")
	}
	return path
}

func TestABlurredFilmHasTheSamePictureTimes(t *testing.T) {
	ffmpeg, folder := needFFmpeg(t), t.TempDir()
	from, to := filepath.Join(folder, "a.mp4"), filepath.Join(folder, "a.blurred.mp4")
	_, err := finishVideo(filepath.Join("testdata", "live.mp4"), from)
	require.NoError(t, err)
	// A camera that lost pictures: they do not come at even times.
	source, err := os.Open(from)
	require.NoError(t, err)
	moov, samples, err := readFinished(source)
	require.NoError(t, err)
	for i := range samples {
		if i%7 == 3 {
			samples[i].duration *= 5
		}
	}
	uneven := filepath.Join(folder, "b.mp4")
	_, err = writeVideo(source, moov, samples, uneven)
	require.NoError(t, err)
	require.NoError(t, source.Close())

	settings := blur.Settings{Faces: true, Areas: []blur.Area{{X: 0, Y: 0, Width: 0.5, Height: 1}}}
	found, err := BlurWork{FFmpeg: ffmpeg, From: uneven, To: to, Settings: settings}.Do(context.Background())
	require.NoError(t, err)
	assert.Zero(t, found)
	made, err := os.Open(to)
	require.NoError(t, err)
	defer made.Close()
	_, pictures, err := readFinished(made)
	require.NoError(t, err)
	require.Len(t, pictures, len(samples))
	for i := range samples {
		require.Equal(t, samples[i].duration, pictures[i].duration, "picture %d", i)
	}
	checkVideo(t, to)
	left, _ := filepath.Glob(to + ".*")
	assert.Empty(t, left)

	_, err = BlurWork{FFmpeg: ffmpeg, From: filepath.Join("testdata", "live.mp4"), To: to}.Do(context.Background())
	assert.ErrorIs(t, err, errNotVideo)
}

func TestShownFor(t *testing.T) {
	// As a film with pictures that are drawn in another order than they are shown.
	samples := []sample{{duration: 10}, {duration: 10, shift: 20}, {duration: 10, shift: -10}, {duration: 10, shift: 0}}
	assert.Equal(t, []uint32{10, 20, 0, 10}, shownFor(samples))
}

// blurredBy starts the recorder's blurring with a stand-in that copies.
func blurredBy(t *testing.T, recorder *Recorder, mayBlur func() (bool, string), do func(context.Context, BlurWork) (int, error)) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		recorder.Blur(ctx, "ffmpeg", do, mayBlur)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func pretendBlur(_ context.Context, work BlurWork) (int, error) {
	return 2, os.WriteFile(work.To, []byte("blurred by "+work.Settings.Version), 0o644)
}

func always() (bool, string) { return true, "" }

func recordOne(t *testing.T, recorder *Recorder, clock *testClock) Recording {
	camera := plugIn(t, recorder, clock, "left")
	camera.send(5)
	recording, err := recorder.StartByHand("Test")
	require.NoError(t, err)
	camera.send(30)
	clock.add(2 * time.Second)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	return recording
}

func filmOf(recorder *Recorder, id string) *RecordedCamera {
	for _, recording := range recorder.List().Recordings {
		if recording.Id == id {
			return recording.Cameras[0]
		}
	}
	return nil
}

func askRecorder(recorder *Recorder, method, path, body string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("Content-Type", "application/json")
	recorder.ServeHTTP(answer, r)
	return answer
}

func TestNothingLeavesBeforeItIsBlurred(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	old := recordOne(t, recorder, clock)
	path, version, err := recorder.ShareFile(old.Id, filmOf(recorder, old.Id))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(folder, old.Id, "left.mp4"), path)
	assert.Empty(t, version)

	_, err = recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	assert.Equal(t, blurOlder, filmOf(recorder, old.Id).Blur.State, "a sender has to see it")
	clock.add(time.Minute)
	recording := recordOne(t, recorder, clock)
	film := filmOf(recorder, recording.Id)
	assert.Equal(t, blurWaits, film.Blur.State)
	_, _, err = recorder.ShareFile(recording.Id, film)
	assert.ErrorIs(t, err, ErrBlurWaits)

	var may atomic.Bool
	blurredBy(t, recorder, func() (bool, string) { return may.Load(), "It waits." }, pretendBlur)
	require.Eventually(t, func() bool { return filmOf(recorder, recording.Id).Blur.Why == "It waits." }, 5*time.Second, 10*time.Millisecond)
	may.Store(true)
	require.Eventually(t, func() bool { return filmOf(recorder, recording.Id).Blur.State == blurReady }, 9*time.Second, 10*time.Millisecond)
	film = filmOf(recorder, recording.Id)
	path, version, err = recorder.ShareFile(recording.Id, film)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(folder, recording.Id, "left.blurred.mp4"), path)
	assert.Equal(t, "1", version)
	assert.True(t, strings.HasSuffix(film.File, "left.mp4?blur=1"), film.File)
	address, _, _ := strings.Cut(film.File, "?")
	assert.Equal(t, "blurred by 1", askRecorder(recorder, "GET", film.File, "").Body.String())
	assert.Equal(t, "blurred by 1", askRecorder(recorder, "GET", address, "").Body.String())
	assert.NotContains(t, askRecorder(recorder, "GET", address+"?whole=1", "").Body.String()[:20], "blurred")

	// One from before is blurred once something wants to send it.
	_, _, err = recorder.ShareFile(old.Id, filmOf(recorder, old.Id))
	assert.ErrorIs(t, err, ErrBlurWaits)
	require.Eventually(t, func() bool { return filmOf(recorder, old.Id).Blur.State == blurReady }, 5*time.Second, 10*time.Millisecond)

	// Another choice is for later films, until somebody asks.
	_, err = recorder.chooseBlur("left", blur.Settings{})
	require.NoError(t, err)
	assert.Equal(t, blurReady, filmOf(recorder, recording.Id).Blur.State)
	assert.Equal(t, http.StatusOK, askRecorder(recorder, "POST", "/recordings/"+strings.ReplaceAll(recording.Id, " ", "%20")+"/blur", "{}").Code)
	assert.Nil(t, filmOf(recorder, recording.Id).Blur)
	assert.NoFileExists(t, filepath.Join(folder, recording.Id, "left.blurred.mp4"))

	// It is still known after a restart, and all goes with the recording.
	recorder.disk.flush()
	again, err := NewRecorder(folder, 0)
	require.NoError(t, err)
	assert.Equal(t, blurReady, filmOf(again, old.Id).Blur.State)
	path, _, err = again.ShareFile(old.Id, filmOf(again, old.Id))
	require.NoError(t, err)
	assert.FileExists(t, path)
	require.NoError(t, again.Delete(old.Id))
	assert.NoDirExists(t, filepath.Join(folder, old.Id))
}

func TestTheWholeFilmIsDeletedWhenChosen(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	require.NoError(t, recorder.blur.choices.SetDeleteWhole(true))
	_, err := recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	recording := recordOne(t, recorder, clock)
	blurredBy(t, recorder, always, pretendBlur)
	require.Eventually(t, func() bool { return filmOf(recorder, recording.Id).Blur.State == blurReady }, 5*time.Second, 10*time.Millisecond)
	path, _, err := recorder.ShareFile(recording.Id, filmOf(recorder, recording.Id))
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "blurred by 1", string(data))
	assert.Equal(t, "blurred by 1", askRecorder(recorder, "GET", strings.ReplaceAll(filmOf(recorder, recording.Id).File, "?blur=1", "?whole=1"), "").Body.String())
	files, _ := filepath.Glob(filepath.Join(folder, recording.Id, "*.mp4"))
	assert.Len(t, files, 1)
	// What is gone does not come back by choosing no blur.
	_, err = recorder.chooseBlur("left", blur.Settings{})
	require.NoError(t, err)
	require.NoError(t, recorder.BlurAgain(recording.Id))
	assert.Equal(t, blurReady, filmOf(recorder, recording.Id).Blur.State)
}

func TestMoreBlurTakesNoneOff(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	first, err := recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	recording := recordOne(t, recorder, clock)
	blurredBy(t, recorder, always, pretendBlur)
	ready := func() bool { return filmOf(recorder, recording.Id).Blur.State == blurReady }
	require.Eventually(t, ready, 9*time.Second, 10*time.Millisecond)

	_, err = recorder.chooseBlur("left", blur.Settings{})
	require.NoError(t, err)
	require.NoError(t, recorder.BlurMore(recording.Id))
	path, version, err := recorder.ShareFile(recording.Id, filmOf(recorder, recording.Id))
	require.NoError(t, err)
	assert.Equal(t, first.Version, version)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "blurred by "+first.Version, string(data))

	more, err := recorder.chooseBlur("left", blur.Settings{Areas: []blur.Area{{X: .1, Y: .1, Width: .2, Height: .2}}})
	require.NoError(t, err)
	require.NoError(t, recorder.BlurMore(recording.Id))
	require.Eventually(t, func() bool { return ready() && filmOf(recorder, recording.Id).Blur.Version == more.Version },
		9*time.Second, 10*time.Millisecond)

	// Blur as chosen now does take it off.
	_, err = recorder.chooseBlur("left", blur.Settings{})
	require.NoError(t, err)
	require.NoError(t, recorder.BlurAgain(recording.Id))
	assert.Nil(t, filmOf(recorder, recording.Id).Blur)
}

func TestBlurStopsForARecordingAndADeletion(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	_, err := recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	recording := recordOne(t, recorder, clock)
	began, ended := make(chan bool, 10), make(chan bool, 10)
	blurredBy(t, recorder, recorder.quiet, func(ctx context.Context, work BlurWork) (int, error) {
		began <- true
		<-ctx.Done()
		ended <- true
		return 0, ctx.Err()
	})
	<-began
	_, err = recorder.StartByHand("Now")
	require.NoError(t, err)
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("it goes on beside a recording")
	}
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	assert.Equal(t, blurWaits, filmOf(recorder, recording.Id).Blur.State)
	for deleted := false; !deleted; { // It takes the newest first.
		<-began
		recorder.mutex.Lock()
		doing := recorder.blur.doing
		recorder.mutex.Unlock()
		require.NoError(t, recorder.Delete(doing))
		<-ended
		deleted = doing == recording.Id
	}
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))
}

func TestAFilmThatCannotBeBlurredStays(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	_, err := recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	recording := recordOne(t, recorder, clock)
	blurredBy(t, recorder, always, func(context.Context, BlurWork) (int, error) { return 0, errors.Join(errNotVideo) })
	require.Eventually(t, func() bool { return filmOf(recorder, recording.Id).Blur.State == blurFailed }, 5*time.Second, 10*time.Millisecond)
	_, _, err = recorder.ShareFile(recording.Id, filmOf(recorder, recording.Id))
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrBlurWaits)

	// And one whose settings cannot be read.
	require.NoError(t, os.WriteFile(filepath.Join(recorder.folder, blurFile), []byte("{"), 0o644))
	again, err := NewRecorder(recorder.folder, 0)
	require.NoError(t, err)
	_, err = again.tellBlurred()
	assert.Error(t, err)
}

func TestAClipIsBlurredToo(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	_, err := recorder.chooseBlur("left", blur.Settings{Faces: true})
	require.NoError(t, err)
	recording := recordOne(t, recorder, clock)
	_, err = recorder.chooseBlur("left", blur.Settings{}) // Off again, but this film was made under it.
	require.NoError(t, err)
	clock.add(time.Minute)
	clip, err := recorder.Cut(recording.Id, 3, 5, "")
	require.NoError(t, err)
	recorder.finishing.Wait()
	film := filmOf(recorder, clip.Id)
	require.NotNil(t, film.Blur)
	_, _, err = recorder.ShareFile(clip.Id, film)
	assert.ErrorIs(t, err, ErrBlurWaits)
}

func TestBlurPage(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder, _ = newTestRecorder(t, t.TempDir(), 0)
	request := func(method, path, from, kind, body string) *httptest.ResponseRecorder {
		answer := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = from+":1", "localhost:8791"
		r.Header.Set("Content-Type", kind)
		receiver.ServeHTTP(answer, r)
		return answer
	}
	const here, js = "127.0.0.1", "application/json"
	assert.Equal(t, http.StatusOK, request("GET", "/blur", here, "", "").Code)
	assert.Equal(t, http.StatusOK, request("POST", "/blur/cameras/left", here, js,
		`{"faces": true, "areas": [{"x": 0.1, "y": 0.2, "width": 0.3, "height": 0.1}]}`).Code)
	var told struct {
		Cameras map[string]blur.Settings `json:"cameras"`
	}
	require.NoError(t, json.Unmarshal(request("GET", "/blur.json", here, "", "").Body.Bytes(), &told))
	assert.Equal(t, blur.Settings{Version: "1", Faces: true, Areas: []blur.Area{{X: 0.1, Y: 0.2, Width: 0.3, Height: 0.1}}}, told.Cameras["left"])

	assert.Equal(t, http.StatusForbidden, request("POST", "/blur/cameras/left", "10.0.100.5", js, `{}`).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, request("POST", "/blur/cameras/left", here, "text/plain", `{}`).Code)
	assert.Equal(t, http.StatusNotFound, request("POST", "/blur/cameras/..%2Fx", here, js, `{}`).Code)
	assert.Equal(t, http.StatusConflict, request("POST", "/blur/cameras/left", here, js, `{"areas": [{}]}`).Code)
	assert.Equal(t, http.StatusConflict, request("POST", "/blur/look/left", here, js, `{}`).Code)

	receiver.mutex.Lock()
	receiver.feeds["left"] = &feed{picture: testPicture(t, 30)}
	receiver.mutex.Unlock()
	answer := request("POST", "/blur/look/left", here, js, `{"faces": true}`)
	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	assert.Contains(t, answer.Body.String(), `"found":0`)
}
