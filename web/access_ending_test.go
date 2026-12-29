package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
	"time"
)

// peopleApi asks the API as one of the people of addTestUsers, and checks each answer against the description.
type peopleApi struct {
	t           *testing.T
	web         *Web
	description *apiDescription
	tokens      map[model.Role]string
}

func newPeopleApi(t *testing.T) *peopleApi {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	return &peopleApi{t: t, web: web, description: loadApiDescription(t), tokens: map[model.Role]string{}}
}

func (api *peopleApi) as(role model.Role, method, path, described, body string, status int) map[string]any {
	api.t.Helper()
	if api.tokens[role] == "" {
		api.tokens[role] = api.web.appLogin(api.t, personOf(role), "password-of-person")
	}
	recorder := api.web.request(method, path, body, map[string]string{
		"Content-Type": "application/json", "Authorization": "Bearer " + api.tokens[role],
	})
	require.Equal(api.t, status, recorder.Code, recorder.Body.String())
	api.description.check(api.t, method, described, recorder)
	var answer map[string]any
	require.NoError(api.t, json.Unmarshal(recorder.Body.Bytes(), &answer))
	return answer
}

func TestAProgrammersOwnLaptop(t *testing.T) {
	api := newPeopleApi(t)
	controller := serveTestFieldApp(t)
	controller.Profile.RobotRadio.TeamNumber = 5987
	key, _ := computerAsks(t, controller, "Dana's laptop")
	const all, one = "/api/v1/computers", "/api/v1/computers/{key}"
	seen := api.as(model.RoleMentor, "GET", all, all, "", 200)
	waiting := seen["waiting"].([]any)[0].(map[string]any)
	assert.Equal(t, true, waiting["mayLetIn"])
	assert.Equal(t, false, seen["noEnd"])
	assert.Equal(t, "", seen["ownLaptops"].(map[string]any)["id"])
	assert.Contains(t, fmt.Sprint(seen["people"]), personOf(model.RoleProgrammer))
	assert.NotContains(t, fmt.Sprint(seen["people"]), personOf(model.RoleDriver), "a driver puts no code on the robot")
	yes := func(owner, ends string) string {
		return fmt.Sprintf(`{"letIn":true,"code":%q,"wants":["robot"],"owner":%q,"ends":%q,"ownerName":"x","limited":false}`,
			waiting["code"], owner, ends)
	}
	programmer := personOf(model.RoleProgrammer)
	path := all + "/" + key
	// Not as somebody's who may not have it, not without anybody, and by a mentor not for longer than the admin wants.
	for _, body := range []string{
		yes(personOf(model.RoleDriver), "own"), yes("nobody", "own"), yes("", "own"), yes(programmer, "someday"),
		yes(programmer, time.Now().AddDate(0, 0, 30).Format(time.RFC3339)),
	} {
		api.as(model.RoleMentor, "POST", path, one, body, 400)
	}
	answer := api.as(model.RoleMentor, "POST", path, one, yes(programmer, ""), 400)
	assert.Contains(t, answer["error"], "only an admin")
	api.as(model.RoleProgrammer, "POST", path, one, yes(programmer, "own"), 403)

	info := api.web.fieldInfo()
	info.OwnLaptops = model.OwnLaptopsMonth
	require.NoError(t, api.web.arena.Database.UpdateFieldInfo(info))
	answer = api.as(model.RoleMentor, "POST", path, one, yes(strings.ToUpper(programmer), "own"), 200)
	computer := answer["computers"].([]any)[0].(map[string]any)
	assert.Equal(t, programmer, computer["owner"])
	assert.Equal(t, programmer, computer["ownerName"], "the name is Galaxia's, not what the request says")
	until, err := time.Parse(time.RFC3339, computer["until"].(string))
	require.NoError(t, err)
	assert.InDelta(t, 30*24, time.Until(until).Hours(), 25)

	// While the owner may, nothing changes; afterwards it ends, with the warning, which its owner sees too.
	api.web.endOwnComputers(t.Context())
	const ending = "/api/v1/access/ending"
	assert.Empty(t, api.as(model.RoleMentor, "GET", ending, ending, "", 200)["ending"])
	user, err := api.web.arena.Database.GetUserByUsername(programmer)
	require.NoError(t, err)
	user.Withheld = []model.Permission{model.PermRobotCode}
	require.NoError(t, api.web.arena.Database.UpdateUser(user))
	api.web.endOwnComputers(t.Context())
	api.web.endingComputers.forget()
	list := api.as(model.RoleMentor, "GET", ending, ending, "", 200)["ending"].([]any)
	require.Len(t, list, 1)
	assert.Equal(t, true, list[0].(map[string]any)["mayExtend"])
	assert.Empty(t, api.as(model.RoleDriver, "GET", ending, ending, "", 200)["ending"], "it is not theirs")
	entries, err := api.web.arena.Database.GetAuditEntries(0, 5)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprint(entries), "'s own, and loses the robot at")

	const extend = "/api/v1/computers/{key}/extend"
	api.as(model.RoleProgrammer, "POST", path+"/extend", extend, `{"hours":1}`, 403)
	answer = api.as(model.RoleMentor, "POST", path+"/extend", extend, `{"hours":1}`, 200)
	assert.Nil(t, answer["computers"].([]any)[0].(map[string]any)["ending"])
	assert.Empty(t, api.as(model.RoleMentor, "GET", ending, ending, "", 200)["ending"], "the field app is asked anew")
}

// A driver station has no end from an admin, and that must not become a way round the time an admin chose.
func TestAnOwnDriverStationKeepsToTheAdminsTime(t *testing.T) {
	web := setupTestWeb(t)
	addTestUsers(t, web, false)
	for _, role := range []model.Role{model.RoleMentor, model.RoleAdmin} {
		for _, setting := range []model.OwnLaptops{model.OwnLaptopsAsk, model.OwnLaptopsMonth, model.OwnLaptopsAlways} {
			info := web.fieldInfo()
			info.OwnLaptops = setting
			require.NoError(t, web.arena.Database.UpdateFieldInfo(info))
			answer := fieldctl.ComputerAnswer{LetIn: true, Owner: personOf(model.RoleProgrammer), Ends: ownLaptop,
				Wants: []string{fieldctl.WantsRobot, fieldctl.WantsFieldMode}}
			who := &identity{Role: role, Permissions: role.Info().Permissions}
			require.NoError(t, web.settleAnswer(who, &answer, time.Now()))
			assert.Equal(t, setting == model.OwnLaptopsAlways, answer.Ends == "", setting)
			assert.Equal(t, answer.Ends != "", answer.Limited, "the field app gives a station no end unless it is limited")
		}
	}
	answer := fieldctl.ComputerAnswer{LetIn: true, Wants: []string{fieldctl.WantsRobot}}
	mentor := &identity{Role: model.RoleMentor, Permissions: model.RoleMentor.Info().Permissions}
	assert.ErrorContains(t, web.settleAnswer(mentor, &answer, time.Now()), "only an admin", "also with an older field app")
}

func TestTheOwnerSeesTheirLaptopEnd(t *testing.T) {
	api := newPeopleApi(t)
	controller := serveTestFieldApp(t)
	controller.Profile.RobotRadio.TeamNumber = 5987
	key, _ := computerAsks(t, controller, "Dana's laptop")
	waiting := api.as(model.RoleAdmin, "GET", "/api/v1/computers", "/api/v1/computers", "", 200)["waiting"].([]any)[0]
	api.as(model.RoleAdmin, "POST", "/api/v1/computers/"+key, "/api/v1/computers/{key}", fmt.Sprintf(
		`{"letIn":true,"code":%q,"wants":["robot"],"owner":%q,"ends":%q}`, waiting.(map[string]any)["code"],
		personOf(model.RoleProgrammer), time.Now().Add(10*time.Minute).Format(time.RFC3339)), 200)
	const ending = "/api/v1/access/ending"
	mine := api.as(model.RoleProgrammer, "GET", ending, ending, "", 200)["ending"].([]any)
	require.Len(t, mine, 1)
	assert.Equal(t, true, mine[0].(map[string]any)["mine"])
	assert.Equal(t, false, mine[0].(map[string]any)["mayExtend"])
	assert.NotContains(t, api.web.request("GET", ending, "", nil).Body.String(), "laptop", "whoever watches without an account")
	fieldAppUrl = "http://127.0.0.1:1"
	api.web.endingComputers.forget()
	assert.Empty(t, api.as(model.RoleProgrammer, "GET", ending, ending, "", 200)["ending"])
}

func TestAnAccountIsWarnedAndExtended(t *testing.T) {
	api := newPeopleApi(t)
	fieldAppUrl = "http://127.0.0.1:1"
	driver, err := api.web.arena.Database.GetUserByUsername(personOf(model.RoleDriver))
	require.NoError(t, err)
	path, described := fmt.Sprintf("/api/v1/accounts/%d/extend", driver.Id), "/api/v1/accounts/{id}/extend"
	api.as(model.RoleAdmin, "POST", path, described, `{"hours":1}`, 400)
	driver.EndsAt = time.Now().Add(10 * time.Minute)
	require.NoError(t, api.web.arena.Database.UpdateUser(driver))
	const ending = "/api/v1/access/ending"
	for role, seen := range map[model.Role]int{model.RoleAdmin: 1, model.RoleDriver: 1, model.RoleMentor: 0} {
		assert.Len(t, api.as(role, "GET", ending, ending, "", 200)["ending"], seen, role)
	}
	api.as(model.RoleDriver, "POST", path, described, `{"hours":1}`, 403)
	api.as(model.RoleAdmin, "POST", path, described, `{"hours":13}`, 400)
	api.as(model.RoleAdmin, "POST", path, described, `{"hours":1}`, 200)
	assert.Empty(t, api.as(model.RoleDriver, "GET", ending, ending, "", 200)["ending"])
	// After its end, the hour starts now.
	driver.EndsAt = time.Now().Add(-time.Hour)
	require.NoError(t, api.web.arena.Database.UpdateUser(driver))
	api.as(model.RoleAdmin, "POST", path, described, `{"hours":1}`, 200)
	driver, err = api.web.arena.Database.GetUserById(driver.Id)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), driver.EndsAt, 10*time.Second)
}

func TestInvitesForAWholeTeam(t *testing.T) {
	api := newPeopleApi(t)
	const path = "/api/v1/invites/team"
	for _, body := range []string{
		`{"role":"programmer","names":[" ",""]}`, `{"role":"admin","names":["Dana"]}`, `{"role":"mentor","names":["Dana"]}`,
		`{"role":"chef","names":["Dana"]}`,
		`{"role":"programmer","names":["Dana","dana "]}`, `{"role":"programmer","names":["Dana"],"hours":999}`,
		fmt.Sprintf(`{"role":"programmer","names":["Dana",%q]}`, strings.Repeat("x", 90)),
		`{"role":"programmer","names":["` + strings.Repeat(`a","`, 60) + `b"]}`,
	} {
		api.as(model.RoleAdmin, "POST", path, path, body, 400)
	}
	open, err := api.web.arena.Database.GetOpenInvites()
	require.NoError(t, err)
	assert.Empty(t, open, "all or none")
	api.as(model.RoleMentor, "POST", path, path, `{"role":"programmer","names":["Dana"]}`, 403)
	invites := api.as(model.RoleAdmin, "POST", path, path, `{"role":"programmer","names":["Dana"," Tal ",""]}`, 201)["invites"].([]any)
	require.Len(t, invites, 2)
	code := invites[1].(map[string]any)["code"].(string)
	assert.Contains(t, invites[1].(map[string]any)["link"], "code="+code)
	invite, err := api.web.arena.Database.GetInviteByCode(code)
	require.NoError(t, err)
	assert.Equal(t, "Tal", invite.Name)
	assert.Equal(t, 1, invite.MaxUses)

	// The page answers with the sheet.
	admin := map[string]string{"Authorization": "Bearer " + api.tokens[model.RoleAdmin],
		"Content-Type": "application/x-www-form-urlencoded"}
	recorder := api.web.request("POST", "/setup/invites/team", "role=driver&hours=24&ends=&names=Noa%3Cb%3E%0D%0AGil", admin)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	assert.Equal(t, 2, strings.Count(recorder.Body.String(), `data-link="galaxia://join?`))
	assert.Contains(t, recorder.Body.String(), "Noa&lt;b&gt;")
	recorder = api.web.request("POST", "/setup/invites/team", "role=driver&names=", admin)
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "at least one name")
}

func TestAMentorSeesOnlyTheComputersOfThePage(t *testing.T) {
	api := newPeopleApi(t)
	for role, status := range map[model.Role]int{model.RoleMentor: 200, model.RoleAdmin: 200, model.RoleProgrammer: 403} {
		recorder := api.web.request("GET", "/setup/access", "", bearer(api.web.appLogin(t, personOf(role), "password-of-person")))
		assert.Equal(t, status, recorder.Code, role)
		if status == 200 {
			assert.Equal(t, role == model.RoleAdmin, strings.Contains(recorder.Body.String(), `id="people"`), role)
		}
	}
}
