package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

const testLaptop = "b8:af:67:00:00:12"

// serveTestFieldApp puts a simulated field app behind the FMS.
func serveTestFieldApp(t *testing.T) *fieldctl.Controller {
	profile := fieldctl.DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	controller := fieldctl.NewController(profile, fieldctl.NewSimulatedHardware(profile, "normal"), true)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/access/overview", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("robot") != "" {
			controller.LookAtRobot()
		}
		writeJson(w, http.StatusOK, controller.AccessOverview(r.Context()))
	})
	mux.HandleFunc("PUT /api/access/device/{mac}", func(w http.ResponseWriter, r *http.Request) {
		var change fieldctl.AccessChange
		_ = json.NewDecoder(r.Body).Decode(&change)
		apply := controller.ChangeAccess
		if change.ForRobot() {
			apply = controller.ChangeRobotDevice
		}
		overview, said, err := apply(r.Context(), r.PathValue("mac"), change)
		if err != nil {
			writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]any{"overview": overview, "said": said})
	})
	mux.HandleFunc("PUT /api/access/robot", func(w http.ResponseWriter, r *http.Request) {
		var request fieldctl.RobotListRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		overview, said, err := controller.ChangeRobotList(r.Context(), request)
		if err != nil {
			writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]any{"overview": overview, "said": said})
	})
	mux.HandleFunc("PUT /api/access/asking/{key}", func(w http.ResponseWriter, r *http.Request) {
		_, _, err := controller.AnswerAsking(r.Context(), r.PathValue("key"), true)
		writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
	})
	mux.HandleFunc("GET /api/robot-computers", func(w http.ResponseWriter, r *http.Request) {
		computers, _ := controller.FindRobotComputers(r.URL.Query().Get("code"))
		writeJson(w, http.StatusOK, computers)
	})
	mux.HandleFunc("GET /api/join", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, controller.JoinStart())
	})
	mux.HandleFunc("POST /api/robot-computers/{key}", func(w http.ResponseWriter, r *http.Request) {
		var answer fieldctl.ComputerAnswer
		_ = json.NewDecoder(r.Body).Decode(&answer)
		said, err := controller.AnswerComputer(r.PathValue("key"), answer)
		if err != nil {
			writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		computers, _ := controller.RobotComputers()
		writeJson(w, http.StatusOK, map[string]any{"computers": computers, "said": said})
	})
	changed := func(w http.ResponseWriter, said string, err error) {
		if err != nil {
			writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		computers, _ := controller.RobotComputers()
		writeJson(w, http.StatusOK, map[string]any{"computers": computers, "said": said})
	}
	mux.HandleFunc("POST /api/robot-computers/{key}/extend", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Hours int }
		_ = json.NewDecoder(r.Body).Decode(&request)
		said, err := controller.ExtendComputer(r.PathValue("key"), request.Hours)
		changed(w, said, err)
	})
	mux.HandleFunc("POST /api/robot-computers/{key}/end-soon", func(w http.ResponseWriter, r *http.Request) {
		said, err := controller.EndComputerSoon(r.PathValue("key"))
		changed(w, said, err)
	})
	mux.HandleFunc("POST /api/computers/test", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ From, To string }
		_ = json.NewDecoder(r.Body).Decode(&request)
		if request.To != testLaptop {
			writeJsonError(w, http.StatusUnprocessableEntity, fieldctl.ErrTest.Error())
			return
		}
		writeJson(w, http.StatusOK, fieldctl.ComputerTest{Answer: fieldctl.TestNo, Tried: true, AsChosen: true,
			Text: "This computer tried and did not get in."})
	})
	server := httptest.NewServer(mux)
	previous := fieldAppUrl
	fieldAppUrl = server.URL
	t.Cleanup(func() {
		fieldAppUrl = previous
		server.Close()
	})
	return controller
}

func TestAccessPageAndApi(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	controller := serveTestFieldApp(t)
	description := loadApiDescription(t)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	do := func(method, path, described, body string, status int) map[string]any {
		headers := bearer(admin)
		headers["Content-Type"] = "application/json"
		recorder := web.request(method, path, body, headers)
		require.Equal(t, status, recorder.Code, recorder.Body.String())
		description.check(t, method, described, recorder)
		var answer map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer
	}
	const all, device, asking = "/api/v1/access", "/api/v1/access/devices/{mac}", "/api/v1/access/asking/{key}"
	answer := do("GET", all, all, "", 200)
	assert.Len(t, answer["people"], len(model.Roles))
	assert.NotEmpty(t, answer["network"].(fields)["devices"])
	assert.NotContains(t, fmt.Sprint(answer), "pbkdf2")

	path := "/api/v1/access/devices/" + testLaptop
	do("PATCH", path, device, `{"name":"Scoring laptop","things":{"galaxia":"scorer"}}`, 200)
	assert.Equal(t, "scorer", controller.Profile.NetworkRules().Devices[testLaptop].Galaxia)
	do("PATCH", path, device, `{"things":{"galaxia":"admin"}}`, 400)
	do("PATCH", path, device, `{"things":`, 400)
	do("POST", "/api/v1/access/asking/nobody", asking, `{"letIn":true}`, 400)

	// The robot's own list, from the same place.
	const robot = "/api/v1/access/robot"
	do("PATCH", path, device, `{"things":{"robot":"listed"}}`, 400)
	do("POST", robot, robot, `{"action":"on"}`, 400)
	controller.Profile.RobotRadio.TeamNumber = 5987
	controller.Refresh(t.Context())
	do("POST", robot, robot, `{"action":"prepare"}`, 200)
	do("PATCH", path, device, `{"things":{"robot":"listed"}}`, 200)
	answer = do("POST", robot, robot, `{"action":"on"}`, 200)
	assert.NotNil(t, answer["network"].(fields)["robot"].(fields)["checked"])
	do("PATCH", path, device, `{"things":{"robot":""}}`, 400)
	do("PATCH", path, device, `{"things":{"robot":""},"confirm":true}`, 200)
	assert.Equal(t, true, answer["network"].(fields)["robot"].(fields)["on"])
	assert.Equal(t, 45*time.Second, accessLimit(&fieldctl.AccessChange{Things: map[string]string{"robot": ""}}))
	assert.Equal(t, accessChangeLimit, accessLimit(&fieldctl.AccessChange{Preset: "out"}))

	const try = "/api/v1/access/try"
	assert.Equal(t, "The field's computer tried and did not get in.",
		do("POST", try, try, `{"to":"`+testLaptop+`"}`, 200)["text"])
	do("POST", try, try, `{"to":"nothing"}`, 400)
	entries, err := web.arena.Database.GetAuditEntries(0, 100)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprint(entries), "Scoring laptop ("+testLaptop+"): Galaxia: Scorer, without signing in")

	assert.Contains(t, fmt.Sprint(entries), "put on the robot's list")
	assert.Contains(t, fmt.Sprint(entries), "The robot's list: switched on")

	// Only who manages accounts sees or changes any of it, whatever else they may.
	for _, role := range model.Roles {
		if role == model.RoleAdmin {
			continue
		}
		token := web.appLogin(t, personOf(role), "password-of-person")
		assert.Equal(t, 403, web.request("GET", all, "", bearer(token)).Code, role)
		assert.Equal(t, 403, web.request("PATCH", path, `{"preset":"usual"}`, bearer(token)).Code, role)
		assert.Equal(t, 403, web.request("POST", "/api/v1/access/asking/x", `{"letIn":true}`, bearer(token)).Code, role)
		assert.Equal(t, 403, web.request("POST", robot, `{"action":"off"}`, bearer(token)).Code, role)
		assert.Equal(t, 403, web.request("POST", try, `{"to":"x"}`, bearer(token)).Code, role)
		if role != model.RoleMentor { // Who gets the part with the computers.
			assert.Equal(t, 403, web.request("GET", "/setup/access", "", bearer(token)).Code, role)
		}
	}
	assert.Equal(t, 401, web.getHttpResponse(all).Code)
	assert.Equal(t, 200, web.request("GET", "/setup/access", "", bearer(admin)).Code)

	// Without the field app the people are still there, and a device cannot be changed.
	fieldAppUrl = "http://127.0.0.1:1"
	answer = do("GET", all, all, "", 200)
	assert.Nil(t, answer["network"])
	assert.NotEmpty(t, answer["devicesError"])
	do("PATCH", path, device, `{"preset":"out"}`, 502)
	do("POST", robot, robot, `{"action":"off"}`, 502)
}

func TestSinglePermissionsOverTheApi(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	admin := web.appLogin(t, personOf(model.RoleAdmin), "password-of-person")
	user, err := web.arena.Database.GetUserByUsername(personOf(model.RoleOperator))
	require.NoError(t, err)
	operator := web.appLogin(t, user.Username, "password-of-person")
	assert.Equal(t, 200, web.request("GET", "/match_play", "", bearer(operator)).Code)

	path := fmt.Sprint("/api/v1/accounts/", user.Id)
	code, answer := web.callApi(t, "PATCH", path, admin,
		fields{"permissions": fields{"run_matches": false, "devices": true}})
	require.Equal(t, 200, code, answer)
	account := answer["account"].(fields)
	assert.Equal(t, []any{"run_matches"}, account["withheld"])
	assert.Equal(t, []any{"devices"}, account["extra"])
	// It counts at once, for somebody who is signed in.
	refused := web.request("GET", "/match_play", "", bearer(operator))
	assert.Equal(t, 403, refused.Code)
	assert.Contains(t, refused.Body.String(), "taken away from your account")

	code, _ = web.callApi(t, "PATCH", path, admin, fields{"permissions": fields{"run_match": true}})
	assert.Equal(t, 400, code)
	code, _ = web.callApi(t, "PATCH", path, admin, fields{"permissions": fields{"stop": false}})
	assert.Equal(t, 400, code)
	code, answer = web.callApi(t, "PATCH", path, admin, fields{"role": "admin"})
	require.Equal(t, 200, code, answer)
	assert.Empty(t, answer["account"].(fields)["withheld"])
}
