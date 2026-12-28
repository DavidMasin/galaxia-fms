package web

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// atField is how a request made in the field computer's own browser arrives.
var atField = map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://localhost:8080"}

// arriveAtField makes a request look as if it came from this computer to the port the FMS listens on.
func arriveAtField(request *http.Request) *http.Request {
	request.RemoteAddr = "127.0.0.1:50000"
	listening := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
	return request.WithContext(context.WithValue(request.Context(), http.LocalAddrContextKey, listening))
}

// What a tunnel or proxy on the field's computer passes on is not the field's computer.
func TestIsFieldComputer(t *testing.T) {
	for _, test := range []struct {
		host, header string
		expected     bool
	}{
		{"localhost:8080", "", true}, {"127.0.0.1:8080", "", true}, {"localhost:9080", "", false},
		{"localhost", "", false}, {"example.com:8080", "", false}, {"10.0.100.5:8080", "", false},
		{"localhost:8080", "X-Forwarded-For", false}, {"localhost:8080", "X-Real-IP", false},
	} {
		request := arriveAtField(httptest.NewRequest("GET", "/", nil))
		request.Host = test.host
		if test.header != "" {
			request.Header.Set(test.header, "10.0.100.60")
		}
		assert.Equal(t, test.expected, isFieldComputer(request), "%s %s", test.host, test.header)
	}
}

// A code made on a page that was opened by name leads phones to the address, as not every access point passes names on.
func TestFieldHost(t *testing.T) {
	for host, expected := range map[string]string{
		"10.0.100.5:8080": "10.0.100.5:8080", "10.0.100.5": "10.0.100.5:80", "galaxiafms.local:8080": "10.0.100.7:8080",
		"field-pc:8080": "10.0.100.7:8080", "field.example.com": "field.example.com:80",
	} {
		request := httptest.NewRequest("GET", "/", nil)
		request.Host = host
		request = request.WithContext(context.WithValue(
			request.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(10, 0, 100, 7), Port: 8080}))
		assert.Equal(t, expected, fieldHost(request))
	}
}

func (web *Web) requestAtField(method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request, _ := http.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
	request = arriveAtField(request)
	for key, value := range atField {
		request.Header.Set(key, value)
	}
	web.newHandler().ServeHTTP(recorder, request)
	return recorder
}

func TestFirstAccountOnTheFieldComputer(t *testing.T) {
	web := setupTestWeb(t)
	assert.Contains(t, web.getHttpResponse("/").Body.String(), "Nobody has an account on this field yet")

	// Another device sees what to do, and neither the code nor anything it could use.
	body := web.getHttpResponse("/setup/users").Body.String()
	assert.Contains(t, body, "Make the first account")
	assert.Contains(t, body, "on the field's own computer to see it")
	assert.NotContains(t, body, web.setupCode)
	body = web.requestAtField("GET", "/setup/users", "").Body.String()
	assert.Contains(t, body, web.setupCode)

	// It cannot make the account without the code, nor by claiming to be the field's computer.
	account := "username=anna&password=password-of-anna&field_name=Workshop&sign_in=on"
	assert.Equal(t, 400, web.postHttpResponse("/setup/users", account).Code)
	assert.Equal(t, 400, web.request("POST", "/setup/users", account, map[string]string{
		"X-Forwarded-For": "127.0.0.1",
	}).Code)
	assert.Equal(t, 403, web.request("POST", "/setup/users", account, map[string]string{
		"Origin": "http://localhost:8080", "X-Forwarded-For": "127.0.0.1",
	}).Code)
	users, _ := web.arena.Database.GetAllUsers()
	assert.Empty(t, users)

	// The first account is an admin whatever the form says; control now needs a login, and watching does not.
	recorder := web.requestAtField("POST", "/setup/users", account+"&role=scorer")
	require.Equal(t, 303, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Header().Get("Location"), "you+are+logged+in+as+anna")
	cookie := recorder.Header().Get("Set-Cookie")
	require.Contains(t, cookie, "session_token=")
	anna := map[string]string{"Cookie": strings.SplitN(cookie, ";", 2)[0]}
	users, _ = web.arena.Database.GetAllUsers()
	require.Len(t, users, 1)
	assert.Equal(t, model.RoleAdmin, users[0].Role)
	assert.Equal(t, 307, web.getHttpResponse("/setup/users").Code)
	assert.Equal(t, 307, web.getHttpResponse("/match_play").Code)
	assert.Equal(t, 200, web.getHttpResponse(readRoute).Code)
	assert.Equal(t, 307, web.requestAtField("GET", "/setup/settings", "").Code, "the field's computer logs in too")
	recorder = web.request("GET", recorder.Header().Get("Location"), "", anna)
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Workshop")
	assert.NotContains(t, web.getHttpResponse("/").Body.String(), "Nobody has an account")

	// The field app on the same computer finds a token of its own.
	folder := filepath.Dir(web.arena.Database.Path)
	path, err := secrets.FieldAppTokenPath(folder)
	require.Nil(t, err)
	data, err := os.ReadFile(path)
	require.Nil(t, err)
	token := bearer(strings.TrimSpace(string(data)))
	assert.Equal(t, 200, web.request("GET", "/setup/settings", "", token).Code)
	// It stays the same when the FMS starts again, and is made anew if it is gone.
	web.renewFieldAppToken()
	again, _ := os.ReadFile(path)
	assert.Equal(t, data, again)
	require.Nil(t, os.Remove(path))
	// One that an earlier build left beside the database, which may be shared, no longer works.
	old := filepath.Join(folder, oldFieldAppTokenFile)
	require.Nil(t, os.WriteFile(old, data, 0o600))
	web.renewFieldAppToken()
	again, _ = os.ReadFile(path)
	assert.Equal(t, 200, web.request("GET", "/setup/settings", "", bearer(strings.TrimSpace(string(again)))).Code)
	assert.Equal(t, 401, web.request("GET", "/setup/settings", "", token).Code)
	assert.NoFileExists(t, old)

	// A second first account is refused, with the code too.
	assert.Equal(t, 307, web.postHttpResponse("/setup/users", account+"&code="+web.setupCode).Code)
	assert.Equal(t, 307, web.requestAtField("POST", "/setup/users", account).Code)
}

func TestAccountsPageWarnsOfASharedDatabase(t *testing.T) {
	web := setupTestWeb(t)
	assert.NotContains(t, web.getHttpResponse("/setup/users").Body.String(), "shared on the network")
	defer func(original func(string) string) { sharedAs = original }(sharedAs)
	sharedAs = func(string) string { return "Galaxia<" }
	assert.Contains(t, web.getHttpResponse("/setup/users").Body.String(), "shared on the network as Galaxia&lt;")
}

func TestFirstAccountCanLeavePagesOpen(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.postHttpResponse(
		"/setup/users", "username=anna&password=password-of-anna&code="+strings.ToLower(web.setupCode),
	)
	require.Equal(t, 303, recorder.Code, recorder.Body.String())
	assert.Equal(t, 200, web.getHttpResponse("/match_play").Code)
	assert.Equal(t, 200, web.getHttpResponse("/setup/settings").Code)
	// Accounts are never open to the network, even then.
	assert.Equal(t, 307, web.getHttpResponse("/setup/users").Code)
	assert.Equal(t, 307, web.postHttpResponse("/setup/tokens", "name=x&role=admin").Code)
	assert.Equal(t, 200, web.requestAtField("GET", "/setup/users", "").Code)
	// Not from another site's page that the field's computer has open.
	request, _ := http.NewRequest(
		"POST", "http://localhost:8080/setup/tokens", strings.NewReader("name=x&role=admin"),
	)
	request = arriveAtField(request)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", "https://example.com")
	refused := httptest.NewRecorder()
	web.newHandler().ServeHTTP(refused, request)
	assert.Equal(t, 403, refused.Code)

	// The switch on the page makes the pages ask, but not while a match runs.
	anna := loginAs(t, web, "anna", "password-of-anna")
	web.arena.MatchState = field.InMatch
	recorder = web.request("POST", "/setup/field_access", "name=Workshop&sign_in=on&open_reading=on", anna)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "a match is running")
	web.arena.MatchState = field.PreMatch
	recorder = web.request("POST", "/setup/field_access", "name=Workshop&sign_in=on&open_reading=on", anna)
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, 307, web.getHttpResponse("/match_play").Code)
}

func TestSetupCodeCannotBeGuessed(t *testing.T) {
	web := setupTestWeb(t)
	account := "username=anna&password=password-of-anna&code="
	for i := 0; i < loginFailureLimit; i++ {
		assert.Contains(t, web.postHttpResponse("/setup/users", account+"AAAAAAAA").Body.String(), "not valid")
	}
	recorder := web.postHttpResponse("/setup/users", account+web.setupCode)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Too many")
}

func TestUsersPageAddsAccounts(t *testing.T) {
	web := setupTestWeb(t)
	_, err := web.arena.Database.CreateUser("anna", "password-of-anna", model.RoleAdmin)
	require.Nil(t, err)
	anna := loginAs(t, web, "anna", "password-of-anna")

	// Adding a user needs the admin, and gives no session.
	assert.Equal(t, 307, web.postHttpResponse("/setup/users", "username=x&password=password-x&role=admin").Code)
	recorder := web.request("POST", "/setup/users", "username=sam&password=password-of-sam&role=scorer", anna)
	assert.Equal(t, 303, recorder.Code)
	assert.Empty(t, recorder.Header().Get("Set-Cookie"))
	loginAs(t, web, "sam", "password-of-sam")

	for body, message := range map[string]string{
		"username=sam&password=password-of-sam&role=scorer": "there is already a user named",
		"username=admin&password=password-admin&role=admin": "is the login of the admin password in the settings",
		"username=rex&password=short&role=referee":          "a password must be at least 8 characters long",
		"username=rex&password=password-of-rex&role=owner":  "is not a role",
		"username=two+words&password=password-x&role=admin": "a username is 1 to 40 letters",
		"username=t1&password=password-x&role=team":         "team",
	} {
		recorder = web.request("POST", "/setup/users", body, anna)
		assert.Equal(t, 400, recorder.Code, body)
		assert.Contains(t, recorder.Body.String(), message, body)
	}

	// Names are shown as text.
	recorder = web.request(
		"POST", "/setup/users",
		"username=tal&password=password-of-tal&role=scorer&name=%3Cb%3ETal%3C%2Fb%3E&extra=lighting&extra=score", anna,
	)
	assert.Equal(t, 303, recorder.Code)
	body := web.request("GET", "/setup/users", "", anna).Body.String()
	assert.Contains(t, body, "&lt;b&gt;Tal&lt;/b&gt;")
	assert.NotContains(t, body, "<b>Tal")
	tal, _ := web.arena.Database.GetUserByUsername("tal")
	assert.Equal(t, []model.Permission{model.PermLighting}, tal.Extra, "what the role has is not kept as extra")

	// An account can be signed out, and turned off.
	session := loginAs(t, web, "tal", "password-of-tal")
	path := fmt.Sprintf("/setup/users/%d/", tal.Id)
	assert.Equal(t, 303, web.request("POST", path+"sign_out", "", anna).Code)
	assert.Equal(t, 307, web.request("GET", scorerPage, "", session).Code)
	session = loginAs(t, web, "tal", "password-of-tal")
	assert.Equal(t, 303, web.request("POST", path+"change", "role=scorer&name=Tal", anna).Code)
	assert.Equal(t, 307, web.request("GET", scorerPage, "", session).Code)
	recorder = web.postHttpResponse("/login", "username=tal&password=password-of-tal")
	assert.Contains(t, recorder.Body.String(), "This account is turned off.")
}

func TestUsersPageInvitesAndRequests(t *testing.T) {
	web := setupTestWeb(t)
	_, err := web.arena.Database.CreateUser("anna", "password-of-anna", model.RoleAdmin)
	require.Nil(t, err)
	anna := loginAs(t, web, "anna", "password-of-anna")

	recorder := web.request("POST", "/setup/invites", "role=team&team=254&max_uses=2&hours=1", anna)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.Regexp(t, `data-link="galaxia://join\?code=[A-Z0-9]{8}&amp;field=`, recorder.Body.String())
	invites, _ := web.arena.Database.GetOpenInvites()
	require.Len(t, invites, 1)
	recorder = web.request("POST", fmt.Sprintf("/setup/invites/%d/delete", invites[0].Id), "", anna)
	assert.Equal(t, 303, recorder.Code)
	invites, _ = web.arena.Database.GetOpenInvites()
	assert.Empty(t, invites)

	recorder = web.request("POST", "/api/v1/auth/request", `{"username":"tal","password":"password-of-tal"}`, nil)
	assert.Equal(t, 202, recorder.Code, recorder.Body.String())
	assert.Contains(t, web.request("GET", "/setup/users", "", anna).Body.String(), "Waiting for you")
	recorder = web.postHttpResponse("/login", "username=tal&password=password-of-tal")
	assert.Contains(t, recorder.Body.String(), "waiting for an admin")
	tal, _ := web.arena.Database.GetUserByUsername("tal")
	recorder = web.request("POST", fmt.Sprintf("/setup/users/%d/approve", tal.Id), "role=referee", anna)
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, 200, web.request("GET", refereePage, "", loginAs(t, web, "tal", "password-of-tal")).Code)
}

func TestUsersPageKeepsAnAdmin(t *testing.T) {
	web := setupTestWeb(t)
	anna, err := web.arena.Database.CreateUser("anna", "password-of-anna", model.RoleAdmin)
	require.Nil(t, err)
	sam, err := web.arena.Database.CreateUser("sam", "password-of-sam", model.RoleScorer)
	require.Nil(t, err)
	session := loginAs(t, web, "anna", "password-of-anna")
	path := func(user *model.User, action string) string {
		return fmt.Sprintf("/setup/users/%d/%s", user.Id, action)
	}

	// The last admin can be neither demoted nor deleted while there is no admin password in the settings.
	recorder := web.request("POST", path(anna, "change"), "active=on&role=scorer", session)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "nobody could log in as an admin afterwards")
	recorder = web.request("POST", path(anna, "delete"), "", session)
	assert.Equal(t, 400, recorder.Code)
	users, _ := web.arena.Database.GetAllUsers()
	assert.Len(t, users, 2)

	// With a second admin, or an admin password, either is fine.
	recorder = web.request("POST", path(sam, "change"), "active=on&role=admin", session)
	assert.Equal(t, 303, recorder.Code)
	recorder = web.request("POST", path(anna, "change"), "active=on&role=read-only", session)
	assert.Equal(t, 303, recorder.Code)
	stored, _ := web.arena.Database.GetUserById(anna.Id)
	assert.Equal(t, model.RoleReadOnly, stored.Role)
	// Anna's own session lost its rights with her role, at once.
	assert.Equal(t, 403, web.request("POST", path(sam, "change"), "active=on&role=scorer", session).Code)

	session = loginAs(t, web, "sam", "password-of-sam")
	assert.Equal(t, 400, web.request("POST", path(sam, "delete"), "", session).Code)
	web.arena.EventSettings.AdminPassword = "the admin password"
	admin := loginAs(t, web, "admin", "the admin password")
	assert.Equal(t, 303, web.request("POST", path(sam, "delete"), "", admin).Code)
	assert.Equal(t, 303, web.request("POST", path(anna, "delete"), "", admin).Code)
	users, _ = web.arena.Database.GetAllUsers()
	assert.Empty(t, users)

	// Unknown users and roles are refused.
	assert.Equal(t, 400, web.request("POST", "/setup/users/99/delete", "", admin).Code)
	assert.Equal(t, 400, web.request("POST", "/setup/users/x/change", "role=admin", admin).Code)
	rex, _ := web.arena.Database.CreateUser("rex", "password-of-rex", model.RoleReferee)
	recorder = web.request("POST", path(rex, "change"), "active=on&role=owner", admin)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "is not a role")
}

func TestUsersPagePassword(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "the admin password"
	sam, err := web.arena.Database.CreateUser("sam", "password-of-sam", model.RoleScorer)
	require.Nil(t, err)
	admin := loginAs(t, web, "admin", "the admin password")
	scorer := loginAs(t, web, "sam", "password-of-sam")
	assert.Equal(t, 200, web.request("GET", "/panels/scoring/red_near", "", scorer).Code)

	passwordPath := fmt.Sprintf("/setup/users/%d/password", sam.Id)
	recorder := web.request("POST", passwordPath, "password=short", admin)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "a password must be at least 8 characters long")
	assert.Equal(t, 403, web.request("POST", passwordPath, "password=a-new-password", scorer).Code)

	// A new password logs the user out everywhere; the old one no longer logs in.
	recorder = web.request("POST", passwordPath, "password=a-new-password", admin)
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, 307, web.request("GET", "/panels/scoring/red_near", "", scorer).Code)
	recorder = web.postHttpResponse("/login", "username=sam&password=password-of-sam")
	assert.Contains(t, recorder.Body.String(), "Invalid login credentials.")
	loginAs(t, web, "sam", "a-new-password")
}

func TestUsersPageTokens(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "the admin password"
	admin := loginAs(t, web, "admin", "the admin password")

	// The token is on the answer to its creation and nowhere afterwards. Its name is shown as text, not as HTML.
	recorder := web.request("POST", "/setup/tokens", "name=%3Cb%3EOverlay%3C%2Fb%3E&role=read-only", admin)
	assert.Equal(t, 200, recorder.Code)
	assert.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	body := recorder.Body.String()
	token := regexp.MustCompile(`gfms_[A-Za-z0-9_-]{43}`).FindString(body)
	require.NotEmpty(t, token)
	assert.Contains(t, body, "shown only this once")
	assert.Contains(t, body, "&lt;b&gt;Overlay&lt;/b&gt;")
	assert.NotContains(t, body, "<b>Overlay</b>")
	assert.Equal(t, 200, web.request("GET", "/api/v1/rankings", "", bearer(token)).Code)

	body = web.request("GET", "/setup/users", "", admin).Body.String()
	assert.NotContains(t, body, token)
	assert.Contains(t, body, token[:11]+"&hellip;")
	assert.Contains(t, body, "&lt;b&gt;Overlay&lt;/b&gt;")

	for requestBody, message := range map[string]string{
		"name=&role=read-only": "a token needs a name", "name=Robot&role=owner": "is not a role",
	} {
		recorder = web.request("POST", "/setup/tokens", requestBody, admin)
		assert.Equal(t, 400, recorder.Code, requestBody)
		assert.Contains(t, recorder.Body.String(), message)
	}

	// Only an admin makes or revokes tokens; a token cannot make another.
	assert.Equal(t, 403, web.request("POST", "/setup/tokens", "name=More&role=admin", bearer(token)).Code)
	tokens, _ := web.arena.Database.GetAllApiTokens()
	require.Len(t, tokens, 1)
	revoke := fmt.Sprintf("/setup/tokens/%d/delete", tokens[0].Id)
	assert.Equal(t, 307, web.postHttpResponse(revoke, "").Code)
	assert.Equal(t, 303, web.request("POST", revoke, "", admin).Code)
	assert.Equal(t, 401, web.request("GET", "/api/v1/rankings", "", bearer(token)).Code)
	assert.Equal(t, 400, web.request("POST", "/setup/tokens/x/delete", "", admin).Code)
	// Revoking it again, from a page left open, says it is gone and is not a server error.
	again := web.request("POST", revoke, "", admin)
	assert.Equal(t, 404, again.Code)
	assert.Contains(t, again.Body.String(), "reload the page")
	assert.NotContains(t, again.Body.String(), "Internal server error")
}

func TestSettingsKeepAnAdmin(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "the admin password"
	assert.Nil(t, web.arena.Database.UpdateEventSettings(web.arena.EventSettings))
	_, err := web.arena.Database.CreateUser("sam", "password-of-sam", model.RoleScorer)
	require.Nil(t, err)
	admin := loginAs(t, web, "admin", "the admin password")

	// Clearing the admin password would leave a scorer and nobody to manage anything.
	recorder := web.request("POST", "/setup/settings", "name=Event&adminPassword=", admin)
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "The admin password cannot be cleared")
	assert.Equal(t, "the admin password", web.arena.EventSettings.AdminPassword)

	// With an admin user it can be cleared, and logins stay on.
	_, err = web.arena.Database.CreateUser("anna", "password-of-anna", model.RoleAdmin)
	require.Nil(t, err)
	recorder = web.request("POST", "/setup/settings", "name=Event&adminPassword=", admin)
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, "", web.arena.EventSettings.AdminPassword)
	assert.Equal(t, 307, web.getHttpResponse("/setup/settings").Code)
	loginAs(t, web, "anna", "password-of-anna")
}
