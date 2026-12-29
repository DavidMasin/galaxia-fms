package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPracticeApi(t *testing.T) {
	description := loadApiDescription(t)
	web := setupTestWeb(t)
	web.arena.EventSettings.CountdownMode = model.CountdownOff
	ask := func(method, path, described, body string, status int) map[string]any {
		t.Helper()
		recorder := appRequest(t, web, description, method, path, described, body, "")
		require.Equal(t, status, recorder.Code, recorder.Body.String())
		answer := map[string]any{}
		_ = json.Unmarshal(recorder.Body.Bytes(), &answer)
		return answer
	}
	const practice = "/api/v1/practice"
	assert.Equal(t, "idle", ask("GET", practice, practice, "", 200)["state"])
	assert.Contains(t, ask("POST", practice+"/start", practice+"/start", "", 409)["error"], "team")

	// A setup that cannot be used adds no team.
	ask("POST", practice+"/setup", practice+"/setup", `{"teams":{"R1":5987},"part":"nothing"}`, 409)
	team, err := web.arena.Database.GetTeamById(5987)
	require.Nil(t, err)
	assert.Nil(t, team)

	answer := ask("POST", practice+"/setup", practice+"/setup",
		`{"teams":{"R1":5987},"part":"driving","driver":"Noa"}`, 200)
	assert.Equal(t, "waiting", answer["state"])
	assert.Equal(t, "Noa", answer["driver"])
	team, err = web.arena.Database.GetTeamById(5987)
	require.Nil(t, err)
	assert.NotNil(t, team)
	assert.Contains(t, ask("POST", practice+"/start", practice+"/start", "", 409)["error"], "5987 in R1")

	web.arena.AllianceStations["R1"].DsConn = &field.DriverStationConnection{TeamId: 5987, RobotLinked: true}
	assert.Equal(t, "ready", ask("POST", practice+"/next", practice+"/next", "", 200)["state"])
	assert.Equal(t, "countdown", ask("POST", practice+"/start", practice+"/start", "", 200)["state"])
	web.arena.Update()
	assert.Equal(t, "running", ask("GET", practice, practice, "", 200)["state"])
	ask("POST", practice+"/setup", practice+"/setup", `{"driver":"Tal"}`, 409)
	assert.Len(t, ask("POST", practice+"/mark", practice+"/mark", "", 200)["marks"], 1)
	assert.Len(t, ask("DELETE", practice+"/mark", practice+"/mark", "", 200)["marks"], 0)
	ask("DELETE", practice+"/runs/1", practice+"/runs/{id}", "", 409)

	// The app's stop bar ends a run as it ends a match.
	assert.Equal(t, true, ask("POST", "/api/v1/stop", "/api/v1/stop", `{"target":"match"}`, 200)["stopped"])
	assert.Equal(t, "over", ask("GET", practice, practice, "", 200)["state"])
	ask("POST", practice+"/stop", practice+"/stop", "", 409)

	assert.Equal(t, "Tal", ask("PATCH", practice+"/runs/1", practice+"/runs/{id}", `{"driver":"Tal"}`, 200)["driver"])
	ask("PATCH", practice+"/runs/9", practice+"/runs/{id}", `{"driver":"Tal"}`, 404)
	ask("PATCH", practice+"/runs/x", practice+"/runs/{id}", `{}`, 400)
	assert.Len(t, ask("GET", practice+"/runs?team=5987&limit=5", practice+"/runs", "", 200)["runs"], 1)
	assert.Len(t, ask("GET", practice+"/runs?team=254", practice+"/runs", "", 200)["runs"], 0)
	ask("GET", practice+"/runs?team=x", practice+"/runs", "", 400)

	// Match play treats it as any test match, and makes the same run ready again.
	recorder := appRequest(t, web, description, "POST", "/api/v1/match/commit", "/api/v1/match/{command}", "", "")
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.True(t, web.arena.PracticeLoaded())
	assert.Equal(t, field.PreMatch, web.arena.MatchState)

	ask("DELETE", practice+"/runs/1", practice+"/runs/{id}", "", 204)
	ask("DELETE", practice+"/runs/1", practice+"/runs/{id}", "", 404)
}

func TestFieldUse(t *testing.T) {
	description := loadApiDescription(t)
	web := setupTestWeb(t)
	const path = "/api/v1/field-use"
	choose := func(use string) int {
		return appRequest(t, web, description, "PUT", path, path, `{"use":"`+use+`"}`, "").Code
	}
	use := func() string {
		recorder := appRequest(t, web, description, "GET", path, path, "", "")
		var answer struct{ Use string }
		require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer.Use
	}
	assert.Equal(t, "programming", use())
	require.Nil(t, web.arena.Database.CreateMatch(&model.Match{Type: model.Qualification, ShortName: "Q1"}))
	assert.Equal(t, "event", use(), "a field with a schedule that never chose stays as it was")
	assert.Equal(t, 400, choose("party"))
	assert.Equal(t, 200, choose("practice"))
	assert.Equal(t, "practice", use())
}

func TestPracticePermissions(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.AdminPassword = "password"
	require.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 254}))
	ask := func(token, method, path, body string) int {
		return appRequest(t, web, description, method, path, path, body, token).Code
	}
	for role, status := range map[model.Role]int{
		model.RoleOperator: 200, model.RoleScorer: 403, model.RoleTeam: 403, model.RoleReferee: 403,
	} {
		token := appToken(t, web, role)
		assert.Equal(t, status, ask(token, "POST", "/api/v1/practice/setup", `{"teams":{"R1":254}}`), role)
		assert.Equal(t, 200, ask(token, "GET", "/api/v1/practice", ""), role)
	}
	assert.Equal(t, 409, ask(appToken(t, web, model.RoleScorer), "POST", "/api/v1/practice/mark", ""))
	assert.Equal(t, 409, ask(appToken(t, web, model.RoleReferee), "POST", "/api/v1/practice/stop", ""))
	assert.Equal(t, 403, ask(appToken(t, web, model.RoleOperator), "PUT", "/api/v1/field-use", `{"use":"event"}`))
	for path, method := range map[string]string{
		"/api/v1/practice": "GET", "/api/v1/practice/runs": "GET", "/api/v1/practice/start": "POST",
	} {
		assert.Equal(t, 401, ask("", method, path, ""), path)
	}
}

// While the driver stations enable the robots a run is only a clock: ending it stops nothing, and nothing may say so.
func TestStoppingAClockIsNoStop(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.CountdownMode = model.CountdownOff
	web.arena.EventSettings.DriverStationsInControl = true
	ask := func(path, body string) map[string]any {
		recorder := appRequest(t, web, description, "POST", path, path, body, "")
		require.Equal(t, 200, recorder.Code, recorder.Body.String())
		return decodeJson(t, recorder)
	}
	assert.Equal(t, "ready", ask("/api/v1/practice/setup", `{"teams":{"R1":254}}`)["state"])
	ask("/api/v1/practice/start", "")
	web.arena.Update()
	require.Equal(t, field.InMatch, web.arena.MatchState)
	// Nor does Galaxia take the robots over in the middle of it, by either way to that setting.
	recorder := web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":false}`)
	assert.Equal(t, 409, recorder.Code)
	recorder = web.postHttpResponse("/setup/settings", "name=Field&playoffType=SingleEliminationPlayoff&numPlayoffAlliances=8")
	assert.Contains(t, recorder.Body.String(), settingsLockedMessage)
	assert.True(t, web.arena.EventSettings.DriverStationsInControl)
	for _, target := range []string{"R1", "match", "match"} {
		answer := ask("/api/v1/stop", `{"target":"`+target+`"}`)
		assert.Equal(t, false, answer["stopped"], target)
		assert.Equal(t, true, answer["driverStationsInControl"], target)
	}
	assert.Equal(t, field.PostMatch, web.arena.MatchState)
	practice := web.arena.Practice()
	assert.False(t, practice.RobotsHeld)
	assert.False(t, practice.Robots[0].Stopped)
}
