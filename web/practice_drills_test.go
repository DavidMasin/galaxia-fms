package web

import (
	"encoding/csv"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const drillsPath = "/api/v1/practice/drills"

func TestDrillsApi(t *testing.T) {
	description := loadApiDescription(t)
	web := setupTestWeb(t)
	ask := func(method, path, described, body string, status int) map[string]any {
		t.Helper()
		recorder := appRequest(t, web, description, method, path, described, body, "")
		require.Equal(t, status, recorder.Code, recorder.Body.String())
		if status == 204 {
			return nil
		}
		return decodeJson(t, recorder)
	}
	list := func() (map[string]any, []any) {
		answer := ask("GET", drillsPath, drillsPath, "", 200)
		return answer, answer["drills"].([]any)
	}
	_, ready := list()
	require.NotEmpty(t, ready)

	saved := ask("POST", drillsPath, drillsPath, `{"name":"Our lap","kind":"fastest","seconds":60,"goal":3}`, 200)
	assert.Equal(t, "our-lap", saved["id"])
	ask("POST", drillsPath, drillsPath, `{"name":"Our lap","kind":"juggle","seconds":60}`, 400)
	ask("POST", drillsPath, drillsPath, `{"id":"gone","name":"Lap","kind":"cycles","seconds":60}`, 404)
	ask("POST", drillsPath, drillsPath,
		`{"name":"Lit","kind":"cycles","seconds":60,"counter":{"device":"nobody","channel":"beam"}}`, 400)
	_, now := list()
	assert.Len(t, now, len(ready)+1)

	one, described := drillsPath+"/our-lap", drillsPath+"/{id}"
	ask("DELETE", one, described, "", 204)
	ask("DELETE", one, described, "", 404)
	answer, now := list()
	assert.Len(t, now, len(ready))
	assert.Equal(t, []any{map[string]any{"id": "our-lap", "name": "Our lap"}}, answer["removed"])
	ask("POST", one+"/restore", described+"/restore", "", 204)
	ask("POST", one+"/restore", described+"/restore", "", 404)

	const setup = "/api/v1/practice/setup"
	state := ask("POST", setup, setup, `{"teams":{"R1":5987},"part":"drill:our-lap"}`, 200)
	assert.Equal(t, "drill:our-lap", state["part"])
	assert.Equal(t, 3.0, state["drill"].(map[string]any)["goal"])
}

func TestDrillPermissions(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.AdminPassword = "password"
	ask := func(token, method, path, described, body string) int {
		return appRequest(t, web, description, method, path, described, body, token).Code
	}
	const drill = `{"name":"Lap","kind":"cycles","seconds":60}`
	for role, may := range map[model.Role]bool{
		model.RoleOperator: true, model.RoleScorer: false, model.RoleTeam: false, model.RoleReferee: false,
	} {
		token := appToken(t, web, role)
		assert.Equal(t, may, ask(token, "POST", drillsPath, drillsPath, drill) == 200, role)
		assert.Equal(t, may, ask(token, "DELETE", drillsPath+"/lap", drillsPath+"/{id}", "") == 204, role)
		assert.Equal(t, may, ask(token, "POST", drillsPath+"/lap/restore", drillsPath+"/{id}/restore", "") == 204, role)
	}
	// Who drives how well is for those who are let in.
	for _, path := range []string{drillsPath, "/api/v1/practice/progress", "/api/v1/practice/runs.csv"} {
		assert.Equal(t, 401, ask("", "GET", path, path, ""), path)
		assert.Equal(t, 200, ask(appToken(t, web, model.RoleReadOnly), "GET", path, path, ""), path)
	}
	for _, path := range []string{"/practice/clock", "/practice/drills", "/practice/progress"} {
		recorder := web.getHttpResponse(path)
		assert.NotEqual(t, 200, recorder.Code, path)
	}
}

func TestPracticeProgressAndTable(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	start := time.Now().Add(-48 * time.Hour)
	for i, driver := range []string{"Noa", "=Tal", "noa"} {
		require.Nil(t, web.arena.Database.CreatePracticeRun(&model.PracticeRun{
			StartedAt: start.Add(time.Duration(i) * time.Hour), Driver: driver, Teams: map[string]int{"R1": 5987},
			Part: "drill:two-minutes", PartName: "Two minutes of cycles", Seconds: 120, PlannedSeconds: 120,
			Score: map[string]float64{}, Marks: make([]float64, 5+i),
			Drill: &model.PracticeDrill{
				Id: "two-minutes", Version: 1, Kind: model.DrillCycles, Finished: true, Targets: []model.PracticeTarget{},
			},
		}))
	}
	const progress, table = "/api/v1/practice/progress", "/api/v1/practice/runs.csv"
	answer := decodeJson(t, appRequest(t, web, description, "GET", progress+"?driver=NOA", progress, "", ""))
	assert.Equal(t, 2.0, answer["runs"])
	exercise := answer["exercises"].([]any)[0].(map[string]any)
	assert.Equal(t, "7 cycles", exercise["best"].(map[string]any)["text"])

	recorder := appRequest(t, web, description, "GET", table, table, "", "")
	rows, err := csv.NewReader(strings.NewReader(recorder.Body.String())).ReadAll()
	require.Nil(t, err)
	require.Len(t, rows, 4)
	assert.Equal(t, "'=Tal", rows[2][2], "a name is no formula")
	recorder = appRequest(t, web, description, "GET", table+"?driver=noa", table, "", "")
	assert.Equal(t, 3, strings.Count(recorder.Body.String(), "\n"))
	assert.Equal(t, 400, appRequest(t, web, description, "GET", table+"?team=x", table, "", "").Code)
}

// Open reading, which a field with accounts has unless somebody turns it off, lets everybody on its network watch. Who
// drives, and how well, is not among it.
func TestDriversAreForPeopleWhoSignIn(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	const practice = "/api/v1/practice"
	for _, path := range []string{"/progress", "/runs.csv"} {
		require.Equal(t, 200, appRequest(t, web, description, "GET", practice+path, practice+path, "", "").Code,
			"without accounts everything is open")
	}
	addTestUsers(t, web, false)
	info := web.fieldInfo()
	info.OpenReading = true
	require.Nil(t, web.arena.Database.UpdateFieldInfo(info))
	require.Nil(t, web.arena.Database.CreatePracticeRun(&model.PracticeRun{
		StartedAt: time.Now(), Driver: "Noa", Note: "Noa was tired", Part: "driving", Teams: map[string]int{"R1": 254},
		Score: map[string]float64{}, Marks: []float64{},
	}))
	web.arena.EventSettings.PracticeDriver = "Noa"
	token := appToken(t, web, model.RoleReadOnly)
	get := func(path, token string, status int) string {
		recorder := appRequest(t, web, description, "GET", path, path, "", token)
		require.Equal(t, status, recorder.Code, path)
		return recorder.Body.String()
	}
	for _, path := range []string{practice, practice + "/runs"} {
		assert.NotContains(t, get(path, "", 200), "Noa", path)
		assert.Contains(t, get(path, token, 200), "Noa", path)
	}
	for _, path := range []string{practice + "/progress", practice + "/runs.csv"} {
		assert.NotContains(t, get(path, "", 401), "Noa", path)
		assert.Contains(t, get(path, token, 200), "Noa", path)
	}
	assert.NotEqual(t, 200, web.getHttpResponse("/practice/progress").Code)
	assert.Equal(t, 200, web.getHttpResponse("/practice/clock").Code)

	// The live messages go by the same rule, on the pages and in the app.
	request := httptest.NewRequest("GET", "/practice/websocket", nil)
	assert.Same(t, web.arena.PracticeNamelessNotifier, web.practiceNotifier(request))
	request.Header.Set("Authorization", "Bearer "+token)
	assert.Same(t, web.arena.PracticeNotifier, web.practiceNotifier(request))
	message, err := json.Marshal(web.arena.Practice().Nameless())
	require.Nil(t, err)
	assert.NotContains(t, string(message), "Noa")
	assert.Contains(t, string(message), `"drivers":[]`)
}

// A drill in normal mode is a clock that started without a check of any robot. Were the field to take the robots over in
// the middle of it, one would be enabled with nobody pressing anything.
func TestDrillAsAClockTakesNoRobots(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.CountdownMode = model.CountdownOff
	web.arena.EventSettings.DriverStationsInControl = true
	require.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 5987}))
	require.Equal(t, 200, web.postHttpResponse("/api/v1/practice/setup",
		`{"teams":{"R1":5987},"part":"drill:ten-cycles"}`).Code)
	require.Equal(t, 200, web.postHttpResponse("/api/v1/practice/start", "").Code)
	web.arena.Update()
	require.Equal(t, field.InMatch, web.arena.MatchState)
	assert.Equal(t, 409, web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":false}`).Code)
	assert.True(t, web.arena.EventSettings.DriverStationsInControl, "a driver station that connects is turned away")
	assert.Nil(t, web.arena.AllianceStations["R1"].DsConn)
	assert.False(t, web.arena.Practice().RobotsHeld)
}
