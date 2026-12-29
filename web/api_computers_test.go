package web

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/DavidMasin/galaxia-fms/model"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// computerAsks has a new computer ask the field to work on the robot, and returns its key and how it stands.
func computerAsks(t *testing.T, controller *fieldctl.Controller, name string) (id string, stands func() string) {
	public, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	stands = func() string {
		var answer join.Answer
		for i := 0; i < 2 && answer.State == ""; i++ {
			hello := join.Hello{Key: public, Name: name, Count: answer.Count + 1, Session: answer.Session, Nonce: guard.NewNonce()}
			signed, err := controller.SaysToJoin(join.SignHello(key, hello), "10.0.100.30")
			require.NoError(t, err)
			answer, err = join.OpenAnswer(signed, hello)
			require.NoError(t, err)
		}
		return answer.State
	}
	require.Equal(t, join.Asking, stands())
	return guard.KeyId(public), stands
}

func TestLettingAComputerIn(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	controller := serveTestFieldApp(t)
	controller.Profile.RobotRadio.TeamNumber = 5987
	description := loadApiDescription(t)
	const all, one = "/api/v1/computers", "/api/v1/computers/{key}"
	key, stands := computerAsks(t, controller, "Bob's laptop")
	do := func(headers map[string]string, method, described, body string, status int) map[string]any {
		path := all
		if described == one {
			path += "/" + key
		}
		sent := map[string]string{"Content-Type": "application/json"}
		for name, value := range headers {
			sent[name] = value
		}
		recorder := web.request(method, path, body, sent)
		require.Equal(t, status, recorder.Code, recorder.Body.String())
		description.check(t, method, described, recorder)
		var answer map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer
	}
	signedIn := func(who string) map[string]string { return bearer(web.appLogin(t, who, "password-of-person")) }
	give := func(username string, team int, role model.Role, permissions ...model.Permission) map[string]string {
		hash, err := model.HashPassword("password-of-person")
		require.NoError(t, err)
		require.NoError(t, web.arena.Database.AddUser(&model.User{Username: username, Role: role, Team: team,
			PasswordHash: hash, Extra: permissions}))
		return signedIn(username)
	}
	admin := signedIn(personOf(model.RoleAdmin))
	waiting := do(admin, "GET", all, "", 200)["waiting"].([]any)[0].(map[string]any)
	assert.Equal(t, "Bob's laptop", waiting["name"])
	assert.Equal(t, true, waiting["mayLetIn"])
	for code, count := range map[string]int{waiting["code"].(string): 1, "AAAA-AAAA": 0} {
		recorder := web.request("GET", all+"?code="+code, "", admin)
		require.Equal(t, 200, recorder.Code)
		description.check(t, "GET", all, recorder)
		var found struct {
			Waiting []any
			More    int
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &found))
		assert.Len(t, found.Waiting, count)
		assert.Equal(t, 1-count, found.More)
	}
	yes := fmt.Sprintf(`{"letIn":true,"code":%q,"wants":["robot"],"ends":"tonight"}`, waiting["code"])

	// Nobody but admins and mentors: not by their role, not without a sign-in, not with a program's token, not by an address, and no team
	// account even when it was given.
	for _, role := range model.Roles {
		if role != model.RoleAdmin && role != model.RoleMentor {
			who := signedIn(personOf(role))
			do(who, "GET", all, "", 403)
			do(who, "POST", one, yes, 403)
		}
	}
	do(nil, "GET", all, "", 401)
	do(nil, "POST", one, yes, 401)
	_, token, err := web.arena.Database.CreateApiToken("a program", model.RoleAdmin)
	require.NoError(t, err)
	do(bearer(token), "POST", one, yes, 403)
	web.access.grants = map[string]addressGrant{"10.0.100.20": {Address: "10.0.100.20", Name: "PC", Access: "admin"}}
	assert.Equal(t, 401, web.requestFrom("POST", all+"/"+key, "10.0.100.20", yes, nil).Code)
	both := []model.Permission{model.PermLetIn, model.PermRobot, model.PermRobotCode}
	do(give("team-given", 254, model.RoleTeam, both...), "POST", one, yes, 403)
	// Nobody gives more than they may do themselves; they see who waits, and why they cannot answer.
	half := give("half", 0, model.RoleScorer, model.PermLetIn, model.PermRobot)
	seen := do(half, "GET", all, "", 200)["waiting"].([]any)[0].(map[string]any)
	assert.Equal(t, false, seen["mayLetIn"])
	assert.NotEmpty(t, seen["why"])
	do(half, "POST", one, yes, 403)
	crew := give("crew", 0, model.RoleScorer, both...)
	do(crew, "POST", one, `{"letIn":true,"code":"AAAA-AAAA","wants":["robot","field_mode"]}`, 403)
	assert.Equal(t, join.Asking, stands())

	// The code has to be the one the person saw.
	do(crew, "POST", one, `{"letIn":true,"wants":["robot"]}`, 400)
	do(crew, "POST", one, `{"letIn":true,"code":"AAAA-AAAA","wants":["robot"]}`, 400)
	assert.Equal(t, join.Asking, stands())
	answer := do(crew, "POST", one, yes, 200)
	assert.Empty(t, answer["waiting"])
	computer := answer["computers"].([]any)[0].(map[string]any)
	assert.NotNil(t, computer["until"])
	assert.Equal(t, join.In, stands())
	// The other list, which older apps read, has nothing of it.
	recorder := web.request("GET", "/api/v1/access", "", admin)
	require.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), key)
	assert.NotContains(t, recorder.Body.String(), "Bob's laptop")

	do(crew, "POST", one, `{"letIn":false}`, 400)
	assert.Equal(t, join.In, stands())
	do(crew, "POST", one, `{"letIn":false,"confirm":true}`, 200)
	assert.Equal(t, join.Out, stands())

	entries, err := web.arena.Database.GetAuditEntries(0, 20)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprint(entries), "Bob's laptop: let in to robot until")
	assert.Contains(t, fmt.Sprint(entries), "Bob's laptop: taken off the robot")

	// Where a new computer starts is for everybody, and names nobody.
	recorder = web.request("GET", "/api/v1/join", "", nil)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	description.check(t, "GET", "/api/v1/join", recorder)
	assert.Contains(t, recorder.Body.String(), "http://10.0.100.5:8770/join")
	assert.NotContains(t, recorder.Body.String(), "Bob")

	fieldAppUrl = "http://127.0.0.1:1"
	do(crew, "GET", all, "", 502)
}

func TestComputersWithoutAccounts(t *testing.T) {
	web := setupTestWeb(t)
	controller := serveTestFieldApp(t)
	assert.Equal(t, 403, web.requestFrom("GET", "/api/v1/computers", "10.0.100.60", "", nil).Code)
	// Whoever sits at the field's own computer may, and hears at once that somebody waits.
	server, address := web.startTestServer()
	defer server.Close()
	response, err := http.Get(strings.Replace(address, "ws://", "http://", 1) + "/api/v1/computers")
	require.NoError(t, err)
	response.Body.Close()
	assert.Equal(t, 200, response.StatusCode)
	computerAsks(t, controller, "Bob")
	conn, _, err := gorillawebsocket.DefaultDialer.Dial(address+"/api/v1/app/live", nil)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	for {
		_, message, err := conn.ReadMessage()
		require.NoError(t, err)
		if strings.HasPrefix(string(message), `{"type":"computers"`) {
			assert.Contains(t, string(message), `"waiting":1`)
			return
		}
	}
}

func TestHowManyComputersWait(t *testing.T) {
	setupTestWeb(t)
	controller := serveTestFieldApp(t)
	var waiting waitingComputers
	assert.Equal(t, 0, waiting.now(t.Context()))
	computerAsks(t, controller, "Bob")
	assert.Equal(t, 0, waiting.now(t.Context()), "the field app is asked once for everybody who looks")
	waiting.at = time.Now().Add(-computersCheckPeriod)
	assert.Equal(t, 1, waiting.now(t.Context()))
}

func TestAStrangerFindsThePageForNewComputers(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	request := httptest.NewRequest("GET", "/join", nil)
	request.Host = "10.0.100.5:8080"
	recorder := httptest.NewRecorder()
	web.newHandler().ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusFound, recorder.Code)
	assert.Equal(t, "http://10.0.100.5:8770/join", recorder.Header().Get("Location"))
}
