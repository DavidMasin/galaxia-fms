package camera

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// livePieces are the start and the pieces of a camera's video: 4 seconds, with a whole picture every second.
func livePieces(t *testing.T) (start []byte, pieces [][]byte) {
	data, err := os.ReadFile(filepath.Join("testdata", "live.mp4"))
	require.NoError(t, err)
	stream := newVideoStream()
	watcher := make(chan []byte, 1000)
	stream.watchers[watcher] = true
	require.NoError(t, stream.readFrom(bytes.NewReader(data)))
	start = <-watcher
	for len(watcher) > 0 {
		pieces = append(pieces, <-watcher)
	}
	require.Greater(t, len(pieces), 50)
	return start, pieces
}

// testClock is a time that the test moves.
type testClock struct {
	mutex sync.Mutex
	at    time.Time
}

func (clock *testClock) now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.at
}

func (clock *testClock) add(more time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.at = clock.at.Add(more)
}

func newTestRecorder(t *testing.T, folder string, keepBytes int64) (*Recorder, *testClock) {
	recorder, err := NewRecorder(folder, keepBytes)
	require.NoError(t, err)
	clock := &testClock{at: time.Date(2026, 12, 25, 18, 30, 0, 0, time.Local)}
	recorder.now = clock.now
	recorder.freeSpace = func(string) (uint64, error) { return 100 << 30, nil }
	t.Cleanup(recorder.Close)
	return recorder, clock
}

// feed is a camera sending its video, piece by piece in the test's time.
type testCamera struct {
	recorder *Recorder
	clock    *testClock
	tape     *tape
	pieces   [][]byte
	next     int
}

func (camera *testCamera) send(count int) {
	for range count {
		camera.clock.add(66 * time.Millisecond)
		camera.recorder.take(camera.tape, camera.pieces[camera.next])
		camera.next++
	}
}

func plugIn(t *testing.T, recorder *Recorder, clock *testClock, name string) *testCamera {
	start, pieces := livePieces(t)
	camera := &testCamera{recorder: recorder, clock: clock, tape: &tape{name: name, start: start}, pieces: pieces}
	recorder.mutex.Lock()
	recorder.tapes[name] = camera.tape
	for _, session := range recorder.sessions {
		recorder.begin(session, camera.tape, time.Time{})
	}
	recorder.mutex.Unlock()
	return camera
}

// check reads a finished video and makes sure that every picture in it is where its table says.
func checkVideo(t *testing.T, path string) (seconds float64) {
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	// The big mdat box has a size of 64 bits, which splitBoxes does not read; only what is before it matters here.
	at := bytes.Index(data, []byte("\x00\x00\x00\x01mdat"))
	require.Positive(t, at)
	table := boxAt(data[:at], "moov", "trak", "mdia", "minf", "stbl")
	require.NotNil(t, table)
	sizes, offsets := fields{data: boxAt(table, "stsz")}, fields{data: boxAt(table, "co64")}
	sizes.skip(8)
	offsets.skip(8)
	offset := int64(offsets.uint32())<<32 | int64(offsets.uint32())
	assert.Equal(t, int64(at+16), offset)
	count := sizes.uint32()
	for range count {
		size := int64(sizes.uint32())
		// Each H.264 picture is made of parts that begin with their length.
		picture := fields{data: data[offset : offset+size]}
		for len(picture.data) > 0 && !picture.short {
			picture.skip(int(picture.uint32()))
		}
		require.False(t, picture.short)
		offset += size
	}
	assert.Equal(t, int64(len(data)), offset)
	whole := fields{data: boxAt(table, "stss")}
	whole.skip(8)
	assert.Equal(t, uint32(1), whole.uint32(), "it begins with a whole picture")
	return float64(count) / 30
}

func TestAFilmBeginsWhenItsFirstPictureWasTaken(t *testing.T) {
	video, start := &fragments{}, time.Now()
	head, err := video.start(1280, 720, testConfiguration)
	require.NoError(t, err)
	tape := &tape{}
	tape.times.newest(head)
	var began time.Time
	for i := range 200 {
		taken := time.Duration(i) * time.Second / 20
		piece := video.add([]frame{{at: uint64(taken.Microseconds()), data: []byte("picture")}})
		if piece == nil {
			continue
		}
		// The network holds up the second half by 0.8 seconds.
		late := leastLate
		if i >= 100 {
			late += 800 * time.Millisecond
		}
		came := start.Add(taken + late)
		newest, ok := tape.times.newest(piece)
		require.True(t, ok)
		tape.clock.came(came, newest)
		began = tape.taken(came, piece)
	}
	// The newest picture is held back, so the last piece has the one before it.
	assert.WithinDuration(t, start.Add(198*time.Second/20), began, 60*time.Millisecond)
	assert.Equal(t, start, tape.taken(start, []byte("not a piece")))
}

func TestFinishAPhonesVideo(t *testing.T) {
	folder := t.TempDir()
	const minute = 60 * ticksPerSecond
	video := &fragments{}
	data, err := video.start(1280, 720, testConfiguration)
	require.NoError(t, err)
	picture := []byte{0, 0, 0, 1, 0x65}
	for i := range 91 {
		data = append(data, video.add([]frame{{at: 5 + uint64(i)*minute, key: i%2 == 0, data: picture}})...)
	}
	from, to := filepath.Join(folder, "a.part"), filepath.Join(folder, "a.mp4")
	require.NoError(t, os.WriteFile(from, data, 0o644))
	saved, err := finishVideo(from, to)
	require.NoError(t, err)
	assert.InDelta(t, 90*60, saved.seconds, 0.001)
	assert.InDelta(t, 90, checkVideo(t, to)*30, 0.001)

	// Its length in microseconds does not fit in 32 bits.
	written, err := os.ReadFile(to)
	require.NoError(t, err)
	moov := boxAt(written[:bytes.Index(written, []byte("\x00\x00\x00\x01mdat"))], "moov")
	head := boxAt(moov, "trak", "mdia", "mdhd")
	require.Len(t, head, 36)
	assert.Equal(t, uint64(ticksPerSecond), timescale(head))
	assert.Equal(t, uint64(90*minute), binary.BigEndian.Uint64(head[24:]))
	assert.Equal(t, []byte{0x55, 0xc4, 0, 0}, head[32:])
}

func TestFinishVideoAfterAPowerCut(t *testing.T) {
	folder := t.TempDir()
	data, err := os.ReadFile(filepath.Join("testdata", "live.mp4"))
	require.NoError(t, err)
	from, to := filepath.Join(folder, "a.part"), filepath.Join(folder, "a.mp4")
	require.NoError(t, os.WriteFile(from, data, 0o644))
	saved, err := finishVideo(from, to)
	require.NoError(t, err)
	assert.InDelta(t, 4, saved.seconds, 0.001)
	assert.InDelta(t, 4, checkVideo(t, to), 0.001)

	require.NoError(t, os.WriteFile(from, data[:len(data)/2], 0o644))
	saved, err = finishVideo(from, to)
	require.NoError(t, err)
	assert.InDelta(t, saved.seconds, checkVideo(t, to), 0.001)
	assert.Greater(t, saved.seconds, 1.0)

	for _, broken := range [][]byte{nil, data[:20], data[:1000], []byte("this is not a video at all")} {
		require.NoError(t, os.WriteFile(from, broken, 0o644))
		_, err = finishVideo(from, filepath.Join(folder, "b.mp4"))
		assert.Error(t, err)
		assert.NoFileExists(t, filepath.Join(folder, "b.mp4"))
		assert.NoFileExists(t, filepath.Join(folder, "b.mp4.new"))
	}
}

func TestRecordByHand(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	_, err := recorder.StartByHand("Too early")
	assert.EqualError(t, err, "no camera sends video now")
	assert.Error(t, recorder.StopByHand())

	left := plugIn(t, recorder, clock, "field-pc")
	left.send(10)
	recording, err := recorder.StartByHand(` Drive: "test"/1 `)
	require.NoError(t, err)
	assert.Equal(t, `2026-12-25 18-30-00 Drive- -test-1`, recording.Id)
	_, err = recorder.StartByHand("Another")
	assert.EqualError(t, err, "already recording")
	left.send(10)
	pi := plugIn(t, recorder, clock, "pi") // It comes while the recording goes on.
	pi.send(20)
	again := plugIn(t, recorder, clock, "field-pc") // This one was pulled out and put back.
	again.send(20)
	assert.True(t, recorder.List().ByHand)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()

	list := recorder.List()
	assert.False(t, list.Recording)
	require.Len(t, list.Recordings, 1)
	recording = list.Recordings[0]
	assert.False(t, recording.GoingOn)
	assert.InDelta(t, 3+50*0.066, recording.Seconds, 0.01)
	require.Len(t, recording.Cameras, 3)
	names := []string{}
	for _, camera := range recording.Cameras {
		assert.Empty(t, camera.Problem)
		names = append(names, camera.base)
		assert.InDelta(t, camera.Seconds, checkVideo(t, filepath.Join(folder, recording.Id, camera.base+".mp4")), 0.001)
		assert.Equal(t, "/recordings/2026-12-25%2018-30-00%20Drive-%20-test-1/"+camera.base+".mp4", camera.File)
	}
	assert.Equal(t, []string{"field-pc", "pi", "field-pc_2"}, names)
	// The first has what was on its tape from before, the second begins when it came.
	assert.InDelta(t, 3-0.66, recording.Cameras[0].StartsAt, 0.07)
	assert.InDelta(t, 3+0.66, recording.Cameras[1].StartsAt, 0.07)
	left2, _ := filepath.Glob(filepath.Join(folder, "*", "*.part"))
	assert.Empty(t, left2)

	// Another program finds the same recordings.
	other, err := NewRecorder(folder, 0)
	require.NoError(t, err)
	assert.Equal(t, recording.Cameras, other.List().Recordings[0].Cameras)
	require.NoError(t, other.Delete(recording.Id))
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))
	assert.ErrorIs(t, other.Delete(recording.Id), os.ErrNotExist)
}

func TestClip(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	camera := plugIn(t, recorder, clock, "pi")
	camera.send(55)
	clip, err := recorder.Clip(1500*time.Millisecond, "")
	require.NoError(t, err)
	recorder.finishing.Wait()
	clip = recorder.List().Recordings[0]
	assert.Equal(t, KindClip, clip.Kind)
	assert.Equal(t, 1.5, clip.Seconds)
	// It has at least what was asked for, from a whole picture on.
	assert.LessOrEqual(t, clip.Cameras[0].StartsAt, 0.0)
	assert.InDelta(t, 1.5, clip.Cameras[0].StartsAt+clip.Cameras[0].Seconds, 0.1)
	checkVideo(t, filepath.Join(folder, clip.Id, "pi.mp4"))
	_, err = recorder.Clip(time.Hour, "")
	assert.Error(t, err)
}

func TestTapeKeepsAMinute(t *testing.T) {
	tape := &tape{}
	at := time.Now()
	for range 3000 {
		at = at.Add(66 * time.Millisecond)
		tape.add(at, nil)
	}
	assert.InDelta(t, 60, at.Sub(tape.pieces[0].at).Seconds(), 7)
	assert.GreaterOrEqual(t, at.Sub(tape.pieces[0].at), keepTape)
}

func TestRecordingIsFinishedAfterACrash(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	camera := plugIn(t, recorder, clock, "pi")
	_, err := recorder.StartByHand("Cut off")
	require.NoError(t, err)
	camera.send(40)
	recorder.mutex.Lock()
	recorder.tick(clock.now())
	recorder.mutex.Unlock()
	recorder.disk.flush()

	// The program was killed: another one starts in the same folder.
	other, err := NewRecorder(folder, 0)
	require.NoError(t, err)
	other.finishing.Wait()
	recording := other.List().Recordings[0]
	assert.False(t, recording.GoingOn)
	assert.InDelta(t, 3+40./15, recording.Seconds, 0.1)
	require.Len(t, recording.Cameras, 1)
	assert.InDelta(t, 40./15, checkVideo(t, filepath.Join(folder, recording.Id, "pi.mp4")), 0.01)
}

func TestOldMatchesMakeRoom(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	record := func(kind, name string) {
		camera := plugIn(t, recorder, clock, "pi")
		recorder.mutex.Lock()
		session, err := recorder.startNow(kind, name)
		recorder.mutex.Unlock()
		require.NoError(t, err)
		camera.send(50)
		recorder.mutex.Lock()
		recorder.stop(session)
		recorder.mutex.Unlock()
		recorder.finishing.Wait()
	}
	matches := func() (names []string) {
		for _, recording := range recorder.List().Recordings {
			names = append(names, recording.Match)
		}
		return names
	}
	record(KindHand, "Mine")
	record(KindMatch, "Q1")
	record(KindMatch, "Q2")
	assert.Equal(t, []string{"Q2", "Q1", "Mine"}, matches())
	recorder.keepBytes = recorder.List().UsedBytes + 100
	record(KindMatch, "Q3")
	assert.Equal(t, []string{"Q3", "Q2", "Mine"}, matches())
	assert.LessOrEqual(t, recorder.List().UsedBytes, recorder.keepBytes)

	recorder.freeSpace = func(string) (uint64, error) { return 8 << 30, nil }
	recorder.checkDisk()
	assert.Contains(t, recorder.List().Problem, "nearly full: 8.0 GB free")

	// A full disk ends a recording cleanly, and none begins.
	camera := plugIn(t, recorder, clock, "pi")
	_, err := recorder.StartByHand("Long")
	require.NoError(t, err)
	camera.send(20)
	recorder.mutex.Lock()
	recorder.freeSpace = func(string) (uint64, error) { return 1 << 30, nil }
	recorder.mutex.Unlock()
	recorder.checkDisk()
	recorder.mutex.Lock()
	recorder.tick(clock.now())
	recorder.mutex.Unlock()
	recorder.finishing.Wait()
	assert.False(t, recorder.List().Recording)
	assert.Equal(t, diskFull, recorder.List().Problem)
	assert.Empty(t, recorder.List().Recordings[0].Cameras[0].Problem)
	clock.add(time.Second)
	_, err = recorder.StartByHand("More")
	assert.EqualError(t, err, diskFull)
}

// A disk that does not answer must not hold up the live video, which a robot is driven by.
func TestAStuckDiskDoesNotStopTheLiveVideo(t *testing.T) {
	recorder, _ := newTestRecorder(t, t.TempDir(), 0)
	stream := newVideoStream()
	start, pieces := livePieces(t)
	stream.send(start)
	followed := make(chan struct{})
	go func() {
		recorder.follow("pi", stream)
		close(followed)
	}()
	assert.Eventually(t, func() bool {
		recorder.mutex.Lock()
		defer recorder.mutex.Unlock()
		return recorder.tapes["pi"] != nil
	}, time.Second, time.Millisecond)

	recorder.mutex.Lock() // As while a write takes for ever.
	live := stream.watch()
	<-live
	for i := range 300 {
		stream.send(pieces[i%len(pieces)])
		select {
		case <-live:
		case <-time.After(time.Second):
			t.Fatal("the live video stopped")
		}
	}
	recorder.mutex.Unlock()

	// And the recorder begins again when it can.
	assert.Eventually(t, func() bool {
		stream.send(pieces[0])
		recorder.mutex.Lock()
		defer recorder.mutex.Unlock()
		tape := recorder.tapes["pi"]
		return tape != nil && len(tape.pieces) > 0 && len(tape.pieces) < 60
	}, 2*time.Second, 5*time.Millisecond)
	stream.end()
	<-followed
}

// The page still answers while the disk does not, and says so; the recording goes on afterwards, with a gap at most.
func TestAStuckDiskIsTold(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	slow, fine := plugIn(t, recorder, clock, "slow"), plugIn(t, recorder, clock, "fine")
	_, err := recorder.StartByHand("Stuck")
	require.NoError(t, err)
	slow.send(10)
	began, stuck := make(chan struct{}), make(chan struct{})
	recorder.disk.add(func() {
		close(began)
		<-stuck
	})
	<-began
	recorder.disk.mutex.Lock()
	recorder.disk.since = time.Now().Add(-time.Minute)
	recorder.disk.waiting += mostWaiting // As if a minute of video waited.
	recorder.disk.mutex.Unlock()
	slow.send(5)
	list := recorder.List()
	assert.Equal(t, diskStuck, list.Problem)
	assert.True(t, list.Recording)
	_, err = recorder.Clip(5*time.Second, "")
	assert.EqualError(t, err, diskStuck)

	recorder.disk.mutex.Lock()
	recorder.disk.waiting -= mostWaiting
	recorder.disk.mutex.Unlock()
	close(stuck)
	recorder.disk.flush()
	recorder.mutex.Lock()
	recorder.tick(clock.now())
	recorder.mutex.Unlock()
	slow.send(20)
	fine.send(20)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	recording := recorder.List().Recordings[0]
	assert.Empty(t, recorder.List().Problem)
	require.Len(t, recording.Cameras, 3)
	for _, camera := range recording.Cameras {
		assert.Empty(t, camera.Problem)
		assert.Positive(t, camera.Seconds)
		checkVideo(t, filepath.Join(folder, recording.Id, filepath.Base(camera.File)))
	}
	assert.Contains(t, recording.Cameras[2].File, "slow_2.mp4")
}

func TestALongVideoGoesOnInANewFile(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	camera := plugIn(t, recorder, clock, "pi")
	camera.send(5)
	_, err := recorder.StartByHand("Long")
	require.NoError(t, err)
	recorder.largest = 1
	camera.send(25)
	recorder.mutex.Lock()
	recorder.tick(clock.now())
	recorder.largest = largestVideo
	recorder.mutex.Unlock()
	camera.send(25)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	videos := recorder.List().Recordings[0].Cameras
	require.Len(t, videos, 2)
	assert.LessOrEqual(t, videos[1].StartsAt, videos[0].StartsAt+videos[0].Seconds+0.05, "nothing is missing between them")
	folder = filepath.Join(folder, recorder.List().Recordings[0].Id)
	checkVideo(t, filepath.Join(folder, "pi_2.mp4"))
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Len(t, entries, 3)
}

func TestRecordingsOverHttp(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	receiver.Recorder = recorder
	ask := func(method, target, from, kind, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		if from != "127.0.0.1" {
			r.Host = "10.0.100.20:8791"
		}
		r.Header.Set("Content-Type", kind)
		if method == "GET" {
			r.Header.Set("Range", "bytes=0-99")
		}
		answer := httptest.NewRecorder()
		receiver.ServeHTTP(answer, r)
		return answer
	}
	const here, asJson = "127.0.0.1", "application/json"
	camera := plugIn(t, recorder, clock, "pi")
	camera.send(20)
	assert.Equal(t, 403, ask("POST", "/recordings/start", "10.0.100.9", asJson, `{}`).Code)
	receiver.Viewers = []netip.Prefix{netip.MustParsePrefix("10.0.100.8/32")}
	// Who may look at the cameras sees what is now, not what was.
	assert.Equal(t, 403, ask("GET", "/recordings.json", "10.0.100.8", "", "").Code)
	assert.Equal(t, 403, ask("POST", "/recordings/start", "10.0.100.8", asJson, `{}`).Code)
	assert.Equal(t, 415, ask("POST", "/recordings/start", here, "text/plain", `{}`).Code)
	assert.Equal(t, 409, ask("POST", "/recordings/stop", here, asJson, ``).Code)
	assert.Equal(t, 200, ask("POST", "/recordings/start", here, asJson, `{"name":"Driver practice"}`).Code)
	camera.send(20)
	id := recorder.List().Recordings[0].Id
	target := "/recordings/" + strings.ReplaceAll(id, " ", "%20")
	assert.Equal(t, 409, ask("POST", target+"/delete", here, asJson, ``).Code)
	assert.Equal(t, 200, ask("POST", "/recordings/stop", here, asJson, `{}`).Code)
	recorder.finishing.Wait()
	clock.add(time.Second)
	assert.Equal(t, 200, ask("POST", "/recordings/clip", here, asJson, `{"seconds":1}`).Code)
	recorder.finishing.Wait()

	var list RecordingList
	require.NoError(t, json.Unmarshal(ask("GET", "/recordings.json", here, "", "").Body.Bytes(), &list))
	require.Len(t, list.Recordings, 2)
	answer := ask("GET", list.Recordings[1].Cameras[0].File, here, "", "")
	assert.Equal(t, http.StatusPartialContent, answer.Code)
	assert.Equal(t, 100, answer.Body.Len())
	assert.Equal(t, "video/mp4", answer.Header().Get("Content-Type"))
	assert.Equal(t, 403, ask("GET", list.Recordings[1].Cameras[0].File, "10.0.100.9", "", "").Code)
	for _, other := range []string{target + "/recording.json", target + "/../../camera-pi.jpg", "/recordings/x/pi.mp4",
		target + "/", "/recordings/"} {
		assert.Equal(t, 404, ask("GET", other, here, "", "").Code, other)
	}
	assert.Equal(t, 200, ask("POST", target+"/delete", here, asJson, ``).Code)
	assert.Equal(t, 404, ask("POST", target+"/delete", here, asJson, ``).Code)
	assert.Equal(t, 404, ask("POST", "/recordings/nothing", here, asJson, ``).Code)
}

// pretendFms answers as the FMS's read API does.
type pretendFms struct {
	mutex  sync.Mutex
	clock  *testClock
	ahead  time.Duration
	state  string
	phase  string
	match  int
	score  float64
	events []map[string]any
	report cameraReport
	token  string
	lost   bool // The robot's connection.
	logs   []any
	asked  []string // For the logs of which time.
	robot  *pretendRobot
	runs   []any
}

func (fms *pretendFms) happen(state, phase string, events ...map[string]any) {
	fms.mutex.Lock()
	defer fms.mutex.Unlock()
	fms.state, fms.phase = state, phase
	for _, event := range events {
		event["seq"], event["time"] = len(fms.events)+1, fms.clock.now().Add(fms.ahead)
		fms.events = append(fms.events, event)
	}
}

func (fms *pretendFms) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fms.mutex.Lock()
	defer fms.mutex.Unlock()
	if fms.token != "" && r.Header.Get("Authorization") != "Bearer "+fms.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/api/v1/time":
		answerJson(w, 200, map[string]any{"us": fms.clock.now().Add(fms.ahead).UnixMicro()})
	case "/api/v1/game":
		answerJson(w, 200, map[string]any{
			"hash":      "abc",
			"alliances": []any{map[string]any{"id": "north", "name": "North", "color": "#123456"}},
			"phases": []any{map[string]any{"id": "one", "name": "First part"},
				map[string]any{"id": "two", "name": "Second part"}},
			"foulTypes": []any{map[string]any{"id": "bad", "name": "Bad foul"}},
			"elements": []any{map[string]any{"id": "things", "name": "Things"},
				map[string]any{"id": "level", "name": "Level", "options": []any{map[string]any{"id": "hi", "name": "High"}}}},
		})
	case "/api/v1/match":
		answerJson(w, 200, map[string]any{
			"state": fms.state, "phaseId": fms.phase, "phaseRemainingSec": 12, "drivesObs": true,
			"match": map[string]any{"id": fms.match, "longName": "Practice 3", "teams": map[string]any{"north": []int{5951, 0}}},
			"score": map[string]any{"gameHash": "abc",
				"alliances": map[string]any{"north": map[string]any{"score": fms.score}}},
			"robots": []any{map[string]any{"station": "R1", "team": 5951, "connected": !fms.lost, "battery": 12.5}},
		})
	case "/api/v1/events":
		var since struct{ Since uint64 }
		_ = json.Unmarshal([]byte(`{"since":`+r.URL.Query().Get("since")+`}`), &since)
		events := []any{}
		for i, event := range fms.events {
			if uint64(i+1) > since.Since {
				events = append(events, event)
			}
		}
		answerJson(w, 200, map[string]any{"events": events, "lastSeq": len(fms.events)})
	case "/api/v1/match_logs":
		fms.asked = append(fms.asked, r.URL.Query().Get("from")+" "+r.URL.Query().Get("to"))
		if fms.logs == nil {
			http.NotFound(w, r)
			return
		}
		answerJson(w, 200, map[string]any{"brownoutRiskVolts": 7, "logs": fms.logs})
	case "/api/v1/practice/runs":
		answerJson(w, 200, map[string]any{"runs": fms.runs})
	case "/api/v1/cameras":
		_ = json.NewDecoder(r.Body).Decode(&fms.report)
		w.WriteHeader(http.StatusNoContent)
	default:
		if fms.robot != nil {
			fms.robot.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

// whileWritten does something at the first part of an answer, when the file it comes from is open.
type whileWritten struct {
	*httptest.ResponseRecorder
	once sync.Once
	do   func()
}

func (writer *whileWritten) Write(data []byte) (int, error) {
	writer.once.Do(writer.do)
	return writer.ResponseRecorder.Write(data)
}

// Windows is where this could fail: it deletes no file that is open in the ordinary way.
func TestAFilmIsDeletedWhileAPageReadsIt(t *testing.T) {
	folder := t.TempDir()
	recorder, clock := newTestRecorder(t, folder, 0)
	camera := plugIn(t, recorder, clock, "pi")
	camera.send(20)
	recording, err := recorder.StartByHand("Driver practice")
	require.NoError(t, err)
	camera.send(20)
	require.NoError(t, recorder.StopByHand())
	recorder.finishing.Wait()
	film := recorder.List().Recordings[0].Cameras[0].File
	r := httptest.NewRequest("GET", film, nil)
	var deleted error
	answer := &whileWritten{ResponseRecorder: httptest.NewRecorder(), do: func() { deleted = recorder.Delete(recording.Id) }}
	recorder.ServeHTTP(answer, r)
	require.NoError(t, deleted)
	assert.Equal(t, 200, answer.Code)
	assert.NotZero(t, answer.Body.Len(), "who watches it sees it to its end")
	assert.NoDirExists(t, filepath.Join(folder, recording.Id))
}

// The live stream program has no token of its own. The server's time limits are for short answers, not for this one.
func TestEventsArePassedOnWithTheToken(t *testing.T) {
	more := make(chan string)
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		assert.Equal(t, "/api/v1/events/stream?types=match", r.URL.String())
		_ = http.NewResponseController(w).Flush()
		for text := range more {
			_, _ = io.WriteString(w, text)
			_ = http.NewResponseController(w).Flush()
		}
	}))
	defer fms.Close()
	recorder, _ := newTestRecorder(t, t.TempDir(), 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Fms, err = NewFmsFollower(fms.URL, "secret", receiver, recorder, true)
	require.NoError(t, err)
	server := httptest.NewUnstartedServer(receiver)
	server.Config.ReadTimeout, server.Config.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	server.Start()
	defer server.Close()

	response, err := http.Get(server.URL + "/fms/events")
	require.NoError(t, err)
	defer response.Body.Close()
	for _, text := range []string{"data: one\n", "data: two\n"} {
		time.Sleep(500 * time.Millisecond)
		more <- text
		data := make([]byte, len(text))
		_, err = io.ReadFull(response.Body, data)
		require.NoError(t, err)
		assert.Equal(t, text, string(data))
	}
	close(more)

	receiver.Fms.token = "wrong"
	refused, err := http.Get(server.URL + "/fms/events")
	require.NoError(t, err)
	defer refused.Body.Close()
	assert.Equal(t, http.StatusBadGateway, refused.StatusCode)
	receiver.Viewers, err = ParseViewers("10.0.100.5")
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodGet, "http://10.0.100.20:8791/fms/events", nil)
	request.RemoteAddr = "10.0.100.5:5000"
	answer := httptest.NewRecorder()
	receiver.ServeHTTP(answer, request)
	assert.Equal(t, http.StatusForbidden, answer.Code)
}

func scoreChange(element, op string, value any) map[string]any {
	return map[string]any{"type": "score.changed",
		"data": map[string]any{"alliance": "north", "element": element, "op": op, "value": value}}
}

func TestMatchesAreRecorded(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.feeds["pi"] = &feed{Name: "pi", Live: true, From: "10.0.100.207"}
	fms := &pretendFms{clock: clock, state: "pre_match", match: 7, ahead: 42 * time.Second}
	server := httptest.NewServer(fms)
	defer server.Close()
	follower, err := NewFmsFollower(server.URL, "", receiver, recorder, true)
	require.NoError(t, err)
	follower.now = clock.now
	ask := func() {
		require.NoError(t, follower.ask(context.Background()))
		recorder.mutex.Lock()
		recorder.tick(clock.now())
		recorder.mutex.Unlock()
	}
	camera := plugIn(t, recorder, clock, "pi")
	ask()
	assert.Equal(t, "Before the match", follower.State().State)

	// A start that is called off leaves nothing behind.
	fms.happen("countdown", "", map[string]any{"type": "match.countdown"})
	ask()
	assert.True(t, follower.State().Recording)
	camera.send(5)
	fms.happen("pre_match", "", map[string]any{"type": "match.countdown_cancelled"})
	ask()
	assert.Empty(t, recorder.List().Recordings)

	clock.add(5 * time.Second)
	fms.happen("countdown", "")
	ask()
	camera.send(5)
	fms.happen("in_match", "one",
		map[string]any{"type": "match.phase_changed", "data": map[string]any{"phase": "one"}})
	ask()
	state := follower.State()
	assert.Equal(t, []any{true, "Practice 3", "First part", true, 12, true},
		[]any{state.Connected, state.Match, state.State, state.Running, state.SecondsLeft, state.DrivesObs})
	assert.Equal(t, 5951, state.Robots[0].Team)
	camera.send(10)
	fms.happen("in_match", "one", scoreChange("things", "increment", nil), scoreChange("things", "increment", 2),
		scoreChange("level", "set", "hi"), scoreChange("foul", "add", "bad"), scoreChange("foul", "remove", 4),
		scoreChange("bypassed", "set", true),
		map[string]any{"type": "match.marked", "data": map[string]any{"by": "North side"}})
	fms.score = 9
	ask()
	fms.lost = true
	camera.send(5)
	ask()
	fms.lost = false
	camera.send(5)
	ask()
	fms.happen("post_match", "", map[string]any{"type": "match.ended"})
	ask()
	camera.send(5)
	clock.add(recordAfterEnd / 2)
	ask()
	assert.True(t, recorder.Recording())
	clock.add(recordAfterEnd)
	ask()
	assert.False(t, recorder.Recording())
	recorder.finishing.Wait()
	ask()
	assert.False(t, recorder.Recording(), "a match that is over is not recorded again")
	fms.happen("pre_match", "", map[string]any{"type": "match.committed",
		"data": map[string]any{"id": 7, "scores": map[string]any{"north": 11}}})
	ask()

	require.Len(t, recorder.List().Recordings, 1)
	recording := recorder.List().Recordings[0]
	assert.Equal(t, KindMatch, recording.Kind)
	assert.Equal(t, 7, recording.MatchId)
	assert.Equal(t, []RecordedAlliance{{Id: "north", Name: "North", Color: "#123456", Teams: []int{5951}, Score: 11}},
		recording.Alliances)
	assert.Equal(t, []Mark{
		{At: 0.99, Kind: "marked", Text: "Marked by North side"}, // Before the button was pressed.
		{At: 3.33, Kind: "phase", Text: "First part"}, {At: 3.99, Kind: "score", Text: "North: Things +3"},
		{At: 3.99, Kind: "score", Text: "North: Level: High"}, {At: 3.99, Kind: "foul", Text: "North: Bad foul"},
		{At: 4.32, Kind: "robot", Text: "5951 lost its connection"},
		{At: 4.65, Kind: "robot", Text: "5951 is connected again"}, {At: 4.65, Kind: "end", Text: "End"},
	}, recording.Marks)
	assert.Empty(t, recording.Cameras[0].Problem)

	clock.add(reportEvery)
	ask()
	assert.Equal(t, "pi", decodeCameras(t, fms.report.Cameras)[0].Name)
	assert.Equal(t, []string{"pi"}, fms.report.Recordings[0].Cameras)
	assert.InDelta(t, 42, fms.report.ClockAhead, 0.2)
	assert.Equal(t, 1, fms.report.Recordings[0].Fouls)
}

func decodeCameras(t *testing.T, data json.RawMessage) (cameras []feed) {
	require.NoError(t, json.Unmarshal(data, &cameras))
	return cameras
}

func TestTheFmsIsAway(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	fms := &pretendFms{clock: clock, state: "in_match", phase: "two", match: 3, token: "secret"}
	server := httptest.NewServer(fms)
	follower, err := NewFmsFollower(server.URL, "", receiver, recorder, true)
	require.NoError(t, err)
	follower.now = clock.now
	ask := func() {
		if err := follower.ask(context.Background()); err != nil {
			follower.lost(err)
		}
	}
	ask()
	assert.False(t, follower.State().Connected)
	assert.Contains(t, follower.State().Problem, "API token")

	// Started in the middle of a match, it records the rest.
	follower.token = "secret"
	camera := plugIn(t, recorder, clock, "pi")
	ask()
	assert.True(t, follower.State().Connected)
	assert.True(t, recorder.Recording())
	camera.send(30)
	server.Close()
	clock.add(time.Second)
	ask()
	assert.True(t, follower.State().Connected, "one answer that did not come is nothing yet")
	clock.add(time.Minute)
	ask()
	assert.False(t, follower.State().Connected)
	assert.Contains(t, follower.State().Problem, "does not answer at")
	recorder.mutex.Lock()
	recorder.tick(clock.now())
	assert.Len(t, recorder.sessions, 1)
	clock.add(recordWithoutFms)
	recorder.tick(clock.now())
	assert.Empty(t, recorder.sessions)
	recorder.mutex.Unlock()

	for _, address := range []string{"", "ftp://x", "http://"} {
		_, err := NewFmsFollower(address, "", receiver, recorder, true)
		assert.Error(t, err, address)
	}
	follower, err = NewFmsFollower("10.0.100.5", "", receiver, recorder, true)
	require.NoError(t, err)
	assert.Equal(t, "http://10.0.100.5:8080", follower.State().Address)
}
