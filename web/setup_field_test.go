package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDriverStationControl(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/setup/field/driver_station_control")
	assert.Equal(t, 200, recorder.Code)
	assert.JSONEq(t, `{"enabled":false}`, recorder.Body.String())

	recorder = web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":true}`)
	assert.Equal(t, 200, recorder.Code)
	assert.True(t, web.arena.EventSettings.DriverStationsInControl)
	settings, _ := web.arena.Database.GetEventSettings()
	assert.True(t, settings.DriverStationsInControl)
	page := web.getHttpResponse("/match_play").Body.String()
	assert.Contains(t, page, "Driver stations are in control.")
	assert.Contains(t, page, `class="alert alert-warning py-2">`, "the banner shows")

	recorder = web.postHttpResponse("/setup/field/driver_station_control", `nonsense`)
	assert.Equal(t, 400, recorder.Code)
	recorder = web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":false}`)
	assert.Equal(t, 200, recorder.Code)
	assert.False(t, web.arena.EventSettings.DriverStationsInControl)
	// The banner is on the page, hidden, so that the page can show it when the field app turns control on.
	assert.Contains(t, web.getHttpResponse("/match_play").Body.String(), `class="alert alert-warning py-2 d-none">`)
}

func TestFieldNetworkAndLock(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.SwitchManagementEnabled = true

	recorder := web.postHttpResponse("/setup/field/network", `{"accessPointAddress":"10.0.100.2","accessPointPassword":"ap"}`)
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), `"accessPointConfigured":true`)
	assert.Contains(t, recorder.Body.String(), `"switchManaged":false`)
	assert.Equal(t, "10.0.100.2", web.arena.EventSettings.ApAddress)
	assert.Equal(t, "ap", web.arena.EventSettings.ApPassword)

	recorder = web.postHttpResponse("/setup/field/lock", `{"adminPassword":"field-secret"}`)
	assert.Equal(t, 403, recorder.Code, "only from the field's own computer")
	recorder = web.requestAtField("POST", "/setup/field/lock", `{"adminPassword":"short"}`)
	assert.Equal(t, 400, recorder.Code)
	recorder = web.requestAtField("POST", "/setup/field/lock", `{"adminPassword":"field-secret"}`)
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())
	var answer map[string]string
	assert.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
	assert.NotEmpty(t, answer["token"])
	assert.Equal(t, "field-secret", web.arena.EventSettings.AdminPassword)

	// Now nobody gets in without a login, and the token works.
	assert.NotEqual(t, 200, web.getHttpResponse("/setup/field/status").Code)
	recorder = web.getHttpResponseWithHeaders("/setup/field/status", map[string]string{"Authorization": "Bearer " + answer["token"]})
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"adminPasswordSet":true`)
}

func TestFieldStations(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/setup/field/stations")
	assert.Equal(t, 200, recorder.Code)
	var stations []map[string]any
	assert.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &stations))
	assert.Len(t, stations, 6)
	assert.Equal(t, "R1", stations[0]["station"])
	assert.Equal(t, false, stations[0]["driverStation"])
	assert.Equal(t, false, stations[0]["radioLinked"])

	// The access point's word counts before the driver station is there, and beside one that has not heard yet.
	radioLinked := func() any {
		assert.Nil(t, json.Unmarshal(web.getHttpResponse("/setup/field/stations").Body.Bytes(), &stations))
		return stations[0]["radioLinked"]
	}
	web.arena.AllianceStations["R1"].WifiStatus.RadioLinked = true
	assert.Equal(t, true, radioLinked())
	web.arena.AllianceStations["R1"].DsConn = &field.DriverStationConnection{}
	assert.Equal(t, true, radioLinked())
	web.arena.AllianceStations["R1"].WifiStatus.RadioLinked = false
	assert.Equal(t, false, radioLinked())
	web.arena.AllianceStations["R1"].DsConn.RadioLinked = true
	assert.Equal(t, true, radioLinked())
}

// The field app reads whether a match is under way, to refuse to switch the field's mode in the middle of one.
func TestFieldStatusMatchRunning(t *testing.T) {
	web := setupTestWeb(t)
	assert.Contains(t, web.getHttpResponse("/setup/field/status").Body.String(), `"matchRunning":false`)
	web.arena.MatchState = field.InMatch
	assert.Contains(t, web.getHttpResponse("/setup/field/status").Body.String(), `"matchRunning":true`)
	web.arena.MatchState = field.Countdown
	assert.Contains(t, web.getHttpResponse("/setup/field/status").Body.String(), `"matchRunning":true`)
	// A timeout or a break on the clock enables no robot.
	web.arena.MatchState = field.TimeoutActive
	assert.Contains(t, web.getHttpResponse("/setup/field/status").Body.String(), `"matchRunning":false`)
}

func TestTeamWpaKey(t *testing.T) {
	web := setupTestWeb(t)
	put := func(path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request, _ := http.NewRequest("PUT", path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		web.newHandler().ServeHTTP(recorder, request)
		return recorder
	}

	recorder := web.getHttpResponse("/setup/field/team_wpa_key/5987")
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), `"exists":false`)

	assert.Equal(t, 400, put("/setup/field/team_wpa_key/5987", `{"wpaKey":"short"}`).Code)
	// A team that is not in the list is added with the key.
	recorder = put("/setup/field/team_wpa_key/5987", `{"wpaKey":"robotKey5987"}`)
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())
	team, _ := web.arena.Database.GetTeamById(5987)
	if assert.NotNil(t, team) {
		assert.Equal(t, "robotKey5987", team.WpaKey)
	}
	// An existing team keeps everything but its key.
	team.Nickname = "Galaxia"
	assert.Nil(t, web.arena.Database.UpdateTeam(team))
	assert.Equal(t, 200, put("/setup/field/team_wpa_key/5987", `{"wpaKey":"otherKey123"}`).Code)
	team, _ = web.arena.Database.GetTeamById(5987)
	assert.Equal(t, "otherKey123", team.WpaKey)
	assert.Equal(t, "Galaxia", team.Nickname)
	recorder = web.getHttpResponse("/setup/field/team_wpa_key/5987")
	assert.Contains(t, recorder.Body.String(), `"wpaKey":"otherKey123"`)
}
