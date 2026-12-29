package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Every change as a phone or the page makes it, with answers as docs/openapi.yaml says.
func TestBenchApi(t *testing.T) {
	web := setupTestWeb(t)
	startTestDevices(t, web)
	description := loadApiDescription(t)
	goal := connectGoal(t, web, "goal")
	require.Nil(t, web.arena.Devices.Approve("goal"))
	require.Nil(t, web.arena.Devices.AllowMotion())
	call := func(status int, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := web.request(method, "/api/v1/bench"+path, body, map[string]string{"Content-Type": "application/json"})
		assert.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		parts := strings.Split(path, "/")
		if len(parts) > 2 {
			if parts[2] = "{id}"; parts[1] == "outputs" {
				parts[2], parts[3] = "{device}", "{channel}"
			}
			if len(parts) > 4 && parts[3] == "results" {
				parts[4] = "{result}"
			}
		}
		description.check(t, method, "/api/v1/bench"+strings.Join(parts, "/"), recorder)
		return recorder
	}

	assert.Contains(t, call(200, "GET", "", "").Body.String(), `"topic":"/Galaxia/Field/goal/beam"`)
	call(409, "POST", "/outputs/goal/lamp", `{"value":true}`)
	call(400, "POST", "/outputs/goal/lamp/nothing_moves", `{}`)
	call(409, "POST", "/outputs/goal/gate/nothing_moves", `{"sure":true}`)
	call(200, "POST", "/outputs/goal/lamp/nothing_moves", `{"sure":true}`)
	call(200, "POST", "/outputs/goal/lamp", `{"value":true}`)
	assert.Equal(t, 1.0, *goal.Output("lamp").V)
	assert.Contains(t, call(200, "GET", "", "").Body.String(), `"byHand":true`)
	call(200, "POST", "/outputs/goal/lamp", `{"value":null}`)
	assert.Nil(t, goal.Output("lamp"))
	call(400, "POST", "/outputs/goal/lamp", `{"value":"purple"}`)
	call(404, "POST", "/outputs/goal/beam", `{"value":true}`)
	call(404, "POST", "/outputs/nobody/lamp", `{"value":true}`)
	assert.Contains(t, call(409, "POST", "/outputs/goal/gate", `{"value":true}`).Body.String(), "moves something")
	call(409, "POST", "/outputs/goal/gate/robot", `{"may":true}`)
	assert.Nil(t, goal.Output("gate"))
	assert.Contains(t, call(200, "POST", "/outputs/goal/lamp/robot", `{"may":true}`).Body.String(), `"robot":true`)
	call(400, "POST", "/outputs/goal/lamp/robot", `{}`)

	call(200, "POST", "/stopwatches", `{"name":"Laps","start":{"device":"goal","channel":"beam"},`+
		`"stop":{"device":"goal","channel":"beam"}}`)
	call(409, "POST", "/stopwatches", `{"name":"","start":{"device":"goal","channel":"beam"}}`)
	call(200, "POST", "/stopwatches/laps/clear", `{"last":true}`)
	call(409, "POST", "/stopwatches/none/clear", `{}`)
	call(200, "POST", "/zero", `{}`)
	call(200, "POST", "/robot", `{"on":true}`)
	call(400, "POST", "/robot", `{}`)
	call(200, "POST", "/robot", `{"on":false}`)
	call(200, "DELETE", "/stopwatches/laps", "")
	call(409, "DELETE", "/stopwatches/laps", "")

	call(200, "POST", "/trying", `{"text":"kP 0.2"}`)
	call(409, "POST", "/trying", `{"text":"`+strings.Repeat("x", 81)+`"}`)
	call(200, "POST", "/stopwatches", `{"name":"React","kind":"test","lamp":"goal/lamp","times":2,"pauseSec":0.5,`+
		`"stop":{"device":"goal","channel":"beam"}}`)
	call(409, "POST", "/stopwatches", `{"name":"Gate","kind":"test","lamp":"goal/gate","times":2,"pauseSec":0.5,`+
		`"stop":{"device":"goal","channel":"beam"}}`)
	call(400, "POST", "/measurements/react/test", `{}`)
	assert.Contains(t, call(200, "POST", "/measurements/react/test", `{"on":true}`).Body.String(), `"left":2`)
	call(409, "POST", "/measurements/react/test", `{"on":true}`)
	call(200, "POST", "/measurements/react/test", `{"on":false}`)
	call(409, "POST", "/measurements/none/test", `{"on":true}`)
	require.Nil(t, web.arena.Database.CreateBenchResult(&model.BenchResult{
		Profile: web.arena.Devices.Profile(), Measurement: "react", At: time.Now(), Value: 0.5, Trying: "=1+1",
	}))
	require.Nil(t, web.arena.Bench.SetDatabase(web.arena.Database))
	assert.Contains(t, call(200, "GET", "/measurements/react", "").Body.String(), `"value":0.5`)
	call(404, "GET", "/measurements/none", "")
	table := web.getHttpResponse("/api/v1/bench/measurements/react/results.csv")
	assert.Contains(t, table.Body.String(), ",0.5,0.0000,false,false,'=1+1,")
	call(200, "POST", "/measurements/react/results/1", `{"leftOut":true}`)
	call(400, "POST", "/measurements/react/results/x", `{"leftOut":true}`)
	call(409, "POST", "/measurements/react/results/9", `{"leftOut":true}`)
	call(200, "DELETE", "/measurements/react/results", "")
	history := web.request("GET", "/api/v1/bench/history?name=goal/beam", "", nil)
	assert.Equal(t, 200, history.Code)
	description.check(t, "GET", "/api/v1/bench/history", history)
	assert.Equal(t, 200, web.getHttpResponse("/programming/measurements/react").Code)

	recorder := web.request("POST", "/api/v1/bench/zero", "", map[string]string{"Content-Type": "text/plain"})
	assert.Equal(t, 415, recorder.Code)
	description.check(t, "POST", "/api/v1/bench/zero", recorder)

	page := web.getHttpResponse("/programming")
	assert.Equal(t, 200, page.Code)
	assert.Contains(t, page.Body.String(), "Nothing here stops a robot.")
}

// Reading is for who may watch; switching for who sets up the devices or puts code on the robot.
func TestWhoMayUseTheBench(t *testing.T) {
	web := setupTestWeb(t)
	startTestDevices(t, web)
	connectGoal(t, web, "goal")
	require.Nil(t, web.arena.Devices.Approve("goal"))
	addTestUsers(t, web, false)
	info := web.fieldInfo()
	info.OpenReading = false
	require.Nil(t, web.arena.Database.UpdateFieldInfo(info))
	changes := []struct {
		method, path string
		body         any
	}{
		{"POST", "/robot", fields{"on": false}},
		{"POST", "/outputs/goal/lamp", fields{"value": true}},
		{"POST", "/outputs/goal/lamp/robot", fields{"may": true}},
		{"POST", "/zero", fields{}},
		{"POST", "/stopwatches", fields{"name": "x"}},
		{"POST", "/stopwatches/x/clear", fields{}},
		{"DELETE", "/stopwatches/x", nil},
		{"POST", "/trying", fields{"text": "x"}},
		{"POST", "/measurements/x/test", fields{"on": true}},
		{"POST", "/measurements/x/results/1", fields{"leftOut": true}},
		{"DELETE", "/measurements/x/results", nil},
	}
	code, _ := web.callApi(t, "GET", "/api/v1/bench", "", nil)
	assert.Equal(t, 401, code)
	for _, role := range model.Roles {
		token := web.appLogin(t, personOf(role), "password-of-person")
		may := role.Can(model.PermDevices) || role.Can(model.PermRobotCode)
		if role == model.RoleTeam || role == model.RoleScorer || role == model.RoleReadOnly {
			assert.False(t, may, role)
		}
		code, _ = web.callApi(t, "GET", "/api/v1/bench", token, nil)
		assert.Equal(t, 200, code, role)
		// What the programmers try is for who may see the robot.
		code, _ = web.callApi(t, "GET", "/api/v1/bench/measurements/none", token, nil)
		sees := may || role.Can(model.PermRobot) && role != model.RoleTeam
		assert.Equal(t, map[bool]int{true: 404, false: 403}[sees], code, role)
		for _, change := range changes {
			code, _ = web.callApi(t, change.method, "/api/v1/bench"+change.path, token, change.body)
			assert.Equal(t, may, code != 403, "%s %s: %d", role, change.path, code)
		}
		code, _ = web.callApi(t, "POST", "/api/v1/bench/outputs/goal/lamp/nothing_moves", token, fields{"sure": false})
		assert.Equal(t, role.Can(model.PermDevices), code == 200, role)
	}
	for _, change := range changes {
		assert.Equal(t, 403, web.request(change.method, "/api/v1/bench"+change.path, "{}", map[string]string{
			"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Content-Type": "application/json",
		}).Code, "another site: "+change.path)
	}
}

func TestProgrammingPageFollows(t *testing.T) {
	web := setupTestWeb(t)
	startTestDevices(t, web)
	goal := connectGoal(t, web, "goal")
	require.Nil(t, web.arena.Devices.Approve("goal"))
	server, wsUrl := web.startTestServer()
	defer server.Close()
	dialled, _, err := gorillawebsocket.DefaultDialer.Dial(wsUrl+"/programming/websocket", nil)
	require.Nil(t, err)
	defer dialled.Close()
	conn := websocket.NewTestWebsocket(dialled)
	assert.Equal(t, map[string]any{"change": true, "devices": true, "results": true}, readWebsocketType(t, conn, "may"))
	readWebsocketType(t, conn, "bench")
	require.Nil(t, goal.SetInput("beam", 1))
	require.Eventually(t, func() bool {
		data, err := json.Marshal(readWebsocketType(t, conn, "bench"))
		return err == nil && strings.Contains(string(data), `"value":1`)
	}, 5*time.Second, time.Millisecond)
}

// The stops hold every moving part, and work the same, while somebody uses the page in any state of the field.
func TestBenchLeavesTheStopsAlone(t *testing.T) {
	web := setupTestWeb(t)
	startTestDevices(t, web)
	goal := connectGoal(t, web, "goal")
	require.Nil(t, web.arena.Devices.Approve("goal"))
	require.Nil(t, web.arena.Devices.SetNothingMoves(device.ChannelRef{Device: "goal", Channel: "lamp"}, true))
	on, lamp, gate := 1.0, device.ChannelRef{Device: "goal", Channel: "lamp"},
		device.ChannelRef{Device: "goal", Channel: "gate"}
	for _, official := range []bool{false, true} {
		web.arena.Bench.SetField("the field stop is pressed", official)
		assert.Error(t, web.arena.Bench.Switch(gate, &device.Command{V: &on}))
		assert.Error(t, web.arena.Bench.LetRobotSwitch(gate, true))
		assert.Nil(t, web.arena.Bench.Switch(lamp, &device.Command{V: &on}), "a lamp is no danger")
	}
	assert.Nil(t, goal.Output("gate"))
	assert.Equal(t, field.PreMatch, web.arena.MatchState)
}
