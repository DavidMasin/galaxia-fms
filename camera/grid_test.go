package camera

import (
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestTheGridsFilmsComeInPieces(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	folder := t.TempDir()
	const id, size = "2026-12-29 20-14-03 Robot enabled", filmPiece + 1000
	require.NoError(t, os.Mkdir(filepath.Join(folder, id), 0o755))
	film := make([]byte, size)
	film[filmPiece] = 7
	require.NoError(t, os.WriteFile(filepath.Join(folder, id, "pi.mp4"), film, 0o644))
	about, _ := json.Marshal(Recording{Id: id, Kind: KindEnable, Seconds: 4,
		Cameras: []*RecordedCamera{{Name: "pi", File: "/recordings/x/pi.mp4", Seconds: 4}}})
	require.NoError(t, os.WriteFile(filepath.Join(folder, id, recordingFile), about, 0o644))
	receiver.Recorder, _ = newTestRecorder(t, folder, 0)
	receiver.Viewers = []netip.Prefix{netip.MustParsePrefix("10.0.100.8/32")}
	ask := func(from, target, part string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		if part != "" {
			r.Header.Set("Range", part)
		}
		answer := httptest.NewRecorder()
		receiver.ServeHTTP(answer, r)
		return answer
	}
	const here, path = "127.0.0.1", "/recordings/grid/film/2026-12-29%2020-14-03%20Robot%20enabled/"
	for _, test := range []struct {
		part, gives string
		length      int
	}{
		{"bytes=0-", "bytes 0-2097151/2098152", filmPiece},
		{"bytes=2097152-", "bytes 2097152-2098151/2098152", 1000},
		{"bytes=5-14", "bytes 5-14/2098152", 10},
		{"bytes=0-99999999", "bytes 0-2097151/2098152", filmPiece},
		{"bytes=-10", "bytes 2098142-2098151/2098152", 10}, // The end, which is short anyway.
	} {
		answer := ask(here, path+"pi.mp4", test.part)
		assert.Equal(t, http.StatusPartialContent, answer.Code, test.part)
		assert.Equal(t, test.gives, answer.Header().Get("Content-Range"), test.part)
		assert.Equal(t, test.length, answer.Body.Len(), test.part)
	}
	assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, ask(here, path+"pi.mp4", "bytes=9999999-").Code)
	for _, wrong := range []string{path + "door.mp4", path + "recording.json", "/recordings/grid/film/pi.mp4",
		"/recordings/grid/film/grid/film/pi.mp4", "/recordings/grid/tape/pi"} {
		assert.Equal(t, http.StatusNotFound, ask(here, wrong, "").Code, wrong)
	}
	for _, page := range []string{"/recordings/grid", "/recordings/grid.js", "/recordings/grid_strip.js"} {
		assert.Equal(t, http.StatusOK, ask(here, page, "").Code, page)
	}
	for _, page := range []string{"/recordings/grid", path + "pi.mp4", "/recordings/grid/tape/pi"} {
		assert.Equal(t, http.StatusForbidden, ask("10.0.100.8", page, "").Code, "a viewer sees what is now, not what was")
	}
}

func TestTheTapeOfTheLastSeconds(t *testing.T) {
	recorder, clock := newTestRecorder(t, t.TempDir(), 0)
	camera := plugIn(t, recorder, clock, "pi")
	camera.tape.times.newest(camera.tape.start) // As follow does.
	began := clock.now()
	camera.send(50)
	ask := func(target string) *httptest.ResponseRecorder {
		answer := httptest.NewRecorder()
		recorder.ServeHTTP(answer, httptest.NewRequest("GET", target, nil))
		return answer
	}
	whole := ask("/recordings/grid/tape/pi")
	require.Equal(t, http.StatusOK, whole.Code)
	wanted := append([]byte{}, camera.tape.start...)
	for _, piece := range camera.pieces[:50] {
		wanted = append(wanted, piece...)
	}
	assert.Equal(t, wanted, whole.Body.Bytes())
	zero, err := strconv.ParseInt(whole.Header().Get("X-Video-Zero"), 10, 64)
	require.NoError(t, err)
	assert.InDelta(t, began.UnixMilli(), zero, 150, "the video's first picture was taken when the camera began")

	clock.add(time.Second)
	assert.Less(t, ask("/recordings/grid/tape/pi?seconds=1").Body.Len(), len(wanted), "and not more than was asked for")
	clock.add(2 * time.Minute)
	assert.Equal(t, http.StatusNotFound, ask("/recordings/grid/tape/pi").Code, "the camera has been still since")
	assert.Equal(t, http.StatusNotFound, ask("/recordings/grid/tape/door").Code)
}
