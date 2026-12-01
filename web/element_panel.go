// A phone or tablet as a field element: a page that connects to the FMS as a device of its own, with a big +1
// button, a hold button and a light. It is approved and bound like any other device, and can never start a match
// (see device.PhoneSDK).

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
)

func (web *Web) elementPanelHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userHasRole(w, r, model.RoleScorer, model.RoleReferee) {
		return
	}
	template, err := web.parseFiles("templates/element_panel.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
	}{web.arena.EventSettings}
	if err = template.ExecuteTemplate(w, "element_panel.html", data); err != nil {
		handleWebErr(w, err)
	}
}
