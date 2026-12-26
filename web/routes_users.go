// Routes for the accounts page.

package web

// addUserRoutes registers the Accounts page.
func (web *Web) addUserRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/users", web.usersGetHandler)
	mux.HandleFunc("POST /setup/users", web.userCreatePostHandler)
	mux.HandleFunc("POST /setup/users/{id}/change", web.userChangePostHandler)
	mux.HandleFunc("POST /setup/users/{id}/password", web.userPasswordPostHandler)
	mux.HandleFunc("POST /setup/users/{id}/delete", web.userDeletePostHandler)
	mux.HandleFunc("POST /setup/users/{id}/approve", web.userApprovePostHandler)
	mux.HandleFunc("POST /setup/users/{id}/sign_out", web.userSignOutPostHandler)
	mux.HandleFunc("POST /setup/invites", web.inviteCreatePostHandler)
	mux.HandleFunc("POST /setup/invites/{id}/delete", web.inviteDeletePostHandler)
	mux.HandleFunc("POST /setup/field_access", web.fieldAccessPostHandler)
	mux.HandleFunc("POST /setup/tokens", web.tokenCreatePostHandler)
	mux.HandleFunc("POST /setup/tokens/{id}/delete", web.tokenDeletePostHandler)
}
