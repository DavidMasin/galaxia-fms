// Who a request comes from, and whether they may do what they ask. A request is identified by its login session
// cookie, or by "Authorization: Bearer <token>" with an API token or with the token of an app's sign-in. What each
// role may do is in model/permission.go.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// identity is who a request comes from.
type identity struct {
	// The username, "admin" for the settings' admin password, or the token's name.
	Name        string             `json:"name"`
	Role        model.Role         `json:"role"`
	Token       bool               `json:"token"` // Identified by an API token rather than a login.
	Permissions []model.Permission `json:"permissions"`
	// The account, or nil for the admin password, an API token or an address.
	user *model.User
	// The sign-in, or nil for an API token or an address.
	session *model.UserSession
	// Known only by the address, which the field app gave a role.
	byAddress bool
}

// can reports whether the identity has any of the permissions.
func (who *identity) can(permissions ...model.Permission) bool {
	return slices.ContainsFunc(permissions, func(permission model.Permission) bool {
		return slices.Contains(who.Permissions, permission)
	})
}

// team is the team whose robot a team account may stop, or 0.
func (who *identity) team() int {
	if who.user == nil {
		return 0
	}
	return who.user.Team
}

// lastUseInterval limits how often a token's or a sign-in's last use is written to the database.
const lastUseInterval = time.Minute

var apiTokenUseMutex sync.Mutex

// authEnabled reports whether the FMS's own pages need a login. They do once there is an admin password or a user,
// unless the pages were left open when the accounts were made (then only the app signs in); without either, every
// page and the whole API are open, as in Cheesy Arena.
func (web *Web) authEnabled() bool {
	if web.arena.EventSettings.AdminPassword != "" {
		return true
	}
	users, err := web.arena.Database.GetAllUsers()
	if err != nil {
		log.Printf("Failed to read the users: %v", err)
		return true
	}
	return len(users) > 0 && !web.fieldInfo().PagesOpen
}

// fieldInfo is the field's own record. If it cannot be read, nothing is open that would not be by default.
func (web *Web) fieldInfo() *model.FieldInfo {
	info, err := web.arena.Database.GetFieldInfo()
	if err != nil {
		log.Printf("Failed to read the field's record: %v", err)
		return &model.FieldInfo{Name: model.DefaultFieldName}
	}
	return info
}

// bearerToken returns the token a request carries in its Authorization header.
func bearerToken(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return strings.TrimSpace(token), ok
}

// isAppRequest reports whether the request carries the token of an app's sign-in, valid or not.
func isAppRequest(r *http.Request) bool {
	token, _ := bearerToken(r)
	return strings.HasPrefix(token, model.AppTokenPrefix)
}

// requestIdentity returns who the request comes from, or nil for nobody (or for a token or session that is no longer
// valid, or an account that is turned off).
func (web *Web) requestIdentity(r *http.Request) *identity {
	if who, ok := r.Context().Value(workshopReader{}).(*identity); ok {
		return who // Galaxia itself asks, for the workshop screen; nothing that comes over the network has this.
	}
	if token, ok := bearerToken(r); ok {
		if strings.HasPrefix(token, model.AppTokenPrefix) {
			session := web.validSession(token, true)
			if session != nil && session.NoticesOnly && !web.mayListenOnly(r, session) {
				return nil
			}
			return web.sessionIdentity(session, r)
		}
		record, err := web.arena.Database.GetApiTokenByToken(token)
		if err != nil {
			log.Printf("Failed to look up an API token: %v", err)
			return nil
		}
		if record == nil {
			return nil
		}
		web.noteApiTokenUse(record)
		return &identity{
			Name: record.Name, Role: record.Role, Token: true, Permissions: record.Role.Info().Permissions,
		}
	}
	session := web.getUserSessionFromCookie(r)
	if session == nil {
		// The field app may have given this computer a role by its address.
		if who := web.addressIdentity(r); who != nil {
			who.Permissions, who.byAddress = who.Role.Info().Permissions, true
			return who
		}
		return nil
	}
	return web.sessionIdentity(session, r)
}

// sessionIdentity is whose sign-in a session is, or nil if its account can no longer be used.
func (web *Web) sessionIdentity(session *model.UserSession, r *http.Request) *identity {
	who := web.identityOf(session)
	if who != nil {
		web.noteSessionUse(session, who.user, r)
	}
	return who
}

// identityOf is sessionIdentity without a request, which leaves no trace of a use.
func (web *Web) identityOf(session *model.UserSession) *identity {
	if session == nil {
		return nil
	}
	if session.Username == model.AdminUsername {
		// The admin password's login only counts while there is an admin password.
		if web.arena.EventSettings.AdminPassword == "" {
			return nil
		}
		return &identity{
			Name: model.AdminUsername, Role: model.RoleAdmin, Permissions: model.RoleAdmin.Info().Permissions,
			session: session,
		}
	}
	user, err := web.arena.Database.GetUserByUsername(session.Username)
	if err != nil {
		log.Printf("Failed to look up user %q: %v", session.Username, err)
		return nil
	}
	if user == nil || !user.Active() {
		return nil
	}
	return &identity{
		Name: user.Username, Role: user.Role, Permissions: user.Permissions(), user: user, session: session,
	}
}

// validSession returns the sign-in with the token, made by the app or by a browser as asked, if it has not run out.
func (web *Web) validSession(token string, app bool) *model.UserSession {
	session, err := web.arena.Database.GetUserSessionByToken(token)
	if err != nil {
		log.Printf("Failed to get user session by token: %v", err)
		return nil
	}
	if session == nil || session.App != app {
		return nil
	}
	// The expiry is enforced here too, so that a copied or long-lived cookie stops working. Nobody is signed out in
	// the middle of a match: they may need to stop it.
	if session.Expired(time.Now()) && web.arena.MatchState != field.InMatch &&
		web.arena.MatchState != field.Countdown {
		if err := web.arena.Database.DeleteUserSession(session.Id); err != nil {
			log.Printf("Failed to delete expired user session: %v", err)
		}
		return nil
	}
	return session
}

// noteSessionUse records when and from where a sign-in was last used, at most once a minute.
func (web *Web) noteSessionUse(session *model.UserSession, user *model.User, r *http.Request) {
	now, address := time.Now(), web.requestAddress(r)
	if isLoopback(address) && session.Address != "" {
		// Asked by the field app about somebody's sign-in; the device is still where it was.
		address = session.Address
	}
	if now.Sub(session.LastSeenAt) >= lastUseInterval || session.Address != address {
		session.LastSeenAt, session.Address = now, address
		if err := web.arena.Database.UpdateUserSession(session); err != nil {
			log.Printf("Failed to record the use of a sign-in of %q: %v", session.Username, err)
		}
	}
	if user != nil && now.Sub(user.LastSeenAt) >= lastUseInterval {
		user.LastSeenAt = now
		if err := web.arena.Database.UpdateUser(user); err != nil {
			log.Printf("Failed to record that %q was here: %v", user.Username, err)
		}
	}
}

// noteApiTokenUse records when a token was last used, at most once a minute per token.
func (web *Web) noteApiTokenUse(token *model.ApiToken) {
	apiTokenUseMutex.Lock()
	defer apiTokenUseMutex.Unlock()
	now := time.Now()
	if now.Sub(token.LastUsedAt) < lastUseInterval {
		return
	}
	token.LastUsedAt = now
	if err := web.arena.Database.UpdateApiToken(token); err != nil {
		log.Printf("Failed to record the use of API token %q: %v", token.Name, err)
	}
}

// requestMay reports whether the request comes from somebody with any of the permissions, or needs none: while
// logins are off, everything is open. The app is the exception: it always says who it is, and gets what that account
// may do and no more, also in the pages opened from it.
func (web *Web) requestMay(r *http.Request, permissions ...model.Permission) bool {
	return web.identityMay(r, web.requestIdentity(r), permissions...)
}

func (web *Web) identityMay(r *http.Request, who *identity, permissions ...model.Permission) bool {
	if who != nil && who.can(permissions...) {
		return true
	}
	if isAppRequest(r) || who != nil && who.session != nil && who.session.Parent != 0 {
		return false
	}
	if !web.authEnabled() {
		return true
	}
	_, hasToken := bearerToken(r)
	return who == nil && !hasToken && slices.Contains(permissions, model.PermView) && web.fieldInfo().OpenReading
}

// userMay lets the request through if it comes from somebody with any of the given permissions, or if logins are
// off. Otherwise it answers the request itself and returns false:
//   - a page asked for by nobody in particular is sent to the login page, which comes back afterwards;
//   - a page asked for by an account that may not have it gets a page saying so, with a way to log in as someone else;
//   - the API, and anything asked for with a token, gets 401 or 403 with a JSON error.
func (web *Web) userMay(w http.ResponseWriter, r *http.Request, permissions ...model.Permission) bool {
	who := web.requestIdentity(r)
	if web.identityMay(r, who, permissions...) {
		return true
	}
	web.refuse(w, r, who, permissions...)
	return false
}

// refuse answers a request whose sender does not have any of the permissions.
func (web *Web) refuse(w http.ResponseWriter, r *http.Request, who *identity, permissions ...model.Permission) {
	var allowed []model.Role
	for _, role := range model.Roles {
		if slices.ContainsFunc(permissions, role.Can) {
			allowed = append(allowed, role)
		}
	}
	takenAway := who != nil && slices.Contains(allowed, who.Role) && !who.can(permissions...)
	if _, hasToken := bearerToken(r); hasToken || strings.HasPrefix(r.URL.Path, "/api/") {
		if who == nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="galaxia-fms"`)
			writeJsonError(w, http.StatusUnauthorized, "log in, or send an API token as \"Authorization: Bearer <token>\"")
			return
		}
		if takenAway {
			writeJsonError(
				w, http.StatusForbidden, "this was taken away from your account; ask whoever manages the accounts",
			)
			return
		}
		writeJsonError(
			w, http.StatusForbidden, fmt.Sprintf("the %s role cannot do this; it needs %s", who.Role, roleList(allowed)),
		)
		return
	}
	redirect := r.URL.Path
	if r.URL.RawQuery != "" {
		redirect += "?" + r.URL.RawQuery
	}
	if who == nil {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(redirect), http.StatusTemporaryRedirect)
		return
	}
	web.renderForbidden(w, who, allowed, takenAway, redirect)
}

// userIsAdmin lets only an admin through (or everyone while logins are off).
func (web *Web) userIsAdmin(w http.ResponseWriter, r *http.Request) bool {
	return web.userMay(w, r, model.PermSettings)
}

// userCanRead lets any role through: for pages and API routes that only show things.
func (web *Web) userCanRead(w http.ResponseWriter, r *http.Request) bool {
	return web.userMay(w, r, model.PermView)
}

// roleList names roles for a message: "admin or scorer".
func roleList(roles []model.Role) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = string(role)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

var forbiddenTemplate = template.Must(template.New("forbidden").Parse(`<!DOCTYPE html>
<html lang="en" data-bs-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Not allowed - Galaxia FMS</title>
<link href="/static/css/lib/bootstrap.min.css" rel="stylesheet">
</head>
<body>
<div class="container py-5" style="max-width: 36rem;">
  <h3>Not allowed</h3>
  <p>You are logged in as <strong>{{.Name}}</strong>, whose role is <strong>{{.Role}}</strong>.
    {{if .TakenAway}}This was taken away from your account. Ask whoever manages the accounts.
    {{else}}This page needs the {{.Allowed}} role.{{end}}</p>
  <a class="btn btn-primary" href="/login?redirect={{.Redirect}}">Log in as someone else</a>
  <a class="btn btn-outline-secondary" href="/">Home</a>
</div>
</body>
</html>
`))

// renderForbidden tells a logged-in person that their role or account cannot open the page. The template escapes the
// address to come back to for its place in the link.
func (web *Web) renderForbidden(w http.ResponseWriter, who *identity, allowed []model.Role, takenAway bool,
	redirect string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	data := struct {
		Name, Allowed, Redirect string
		Role                    model.Role
		TakenAway               bool
	}{who.Name, roleList(allowed), redirect, who.Role, takenAway}
	if err := forbiddenTemplate.Execute(w, data); err != nil {
		log.Printf("Failed to render the not-allowed page: %v", err)
	}
}

// apiAuthHandler says whether logins are needed and who the request comes from, so that a program can check its token
// and a page can show who is logged in.
func (web *Web) apiAuthHandler(w http.ResponseWriter, r *http.Request) {
	response := struct {
		Required bool        `json:"required"`
		Identity *identity   `json:"identity"`
		Account  *apiAccount `json:"account"`
	}{Required: web.authEnabled(), Identity: web.requestIdentity(r)}
	if response.Identity != nil {
		response.Account = response.Identity.account()
	} else if token, ok := bearerToken(r); ok && strings.HasPrefix(token, model.AppTokenPrefix) {
		web.refuse(w, r, nil, model.PermView)
		return
	}
	writeJson(w, http.StatusOK, response)
}
