// The page Setup, Who can reach what: every person, computer, phone and device, what each can reach, and changing it.
// It works through api_access.go and /api/v1/accounts. Somebody who may let computers in to the robot, and not manage
// accounts, such as a mentor, gets only that part of it.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
)

func (web *Web) setupAccessHandler(w http.ResponseWriter, r *http.Request) {
	everything := web.mayManageAccounts(r)
	if !everything && !web.mayGive(r, web.requestIdentity(r)) && !web.userMayManageAccounts(w, r) {
		return
	}
	template, err := web.parseFiles("templates/setup_access.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Everything bool
	}{web.arena.EventSettings, everything}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}
