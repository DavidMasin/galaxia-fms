package camera

import (
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// putRecording writes a finished recording into the folder, as the recorder would have.
func putRecording(t *testing.T, folder string, recording Recording, robot string) {
	at := filepath.Join(folder, recording.Id)
	require.NoError(t, os.MkdirAll(at, 0o755))
	data, err := json.Marshal(recording)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(at, recordingFile), data, 0o644))
	if robot != "" {
		require.NoError(t, os.WriteFile(filepath.Join(at, robotValuesFile), []byte(robot), 0o644))
	}
}

func askLibrary(recorder *Recorder, method, path string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	recorder.ServeHTTP(answer, httptest.NewRequest(method, "http://localhost:8791/recordings/"+path, nil))
	return answer
}

type libraryAnswer struct {
	Version    string           `json:"version"`
	FreeBytes  *uint64          `json:"free_bytes"`
	Recordings []map[string]any `json:"recordings"`
}

func readLibrary(t *testing.T, recorder *Recorder) libraryAnswer {
	answer := askLibrary(recorder, "GET", "library.json")
	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	var list libraryAnswer
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &list))
	return list
}

const robotOfTwo = `{"clock_unknown": false, "recordings": [
	{"id": "a", "about": {"code": {"version": "1a2b3c4d", "branch": "arm"}, "alerts": [{"text": "x"}], "batteryLow": 9.5}, "series": []},
	{"id": "b", "about": {"code": null, "alerts": [{"text": "x"}, {"text": "y"}], "batteryLow": 8.25}, "series": []}]}`

func TestLibraryTellsWhatTheRobotSaid(t *testing.T) {
	folder := t.TempDir()
	midnight := time.Date(2026, 12, 30, 1, 30, 0, 0, time.Local)
	putRecording(t, folder, Recording{Id: "2026-12-29 20-00-00 First", Kind: KindMatch, Match: "First",
		Started: time.Date(2026, 12, 29, 20, 0, 0, 0, time.Local), Seconds: 30,
		Alliances: []RecordedAlliance{{Teams: []int{5987}}, {Teams: []int{1, 2}}}, Marks: []Mark{{At: 1, Text: "Start"}},
		Run: &RecordedRun{Id: 4, Part: "Auto", Marks: []float64{1}}}, "")
	putRecording(t, folder, Recording{Id: "2026-12-30 01-30-00 Second", Kind: KindEnable, Match: "Second", Started: midnight,
		Seconds: 12, RobotData: true, Cameras: []*RecordedCamera{{Name: "tent", File: "/recordings/x/tent.mp4", Bytes: 7, Seconds: 12},
			{Name: "gate", Bytes: 5}}}, robotOfTwo)
	recorder, _ := newTestRecorder(t, folder, 0)
	var second map[string]any
	require.Eventually(t, func() bool {
		second = readLibrary(t, recorder).Recordings[0]
		return second["code"] != nil
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "2026-12-29", second["day"], "an evening goes on after midnight")
	assert.Equal(t, map[string]any{"project": "", "version": "1a2b3c4d", "branch": "arm", "changed": false}, second["code"])
	assert.EqualValues(t, 3, second["alerts"])
	assert.EqualValues(t, 8.25, second["battery_low"])
	assert.EqualValues(t, 12, second["bytes"])
	assert.Equal(t, true, second["film"])

	list := readLibrary(t, recorder)
	first := list.Recordings[1]
	assert.Equal(t, "2026-12-29", first["day"])
	assert.Equal(t, []any{5987.0, 1.0, 2.0}, first["teams"])
	assert.Equal(t, false, first["film"])
	assert.NotContains(t, first, "marks")
	assert.NotContains(t, first, "alliances")
	assert.EqualValues(t, 4, first["run"].(map[string]any)["id"])
	assert.NotNil(t, list.FreeBytes)
	assert.Len(t, recorder.List().Recordings[1].Marks, 1, "the list itself loses nothing")
	assert.Len(t, recorder.List().Recordings[1].Run.Marks, 1)

	// What is known is not sent again, until something changes.
	assert.Equal(t, http.StatusNoContent, askLibrary(recorder, "GET", "library.json?known="+list.Version).Code)
	require.NoError(t, recorder.Keep("2026-12-30 01-30-00 Second", true))
	assert.Equal(t, http.StatusOK, askLibrary(recorder, "GET", "library.json?known="+list.Version).Code)

	// The next start does not read the large files again.
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(folder, libraryFile))
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	again, _ := newTestRecorder(t, folder, 0)
	assert.NotNil(t, readLibrary(t, again).Recordings[0]["code"])
}

func TestLibraryIsNotSentAgainWhileSomethingIsRecorded(t *testing.T) {
	folder := t.TempDir()
	putRecording(t, folder, Recording{Id: "one", Kind: KindHand, Seconds: 3}, "")
	recorder, _ := newTestRecorder(t, folder, 0)
	started := time.Now().Add(-time.Minute)
	recorder.mutex.Lock()
	recorder.list = append(recorder.list, &Recording{Id: "two", Kind: KindEnable, Started: started, GoingOn: true})
	recorder.mutex.Unlock()
	list := readLibrary(t, recorder)
	time.Sleep(5 * time.Millisecond)
	assert.Equal(t, http.StatusNoContent, askLibrary(recorder, "GET", "library.json?known="+list.Version).Code)
	recorder.mutex.Lock()
	recorder.list = recorder.list[:1]
	recorder.freeBytes = 12345
	recorder.mutex.Unlock()
	next := readLibrary(t, recorder)
	assert.NotEqual(t, list.Version, next.Version)
	assert.Len(t, next.Recordings, 1)
	assert.EqualValues(t, 12345, *next.FreeBytes)
}

func TestLibraryPages(t *testing.T) {
	folder := t.TempDir()
	putRecording(t, folder, Recording{Id: "one", Kind: KindHand, Seconds: 3}, "")
	recorder, _ := newTestRecorder(t, folder, 0)
	for _, page := range []string{"library", "library.js", "library.css"} {
		assert.Equal(t, http.StatusOK, askLibrary(recorder, "HEAD", page).Code, page)
	}
}

func BenchmarkLibraryOfAThousand(b *testing.B) {
	recorder, err := NewRecorder(b.TempDir(), 0)
	if err != nil {
		b.Fatal(err)
	}
	defer recorder.Close()
	for i := range 1000 {
		recording := &Recording{Id: fmt.Sprint(i), Kind: KindEnable, Match: "Robot enabled", Started: time.Now(), Seconds: 40}
		for j := range 40 {
			recording.Marks = append(recording.Marks, Mark{At: float64(j), Kind: "phase", Text: "Something happened"})
		}
		for _, name := range []string{"tent", "gate", "corner"} {
			recording.Cameras = append(recording.Cameras, &RecordedCamera{Name: name, File: "/recordings/x/" + name + ".mp4"})
		}
		recorder.list = append(recorder.list, recording)
	}
	version := ""
	for b.Loop() {
		if _, version, err = recorder.libraryList(version); err != nil {
			b.Fatal(err)
		}
	}
}
