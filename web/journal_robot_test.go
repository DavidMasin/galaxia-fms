package web

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/codejournal"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// watchCode runs the journal of the robot's code until the test ends.
func watchCode(t *testing.T, web *Web) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		web.codeJournal.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// The whole way: a pretended robot, a recording of it, the journal, the page of the evening and its PDF, as each of the
// people sees them.
func TestCodeJournal(t *testing.T) {
	web := setupTestWeb(t)
	description := loadApiDescription(t)
	addTestUsers(t, web, false)
	require.NoError(t, web.arena.Journal.Start())
	t.Cleanup(web.arena.Journal.Stop)
	web.codeJournal.Computers = func(context.Context) ([]string, error) { return []string{"Dana's laptop"}, nil }
	watchCode(t, web)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	team := web.appLogin(t, personOf(model.RoleTeam), "password-of-person")
	reader := web.appLogin(t, personOf(model.RoleReadOnly), "password-of-person")
	ask := func(status int, method, path, described, body, token string) fields {
		t.Helper()
		recorder := appRequest(t, web, description, method, path, described, body, token)
		require.Equal(t, status, recorder.Code, "%s %s: %s", method, path, recorder.Body.String())
		answer := fields{}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer
	}
	const code, journal, one = "/api/v1/robot/code", "/api/v1/robot/code/journal", "/api/v1/robot/code/journal/{id}"
	const tonight = "/api/v1/robot/tonight"
	robot := readPretendRobot(t, web, admin)
	assert.Nil(t, ask(200, "GET", code, code, "", admin)["running"], "nothing is known in the first seconds")
	robot.Set("/Galaxia/Code/GitMessage", "string", "", "<b>Tune</b> the arm")
	robot.Set("/Galaxia/Code/BuiltOn", "string", "", "DANA-LAPTOP")
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	robot.Set("/SmartDashboard/Alerts/errors", "string[]", "", []any{"CAN bus"})
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool {
		starts, running := web.codeJournal.Starts()
		return running != "" && starts[0].Computers != nil && web.arena.Robot.Status().Newest != nil
	}, 15*time.Second, 20*time.Millisecond)

	running := ask(200, "GET", code, code, "", admin)["running"].(fields)
	assert.Equal(t, "012345678", running["version"])
	assert.Equal(t, "first", running["kind"])
	assert.Equal(t, "<b>Tune</b> the arm", running["message"])
	assert.Equal(t, "DANA-LAPTOP", running["builtOn"])
	assert.Equal(t, []any{"Dana's laptop"}, running["computers"])
	assert.Len(t, running["recordings"], 1)
	assert.Nil(t, ask(200, "GET", code, code, "", team)["running"].(fields)["computers"], "a team is not told who else is let in")

	path := journal + "/" + running["id"].(string)
	noted := ask(200, "PATCH", path, one, `{"note":"tuned the arm"}`, team)
	assert.Equal(t, "tuned the arm", noted["note"])
	assert.NotEmpty(t, noted["by"])
	ask(400, "PATCH", path, one, `{}`, admin)
	ask(404, "PATCH", journal+"/20200101-000000", one, `{"note":"x"}`, admin)
	assert.Len(t, ask(200, "GET", journal, journal, "", admin)["entries"], 1)
	assert.Len(t, ask(200, "GET", journal+"?day=today", journal, "", admin)["entries"], 1)
	assert.Empty(t, ask(200, "GET", journal+"?before="+running["id"].(string), journal, "", admin)["entries"])
	ask(400, "GET", journal+"?day=yesterday", journal, "", admin)

	web.arena.Do(func() {
		require.NoError(t, web.arena.Database.AddAuditEntry(&model.AuditEntry{At: time.Now(), Who: "David",
			Action: "access.computer", Detail: "Dana's laptop: let in to robot", Ok: true}))
		require.NoError(t, web.arena.Database.AddAuditEntry(&model.AuditEntry{At: time.Now(), Who: "David",
			Action: "access.computer", Detail: "Other: let in to robot", Ok: false}))
	})
	evening := ask(200, "GET", tonight, tonight, "", admin)
	assert.Equal(t, 1.0, evening["starts"])
	assert.Equal(t, 1.0, evening["enables"])
	assert.False(t, evening["fromRecordings"].(bool))
	assert.Greater(t, evening["secondsDriven"], 1.0)
	assert.Equal(t, "CAN bus", evening["faults"].([]any)[0].(fields)["text"])
	assert.Len(t, evening["letIn"], 1)
	assert.Nil(t, ask(200, "GET", tonight, tonight, "", team)["letIn"])
	assert.Empty(t, ask(200, "GET", tonight+"?day=2020-01-01", tonight, "", admin)["code"])
	ask(400, "GET", tonight+"?day=../../event", tonight, "", admin)

	pdf := web.request("GET", "/reports/pdf/tonight", "", bearer(admin))
	assert.Equal(t, 200, pdf.Code)
	assert.True(t, strings.HasPrefix(pdf.Body.String(), "%PDF"))
	assert.Equal(t, 400, web.request("GET", "/reports/pdf/tonight?day="+url.QueryEscape("x\"\n"), "", bearer(admin)).Code)

	for _, route := range codeJournalRoutes {
		method, described, _ := strings.Cut(route.pattern, " ")
		path := strings.Replace(described, "{id}", running["id"].(string), 1)
		assert.Equal(t, 403, web.request(method, path, "{}", bearer(reader)).Code, route.pattern)
		if strings.HasPrefix(described, "/api/") {
			assert.Equal(t, 401, web.request(method, path, "{}", nil).Code, route.pattern)
		} else {
			assert.NotEqual(t, 200, web.request(method, path, "", nil).Code, route.pattern)
		}
		if method != "GET" {
			recorder := web.requestFrom(method, "http://10.0.100.5:8080"+path, "10.0.100.60", "{}",
				map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
			assert.Equal(t, 403, recorder.Code, route.pattern)
		}
	}
	for _, page := range []string{"/robot/code", "/tonight"} {
		assert.Equal(t, 200, web.request("GET", page, "", bearer(team)).Code, page)
		assert.Equal(t, 403, web.request("GET", page, "", bearer(reader)).Code, page)
	}
	// Another team's robot is read now: the team sees nothing of it.
	status, _ := web.callApi(t, "PATCH", "/api/v1/robot/settings", admin, fields{"team": 1114})
	require.Equal(t, 200, status)
	for _, route := range codeJournalRoutes {
		method, described, _ := strings.Cut(route.pattern, " ")
		path := strings.Replace(described, "{id}", running["id"].(string), 1)
		assert.Equal(t, http.StatusForbidden, web.request(method, path, "{}", bearer(team)).Code, route.pattern)
	}
	entries, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	notes := 0
	for _, entry := range entries {
		if entry.Action == "robot.code.note" {
			notes++
		}
	}
	assert.Equal(t, 1, notes)
	assert.Empty(t, robot.Writes(), "something was written to the robot")
}

func TestWordsOfTheEvening(t *testing.T) {
	assert.Equal(t, []string{"45 s", "2 min 05 s", "1 h 01 min"}, []string{lengthOf(45), lengthOf(125), lengthOf(3661)})
	assert.Equal(t, "Code that does not say which it is", codeName(codejournal.Entry{}))
	assert.Equal(t, "a1, arm, with changes not committed", codeName(codejournal.Entry{Version: "a1", Branch: "arm", Changed: true}))
}
