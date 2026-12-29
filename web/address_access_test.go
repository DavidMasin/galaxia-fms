package web

import (
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (web *Web) requestFrom(method, path, address, body string, headers map[string]string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req, _ := http.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = address + ":51000"
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	web.newHandler().ServeHTTP(recorder, req)
	return recorder
}

func TestAddressAccess(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "field-secret"
	_, token, err := web.arena.Database.CreateApiToken("field app", "admin")
	assert.Nil(t, err)
	bearer := map[string]string{"Authorization": "Bearer " + token}

	// Without a grant, a page asks for a login and the map sees the computer.
	assert.Equal(t, 307, web.requestFrom("GET", "/panels/scoring/red_near", "10.0.100.20", "", nil).Code)

	recorder := web.requestFrom("PUT", "/setup/field/access", "127.0.0.1",
		`[{"address":"10.0.100.20","name":"Scoring laptop","access":"scorer"},`+
			`{"address":"10.0.100.30","name":"Visitor","access":"blocked"}]`, bearer)
	assert.Equal(t, 200, recorder.Code, recorder.Body.String())

	// The scoring laptop is a scorer without logging in, and only a scorer.
	assert.Equal(t, 200, web.requestFrom("GET", "/panels/scoring/red_near", "10.0.100.20", "", nil).Code)
	assert.Equal(t, 403, web.requestFrom("GET", "/match_play", "10.0.100.20", "", nil).Code)
	// The visitor is turned away from everything, the API too.
	assert.Equal(t, 403, web.requestFrom("GET", "/", "10.0.100.30", "", nil).Code)
	assert.Equal(t, 403, web.requestFrom("GET", "/api/rankings", "10.0.100.30", "", nil).Code)
	// This computer can never be blocked or given a role.
	assert.Equal(t, 400, web.requestFrom("PUT", "/setup/field/access", "127.0.0.1",
		`[{"address":"127.0.0.1","access":"blocked"}]`, bearer).Code)
	assert.Equal(t, 400, web.requestFrom("PUT", "/setup/field/access", "127.0.0.1",
		`[{"address":"10.0.100.20","access":"boss"}]`, bearer).Code)

	// The cameras' computer asks for the match all the time, which is not looking at Galaxia; reading a page is.
	camera := map[string]string{"User-Agent": cameraUserAgent}
	web.requestFrom("GET", "/api/v1/match", "10.0.100.21", "", camera)
	web.requestFrom("GET", "/", "10.0.100.22", "", camera)

	recorder = web.requestFrom("GET", "/setup/field/clients", "127.0.0.1", "", bearer)
	assert.Equal(t, 200, recorder.Code)
	var clients fieldClient
	assert.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &clients))
	seen := map[string]string{}
	for _, client := range clients.Web {
		seen[client.Address] = client.Who
	}
	assert.Equal(t, map[string]string{
		"10.0.100.20": "Scoring laptop", "10.0.100.22": "", "10.0.100.30": "Visitor",
	}, seen)

	// An empty list takes the grants away.
	assert.Equal(t, 200, web.requestFrom("PUT", "/setup/field/access", "127.0.0.1", `[]`, bearer).Code)
	assert.Equal(t, 307, web.requestFrom("GET", "/panels/scoring/red_near", "10.0.100.20", "", nil).Code)
	assert.Equal(t, 200, web.requestFrom("GET", "/", "10.0.100.30", "", nil).Code)
}

// The field app asks for this every few seconds, and sends the rules again when Galaxia has started without them.
func TestAccessSetIsToldAfterAStart(t *testing.T) {
	web := setupTestWeb(t)
	accessSet := func() bool {
		var clients fieldClient
		recorder := web.requestFrom("GET", "/setup/field/clients", "127.0.0.1", "", nil)
		assert.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &clients))
		return clients.AccessSet
	}
	assert.False(t, accessSet())
	assert.Equal(t, 200, web.requestFrom("PUT", "/setup/field/access", "127.0.0.1", `[]`, nil).Code)
	assert.True(t, accessSet())
}
