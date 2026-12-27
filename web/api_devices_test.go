package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

// testFirmware is the beginning of an ESP32 program that says what it is.
func testFirmware(version string) string {
	data := make([]byte, 400)
	data[0] = espImageMagic
	copy(data[espDescriptionAt:], espDescriptionMagic)
	copy(data[espVersionAt:], version)
	copy(data[espProjectAt:], "field-device")
	return string(data)
}

func connectGoal(t *testing.T, web *Web, id string) *device.VirtualDevice {
	virtual, err := web.arena.DeviceVirtual.Connect(&device.Manifest{Proto: 1, ID: id, OTA: true,
		Channels: []*device.Channel{
			{ID: "beam", Dir: device.DirIn, Type: device.TypeDigital},
			{ID: "lamp", Dir: device.DirOut, Type: device.TypeRelay},
			{ID: "gate", Dir: device.DirOut, Type: device.TypeRelay, Moving: true},
		}})
	require.Nil(t, err)
	return virtual
}

// A device from its first connection to its replacement, as the page and the phone app do it; every answer must be
// as docs/openapi.yaml says.
func TestDeviceApi(t *testing.T) {
	web := setupTestWeb(t)
	oldBaseDir := model.BaseDir
	startTestDevices(t, web)
	selectTestGame(t, web, "ball-count")
	description := loadApiDescription(t)
	model.BaseDir = t.TempDir()
	defer func() { model.BaseDir = oldBaseDir }()
	goal := connectGoal(t, web, "goal")

	call := func(status int, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := web.request(method, path, body, map[string]string{"Content-Type": "application/json"})
		assert.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		// The description names the parts of the path that vary.
		parts := strings.Split(path, "/")
		if parts[3] == "devices" && len(parts) > 4 {
			parts[4] = "{id}"
			if len(parts) > 6 {
				parts[6] = map[string]string{"channels": "{channel}", "replacement": "{new}"}[parts[5]]
			}
		} else if parts[3] == "device-firmware" && len(parts) > 4 {
			parts[4] = "{file}"
		}
		description.check(t, method, strings.Join(parts, "/"), recorder)
		return recorder
	}
	deviceOf := func(recorder *httptest.ResponseRecorder) apiDevice {
		var answer struct {
			Device apiDevice `json:"device"`
		}
		require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer.Device
	}

	call(200, "GET", "/api/v1/devices", "")
	call(404, "GET", "/api/v1/devices/nobody", "")
	call(200, "POST", "/api/v1/device-motion/stop", "")
	call(400, "POST", "/api/v1/devices/goal/identify", "")
	assert.Equal(t, model.DeviceApproved, deviceOf(call(200, "POST", "/api/v1/devices/goal/approve", "")).State)
	call(200, "POST", "/api/v1/devices/goal/identify", "")
	view := deviceOf(call(200, "PATCH", "/api/v1/devices/goal",
		`{"name":" Red goal ","place":"Red side","notes":"pin 4","required":true,"mapX":0.2,"mapY":0.7}`))
	assert.Equal(t, "Red goal", view.Name)
	assert.True(t, view.Required)
	assert.Equal(t, 0.7, *view.MapY)
	assert.Nil(t, deviceOf(call(200, "PATCH", "/api/v1/devices/goal", `{"onMap":false}`)).MapX)
	call(400, "PATCH", "/api/v1/devices/goal", `{"mapX":2,"mapY":0}`)
	call(400, "PATCH", "/api/v1/devices/goal", `{"nonsense":2}`)
	call(404, "PATCH", "/api/v1/devices/nobody", `{"name":"x"}`)

	beam, lamp, gate := "/api/v1/devices/goal/channels/beam/", "/api/v1/devices/goal/channels/lamp/",
		"/api/v1/devices/goal/channels/gate/"
	jobs := call(200, "GET", beam+"jobs", "").Body.String()
	assert.Contains(t, jobs, `"count"`)
	assert.Contains(t, jobs, `"default":"red"`, "its place says which alliance it is for")
	call(400, "GET", "/api/v1/devices/goal/channels/none/jobs", "")
	view = deviceOf(call(200, "PUT", lamp+"job", `{"job":"lights","answers":{"alliance":"red"}}`))
	assert.Equal(t, "lights", view.Channels[1].Job.Job)
	call(200, "PUT", beam+"job", `{"job":"field_reset"}`)
	call(400, "PUT", beam+"job", `{"job":"estop"}`)
	call(400, "PUT", beam+"job", `{"job":"nonsense"}`)
	call(200, "GET", "/api/v1/devices", "")

	require.Nil(t, goal.SetInput("beam", 0))
	call(200, "POST", "/api/v1/device-check", `{}`)
	require.Nil(t, goal.SetInput("beam", 1))
	assert.Equal(t, device.CheckHalf, deviceOf(call(200, "GET", "/api/v1/devices/goal", "")).Channels[0].Checking)
	call(200, "POST", lamp+"show", "")
	call(400, "POST", gate+"show", "")
	call(200, "POST", lamp+"checked", `{"ok":true}`)
	call(400, "POST", gate+"move", `{"level":1}`)
	call(204, "POST", gate+"move", `{"level":0}`)
	assert.Contains(t, call(200, "GET", "/api/v1/devices", "").Body.String(), "Galaxia has just started")
	assert.Contains(t, call(200, "POST", "/api/v1/device-motion/allow", "").Body.String(), `"lock":null`)
	call(204, "POST", gate+"move", `{"level":1}`)
	assert.Equal(t, 1.0, *goal.Output("gate").V)
	call(204, "POST", gate+"move", `{"level":0}`)
	call(400, "POST", lamp+"move", `{"level":1}`)
	call(204, "DELETE", "/api/v1/device-check", "")
	call(400, "POST", "/api/v1/device-check", `{"devices":["nobody"]}`)

	call(200, "PUT", "/api/v1/device-firmware/goal-2.bin", testFirmware("2.0"))
	call(400, "PUT", "/api/v1/device-firmware/goal-2.bin", "not a program")
	call(400, "PUT", "/api/v1/device-firmware/.hidden", testFirmware("2.0"))
	assert.Contains(t, call(200, "GET", "/api/v1/device-firmware", "").Body.String(), `"version":"2.0"`)
	assert.Equal(t, testFirmware("2.0"), call(200, "GET", "/api/v1/device-firmware/goal-2.bin", "").Body.String())
	call(200, "POST", "/api/v1/devices/goal/update", `{"file":"goal-2.bin"}`)
	commands := goal.Commands()
	update := commands[len(commands)-1]
	assert.Equal(t, device.CommandUpdate, update.Do)
	assert.True(t, strings.HasSuffix(update.URL, "/api/v1/device-firmware/goal-2.bin"), update.URL)
	assert.Equal(t, int64(400), update.Size)
	assert.Len(t, update.SHA256, 64)
	call(400, "POST", "/api/v1/devices/goal/update", `{"file":"other.bin"}`)
	call(400, "POST", "/api/v1/devices/goal/update", `{"file":"../event.db"}`)
	call(204, "DELETE", "/api/v1/device-firmware/goal-2.bin", "")
	call(404, "DELETE", "/api/v1/device-firmware/goal-2.bin", "")
	call(404, "GET", "/api/v1/device-firmware/goal-2.bin", "")

	connectGoal(t, web, "twin")
	call(200, "POST", "/api/v1/devices/twin/approve", "")
	view = deviceOf(call(200, "POST", "/api/v1/devices/twin/copy", `{"from":"goal","mirror":true}`))
	assert.Equal(t, "blue", view.Channels[1].Job.Answers["alliance"])
	call(400, "POST", "/api/v1/devices/twin/copy", `{"from":"nobody"}`)
	connectGoal(t, web, "spare")
	call(400, "GET", "/api/v1/devices/goal/replacement/twin", "")
	call(200, "GET", "/api/v1/devices/goal/replacement/spare", "")
	web.arena.MatchState = field.InMatch
	call(400, "POST", "/api/v1/devices/goal/replacement/spare", `{}`)
	call(400, "PUT", beam+"job", `{"job":"volunteers"}`)
	call(400, "DELETE", "/api/v1/devices/goal", "")
	web.arena.MatchState = field.PreMatch
	view = deviceOf(call(200, "POST", "/api/v1/devices/goal/replacement/spare", `{}`))
	assert.Equal(t, "Red goal", view.Name)
	call(404, "GET", "/api/v1/devices/goal", "")

	call(200, "DELETE", "/api/v1/devices/spare/channels/beam/job", "")
	call(200, "POST", "/api/v1/devices/spare/restart", "")
	call(400, "POST", "/api/v1/devices/spare/clear-faults", "")
	call(400, "POST", "/api/v1/devices/spare/accept-key", "")
	call(200, "POST", "/api/v1/devices/spare/block", "")
	call(200, "POST", "/api/v1/devices/spare/unblock", "")
	call(204, "DELETE", "/api/v1/devices/spare", "")
	call(404, "DELETE", "/api/v1/devices/spare", "")
}

// Setting up devices needs the devices permission, which a technician has; looking at them needs any login; only the boards' own downloads need none.
func TestDeviceApiNeedsALogin(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.AdminPassword = "the admin password"
	_, token, err := web.arena.Database.CreateApiToken("Reader", model.RoleReadOnly)
	require.Nil(t, err)
	_, technician, err := web.arena.Database.CreateApiToken("Technician", model.RoleTechnician)
	require.Nil(t, err)
	fill := strings.NewReplacer("{id}", "goal", "{channel}", "beam", "{new}", "spare", "{file}", "a.bin")
	for _, route := range deviceApiRoutes {
		label := fmt.Sprintf("%s %s", route.method, route.path)
		nobody := web.request(route.method, fill.Replace(route.path), "{}", nil)
		reader := web.request(route.method, fill.Replace(route.path), "{}", bearer(token))
		allowed := web.request(route.method, fill.Replace(route.path), "{}", bearer(technician))
		assert.NotContains(t, []int{401, 403}, allowed.Code, label)
		description.check(t, route.method, route.path, nobody)
		description.check(t, route.method, route.path, reader)
		switch route.method + " " + route.path {
		case "GET /api/v1/device-firmware/{file}":
			assert.Equal(t, 404, nobody.Code, label)
		case "GET /api/v1/devices", "GET /api/v1/devices/{id}", "GET /api/v1/device-kits":
			assert.Equal(t, 401, nobody.Code, label)
			assert.NotContains(t, []int{401, 403}, reader.Code, label)
		default:
			assert.Equal(t, 401, nobody.Code, label)
			assert.Equal(t, 403, reader.Code, label)
		}
	}
}

func TestDeviceKits(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/api/v1/device-kits")
	assert.Equal(t, 200, recorder.Code)
	var answer struct {
		Kits []deviceKit `json:"kits"`
	}
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
	assert.Greater(t, len(answer.Kits), 10)
	for _, kit := range answer.Kits {
		assert.Regexp(t, "^[a-z0-9-]{1,40}$", kit.ID, "a manifest's kind")
		assert.NotEmpty(t, kit.Title, kit.ID)
		assert.NotEmpty(t, kit.Summary, kit.ID)
		assert.NotEmpty(t, kit.Boards, kit.ID)
	}
}

func TestElectronicsPage(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/setup/electronics")
	assert.Equal(t, 200, recorder.Code)
	assert.True(t, bytes.Contains(recorder.Body.Bytes(), []byte("setup_electronics.js")))
	assert.Contains(t, recorder.Body.String(), `href="/setup/electronics"`)
}
