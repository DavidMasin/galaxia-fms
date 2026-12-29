// Driver practice on the Field tab: how it stands in Galaxia, for whoever sees this page, and its start and stop for
// the field computer. Other computers open Galaxia's own practice page, which asks who may run matches: changing the
// field's mode, which this app lets some of them do, is not that.

package main

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"net/http"
	"slices"
)

type practiceView struct {
	*fieldctl.Practice
	Url  string `json:"url"`  // Galaxia's practice page.
	Here bool   `json:"here"` // This is the field computer, where the run can be started.
}

func (s *server) practiceHandler(w http.ResponseWriter, r *http.Request) {
	practice, err := s.fms().Practice(r.Context())
	if errors.Is(err, fieldctl.ErrNotInThisGalaxia) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	here := isLocal(r)
	if !here {
		// Whoever opens this page need not have an account in Galaxia, which would show the name.
		practice.Driver = ""
	}
	writeJson(w, http.StatusOK, practiceView{practice, s.practiceUrl(here), here})
}

func (s *server) practiceUrl(here bool) string {
	if here || s.profile.Fms.DriverStationUrl == "" {
		return s.profile.Fms.Url + "/practice"
	}
	return s.profile.Fms.DriverStationUrl + "/practice"
}

func (s *server) practicePressHandler(w http.ResponseWriter, r *http.Request) {
	command := r.PathValue("command")
	if !slices.Contains([]string{"start", "stop", "next"}, command) {
		http.NotFound(w, r)
		return
	}
	practice, err := s.fms().PracticePress(r.Context(), command)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, practiceView{practice, s.practiceUrl(true), true})
}
