// Driver practice over the API and its page: what is practised, starting and stopping a run, and the runs there have
// been (see field/practice.go), and what the field is used for, which decides what is shown first.

package web

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"maps"
	"net/http"
	"slices"
	"strconv"
)

// How many runs are answered when the request does not say, and at most.
const (
	defaultPracticeRuns = 100
	mostPracticeRuns    = 1000
)

var practiceApiRoutes = []appApiRoute{
	{
		apiRoute{"GET", "/api/v1/practice", func(web *Web) http.HandlerFunc { return web.practiceHandler }},
		[]model.Permission{model.PermView},
	},
	{
		apiRoute{"POST", "/api/v1/practice/setup", func(web *Web) http.HandlerFunc { return web.practiceSetupHandler }},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"POST", "/api/v1/practice/start", func(web *Web) http.HandlerFunc {
			return web.practiceCommand("start", web.arena.StartPractice)
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		// Whoever may stop any robot may end a run too: ending it stops them all.
		apiRoute{"POST", "/api/v1/practice/stop", func(web *Web) http.HandlerFunc {
			return web.practiceCommand("stop", web.arena.StopPractice)
		}},
		[]model.Permission{model.PermRunMatches, model.PermStop},
	},
	{
		apiRoute{"POST", "/api/v1/practice/next", func(web *Web) http.HandlerFunc {
			return web.practiceCommand("next", web.arena.NextPractice)
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"POST", "/api/v1/practice/mark", func(web *Web) http.HandlerFunc {
			return web.practiceCommand("mark", web.arena.MarkPractice)
		}},
		[]model.Permission{model.PermRunMatches, model.PermScore},
	},
	{
		apiRoute{"DELETE", "/api/v1/practice/mark", func(web *Web) http.HandlerFunc {
			return web.practiceCommand("unmark", web.arena.UnmarkPractice)
		}},
		[]model.Permission{model.PermRunMatches, model.PermScore},
	},
	{
		apiRoute{"GET", "/api/v1/practice/runs", func(web *Web) http.HandlerFunc { return web.practiceRunsHandler }},
		[]model.Permission{model.PermView},
	},
	{
		apiRoute{"PATCH", "/api/v1/practice/runs/{id}", func(web *Web) http.HandlerFunc {
			return web.practiceRunChangeHandler
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"DELETE", "/api/v1/practice/runs/{id}", func(web *Web) http.HandlerFunc {
			return web.practiceRunDeleteHandler
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"GET", "/api/v1/field-use", func(web *Web) http.HandlerFunc { return web.fieldUseHandler }},
		[]model.Permission{model.PermView},
	},
	{
		apiRoute{"PUT", "/api/v1/field-use", func(web *Web) http.HandlerFunc { return web.fieldUseChangeHandler }},
		[]model.Permission{model.PermSettings},
	},
}

func (web *Web) addPracticeRoutes(mux *routeMux) {
	web.addPermittedRoutes(mux, practiceApiRoutes)
	mux.HandleFunc("GET /practice", web.practicePageHandler)
	web.addDrillRoutes(mux)
	mux.HandleFunc("GET /practice/websocket", web.practiceWebsocketHandler)
}

// practicePageHandler shows driver practice, to anybody who may watch; its buttons go by what the person may do.
func (web *Web) practicePageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermView) {
		return
	}
	web.renderPage(w, "templates/practice.html", web.practicePageData(r), "templates/practice_panel.html")
}

// practicePage is what the practice panel needs to be drawn, on its own page and on the home page.
type practicePage struct {
	*model.EventSettings
	MayRun, MayMark, MayStop bool
	Far                      bool // Drawn large, for a screen that the driver sees from the field.
}

func (web *Web) practicePageData(r *http.Request) practicePage {
	return practicePage{
		web.arena.EventSettings, web.requestMay(r, model.PermRunMatches),
		web.requestMay(r, model.PermRunMatches, model.PermScore), web.requestMay(r, model.PermRunMatches, model.PermStop),
		r.URL.Path == "/practice/clock",
	}
}

func (web *Web) renderPage(w http.ResponseWriter, page string, data any, more ...string) {
	template, err := web.parseFiles(append([]string{page, "templates/base.html"}, more...)...)
	if err == nil {
		err = template.ExecuteTemplate(w, "base", data)
	}
	if err != nil {
		handleWebErr(w, err)
	}
}

// practiceWebsocketHandler keeps the practice page up to date. It takes no commands.
func (web *Web) practiceWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermView) {
		return
	}
	practice := web.practiceNotifier(r)
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	ws.HandleNotifiers(
		web.arena.GameNotifier, web.arena.MatchTimeNotifier, web.arena.PlaySoundNotifier, practice,
	)
}

// seesDrivers reports whether the request may be told who drives and how well. Where people sign in, that takes a sign-in:
// open reading lets everybody on the field's network watch, and drivers' names are not for everybody.
func (web *Web) seesDrivers(r *http.Request) bool {
	return !web.authEnabled() || web.requestIdentity(r) != nil
}

func (web *Web) practiceNotifier(r *http.Request) *websocket.Notifier {
	if web.seesDrivers(r) {
		return web.arena.PracticeNotifier
	}
	return web.arena.PracticeNamelessNotifier
}

func (web *Web) practiceHandler(w http.ResponseWriter, r *http.Request) {
	practice := web.arena.Practice()
	if !web.seesDrivers(r) {
		practice = practice.Nameless()
	}
	writeJson(w, http.StatusOK, practice)
}

// practiceCommand carries out what takes no more than a press, and answers with how practice stands then.
func (web *Web) practiceCommand(name string, command func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := command()
		web.audit(r, "practice."+name, "", err)
		web.answerPractice(w, err)
	}
}

func (web *Web) answerPractice(w http.ResponseWriter, err error) {
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.arena.Practice())
}

// practiceSetupHandler sets what is practised, and by whom. A team that is not on the team list yet is added to it.
func (web *Web) practiceSetupHandler(w http.ResponseWriter, r *http.Request) {
	var setup field.PracticeSetup
	if !readAppRequest(w, r, &setup) {
		return
	}
	err := web.arena.PracticeMayLoad()
	if err == nil {
		err = web.arena.CheckPracticeSetup(setup)
	}
	if err == nil && setup.Teams != nil {
		err = web.addMissingTeams(slices.Sorted(maps.Values(setup.Teams))...)
	}
	if err == nil {
		err = web.arena.SetUpPractice(setup)
	}
	web.audit(r, "practice.setup", describePracticeSetup(setup), err)
	web.answerPractice(w, err)
}

func describePracticeSetup(setup field.PracticeSetup) string {
	text := ""
	for _, station := range slices.Sorted(maps.Keys(setup.Teams)) {
		text += fmt.Sprintf("%s: %d ", station, setup.Teams[station])
	}
	if setup.Part != nil {
		text += *setup.Part
	}
	return text
}

func (web *Web) practiceRunsHandler(w http.ResponseWriter, r *http.Request) {
	numbers := map[string]int{"team": 0, "limit": defaultPracticeRuns}
	for name := range numbers {
		if text := r.URL.Query().Get(name); text != "" {
			number, err := strconv.Atoi(text)
			if err != nil || number < 0 {
				writeJsonError(w, http.StatusBadRequest, name+" is a number")
				return
			}
			numbers[name] = number
		}
	}
	if numbers["limit"] == 0 || numbers["limit"] > mostPracticeRuns {
		numbers["limit"] = mostPracticeRuns
	}
	runs, err := web.arena.PracticeRuns(numbers["team"], numbers["limit"])
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !web.seesDrivers(r) {
		for i := range runs {
			runs[i] = runs[i].Nameless()
		}
	}
	writeJson(w, http.StatusOK, map[string]any{"runs": runs})
}

// practiceRunId reads the run that the address names, or answers the request itself.
func practiceRunId(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "a run is named by its number")
	}
	return id, err == nil
}

func (web *Web) practiceRunChangeHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := practiceRunId(w, r)
	var change struct {
		Driver *string `json:"driver"`
		Note   *string `json:"note"`
	}
	if !ok || !readAppRequest(w, r, &change) {
		return
	}
	run, err := web.arena.ChangePracticeRun(id, change.Driver, change.Note)
	web.audit(r, "practice.change_run", strconv.Itoa(id), err)
	switch {
	case err != nil:
		writeJsonError(w, http.StatusInternalServerError, err.Error())
	case run == nil:
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no run %d", id))
	default:
		writeJson(w, http.StatusOK, run)
	}
}

func (web *Web) practiceRunDeleteHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := practiceRunId(w, r)
	if !ok {
		return
	}
	run, err := web.arena.Database.GetPracticeRunById(id)
	if err == nil && run == nil {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no run %d", id))
		return
	}
	if err == nil {
		err = web.arena.DeletePracticeRun(id)
	}
	web.audit(r, "practice.delete_run", strconv.Itoa(id), err)
	switch {
	case errors.Is(err, field.ErrPracticeRunning):
		writeJsonError(w, http.StatusConflict, err.Error())
	case err != nil:
		writeJsonError(w, http.StatusInternalServerError, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// fieldUse returns what the field is used for. A field on which nobody chose is an event once it has a qualification
// schedule, and otherwise belongs to the people who program the robot.
func (web *Web) fieldUse() string {
	if use := web.arena.EventSettings.FieldUse; use != "" {
		return use
	}
	if web.canModifyTeamList() {
		return model.UseProgramming
	}
	return model.UseEvent
}

func (web *Web) fieldUseAnswer() map[string]any {
	return map[string]any{"use": web.fieldUse(), "chosen": web.arena.EventSettings.FieldUse != ""}
}

func (web *Web) fieldUseHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, web.fieldUseAnswer())
}

func (web *Web) fieldUseChangeHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Use string `json:"use"`
	}
	if !readAppRequest(w, r, &request) {
		return
	}
	if !slices.Contains([]string{model.UseProgramming, model.UsePractice, model.UseEvent}, request.Use) {
		writeJsonError(w, http.StatusBadRequest, "the use is programming, practice or event")
		return
	}
	previous := web.arena.EventSettings.FieldUse
	web.arena.EventSettings.FieldUse = request.Use
	err := web.arena.Database.UpdateEventSettings(web.arena.EventSettings)
	web.audit(r, "field.use", request.Use, err)
	if err != nil {
		web.arena.EventSettings.FieldUse = previous
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.fieldUseAnswer())
}
