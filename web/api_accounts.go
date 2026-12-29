// The API for whoever manages the field's accounts: accounts, their sign-ins, invites and the activity log.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/network"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (web *Web) apiAccountsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	users, err := web.arena.Database.GetAllUsers()
	if err != nil {
		writeAccountError(w, err)
		return
	}
	accounts := []*apiAccount{}
	for i := range users {
		accounts = append(accounts, describeAccount(&users[i]))
	}
	writeJson(w, http.StatusOK, map[string]any{"accounts": accounts})
}

func (web *Web) apiAccountCreateHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	var request struct {
		Username string             `json:"username"`
		Password string             `json:"password"`
		Name     string             `json:"name"`
		Role     model.Role         `json:"role"`
		Team     int                `json:"team"`
		Extra    []model.Permission `json:"extra"`
		Ends     string             `json:"ends"` // See endTime.
	}
	if !readApiJson(w, r, &request) {
		return
	}
	endsAt, err := fieldctl.EndTime(request.Ends, time.Now())
	if err != nil {
		writeAccountError(w, err)
		return
	}
	user := model.User{
		Username: strings.TrimSpace(request.Username), Name: request.Name, Role: request.Role, Team: request.Team,
		Extra: request.Extra, EndsAt: endsAt,
	}
	err = web.createAccount(r, &user, request.Password)
	web.audit(r, "accounts.create", fmt.Sprintf("%s, %s", request.Username, request.Role), err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusCreated, map[string]any{"account": describeAccount(&user)})
}

// createAccount makes an account for somebody else, once the field has an admin.
func (web *Web) createAccount(r *http.Request, user *model.User, password string) error {
	return web.addUser(user, password, func() error {
		if !web.mayManageAccounts(r) {
			return &accountError{http.StatusForbidden, "you may no longer manage accounts"}
		}
		users, err := web.arena.Database.GetAllUsers()
		if err != nil {
			return err
		}
		return checkAdminRemains(web.arena.EventSettings.AdminPassword, append(users, *user))
	})
}

// accountFromPath returns the account the path names, or answers the request itself if the sender may not manage
// accounts or there is no such account.
func (web *Web) accountFromPath(w http.ResponseWriter, r *http.Request) *model.User {
	if !web.userMayManageAccounts(w, r) {
		return nil
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "the account id must be a number")
		return nil
	}
	user, err := web.arena.Database.GetUserById(id)
	if err != nil {
		writeAccountError(w, err)
		return nil
	}
	if user == nil {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no account %d", id))
	}
	return user
}

func (web *Web) apiAccountPatchHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user == nil {
		return
	}
	var request struct {
		Name     *string             `json:"name"`
		Role     *model.Role         `json:"role"`
		Team     *int                `json:"team"`
		Extra    *[]model.Permission `json:"extra"`
		Withheld *[]model.Permission `json:"withheld"`
		// Single permissions to give or take away, whatever the role says: {"robot": false}.
		Permissions map[model.Permission]bool `json:"permissions"`
		Disabled    *bool                     `json:"disabled"`
		Pending     *bool                     `json:"pending"`
		Ends        *string                   `json:"ends"` // See endTime.
	}
	if !readApiJson(w, r, &request) {
		return
	}
	changed := *user
	if request.Name != nil {
		changed.Name = *request.Name
	}
	if request.Role != nil {
		changed.Role = *request.Role
	}
	if request.Team != nil {
		changed.Team = *request.Team
	}
	if request.Extra != nil {
		changed.Extra = *request.Extra
	}
	if request.Withheld != nil {
		changed.Withheld = *request.Withheld
	}
	if changed.Role == model.RoleAdmin && request.Withheld == nil {
		changed.Withheld = nil
	}
	for _, permission := range slices.Sorted(maps.Keys(request.Permissions)) {
		if err := changed.SetPermission(permission, request.Permissions[permission]); err != nil {
			writeAccountError(w, err)
			return
		}
	}
	if request.Disabled != nil {
		changed.Disabled = *request.Disabled
	}
	if request.Pending != nil {
		// An account is only ever approved; one that is not wanted is turned off or deleted.
		changed.Pending = changed.Pending && *request.Pending
	}
	if request.Ends != nil {
		var err error
		if changed.EndsAt, err = fieldctl.EndTime(*request.Ends, time.Now()); err != nil {
			writeAccountError(w, err)
			return
		}
	}
	who := web.requestIdentity(r)
	err := web.changeUser(user, &changed)
	web.auditFrom(r, who, "accounts.change", describeAccountChange(user, &changed), err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"account": describeAccount(&changed)})
}

// describeAccountChange says in words what changed in an account, for the activity log.
func describeAccountChange(before, after *model.User) string {
	changes := []string{}
	add := func(changed bool, format string, args ...any) {
		if changed {
			changes = append(changes, fmt.Sprintf(format, args...))
		}
	}
	add(before.Name != after.Name, "name %q", after.Name)
	add(before.Role != after.Role, "role %s, was %s", after.Role, before.Role)
	add(before.Team != after.Team, "team %d", after.Team)
	add(fmt.Sprint(before.Extra) != fmt.Sprint(after.Extra), "extra permissions %v", after.Extra)
	add(fmt.Sprint(before.Withheld) != fmt.Sprint(after.Withheld), "taken away %v", after.Withheld)
	add(before.Pending && !after.Pending, "approved")
	add(!before.Disabled && after.Disabled, "turned off")
	add(before.Disabled && !after.Disabled, "turned on")
	add(!before.EndsAt.Equal(after.EndsAt), "%s", describeEnd(after.EndsAt))
	return before.Username + ": " + strings.Join(changes, "; ")
}

func (web *Web) apiAccountDeleteHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user == nil {
		return
	}
	who := web.requestIdentity(r)
	err := web.deleteUser(user)
	web.auditFrom(r, who, "accounts.delete", user.Username, err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiAccountPasswordHandler gives an account a new password, for somebody who forgot theirs.
func (web *Web) apiAccountPasswordHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user == nil {
		return
	}
	var request struct {
		Password string `json:"password"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	who := web.requestIdentity(r)
	err := web.setUserPassword(user.Id, request.Password, 0)
	web.auditFrom(r, who, "accounts.reset_password", user.Username, err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (web *Web) apiAccountSessionsHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user == nil {
		return
	}
	current := 0
	if who := web.requestIdentity(r); who != nil && who.session != nil {
		current = who.session.Id
	}
	sessions, err := web.sessionsOf(user.Username, current)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (web *Web) apiAccountSessionDeleteHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user != nil {
		web.endSession(w, r, user.Username, r.PathValue("session"))
	}
}

// endSession signs an account out on one device and answers the request.
func (web *Web) endSession(w http.ResponseWriter, r *http.Request, username, idText string) {
	id, err := strconv.Atoi(idText)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "the sign-in's id must be a number")
		return
	}
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		writeAccountError(w, err)
		return
	}
	for _, session := range sessions {
		if session.Id == id && strings.EqualFold(session.Username, username) {
			web.audit(r, "accounts.sign_out", username+", "+session.Device, nil)
			if err = web.arena.Database.DeleteUserSession(id); err != nil {
				writeAccountError(w, err)
				return
			}
			web.recheckConnections()
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	writeJsonError(w, http.StatusNotFound, "that sign-in is no longer there")
}

func (web *Web) apiInvitesHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	invites, err := web.arena.Database.GetOpenInvites()
	if err != nil {
		writeAccountError(w, err)
		return
	}
	list := []apiInvite{}
	for i := range invites {
		list = append(list, describeInvite(&invites[i]))
	}
	writeJson(w, http.StatusOK, map[string]any{"invites": list})
}

func (web *Web) apiInviteCreateHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	var request struct {
		Role    model.Role         `json:"role"`
		Team    int                `json:"team"`
		Extra   []model.Permission `json:"extra"`
		Name    string             `json:"name"`
		MaxUses int                `json:"maxUses"`
		Hours   int                `json:"hours"`
		Ends    string             `json:"ends"` // When the accounts made with it stop. See endTime.
	}
	if !readApiJson(w, r, &request) {
		return
	}
	invite := model.Invite{
		Role: request.Role, Team: request.Team, Extra: request.Extra, Name: strings.TrimSpace(request.Name),
		MaxUses: request.MaxUses,
	}
	var err error
	if invite.EndsAt, err = fieldctl.EndTime(request.Ends, time.Now()); err != nil {
		writeAccountError(w, err)
		return
	}
	code, err := web.createInvite(r, &invite, request.Hours)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusCreated, map[string]any{
		"invite": describeInvite(&invite), "code": code, "link": web.joinLink(r, "code", code),
	})
}

// createInvite stores an invite, for one person and a day unless it says otherwise, and returns its code.
func (web *Web) createInvite(r *http.Request, invite *model.Invite, hours int) (string, error) {
	if !web.hasLogin() {
		return "", &accountError{http.StatusConflict, "make the field's first account before inviting others"}
	}
	if hours == 0 {
		hours = 24
	}
	if hours < 1 || hours > model.MaxInviteHours {
		return "", fmt.Errorf("an invite lasts 1 to %d hours", model.MaxInviteHours)
	}
	if invite.MaxUses == 0 {
		invite.MaxUses = 1
	}
	invite.CreatedAt = time.Now()
	invite.ExpiresAt = invite.CreatedAt.Add(time.Duration(hours) * time.Hour)
	if !invite.EndsAt.IsZero() && invite.EndsAt.Before(invite.ExpiresAt) {
		invite.ExpiresAt = invite.EndsAt
	}
	if who := web.requestIdentity(r); who != nil {
		invite.CreatedBy = who.Name
	}
	code, err := web.arena.Database.CreateInvite(invite)
	web.audit(r, "invites.create", fmt.Sprintf("%s, for %d, %s", invite.Role, invite.MaxUses, describeEnd(invite.EndsAt)), err)
	return code, err
}

func (web *Web) apiInviteDeleteHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "the invite's id must be a number")
		return
	}
	err = web.arena.Database.DeleteInvite(id)
	web.audit(r, "invites.delete", strconv.Itoa(id), err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiAuditHandler lists the activity log, newest first.
func (web *Web) apiAuditHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	limit, before := 100, 0
	var err error
	if value := r.URL.Query().Get("limit"); value != "" {
		if limit, err = strconv.Atoi(value); err != nil || limit < 1 || limit > 500 {
			writeJsonError(w, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
	}
	if value := r.URL.Query().Get("before"); value != "" {
		if before, err = strconv.Atoi(value); err != nil || before < 0 {
			writeJsonError(w, http.StatusBadRequest, "before must be the id of an entry")
			return
		}
	}
	entries, err := web.arena.Database.GetAuditEntries(before, limit)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	type auditEntry struct {
		Id      int        `json:"id"`
		At      time.Time  `json:"at"`
		Who     string     `json:"who"`
		Role    model.Role `json:"role"`
		Device  string     `json:"device"`
		Address string     `json:"address"`
		Action  string     `json:"action"`
		Detail  string     `json:"detail"`
		Ok      bool       `json:"ok"`
	}
	list := []auditEntry{}
	for _, entry := range entries {
		list = append(list, auditEntry{
			Id: entry.Id, At: entry.At.UTC(), Who: entry.Who, Role: entry.Role, Device: entry.Device,
			Address: entry.Address, Action: entry.Action, Detail: entry.Detail, Ok: entry.Ok,
		})
	}
	writeJson(w, http.StatusOK, map[string]any{"entries": list})
}

// fieldHost is the host and port phones reach this FMS at: what the request used, or this computer's address on the
// field when it was made here.
func fieldHost(r *http.Request) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, ""
	}
	if host == "" || host == "localhost" || isLoopback(strings.Trim(host, "[]")) {
		host = lanAddress()
	} else if strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
		// Some access points do not let phones ask for such a name, so they get the address it led to.
		if address, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && address.IP.To4() != nil &&
			address.IP.IsPrivate() {
			host = address.IP.String()
		}
	}
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort(host, port)
}

// lanAddress is this computer's address on the field's network, or its first private one if it has not got that.
func lanAddress() string {
	first := ""
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		ipNet, ok := address.(*net.IPNet)
		if !ok || ipNet.IP.To4() == nil || !ipNet.IP.IsPrivate() {
			continue
		}
		if ipNet.IP.String() == network.ServerIpAddress {
			return network.ServerIpAddress
		}
		if first == "" {
			first = ipNet.IP.String()
		}
	}
	if first == "" {
		return network.ServerIpAddress
	}
	return first
}

// joinLink is what a phone scans to add this field to the app, and with a code to make an account on it: "code" is an
// invite's and "setup" the one for the first account.
func (web *Web) joinLink(r *http.Request, codeName, code string) string {
	info := web.fieldInfo()
	values := url.Values{"host": {fieldHost(r)}, "field": {info.FieldId}, "name": {info.Name}}
	if code != "" {
		values.Set(codeName, code)
	}
	if hash := web.certificateHash(); hash != "" {
		values.Set("cert", hash)
	}
	// %20 rather than +, which not every phone reads as a space.
	return "galaxia://join?" + strings.ReplaceAll(values.Encode(), "+", "%20")
}
