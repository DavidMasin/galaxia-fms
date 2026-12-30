package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotlog/pretendrobot"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"strings"
	"testing"
	"time"
)

// Every answer about the robot's own logs is as docs/openapi.yaml describes it, and only who may choose the robot may
// have them fetched.
func TestRobotOwnLogsApi(t *testing.T) {
	secrets.Base = t.TempDir()
	defer func() { secrets.Base = "" }()
	server := &pretendrobot.Server{Logs: t.TempDir(), User: "systemcore", Password: "pit-Password"}
	address, err := server.Listen("127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	_, port, _ := net.SplitHostPort(address)

	web := setupTestWeb(t)
	description := loadApiDescription(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	reader := web.appLogin(t, personOf(model.RoleTeam), "password-of-person")
	robot := readPretendRobot(t, web, admin)
	said := ""
	ask := func(token string, status int, method, path, described, body string) map[string]any {
		if described == "" {
			described = path
		}
		answer := appRequest(t, web, description, method, "/api/v1/robot"+path, "/api/v1/robot"+described, body, token)
		require.Equal(t, status, answer.Code, "%s %s: %s", method, path, answer.Body.String())
		said += answer.Body.String()
		found := map[string]any{}
		_ = json.Unmarshal(answer.Body.Bytes(), &found)
		return found
	}
	assert.Equal(t, false, ask(admin, 200, "GET", "/own-logs", "", "")["on"])
	ask(reader, 403, "PATCH", "/own-logs", "", `{"on":true}`)
	ask(reader, 403, "POST", "/own-logs/check", "", "")
	ask(admin, 409, "POST", "/own-logs/check", "", "")
	ask(admin, 400, "PATCH", "/own-logs", "", `{"mostBytes":1}`)

	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Recording != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(1100 * time.Millisecond) // A shorter one is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDisabled)
	require.Eventually(t, func() bool { return web.arena.Robot.Status().Newest != nil }, 10*time.Second, 10*time.Millisecond)
	path, described := "/recordings/"+web.arena.Robot.Status().Newest.Id, "/recordings/{id}"
	ask(admin, 400, "POST", path+"/own-log", described+"/own-log", "")
	on := ask(admin, 200, "PATCH", "/own-logs", "",
		fmt.Sprintf(`{"on":true,"user":"systemcore","password":"pit-Password","port":%s}`, port))
	assert.Equal(t, true, on["hasPassword"])
	assert.Equal(t, "waiting", ask(admin, 200, "POST", path+"/own-log", described+"/own-log", "")["ownLog"].(fields)["state"])
	ask(admin, 404, "GET", path+"/own.wpilog", described+"/own.wpilog", "")
	require.Eventually(t, func() bool { return web.arena.Robot.OwnLogStatus().Holds == "" }, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, "systemcore", ask(admin, 200, "POST", "/own-logs/check", "", "")["signedInAs"])

	assert.NotContains(t, said, "pit-Password")
	entries, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	log, _ := json.Marshal(entries)
	assert.True(t, strings.Contains(string(log), "robot.own_logs"))
	assert.NotContains(t, string(log), "pit-Password")
	assert.Empty(t, robot.Writes(), "something was written to the robot")
}
