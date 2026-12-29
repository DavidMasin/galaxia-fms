// The Accounts page: the people who use this field, invites for new ones, how the FMS's pages are protected, API tokens
// for programs, and who did what. The app does the same through api_accounts.go.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// usersPageLogEntries is how much of the activity log the page shows.
const usersPageLogEntries = 50

// sharedAs says whether a file can be opened over the network; tests put their own here.
var sharedAs = secrets.SharedAs

// usersPageUser is an account as the page lists it.
type usersPageUser struct {
	model.User
	RoleName string
	Sessions []apiSession
	HasEnded bool // It was for a time that is over.
}

// usersPage is what the Accounts page shows.
type usersPage struct {
	*model.EventSettings
	Users         []usersPageUser
	Pending       []usersPageUser
	Tokens        []model.ApiToken
	Roles         []model.RoleInfo
	Permissions   []model.PermissionInfo
	Invites       []apiInvite
	Log           []model.AuditEntry
	Field         *model.FieldInfo
	OwnLaptops    []model.OwnLaptopsChoice
	AuthEnabled   bool
	SharedAs      string // What the database's folder is shared as on the network, or "".
	CanSetUp      bool   // There is no account yet, so the page only makes the first one.
	FieldComputer bool
	SetupCode     string // Shown on the field's own computer while there is no account.
	SetupLink     string
	AppLink       string // Adds the field to the app.
	Address       string // Where this FMS is on the field's network.
	FieldCheck    string // What the app shows of the field's certificate when somebody typed the address.
	Me            *identity
	NewToken      string // A token just created, shown once.
	NewTokenName  string
	NewInvite     *apiInvite // An invite just created, whose code is shown once.
	NewCode       string
	NewLink       string
	Message       string
	ErrorMessage  string
	AdminPassword bool // Whether the settings have an admin password.
}

func (web *Web) usersGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.hasLogin() && !web.userMayManageAccounts(w, r) {
		return
	}
	web.renderUsers(w, r, usersPage{Message: r.URL.Query().Get("message")}, http.StatusOK)
}

func (web *Web) renderUsers(w http.ResponseWriter, r *http.Request, page usersPage, status int) {
	page.EventSettings = web.arena.EventSettings
	page.Field, page.OwnLaptops = web.fieldInfo(), model.OwnLaptopsChoices
	page.Roles, page.Permissions = model.RoleInfos(), model.Permissions
	page.AuthEnabled = web.authEnabled()
	page.Me = web.requestIdentity(r)
	page.AdminPassword = web.arena.EventSettings.AdminPassword != ""
	page.CanSetUp = !web.hasLogin()
	page.FieldComputer = isFieldComputer(r)
	page.SharedAs = sharedAs(web.arena.Database.Path)
	page.Address = fieldHost(r)
	page.FieldCheck = web.certificateWords()
	page.AppLink = web.joinLink(r, "", "")
	if page.CanSetUp && page.FieldComputer {
		page.SetupCode, page.SetupLink = web.setupCode, web.joinLink(r, "setup", web.setupCode)
	}
	if !page.CanSetUp {
		if err := web.fillUsersPage(&page); err != nil {
			handleWebErr(w, err)
			return
		}
	}
	template, err := web.parseFiles("templates/setup_users.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	// It may show a code or a token, once.
	w.Header().Set("Cache-Control", "no-store")
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	if err = template.ExecuteTemplate(w, "base", page); err != nil {
		handleWebErr(w, err)
	}
}

// fillUsersPage reads the accounts and what goes with them.
func (web *Web) fillUsersPage(page *usersPage) error {
	users, err := web.arena.Database.GetAllUsers()
	if err != nil {
		return err
	}
	for _, user := range users {
		listed := usersPageUser{User: user, RoleName: user.Role.Info().Name, HasEnded: user.Ended(time.Now())}
		if user.Pending {
			page.Pending = append(page.Pending, listed)
			continue
		}
		if listed.Sessions, err = web.sessionsOf(user.Username, 0); err != nil {
			return err
		}
		page.Users = append(page.Users, listed)
	}
	invites, err := web.arena.Database.GetOpenInvites()
	if err != nil {
		return err
	}
	for i := range invites {
		page.Invites = append(page.Invites, describeInvite(&invites[i]))
	}
	if page.Tokens, err = web.arena.Database.GetAllApiTokens(); err != nil {
		return err
	}
	page.Log, err = web.arena.Database.GetAuditEntries(0, usersPageLogEntries)
	return err
}

// usersError shows the page again with an error.
func (web *Web) usersError(w http.ResponseWriter, r *http.Request, err error) {
	if fromSetupGuide(r) {
		web.renderSetupGuide(w, r, "", err)
		return
	}
	web.renderUsers(w, r, usersPage{ErrorMessage: err.Error()}, http.StatusBadRequest)
}

// usersDone goes back to the page with a message, so that reloading it does not repeat the change.
func usersDone(w http.ResponseWriter, r *http.Request, message string) {
	page := "/setup/users"
	if fromSetupGuide(r) {
		page = setupGuidePath
	}
	http.Redirect(w, r, page+"?message="+url.QueryEscape(message), http.StatusSeeOther)
}

// accessFromForm reads the role, team and extra permissions of a form into an account or an invite.
func accessFromForm(r *http.Request) (role model.Role, team int, extra []model.Permission, err error) {
	role = model.Role(r.PostFormValue("role"))
	if value := strings.TrimSpace(r.PostFormValue("team")); value != "" {
		if team, err = strconv.Atoi(value); err != nil {
			return role, 0, nil, fmt.Errorf("%q is not a team number", value)
		}
	}
	for _, permission := range r.PostForm["extra"] {
		// What the role has anyway is not kept as extra, or the account would keep it when its role changes.
		if permission := model.Permission(permission); !role.Can(permission) {
			extra = append(extra, permission)
		}
	}
	return role, team, extra, nil
}

// firstUserPostHandler makes the field's first account, and logs the browser in as it.
func (web *Web) firstUserPostHandler(w http.ResponseWriter, r *http.Request) {
	if err := web.checkSetupCode(r, r.PostFormValue("code")); err != nil {
		web.usersError(w, r, err)
		return
	}
	user := model.User{
		Username: strings.TrimSpace(r.PostFormValue("username")), Name: r.PostFormValue("name"), Role: model.RoleAdmin,
	}
	pagesOpen := r.PostFormValue("sign_in") != "on"
	if err := web.setUp(&user, r.PostFormValue("password"), r.PostFormValue("field_name"), pagesOpen); err != nil {
		web.usersError(w, r, err)
		return
	}
	web.auditAs(r, user.Username, nil, "accounts.set_up", "", nil)
	session := model.UserSession{Username: user.Username, Device: browserName(r), Address: web.requestAddress(r)}
	if err := web.startBrowserSession(w, r, &session, 0); err != nil {
		handleWebErr(w, err)
		return
	}
	message := "This field is now yours. "
	if pagesOpen {
		message += "The FMS's pages stay open to everybody on the network; the app asks for an account."
	} else {
		message += "The FMS's pages now ask for a login, and you are logged in as " + user.Username + "."
	}
	usersDone(w, r, message)
}

func (web *Web) userCreatePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.hasLogin() {
		web.firstUserPostHandler(w, r)
		return
	}
	if !web.userMayManageAccounts(w, r) {
		return
	}
	user := model.User{Username: strings.TrimSpace(r.PostFormValue("username")), Name: r.PostFormValue("name")}
	var err error
	if user.Role, user.Team, user.Extra, err = accessFromForm(r); err == nil {
		err = web.createAccount(r, &user, r.PostFormValue("password"))
	}
	web.audit(r, "accounts.create", fmt.Sprintf("%s, %s", user.Username, user.Role), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, fmt.Sprintf("Added %s.", user.Username))
}

// userFromRequest returns the user named by the path, or answers the request itself if the sender may not manage
// accounts or there is no such user.
func (web *Web) userFromRequest(w http.ResponseWriter, r *http.Request) *model.User {
	if !web.userMayManageAccounts(w, r) {
		return nil
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		web.usersError(w, r, fmt.Errorf("%q is not a user id", r.PathValue("id")))
		return nil
	}
	user, err := web.arena.Database.GetUserById(id)
	if err != nil {
		handleWebErr(w, err)
		return nil
	}
	if user == nil {
		web.usersError(w, r, fmt.Errorf("there is no user with id %d", id))
		return nil
	}
	return user
}

// otherUsers returns every user but the given one, with the given one changed if changed is not nil.
func (web *Web) otherUsers(user *model.User, changed *model.User) ([]model.User, error) {
	users, err := web.arena.Database.GetAllUsers()
	if err != nil {
		return nil, err
	}
	var result []model.User
	for _, other := range users {
		if other.Id != user.Id {
			result = append(result, other)
		}
	}
	if changed != nil {
		result = append(result, *changed)
	}
	return result, nil
}

// userChangePostHandler changes an account's name, role, team, extra permissions and whether it is turned off.
func (web *Web) userChangePostHandler(w http.ResponseWriter, r *http.Request) {
	user := web.userFromRequest(w, r)
	if user == nil {
		return
	}
	changed := *user
	changed.Name = r.PostFormValue("name")
	changed.Disabled = r.PostFormValue("active") != "on"
	var err error
	if changed.Role, changed.Team, changed.Extra, err = accessFromForm(r); err != nil {
		web.usersError(w, r, err)
		return
	}
	if changed.Role == model.RoleAdmin {
		changed.Withheld = nil
	}
	who := web.requestIdentity(r)
	err = web.changeUser(user, &changed)
	web.auditFrom(r, who, "accounts.change", describeAccountChange(user, &changed), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, fmt.Sprintf("Saved %s.", user.Username))
}

// userApprovePostHandler lets in somebody who asked for an account, with the role chosen for them.
func (web *Web) userApprovePostHandler(w http.ResponseWriter, r *http.Request) {
	user := web.userFromRequest(w, r)
	if user == nil {
		return
	}
	changed := *user
	changed.Pending = false
	var err error
	if changed.Role, changed.Team, changed.Extra, err = accessFromForm(r); err != nil {
		web.usersError(w, r, err)
		return
	}
	if changed.Role == model.RoleAdmin {
		changed.Withheld = nil
	}
	who := web.requestIdentity(r)
	err = web.changeUser(user, &changed)
	web.auditFrom(r, who, "accounts.change", describeAccountChange(user, &changed), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, fmt.Sprintf("%s can sign in now.", user.Username))
}

func (web *Web) userPasswordPostHandler(w http.ResponseWriter, r *http.Request) {
	user := web.userFromRequest(w, r)
	if user == nil {
		return
	}
	// A new password logs the user out everywhere, as a changed admin password does; not here, if it is one's own.
	keep, who := 0, web.requestIdentity(r)
	if who != nil && who.session != nil && who.user != nil && who.user.Id == user.Id {
		keep = who.session.Id
	}
	err := web.setUserPassword(user.Id, r.PostFormValue("password"), keep)
	web.auditFrom(r, who, "accounts.reset_password", user.Username, err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, fmt.Sprintf("Changed the password of %s.", user.Username))
}

// userSignOutPostHandler signs an account out on every device.
func (web *Web) userSignOutPostHandler(w http.ResponseWriter, r *http.Request) {
	user := web.userFromRequest(w, r)
	if user == nil {
		return
	}
	web.audit(r, "accounts.sign_out", user.Username+", everywhere", nil)
	if err := web.arena.Database.DeleteUserSessionsOf(user.Username); err != nil {
		handleWebErr(w, err)
		return
	}
	web.recheckConnections()
	usersDone(w, r, fmt.Sprintf("Signed %s out everywhere.", user.Username))
}

func (web *Web) userDeletePostHandler(w http.ResponseWriter, r *http.Request) {
	user := web.userFromRequest(w, r)
	if user == nil {
		return
	}
	who := web.requestIdentity(r)
	err := web.deleteUser(user)
	web.auditFrom(r, who, "accounts.delete", user.Username, err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, fmt.Sprintf("Deleted %s.", user.Username))
}

// inviteCreatePostHandler makes an invite and shows its code, on this answer only.
func (web *Web) inviteCreatePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	invite := model.Invite{Name: strings.TrimSpace(r.PostFormValue("name"))}
	var err error
	if invite.Role, invite.Team, invite.Extra, err = accessFromForm(r); err != nil {
		web.usersError(w, r, err)
		return
	}
	invite.MaxUses, _ = strconv.Atoi(r.PostFormValue("max_uses"))
	hours, _ := strconv.Atoi(r.PostFormValue("hours"))
	if invite.EndsAt, err = fieldctl.EndTime(r.PostFormValue("ends"), time.Now()); err != nil {
		web.usersError(w, r, err)
		return
	}
	code, err := web.createInvite(r, &invite, hours)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	created := describeInvite(&invite)
	web.renderUsers(
		w, r, usersPage{NewInvite: &created, NewCode: code, NewLink: web.joinLink(r, "code", code)}, http.StatusOK,
	)
}

func (web *Web) inviteDeletePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		web.usersError(w, r, fmt.Errorf("%q is not the id of an invite", r.PathValue("id")))
		return
	}
	err = web.arena.Database.DeleteInvite(id)
	web.audit(r, "invites.delete", strconv.Itoa(id), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, "Withdrew the invite.")
}

// fieldAccessPostHandler names the field, and says whether the FMS's pages need a login.
func (web *Web) fieldAccessPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	name := r.PostFormValue("name")
	signIn, openReading := r.PostFormValue("sign_in") == "on", r.PostFormValue("open_reading") == "on"
	ownLaptops := model.OwnLaptops(r.PostFormValue("own_laptops"))
	err := ownLaptops.Check()
	if err == nil {
		err = web.changeField(&name, &signIn, &openReading)
	}
	if err == nil {
		info := web.fieldInfo()
		info.OwnLaptops = ownLaptops
		err = web.arena.Database.UpdateFieldInfo(info)
	}
	web.audit(r, "field.change", fmt.Sprintf("%s, login needed %t, watching open %t, own laptops: %s", name, signIn, openReading,
		ownLaptops.Name()), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	usersDone(w, r, "Saved.")
}

func (web *Web) tokenCreatePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	record, token, err := web.arena.Database.CreateApiToken(
		r.PostFormValue("name"), model.Role(r.PostFormValue("role")),
	)
	web.audit(r, "tokens.create", r.PostFormValue("name")+", "+r.PostFormValue("role"), err)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	// The token is shown on this answer only; it is not stored and a reload does not show it again.
	web.renderUsers(w, r, usersPage{NewToken: token, NewTokenName: record.Name}, http.StatusOK)
}

func (web *Web) tokenDeletePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		web.usersError(w, r, fmt.Errorf("%q is not a token id", r.PathValue("id")))
		return
	}
	web.audit(r, "tokens.delete", strconv.Itoa(id), nil)
	if err = web.arena.Database.DeleteApiToken(id); err != nil {
		handleWebErr(w, err)
		return
	}
	web.recheckConnections()
	usersDone(w, r, "Revoked the token.")
}
