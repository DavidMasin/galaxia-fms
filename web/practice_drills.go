// The drills of driver practice and how each driver does over time: the pages and their API (field/practice_drill.go,
// package drills).

package web

import (
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/drills"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

var drillApiRoutes = []appApiRoute{
	{
		apiRoute{"GET", "/api/v1/practice/drills", func(web *Web) http.HandlerFunc { return web.drillsHandler }},
		[]model.Permission{model.PermView},
	},
	{
		apiRoute{"POST", "/api/v1/practice/drills", func(web *Web) http.HandlerFunc { return web.drillSaveHandler }},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"DELETE", "/api/v1/practice/drills/{id}", func(web *Web) http.HandlerFunc {
			return web.drillRemoveHandler(true)
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"POST", "/api/v1/practice/drills/{id}/restore", func(web *Web) http.HandlerFunc {
			return web.drillRemoveHandler(false)
		}},
		[]model.Permission{model.PermRunMatches},
	},
	{
		apiRoute{"GET", "/api/v1/practice/progress", func(web *Web) http.HandlerFunc {
			return web.notForNobody(web.practiceProgressHandler)
		}},
		[]model.Permission{model.PermView},
	},
	{
		apiRoute{"GET", "/api/v1/practice/runs.csv", func(web *Web) http.HandlerFunc {
			return web.notForNobody(web.practiceCsvHandler)
		}},
		[]model.Permission{model.PermView},
	},
}

func (web *Web) addDrillRoutes(mux *routeMux) {
	web.addPermittedRoutes(mux, drillApiRoutes)
	mux.HandleFunc("GET /practice/clock", web.practicePageHandler)
	mux.HandleFunc("GET /practice/drills", web.practiceSidePage("templates/practice_drills.html"))
	mux.HandleFunc(
		"GET /practice/progress", web.notForNobody(web.practiceSidePage("templates/practice_progress.html")),
	)
}

// notForNobody turns away who has not signed in, where people do, also when everybody may watch.
func (web *Web) notForNobody(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !web.seesDrivers(r) {
			web.refuse(w, r, nil, model.PermView)
			return
		}
		handler(w, r)
	}
}

func (web *Web) practiceSidePage(template string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if web.userMay(w, r, model.PermView) {
			web.renderPage(w, template, web.practicePageData(r))
		}
	}
}

func (web *Web) drillsHandler(w http.ResponseWriter, r *http.Request) {
	list, removed, err := web.arena.Drills()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type listed struct {
		model.Drill
		Part  string `json:"part"` // What to give /practice/setup.
		Words string `json:"words"`
	}
	answer := []listed{}
	for i := range list {
		answer = append(answer, listed{list[i], drills.PartPrefix + list[i].DrillId, drills.Words(&list[i])})
	}
	type gone struct {
		Id   string `json:"id"`
		Name string `json:"name"`
	}
	removedNames := []gone{}
	for _, drill := range removed {
		removedNames = append(removedNames, gone{drill.DrillId, drill.Name})
	}
	sensors, lamps := web.arena.DrillChannels()
	writeJson(w, http.StatusOK, map[string]any{
		"drills": answer, "removed": removedNames, "sensors": sensors, "lamps": lamps,
	})
}

func (web *Web) drillSaveHandler(w http.ResponseWriter, r *http.Request) {
	var drill model.Drill
	if !readAppRequest(w, r, &drill) {
		return
	}
	saved, err := web.arena.SaveDrill(drill)
	web.audit(r, "practice.drill", drill.Name, err)
	if err != nil {
		writeDrillError(w, err)
		return
	}
	writeJson(w, http.StatusOK, saved)
}

func (web *Web) drillRemoveHandler(removed bool) http.HandlerFunc {
	action := "practice.restore_drill"
	if removed {
		action = "practice.remove_drill"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		err := web.arena.RemoveDrill(r.PathValue("id"), removed)
		web.audit(r, action, r.PathValue("id"), err)
		if err != nil {
			writeDrillError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeDrillError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, field.ErrNoDrill):
		status = http.StatusNotFound
	case errors.Is(err, field.ErrPracticeRunning):
		status = http.StatusConflict
	}
	writeJsonError(w, status, err.Error())
}

func (web *Web) practiceProgressHandler(w http.ResponseWriter, r *http.Request) {
	progress, err := web.arena.PracticeProgress(r.URL.Query().Get("driver"))
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, progress)
}

// practiceCsvHandler gives every run as a table, the newest first, for a spreadsheet.
func (web *Web) practiceCsvHandler(w http.ResponseWriter, r *http.Request) {
	team := 0
	if text := r.URL.Query().Get("team"); text != "" {
		var err error
		if team, err = strconv.Atoi(text); err != nil {
			writeJsonError(w, http.StatusBadRequest, "team is a number")
			return
		}
	}
	runs, err := web.arena.PracticeRuns(team, 0)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	driver := r.URL.Query().Get("driver")
	filename := fmt.Sprintf("practice-%s.csv", time.Now().Format("20060102-1504"))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{
		"run", "started", "driver", "teams", "game", "part", "seconds", "ended_early", "result", "unit", "marks", "targets",
		"score", "lowest_battery", "link_lost_seconds", "note",
	})
	for i := range runs {
		run := &runs[i]
		if run.Running || driver != "" && !drills.SameDriver(run.Driver, driver) {
			continue
		}
		result, unit := "", ""
		if run.Result != nil {
			result, unit = formatExportNumber(run.Result.Value), run.Result.Unit
		}
		var teams, marks, targets, scores []string
		for _, station := range slices.Sorted(maps.Keys(run.Teams)) {
			teams = append(teams, fmt.Sprintf("%s %d", station, run.Teams[station]))
		}
		for _, mark := range run.Marks {
			marks = append(marks, formatExportNumber(mark))
		}
		if run.Drill != nil {
			for _, target := range run.Drill.Targets {
				targets = append(targets, target.Name+" "+formatExportNumber(target.Seconds))
			}
		}
		for _, alliance := range sortedKeys(run.Score) {
			scores = append(scores, alliance+" "+formatExportNumber(run.Score[alliance]))
		}
		battery := ""
		if run.MinBattery > 0 {
			battery = formatExportNumber(run.MinBattery)
		}
		_ = writer.Write([]string{
			strconv.Itoa(run.Id), formatExportTime(run.StartedAt), spreadsheetText(run.Driver), strings.Join(teams, " "),
			run.GameId, spreadsheetText(run.PartName), formatExportNumber(run.Seconds), strconv.FormatBool(run.Stopped),
			result, unit, strings.Join(marks, " "), spreadsheetText(strings.Join(targets, "; ")), strings.Join(scores, " "),
			battery, formatExportNumber(run.LinkLostSec), spreadsheetText(run.Note),
		})
	}
	writer.Flush()
}

// spreadsheetText keeps a spreadsheet from taking what somebody typed for a formula.
func spreadsheetText(text string) string {
	if text != "" && strings.ContainsRune("=+-@", rune(text[0])) {
		return "'" + text
	}
	return text
}
