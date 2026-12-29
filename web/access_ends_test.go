package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

func TestEndTime(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.Local) }
	for _, test := range []struct {
		words string
		now   time.Time
		end   time.Time
	}{
		{"", at(10, 18), time.Time{}},
		{"tonight", at(10, 18), at(11, 5)},
		{"tonight", at(11, 1), at(11, 5)}, // After midnight it is still the same evening.
		{"tonight", at(11, 5), at(12, 5)},
		{"week", at(10, 18), at(18, 5)},
		{at(12, 9).Format(time.RFC3339), at(10, 18), at(12, 9)},
	} {
		end, err := fieldctl.EndTime(test.words, test.now)
		require.NoError(t, err)
		assert.True(t, test.end.Equal(end), "%s at %s: %s", test.words, test.now, end)
	}
	for _, words := range []string{"later", at(9, 9).Format(time.RFC3339), at(9, 9).AddDate(2, 0, 0).Format(time.RFC3339)} {
		_, err := fieldctl.EndTime(words, at(10, 18))
		assert.Error(t, err, words)
	}
}

func TestAccountEndsByItself(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	user, err := web.arena.Database.GetUserByUsername(personOf(model.RoleScorer))
	require.NoError(t, err)
	scorer := web.appLogin(t, user.Username, "password-of-person")
	path := fmt.Sprint("/api/v1/accounts/", user.Id)

	code, answer := web.callApi(t, "PATCH", path, admin, fields{"ends": "tonight"})
	require.Equal(t, 200, code, answer)
	assert.NotNil(t, answer["account"].(fields)["endsAt"])
	assert.Equal(t, false, answer["account"].(fields)["ended"])
	assert.Equal(t, 200, web.request("GET", "/api/v1/auth/sessions", "", bearer(scorer)).Code)
	// Another change leaves the end, and an admin may not have one.
	code, answer = web.callApi(t, "PATCH", path, admin, fields{"name": "Noam"})
	require.Equal(t, 200, code)
	assert.NotNil(t, answer["account"].(fields)["endsAt"])
	for _, change := range []fields{{"role": "admin"}, {"ends": "some day"}} {
		code, _ = web.callApi(t, "PATCH", path, admin, change)
		assert.Equal(t, 400, code, change)
	}

	// Once it is over, the sign-in counts for nothing and there is no new one.
	before := time.Now()
	user, err = web.arena.Database.GetUserById(user.Id)
	require.NoError(t, err)
	user.EndsAt = before.Add(-time.Second)
	require.NoError(t, web.arena.Database.UpdateUser(user))
	assert.Equal(t, 401, web.request("GET", "/api/v1/auth/sessions", "", bearer(scorer)).Code)
	_, err = web.checkAuthPassword(user.Username, "password-of-person")
	assert.ErrorContains(t, err, "a time that is over")
	web.endAccounts(before.Add(-time.Minute), before)
	web.endAccounts(before, before.Add(time.Minute))
	entries, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	ends := 0
	for _, entry := range entries {
		if entry.Action == "accounts.end" {
			ends++
		}
	}
	assert.Equal(t, 1, ends)
	code, answer = web.callApi(t, "GET", "/api/v1/access", admin, nil)
	require.Equal(t, 200, code)
	assert.Contains(t, fmt.Sprint(answer["people"]), "Cannot sign in: the account ended on")

	code, _ = web.callApi(t, "PATCH", path, admin, fields{"ends": ""})
	require.Equal(t, 200, code)
	assert.Equal(t, 200, web.request("GET", "/api/v1/auth/sessions", "", bearer(scorer)).Code)
}

func TestAccountMadeForOneEvening(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	account := fields{"username": "guest", "password": "password-of-guest", "role": "admin", "ends": "tonight"}
	code, _ := web.callApi(t, "POST", "/api/v1/accounts", admin, account)
	assert.Equal(t, 400, code)
	account["role"], account["ends"] = "scorer", "some day"
	code, _ = web.callApi(t, "POST", "/api/v1/accounts", admin, account)
	assert.Equal(t, 400, code)
	account["ends"] = "tonight"
	code, answer := web.callApi(t, "POST", "/api/v1/accounts", admin, account)
	require.Equal(t, http.StatusCreated, code, answer)
	assert.NotNil(t, answer["account"].(fields)["endsAt"])
}

func TestInviteForOneEvening(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	code, _ := web.callApi(t, "POST", "/api/v1/invites", admin, fields{"role": "admin", "ends": "tonight"})
	assert.Equal(t, 400, code)
	code, answer := web.callApi(t, "POST", "/api/v1/invites", admin,
		fields{"role": "scorer", "maxUses": 10, "hours": 168, "ends": "tonight"})
	require.Equal(t, http.StatusCreated, code, answer)
	// The code is of no use after its accounts have ended.
	invite := answer["invite"].(fields)
	assert.Equal(t, invite["endsAt"], invite["expiresAt"])
	code, answer = web.callApi(t, "POST", "/api/v1/auth/join", "",
		fields{"code": answer["code"], "username": "guest", "password": "password-of-guest"})
	require.Less(t, code, 300, answer)
	user, err := web.arena.Database.GetUserByUsername("guest")
	require.NoError(t, err)
	assert.False(t, user.EndsAt.IsZero())
	assert.True(t, user.Active())
}

func TestDeviceRuleEndsByItself(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	controller := serveTestFieldApp(t)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	path := "/api/v1/access/devices/" + testLaptop
	code, answer := web.callApi(t, "PATCH", path, admin, fields{"preset": "trusted", "ends": "tonight"})
	require.Equal(t, 200, code, answer)
	end, err := time.Parse(time.RFC3339, controller.Profile.NetworkRules().Devices[testLaptop].Until)
	require.NoError(t, err)
	assert.Equal(t, fieldctl.EveningEnds, end.Local().Hour())
	code, _ = web.callApi(t, "PATCH", path, admin, fields{"ends": "never"})
	assert.Equal(t, 400, code)
	code, _ = web.callApi(t, "PATCH", path, admin, fields{"preset": "usual"})
	assert.Equal(t, 200, code)
	assert.Nil(t, controller.Profile.NetworkRules().Devices[testLaptop])
}

func TestPersonInWords(t *testing.T) {
	now := time.Now()
	scorer := model.User{Role: model.RoleScorer}
	assert.Equal(t, "Can watch, stop robots, score matches and correct results.", personCan(&scorer, true, now))
	assert.Contains(t, personCan(&scorer, false, now), "So can everybody else")
	team := model.User{Role: model.RoleTeam, Team: 1690, EndsAt: now.Add(time.Hour)}
	assert.Contains(t, personCan(&team, true, now), "stop their own robot and reach their own robot, until ")
	assert.Equal(t, "Can do everything.", personCan(&model.User{Role: model.RoleAdmin}, true, now))
	assert.Contains(t, personCan(&model.User{Disabled: true}, true, now), "turned off")
	assert.Contains(t, personCan(&model.User{Pending: true}, true, now), "until you answer")
}
