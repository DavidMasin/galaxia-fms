package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

// Everybody hears what is for them, and nothing else.
func TestNoticesAreForThoseTheyAreFor(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	description := loadApiDescription(t)
	feed := web.arena.Notices
	robot := []model.Permission{model.PermRobot}
	feed.Raise(notices.Notice{Key: "forgotten", Title: "For nobody in particular"})
	feed.Raise(notices.Notice{Key: "all", For: []model.Permission{model.PermView}})
	feed.Raise(notices.Notice{Key: "settings", For: []model.Permission{model.PermSettings}})
	feed.Raise(notices.Notice{Key: "robot", For: robot, Team: 254})
	feed.Raise(notices.Notice{Key: "other robot", For: robot, Team: 1114})
	feed.Raise(notices.Notice{Key: "computers", Kind: notices.Computer})
	feed.Raise(notices.Notice{Key: "one", Users: []string{personOf(model.RoleScorer)}})
	hash, err := model.HashPassword("password-of-person")
	require.NoError(t, err)
	require.NoError(t, web.arena.Database.AddUser(
		&model.User{Username: "team254", Role: model.RoleTeam, Team: 254, PasswordHash: hash}))

	see := func(headers map[string]string) []string {
		recorder := web.request("GET", "/api/v1/notices", "", headers)
		description.check(t, "GET", "/api/v1/notices", recorder)
		require.Equal(t, 200, recorder.Code, recorder.Body.String())
		var answer apiNotices
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		keys := []string{}
		for _, notice := range answer.Notices {
			keys = append(keys, notice.Key)
		}
		return keys
	}
	signedIn := func(who string) map[string]string { return bearer(web.appLogin(t, who, "password-of-person")) }
	assert.Equal(t, []string{"computers", "other robot", "robot", "settings", "all"}, see(signedIn(personOf(model.RoleAdmin))))
	assert.Equal(t, []string{"one", "all"}, see(signedIn(personOf(model.RoleScorer))))
	assert.Equal(t, []string{"other robot", "robot", "all"}, see(signedIn(personOf(model.RoleTechnician))))
	assert.Equal(t, []string{"robot", "all"}, see(signedIn("team254")))
	// A program may not let a computer in, so it does not hear of one.
	assert.NotContains(t, see(bearer(appToken(t, web, model.RoleAdmin))), "computers")
	// Watching is open to everybody here.
	assert.Equal(t, []string{"all"}, see(nil))
}

func TestNoticesSeen(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	description := loadApiDescription(t)
	web.arena.Notices.Raise(notices.Notice{Key: "a", For: []model.Permission{model.PermView}})
	id := web.arena.Notices.List()[0].Id
	seen := func(body string, headers map[string]string, status int) string {
		recorder := web.request("POST", "/api/v1/notices/seen", body, headers)
		require.Equal(t, status, recorder.Code, recorder.Body.String())
		description.check(t, "POST", "/api/v1/notices/seen", recorder)
		return recorder.Body.String()
	}
	body, err := json.Marshal(map[string]int64{"id": id})
	require.NoError(t, err)
	scorer := bearer(web.appLogin(t, personOf(model.RoleScorer), "password-of-person"))
	before, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	assert.JSONEq(t, `{"seen":`+string(body[6:len(body)-1])+`}`, seen(string(body), scorer, 200))
	seen("nonsense", scorer, 400)
	seen(string(body), nil, 200) // There is nobody to remember it for.
	assert.Equal(t, id, web.arena.Notices.Seen(personOf(model.RoleScorer)))
	assert.Zero(t, web.arena.Notices.Seen(personOf(model.RoleAdmin)))
	// Looking at the list is nothing for the activity log.
	after, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	assert.Len(t, after, len(before))
}

func TestNoticesAsTheyCome(t *testing.T) {
	web := setupTestWeb(t)
	server, address := web.startTestServer()
	defer server.Close()
	for _, path := range []string{"/api/v1/notices/ws", "/api/v1/app/live"} {
		conn, _, err := gorillawebsocket.DefaultDialer.Dial(address+path, http.Header{})
		require.NoError(t, err)
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
		next := func() apiNotices {
			for {
				var message struct {
					Type string
					Data json.RawMessage
				}
				require.NoError(t, conn.ReadJSON(&message))
				if message.Type == "notices" {
					var answer apiNotices
					require.NoError(t, json.Unmarshal(message.Data, &answer))
					return answer
				}
			}
		}
		next()
		web.arena.Notices.Raise(notices.Notice{Key: path, Title: "News", For: []model.Permission{model.PermView}})
		assert.Equal(t, path, next().Notices[0].Key)
		web.arena.Notices.Clear(path)
		assert.NotNil(t, next().Notices[0].OverAt)
		conn.Close()
	}
}
