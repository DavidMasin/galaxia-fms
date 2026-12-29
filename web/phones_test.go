package web

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testPushToken = "00fc13adff785122b4ad28809a3420982341241421348097878e577c991de8f0"

func testPushKey(t *testing.T) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	data, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}))
}

func signIn(t *testing.T, web *Web, role model.Role) (string, map[string]string) {
	token := web.appLogin(t, personOf(role), "password-of-person")
	return token, bearer(token)
}

// Each phone is told of what its person may see, once, and not of what it knows already.
func TestWhichPhonesAppleIsAskedFor(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	_, admin := signIn(t, web, model.RoleAdmin)
	_, scorer := signIn(t, web, model.RoleScorer)
	body := `{"token": "` + testPushToken + `"}`

	// Without a key the field does not even keep the token.
	recorder := web.request("POST", "/api/v1/notices/phone", body, admin)
	assert.Equal(t, 200, recorder.Code)
	assert.JSONEq(t, `{"apple": false, "wifi": [], "listens": false}`, recorder.Body.String())
	from := time.Now()
	look := func(after time.Duration) []phoneToTell { return web.phonesToTell(0, from.Add(after)) }
	web.arena.Notices.Raise(notices.Notice{Key: "a", For: []model.Permission{model.PermSettings}})
	assert.Empty(t, look(time.Minute))

	require.NoError(t, web.arena.Phones.SetKey(testPushKey(t), "ABC123DEFG", "DEF123GHIJ"))
	assert.Equal(t, 400, web.request("POST", "/api/v1/notices/phone", `{"token": "../x"}`, admin).Code)
	assert.Contains(t, web.request("POST", "/api/v1/notices/phone", body, admin).Body.String(), `"apple":true`)
	assert.Equal(t, 200, web.request("POST", "/api/v1/notices/phone", `{"token": "`+strings.Repeat("ab", 32)+`"}`, scorer).Code)

	assert.Empty(t, look(time.Second), "The phone may still hear it from the field.")
	told := look(time.Minute)
	require.Len(t, told, 1, "The scorer may not see it.")
	assert.Equal(t, testPushToken, told[0].token)
	assert.Empty(t, look(phoneNewsFor+time.Second))

	// The phone heard it itself, or its app is open.
	web.phones.open(told[0].id)
	assert.Empty(t, web.phonesToTell(0, time.Now().Add(hearItselfFor-time.Second)))
	web.phones.openAt = nil
	assert.Len(t, look(time.Minute), 1)
	web.phones.told(told[0].id, map[string]any{"id": float64(told[0].upTo)})
	assert.Empty(t, look(time.Minute))
	web.arena.Notices.Raise(notices.Notice{Key: "b", Level: notices.Info, For: []model.Permission{model.PermSettings}})
	assert.Empty(t, look(time.Minute))
	web.arena.Notices.Raise(notices.Notice{Key: "c", For: []model.Permission{model.PermSettings}})
	assert.Len(t, look(time.Minute), 1)
	web.arena.Notices.Clear("c")
	assert.Empty(t, look(time.Minute))

	// Somebody else signs in on the same phone, who may see nothing of it.
	web.arena.Notices.Raise(notices.Notice{Key: "d", For: []model.Permission{model.PermSettings}})
	assert.Len(t, look(time.Minute), 1)
	assert.Equal(t, 200, web.request("POST", "/api/v1/notices/phone", body, scorer).Code)
	assert.Empty(t, look(time.Minute))
	assert.Equal(t, 200, web.request("POST", "/api/v1/notices/phone", body, admin).Code)
	assert.Len(t, look(time.Minute), 1)
	assert.Equal(t, 200, web.request("DELETE", "/api/v1/notices/phone", "", admin).Code)
	assert.Empty(t, look(time.Minute))
	// And signed out.
	assert.Equal(t, 200, web.request("POST", "/api/v1/notices/phone", body, admin).Code)
	web.request("POST", "/api/v1/auth/logout", "", admin)
	assert.Empty(t, look(time.Minute))
}

// The token of the listening part hears the notices, and is good for nothing else.
func TestThePhoneListensWithATokenForThatOnly(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	_, admin := signIn(t, web, model.RoleAdmin)
	require.NoError(t, web.arena.Phones.SetWifi([]string{"Field"}))
	key := func() string {
		recorder := web.request("POST", "/api/v1/notices/phone/key", "", admin)
		require.Equal(t, 200, recorder.Code, recorder.Body.String())
		var answer struct {
			Token string `json:"token"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer.Token
	}
	old, listener := key(), key()
	for _, path := range []string{"/api/v1/auth", "/api/v1/notices", "/api/v1/accounts", "/setup/users", "/api/v1/app/live"} {
		recorder := web.request("GET", path, "", bearer(listener))
		if path == "/api/v1/auth" {
			assert.NotContains(t, recorder.Body.String(), personOf(model.RoleAdmin))
		} else {
			assert.GreaterOrEqual(t, recorder.Code, 400, path)
		}
	}
	for _, path := range []string{"/api/v1/notices/phone/key", "/api/v1/notices/phone", "/api/v1/stop"} {
		assert.GreaterOrEqual(t, web.request("POST", path, "{}", bearer(listener)).Code, 400, path)
	}
	// It is not one of the sign-ins that somebody sees.
	assert.NotContains(t, web.request("GET", "/api/v1/auth/sessions", "", admin).Body.String(), `"id":4`)
	assert.Contains(t, web.request("GET", "/api/v1/notices/phone", "", admin).Body.String(), `"listens":true`)

	server, address := web.startTestServer()
	defer server.Close()
	open := func(token string) (*gorillawebsocket.Conn, *http.Response, error) {
		return gorillawebsocket.DefaultDialer.Dial(address+"/api/v1/notices/ws",
			http.Header{"Authorization": {"Bearer " + token}})
	}
	_, _, err := open(old)
	assert.Error(t, err, "The one before it ended.")
	connection, _, err := open(listener)
	require.NoError(t, err)
	defer connection.Close()
	next := func() (answer apiNotices, err error) {
		for {
			var message struct {
				Type string
				Data json.RawMessage
			}
			require.NoError(t, connection.SetReadDeadline(time.Now().Add(5*time.Second)))
			if err = connection.ReadJSON(&message); err != nil {
				return answer, err
			}
			if message.Type == "notices" {
				return answer, json.Unmarshal(message.Data, &answer)
			}
		}
	}
	answer, err := next()
	require.NoError(t, err)
	assert.Empty(t, answer.Notices)
	web.arena.Notices.Raise(notices.Notice{Key: "computers", Kind: notices.Computer})
	answer, err = next()
	require.NoError(t, err)
	require.Len(t, answer.Notices, 1)
	id := answer.Notices[0].Id
	require.NoError(t, connection.WriteJSON(map[string]any{"type": "told", "data": map[string]any{"id": id}}))
	assert.Eventually(t, func() bool {
		web.phones.mutex.Lock()
		defer web.phones.mutex.Unlock()
		return len(web.phones.upTo) == 1
	}, 3*time.Second, 10*time.Millisecond)

	// It ends with the sign-in, also in the middle of a connection.
	assert.Equal(t, 204, web.request("POST", "/api/v1/auth/logout", "", admin).Code)
	web.arena.Notices.Raise(notices.Notice{Key: "computers", Kind: notices.Computer, Again: true})
	_, err = next()
	assert.Error(t, err)
	_, _, err = open(listener)
	assert.Error(t, err)
}

func TestThePageThatTakesTheKey(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	_, admin := signIn(t, web, model.RoleAdmin)
	_, scorer := signIn(t, web, model.RoleScorer)
	key := testPushKey(t)
	body, err := json.Marshal(map[string]string{"key": key, "keyId": "ABC123DEFG", "teamId": "DEF123GHIJ"})
	require.NoError(t, err)
	base := "/api/v1/setup/phone_notices"
	assert.Equal(t, 403, web.request("GET", base, "", scorer).Code)
	assert.Equal(t, 403, web.request("POST", base+"/wifi", `{"wifi": ["x"]}`, scorer).Code)
	recorder := web.request("POST", base+"/key", string(body), admin)
	assert.Equal(t, 403, recorder.Code, "Not from another computer.")
	assert.False(t, web.arena.Phones.State().HasKey)

	require.NoError(t, web.arena.Phones.SetKey(key, "ABC123DEFG", "DEF123GHIJ"))
	recorder = web.request("GET", base, "", admin)
	assert.Contains(t, recorder.Body.String(), `"hasKey":true`)
	assert.NotContains(t, recorder.Body.String(), "PRIVATE")
	assert.Equal(t, 409, web.request("POST", base+"/try", "", admin).Code)
	assert.Equal(t, 200, web.request("POST", "/api/v1/notices/phone", `{"token": "`+testPushToken+`"}`, admin).Code)
	// Gone with the key.
	assert.Contains(t, web.request("DELETE", base+"/key", "", admin).Body.String(), `"applePhones":0`)
	assert.NoError(t, web.tellPhonesOnce(context.Background(), 0, time.Now()))
}
