// The field's switches for the field app on the FMS computer: driver station control.

package web

import (
	"encoding/json"
	"net/http"
)

// addFieldRoutes registers the field app's routes.
func (web *Web) addFieldRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/field/driver_station_control", web.driverStationControlGetHandler)
	mux.HandleFunc("POST /setup/field/driver_station_control", web.driverStationControlPostHandler)
}

type driverStationControl struct {
	Enabled bool `json:"enabled"`
}

func (web *Web) driverStationControlGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	writeJson(w, http.StatusOK, driverStationControl{Enabled: web.arena.EventSettings.DriverStationsInControl})
}

// driverStationControlPostHandler turns driver station control on or off: {"enabled": true}.
func (web *Web) driverStationControlPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	var request driverStationControl
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "send {\"enabled\": true} or {\"enabled\": false}")
		return
	}
	if err := web.arena.SetDriverStationsInControl(request.Enabled); err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, request)
}
