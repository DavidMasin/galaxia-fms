package web

import (
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appRequest sends a request as the app does and holds the answer to the API's description.
func appRequest(
	t *testing.T, web *Web, description *apiDescription, method, path, describedPath, body, token string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://10.0.100.5:8080"+path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	web.newHandler().ServeHTTP(recorder, request)
	description.check(t, method, describedPath, recorder)
	return recorder
}

func appToken(t *testing.T, web *Web, role model.Role) string {
	_, token, err := web.arena.Database.CreateApiToken("test "+string(role), role)
	require.NoError(t, err)
	return token
}

func TestAppStop(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	stop := func(body string) map[string]any {
		recorder := appRequest(t, web, description, "POST", "/api/v1/stop", "/api/v1/stop", body, "")
		assert.Equal(t, 200, recorder.Code, recorder.Body.String())
		return decodeJson(t, recorder)
	}

	// Nothing runs, so there is nothing to stop, and saying so is no error.
	assert.Equal(t, true, stop(`{"target": "match"}`)["stopped"])
	assert.Equal(t, true, stop(`{"target": "R1"}`)["stopped"])
	assert.False(t, web.arena.AllianceStations["R1"].EStop)

	web.arena.MatchState = field.InMatch
	for range 2 {
		answer := stop(`{"target": "B2"}`)
		assert.Equal(t, true, answer["stopped"])
		assert.Equal(t, "in_match", answer["state"])
	}
	assert.True(t, web.arena.AllianceStations["B2"].EStop)
	assert.False(t, web.arena.AllianceStations["B1"].EStop)

	// With the driver stations in control Galaxia's stops reach no robot, and the app must not say otherwise.
	web.arena.EventSettings.DriverStationsInControl = true
	assert.Equal(t, false, stop(`{"target": "B2"}`)["stopped"])
	web.arena.EventSettings.DriverStationsInControl = false

	for range 2 {
		answer := stop(`{"target": "match"}`)
		assert.Equal(t, true, answer["stopped"])
		assert.Equal(t, "post_match", answer["state"])
	}

	for _, body := range []string{
		`{}`, `{"target": "R9"}`, `{"target": "match", "kind": "astop"}`, `{"target": "R1", "kind": "nap"}`, `stop`,
	} {
		recorder := appRequest(t, web, description, "POST", "/api/v1/stop", "/api/v1/stop", body, "")
		assert.Equal(t, 400, recorder.Code, body)
	}
}

func TestAppPermissions(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.AdminPassword = "password"
	tokens := map[model.Role]string{}
	for _, role := range model.Roles {
		tokens[role] = appToken(t, web, role)
	}
	stoppers := []model.Role{
		model.RoleMentor, model.RoleProgrammer, model.RoleDriver, model.RoleAdmin, model.RoleOperator, model.RoleTechnician, model.RoleScorer, model.RoleReferee,
	}
	runners := []model.Role{model.RoleAdmin, model.RoleMentor, model.RoleOperator}
	for _, test := range []struct {
		method, path, described, body string
		allowed                       []model.Role
	}{
		{"POST", "/api/v1/stop", "/api/v1/stop", `{"target": "match"}`, stoppers},
		{"POST", "/api/v1/match/signal_reset", "/api/v1/match/{command}", ``, runners},
		{
			"POST", "/api/v1/match/audience_display", "/api/v1/match/{command}", `{"data": "blank"}`, runners,
		},
		{"PATCH", "/api/v1/teams/1", "/api/v1/teams/{id}", `{}`, []model.Role{model.RoleAdmin}},
	} {
		recorder := appRequest(t, web, description, test.method, test.path, test.described, test.body, "")
		assert.Equal(t, 401, recorder.Code, test.path)
		for _, role := range model.Roles {
			recorder = appRequest(t, web, description, test.method, test.path, test.described, test.body, tokens[role])
			allowed := false
			for _, candidate := range test.allowed {
				allowed = allowed || candidate == role
			}
			assert.Equal(t, !allowed, recorder.Code == 403, "%s as %s: %d", test.path, role, recorder.Code)
		}
	}
}

func TestAppMatchCommands(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	match := model.Match{Type: model.Practice, TypeOrder: 1, ShortName: "P1", LongName: "Practice 1"}
	require.NoError(t, web.arena.Database.CreateMatch(&match))
	send := func(command, body string) *httptest.ResponseRecorder {
		return appRequest(t, web, description, "POST", "/api/v1/match/"+command, "/api/v1/match/{command}", body, "")
	}

	recorder := send("load", `{"data": {"MatchId": 1}, "onMatch": 0}`)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.Equal(t, match.Id, web.arena.CurrentMatch.Id)

	// The person was still looking at the match before.
	recorder = send("load", `{"data": {"MatchId": 0}, "onMatch": 0}`)
	assert.Equal(t, 409, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Practice 1")

	// The reason why a match cannot start is told.
	recorder = send("start", `{"data": {"MuteMatchSounds": true}, "onMatch": 1}`)
	assert.Equal(t, 409, recorder.Code)
	assert.NotEmpty(t, decodeJson(t, recorder)["error"])

	assert.Equal(t, 200, send("bypass", `{"data": "R1"}`).Code)
	assert.True(t, web.arena.AllianceStations["R1"].Bypass)
	assert.Equal(t, 200, send("audience_display", `{"data": "logo"}`).Code)
	assert.Equal(t, "logo", web.arena.AudienceDisplayMode)
	assert.Equal(t, 409, send("bypass", ``).Code)
	assert.Equal(t, 404, send("fly", ``).Code)
	assert.Equal(t, 400, send("load", `{`).Code)

	// Each command is one that Match Play knows.
	for name, command := range appMatchCommands {
		if err := web.matchPlayCommand(command, nil); err != nil {
			assert.NotContains(t, err.Error(), "Invalid message type", name)
		}
	}
}

func TestAppTeams(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	send := func(method, path, body string) *httptest.ResponseRecorder {
		described := "/api/v1/teams"
		if path != described {
			described += "/{id}"
		}
		return appRequest(t, web, description, method, path, described, body, "")
	}
	assert.Equal(t, 201, send("POST", "/api/v1/teams", `{"id": 5987, "nickname": "Galaxia"}`).Code)
	assert.Equal(t, 409, send("POST", "/api/v1/teams", `{"id": 5987}`).Code)
	assert.Equal(t, 400, send("POST", "/api/v1/teams", `{}`).Code)
	assert.Equal(t, 200, send("PATCH", "/api/v1/teams/5987", `{"city": "Haifa"}`).Code)
	team, err := web.arena.Database.GetTeamById(5987)
	require.NoError(t, err)
	assert.Equal(t, "Galaxia", team.Nickname)
	assert.Equal(t, "Haifa", team.City)
	assert.Equal(t, 404, send("PATCH", "/api/v1/teams/1", `{}`).Code)
	assert.Equal(t, 204, send("DELETE", "/api/v1/teams/5987", ``).Code)
	assert.Equal(t, 404, send("DELETE", "/api/v1/teams/5987", ``).Code)

	require.NoError(t, web.arena.Database.CreateMatch(&model.Match{Type: model.Qualification, TypeOrder: 1}))
	assert.Equal(t, 409, send("POST", "/api/v1/teams", `{"id": 254}`).Code)
}

func TestAppLive(t *testing.T) {
	web := setupTestWeb(t)
	require.NoError(t, web.arena.Database.CreateTeam(&model.Team{Id: 5987, WpaKey: "secretkey"}))
	require.NoError(t, web.arena.SubstituteTeams(5987, 0, 0, 0, 0, 0))
	server, address := web.startTestServer()
	defer server.Close()
	conn, response, err := gorillawebsocket.DefaultDialer.Dial(address+"/api/v1/app/live", nil)
	require.NoError(t, err)
	defer conn.Close()
	assert.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)
	require.NoError(t, conn.WriteJSON(map[string]any{"type": "ping"}))

	waiting := map[string]bool{
		"game": true, "matchLoad": true, "matchTime": true, "arenaStatus": true, "realtimeScore": true,
		"scorePosted": true, "scoringStatus": true, "audienceDisplayMode": true, "allianceStationDisplayMode": true,
		"eventStatus": true, "practiceQueue": true, "pong": true,
	}
	for len(waiting) > 0 {
		_, message, err := conn.ReadMessage()
		require.NoError(t, err, "still waiting for %v", waiting)
		assert.NotContains(t, string(message), "secretkey")
		for name := range waiting {
			if strings.HasPrefix(string(message), `{"type":"`+name+`"`) {
				delete(waiting, name)
			}
		}
	}
}

func TestAppTeamStopsOnlyItsOwnRobot(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	addTestUsers(t, web, false)
	token := web.appLogin(t, personOf(model.RoleTeam), "password-of-person")
	web.arena.AllianceStations["R1"].Team = &model.Team{Id: 254}
	web.arena.AllianceStations["B1"].Team = &model.Team{Id: 1114}
	web.arena.MatchState = field.InMatch
	for target, code := range map[string]int{"R1": 200, "B1": 403, "R2": 403, "match": 403} {
		body := `{"target": "` + target + `"}`
		recorder := appRequest(t, web, description, "POST", "/api/v1/stop", "/api/v1/stop", body, token)
		assert.Equal(t, code, recorder.Code, target)
	}
	assert.True(t, web.arena.AllianceStations["R1"].EStop)
	assert.False(t, web.arena.AllianceStations["B1"].EStop)
	assert.Equal(t, field.InMatch, web.arena.MatchState)
}

func TestAppBackup(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	web.arena.EventSettings.AdminPassword = "password"
	backup := func(role model.Role) *httptest.ResponseRecorder {
		return appRequest(t, web, description, "POST", "/api/v1/backup", "/api/v1/backup", "", appToken(t, web, role))
	}
	assert.Equal(t, 403, backup(model.RoleOperator).Code)

	recorder := backup(model.RoleAdmin)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	path := decodeJson(t, recorder)["path"].(string)
	t.Cleanup(func() { _ = os.Remove(path) })
	assert.True(t, filepath.IsAbs(path))
	copied, err := model.OpenDatabase(path)
	require.NoError(t, err)
	defer copied.Close()
	settings, err := copied.GetEventSettings()
	require.NoError(t, err)
	assert.Equal(t, web.arena.EventSettings.Name, settings.Name)
}

func TestCameraPicture(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	look := func(name, token string) *httptest.ResponseRecorder {
		return appRequest(t, web, description, "GET", "/api/v1/cameras/127.0.0.1/"+name+"/picture",
			"/api/v1/cameras/{address}/{name}/picture", "", token)
	}
	jpeg := "\xff\xd8\xff\xe0picture"
	answer := http.StatusOK
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/picture/pi", r.URL.Path)
		assert.Empty(t, r.Header.Get("Authorization"), "the sign-in is the FMS's business")
		w.WriteHeader(answer)
		_, _ = w.Write([]byte(jpeg))
	}))
	defer receiver.Close()
	_, port, err := net.SplitHostPort(receiver.Listener.Addr().String())
	require.NoError(t, err)
	defer func(before string) { cameraPort = before }(cameraPort)
	cameraPort = port
	_, err = web.cameras.take("127.0.0.1", cameraReport{Cameras: []reportedCamera{
		{Name: "pi", Live: true}, {Name: "gone"},
	}})
	require.NoError(t, err)

	// While no logins are needed everybody may do everything, but not see people.
	assert.Equal(t, 401, look("pi", "").Code)

	web.arena.EventSettings.AdminPassword = "password"
	assert.Equal(t, 401, look("pi", "").Code)
	for _, role := range []model.Role{model.RoleTeam, model.RoleReadOnly, model.RoleScorer} {
		assert.Equal(t, 403, look("pi", appToken(t, web, role)).Code, role)
	}
	token := appToken(t, web, model.RoleTechnician)
	recorder := look("pi", token)
	assert.Equal(t, 200, recorder.Code)
	assert.Equal(t, jpeg, recorder.Body.String())
	assert.Equal(t, 404, look("gone", token).Code)
	assert.Equal(t, 404, look("other", token).Code)

	answer = http.StatusForbidden
	recorder = look("pi", token)
	assert.Equal(t, 502, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "viewers")
	answer, jpeg = http.StatusOK, "<html>"
	assert.Equal(t, 502, look("pi", token).Code)
}

// iOS keeps an answer that may be kept in a file, together with the token of its request.
func TestAnAnswerToATokenIsNotKept(t *testing.T) {
	web := setupTestWeb(t)
	token := appToken(t, web, model.RoleAdmin)
	for _, path := range []string{"/api/v1/match", "/api/v1/devices", "/api/v1/cameras", "/api/v1/auth", "/api/v1/none"} {
		headers := map[string]string{"Authorization": "Bearer " + token}
		assert.Equal(t, "no-store", web.request("GET", path, "", headers).Header().Get("Cache-Control"), path)
	}
}
