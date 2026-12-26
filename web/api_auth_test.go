package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// callApi sends JSON as the app does and returns the status and the answer.
func (web *Web) callApi(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	data := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		require.Nil(t, err)
		data = string(encoded)
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	recorder := web.request(method, path, data, headers)
	var answer map[string]any
	if recorder.Body.Len() > 0 {
		require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &answer), "%s %s: %s", method, path, recorder.Body.String())
	}
	return recorder.Code, answer
}

type fields = map[string]any

// appLogin signs the app in and returns its token.
func (web *Web) appLogin(t *testing.T, username, password string) string {
	code, answer := web.callApi(
		t, "POST", "/api/v1/auth/login", "", fields{"username": username, "password": password, "device": "iPhone"},
	)
	require.Equal(t, 200, code, answer)
	require.True(t, strings.HasPrefix(answer["token"].(string), model.AppTokenPrefix))
	return answer["token"].(string)
}

// addTestUsers makes one account of every role, named after it, and an admin called anna. The pages are left open or
// not.
func addTestUsers(t *testing.T, web *Web, pagesOpen bool) {
	for _, role := range model.Roles {
		user := model.User{Username: string(role) + "-person", Role: role}
		if role == model.RoleTeam {
			user.Team = 254
		}
		var err error
		user.PasswordHash, err = model.HashPassword("password-of-person")
		require.Nil(t, err)
		require.Nil(t, web.arena.Database.AddUser(&user))
	}
	require.Nil(t, web.setUpAccess("Workshop", pagesOpen))
}

func personOf(role model.Role) string { return string(role) + "-person" }

func TestAppSetsTheFieldUp(t *testing.T) {
	web := setupTestWeb(t)
	code, answer := web.callApi(t, "GET", "/api/v1/field", "", nil)
	assert.Equal(t, 200, code)
	assert.Equal(t, true, answer["canSetUp"])
	fieldId := answer["id"]
	assert.NotEmpty(t, fieldId)

	account := fields{"username": "anna", "password": "password-of-anna", "name": "Anna", "fieldName": "Workshop"}
	code, answer = web.callApi(t, "POST", "/api/v1/auth/setup", "", account)
	assert.Equal(t, 404, code, answer)
	account["code"] = web.setupCode[:4] + "-" + strings.ToLower(web.setupCode[4:])
	code, answer = web.callApi(t, "POST", "/api/v1/auth/setup", "", account)
	require.Equal(t, 200, code, answer)
	assert.Equal(t, fields{"id": fieldId, "name": "Workshop"}, answer["field"])
	assert.Equal(t, "admin", answer["account"].(fields)["role"])
	token := answer["token"].(string)
	code, answer = web.callApi(t, "GET", "/api/v1/accounts", token, nil)
	assert.Equal(t, 200, code)
	assert.Len(t, answer["accounts"], 1)
	assert.NotContains(t, fmt.Sprint(answer), "pbkdf2")

	code, _ = web.callApi(t, "POST", "/api/v1/auth/setup", "", account)
	assert.Equal(t, 409, code)
	_, answer = web.callApi(t, "GET", "/api/v1/field", "", nil)
	assert.Equal(t, []any{false, true, true}, []any{answer["canSetUp"], answer["signInRequired"], answer["hasAccounts"]})
	assert.NotContains(t, fmt.Sprint(answer), "anna", "no account is named before signing in")
}

func TestAppIsHeldToItsPermissionsWithOpenPages(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, true)
	viewer := web.appLogin(t, personOf(model.RoleReadOnly), "password-of-person")
	assert.Equal(t, 200, web.getHttpResponse("/match_play").Code)
	assert.Equal(t, 403, web.request("GET", "/match_play", "", bearer(viewer)).Code)
	assert.Equal(t, 200, web.request("GET", readRoute, "", bearer(viewer)).Code)
	assert.Equal(t, 401, web.request("GET", readRoute, "", bearer(viewer+"x")).Code)
	assert.Equal(t, 401, web.request("GET", whoAmIRoute, "", bearer(viewer+"x")).Code)

	// The token is not a cookie, nor a browser's cookie a token.
	assert.Nil(t, web.validSession(viewer, false))

	// The token is not in the database, only its hash.
	sessions, _ := web.arena.Database.GetAllUserSessions()
	require.Len(t, sessions, 1)
	assert.NotContains(t, sessions[0].Token, viewer)
	assert.Equal(t, "iPhone", sessions[0].Device)

	// A page opened from the app is signed in as its account, once, and keeps to it.
	code, answer := web.callApi(t, "POST", "/api/v1/auth/web-session", viewer, fields{"path": "//example.com"})
	assert.Equal(t, 400, code)
	code, answer = web.callApi(t, "POST", "/api/v1/auth/web-session", viewer, fields{"path": "/match_review?x=1"})
	require.Equal(t, 200, code)
	recorder := web.getHttpResponse(answer["url"].(string))
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, "/match_review?x=1", recorder.Header().Get("Location"))
	cookie := map[string]string{"Cookie": strings.SplitN(recorder.Header().Get("Set-Cookie"), ";", 2)[0]}
	assert.Equal(t, 403, web.request("GET", "/match_play", "", cookie).Code)
	assert.Equal(t, 410, web.getHttpResponse(answer["url"].(string)).Code)

	// It ends with the app's own sign-in.
	code, _ = web.callApi(t, "POST", "/api/v1/auth/logout", viewer, nil)
	assert.Equal(t, 204, code)
	sessions, _ = web.arena.Database.GetAllUserSessions()
	assert.Empty(t, sessions)
	code, _ = web.callApi(t, "GET", "/api/v1/auth/sessions", viewer, nil)
	assert.Equal(t, 401, code)
}

func TestRolesDecideWhatTheAppMayDo(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	for path, allowed := range map[string]string{
		"/match_play":                    "admin operator",
		"/setup/displays":                "admin operator",
		"/setup/lighting":                "admin technician",
		"/setup/devices":                 "admin technician",
		"/panels/referee":                "admin referee",
		"/panels/scoring/red_near":       "admin scorer",
		"/setup/settings":                "admin",
		"/setup/users":                   "admin",
		"/api/v1/accounts":               "admin",
		"/api/v1/audit":                  "admin",
		"/api/v1/invites":                "admin",
		"/api/v1/auth/devices":           "admin",
		"/setup/db/save":                 "admin",
		"/api/v1/matches":                "admin operator technician scorer referee team read-only",
		"/api/v1/auth/sessions":          "admin operator technician scorer referee team read-only",
		"/api/v1/field-app/health":       "admin technician",
		"/api/v1/field-app/radio":        "admin",
		"/api/v1/field-app/plan/{mode}":  "admin operator technician scorer referee team read-only",
		"/api/v1/field-app/automation":   "admin",
		"/api/v1/field-app/share":        "",
		"/api/v1/field-app/setup/config": "",
	} {
		for _, role := range model.Roles {
			token := bearer(web.appLogin(t, personOf(role), "password-of-person"))
			code := web.request("GET", path, "", token).Code
			switch {
			case allowed == "":
				assert.Equal(t, 404, code, path)
			case strings.Contains(" "+allowed+" ", " "+string(role)+" "):
				// The field app is not running here.
				assert.Contains(t, []int{200, 502}, code, "%s %s", role, path)
			default:
				assert.Equal(t, 403, code, "%s %s", role, path)
			}
		}
	}
}

func TestInvitesAndRequests(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, true)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")

	code, _ := web.callApi(t, "POST", "/api/v1/invites", "", fields{"role": "admin"})
	assert.Equal(t, 401, code)
	code, _ = web.callApi(t, "POST", "/api/v1/invites", admin, fields{"role": "team"})
	assert.Equal(t, 400, code, "a team invite needs its team")
	code, answer := web.callApi(t, "POST", "/api/v1/invites", admin, fields{"role": "team", "team": 5987})
	require.Equal(t, 201, code, answer)
	inviteCode := answer["code"].(string)
	assert.Contains(t, answer["link"], "code="+inviteCode)
	code, answer = web.callApi(t, "GET", "/api/v1/invites", admin, nil)
	assert.Equal(t, 200, code)
	assert.NotContains(t, fmt.Sprint(answer), inviteCode)

	code, answer = web.callApi(t, "POST", "/api/v1/auth/invite", "", fields{"code": strings.ToLower(inviteCode)})
	assert.Equal(t, 200, code)
	assert.EqualValues(t, 5987, answer["team"])
	join := fields{"code": inviteCode, "username": "driver", "password": "password-x", "role": "admin", "name": "Dee"}
	code, answer = web.callApi(t, "POST", "/api/v1/auth/join", "", join)
	require.Equal(t, 200, code, answer)
	assert.Equal(t, "team", answer["account"].(fields)["role"])
	join["username"] = "second"
	code, _ = web.callApi(t, "POST", "/api/v1/auth/join", "", join)
	assert.Equal(t, 404, code, "the invite is used up")

	// Codes cannot be found by trying.
	for range loginFailureLimit {
		web.callApi(t, "POST", "/api/v1/auth/invite", "", fields{"code": "AAAAAAAA"})
	}
	code, _ = web.callApi(t, "POST", "/api/v1/auth/invite", "", fields{"code": "AAAAAAAA"})
	assert.Equal(t, 429, code)

	// A request gives nothing until it is approved, whatever role it names.
	request := fields{"username": "newcomer", "password": "password-x", "role": "admin", "name": "New"}
	code, answer = web.callApi(t, "POST", "/api/v1/auth/request", "", request)
	assert.Equal(t, 202, code, answer)
	login := fields{"username": "newcomer", "password": "password-x"}
	code, _ = web.callApi(t, "POST", "/api/v1/auth/login", "", login)
	assert.Equal(t, 403, code)
	user, _ := web.arena.Database.GetUserByUsername("newcomer")
	code, answer = web.callApi(t, "PATCH", fmt.Sprint("/api/v1/accounts/", user.Id), admin, fields{"pending": false})
	assert.Equal(t, 200, code, answer)
	code, answer = web.callApi(t, "POST", "/api/v1/auth/login", "", login)
	assert.Equal(t, 200, code)
	assert.Equal(t, "read-only", answer["account"].(fields)["role"])
	for range loginFailureLimit {
		request["username"] = "x"
		web.callApi(t, "POST", "/api/v1/auth/request", "", request)
	}
	request["username"] = "another"
	code, _ = web.callApi(t, "POST", "/api/v1/auth/request", "", request)
	assert.Equal(t, 429, code)
}

func TestOwnAccount(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	username := personOf(model.RoleScorer)
	phone, tablet := web.appLogin(t, username, "password-of-person"), web.appLogin(t, username, "password-of-person")

	code, answer := web.callApi(t, "POST", "/api/v1/auth/profile", phone, fields{"name": "Sam", "role": "admin"})
	assert.Equal(t, 200, code)
	account := answer["account"].(fields)
	assert.Equal(t, []any{"Sam", "scorer"}, []any{account["name"], account["role"]})
	// Nobody raises their own role.
	code, _ = web.callApi(t, "PATCH", fmt.Sprint("/api/v1/accounts/", account["id"]), phone, fields{"role": "admin"})
	assert.Equal(t, 403, code)

	code, _ = web.callApi(
		t, "POST", "/api/v1/auth/password", phone, fields{"current": "wrong", "password": "a-new-password"},
	)
	assert.Equal(t, 403, code)
	code, _ = web.callApi(
		t, "POST", "/api/v1/auth/password", phone,
		fields{"current": "password-of-person", "password": "a-new-password"},
	)
	assert.Equal(t, 204, code)
	assert.Equal(t, 200, web.request("GET", readRoute, "", bearer(phone)).Code)
	assert.Equal(t, 401, web.request("GET", readRoute, "", bearer(tablet)).Code)

	// Its other sign-ins can be seen and ended, and not those of others.
	web.appLogin(t, username, "a-new-password")
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	_, answer = web.callApi(t, "GET", "/api/v1/auth/sessions", phone, nil)
	require.Len(t, answer["sessions"], 2)
	sessions, _ := web.arena.Database.GetAllUserSessions()
	for _, session := range sessions {
		if session.Username != username {
			code, _ = web.callApi(t, "DELETE", fmt.Sprint("/api/v1/auth/sessions/", session.Id), phone, nil)
			assert.Equal(t, 404, code)
		}
	}
	assert.Equal(t, 200, web.request("GET", readRoute, "", bearer(admin)).Code)
}

func TestNobodyIsSignedOutDuringAMatch(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	token := web.appLogin(t, personOf(model.RoleReferee), "password-of-person")
	sessions, _ := web.arena.Database.GetAllUserSessions()
	sessions[0].LastSeenAt = time.Now().Add(-200 * 24 * time.Hour)
	sessions[0].CreatedAt = sessions[0].LastSeenAt
	require.Nil(t, web.arena.Database.UpdateUserSession(&sessions[0]))
	web.arena.MatchState = field.InMatch
	assert.NotNil(t, web.validSession(token, true))
	web.arena.MatchState = field.PostMatch
	assert.Nil(t, web.validSession(token, true))
}

// A websocket that was let in is closed as soon as its account may no longer have it, and takes no more commands.
func TestOpenConnectionsEndWithTheAccess(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	user, _ := web.arena.Database.GetUserByUsername(personOf(model.RoleOperator))
	admin := bearer(web.appLogin(t, personOf(model.RoleAdmin), "password-of-person"))
	path := fmt.Sprint("/api/v1/accounts/", user.Id)

	for name, change := range map[string]func(){
		"role":     func() { web.request("PATCH", path, `{"role":"scorer"}`, admin) },
		"disabled": func() { web.request("PATCH", path, `{"disabled":true}`, admin) },
		"password": func() { web.request("POST", path+"/password", `{"password":"password-of-person"}`, admin) },
	} {
		web.request("PATCH", path, `{"role":"operator","disabled":false}`, admin)
		token := web.appLogin(t, user.Username, "password-of-person")
		header := http.Header{"Authorization": {"Bearer " + token}}
		conn, _, err := gorillawebsocket.DefaultDialer.Dial(wsUrl+"/match_play/websocket", header)
		require.Nil(t, err, name)
		other, _, err := gorillawebsocket.DefaultDialer.Dial(
			wsUrl+"/match_play/websocket", http.Header{"Authorization": {admin["Authorization"]}},
		)
		require.Nil(t, err, name)
		change()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		for err == nil {
			_, _, err = conn.ReadMessage()
		}
		assert.NotContains(t, err.Error(), "timeout", name)
		conn.Close()
		// Somebody else's stays.
		other.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		for err = nil; err == nil; {
			_, _, err = other.ReadMessage()
		}
		assert.Contains(t, err.Error(), "timeout", name)
		other.Close()
	}
}

func TestSignedInDevices(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	_, token, err := web.arena.Database.CreateApiToken("field app", model.RoleAdmin)
	require.Nil(t, err)

	// The field app's login page asks from this computer for a device, and says which, with its token.
	body := "username=" + personOf(model.RoleTeam) + "&password=password-of-person"
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded", deviceAddressHeader: "10.0.100.61"}
	assert.Equal(t, 303, web.requestFrom("POST", "/login", "127.0.0.1", body, headers).Code)
	headers[fieldTokenHeader] = token
	assert.Equal(t, 303, web.requestFrom("POST", "/login", "10.0.100.62", body, headers).Code)
	assert.Equal(t, 303, web.requestFrom("POST", "/login", "127.0.0.1", body, headers).Code)

	code, answer := web.callApi(t, "GET", "/api/v1/auth/devices", token, nil)
	require.Equal(t, 200, code)
	addresses := []string{}
	for _, device := range answer["devices"].([]any) {
		addresses = append(addresses, device.(fields)["address"].(string))
		assert.EqualValues(t, 254, device.(fields)["team"])
	}
	assert.ElementsMatch(t, []string{"127.0.0.1", "10.0.100.62", "10.0.100.61"}, addresses)
}

func TestActivityLog(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	web.callApi(t, "POST", "/api/v1/auth/login", "", fields{"username": "admin-person", "password": "secret-guess"})
	web.callApi(t, "POST", "/api/v1/accounts", admin,
		fields{"username": "rex", "password": "password-of-rex", "role": "referee"})
	web.request("POST", "/setup/lighting/none", "", bearer(admin))
	_, answer := web.callApi(t, "GET", "/api/v1/audit?limit=10", admin, nil)
	entries := answer["entries"].([]any)
	actions := []any{}
	for _, entry := range entries {
		actions = append(actions, entry.(fields)["action"])
	}
	assert.Contains(t, actions, "accounts.create")
	assert.Contains(t, actions, "login")
	assert.NotContains(t, fmt.Sprint(answer), "password-of-rex")
	assert.NotContains(t, fmt.Sprint(answer), "secret-guess")
	last := entries[len(entries)-1].(fields)["id"]
	_, answer = web.callApi(t, "GET", fmt.Sprint("/api/v1/audit?before=", last), admin, nil)
	assert.Empty(t, answer["entries"])
}

// A restored backup brings back the event and leaves the field's accounts as they are.
func TestRestoreKeepsAccounts(t *testing.T) {
	web := setupTestWeb(t)
	backup := filepath.Join(t.TempDir(), "backup.db")
	other, err := model.OpenDatabase(backup)
	require.Nil(t, err)
	_, err = other.CreateUser("intruder", "password-of-intruder", model.RoleAdmin)
	require.Nil(t, err)
	settings, err := other.GetEventSettings()
	require.Nil(t, err)
	settings.Name, settings.AdminPassword = "Restored event", "their admin password"
	require.Nil(t, other.UpdateEventSettings(settings))

	addTestUsers(t, web, false)
	info := web.fieldInfo()
	require.Nil(t, web.keepAccounts(other))
	users, _ := other.GetAllUsers()
	assert.Len(t, users, len(model.Roles))
	kept, _ := other.GetFieldInfo()
	assert.Equal(t, info.FieldId, kept.FieldId)
	settings, _ = other.GetEventSettings()
	assert.Equal(t, "Restored event", settings.Name)
	assert.Empty(t, settings.AdminPassword)
	other.Close()
}

// TestEveryRouteAsksWhoIsThere walks every route of the API and Setup, and every other that changes something, as
// nobody in particular. A new
// route that forgets to ask fails here.
func TestEveryRouteAsksWhoIsThere(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	info := web.fieldInfo()
	info.OpenReading = false
	require.Nil(t, web.arena.Database.UpdateFieldInfo(info))
	replace := strings.NewReplacer(
		"{id}", "1", "{mode}", "fms", "{fix}", "x", "{port}", "1", "{mac}", "x", "{session}", "1", "{$}", "",
	)
	open := []string{}
	checked := 0
	for _, pattern := range web.newRoutes().patterns {
		method, path, ok := strings.Cut(pattern, " ")
		public := publicApiPaths[path] || path == "/api/v1/field" || path == "/api/v1/roles"
		if !ok || method == "GET" && (public || !strings.HasPrefix(path, "/setup/") && !strings.HasPrefix(path, "/api/")) {
			continue
		}
		checked++
		code := web.request(method, replace.Replace(path), "{}", nil).Code
		if code != 307 && code != 401 && code != 403 {
			open = append(open, pattern)
		}
	}
	assert.Greater(t, checked, 100)
	assert.ElementsMatch(t, []string{
		// A team's phone, without an account, and devices, which send a token of their own.
		"POST /queue/join", "PUT /api/v1/devices/{id}/manifest", "POST /api/v1/devices/{id}/in/{ch}",
		"GET /api/v1/devices/ws", "GET /api/v1/devices/{id}/out",
		// The boards fetch their firmware here, and have no login; the files hold no passwords.
		"GET /api/v1/device-firmware/{file}",
		// What the displays show, open since before there were logins.
		"GET /api/alliances", "GET /api/arena/websocket", "GET /api/bracket/svg", "GET /api/matches/{type}",
		"GET /api/rankings", "GET /api/sponsor_slides", "GET /api/teams/{teamId}/avatar", "GET /setup/teams/progress",
		// How somebody comes in; /api/v1/auth/login says 401 to an empty one.
		"POST /login", "POST /api/v1/auth/setup", "POST /api/v1/auth/invite",
		"POST /api/v1/auth/join", "POST /api/v1/auth/request",
	}, open)
}

func TestFieldAppThroughTheFms(t *testing.T) {
	var seen *http.Request
	var body string
	fieldApp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		seen, body = r, string(data)
		writeJson(w, http.StatusOK, map[string]string{"mode": "fms"})
	}))
	defer fieldApp.Close()
	defer func(url string) { fieldAppUrl = url }(fieldAppUrl)
	fieldAppUrl = fieldApp.URL
	web := setupTestWeb(t)
	addTestUsers(t, web, true)

	// Always an account, also while the FMS's own pages are open.
	assert.Equal(t, 401, web.getHttpResponse("/api/v1/field-app/state").Code)
	assert.Nil(t, seen)
	technician := web.appLogin(t, personOf(model.RoleTechnician), "password-of-person")
	headers := bearer(technician)
	headers["Origin"], headers["X-Field-Key"], headers["Cookie"] = "http://10.0.100.5", "guess", "a=b"
	recorder := web.request("POST", "/api/v1/field-app/mode?x=1", `{"mode":"fms"}`, bearer(technician))
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.JSONEq(t, `{"mode":"fms"}`, recorder.Body.String())
	assert.Equal(t, "/api/mode?x=1", seen.URL.String())
	assert.Equal(t, `{"mode":"fms"}`, body)
	assert.Equal(t, strings.TrimPrefix(fieldApp.URL, "http://"), seen.Host)
	for _, name := range []string{"Authorization", "Cookie", "Origin", "X-Field-Key"} {
		assert.Empty(t, seen.Header.Get(name), name)
	}

	// Not from another site's page, not without the permission, and nothing that is not listed.
	seen = nil
	assert.Equal(t, 403, web.request("POST", "/api/v1/field-app/mode", "{}", headers).Code)
	scorer := bearer(web.appLogin(t, personOf(model.RoleScorer), "password-of-person"))
	assert.Equal(t, 403, web.request("POST", "/api/v1/field-app/mode", "{}", scorer).Code)
	admin := bearer(web.appLogin(t, personOf(model.RoleAdmin), "password-of-person"))
	for _, path := range []string{"quit", "share", "setup", "../quit", "%2e%2e/quit", "state/../quit"} {
		assert.NotEqual(t, 200, web.request("POST", "/api/v1/field-app/"+path, "{}", admin).Code, path)
	}
	assert.Nil(t, seen)
	fieldApp.Close()
	recorder = web.request("GET", "/api/v1/field-app/state", "", admin)
	assert.Equal(t, 502, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "the field app is not running")
}

// A sign-in that runs out by time takes no more commands on a websocket it left open.
func TestCommandsStopWhenASignInRunsOut(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	token := web.appLogin(t, personOf(model.RoleOperator), "password-of-person")
	conn, _, err := gorillawebsocket.DefaultDialer.Dial(
		wsUrl+"/match_play/websocket", http.Header{"Authorization": {"Bearer " + token}},
	)
	require.Nil(t, err)
	defer conn.Close()
	web.arena.Do(func() {
		sessions, _ := web.arena.Database.GetAllUserSessions()
		sessions[0].LastSeenAt = time.Now().Add(-200 * 24 * time.Hour)
		sessions[0].CreatedAt = sessions[0].LastSeenAt
		assert.Nil(t, web.arena.Database.UpdateUserSession(&sessions[0]))
	})
	require.Nil(t, conn.WriteMessage(gorillawebsocket.TextMessage, []byte(`{"type":"toggleBypass","data":"R1"}`)))
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for err == nil {
		_, _, err = conn.ReadMessage()
	}
	assert.NotContains(t, err.Error(), "timeout")
	web.arena.Do(func() { assert.False(t, web.arena.AllianceStations["R1"].Bypass) })
}

// Watching without a login does not show who did what.
func TestTheJournalNeedsSomebody(t *testing.T) {
	web := setupTestWeb(t)
	assert.Equal(t, 200, web.getHttpResponse("/api/v1/journal").Code)
	addTestUsers(t, web, false)
	assert.Equal(t, 200, web.getHttpResponse(readRoute).Code)
	assert.Equal(t, 401, web.getHttpResponse("/api/v1/journal").Code)
	assert.Equal(t, 307, web.getHttpResponse("/reports/csv/fta").Code)
	viewer := web.appLogin(t, personOf(model.RoleReadOnly), "password-of-person")
	assert.Equal(t, 200, web.request("GET", "/api/v1/journal", "", bearer(viewer)).Code)
}
