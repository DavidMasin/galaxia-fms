// A stand-in for OBS: an obs-websocket 5 server that keeps a recording, a stream, scenes and a profile parameter.

package obs

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRequest struct {
	Type string
	Data map[string]any
}

type fakeObs struct {
	t        *testing.T
	server   *httptest.Server
	password string

	lock        sync.Mutex
	conns       []*websocket.Conn
	requests    []fakeRequest
	recording   bool
	startsAt    time.Time // When a recording that was asked for begins; OBS answers before that.
	streaming   bool
	scene       string
	scenes      []string
	fileFormat  string
	files       []string // The file name format each recording was started with.
	notReady    int      // How many requests to refuse first, as while OBS starts.
	startErrors int      // How many StartRecord requests to refuse as "output running" first.
}

func newFakeObs(t *testing.T, password string) *fakeObs {
	fake := &fakeObs{
		t: t, password: password, scene: "Idle", scenes: []string{"Idle", "Pre-match", "Match", "Results"},
		fileFormat: "%CCYY-%MM-%DD %hh-%mm-%ss",
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(func() {
		fake.dropConnections()
		fake.server.Close()
	})
	return fake
}

func (fake *fakeObs) address() string {
	return strings.TrimPrefix(fake.server.URL, "http://")
}

func (fake *fakeObs) dropConnections() {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	for _, conn := range fake.conns {
		conn.Close()
	}
	fake.conns = nil
}

func (fake *fakeObs) requestTypes() []string {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	var types []string
	for _, request := range fake.requests {
		if !strings.HasPrefix(request.Type, "Get") {
			types = append(types, request.Type)
		}
	}
	return types
}

func (fake *fakeObs) state() (recording, streaming bool, scene, fileFormat string, files []string) {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	fake.begin(time.Now())
	return fake.recording, fake.streaming, fake.scene, fake.fileFormat, append([]string{}, fake.files...)
}

// begin starts a recording that was asked for a moment ago. Like OBS, it reads the file name format only now, not when
// it was asked.
func (fake *fakeObs) begin(now time.Time) {
	if !fake.startsAt.IsZero() && !now.Before(fake.startsAt) {
		fake.startsAt, fake.recording = time.Time{}, true
		fake.files = append(fake.files, fake.fileFormat)
	}
}

func (fake *fakeObs) setRecording(recording bool) {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	fake.recording = recording
}

func (fake *fakeObs) serve(w http.ResponseWriter, r *http.Request) {
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	fake.lock.Lock()
	fake.conns = append(fake.conns, conn)
	fake.lock.Unlock()
	var writeLock sync.Mutex
	send := func(op int, data any) {
		encoded, _ := json.Marshal(data)
		writeLock.Lock()
		defer writeLock.Unlock()
		conn.WriteJSON(message{Op: op, Data: encoded})
	}

	hello := map[string]any{"obsWebSocketVersion": "5.7.6", "rpcVersion": 1}
	const salt, challenge = "c2FsdA==", "Y2hhbGxlbmdl"
	if fake.password != "" {
		hello["authentication"] = map[string]string{"salt": salt, "challenge": challenge}
	}
	send(opHello, hello)
	var identify message
	if conn.ReadJSON(&identify) != nil {
		return
	}
	var identifyData struct {
		Authentication string `json:"authentication"`
	}
	json.Unmarshal(identify.Data, &identifyData)
	if fake.password != "" && identifyData.Authentication != authenticationString(fake.password, salt, challenge) {
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(closeAuthenticationFailed, "nope"))
		conn.Close()
		return
	}
	send(opIdentified, map[string]any{"negotiatedRpcVersion": 1})

	for {
		var received message
		if conn.ReadJSON(&received) != nil {
			return
		}
		var request struct {
			RequestType string         `json:"requestType"`
			RequestId   string         `json:"requestId"`
			RequestData map[string]any `json:"requestData"`
		}
		json.Unmarshal(received.Data, &request)
		responseData, code, events := fake.handle(request.RequestType, request.RequestData)
		status := map[string]any{"result": code == 100, "code": code}
		if code != 100 {
			status["comment"] = fmt.Sprintf("refused with %d", code)
		}
		send(opRequestResponse, map[string]any{
			"requestType": request.RequestType, "requestId": request.RequestId, "requestStatus": status,
			"responseData": responseData,
		})
		for _, event := range events {
			send(opEvent, event)
		}
	}
}

func outputEvent(eventType string, active bool, state, path string) map[string]any {
	data := map[string]any{"outputActive": active, "outputState": state}
	if path != "" {
		data["outputPath"] = path
	}
	return map[string]any{"eventType": eventType, "eventIntent": subscribeOutputs, "eventData": data}
}

func (fake *fakeObs) handle(requestType string, data map[string]any) (any, int, []any) {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	fake.requests = append(fake.requests, fakeRequest{Type: requestType, Data: data})
	fake.begin(time.Now())
	if fake.notReady > 0 {
		fake.notReady--
		return nil, notReady, nil
	}
	switch requestType {
	case "GetVersion":
		return map[string]any{"obsVersion": "31.1.2", "obsWebSocketVersion": "5.7.6"}, 100, nil
	case "GetRecordStatus":
		return map[string]any{"outputActive": fake.recording}, 100, nil
	case "GetStreamStatus":
		return map[string]any{"outputActive": fake.streaming}, 100, nil
	case "GetCurrentProgramScene":
		return map[string]any{"currentProgramSceneName": fake.scene, "sceneName": fake.scene}, 100, nil
	case "GetSceneList":
		var scenes []map[string]any
		for i := len(fake.scenes) - 1; i >= 0; i-- {
			scenes = append(scenes, map[string]any{"sceneName": fake.scenes[i], "sceneIndex": len(fake.scenes) - 1 - i})
		}
		return map[string]any{"scenes": scenes}, 100, nil
	case "SetCurrentProgramScene":
		name, _ := data["sceneName"].(string)
		for _, scene := range fake.scenes {
			if scene == name {
				fake.scene = name
				return nil, 100, []any{map[string]any{
					"eventType": "CurrentProgramSceneChanged", "eventData": map[string]any{"sceneName": name},
				}}
			}
		}
		return nil, 600, nil // ResourceNotFound
	case "GetProfileParameter":
		return map[string]any{"parameterValue": fake.fileFormat}, 100, nil
	case "SetProfileParameter":
		fake.fileFormat, _ = data["parameterValue"].(string)
		return nil, 100, nil
	case "StartRecord":
		if fake.recording || !fake.startsAt.IsZero() {
			return nil, codeOutputRunning, nil
		}
		if fake.startErrors > 0 {
			fake.startErrors--
			return nil, codeOutputRunning, nil
		}
		fake.startsAt = time.Now().Add(30 * time.Millisecond)
		return nil, 100, []any{outputEvent("RecordStateChanged", true, "OBS_WEBSOCKET_OUTPUT_STARTED", "")}
	case "StopRecord":
		fake.begin(fake.startsAt)
		if !fake.recording {
			return nil, 501, nil // OutputNotRunning
		}
		fake.recording = false
		path := fmt.Sprintf("C:/Videos/recording-%d.mkv", len(fake.files))
		return map[string]any{"outputPath": path}, 100,
			[]any{outputEvent("RecordStateChanged", false, "OBS_WEBSOCKET_OUTPUT_STOPPED", path)}
	case "StartStream":
		fake.streaming = true
		return nil, 100, []any{outputEvent("StreamStateChanged", true, "OBS_WEBSOCKET_OUTPUT_STARTED", "")}
	case "StopStream":
		fake.streaming = false
		return nil, 100, []any{outputEvent("StreamStateChanged", false, "OBS_WEBSOCKET_OUTPUT_STOPPED", "")}
	}
	return nil, 204, nil // UnknownRequestType
}
