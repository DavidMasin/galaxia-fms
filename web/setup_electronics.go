// The Field electronics page, for the people who build the field: it does with a few questions what the Devices,
// Bindings and Lighting pages do in detail. It works through the device feed and the version 1 API.

package web

import "net/http"

func (web *Web) electronicsPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	web.renderDevicesPage(w, "templates/setup_electronics.html")
}
