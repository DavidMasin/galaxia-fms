package camera

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/blur"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"github.com/DavidMasin/galaxia-fms/doglog/storage"
	"github.com/DavidMasin/galaxia-fms/doglog/storage/pretends3"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// aLog is the smallest log with one number in it, at a moment of the robot's clock.
func aLog(name string, atUs int64) string {
	file := bytes.NewBufferString("WPILOG\x00\x01\x00\x00\x00\x00")
	record := func(entry byte, at int64, payload []byte) {
		file.Write([]byte{0x7f, entry, 0, 0, 0})
		_ = binary.Write(file, binary.LittleEndian, uint32(len(payload)))
		_ = binary.Write(file, binary.LittleEndian, at)
		file.Write(payload)
	}
	start := []byte{0, 1, 0, 0, 0}
	for _, text := range []string{name, "int64", ""} {
		start = binary.LittleEndian.AppendUint32(start, uint32(len(text)))
		start = append(start, text...)
	}
	record(0, atUs, start)
	record(1, atUs, make([]byte, 8))
	return file.String()
}

// TestTheWholeWayToDogLog has the real storage, API, names, offsets and room, against a pretend bucket and Cloud.
func TestTheWholeWayToDogLog(t *testing.T) {
	const keyID, secret = "KNOWN-KEY-ID", "KNOWN-SECRET-0123456789"
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(name, t.TempDir())
	}
	var printed bytes.Buffer
	log.SetOutput(&printed)
	defer log.SetOutput(os.Stderr)
	bucket, cloud := pretends3.New("robot-logs", keyID, secret), pretend.New()
	bucket.Set("team/.doglog/api-key", []byte(cloud.Key()))
	cloud.Exists = func(path string) bool { return bucket.Get("team/"+path) != nil }
	storageServer, cloudServer := httptest.NewServer(bucket), httptest.NewServer(cloud)
	defer storageServer.Close()
	defer cloudServer.Close()
	asked := 0
	bucket.Seen = func(string, string) { asked++ }
	t.Setenv("GALAXIA_DOGLOG_API", cloudServer.URL)

	bench := newReplayBench(t)
	start := func() *DogLog {
		sender, err := newDogLog(bench.recorder, bench.follower, newDogLogParts(bench.recorder))
		require.NoError(t, err)
		sender.parts.connect(t.Context(), sender)
		return sender
	}
	sender := start()
	id := bench.anEnable()
	bench.fms.robot.files = map[string]string{"/20261225-183001/log.wpilog": aLog("first", 91_000_000),
		"/20261225-183002/log.wpilog": aLog("second", 92_000_000)}
	require.NoError(t, bench.follower.askRobotValues(context.Background(), map[string]*emptyLog{}))
	comesToRest(t, sender)
	assert.Zero(t, asked, "nothing is connected")

	require.NoError(t, storage.SaveCredentials(storageServer.URL, "robot-logs", storage.Credentials{AccessKeyID: keyID, SecretAccessKey: secret}))
	_, err := settings.Change(bench.recorder.folder, func(chosen *settings.Settings) error {
		chosen.On, chosen.OnSince = true, bench.clock.now().Add(-time.Hour)
		chosen.Storage = settings.Storage{Kind: "s3", Endpoint: storageServer.URL, Bucket: "robot-logs", Root: "team"}
		return nil
	})
	require.NoError(t, err)
	comesToRest(t, sender)
	state := func() DogLogState { return *bench.recorder.List().Recordings[0].DogLog }
	require.Equal(t, "registered", state().State, state().Problem)
	require.Len(t, cloud.Runs(), 1)
	require.Len(t, cloud.Files(), 2)
	assert.Contains(t, state().Link, state().Id)
	_, states := sender.states()
	assert.Equal(t, "registered", states[id].State)
	lined, err := bench.recorder.LineUp(id)
	require.NoError(t, err)
	offset := func() any {
		for _, file := range cloud.Files() {
			if file["kind"] == "video" {
				return file["offset"]
			}
		}
		return nil
	}
	assert.InDelta(t, lined.Film("pi.mp4").Seconds, offset(), 0.001)
	t.Logf("%v\n%v\n%v", cloud.Runs(), cloud.Files(), bucket.Objects())
	for _, told := range []any{cloud.Runs(), cloud.Files(), bucket.Objects()} {
		assert.NotContains(t, strings.ToLower(strings.TrimSpace(strings.Join(strings.Fields(fmt.Sprint(told)), " "))), "noa")
	}

	// Somebody corrects the camera.
	require.NoError(t, bench.recorder.Correct(id, "pi", 0.25, false))
	comesToRest(t, sender)
	assert.InDelta(t, lined.Film("pi.mp4").Seconds+0.25, offset(), 0.001)

	// The answer is lost, and the program starts again.
	require.NoError(t, cloud.Fail("500-after", 1), "a kind of fault that the pretend Cloud knows")
	require.NoError(t, bench.recorder.Correct(id, "pi", 0.5, false))
	comesToRest(t, sender)
	sender = start()
	bench.clock.add(10 * time.Minute)
	comesToRest(t, sender)
	assert.InDelta(t, lined.Film("pi.mp4").Seconds+0.5, offset(), 0.001)
	assert.Len(t, cloud.Files(), 2)

	// Another key is written by Studio.
	bucket.Set("team/.doglog/api-key", []byte(cloud.ReplaceKey()))
	require.NoError(t, sender.send(id))
	comesToRest(t, sender)
	assert.Equal(t, "registered", state().State, state().Problem)

	// Nothing secret is anywhere but in the user's own folder.
	secrets := []string{keyID, secret, cloud.Key()}
	require.NoError(t, filepath.WalkDir(bench.recorder.folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for _, one := range secrets {
			assert.NotContains(t, string(data), one, path)
		}
		return err
	}))
	for _, one := range secrets {
		assert.NotContains(t, printed.String(), one)
	}

	// A person's Delete goes through while the internet is away, afterwards.
	bucket.Fail = func(*http.Request) pretends3.Fault { return pretends3.Fault{Status: 503, Code: "SlowDown"} }
	require.NoError(t, bench.recorder.Delete(id))
	sender.deleted(id)
	comesToRest(t, sender)
	assert.Len(t, cloud.Files(), 2)
	bucket.Fail = nil
	bench.clock.add(time.Hour)
	comesToRest(t, sender)
	assert.Empty(t, cloud.Files())
	assert.Empty(t, cloud.Runs())
	assert.Equal(t, []string{"team/.doglog/api-key"}, bucket.Objects())
	assert.Empty(t, sender.queue.Entries())
}

// A film goes blurred or not at all.
func TestNoFilmGoesWithoutItsBlur(t *testing.T) {
	t.Setenv("GALAXIA_DOGLOG_API", "http://127.0.0.1:1") // Nobody is there.
	bench := newReplayBench(t)
	_, err := bench.recorder.chooseBlur("pi", blur.Settings{Areas: []blur.Area{{Width: 0.5, Height: 1}}})
	require.NoError(t, err)
	id := bench.anEnable()
	joint := newDogLogJoint(bench.recorder)
	recording, err := bench.recorder.dogLogRecording(id)
	require.NoError(t, err)
	_, err = joint.plan(t.Context(), recording, false)
	assert.ErrorIs(t, err, dogsync.ErrNotYet)
	assert.ErrorContains(t, err, "Waiting for blur")

	set := func(state string) {
		bench.recorder.mutex.Lock()
		defer bench.recorder.mutex.Unlock()
		film := bench.recorder.find(id).Cameras[0]
		film.Blur.State = state
	}
	set(blurFailed)
	plan, err := joint.plan(t.Context(), recording, false)
	require.NoError(t, err)
	assert.Empty(t, plan.Films)
	assert.Contains(t, plan.Why, "The film of pi stays here")

	require.NoError(t, os.WriteFile(filepath.Join(bench.recorder.folder, id, "pi"+blurredEnd), []byte("blurred"), 0o644))
	set(blurReady)
	plan, err = joint.plan(t.Context(), recording, false)
	require.NoError(t, err)
	require.Len(t, plan.Films, 1)
	path, version, err := plan.Films[0].Make(t.Context())
	require.NoError(t, err)
	assert.Equal(t, plan.Films[0].Version, version)
	assert.NotEmpty(t, version)
	sent, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "blurred", string(sent))
}

// Whoever chooses more blur after a film went, and presses the page's button, has the old film replaced in the cloud.
// No film loses its blur by it: that of the other camera, whose blur was taken off since then, stays as it was sent.
func TestTheBlurChosenLaterReplacesTheFilmInTheCloud(t *testing.T) {
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(name, t.TempDir())
	}
	bucket, cloud := pretends3.New("robot-logs", "KEY-ID", "SECRET-0123456789"), pretend.New()
	bucket.Set("team/.doglog/api-key", []byte(cloud.Key()))
	storageServer, cloudServer := httptest.NewServer(bucket), httptest.NewServer(cloud)
	defer storageServer.Close()
	defer cloudServer.Close()
	t.Setenv("GALAXIA_DOGLOG_API", cloudServer.URL)

	bench := newReplayBench(t)
	require.NoError(t, storage.SaveCredentials(storageServer.URL, "robot-logs",
		storage.Credentials{AccessKeyID: "KEY-ID", SecretAccessKey: "SECRET-0123456789"}))
	_, err := settings.Change(bench.recorder.folder, func(chosen *settings.Settings) error {
		chosen.On, chosen.OnSince = true, bench.clock.now().Add(-time.Hour)
		chosen.Storage = settings.Storage{Kind: "s3", Endpoint: storageServer.URL, Bucket: "robot-logs", Root: "team"}
		return nil
	})
	require.NoError(t, err)
	choose := func(camera string, areas ...blur.Area) {
		_, err := bench.recorder.chooseBlur(camera, blur.Settings{Areas: areas})
		require.NoError(t, err)
	}
	choose("pi", blur.Area{Width: 0.5, Height: 1})
	choose("left", blur.Area{Width: 0.5, Height: 1})
	id := bench.anEnable()
	folder := filepath.Join(bench.recorder.folder, id)
	film, err := os.ReadFile(filepath.Join(folder, "pi.mp4"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "left.mp4"), film, 0o644))
	bench.recorder.mutex.Lock()
	recording := bench.recorder.find(id)
	left := *recording.Cameras[0]
	left.Name, left.File, left.base = "left", "left.mp4", "left"
	bench.recorder.wantBlur(&left)
	recording.Cameras = append(recording.Cameras, &left)
	bench.recorder.mutex.Unlock()
	bench.fms.robot.files = map[string]string{"/20261225-183001/log.wpilog": aLog("first", 91_000_000),
		"/20261225-183002/log.wpilog": aLog("second", 92_000_000)}
	require.NoError(t, bench.follower.askRobotValues(context.Background(), map[string]*emptyLog{}))
	sender, err := newDogLog(bench.recorder, bench.follower, newDogLogParts(bench.recorder))
	require.NoError(t, err)
	sender.parts.connect(t.Context(), sender)

	blurred := func(film *RecordedCamera, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(folder, film.base+blurredEnd), []byte(content), 0o644))
		bench.recorder.mutex.Lock()
		film.Blur.State = blurReady
		bench.recorder.mutex.Unlock()
	}
	later := func() {
		bench.clock.add(time.Minute)
		comesToRest(t, sender)
	}
	films := func() (contents []string) {
		for _, name := range bucket.Objects() {
			if strings.HasSuffix(name, ".mp4") {
				data := bucket.Get(name).Data
				contents = append(contents, strings.ToValidUTF8(string(data[:min(len(data), 30)]), "?"))
			}
		}
		return contents
	}
	ask := func(method, path string) string {
		request := httptest.NewRequest(method, path, strings.NewReader("{}"))
		request.Host, request.RemoteAddr = "localhost:8791", "127.0.0.1:5000"
		request.Header.Set("Content-Type", "application/json")
		answer := httptest.NewRecorder()
		newDogLogJoint(bench.recorder).page().ServeHTTP(answer, request) // A new one, as a page remembers for a while.
		require.Equal(t, http.StatusOK, answer.Code, answer.Body)
		return answer.Body.String()
	}
	comesToRest(t, sender)
	assert.Empty(t, films(), "they wait for their blur")
	pi := recording.Cameras[0]
	blurred(pi, "pi, first choice")
	blurred(&left, "left, first choice")
	later()
	require.ElementsMatch(t, []string{"pi, first choice", "left, first choice"}, films())
	assert.Contains(t, ask(http.MethodGet, "/doglog/room"), `"old_blur":0`)

	choose("pi", blur.Area{Width: 0.9, Height: 1})
	choose("left")
	assert.Contains(t, ask(http.MethodGet, "/doglog/room"), `"old_blur":1`)
	assert.Contains(t, ask(http.MethodPost, "/doglog/room/blur"), `"again":1`)
	comesToRest(t, sender)
	assert.ElementsMatch(t, []string{"pi, first choice", "left, first choice"}, films(), "the new copy is not made yet")
	require.Equal(t, blurWaits, pi.Blur.State)
	blurred(pi, "pi, second choice")
	later()
	assert.ElementsMatch(t, []string{"pi, second choice", "left, first choice"}, films())
	assert.FileExists(t, filepath.Join(folder, "left"+blurredEnd))
	assert.Contains(t, ask(http.MethodGet, "/doglog/room"), `"old_blur":0`)
	assert.Len(t, cloud.Runs(), 1)
}
