// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for managing awards.

package web

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/tournament"
	"net/http"
	"strconv"
	"strings"
)

// Shows the awards configuration page.
func (web *Web) awardsGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	template, err := web.parseFiles("templates/setup_awards.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	awards, err := web.arena.Database.GetAllAwards()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	teams, err := web.arena.Database.GetAllTeams()
	if err != nil {
		handleWebErr(w, err)
		return
	}

	// Append a blank award to the end that can be used to add a new one.
	awards = append(awards, model.Award{})

	data := struct {
		*model.EventSettings
		Awards []model.Award
		Teams  []model.Team
	}{web.arena.EventSettings, awards, teams}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

// Saves the new or modified awards to the database.
func (web *Web) awardsPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}

	awardId, _ := strconv.Atoi(r.PostFormValue("id"))
	if r.PostFormValue("action") == "delete" {
		if err := tournament.DeleteAward(web.arena.Database, awardId); err != nil {
			handleWebErr(w, err)
			return
		}
	} else {
		teamId, _ := strconv.Atoi(r.PostFormValue("teamId"))
		var tbaTypeEnum *int
		if _, hasTbaTypeEnum := r.PostForm["tbaTypeEnum"]; hasTbaTypeEnum {
			if tbaTypeEnumStr := strings.TrimSpace(r.PostFormValue("tbaTypeEnum")); tbaTypeEnumStr != "" {
				parsed, err := strconv.Atoi(tbaTypeEnumStr)
				if err != nil {
					handleWebErr(w, badRequest(fmt.Errorf("the TBA award type must be a number; %q is not one",
						tbaTypeEnumStr)))
					return
				}
				tbaTypeEnum = &parsed
			}
		} else if awardId > 0 {
			existingAward, err := web.arena.Database.GetAwardById(awardId)
			if err != nil {
				handleWebErr(w, err)
				return
			}
			if existingAward != nil {
				tbaTypeEnum = existingAward.TbaTypeEnum
			}
		}
		award := model.Award{
			Id:          awardId,
			Type:        model.JudgedAward,
			AwardName:   r.PostFormValue("awardName"),
			TeamId:      teamId,
			PersonName:  r.PostFormValue("personName"),
			TbaTypeEnum: tbaTypeEnum,
		}
		if err := tournament.CreateOrUpdateAward(web.arena.Database, &award, true); err != nil {
			if errors.Is(err, tournament.ErrInvalidAward) {
				err = badRequest(err)
			}
			handleWebErr(w, err)
			return
		}
	}

	http.Redirect(w, r, "/setup/awards", 303)
}
