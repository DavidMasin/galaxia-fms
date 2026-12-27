// The API the app signs in with: finding out which field this is, making an account, signing in, and an account's own
// sign-ins. The app's token goes as "Authorization: Bearer <token>" with every request and websocket, here and to the
// FMS's pages alike. Managing other people's accounts is in api_accounts.go.

package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// AppApiVersion goes up when an app made for an older one would no longer work.
	AppApiVersion = 1
	// How long the address that opens a page signed in can be used, and how long the page stays signed in.
	webTicketLasting     = time.Minute
	webTicketSessionTime = 12 * time.Hour
	// How many accounts may wait for approval at once.
	maxPendingAccounts = 20
)

// webTicket opens one page signed in, once.
type webTicket struct {
	session int // The app's sign-in it was asked for with.
	path    string
	expires time.Time
}

// addAuthRoutes registers the accounts' API. Its handlers decide themselves who may use them.
func (web *Web) addAuthRoutes(mux *routeMux) {
	mux.HandleFunc("GET /api/v1/field", web.apiFieldHandler)
	mux.HandleFunc("PATCH /api/v1/field", web.apiFieldPatchHandler)
	mux.HandleFunc("GET /api/v1/roles", web.apiRolesHandler)
	mux.HandleFunc("POST /api/v1/auth/login", web.apiLoginHandler)
	mux.HandleFunc("POST /api/v1/auth/setup", web.apiSetupHandler)
	mux.HandleFunc("POST /api/v1/auth/invite", web.apiInviteCheckHandler)
	mux.HandleFunc("POST /api/v1/auth/join", web.apiJoinHandler)
	mux.HandleFunc("POST /api/v1/auth/request", web.apiAccountRequestHandler)
	mux.HandleFunc("POST /api/v1/auth/logout", web.apiLogoutHandler)
	mux.HandleFunc("POST /api/v1/auth/profile", web.apiProfileHandler)
	mux.HandleFunc("POST /api/v1/auth/password", web.apiPasswordHandler)
	mux.HandleFunc("GET /api/v1/auth/sessions", web.apiSessionsHandler)
	mux.HandleFunc("DELETE /api/v1/auth/sessions/{id}", web.apiSessionDeleteHandler)
	mux.HandleFunc("GET /api/v1/auth/devices", web.apiSignedInDevicesHandler)
	mux.HandleFunc("POST /api/v1/auth/web-session", web.apiWebSessionHandler)
	mux.HandleFunc("GET /app/open", web.webTicketHandler)

	mux.HandleFunc("GET /api/v1/accounts", web.apiAccountsHandler)
	mux.HandleFunc("POST /api/v1/accounts", web.apiAccountCreateHandler)
	mux.HandleFunc("PATCH /api/v1/accounts/{id}", web.apiAccountPatchHandler)
	mux.HandleFunc("DELETE /api/v1/accounts/{id}", web.apiAccountDeleteHandler)
	mux.HandleFunc("POST /api/v1/accounts/{id}/password", web.apiAccountPasswordHandler)
	mux.HandleFunc("GET /api/v1/accounts/{id}/sessions", web.apiAccountSessionsHandler)
	mux.HandleFunc("DELETE /api/v1/accounts/{id}/sessions/{session}", web.apiAccountSessionDeleteHandler)
	mux.HandleFunc("GET /api/v1/invites", web.apiInvitesHandler)
	mux.HandleFunc("POST /api/v1/invites", web.apiInviteCreateHandler)
	mux.HandleFunc("DELETE /api/v1/invites/{id}", web.apiInviteDeleteHandler)
	mux.HandleFunc("GET /api/v1/audit", web.apiAuditHandler)

	web.addFieldAppRoutes(mux)
}

// apiAccount is an account as the API shows it.
type apiAccount struct {
	Id          int                `json:"id"` // 0 for the admin password's login.
	Username    string             `json:"username"`
	Name        string             `json:"name"`
	Role        model.Role         `json:"role"`
	RoleName    string             `json:"roleName"`
	Team        int                `json:"team"`
	Extra       []model.Permission `json:"extra"`
	Withheld    []model.Permission `json:"withheld"`
	Permissions []model.Permission `json:"permissions"`
	Disabled    bool               `json:"disabled"`
	Pending     bool               `json:"pending"`
	CreatedAt   *time.Time         `json:"createdAt"`
	LastSeenAt  *time.Time         `json:"lastSeenAt"`
	EndsAt      *time.Time         `json:"endsAt"` // When it stops by itself, or null.
	Ended       bool               `json:"ended"`  // That time is over.
}

// timeOrNil is a time for the API, which gives null for none.
func timeOrNil(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	at = at.UTC()
	return &at
}

func describeAccount(user *model.User) *apiAccount {
	extra := user.Extra
	if extra == nil {
		extra = []model.Permission{}
	}
	withheld := user.Withheld
	if withheld == nil {
		withheld = []model.Permission{}
	}
	return &apiAccount{
		Id: user.Id, Username: user.Username, Name: user.DisplayName(), Role: user.Role, RoleName: user.Role.Info().Name,
		Team: user.Team, Extra: extra, Withheld: withheld, Permissions: user.Permissions(), Disabled: user.Disabled,
		Pending:   user.Pending,
		CreatedAt: timeOrNil(user.CreatedAt), LastSeenAt: timeOrNil(user.LastSeenAt),
		EndsAt: timeOrNil(user.EndsAt), Ended: user.Ended(time.Now()),
	}
}

// account is the account of a login, or nil for an API token or an address.
func (who *identity) account() *apiAccount {
	switch {
	case who.session == nil:
		return nil
	case who.user != nil:
		return describeAccount(who.user)
	}
	return &apiAccount{
		Username: who.Name, Name: "Admin", Role: who.Role, RoleName: who.Role.Info().Name, Extra: []model.Permission{},
		Withheld:    []model.Permission{},
		Permissions: who.Permissions,
	}
}

// apiSession is a sign-in as the API shows it.
type apiSession struct {
	Id         int        `json:"id"`
	Device     string     `json:"device"`
	App        bool       `json:"app"`
	Address    string     `json:"address"`
	CreatedAt  *time.Time `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
	Current    bool       `json:"current"`
}

// sessionsOf lists an account's sign-ins. The pages opened from the app belong to its sign-in and are left out.
func (web *Web) sessionsOf(username string, current int) ([]apiSession, error) {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		return nil, err
	}
	list := []apiSession{}
	for _, session := range sessions {
		if strings.EqualFold(session.Username, username) && session.Parent == 0 {
			device := session.Device
			if device == "" {
				device = "Unknown device"
			}
			list = append(list, apiSession{
				Id: session.Id, Device: device, App: session.App, Address: session.Address,
				CreatedAt: timeOrNil(session.CreatedAt), LastSeenAt: timeOrNil(session.LastSeenAt),
				Current: session.Id == current,
			})
		}
	}
	return list, nil
}

// readApiJson reads the JSON body of a request, answering it itself if there is none that reads.
func readApiJson(w http.ResponseWriter, r *http.Request, value any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(value); err != nil {
		writeJsonError(w, http.StatusBadRequest, "send a JSON object")
		return false
	}
	return true
}

// galaxiaVersion is the version of this program, or "" if its files do not say.
func galaxiaVersion() string {
	data, _ := os.ReadFile(filepath.Join(model.BaseDir, "VERSION"))
	return strings.TrimSpace(string(data))
}

// fieldRef is the field in the answer to a sign-in.
type fieldRef struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func (web *Web) fieldRef() fieldRef {
	info := web.fieldInfo()
	return fieldRef{Id: info.FieldId, Name: info.Name}
}

// apiFieldHandler says which field this is, to anybody: how the app recognises it before signing in.
func (web *Web) apiFieldHandler(w http.ResponseWriter, r *http.Request) {
	info := web.fieldInfo()
	writeJson(w, http.StatusOK, map[string]any{
		"id": info.FieldId, "name": info.Name, "version": galaxiaVersion(), "api": AppApiVersion,
		"event": web.arena.EventSettings.Name, "signInRequired": web.authEnabled(), "openReading": info.OpenReading,
		"hasAccounts": web.hasLogin(), "canSetUp": !web.hasLogin(), "canRequest": web.hasLogin(), "fieldApp": true,
	})
}

// apiFieldPatchHandler names the field, and says whether the FMS's own pages need a login and whether what only shows
// the event is open without one.
func (web *Web) apiFieldPatchHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	var request struct {
		Name           *string `json:"name"`
		SignInRequired *bool   `json:"signInRequired"`
		OpenReading    *bool   `json:"openReading"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	err := web.changeField(request.Name, request.SignInRequired, request.OpenReading)
	web.audit(r, "field.change", "", err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	web.apiFieldHandler(w, r)
}

func (web *Web) changeField(name *string, signInRequired, openReading *bool) error {
	info := web.fieldInfo()
	if name != nil {
		info.Name = *name
	}
	if openReading != nil {
		info.OpenReading = *openReading
	}
	if signInRequired != nil && *signInRequired == info.PagesOpen {
		if err := web.checkNoMatch(); err != nil {
			return err
		}
		if *signInRequired && !web.hasLogin() {
			return &accountError{http.StatusConflict, "make an admin account first, or nobody could sign in"}
		}
		if !*signInRequired && web.arena.EventSettings.AdminPassword != "" {
			return &accountError{
				http.StatusConflict,
				"the pages need a login while there is an admin password: clear it in Setup, Settings first",
			}
		}
		info.PagesOpen = !*signInRequired
	}
	if err := web.arena.Database.UpdateFieldInfo(info); err != nil {
		return err
	}
	if !info.PagesOpen && web.hasLogin() {
		web.giveFieldAppToken()
	}
	web.recheckConnections()
	return nil
}

// apiRolesHandler describes the roles and permissions, for people. It says nothing about this field.
func (web *Web) apiRolesHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, map[string]any{"roles": model.RoleInfos(), "permissions": model.Permissions})
}

// deviceName is what to call the device that signs in.
func deviceName(given string) string {
	given = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' {
			return -1
		}
		return r
	}, given))
	if given == "" {
		return "The Galaxia app"
	}
	if runes := []rune(given); len(runes) > 60 {
		return string(runes[:60])
	}
	return given
}

// answerSignedIn starts a sign-in of the app and answers with its token.
func (web *Web) answerSignedIn(w http.ResponseWriter, r *http.Request, username, device, action string) {
	session := model.UserSession{
		Username: username, Device: deviceName(device), App: true, Address: web.requestAddress(r),
	}
	token, err := web.arena.Database.NewUserSession(&session)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	who := web.sessionIdentity(&session, r)
	if who == nil {
		writeAccountError(w, errWrongLogin)
		return
	}
	web.auditAs(r, username, who, action, "", nil)
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusOK, map[string]any{"token": token, "account": who.account(), "field": web.fieldRef()})
}

// apiLoginHandler signs the app in with a username and password.
func (web *Web) apiLoginHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Device   string `json:"device"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	username, err := web.checkLogin(r, request.Username, request.Password)
	if err != nil {
		web.auditAs(r, "", nil, "login", request.Username, err)
		writeAccountError(w, err)
		return
	}
	web.answerSignedIn(w, r, username, request.Device, "login")
}

// checkCode counts wrong codes against the address, so that a short code cannot be found by trying.
func (web *Web) checkCode(r *http.Request, right func() bool) error {
	key := "code " + web.requestAddress(r)
	if web.logins.blocked(key, time.Now()) {
		return errTooMany
	}
	if !right() {
		web.logins.failed(key, "", time.Now())
		return &accountError{http.StatusNotFound, "that code is not valid: it may be used up or too old"}
	}
	return nil
}

// apiSetupHandler makes the first account, an admin, from a phone. Anybody on the network could ask, so it takes the
// code shown on the field's own computer, unless it is asked there.
func (web *Web) apiSetupHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		Name           string `json:"name"`
		Device         string `json:"device"`
		Code           string `json:"code"`
		FieldName      string `json:"fieldName"`
		SignInRequired *bool  `json:"signInRequired"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if err := web.checkCanSetUp(); err != nil {
		writeAccountError(w, err)
		return
	}
	if err := web.checkSetupCode(r, request.Code); err != nil {
		writeAccountError(w, err)
		return
	}
	user := model.User{Username: strings.TrimSpace(request.Username), Name: request.Name, Role: model.RoleAdmin}
	pagesOpen := request.SignInRequired != nil && !*request.SignInRequired
	if err := web.setUp(&user, request.Password, request.FieldName, pagesOpen); err != nil {
		writeAccountError(w, err)
		return
	}
	web.answerSignedIn(w, r, user.Username, request.Device, "accounts.set_up")
}

// checkSetupCode lets the first account be made by whoever is at the field's own computer or knows the code it shows.
func (web *Web) checkSetupCode(r *http.Request, code string) error {
	if isFieldComputer(r) {
		return nil
	}
	return web.checkCode(r, func() bool {
		return subtle.ConstantTimeCompare([]byte(model.NormalizeCode(code)), []byte(web.setupCode)) == 1
	})
}

func (web *Web) checkCanSetUp() error {
	if web.hasLogin() {
		return &accountError{http.StatusConflict, "this field already has an account: sign in, or ask for an invite"}
	}
	return web.checkNoMatch()
}

// setUp makes the field's first account and names the field.
func (web *Web) setUp(user *model.User, password, fieldName string, pagesOpen bool) error {
	if len([]rune(strings.TrimSpace(fieldName))) > 40 {
		return fmt.Errorf("a field's name is 1 to 40 characters")
	}
	if err := web.addUser(user, password, web.checkCanSetUp); err != nil {
		return err
	}
	return web.setUpAccess(fieldName, pagesOpen)
}

// apiInvite is an invite as the API shows it. Its code is not in it.
type apiInvite struct {
	Id        int                `json:"id"`
	Role      model.Role         `json:"role"`
	RoleName  string             `json:"roleName"`
	Team      int                `json:"team"`
	Extra     []model.Permission `json:"extra"`
	Name      string             `json:"name"`
	Uses      int                `json:"uses"`
	MaxUses   int                `json:"maxUses"`
	CreatedBy string             `json:"createdBy"`
	ExpiresAt time.Time          `json:"expiresAt"`
	EndsAt    *time.Time         `json:"endsAt"` // When the accounts made with it stop, or null.
}

func describeInvite(invite *model.Invite) apiInvite {
	extra := invite.Extra
	if extra == nil {
		extra = []model.Permission{}
	}
	return apiInvite{
		Id: invite.Id, Role: invite.Role, RoleName: invite.Role.Info().Name, Team: invite.Team, Extra: extra,
		Name: invite.Name, Uses: invite.Uses, MaxUses: invite.MaxUses, CreatedBy: invite.CreatedBy,
		ExpiresAt: invite.ExpiresAt.UTC(), EndsAt: timeOrNil(invite.EndsAt),
	}
}

// inviteFor looks an invite up by its code.
func (web *Web) inviteFor(r *http.Request, code string) (*model.Invite, error) {
	var invite *model.Invite
	var err error
	if refused := web.checkCode(r, func() bool {
		invite, err = web.arena.Database.GetInviteByCode(code)
		return invite != nil || err != nil
	}); refused != nil {
		return nil, refused
	}
	return invite, err
}

// apiInviteCheckHandler says what an invite is for, before an account is made with it.
func (web *Web) apiInviteCheckHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Code string `json:"code"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	invite, err := web.inviteFor(r, request.Code)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{
		"role": invite.Role, "roleName": invite.Role.Info().Name, "team": invite.Team, "name": invite.Name,
		"expiresAt": invite.ExpiresAt.UTC(), "endsAt": timeOrNil(invite.EndsAt), "field": web.fieldRef(),
	})
}

// apiJoinHandler makes an account with an invite and signs it in.
func (web *Web) apiJoinHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Code     string `json:"code"`
		Username string `json:"username"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Device   string `json:"device"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	user, err := web.join(r, request.Code, request.Username, request.Password, request.Name)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	web.answerSignedIn(w, r, user.Username, request.Device, "accounts.join")
}

// join makes the account an invite is for.
func (web *Web) join(r *http.Request, code, username, password, name string) (*model.User, error) {
	invite, err := web.inviteFor(r, code)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = invite.Name
	}
	user := model.User{
		Username: strings.TrimSpace(username), Name: name, Role: invite.Role, Team: invite.Team, Extra: invite.Extra,
		EndsAt: invite.EndsAt,
	}
	if err = web.addUser(&user, password, func() error {
		// Somebody else may have used it up while the password was hashed.
		if invite, err = web.arena.Database.GetInviteByCode(code); err != nil {
			return err
		}
		if invite == nil {
			return &accountError{http.StatusNotFound, "that invite has just been used"}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	invite.Uses++
	return &user, web.arena.Database.UpdateInvite(invite)
}

// apiAccountRequestHandler asks for an account, which an admin has to approve before it can be used.
func (web *Web) apiAccountRequestHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Team     int    `json:"team"`
		Device   string `json:"device"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	user := model.User{
		Username: strings.TrimSpace(request.Username), Name: request.Name, Role: model.RoleReadOnly, Pending: true,
		Team: request.Team,
	}
	if request.Team > 0 {
		user.Role = model.RoleTeam
	}
	if err := web.requestAccount(r, &user, request.Password); err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusAccepted, map[string]bool{"pending": true})
}

func (web *Web) requestAccount(r *http.Request, user *model.User, password string) error {
	key := "request " + web.requestAddress(r)
	if web.logins.blocked(key, time.Now()) {
		return errTooMany
	}
	web.logins.failed(key, "", time.Now())
	if err := web.addUser(user, password, func() error {
		if !web.hasLogin() {
			return &accountError{http.StatusConflict, "this field has no admin yet to ask"}
		}
		users, err := web.arena.Database.GetAllUsers()
		if err != nil {
			return err
		}
		pending := 0
		for _, other := range users {
			if other.Pending {
				pending++
			}
		}
		if pending >= maxPendingAccounts {
			return &accountError{http.StatusTooManyRequests, "too many people are waiting for an account: ask an admin"}
		}
		return nil
	}); err != nil {
		return err
	}
	web.auditAs(r, user.Username, nil, "accounts.request", user.DisplayName(), nil)
	return nil
}

// signedIn returns who a request comes from if that is a login, and otherwise answers the request itself.
func (web *Web) signedIn(w http.ResponseWriter, r *http.Request) *identity {
	who := web.requestIdentity(r)
	if who == nil || who.session == nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="galaxia-fms"`)
		writeJsonError(w, http.StatusUnauthorized, "sign in first")
		return nil
	}
	return who
}

func (web *Web) apiLogoutHandler(w http.ResponseWriter, r *http.Request) {
	who := web.signedIn(w, r)
	if who == nil {
		return
	}
	web.audit(r, "logout", "", nil)
	if err := web.arena.Database.DeleteUserSession(who.session.Id); err != nil {
		writeAccountError(w, err)
		return
	}
	web.recheckConnections()
	w.WriteHeader(http.StatusNoContent)
}

// signedInUser is signedIn for what the admin password's login does not have.
func (web *Web) signedInUser(w http.ResponseWriter, r *http.Request) *identity {
	who := web.signedIn(w, r)
	if who != nil && who.user == nil {
		writeJsonError(
			w, http.StatusConflict, "this is the admin password from the settings, not an account: change it in "+
				"Setup, Settings",
		)
		return nil
	}
	return who
}

func (web *Web) apiProfileHandler(w http.ResponseWriter, r *http.Request) {
	who := web.signedInUser(w, r)
	if who == nil {
		return
	}
	var request struct {
		Name string `json:"name"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	who.user.Name = request.Name
	if err := web.arena.Database.UpdateUser(who.user); err != nil {
		writeAccountError(w, err)
		return
	}
	web.audit(r, "accounts.rename", who.user.DisplayName(), nil)
	writeJson(w, http.StatusOK, map[string]any{"account": who.account()})
}

// apiPasswordHandler changes an account's own password, which takes the old one.
func (web *Web) apiPasswordHandler(w http.ResponseWriter, r *http.Request) {
	who := web.signedInUser(w, r)
	if who == nil {
		return
	}
	var request struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if _, err := web.checkLogin(r, who.user.Username, request.Current); err != nil {
		if err == errWrongLogin {
			// Not 401, which tells the app that its own sign-in is over.
			err = &accountError{http.StatusForbidden, "that is not your current password"}
		}
		web.audit(r, "accounts.password", who.user.Username, err)
		writeAccountError(w, err)
		return
	}
	keep := who.session.Id
	if who.session.Parent != 0 {
		keep = who.session.Parent
	}
	err := web.setUserPassword(who.user.Id, request.Password, keep)
	web.audit(r, "accounts.password", who.user.Username, err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (web *Web) apiSessionsHandler(w http.ResponseWriter, r *http.Request) {
	who := web.signedIn(w, r)
	if who == nil {
		return
	}
	current := who.session.Id
	if who.session.Parent != 0 {
		current = who.session.Parent
	}
	sessions, err := web.sessionsOf(who.Name, current)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (web *Web) apiSessionDeleteHandler(w http.ResponseWriter, r *http.Request) {
	who := web.signedIn(w, r)
	if who == nil {
		return
	}
	web.endSession(w, r, who.Name, r.PathValue("id"))
}

// apiSignedInDevice is a device somebody is signed in on, for what decides which device may reach what on the field's
// network.
type apiSignedInDevice struct {
	Address     string             `json:"address"`
	Username    string             `json:"username"`
	Name        string             `json:"name"`
	Role        model.Role         `json:"role"`
	Team        int                `json:"team"`
	Permissions []model.Permission `json:"permissions"`
	LastSeenAt  *time.Time         `json:"lastSeenAt"`
}

// apiSignedInDevicesHandler lists the devices signed in now, each with what its account may do.
func (web *Web) apiSignedInDevicesHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		writeAccountError(w, err)
		return
	}
	devices := []apiSignedInDevice{}
	for i := range sessions {
		session := &sessions[i]
		device := apiSignedInDevice{
			Address: session.Address, Username: session.Username, LastSeenAt: timeOrNil(session.LastSeenAt),
		}
		if session.Username == model.AdminUsername {
			if web.arena.EventSettings.AdminPassword == "" {
				continue
			}
			device.Name, device.Role = "Admin", model.RoleAdmin
			device.Permissions = model.RoleAdmin.Info().Permissions
		} else {
			user, err := web.arena.Database.GetUserByUsername(session.Username)
			if err != nil || user == nil || !user.Active() {
				continue
			}
			device.Name, device.Role, device.Team = user.DisplayName(), user.Role, user.Team
			device.Permissions = user.Permissions()
		}
		if device.Address != "" {
			devices = append(devices, device)
		}
	}
	writeJson(w, http.StatusOK, map[string]any{"devices": devices})
}

// isLocalPath reports whether the address is a path on this server, so that nobody can be sent elsewhere with it.
func isLocalPath(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.Contains(path, "\\") &&
		!strings.ContainsFunc(path, func(r rune) bool { return r < ' ' })
}

// apiWebSessionHandler gives an address that opens one of the FMS's pages signed in as this account, for what the app
// shows in a web view. The token itself never goes in an address, where it would be kept in logs.
func (web *Web) apiWebSessionHandler(w http.ResponseWriter, r *http.Request) {
	// It only opens a page. What is changed there is in the log by itself.
	web.notAudited(r)
	who := web.signedIn(w, r)
	if who == nil {
		return
	}
	var request struct {
		Path string `json:"path"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if !isLocalPath(request.Path) {
		writeJsonError(w, http.StatusBadRequest, "path is a page of this FMS, such as /setup/settings")
		return
	}
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		writeAccountError(w, err)
		return
	}
	for ticket, existing := range web.webTickets {
		if time.Now().After(existing.expires) {
			delete(web.webTickets, ticket)
		}
	}
	session := who.session.Id
	if who.session.Parent != 0 {
		session = who.session.Parent
	}
	ticket := base64.RawURLEncoding.EncodeToString(secret)
	web.webTickets[ticket] = webTicket{
		session: session, path: request.Path, expires: time.Now().Add(webTicketLasting),
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusOK, map[string]string{"url": "/app/open?ticket=" + url.QueryEscape(ticket)})
}

// webTicketHandler opens the page a ticket is for, signed in as the account that asked for it.
func (web *Web) webTicketHandler(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("ticket")
	ticket, ok := web.webTickets[key]
	delete(web.webTickets, key)
	if !ok || time.Now().After(ticket.expires) {
		http.Error(w, "This link has been used or is too old. Open the page from the app again.", http.StatusGone)
		return
	}
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	for _, parent := range sessions {
		if parent.Id != ticket.session {
			continue
		}
		session := model.UserSession{
			Username: parent.Username, Device: parent.Device, Parent: parent.Id, Address: web.requestAddress(r),
		}
		if err = web.startBrowserSession(w, r, &session, webTicketSessionTime); err != nil {
			handleWebErr(w, err)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, ticket.path, http.StatusSeeOther)
		return
	}
	http.Error(w, "You are signed out. Sign in again in the app.", http.StatusGone)
}
