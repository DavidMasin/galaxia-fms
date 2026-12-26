package web

import (
	"bytes"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// startTeamEStopTestMatch starts a match with every station bypassed and runs it into its autonomous phase.
func startTeamEStopTestMatch(t *testing.T, web *Web) {
	web.arena.Do(func() {
		for _, allianceStation := range web.arena.AllianceStations {
			allianceStation.Bypass = true
		}
		require.Nil(t, web.arena.StartMatch())
	})
	web.arena.Update()
	web.arena.Do(func() {
		require.Equal(t, field.InMatch, web.arena.MatchState)
		require.Equal(t, "auto", web.arena.CurrentPhase().ID)
	})
}

// dialTeamEStopDisplay connects to the team E-stop display's websocket with the given query and headers.
func dialTeamEStopDisplay(t *testing.T, wsUrl, query string, header http.Header) *websocket.Websocket {
	conn, _, err := gorillawebsocket.DefaultDialer.Dial(wsUrl+"/displays/team_estop/websocket?"+query, header)
	require.Nil(t, err)
	t.Cleanup(func() { conn.Close() })
	return websocket.NewTestWebsocket(conn)
}

// stationStops returns the E-stop and A-stop of a station, read with the arena's lock held.
func stationStops(web *Web, station string) (eStop, aStop bool) {
	web.arena.Do(func() {
		eStop, aStop = web.arena.AllianceStations[station].EStop, web.arena.AllianceStations[station].AStop
	})
	return
}

// lockedBuffer is a log destination that the server's goroutines and the test can use at the same time.
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (buffer *lockedBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.Write(data)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.String()
}

func TestTeamEStopDisplay(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/displays/team_estop")
	assert.Equal(t, 302, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Location"), "displayId=100")
	assert.Contains(t, recorder.Header().Get("Location"), "station=R1")

	recorder = web.getHttpResponse("/displays/team_estop?displayId=1&station=B1")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Team E-Stop Display - Untitled Event - Galaxia FMS")
	assert.Contains(t, recorder.Body.String(), "eStopButton")
	assert.Contains(t, recorder.Body.String(), "aStopButton")
	assert.Contains(t, recorder.Body.String(), `data-station-valid="true"`)
	assert.NotContains(t, recorder.Body.String(), "INVALID STATION")

	// A display set up for a station that is not a team's still gets the page, but marked as unusable.
	for _, station := range []string{"N1", ""} {
		recorder = web.getHttpResponse("/displays/team_estop?displayId=1&station=" + station)
		assert.Equal(t, 200, recorder.Code, station)
		assert.Contains(t, recorder.Body.String(), `data-station-valid="false"`, station)
		assert.Contains(t, recorder.Body.String(), "INVALID STATION", station)
	}

	// The station is shown as text, never as markup.
	recorder = web.getHttpResponse("/displays/team_estop?displayId=1&station=%3Cscript%3Ealert(1)%3C/script%3E")
	assert.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "<script>alert")
	assert.Contains(t, recorder.Body.String(), "&lt;script&gt;alert(1)&lt;/script&gt;")

	// With logins off, as for every other page, the buttons work without one.
	assert.Contains(t, recorder.Body.String(), `data-authorized="true"`)
	assert.NotContains(t, recorder.Body.String(), "loginRequired")
}

func TestTeamEStopDisplayLogin(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "admin"
	_, err := web.arena.Database.CreateUser("ref", "referee-password", model.RoleReferee)
	require.Nil(t, err)
	_, err = web.arena.Database.CreateUser("scorer", "scorer-password", model.RoleScorer)
	require.Nil(t, err)
	_, err = web.arena.Database.CreateUser("viewer", "viewer-password", model.RoleReadOnly)
	require.Nil(t, err)

	// Without logging in, the display still gets the page, but marked as unauthorized and with a link to log in that
	// comes back to it.
	path := "/displays/team_estop?displayId=1&station=B1"
	recorder := web.getHttpResponse(path)
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `data-authorized="false"`)
	assert.Contains(t, recorder.Body.String(), "loginRequired")
	assert.Contains(t, recorder.Body.String(), `/login?redirect=%2Fdisplays%2Fteam_estop%3FdisplayId%3D1%26station%3DB1`)

	// Every role that works on the field may use the buttons; one that only watches may not.
	for _, login := range []struct {
		username, password string
		authorized         bool
	}{
		{"admin", "admin", true}, {"ref", "referee-password", true}, {"scorer", "scorer-password", true},
		{"viewer", "viewer-password", false},
	} {
		recorder = web.getHttpResponseWithHeaders(path, loginAs(t, web, login.username, login.password))
		assert.Equal(t, 200, recorder.Code, login.username)
		if login.authorized {
			assert.Contains(t, recorder.Body.String(), `data-authorized="true"`, login.username)
		} else {
			assert.Contains(t, recorder.Body.String(), `data-authorized="false"`, login.username)
		}
	}
}

func TestTeamEStopDisplayWebsocket(t *testing.T) {
	web := setupTestWeb(t)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=B2", nil)

	// The display is told whether it may stop robots before anything else, then gets the state of the field.
	assert.Equal(t, map[string]any{"Authorized": true}, readWebsocketType(t, ws, "authorization"))
	readWebsocketTypes(t, ws, 10, "displayConfiguration", "game", "arenaStatus", "matchLoad", "matchTime")

	// Before the match, the E-stop is refused and the A-stop can be made and released.
	ws.Write("eStop", nil)
	assert.Contains(t, readWebsocketUntil(t, ws, "error"), "when a match is not in progress")
	assert.Equal(t, [2]bool{false, false}, pair(stationStops(web, "B2")))
	ws.Write("aStop", nil)
	waitForStops(t, web, "B2", [2]bool{false, true})
	ws.Write("aStopRelease", nil)
	waitForStops(t, web, "B2", [2]bool{false, false})

	// During the autonomous phase, the display stops only its own station, and the A-stop cannot be released.
	startTeamEStopTestMatch(t, web)
	ws.Write("aStop", nil)
	waitForStops(t, web, "B2", [2]bool{false, true})
	ws.Write("aStopRelease", nil)
	assert.Contains(t, readWebsocketUntil(t, ws, "error"), "cannot release A-stop once the match has started")
	ws.Write("eStop", nil)
	waitForStops(t, web, "B2", [2]bool{true, true})
	for _, station := range []string{"R1", "R2", "R3", "B1", "B3"} {
		assert.Equal(t, [2]bool{false, false}, pair(stationStops(web, station)), station)
	}

	// After the autonomous phase, the A-stop is refused.
	web.arena.Do(func() {
		web.arena.MatchStartTime = time.Now().Add(-25 * time.Second)
	})
	web.arena.Update()
	_, aStop := stationStops(web, "B2")
	assert.False(t, aStop)
	ws.Write("aStop", nil)
	assert.Contains(t, readWebsocketUntil(t, ws, "error"), "cannot A-stop robot after the autonomous period")
	_, aStop = stationStops(web, "B2")
	assert.False(t, aStop)

	ws.Write("bogus", nil)
	assert.Contains(t, readWebsocketUntil(t, ws, "error"), "Invalid message type 'bogus'")
}

// waitForStops waits for a station's E-stop and A-stop to be as wanted. The arenaStatus that a stop sends cannot be
// told from one already on its way (a match starting sends several), so the station itself is watched.
func waitForStops(t *testing.T, web *Web, station string, want [2]bool) {
	t.Helper()
	assert.Eventually(t, func() bool { return pair(stationStops(web, station)) == want }, 5*time.Second,
		5*time.Millisecond, "%s: want E-stop and A-stop %v, have %v", station, want, pair(stationStops(web, station)))
}

// pair turns two results into an array, so that both can be compared at once.
func pair(first, second bool) [2]bool {
	return [2]bool{first, second}
}

func TestTeamEStopDisplayWebsocketLogin(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "admin"
	teamEStopAuthorizationCheckPeriod = 10 * time.Millisecond
	defer func() { teamEStopAuthorizationCheckPeriod = time.Second }()
	server, wsUrl := web.startTestServer()
	defer server.Close()
	startTeamEStopTestMatch(t, web)

	// Without logging in, the display still connects and gets the state of the field, but every stop is refused.
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=B2", nil)
	assert.Equal(t, map[string]any{"Authorized": false}, readWebsocketType(t, ws, "authorization"))
	readWebsocketUntil(t, ws, "arenaStatus")
	for _, messageType := range []string{"eStop", "aStop", "aStopRelease"} {
		ws.Write(messageType, nil)
		assert.Contains(t, readWebsocketUntil(t, ws, "error"), "must be logged in with an account that may stop robots", messageType)
	}
	assert.Equal(t, [2]bool{false, false}, pair(stationStops(web, "B2")))

	// Once logged in, the stops work, and each is logged with the display that sent it.
	headers := loginAs(t, web, "admin", "admin")
	ws2 := dialTeamEStopDisplay(t, wsUrl, "displayId=2&station=B2", http.Header{"Cookie": {headers["Cookie"]}})
	assert.Equal(t, map[string]any{"Authorized": true}, readWebsocketType(t, ws2, "authorization"))
	readWebsocketUntil(t, ws2, "arenaStatus")
	var logBuffer lockedBuffer
	log.SetOutput(&logBuffer)
	defer log.SetOutput(os.Stderr)
	ws2.Write("eStop", nil)
	waitForStops(t, web, "B2", [2]bool{true, false})
	assert.Contains(t, logBuffer.String(), "Team E-stop display 2 (nickname \"\", address 127.0.0.1:")
	assert.Contains(t, logBuffer.String(), "station B2) sent eStop: accepted")

	// Once the session ends, the display is told straight away, so that it shows the login banner before anyone
	// presses a button, and the stops are refused without the display reconnecting.
	web.arena.Do(func() {
		assert.Nil(t, web.arena.Database.TruncateUserSessions())
	})
	assert.Equal(t, map[string]any{"Authorized": false}, readWebsocketUntil(t, ws2, "authorization"))
	ws2.Write("aStop", nil)
	assert.Contains(t, readWebsocketUntil(t, ws2, "error"), "must be logged in with an account that may stop robots")
	_, aStop := stationStops(web, "B2")
	assert.False(t, aStop)
	assert.Contains(t, logBuffer.String(), "sent aStop: rejected: This display must be logged in with an account that may stop robots")
}

func TestTeamEStopDisplayWebsocketTimeout(t *testing.T) {
	web := setupTestWeb(t)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=R3", nil)
	readWebsocketUntil(t, ws, "arenaStatus")

	// During and just after a timeout, the A-stop can be made and released.
	for _, matchState := range []field.MatchState{field.TimeoutActive, field.PostTimeout} {
		web.arena.Do(func() {
			web.arena.MatchState = matchState
		})
		ws.Write("aStop", nil)
		waitForStops(t, web, "R3", [2]bool{false, true})
		ws.Write("aStopRelease", nil)
		waitForStops(t, web, "R3", [2]bool{false, false})
	}
}

func TestTeamEStopDisplayWebsocketInvalidStation(t *testing.T) {
	web := setupTestWeb(t)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	startTeamEStopTestMatch(t, web)

	// The display still connects, so that it can be reconfigured, but every stop is refused.
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=N1", nil)
	readWebsocketType(t, ws, "authorization")
	readWebsocketUntil(t, ws, "arenaStatus")
	for _, messageType := range []string{"eStop", "aStop", "aStopRelease"} {
		ws.Write(messageType, nil)
		assert.Contains(t, readWebsocketUntil(t, ws, "error"), "not configured for a valid alliance station", messageType)
	}
	for _, station := range []string{"R1", "R2", "R3", "B1", "B2", "B3"} {
		assert.Equal(t, [2]bool{false, false}, pair(stationStops(web, station)), station)
	}
}

func TestTeamEStopDisplayWebsocketStationReadOnce(t *testing.T) {
	web := setupTestWeb(t)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=B1", nil)
	readWebsocketUntil(t, ws, "arenaStatus")

	// A second display registering with the same id but another station replaces the shared configuration, but does
	// not change which station the first display stops.
	ws2 := dialTeamEStopDisplay(t, wsUrl, "displayId=1&station=R2", nil)
	readWebsocketUntil(t, ws2, "arenaStatus")
	web.arena.Do(func() {
		assert.Equal(t, "R2", web.arena.Displays["1"].DisplayConfiguration.Configuration["station"])
	})

	startTeamEStopTestMatch(t, web)
	ws.Write("eStop", nil)
	waitForStops(t, web, "B1", [2]bool{true, false})
	eStop, _ := stationStops(web, "R2")
	assert.False(t, eStop)
}

func TestTeamEStopLoginSessionExpiry(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "admin"

	// A login from anywhere else is unchanged: the cookie lasts until the browser is closed, and the session does not
	// expire.
	recorder := web.postHttpResponse("/login?redirect=%2Fmatch_play", "username=admin&password=admin")
	assert.Equal(t, 303, recorder.Code)
	assert.NotContains(t, recorder.Header().Get("Set-Cookie"), "Max-Age")
	oldSession := model.UserSession{
		Token:     "old-token",
		Username:  model.AdminUsername,
		CreatedAt: time.Now().Add(-teamEStopSessionDuration - time.Hour),
	}
	assert.Nil(t, web.arena.Database.CreateUserSession(&oldSession))
	recorder = web.getHttpResponseWithHeaders("/match_play", map[string]string{"Cookie": sessionTokenCookie + "=old-token"})
	assert.Equal(t, 200, recorder.Code)

	// A login from a team E-stop display survives the browser restarting, for a limited time.
	recorder = web.postHttpResponse(
		"/login?redirect=%2Fdisplays%2Fteam_estop%3FdisplayId%3D1%26station%3DR1", "username=admin&password=admin",
	)
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, "/displays/team_estop?displayId=1&station=R1", recorder.Header().Get("Location"))
	assert.Contains(t, recorder.Header().Get("Set-Cookie"), "Max-Age=57600")
	cookie, _, _ := strings.Cut(recorder.Header().Get("Set-Cookie"), ";")
	token, _ := strings.CutPrefix(cookie, sessionTokenCookie+"=")
	session, err := web.arena.Database.GetUserSessionByToken(token)
	assert.Nil(t, err)
	if assert.NotNil(t, session) {
		assert.WithinDuration(t, time.Now().Add(teamEStopSessionDuration), session.ExpiresAt, time.Minute)
	}
	recorder = web.getHttpResponseWithHeaders("/match_play", map[string]string{"Cookie": cookie})
	assert.Equal(t, 200, recorder.Code)

	// Once such a session has expired, it is refused and deleted, even if the cookie is still sent.
	expiredSession := model.UserSession{
		Token:     "expired-token",
		Username:  model.AdminUsername,
		CreatedAt: time.Now().Add(-teamEStopSessionDuration - time.Minute),
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	assert.Nil(t, web.arena.Database.CreateUserSession(&expiredSession))
	recorder = web.getHttpResponseWithHeaders(
		"/match_play", map[string]string{"Cookie": sessionTokenCookie + "=expired-token"},
	)
	assert.Equal(t, 307, recorder.Code)
	session, err = web.arena.Database.GetUserSessionByToken("expired-token")
	assert.Nil(t, err)
	assert.Nil(t, session)
}

func TestTeamEStopDisplayPublishesCommands(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "admin"
	_, err := web.arena.Database.CreateUser("ref", "referee-password", model.RoleReferee)
	require.Nil(t, err)
	server, wsUrl := web.startTestServer()
	defer server.Close()
	events := web.arena.Bus.Subscribe([]string{"station.stop_command"}, 10)
	defer events.Close()
	nextEvent := func() map[string]any {
		t.Helper()
		select {
		case event := <-events.C:
			return event.Data.(map[string]any)
		case <-time.After(2 * time.Second):
			require.Fail(t, "no station.stop_command event")
			return nil
		}
	}

	// A command that is refused is published, with why, so that the journal keeps it.
	ws := dialTeamEStopDisplay(t, wsUrl, "displayId=7&nickname=Red+one&station=R1", nil)
	readWebsocketUntil(t, ws, "arenaStatus")
	ws.Write("aStop", nil)
	readWebsocketUntil(t, ws, "error")
	assert.Equal(
		t,
		map[string]any{
			"station": "R1", "command": "astop", "accepted": false, "display": "7", "nickname": "Red one",
			"address": "127.0.0.1", "user": "",
			"reason": "This display must be logged in with an account that may stop robots.",
		},
		nextEvent(),
	)

	// So is one that is carried out, with the login that made it.
	headers := loginAs(t, web, "ref", "referee-password")
	ws2 := dialTeamEStopDisplay(t, wsUrl, "displayId=8&station=B1", http.Header{"Cookie": {headers["Cookie"]}})
	readWebsocketUntil(t, ws2, "arenaStatus")
	ws2.Write("aStop", nil)
	assert.Equal(
		t,
		map[string]any{
			"station": "B1", "command": "astop", "accepted": true, "display": "8", "nickname": "",
			"address": "127.0.0.1", "user": "ref",
		},
		nextEvent(),
	)
	ws2.Write("aStopRelease", nil)
	event := nextEvent()
	assert.Equal(t, "astop_release", event["command"])
	assert.Equal(t, true, event["accepted"])

	// A message that is not a stop command is not one.
	ws2.Write("bogus", nil)
	readWebsocketUntil(t, ws2, "error")
	select {
	case event := <-events.C:
		assert.Fail(t, "unexpected event", "%v", event.Data)
	case <-time.After(100 * time.Millisecond):
	}
}
