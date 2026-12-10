// Copyright 2024 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for managing scheduled breaks.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"strconv"
)

// Shows the breaks configuration page.
func (web *Web) breaksGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	template, err := web.parseFiles("templates/setup_breaks.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	breaks, err := web.arena.Database.GetScheduledBreaksByMatchType(model.Playoff)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		ScheduledBreaks []model.ScheduledBreak
	}{web.arena.EventSettings, breaks}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

// Saves the modified breaks to the database.
func (web *Web) breaksPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	scheduledBreakId, _ := strconv.Atoi(r.PostFormValue("id"))
	scheduledBreak, err := web.arena.Database.GetScheduledBreakById(scheduledBreakId)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	if scheduledBreak == nil {
		// The schedule was made again since the page was loaded, say, and the break went with it.
		http.Error(
			w, fmt.Sprintf("There is no scheduled break %d any more; reload the page.", scheduledBreakId),
			http.StatusBadRequest,
		)
		return
	}
	scheduledBreak.Description = r.PostFormValue("description")
	if err = web.arena.Database.UpdateScheduledBreak(scheduledBreak); err != nil {
		handleWebErr(w, err)
		return
	}

	http.Redirect(w, r, "/setup/breaks", 303)
}
