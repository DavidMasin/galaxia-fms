package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"net/http"
	"strings"
	"testing"
)

// A page of another site must not press the FMS's buttons through the browser of a computer the FMS lets in without a
// sign-in. Programs, devices and stops send what they always did.
func TestCrossSiteGuard(t *testing.T) {
	web := setupTestWeb(t)
	const refused = "requests from other sites' pages are refused"
	evil := map[string]string{
		"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Content-Type": "text/plain",
	}
	for _, test := range []struct {
		name, method, path string
		headers            map[string]string
		refused            bool
	}{
		{"another site starts a match", "POST", "/api/v1/match/start", evil, true},
		{"another site makes an account", "POST", "/api/v1/accounts", evil, true},
		{"another site saves the settings", "POST", "/setup/settings", evil, true},
		{"another site, told by the origin alone", "POST", "/setup/settings", map[string]string{"Origin": "null"}, true},
		{"another site approves a device", "POST", "/api/v1/devices/pad/approve", evil, true},
		{"another site reads", "GET", "/api/v1/match", evil, false},
		{"another site's page stops a robot", "POST", "/api/v1/stop", evil, false},
		{"a stop button that is a web page", "POST", "/api/v1/devices/pad/in/stop", evil, false},
		{"a device that is a web page says what it is", "PUT", "/api/v1/devices/pad/manifest", evil, false},
		{"the FMS's own page", "POST", "/api/v1/match/start",
			map[string]string{"Origin": "http://10.0.100.5:8080", "Sec-Fetch-Site": "same-origin"}, false},
		{"a program", "POST", "/api/v1/match/start", nil, false},
		{"a camera program", "POST", "/api/v1/cameras", map[string]string{"User-Agent": cameraUserAgent}, false},
		{"a program with a token", "POST", "/api/v1/match/start",
			map[string]string{"Origin": "https://evil.example", "Authorization": "Bearer gfms_x"}, false},
	} {
		recorder := web.requestFrom(test.method, "http://10.0.100.5:8080"+test.path, "10.0.100.60", "{}", test.headers)
		if test.refused {
			assert.Equal(t, http.StatusForbidden, recorder.Code, test.name)
			assert.Contains(t, recorder.Body.String(), refused, test.name)
		} else {
			assert.NotContains(t, recorder.Body.String(), refused, test.name)
		}
	}
	users, err := web.arena.Database.GetAllUsers()
	assert.Nil(t, err)
	assert.Empty(t, users)
}

// A link or a picture on another site's page is a GET, which the guard lets through: it must not change anything.
func TestLinksChangeNothing(t *testing.T) {
	web := setupTestWeb(t)
	for _, path := range []string{
		"/logout", "/setup/teams/generate_wpa_keys?all=true", "/setup/teams/refresh", "/setup/settings/publish_teams",
		"/setup/settings/publish_matches", "/setup/settings/publish_rankings", "/setup/settings/publish_alliances",
		"/setup/settings/publish_awards",
	} {
		route, _, _ := strings.Cut(path, "?")
		assert.NotContains(t, web.newRoutes().patterns, "GET "+route)
		assert.Equal(t, http.StatusForbidden,
			web.request("POST", path, "", map[string]string{"Origin": "https://evil.example"}).Code, path)
	}
}

// An address is easily taken, so it never gives what would outlast it: accounts, tokens, invites, the sign-in settings
// and a restore.
func TestAddressNeverManagesAccounts(t *testing.T) {
	web := setupTestWeb(t)
	admin, err := web.arena.Database.CreateUser("david", "secret password", model.RoleAdmin)
	assert.Nil(t, err)
	hash := admin.PasswordHash
	web.access.grants = map[string]addressGrant{
		"10.0.100.20": {Address: "10.0.100.20", Name: "Scoring laptop", Access: "admin"},
	}
	// It is still let in as what it was given.
	assert.Equal(t, 200, web.requestFrom("GET", "/match_play", "10.0.100.20", "", nil).Code)
	for _, request := range []struct{ method, path, body string }{
		{"GET", "/api/v1/accounts", ""},
		{"POST", "/api/v1/accounts", `{"username":"mallory","password":"long enough","role":"admin"}`},
		{"POST", "/api/v1/accounts/1/password", `{"password":"long enough"}`},
		{"PATCH", "/api/v1/accounts/1", `{"disabled":true}`},
		{"POST", "/api/v1/invites", `{"role":"admin"}`},
		{"PATCH", "/api/v1/field", `{"signInRequired":false}`},
		{"POST", "/setup/users", "username=mallory&password=long+enough&role=admin"},
		{"POST", "/setup/tokens", "name=x&role=admin"},
		{"POST", "/setup/field_access", "name=x"},
		{"POST", "/setup/field/lock", `{"adminPassword":"long enough"}`},
		{"POST", "/setup/backup/restore", ""},
		{"POST", "/setup/backup/file", ""},
		{"PUT", "/setup/field/access", `[{"address":"10.0.100.66","access":"admin"}]`},
	} {
		recorder := web.requestFrom(request.method, request.path, "10.0.100.20", request.body, nil)
		assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTemporaryRedirect,
			http.StatusNotFound}, recorder.Code, "%s %s", request.method, request.path)
	}
	users, err := web.arena.Database.GetAllUsers()
	assert.Nil(t, err)
	if assert.Len(t, users, 1) {
		assert.Equal(t, hash, users[0].PasswordHash)
		assert.True(t, users[0].Active())
	}
	tokens, _ := web.arena.Database.GetAllApiTokens()
	assert.Empty(t, tokens)
	assert.Empty(t, web.arena.EventSettings.AdminPassword)
}
