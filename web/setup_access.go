// The page Setup, Who can reach what: every person, computer, phone and device, what each can reach, and changing it.
// It works through api_access.go and /api/v1/accounts.

package web

import "net/http"

func (web *Web) setupAccessHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	web.renderDevicesPage(w, "templates/setup_access.html")
}
