// The Field electronics page, for the people who build the field: it does with a few questions what the Devices,
// Bindings and Lighting pages do in detail. It works through the device feed and the version 1 API.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
)

func (web *Web) electronicsPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermDevices) {
		return
	}
	web.renderDevicesPage(w, "templates/setup_electronics.html")
}
