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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// anEnable is a log of a robot that was enabled at 60 seconds, for 12, with an arm that moved at 65.
func anEnable(clock time.Time) []byte {
	data := []byte("WPILOG\x00\x01\x00\x00\x00\x00")
	record := func(id uint32, at float64, payload []byte) {
		data = append(data, 0x7f)
		data = binary.LittleEndian.AppendUint32(data, id)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(payload)))
		data = binary.LittleEndian.AppendUint64(data, uint64(at*1e6))
		data = append(data, payload...)
	}
	for i, one := range [][2]string{{"systemTime", "int64"}, {"DS:enabled", "boolean"}, {"/Robot/Arm", "double"}} {
		start := append([]byte{0}, binary.LittleEndian.AppendUint32(nil, uint32(i+1))...)
		for _, text := range []string{one[0], one[1], ""} {
			start = append(binary.LittleEndian.AppendUint32(start, uint32(len(text))), text...)
		}
		record(0, 1, start)
	}
	record(1, 50, binary.LittleEndian.AppendUint64(nil, uint64(clock.UnixMicro())))
	record(3, 55, make([]byte, 8))
	record(2, 60, []byte{1})
	record(3, 65, binary.LittleEndian.AppendUint64(nil, 0x3ff0000000000000)) // 1.0
	record(2, 72, []byte{0})
	record(3, 90, make([]byte, 8))
	return data
}

func openLogServer(t *testing.T) (*Receiver, *httptest.Server, time.Time) {
	started := time.Date(2027, 1, 5, 17, 0, 0, 0, time.UTC)
	folder := t.TempDir()
	id := "2027-01-05 17-00-00 Robot enabled"
	place := filepath.Join(folder, "recordings", id)
	require.NoError(t, os.MkdirAll(place, 0o755))
	recording := Recording{Id: id, Kind: KindEnable, Match: "Robot enabled", Started: started, Seconds: 20, RobotData: true,
		Robots: []string{"20270105-170003"}, Cameras: []*RecordedCamera{{Name: "tent", File: "/recordings/x/tent.mp4", Seconds: 20}},
		Marks: []Mark{{At: 3.4, Kind: "phase", Text: "Driving"}, {At: 15.6, Kind: "phase", Text: "Disabled"}}}
	values := robotValues{Recordings: []keptRobot{{Id: "20270105-170003", StartsAt: 2.9,
		About:  json.RawMessage(`{"seconds": 12.1, "modes": [{"mode": "teleop", "at": 0.1}, {"mode": "disabled", "at": 12.1}]}`),
		Series: []keptSeries{{Name: "/Robot/Arm", Kind: "number"}}}}}
	for name, what := range map[string]any{recordingFile: recording, robotValuesFile: values} {
		data, err := json.Marshal(what)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(place, name), data, 0o644))
	}
	receiver, err := NewReceiver(filepath.Join(folder, "pictures"))
	require.NoError(t, err)
	receiver.Recorder, err = NewRecorder(filepath.Join(folder, "recordings"), 0)
	require.NoError(t, err)
	server := httptest.NewServer(receiver)
	t.Cleanup(server.Close)
	return receiver, server, started
}

func askJson(t *testing.T, method, address, kind string, body io.Reader) (int, map[string]any) {
	request, err := http.NewRequest(method, address, body)
	require.NoError(t, err)
	request.Header.Set("Content-Type", kind)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	var answer map[string]any
	_ = json.NewDecoder(response.Body).Decode(&answer)
	return response.StatusCode, answer
}

func TestOpenALog(t *testing.T) {
	_, server, started := openLogServer(t)
	file := anEnable(started.Add(-6 * time.Second)) // Enabled at 17:00:04 by its clock, which is a second ahead.
	open := server.URL + "/recordings/open/"
	code, looked := askJson(t, "POST", open+"look?name=a.wpilog", fileType, bytes.NewReader(file))
	require.Equal(t, 200, code, looked)
	enable := looked["enables"].([]any)[0].(map[string]any)
	film := enable["film"].(map[string]any)
	assert.Equal(t, "sure", film["sure"])
	assert.Equal(t, 3.4, film["starts_at"])

	code, read := askJson(t, "POST", open+looked["key"].(string)+"/read?enable=0", fileType, bytes.NewReader(file))
	require.Equal(t, 200, code, read)
	film = read["film"].(map[string]any)
	assert.Equal(t, 3.0, film["starts_at"], "what the robot said is more exact than the marks")
	assert.Equal(t, 0.1, film["within"])

	address := server.URL + read["values"].(string)
	code, values := askJson(t, "GET", address, "", nil)
	require.Equal(t, 200, code)
	robot := values["recordings"].([]any)[0].(map[string]any)
	starts := robot["starts_at"].(float64)
	arm := robot["series"].([]any)[0].(map[string]any)
	assert.Equal(t, "/Robot/Arm", arm["name"])
	assert.InDelta(t, 8, starts+arm["times"].([]any)[1].(float64), 0.001, "5 seconds after the enable")
	mode := robot["about"].(map[string]any)["modes"].([]any)[0].(map[string]any)
	assert.InDelta(t, 3, starts+mode["at"].(float64), 0.001)

	code, one := askJson(t, "GET", strings.TrimSuffix(address, robotValuesFile)+"value?robot=log&name=DS:enabled", "", nil)
	assert.Equal(t, 200, code)
	assert.Equal(t, []any{true, false}, one["values"])
	code, _ = askJson(t, "GET", strings.TrimSuffix(address, robotValuesFile)+"value?name=no", "", nil)
	assert.Equal(t, 404, code)

	code, read = askJson(t, "POST", open+looked["key"].(string)+"/read?enable=0&recording=none", fileType, bytes.NewReader(file))
	require.Equal(t, 200, code)
	assert.Nil(t, read["film"])
	_, values = askJson(t, "GET", address, "", nil)
	assert.Equal(t, 18.0, values["seconds"])

	for path, wanted := range map[string]int{"gone/read?enable=0": 404, looked["key"].(string) + "/read?enable=1": 404,
		looked["key"].(string) + "/read?enable=-1": 404, "look": 400, "other": 404} {
		code, answer := askJson(t, "POST", open+path, fileType, strings.NewReader("no log"))
		assert.Equal(t, wanted, code, path)
		assert.NotEmpty(t, answer["error"], path)
	}
	code, _ = askJson(t, "POST", open+"look", "text/plain", bytes.NewReader(file))
	assert.Equal(t, 415, code, "another site's page can send this type")

	// Only the last ones stay in memory.
	for range mostOpenLogs {
		_, _ = askJson(t, "POST", open+"look", fileType, bytes.NewReader(file))
	}
	code, _ = askJson(t, "GET", address, "", nil)
	assert.Equal(t, 404, code)
}

// A file that breaks off on the way, as when its drive is pulled out, is not taken for a whole one.
func TestALogThatDoesNotArrive(t *testing.T) {
	_, server, started := openLogServer(t)
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write(anEnable(started))
		_ = writer.CloseWithError(io.ErrUnexpectedEOF)
	}()
	request, _ := http.NewRequest("POST", server.URL+"/recordings/open/look", reader)
	request.Header.Set("Content-Type", fileType)
	response, err := http.DefaultClient.Do(request)
	if err == nil {
		defer response.Body.Close()
		assert.Equal(t, 400, response.StatusCode)
	}
}

func TestSaveTheLogOfARecordingAndShowItsFolder(t *testing.T) {
	receiver, server, _ := openLogServer(t)
	recorder := receiver.Recorder
	recording := server.URL + "/recordings/2027-01-05%2017-00-00%20Robot%20enabled/"
	code, _ := askJson(t, "GET", recording+"log.wpilog", "", nil)
	assert.Equal(t, 502, code, "there is no FMS")

	own := false
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/api/v1/robot/recordings/20270105-170003/own.wpilog" && own:
			_, _ = w.Write([]byte("WPILOG own"))
		case r.URL.Path == "/api/v1/robot/recordings/20270105-170003/log.wpilog":
			_, _ = w.Write([]byte("WPILOG field"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fms.Close()
	_, err := NewFmsFollower(fms.URL, "token", receiver, recorder, false)
	require.NoError(t, err)
	get := func(query string) (int, string, string) {
		response, err := http.Get(recording + "log.wpilog" + query)
		require.NoError(t, err)
		defer response.Body.Close()
		data, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(data), response.Header.Get("Content-Disposition")
	}
	code, text, name := get("")
	assert.Equal(t, 200, code)
	assert.Equal(t, "WPILOG field", text)
	assert.Equal(t, `attachment; filename="robot-20270105-170003.wpilog"`, name)
	own = true
	_, text, _ = get("?robot=20270105-170003")
	assert.Equal(t, "WPILOG own", text)
	code, _, _ = get("?robot=../../secret")
	assert.Equal(t, 404, code)

	var shown []string
	before := showFolder
	showFolder = func(path string) error { shown = append(shown, filepath.Base(path)); return nil }
	defer func() { showFolder = before }()
	code, _ = askJson(t, "POST", recording+"folder", "application/json", strings.NewReader("{}"))
	assert.Equal(t, 200, code)
	code, _ = askJson(t, "POST", server.URL+"/recordings/..%2F..%2Fetc/folder", "application/json", strings.NewReader("{}"))
	assert.Equal(t, 404, code)
	code, _ = askJson(t, "POST", recording+"folder", "text/plain", strings.NewReader("{}"))
	assert.Equal(t, 415, code)
	assert.Equal(t, []string{"2027-01-05 17-00-00 Robot enabled"}, shown)
}

// Others may be let in to look at the cameras, and never at a log.
func TestLogsStayOnThisComputer(t *testing.T) {
	receiver, _, started := openLogServer(t)
	for _, path := range []string{"open", "open/look", "open/a-0/robot.json", "2027-01-05 17-00-00 Robot enabled/log.wpilog"} {
		for _, method := range []string{"GET", "POST"} {
			request := httptest.NewRequestWithContext(context.Background(), method, "/", bytes.NewReader(anEnable(started)))
			request.URL.Path = "/recordings/" + path
			request.RemoteAddr = "10.0.100.7:5000"
			request.Header.Set("Content-Type", fileType)
			answer := httptest.NewRecorder()
			receiver.Recorder.ServeHTTP(answer, request)
			assert.Equal(t, 403, answer.Code, path)
		}
	}
}
