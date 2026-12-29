package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// firstTryField is a field app that says what a test gives it.
type firstTryField struct {
	state     fieldctl.FieldState
	computers fieldctl.RobotComputers
}

func (app *firstTryField) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/state":
		writeJson(w, http.StatusOK, app.state)
	case "/api/robot-computers":
		writeJson(w, http.StatusOK, app.computers)
	default:
		http.NotFound(w, r)
	}
}

func setupFirstTry(t *testing.T) (*Web, *firstTryField) {
	web := setupTestWeb(t)
	app := &firstTryField{state: fieldctl.FieldState{
		Mode: "normal", Modes: []fieldctl.ModeView{{Id: "normal", Title: "Normal mode"}, {Id: "fms", Title: "FMS mode"}},
	}}
	server := httptest.NewServer(app)
	previous := fieldAppUrl
	fieldAppUrl = server.URL
	t.Cleanup(func() {
		fieldAppUrl = previous
		server.Close()
	})
	return web, app
}

func (web *Web) firstTryAnswered(t *testing.T, body map[string]any) map[string]firstTryStepState {
	t.Helper()
	code, _ := web.postJson(t, "/first-try/answer", body, nil)
	require.Equal(t, 200, code)
	return web.firstTrySteps(t)
}

func (web *Web) firstTrySteps(t *testing.T) map[string]firstTryStepState {
	t.Helper()
	web.firstTryLooks.last = firstTryLook{} // Asks the field app anew.
	recorder := web.getHttpResponse("/first-try/state")
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	var state firstTryState
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &state))
	steps := map[string]firstTryStepState{}
	for _, step := range state.Steps {
		steps[step.Id] = step
	}
	return steps
}

// The steps' file is written by hand, by several people.
func TestFirstTryStepsFile(t *testing.T) {
	parts, err := allFirstTryParts()
	require.Nil(t, err)
	web := setupTestWeb(t)
	web.newHandler()
	var before []string
	for _, part := range parts {
		for _, step := range part.Steps {
			assert.NotContains(t, before, step.Id)
			assert.NotEmpty(t, step.Title, step.Id)
			assert.NotZero(t, step.Minutes, step.Id)
			assert.NotEmpty(t, step.Place(), step.Id)
			assert.Contains(t, firstTryRobots, step.Robot, step.Id)
			assert.NotEmpty(t, step.Do, step.Id)
			assert.NotEmpty(t, step.See, step.Id)
			assert.NotEmpty(t, step.IfNot, step.Id)
			for _, id := range step.After {
				assert.Contains(t, before, id, "%s comes after a step that is not before it", step.Id)
			}
			if step.Fact != "" {
				assert.Contains(t, firstTryFacts, step.Fact, step.Id)
			}
			if step.Page != "" {
				assert.True(t, strings.HasPrefix(step.Page, "GET /"), step.Id)
			}
			if step.Open != "" && (step.Page == "" || slices.Contains(web.pages, step.Page)) {
				assert.Contains(t, web.pages, "GET "+strings.SplitN(step.Open, "#", 2)[0], step.Id)
			}
			before = append(before, step.Id)
		}
	}
}

// No step turns a robot's wheels before the space bar was seen to stop them, and none drives on the floor in FMS mode
// before its stops were.
func TestFirstTryStopsComeFirst(t *testing.T) {
	parts, err := allFirstTryParts()
	require.Nil(t, err)
	after := map[string][]string{}
	var all func(id string) []string
	all = func(id string) []string {
		found := slices.Clone(after[id])
		for _, before := range after[id] {
			found = append(found, all(before)...)
		}
		return found
	}
	for _, part := range parts {
		for _, step := range part.Steps {
			after[step.Id] = step.After
			if step.Robot == robotFloor {
				for _, stop := range []string{"space-bar", "stop-abort", "stop-app", "stop-cable"} {
					assert.Contains(t, all(step.Id), stop, step.Id)
				}
			}
			// In a match with FMS the Driver Station ignores its space bar and Enter, so no step there may count on them.
			if part.Id == "fms" {
				for _, text := range slices.Concat(step.Do, step.IfNot) {
					assert.NotContains(t, text, "**space bar**", step.Id)
				}
			}
			// The Robot page is read with a robot that stays disabled.
			if step.Robot == robotBlocks && step.Id != "space-bar" && step.Id != "robot-page" {
				assert.Contains(t, all(step.Id), "space-bar", step.Id)
			}
		}
	}
}

func TestFirstTryAnswers(t *testing.T) {
	web, _ := setupFirstTry(t)
	for path, words := range map[string]string{
		"/first-try": "First evening on the real field", "/first-try/print": "<table>", "/first-try/print?full": "<article>",
	} {
		recorder := web.getHttpResponse(path)
		require.Equal(t, 200, recorder.Code)
		assert.Contains(t, recorder.Body.String(), words)
		assert.NotContains(t, recorder.Body.String(), "**")
		assert.NotContains(t, recorder.Body.String(), "<no value>")
	}
	assert.NotContains(t, web.getHttpResponse("/first-try/print").Body.String(), "<article>")
	assert.Contains(t, web.firstTrySteps(t)["update-ds"].First, "Update the field computer")
	_, err := os.Stat(web.firstTryPath())
	assert.True(t, os.IsNotExist(err), "looking keeps nothing")

	steps := web.firstTryAnswered(t, map[string]any{"step": "update-field", "answer": "worked"})
	assert.Equal(t, "worked", steps["update-field"].Answer)
	assert.NotNil(t, steps["update-field"].At)
	assert.Empty(t, steps["update-ds"].First)
	steps = web.firstTryAnswered(t, map[string]any{"step": "update-field", "note": " <b>took long</b>\n"})
	assert.Equal(t, "worked", steps["update-field"].Answer)
	assert.Equal(t, "<b>took long</b>", steps["update-field"].Note)
	steps = web.firstTryAnswered(t, map[string]any{"step": "update-field", "answer": ""})
	assert.Equal(t, "", steps["update-field"].Answer)

	for _, body := range []map[string]any{
		{"step": "nothing", "answer": "worked"}, {"step": "ports", "answer": "maybe"},
		{"step": "ports", "note": strings.Repeat("x", firstTryNoteLength+1)},
	} {
		code, _ := web.postJson(t, "/first-try/answer", body, nil)
		assert.Equal(t, 400, code, body)
	}

	// Starting over keeps the old answers in a file of their own.
	code, _ := web.postJson(t, "/first-try/again", map[string]any{}, nil)
	assert.Equal(t, 200, code)
	assert.Empty(t, web.firstTrySteps(t)["update-field"].Note)
	old, err := filepath.Glob(strings.TrimSuffix(web.firstTryPath(), ".json") + "-until-*.json")
	require.Nil(t, err)
	assert.Len(t, old, 1)
}

func TestFirstTryFailedStop(t *testing.T) {
	web, _ := setupFirstTry(t)
	steps := web.firstTryAnswered(t, map[string]any{"step": "space-bar", "answer": "failed"})
	assert.Empty(t, steps["space-bar"].Stop, "it can be tried again")
	assert.Contains(t, steps["recording"].Stop, "did not work")
	assert.Contains(t, steps["robot-page"].Stop, "Switch the robot off", "every step with a robot that is on")
	assert.Empty(t, steps["phone"].Stop, "a step without the robot goes on")

	// Neither skipping it nor taking the answer back makes it safe.
	for _, answer := range []string{"skipped", ""} {
		steps = web.firstTryAnswered(t, map[string]any{"step": "space-bar", "answer": answer})
		assert.Contains(t, steps["recording"].Stop, "did not work", answer)
		assert.Contains(t, steps["robot-page"].Stop, "Switch the robot off", answer)
	}
	assert.Contains(t, web.getHttpResponse("/first-try/report").Body.String(), "not seen to work since")
	steps = web.firstTryAnswered(t, map[string]any{"step": "space-bar", "answer": "worked"})
	assert.Empty(t, steps["recording"].Stop)
	assert.Empty(t, steps["robot-page"].Stop)

	// Another step holds what needs it when it is skipped after it failed, and a wrong press can be taken back.
	web.firstTryAnswered(t, map[string]any{"step": "robot-page", "answer": "failed"})
	steps = web.firstTryAnswered(t, map[string]any{"step": "robot-page", "answer": "skipped"})
	assert.Contains(t, steps["recording"].Stop, "did not work")
	steps = web.firstTryAnswered(t, map[string]any{"step": "robot-page", "answer": ""})
	assert.Empty(t, steps["recording"].Stop)

	// A stop that was never tried is no stop either.
	steps = web.firstTryAnswered(t, map[string]any{"step": "stop-abort", "answer": "skipped"})
	assert.Contains(t, steps["match"].Stop, "was skipped")
}

func TestFirstTryFacts(t *testing.T) {
	web, app := setupFirstTry(t)
	fact := func(step string) firstTryFact {
		t.Helper()
		found := web.firstTrySteps(t)[step].Fact
		require.NotNil(t, found, step)
		return *found
	}
	assert.Equal(t, firstTryFact{firstTryOk, "The field is in Normal mode."}, fact("mode-normal"))
	assert.Equal(t, firstTryFact{firstTryWait, "The field is in Normal mode."}, fact("mode-fms"))
	app.state.Problems = []fieldctl.Problem{
		{Level: fieldctl.ProblemWait, Title: "The robot is off"}, {Level: fieldctl.ProblemWarn, Title: "The switch is behind"},
	}
	assert.Equal(t, firstTryFact{firstTryWait, "The field is in Normal mode. But Galaxia Field says: The switch is behind."},
		fact("mode-normal"))
	app.state.Change = &fieldctl.Change{Target: "fms", State: "running"}
	assert.Contains(t, fact("mode-fms").Words, "Do not unplug anything")

	assert.Equal(t, firstTryWait, fact("join").State)
	app.computers.Computers = []fieldctl.ComputerAtRobot{{Name: "Laptop", Here: true}}
	assert.Equal(t, firstTryWait, fact("join").State)
	app.computers.Computers[0].Robot = true
	assert.Equal(t, firstTryFact{firstTryOk, "Laptop reaches the robot."}, fact("join"))

	assert.Equal(t, firstTryWait, fact("practice").State)
	run := model.PracticeRun{StartedAt: time.Now().Add(-24 * time.Hour), Seconds: 20}
	require.Nil(t, web.arena.Database.CreatePracticeRun(&run))
	assert.Equal(t, firstTryWait, fact("practice").State, "yesterday's run")
	run = model.PracticeRun{StartedAt: time.Now(), Seconds: 20, Marks: []float64{3}}
	require.Nil(t, web.arena.Database.CreatePracticeRun(&run))
	assert.Contains(t, fact("practice").Words, "20 seconds, with 1 mark. It was only a clock.")
	assert.Equal(t, firstTryWait, fact("station").State)
	assert.Equal(t, firstTryWait, fact("robot-page").State)

	fieldAppUrl = "http://127.0.0.1:1"
	assert.Equal(t, firstTryOff, fact("mode-normal").State)
	assert.Equal(t, firstTryOff, fact("join").State)
	assert.Equal(t, 200, web.getHttpResponse("/first-try/report").Code)
}

func TestFirstTryReport(t *testing.T) {
	web, app := setupFirstTry(t)
	app.state.Problems = []fieldctl.Problem{{Level: fieldctl.ProblemBad, Title: "No radio", Detail: "Plug it in."}}
	web.firstTryAnswered(t, map[string]any{"step": "mode-normal", "answer": "failed", "note": "first line\nsecond line"})
	recorder := web.request("POST", "/login", "username=hunter2&password=x",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	assert.NotEqual(t, 500, recorder.Code)
	recorder = web.getHttpResponse("/first-try/report")
	report := recorder.Body.String()
	assert.Contains(t, recorder.Header().Get("Content-Disposition"), `filename="galaxia-first-evening-`)
	assert.Contains(t, report, "0 worked, 1 did not")
	assert.Contains(t, report, "[mode-normal]: DID NOT WORK")
	assert.Contains(t, report, "Note: first line\r\n      second line")
	assert.Contains(t, report, "Problem (bad): No radio Plug it in.")
	assert.Contains(t, report, "The field saw then: The field is in Normal mode.")
	assert.NotContains(t, report, "hunter2")
}

// The report says that it has no passwords and no keys. Here every one of them is a word to look for.
func TestFirstTryReportHasNoSecrets(t *testing.T) {
	web, app := setupFirstTry(t)
	previous := secrets.Base
	secrets.Base = t.TempDir()
	t.Cleanup(func() { secrets.Base = previous })

	require.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 5987, WpaKey: "S3cretTeam"}))
	settings, err := web.arena.Database.GetEventSettings()
	require.Nil(t, err)
	assert.GreaterOrEqual(t, fillSecrets(reflect.ValueOf(settings).Elem()), 7)
	settings.AdminPassword = "" // It is no login here, so that the report can be read.
	require.Nil(t, web.arena.Database.UpdateEventSettings(settings))
	web.arena.EventSettings = settings

	for _, fault := range append([]string{""}, fieldctl.SimulatedFaults...) {
		profile := fieldctl.DefaultProfile()
		profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
		profile.Key, profile.Fms.Token, profile.Radio.Password = "S3cretField", "S3cretToken", "S3cretRadio"
		profile.RobotRadio = fieldctl.RobotRadioSettings{TeamNumber: 5987, WpaKey6: "S3cretSix", WpaKey24: "S3cretTwo"}
		profile.Switch.Password, profile.Switch.Enable = "S3cretSwitch", "S3cretEnable"
		profile.Switch.Community = "S3cretRead"
		profile.RobotLogin = fieldctl.RobotLogin{Password: "S3cretLogin", HostKey: "S3cretHost"}
		profile.Share.ReadPassword, profile.Share.WritePassword = "S3cretShare", "S3cretWrite"
		for id, mode := range profile.Modes {
			mode.Radio.Firmware = "firmware/" + id + ".bin"
			if mode.Radio.TeamAccessPoint != nil {
				mode.Radio.TeamAccessPoint.WpaKey6 = "S3cretPoint"
			}
		}
		hardware := fieldctl.NewSimulatedHardware(profile, "normal")
		hardware.Speed = 200
		require.Nil(t, hardware.SetFault(fault))
		controller := fieldctl.NewController(profile, hardware, true)
		controller.Refresh(t.Context())
		if controller.Start("fms") == nil {
			if fault != "" {
				controller.Cancel() // What a change that was cut short says is in the report too.
			}
			require.Eventually(t, func() bool {
				change := controller.State().Change
				return change != nil && change.State != "running"
			}, 30*time.Second, 20*time.Millisecond, fault)
		}
		app.state = controller.State()
		web.firstTryLooks.last = firstTryLook{}
		report := web.getHttpResponse("/first-try/report")
		require.Equal(t, 200, report.Code)
		assert.Contains(t, report.Body.String(), "THIS IS A SIMULATED FIELD")
		assert.NotContains(t, strings.ToLower(report.Body.String()), "s3cret", fault)
		if fault == "" {
			assert.Contains(t, report.Body.String(), "Last change of the mode: to fms, done")
		}
	}
}

// fillSecrets gives each text field of a record that is named after a secret a word to look for, and counts them.
func fillSecrets(record reflect.Value) int {
	filled := 0
	for i := range record.NumField() {
		name := record.Type().Field(i).Name
		if record.Field(i).Kind() != reflect.String {
			continue
		}
		for _, word := range []string{"Password", "Secret", "Key", "Token"} {
			if strings.Contains(name, word) {
				record.Field(i).SetString("S3cret" + name)
				filled++
				break
			}
		}
	}
	return filled
}

func TestFirstTryNeedsAnAccount(t *testing.T) {
	web, _ := setupFirstTry(t)
	accounts := map[model.Role]string{model.RoleTechnician: "tech", model.RoleScorer: "scorer", model.RoleAdmin: "owner"}
	for role, name := range accounts {
		_, err := web.arena.Database.CreateUser(name, name+"-password", role)
		require.Nil(t, err)
	}
	assert.NotEqual(t, 200, web.getHttpResponse("/first-try").Code)
	assert.NotEqual(t, 200, web.getHttpResponse("/first-try/state").Code)
	assert.NotEqual(t, 200, web.getHttpResponse("/first-try/report").Code)
	scorer := loginAs(t, web, "scorer", "scorer-password")
	assert.Equal(t, 403, web.request("GET", "/first-try/report", "", scorer).Code)
	scorer["Content-Type"] = "application/json"
	assert.Equal(t, 403, web.request("POST", "/first-try/answer", `{"step":"ports","answer":"worked"}`, scorer).Code)

	technician := loginAs(t, web, "tech", "tech-password")
	code, _ := web.postJson(t, "/first-try/answer", map[string]any{"step": "ports", "answer": "worked"}, technician)
	assert.Equal(t, 200, code)
	report := web.request("GET", "/first-try/report", "", technician).Body.String()
	assert.Contains(t, report, "Left out: the account")
	owner := loginAs(t, web, "owner", "owner-password")
	report = web.request("GET", "/first-try/report", "", owner).Body.String()
	assert.NotContains(t, report, "Left out: the account")
	assert.Contains(t, report, "tech")
}
