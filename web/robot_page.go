// The robot page: what the robot says of itself, and the recordings. What it shows comes from the API in api_robot.go.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
)

func (web *Web) robotPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermRobot) {
		return
	}
	template, err := web.parseFiles("templates/robot.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	teams, err := web.arena.Database.GetAllTeams()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Teams     []model.Team
		Recording bool // One recording, which the page finds by its address, and not the robot now.
	}{web.arena.EventSettings, teams, r.PathValue("id") != ""}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}
