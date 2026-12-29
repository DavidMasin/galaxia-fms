package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// readWorkshop reads messages until one is as asked, and returns it.
func readWorkshop(t *testing.T, ws *websocket.Websocket, asked func(message *workshopMessage) bool) *workshopMessage {
	deadline := time.Now().Add(8 * time.Second)
	var last []byte
	for time.Now().Before(deadline) {
		kind, data, err := ws.ReadWithTimeout(5 * time.Second)
		require.NoError(t, err)
		if kind != "workshop" || data == nil {
			continue
		}
		encoded, err := json.Marshal(data)
		require.NoError(t, err)
		last = encoded
		message := &workshopMessage{}
		require.NoError(t, json.Unmarshal(encoded, message))
		if asked(message) {
			return message
		}
	}
	require.Fail(t, "the message did not come", "the last was %s", last)
	return nil
}

func openWorkshop(t *testing.T, web *Web) *websocket.Websocket {
	mux := newRouteMux(web.lockedHandler)
	screens := web.addWorkshopRoutes(mux)
	server := httptest.NewServer(mux)
	address := "ws" + strings.TrimPrefix(server.URL, "http") + "/displays/workshop/websocket?displayId=1"
	conn, _, err := gorillawebsocket.DefaultDialer.Dial(address, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		conn.Close()
		server.Close()
		// The next test may set the field app's address again.
		assert.Eventually(t, func() bool {
			screens.mutex.Lock()
			defer screens.mutex.Unlock()
			return screens.watching == 0
		}, 20*time.Second, 5*time.Millisecond)
		screens.work.Wait()
	})
	return websocket.NewTestWebsocket(conn)
}

// withWorkshopFieldApp has askFieldApp ask a pretended field app.
func withWorkshopFieldApp(t *testing.T, handler http.HandlerFunc) {
	server := httptest.NewServer(handler)
	before := fieldAppUrl
	fieldAppUrl = server.URL
	t.Cleanup(func() {
		fieldAppUrl = before
		server.Close()
	})
}

func TestWorkshopDisplay(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/displays/workshop")
	assert.Equal(t, 302, recorder.Code)
	assert.Equal(t, "/displays/workshop?displayId=100", recorder.Header().Get("Location"))
	recorder = web.getHttpResponse("/displays/workshop?displayId=1")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Workshop - Untitled Event - Galaxia FMS")
	assert.Contains(t, web.getHttpResponse("/setup/displays").Body.String(), "/displays/workshop")
}

// The screen has the robot and its code, also with accounts on, and no names; at an event it has nothing of the robot.
func TestWorkshopScreenShowsTheRobot(t *testing.T) {
	withWorkshopFieldApp(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"waiting": [{"name": "DANA-LAPTOP"}],
			"computers": [{"name": "NOA-PC", "here": true}, {"name": "OLD-PC"}]}`))
	})
	web := setupTestWeb(t)
	robot := readPretendRobot(t, web, "")
	robot.Set("/SmartDashboard/Alerts/.type", "string", "", "Alerts")
	robot.Set("/SmartDashboard/Alerts/warnings", "string[]", "", []any{"Dana broke the arm"})
	web.arena.Do(func() {
		web.arena.EventSettings.AdminPassword = "secret"
		web.arena.EventSettings.PracticeDriver = "Dana"
	})
	ws := openWorkshop(t, web)
	message := readWorkshop(t, ws, func(message *workshopMessage) bool {
		return message.Computers != nil && message.Robot != nil && message.Robot.Alerts == 1
	})
	assert.Equal(t, model.UseProgramming, message.Use)
	assert.Equal(t, 254, message.Robot.Team)
	assert.Equal(t, false, *message.Robot.Enabled)
	assert.Equal(t, 12.5, *message.Robot.Battery)
	assert.False(t, message.Robot.Low)
	assert.NotEmpty(t, message.Code.Version)
	assert.Equal(t, &workshopComputers{LetIn: 2, Here: 1, Waiting: 1}, message.Computers)
	assert.Contains(t, message.Join.Url, ":8770/join")
	assert.Nil(t, message.Practice)
	assert.Nil(t, message.Devices)
	// What this Galaxia has no route for is not there.
	assert.Nil(t, message.Battery)
	assert.Nil(t, message.Check)
	encoded, _ := json.Marshal(message)
	assert.NotRegexp(t, "(?i)dana|noa|laptop", string(encoded))

	robot.Set("/Robot/SystemStats/BatteryVoltage", "double", "V", 11.4)
	readWorkshop(t, ws, func(message *workshopMessage) bool { return message.Robot.Low })
	robot.Set("/FMSInfo/FMSControlWord", "int", "", pretendDriving)
	message = readWorkshop(t, ws, func(message *workshopMessage) bool {
		return message.Robot.Enabled != nil && *message.Robot.Enabled
	})
	assert.False(t, message.Robot.Low, "a battery sags while the robot drives")

	web.arena.Do(func() { web.arena.EventSettings.FieldUse = model.UseEvent })
	message = readWorkshop(t, ws, func(message *workshopMessage) bool { return message.Use == model.UseEvent })
	assert.Nil(t, message.Robot)
	assert.Nil(t, message.Code)
	assert.Nil(t, message.Computers)
	assert.Nil(t, message.Join)
	assert.NotEmpty(t, message.Match)
}

func TestWorkshopScreenShowsPractice(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.Do(func() {
		web.arena.EventSettings.FieldUse = model.UsePractice
		web.arena.EventSettings.PracticeDriver = "Dana"
		alliance := web.arena.Game.Alliances.List[0]
		require.NoError(t, web.arena.Database.CreatePracticeRun(&model.PracticeRun{
			StartedAt: time.Now().Add(-time.Minute), Driver: "Dana", Note: "Dana was tired", Teams: map[string]int{"R1": 254},
			GameId: web.arena.Game.ID, PartName: "Driving only", Seconds: 30, Marks: []float64{1, 2}, MinBattery: 9.8,
			Score: map[string]float64{alliance.ID: 12, web.arena.Game.Alliances.List[1].ID: 0},
		}))
	})
	message := readWorkshop(t, openWorkshop(t, web), func(message *workshopMessage) bool { return true })
	require.NotNil(t, message.Practice)
	assert.Equal(t, "idle", message.Practice.State)
	last := message.Practice.Last
	require.NotNil(t, last)
	assert.Equal(t, "Driving only", last.Part)
	assert.Equal(t, 2, last.Marks)
	assert.Equal(t, []workshopScore{{web.arena.Game.Alliances.List[0].Name, 12}}, last.Scores)
	encoded, _ := json.Marshal(message)
	assert.NotContains(t, string(encoded), "Dana")

	// Where people program, a run that is long over does not stay on the wall.
	web.arena.Do(func() {
		assert.Nil(t, web.workshopPractice(model.UseProgramming))
		part, teams := field.PracticeDriving, map[string]int{"R1": 254}
		require.NoError(t, web.arena.SetUpPractice(field.PracticeSetup{Teams: teams, Part: &part}))
		assert.NotNil(t, web.workshopPractice(model.UseProgramming))
		run := web.arena.Practice().LastRun
		run.StartedAt = time.Now().Add(-time.Hour)
		assert.Nil(t, web.workshopPractice(model.UseProgramming))
		assert.NotNil(t, web.workshopPractice(model.UsePractice))
	})
}

// Nothing is collected without a screen, and a field app that hangs holds up neither the screen nor the arena.
func TestWorkshopCollectsOnlyForAScreen(t *testing.T) {
	hang := make(chan struct{})
	withWorkshopFieldApp(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-hang:
		case <-r.Context().Done():
		}
	})
	defer close(hang)
	web := setupTestWeb(t)
	screens := web.addWorkshopRoutes(newRouteMux(web.lockedHandler))
	message := func() *workshopMessage {
		screens.mutex.Lock()
		defer screens.mutex.Unlock()
		return screens.message
	}
	first, second := screens.watch(), screens.watch()
	assert.Eventually(t, func() bool { return message() != nil }, 5*time.Second, 5*time.Millisecond)
	started := time.Now()
	web.arena.Do(func() {})
	assert.Less(t, time.Since(started), time.Second)
	first()
	before := message()
	assert.Eventually(t, func() bool { return message() != before }, 5*time.Second, 5*time.Millisecond)
	second()
	screens.work.Wait()
	before = message()
	time.Sleep(2 * workshopPeriod)
	assert.Same(t, before, message())
}

// The parts of Galaxia that not every version has, by the shapes that they answer with.
func TestWorkshopAsksOtherParts(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.Do(func() { web.arena.EventSettings.AdminPassword = "secret" })
	answers := map[string]string{
		"/api/v1/robot/code": `{"connected": true, "running": {"version": "0123456789abcdef", "branch": "arm\ntuning",
			"message": "Dana's fix", "starts": ["2026-12-29T15:00:00Z", "2026-12-29T16:00:00Z"]}}`,
		"/api/v1/batteries": `{"current": {"battery": "3", "name": "3", "by": "Dana"},
			"advice": {"level": "now", "words": "Change the battery."}}`,
		"/api/v1/robot/check": `{"lines": [{"id": "can", "name": "CAN", "state": "ok", "words": "Fine."},
			{"id": "computer", "name": "Computer", "state": "warn", "words": "DANA-PC is slow."},
			{"id": "battery", "name": "Battery", "state": "bad", "words": "11.1 V at rest."}], "notKnown": [{"id": "disk"}]}`,
	}
	mux := newRouteMux(web.lockedHandler)
	for path := range answers {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			if web.userMay(w, r, model.PermRobot) {
				_, _ = w.Write([]byte(answers[path]))
			}
		})
	}
	mux.HandleFunc("GET /api/v1/admins", func(w http.ResponseWriter, r *http.Request) {
		if web.userMay(w, r, model.PermSettings) {
			_, _ = w.Write([]byte(`{}`))
		}
	})
	screens := &workshopScreens{Web: web, routes: mux}
	code := screens.askCode(t.Context())
	require.NotNil(t, code)
	assert.Equal(t, "0123456789ab…", code.Version)
	assert.Equal(t, "arm tuning", code.Branch)
	assert.Equal(t, 16, code.Since.Hour())
	assert.True(t, sameVersion("0123456", code.Version))
	assert.False(t, sameVersion("", code.Version))
	assert.Equal(t, &workshopBattery{"3", "Change the battery.", true}, screens.askBattery(t.Context()))
	assert.Equal(t, &workshopCheck{
		Lines: []workshopLine{{"bad", "Battery: 11.1 V at rest."}, {"warn", "Computer"}}, Total: 3, Wrong: 2, NotKnown: 1,
	}, screens.askCheck(t.Context()))
	answers["/api/v1/batteries"] = `{"advice": {"level": "soon", "words": "` + strings.Repeat("a", 500) + `"}}`
	assert.Equal(t, strings.Repeat("a", workshopMostLetters)+"…", screens.askBattery(t.Context()).Advice)
	var nothing struct{}
	assert.False(t, screens.askOwn(t.Context(), "/api/v1/admins", &nothing), "it may only watch and see the robot")
	assert.False(t, screens.askOwn(t.Context(), "/api/v1/not_there", &nothing))
}

func TestWorkshopScreenShowsADrill(t *testing.T) {
	view := workshopPractice{Last: &workshopLastRun{}}
	view.addDrill(json.RawMessage(`{"driver": "Dana", "drill": {"kind": "targets", "count": 3, "goal": 10,
		"target": {"name": "Left loader", "number": 2, "since": 4.2}, "last": 3.1, "problem": ""},
		"lastRun": {"driver": "Dana", "result": {"value": 14, "text": "14 cycles"}, "best": {"text": "12 cycles"},
		"standing": {"best": true, "words": "Dana's best"}}}`))
	assert.Equal(t, &workshopDrill{Count: 3, Goal: 10, Target: "Left loader"}, view.Drill)
	assert.Equal(t, &workshopLastRun{Result: "14 cycles"}, view.Last)

	view = workshopPractice{}
	view.addDrill(json.RawMessage(`{"drill": {"count": 0, "goal": 0, "target": null}, "lastRun": null}`))
	assert.Equal(t, &workshopDrill{}, view.Drill)
	view = workshopPractice{}
	view.addDrill(field.PracticeMessage{})
	assert.Nil(t, view.Drill)
}
