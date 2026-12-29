package web

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/nt4"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	pretendDisabled = int64(0)
	pretendDriving  = int64(1)
)

// readPretendRobot has the FMS read a robot that the test drives.
func readPretendRobot(t *testing.T, web *Web, token string) *nt4.Server {
	robot := nt4.NewServer()
	server := httptest.NewServer(robot)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		web.arena.Robot.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		server.Close()
	})
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 12.5)
	robot.Set("/Robot/Metadata/GitSHA", "string", "", "0123456789abcdef")
	robot.Set("/Robot/Arm/Angle", "double", "deg", 10.0)
	code, answer := web.callApi(t, "PATCH", "/api/v1/robot/settings", token, fields{
		"team": 254, "address": strings.TrimPrefix(server.URL, "http://"), "pins": []string{"/Robot/Arm/Angle"},
		"limits": []fields{{"name": "Arm", "topic": "/Robot/Arm/Angle", "kind": "above", "value": 50}},
	})
	require.Equal(t, 200, code, answer)
	require.Eventually(t, func() bool {
		status := web.arena.Robot.Status()
		return status.Enabled != nil && status.Battery != nil
	}, 10*time.Second, 10*time.Millisecond)
	return robot
}

// Every answer of the robot's API is as docs/openapi.yaml describes it, through a recording from its start to its end.
func TestRobotApi(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	ask := func(status int, method, path, described, body string) map[string]any {
		if described == "" {
			described, _, _ = strings.Cut(path, "?")
		}
		recorder := appRequest(t, web, description, method, "/api/v1/robot"+path, "/api/v1/robot"+described, body, "")
		require.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		answer := map[string]any{}
		_ = json.Unmarshal(recorder.Body.Bytes(), &answer)
		return answer
	}
	// Before any robot is chosen.
	assert.Nil(t, ask(200, "GET", "", "", "")["enabled"])
	ask(409, "POST", "/marks", "", `{"text":"nothing goes on"}`)
	ask(409, "POST", "/record", "", `{"on":true}`)

	robot := readPretendRobot(t, web, "")
	ask(400, "POST", "/record", "", `{}`)
	ask(400, "PATCH", "/settings", "", `{"limits":[{"topic":"/x","kind":"sideways"}]}`)
	ask(400, "PATCH", "/settings", "", `{"address":"http://example.com/x"}`)
	assert.Equal(t, 12.5, ask(200, "GET", "", "", "")["battery"])
	assert.Equal(t, 1.0, ask(200, "GET", "/values?search=arm+angle", "", "")["total"])
	ask(200, "GET", "/history?name=/Robot/Arm/Angle&seconds=5", "", "")
	ask(400, "GET", "/history?"+strings.Repeat("name=/x&", 13), "", "")

	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	robot.Set("/Robot/Arm/Angle", "double", "deg", 80.0)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	id := ask(200, "POST", "/marks", "", `{"text":"<b>it shook</b>","ago":0.1}`)["recording"].(string)
	recordingPath := func(rest string) (string, string) { return "/recordings/" + id + rest, "/recordings/{id}" + rest }
	path, described := recordingPath("")
	ask(409, "DELETE", path, described, "")
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Newest != nil }, 10*time.Second, 10*time.Millisecond)

	recording := ask(200, "GET", path, described, "")
	assert.Equal(t, "disabled", recording["end"])
	assert.Len(t, recording["marks"], 1)
	assert.Len(t, ask(200, "GET", "/recordings?limit=5", "", "")["recordings"], 1)
	assert.Empty(t, ask(200, "GET", "/recordings?starred=1", "", "")["recordings"])
	changed := ask(200, "PATCH", path, described, `{"title":"Arm","result":"good","starred":true}`)
	assert.Equal(t, "good", changed["result"])
	ask(400, "PATCH", path, described, `{"result":"splendid"}`)
	for _, part := range []string{"/values", "/series", "/log.csv", "/log.wpilog"} {
		path, described := recordingPath(part)
		query := map[string]string{"/series": "?name=/Robot/Arm/Angle&from=0.05&to=9", "/log.csv": "?name=/Robot/Arm/Angle"}[part]
		ask(200, "GET", path+query, described, "")
		ask(404, "GET", "/recordings/20200101-000000"+part+query, described, "")
	}
	ask(404, "GET", "/recordings/..%2f..%2fevent.db", "/recordings/{id}", "")
	require.Equal(t, "Dana", ask(200, "POST", "/holder", "", `{"name":"Dana","note":"arm"}`)["holder"].(fields)["name"])
	assert.Nil(t, ask(200, "POST", "/holder", "", `{"name":""}`)["holder"])
	ask(204, "DELETE", path, described, "")
	ask(404, "GET", path, described, "")
	assert.Empty(t, robot.Writes(), "something was written to the robot")
}

// Who may see the robot, and who may choose it. A team's account sees its own team's robot and recordings alone.
func TestWhoMaySeeTheRobot(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	robot := readPretendRobot(t, web, admin)
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Newest != nil }, 10*time.Second, 10*time.Millisecond)
	id := web.arena.Robot.Status().Newest.Id

	team := web.appLogin(t, personOf(model.RoleTeam), "password-of-person")
	reader := web.appLogin(t, personOf(model.RoleReadOnly), "password-of-person")
	const recording, one = "/api/v1/robot/recordings/", "/api/v1/robot/recordings/{id}"
	type attempt struct {
		who, token, method, path, described, body string
		status                                    int
	}
	attempts := []attempt{
		{"the team", team, "PATCH", "/api/v1/robot/settings", "", `{"pins":["/Robot/Arm/Angle"]}`, 200},
		{"the team", team, "PATCH", "/api/v1/robot/settings", "", `{"address":"localhost:1"}`, 403},
		{"the team", team, "PATCH", "/api/v1/robot/settings", "", `{"team":1114}`, 403},
		{"the team", team, "DELETE", recording + id, one, "", 403},
		{"the team", team, "PATCH", recording + id, one, `{"starred":true}`, 200},
		{"the team", team, "POST", "/api/v1/robot/holder", "", `{"name":"Dana"}`, 200},
	}
	for _, route := range robotRoutes {
		method, described, _ := strings.Cut(route.pattern, " ")
		path := strings.Replace(described, "{id}", id, 1)
		attempts = append(attempts, attempt{"nobody", "", method, path, described, "{}", 401},
			attempt{"a reader", reader, method, path, described, "{}", 403})
		if method == "GET" {
			query := "?name=/Robot/Arm/Angle"
			attempts = append(attempts, attempt{"the team", team, method, path + query, described, "", 200})
		}
	}
	for _, one := range attempts {
		if one.described == "" {
			one.described = one.path
		}
		recorder := appRequest(t, web, description, one.method, one.path, one.described, one.body, one.token)
		assert.Equal(t, one.status, recorder.Code, "%s: %s %s: %s", one.who, one.method, one.path, recorder.Body.String())
	}
	pageOf := func(token string) int { return web.request("GET", "/robot", "", bearer(token)).Code }
	assert.Equal(t, []int{200, 200, 403}, []int{pageOf(admin), pageOf(team), pageOf(reader)})

	// The same robot, read as another team's: team 254 sees neither that nor, by its id, a recording of the other.
	code, _ := web.callApi(t, "PATCH", "/api/v1/robot/settings", admin, fields{"team": 1114})
	require.Equal(t, 200, code)
	for _, path := range []string{"", "/values", "/recordings", "/recordings/" + id} {
		code, _ = web.callApi(t, "GET", "/api/v1/robot"+path, team, nil)
		assert.Equal(t, 403, code, path)
	}
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Connected }, 10*time.Second, 10*time.Millisecond)
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Newest.Team == 1114 }, 10*time.Second, 10*time.Millisecond)
	others := web.arena.Robot.Status().Newest.Id
	code, _ = web.callApi(t, "PATCH", "/api/v1/robot/settings", admin, fields{"team": 254})
	require.Equal(t, 200, code)
	for _, part := range []string{"", "/values", "/series", "/log.wpilog", "/log.csv"} {
		assert.Equal(t, 404, web.request("GET", recording+others+part, "", bearer(team)).Code, part)
		assert.Equal(t, 200, web.request("GET", recording+id+part+"?name=/Robot/Arm/Angle", "", bearer(team)).Code, part)
	}
	code, answer := web.callApi(t, "GET", "/api/v1/robot/recordings", team, nil)
	require.Equal(t, 200, code)
	assert.Len(t, answer["recordings"], 1)

	// Another site's page cannot change anything through the browser of somebody who is signed in.
	for _, route := range robotRoutes {
		if method, path, _ := strings.Cut(route.pattern, " "); method != "GET" {
			recorder := web.requestFrom(method, "http://10.0.100.5:8080"+path, "10.0.100.60", "{}",
				map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
			assert.Equal(t, 403, recorder.Code, route.pattern)
			assert.Contains(t, recorder.Body.String(), "other sites", route.pattern)
		}
	}

	// What people did is in the activity log.
	actions := map[string]bool{}
	entries, err := web.arena.Database.GetAuditEntries(0, 200)
	require.NoError(t, err)
	for _, entry := range entries {
		actions[entry.Action] = true
	}
	for _, action := range []string{"robot.settings", "robot.holder", "robot.recording.notes"} {
		assert.True(t, actions[action], action)
	}
}

// The phone hears of the robot on its live connection, but not one whose account may not see it.
func TestRobotOnTheLiveConnection(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	server, address := web.startTestServer()
	defer server.Close()
	for role, sees := range map[model.Role]bool{
		model.RoleTechnician: true, model.RoleTeam: false, model.RoleReadOnly: false,
	} {
		token := web.appLogin(t, personOf(role), "password-of-person")
		header := map[string][]string{"Authorization": {"Bearer " + token}}
		conn, _, err := gorillawebsocket.DefaultDialer.Dial(address+"/api/v1/app/live", header)
		require.NoError(t, err)
		saw := false
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(700*time.Millisecond)))
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				break
			}
			saw = saw || strings.HasPrefix(string(message), `{"type":"robot"`)
		}
		assert.Equal(t, sees, saw, role)
		assert.NoError(t, conn.Close())
	}
}

// The field app says which team normal mode is for.
func TestFieldAppTeam(t *testing.T) {
	before := fieldAppUrl
	defer func() { fieldAppUrl = before }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET /api/access", r.Method+" "+r.URL.Path)
		writeJson(w, http.StatusOK, fieldctl.AccessView{RobotTeam: 5987})
	}))
	fieldAppUrl = server.URL
	team, err := askFieldAppTeam()
	assert.NoError(t, err)
	assert.Equal(t, 5987, team)
	server.Close()
	_, err = askFieldAppTeam()
	assert.Error(t, err)
}
