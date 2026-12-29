package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

// setupAutomationWeb is a web server on the ball-count game with one virtual device: a switch, a lamp and a motor.
func setupAutomationWeb(t *testing.T) (*Web, *device.VirtualDevice) {
	t.Helper()
	web := setupTestWeb(t)
	selectTestGame(t, web, "ball-count")
	startTestDevices(t, web)
	channels := []*device.Channel{
		{ID: "gate", Dir: device.DirIn, Type: device.TypeDigital, Name: "Gate switch"},
		{ID: "lamp", Dir: device.DirOut, Type: device.TypeDigital, Name: "Lamp"},
		{ID: "motor", Dir: device.DirOut, Type: device.TypeRelay, Name: "Motor", Moving: true},
	}
	box, err := web.arena.DeviceVirtual.Connect(
		&device.Manifest{Proto: 1, ID: "box", Name: "Box", Channels: channels},
	)
	require.Nil(t, err)
	require.Nil(t, web.arena.Devices.Approve("box"))
	return web, box
}

func (web *Web) postJson(t *testing.T, path string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	data, err := json.Marshal(body)
	require.Nil(t, err)
	all := map[string]string{"Content-Type": "application/json"}
	for name, value := range headers {
		all[name] = value
	}
	recorder := web.request("POST", path, string(data), all)
	var decoded map[string]any
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &decoded), recorder.Body.String())
	return recorder.Code, decoded
}

func TestAutomationPages(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	assert.Contains(t, web.getHttpResponse("/setup/automation").Body.String(), "Add automation")
	assert.Contains(t, web.getHttpResponse("/field_control").Body.String(), "Stop moving parts")
	assert.Contains(t, web.getHttpResponse("/field_control").Body.String(), "Held off by the FMS")
	assert.Contains(t, web.getHttpResponse("/match_play").Body.String(), "fieldNotes")

	code, answer := web.postJson(t, "/setup/automation/templates/flash-on-score",
		map[string]any{"answers": map[string]string{"output": "box/lamp", "alliance": "red"}}, nil)
	require.Equal(t, 200, code, answer)
	assert.Len(t, answer["added"], 1)
	code, answer = web.postJson(t, "/setup/automation/templates/last-seconds",
		map[string]any{"answers": map[string]any{"output": "box/lamp", "seconds": 5}}, nil)
	require.Equal(t, 200, code, answer)
	code, _ = web.postJson(t, "/setup/automation/delete/automation", map[string]any{"previous": "last-seconds"}, nil)
	require.Equal(t, 200, code)
	code, answer = web.postJson(t, "/setup/automation/save", map[string]any{"automation": map[string]any{
		"name": "Horn", "when": map[string]any{"event": "match.start"},
		"steps": []any{map[string]any{"output": "box/lamp", "level": "1", "for": 2}},
	}}, nil)
	require.Equal(t, 200, code, answer)
	code, answer = web.postJson(t, "/setup/automation/save", map[string]any{"automation": map[string]any{
		"name": "Broken", "when": map[string]any{"event": "nonsense"}, "steps": []any{map[string]any{"say": "x"}},
	}}, nil)
	assert.Equal(t, 422, code)
	assert.Contains(t, answer["error"], "nonsense")

	code, answer = web.postJson(t, "/setup/automation/draft", map[string]any{"automation": map[string]any{
		"name": "New", "when": map[string]any{"input": "box/gate", "is": "pressed"}, "steps": []any{map[string]any{}},
	}}, nil)
	require.Equal(t, 200, code, answer)
	assert.NotEmpty(t, answer["problems"])
	assert.Equal(t, "When Box, Gate switch turns on", answer["words"].(map[string]any)["when"])

	recorder := web.getHttpResponse("/setup/automation/data")
	require.Equal(t, 200, recorder.Code)
	var data automationPageData
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &data))
	assert.Len(t, data.Config.Automations, 2)
	assert.Len(t, data.Inputs, 1)
	assert.Len(t, data.Outputs, 2)
	assert.Empty(t, data.Problems)

	// Played without touching the field.
	code, answer = web.postJson(t, "/setup/automation/dry_run", map[string]any{"pressAll": true}, nil)
	require.Equal(t, 200, code, answer)
	assert.Empty(t, answer["problems"])
	assert.NotEmpty(t, answer["outputs"])

	exported := web.getHttpResponse("/setup/automation/export").Body.String()
	assert.Contains(t, exported, "name: Horn")
	code, _ = web.postJson(t, "/setup/automation/delete/automation", map[string]any{"previous": "horn"}, nil)
	assert.Equal(t, 200, code)
	assert.NotContains(t, web.getHttpResponse("/setup/automation/export").Body.String(), "name: Horn")
	code, answer = web.postJson(t, "/setup/automation/import", map[string]any{"yaml": exported}, nil)
	assert.Equal(t, 200, code, answer)
	assert.Contains(t, web.getHttpResponse("/setup/automation/export").Body.String(), "name: Horn")

	// A page of another site can send a form, not JSON.
	assert.Equal(t, 415, web.request("POST", "/setup/automation/rehearsal", "{}",
		map[string]string{"Content-Type": "text/plain"}).Code)
}

func TestAutomationApi(t *testing.T) {
	web, box := setupAutomationWeb(t)
	description := loadApiDescription(t)
	problems, err := web.arena.Automation.Import(web.arena.Game, "default", []byte(`
automations:
  - id: lamp
    name: Light the lamp
    button: true
    when: { hand: true }
    steps: [{ output: box/lamp, level: "1", for: 5 }]
moving_parts: [{ output: box/motor, name: Lift }]
checks: [{ id: gate, name: Gate, that: "inputs['box'].gate == 1", say: "the gate is open" }]
`))
	require.Nil(t, err, "%v", problems)
	call := func(status int, method, path, body string) string {
		t.Helper()
		recorder := web.request(method, path, body, map[string]string{"Content-Type": "application/json"})
		assert.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		pattern := strings.NewReplacer(
			"/automations/lamp/", "/automations/{id}/", "/automations/nobody/", "/automations/{id}/",
			"/checks/gate/", "/checks/{id}/", "?limit=0", "",
		).Replace(path)
		description.check(t, method, pattern, recorder)
		return recorder.Body.String()
	}
	tick := func() {
		for i := 0; i < 6; i++ {
			web.arena.Update()
		}
	}
	tick()
	assert.Contains(t, call(200, "GET", "/api/v1/automations", ""), "Turn on Box, Lamp for 5 seconds")
	call(200, "POST", "/api/v1/automations/lamp/run", "")
	tick()
	require.NotNil(t, box.Output("lamp"))
	assert.Equal(t, 1.0, *box.Output("lamp").V)
	call(200, "POST", "/api/v1/field_control/outputs", `{"off":true}`)
	assert.Nil(t, box.Output("lamp"))
	held := call(200, "GET", "/api/v1/automations", "")
	assert.Contains(t, held, `"reason":"all outputs are switched off"`)
	assert.Contains(t, held, `"deviceName":"Box"`)
	call(200, "POST", "/api/v1/field_control/outputs", `{"off":false}`)
	call(400, "POST", "/api/v1/field_control/outputs", "{}")
	call(200, "POST", "/api/v1/automations/lamp/end", "")
	call(409, "POST", "/api/v1/automations/lamp/end", "")
	call(409, "POST", "/api/v1/automations/nobody/run", "")
	call(200, "POST", "/api/v1/automations/pause", "")
	call(409, "POST", "/api/v1/automations/lamp/run", "")
	call(200, "POST", "/api/v1/automations/resume", "")
	call(200, "POST", "/api/v1/automations/lamp/off", "")
	call(200, "POST", "/api/v1/automations/lamp/on", "")
	tick()
	call(200, "POST", "/api/v1/field_control/checks/gate/ignore", "")
	call(200, "POST", "/api/v1/field_control/signal", `{"signal":"volunteers"}`)
	assert.True(t, web.arena.FieldVolunteers)
	call(409, "POST", "/api/v1/field_control/signal", `{"signal":"start_match"}`)
	call(200, "POST", "/api/v1/field_control/dismiss", `{"seq":0}`)
	assert.Contains(t, call(200, "GET", "/api/v1/automations/log", ""), "Light the lamp")
	call(400, "GET", "/api/v1/automations/log?limit=0", "")
}

// Who may stop is more people than who may start, and setting up is for technicians.
func TestAutomationPermissions(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	addTestUsers(t, web, false)
	for role, expected := range map[model.Role][3]int{ // Pause, resume, set up.
		model.RoleOperator: {200, 200, 403}, model.RoleTechnician: {200, 200, 200}, model.RoleReferee: {200, 403, 403},
		model.RoleReadOnly: {403, 403, 403},
	} {
		headers := bearer(web.appLogin(t, personOf(role), "password-of-person"))
		for i, path := range []string{
			"/api/v1/automations/pause", "/api/v1/automations/resume", "/setup/automation/dry_run",
		} {
			code, answer := web.postJson(t, path, map[string]any{}, headers)
			assert.Equal(t, expected[i], code, "%s %s: %v", role, path, answer)
		}
	}
}

func TestStopOnAPlainInputWarns(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	set, err := device.ParseBindings([]byte(
		"inputs: [{ id: stop, device: box, channel: gate, action: { field: field_stop } }]",
	))
	require.Nil(t, err)
	problems := web.arena.Devices.ValidateBindings(set)
	require.Len(t, problems, 1)
	assert.True(t, problems[0].Warning)
	assert.Contains(t, problems[0].Message, "not a safety channel")
}

func TestAutomationsMoveToAReplacement(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	_, err := web.arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: "box-2", Channels: []*device.Channel{
		{ID: "gate", Dir: device.DirIn, Type: device.TypeDigital}, {ID: "lamp", Dir: device.DirOut, Type: device.TypeDigital},
		{ID: "motor", Dir: device.DirOut, Type: device.TypeRelay, Moving: true},
	}})
	require.Nil(t, err)
	require.Nil(t, web.arena.Devices.Approve("box-2"))
	_, err = web.arena.Automation.Import(web.arena.Game, "default", []byte(`
automations:
  - id: lamp
    when: { input: box/gate, is: pressed }
    while: "inputs['box'].gate == 1"
    steps: [{ output: box/lamp, level: "1", stay: true }]
moving_parts: [{ output: box/motor }]
checks: [{ id: gate, that: "inputs['box'].gate == 1" }]
`))
	require.Nil(t, err)
	require.Nil(t, web.arena.ReplaceDevice("box", "box-2", nil))
	config, problems, err := web.arena.Automation.Load(web.arena.Game, "default")
	require.Nil(t, err)
	assert.Empty(t, problems)
	data, err := config.YAML()
	require.Nil(t, err)
	assert.NotContains(t, string(data), "box/")
	assert.NotContains(t, string(data), "'box'")
	assert.Contains(t, string(data), "box-2/motor")
}
