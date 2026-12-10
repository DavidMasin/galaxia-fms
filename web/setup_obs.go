// The OBS page: how the FMS reaches OBS Studio, which scenes it switches to, whether it records each match, the
// stream and recording buttons, and the addresses of the pages to add to OBS as browser sources. The page is drawn
// in the browser from /setup/obs/state.

package web

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/obs"
	"net/http"
	"strings"
	"time"
)

// obsCommandTimeout is how long a button on the OBS page waits for OBS. Connecting can take the dial's five seconds.
const obsCommandTimeout = 8 * time.Second

// obsSettingsView is the OBS part of the event settings as the page edits it. The password is never sent to the
// browser; the page says only whether there is one.
type obsSettingsView struct {
	Enabled        bool    `json:"enabled"`
	Address        string  `json:"address"`
	Password       *string `json:"password,omitempty"` // Left out of a save to keep the password as it is.
	PasswordSet    bool    `json:"passwordSet"`
	RecordMatches  bool    `json:"recordMatches"`
	RecordAfterSec int     `json:"recordAfterSec"`
	PreMatchScene  string  `json:"preMatchScene"`
	MatchScene     string  `json:"matchScene"`
	ResultsScene   string  `json:"resultsScene"`
}

type obsState struct {
	Settings obsSettingsView `json:"settings"`
	Status   obs.Status      `json:"status"`
}

func (web *Web) addObsRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/obs", web.obsPageHandler)
	mux.HandleFunc("GET /setup/obs/guide", web.obsGuideHandler)
	mux.HandleFunc("GET /setup/obs/state", web.obsStateHandler)
	mux.HandleFunc("POST /setup/obs/settings", web.obsSettingsHandler)
	mux.HandleFunc("POST /setup/obs/command", web.obsCommandHandler)
}

func (web *Web) obsPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	template, err := web.parseFiles("templates/setup_obs.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct{ *model.EventSettings }{web.arena.EventSettings}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// obsGuideHandler serves the step-by-step guide to setting up OBS and a YouTube stream, so that an operator at the
// field can follow it without the docs folder.
func (web *Web) obsGuideHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	template, err := web.parseFiles("templates/setup_obs_guide.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct{ *model.EventSettings }{web.arena.EventSettings}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

func (web *Web) obsState() obsState {
	settings := web.arena.EventSettings
	return obsState{
		Settings: obsSettingsView{
			Enabled:        settings.ObsEnabled,
			Address:        settings.ObsAddress,
			PasswordSet:    settings.ObsPassword != "",
			RecordMatches:  settings.ObsRecordMatches,
			RecordAfterSec: settings.ObsRecordAfterSec,
			PreMatchScene:  settings.ObsPreMatchScene,
			MatchScene:     settings.ObsMatchScene,
			ResultsScene:   settings.ObsResultsScene,
		},
		Status: web.arena.Obs.Status(),
	}
}

func (web *Web) obsStateHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	writeJson(w, http.StatusOK, web.obsState())
}

func (web *Web) obsSettingsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	var view obsSettingsView
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDevicesPageRequestBytes)).Decode(&view); err != nil {
		writeJsonError(w, http.StatusBadRequest, "The settings could not be read: "+err.Error())
		return
	}
	address := strings.TrimSpace(view.Address)
	if address == "" {
		address = model.DefaultObsAddress
	}
	if _, err := obs.WebsocketUrl(address); err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if view.RecordAfterSec < 0 || view.RecordAfterSec > 600 {
		writeJsonError(w, http.StatusBadRequest, "Recording can go on for 0 to 600 seconds after a match.")
		return
	}

	settings := web.arena.EventSettings
	settings.ObsEnabled = view.Enabled
	settings.ObsAddress = address
	if view.Password != nil {
		settings.ObsPassword = *view.Password
	}
	settings.ObsRecordMatches = view.RecordMatches
	settings.ObsRecordAfterSec = view.RecordAfterSec
	settings.ObsPreMatchScene = strings.TrimSpace(view.PreMatchScene)
	settings.ObsMatchScene = strings.TrimSpace(view.MatchScene)
	settings.ObsResultsScene = strings.TrimSpace(view.ResultsScene)
	if err := web.arena.Database.UpdateEventSettings(settings); err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Only OBS is reconfigured: saving here must not touch the field network the way the Settings page does.
	web.arena.Obs.Configure(field.ObsSettings(settings))
	writeJson(w, http.StatusOK, web.obsState())
}

func (web *Web) obsCommandHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	var request struct {
		Command string `json:"command"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDevicesPageRequestBytes)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "The command could not be read: "+err.Error())
		return
	}
	var err error
	web.arena.Unlocked(func() {
		ctx, cancel := context.WithTimeout(r.Context(), obsCommandTimeout)
		defer cancel()
		err = web.arena.Obs.Command(ctx, request.Command)
	})
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.obsState())
}
