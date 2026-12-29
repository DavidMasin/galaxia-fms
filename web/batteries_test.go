package web

import (
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Every answer is as docs/openapi.yaml describes it, from adding a battery to deleting it.
func TestBatteriesApi(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	description := loadApiDescription(t)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	ask := func(status int, method, path, described, body string) string {
		if described == "" {
			described = path
		}
		recorder := appRequest(t, web, description, method, path, described, body, admin)
		require.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		return recorder.Body.String()
	}
	const all, one, current = "/api/v1/batteries", "/api/v1/batteries/{id}", "/api/v1/batteries/current"
	assert.Contains(t, ask(200, "GET", all, "", ""), `"batteries":[]`)
	ask(200, "POST", all, "", `{"name":"Red"}`)
	ask(400, "POST", all, "", `{"name":"red"}`)
	ask(200, "POST", all, "", `{"name":"Blue"}`)
	assert.Contains(t, ask(200, "POST", current, "", `{"battery":"1"}`), `"current":{"battery":"1","name":"Red"`)
	assert.Contains(t, ask(200, "GET", all, "", ""), `"next":{"battery":"2","name":"Blue"`)
	ask(404, "POST", current, "", `{"battery":"7"}`)
	ask(400, "POST", current, "", `{}`)
	ask(200, "POST", current, "", `{"same":true}`)
	ask(200, "PATCH", all+"/1", one, `{"note":"<b>loose</b>","bought":"2025-01","charged":true}`)
	ask(400, "PATCH", all+"/1", one, `{"bought":"long ago"}`)
	assert.Contains(t, ask(200, "GET", all+"/1", one, ""), `"bought":"2025-01"`)
	ask(200, "GET", all+"/uses", "", "")
	ask(404, "PATCH", all+"/uses/20261229-180000", all+"/uses/{recording}", `{"battery":"1"}`)
	ask(200, "DELETE", all+"/1", one, "")
	ask(404, "GET", all+"/1", one, "")

	actions := map[string]bool{}
	entries, err := web.arena.Database.GetAuditEntries(0, 200)
	require.NoError(t, err)
	for _, entry := range entries {
		actions[entry.Action] = true
	}
	for _, action := range []string{"battery.add", "battery.current", "battery.change", "battery.delete"} {
		assert.True(t, actions[action], action)
	}
}

func TestWhoMayUseTheBatteries(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	token := func(role model.Role) string { return web.appLogin(t, personOf(role), "password-of-person") }
	admin, team, reader := token(model.RoleAdmin), token(model.RoleTeam), token(model.RoleReadOnly)
	robotOf := func(number int) {
		code, answer := web.callApi(t, "PATCH", "/api/v1/robot/settings", admin, fields{"team": number})
		require.Equal(t, 200, code, answer)
	}
	robotOf(1114)
	code, _ := web.callApi(t, "POST", "/api/v1/batteries", admin, fields{"name": "Theirs"})
	require.Equal(t, 200, code)
	code, _ = web.callApi(t, "GET", "/api/v1/batteries", team, nil)
	assert.Equal(t, 403, code)
	robotOf(254)
	code, answer := web.callApi(t, "POST", "/api/v1/batteries", team, fields{"name": "Ours"})
	require.Equal(t, 200, code)
	assert.Len(t, answer["batteries"], 1)

	for _, one := range []struct {
		who, token, method, path, body string
		status                         int
	}{
		{"nobody", "", "GET", "", "", 401},
		{"a reader", reader, "GET", "", "", 403},
		{"a reader", reader, "POST", "/current", `{"battery":"2"}`, 403},
		{"the team", team, "POST", "/current", `{"battery":"2"}`, 200},
		{"the team", team, "POST", "/current", `{"battery":"1"}`, 404},
		{"the team", team, "GET", "/1", "", 404},
		{"the team", team, "PATCH", "/1", `{"note":"x"}`, 404},
		{"the team", team, "DELETE", "/2", "", 403},
		{"an admin", admin, "GET", "/1", "", 200},
	} {
		headers := map[string]string{"Content-Type": "application/json"}
		if one.token != "" {
			headers["Authorization"] = "Bearer " + one.token
		}
		recorder := web.request(one.method, "/api/v1/batteries"+one.path, one.body, headers)
		assert.Equal(t, one.status, recorder.Code, "%s: %s %s: %s", one.who, one.method, one.path, recorder.Body.String())
	}

	// Another site's page cannot change anything through the browser of somebody who is signed in.
	for _, route := range batteryRoutes {
		if method, path, _ := strings.Cut(route.pattern, " "); method != "GET" {
			recorder := web.requestFrom(method, "http://10.0.100.5:8080"+path, "10.0.100.60", "{}",
				map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
			assert.Equal(t, 403, recorder.Code, route.pattern)
		}
	}
	for _, page := range []string{"/batteries", "/batteries/2", "/batteries/labels"} {
		assert.Equal(t, 200, web.request("GET", page, "", bearer(team)).Code, page)
		assert.Equal(t, 403, web.request("GET", page, "", bearer(reader)).Code, page)
	}
	// Opening a label's address changes nothing.
	assert.Equal(t, "2", web.arena.Batteries.View(0).Current.Battery)
}

// A recording that the robot page made counts for the battery that was in.
func TestABatteryKnowsItsRecordings(t *testing.T) {
	web := setupTestWeb(t)
	robot := readPretendRobot(t, web, "")
	go web.arena.Batteries.Run(t.Context())
	for _, step := range []struct {
		path string
		body any
	}{{"", fields{"name": "1"}}, {"/current", fields{"battery": "1"}}} {
		code, answer := web.callApi(t, "POST", "/api/v1/batteries"+step.path, "", step.body)
		require.Equal(t, http.StatusOK, code, answer)
	}
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 9.5)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool {
		uses, err := web.arena.Batteries.Uses("1", 0, 10)
		return err == nil && len(uses) == 1 && uses[0].Load != nil && *uses[0].Load == 9.5 && *uses[0].Start == 12.5
	}, 15*time.Second, 50*time.Millisecond)
}

// The batteries move with the field, and going back brings the ones from before.
func TestBatteriesInTheBackup(t *testing.T) {
	startPretendFieldApp(t)
	field := func(names ...string) *Web {
		web := setupTestWeb(t)
		ownGames(t, web)
		addTestUsers(t, web, true)
		for _, name := range names {
			_, err := web.arena.Batteries.Add(name)
			require.NoError(t, err)
		}
		return web
	}
	namesOf := func(web *Web) []string {
		names := []string{}
		for _, one := range web.arena.Batteries.View(0).Batteries {
			names = append(names, one.Name)
		}
		return names
	}
	old, next := field("Red", "Blue"), field("Green")
	signIn := func(web *Web) map[string]string {
		return bearer(web.appLogin(t, personOf(model.RoleAdmin), "password-of-person"))
	}
	headers := signIn(old)
	headers["Content-Type"] = "application/x-www-form-urlencoded"
	file := old.request("POST", "/setup/backup/file", "", headers)
	require.Equal(t, 200, file.Code, file.Body.String())

	admin := signIn(next)
	report := reportOf(t, next.sendBackup("/setup/backup/check", file.Body.Bytes(), "", nil, admin))
	assert.Contains(t, report.Parts, backupPart{
		Id: backup.PartBatteries, Name: "The robot's batteries", File: "2 batteries", Here: "1 battery",
	})
	assert.Contains(t, report.Removed, "Batteries that are here and not in the backup: Green")
	assert.Equal(t, []string{"Green"}, namesOf(next), "it only looked")

	reportOf(t, next.sendBackup("/setup/backup/restore", file.Body.Bytes(), "", []string{backup.PartDevices}, admin))
	assert.Equal(t, []string{"Green"}, namesOf(next), "that part was left out")
	reportOf(t, next.sendBackup("/setup/backup/restore", file.Body.Bytes(), "", []string{backup.PartBatteries}, admin))
	assert.Equal(t, []string{"Red", "Blue"}, namesOf(next))

	copies := next.fieldCopies()
	require.NotEmpty(t, copies)
	headers = signIn(next)
	headers["Content-Type"] = "application/x-www-form-urlencoded"
	undo := next.request("POST", "/setup/backup/undo", "file="+copies[0].File, headers)
	require.Equal(t, 200, undo.Code, undo.Body.String())
	assert.Equal(t, []string{"Green"}, namesOf(next))

	// A damaged part refuses the restore before anything changes.
	damaged := strings.Replace(file.Body.String(), `\"name\":\"Red\"`, `\"name\":\"\"`, 1)
	require.NotEqual(t, file.Body.String(), damaged)
	answer := next.sendBackup("/setup/backup/restore", []byte(damaged), "", backup.Parts, signIn(next))
	assert.Equal(t, 409, answer.Code, answer.Body.String())
	assert.Equal(t, []string{"Green"}, namesOf(next))

	// A field without batteries does not take another's away.
	none := field()
	headers = signIn(none)
	headers["Content-Type"] = "application/x-www-form-urlencoded"
	file = none.request("POST", "/setup/backup/file", "", headers)
	require.Equal(t, 200, file.Code)
	admin = signIn(next)
	reportOf(t, next.sendBackup("/setup/backup/restore", file.Body.Bytes(), "", []string{backup.PartBatteries}, admin))
	assert.Equal(t, []string{"Green"}, namesOf(next))
}
