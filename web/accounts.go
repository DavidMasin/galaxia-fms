// Accounts: who may manage them, checking a password, making the first one, and closing what somebody has open once
// they may no longer have it. The page is in setup_users.go and the API in api_auth.go and api_accounts.go.

package web

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/network"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// How many passwords are hashed at once. Hashing is slow on purpose, and the field needs the computer too.
	passwordChecksAtOnce = 2
	// How long a login waits for its turn to be checked.
	passwordCheckWait = 10 * time.Second
	fieldAppTokenName = "field app"
	// Where the field app's token was at first, beside the database.
	oldFieldAppTokenFile = "field-app.token"
)

var passwordChecks = make(chan struct{}, passwordChecksAtOnce)

// unknownUserHash is what the password given for a name there is no account of is checked against, so that the
// answer takes as long as for a wrong password.
var unknownUserHash = sync.OnceValue(func() string {
	hash, _ := model.HashPassword("no account has this name")
	return hash
})

// accountError is why a login or a change to an account was refused, with the status the API gives it.
type accountError struct {
	status  int
	message string
}

func (e *accountError) Error() string { return e.message }

var (
	errWrongLogin = &accountError{http.StatusUnauthorized, "Invalid login credentials."}
	errTooMany    = &accountError{
		http.StatusTooManyRequests, "Too many failed logins from this address. Wait a minute, then try again.",
	}
	errAccountTooMany = &accountError{
		http.StatusTooManyRequests, "Too many failed logins for this account. Wait half a minute, then try again.",
	}
	errPasswordBusy = &accountError{http.StatusServiceUnavailable, "The field is busy. Try again in a moment."}
)

// writeAccountError answers the API with an error of a login or an account.
func writeAccountError(w http.ResponseWriter, err error) {
	var refused *accountError
	switch {
	case errors.As(err, &refused):
		writeJsonError(w, refused.status, refused.message)
	case errors.Is(err, model.ErrRecordNotFound):
		writeJsonError(w, http.StatusNotFound, "that is no longer there")
	default:
		writeJsonError(w, http.StatusBadRequest, err.Error())
	}
}

// withPasswordCheck runs fn, which hashes a password, without the arena's lock and with at most a few others.
func (web *Web) withPasswordCheck(fn func()) bool {
	done := false
	web.arena.Unlocked(func() {
		select {
		case passwordChecks <- struct{}{}:
		case <-time.After(passwordCheckWait):
			return
		}
		defer func() { <-passwordChecks }()
		fn()
		done = true
	})
	return done
}

// hashPassword hashes a new password without the arena's lock: the hash is slow to work out on purpose.
func (web *Web) hashPassword(password string) (hash string, err error) {
	if !web.withPasswordCheck(func() { hash, err = model.HashPassword(password) }) {
		return "", errPasswordBusy
	}
	return
}

// checkLogin returns the login to keep in the session, if the password is right: "admin" with the admin password
// from the settings, or a user's name with that user's password. Failures count against the address and the account.
func (web *Web) checkLogin(r *http.Request, username, password string) (string, error) {
	address := web.requestAddress(r)
	username = strings.TrimSpace(username)
	if web.logins.blocked(address, time.Now()) {
		return "", errTooMany
	}
	if web.logins.accountBlocked(username, address, time.Now()) {
		return "", errAccountTooMany
	}
	login, err := web.checkAuthPassword(username, password)
	if errors.Is(err, errWrongLogin) {
		web.logins.failed(address, username, time.Now())
	} else if err == nil {
		web.logins.succeeded(address, login)
	}
	return login, err
}

func (web *Web) checkAuthPassword(username, password string) (string, error) {
	adminPassword := web.arena.EventSettings.AdminPassword
	if strings.EqualFold(username, model.AdminUsername) && adminPassword != "" &&
		subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) == 1 {
		return model.AdminUsername, nil
	}
	user, err := web.arena.Database.GetUserByUsername(username)
	if err != nil {
		return "", err
	}
	var matches bool
	if !web.withPasswordCheck(func() {
		hash := unknownUserHash()
		if user != nil {
			hash = user.PasswordHash
		}
		matches = model.CheckPassword(hash, password)
	}) {
		return "", errPasswordBusy
	}
	if user == nil || !matches {
		return "", errWrongLogin
	}
	// The account is read again: the arena was let go while the password was checked.
	current, err := web.arena.Database.GetUserById(user.Id)
	if err != nil {
		return "", err
	}
	switch {
	case current == nil || current.PasswordHash != user.PasswordHash:
		return "", errWrongLogin
	case current.Pending:
		return "", &accountError{
			http.StatusForbidden, "This account is waiting for an admin of the field to approve it.",
		}
	case current.Disabled:
		return "", &accountError{http.StatusForbidden, "This account is turned off. Ask an admin of the field."}
	case !current.Active():
		return "", &accountError{
			http.StatusForbidden, "This account was for a time that is over. Ask an admin of the field.",
		}
	}
	return current.Username, nil
}

const (
	// The field app's own sign-in page asks from this computer on behalf of a phone, and says which.
	deviceAddressHeader = "X-Galaxia-Device"
	fieldTokenHeader    = "X-Galaxia-Field-Token"
)

// requestAddress is the address of the device a request is for: where it came from, or, when a program on this
// computer with an admin's API token passes it on, the device that program names.
func (web *Web) requestAddress(r *http.Request) string {
	address := clientAddress(r)
	device := net.ParseIP(strings.TrimSpace(r.Header.Get(deviceAddressHeader)))
	if device == nil || !isLoopback(address) {
		return address
	}
	token, err := web.arena.Database.GetApiTokenByToken(r.Header.Get(fieldTokenHeader))
	if err != nil || token == nil || token.Role != model.RoleAdmin {
		return address
	}
	return device.String()
}

// isFieldComputer reports whether the request was made on this computer itself, by its own browser or a program on
// it, and to an address only this computer has: a page of some other site says so. A tunnel or proxy on this computer
// also asks from here, but for another name or port, or says that it passes something on; one that hides all of that
// cannot be told apart, which docs/accounts.md warns about.
func isFieldComputer(r *http.Request) bool {
	if !isLoopback(clientAddress(r)) || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" ||
		r.Header.Get("X-Real-Ip") != "" || r.Header.Get(deviceAddressHeader) != "" {
		return false
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, "80"
	}
	listening, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	if _, ownPort, err := net.SplitHostPort(listening.String()); err != nil || port != ownPort {
		return false
	}
	return (host == "localhost" || isLoopback(strings.Trim(host, "[]"))) && isSameOrigin(r)
}

// isSameOrigin reports whether the request does not come from another site's page.
func isSameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host == r.Host
}

// crossSiteGuard refuses changes that another site's page asks for. A sign-in's cookie does not come along with those,
// but a computer known by its address, or a field whose pages are open, needs none: any page open on such a computer
// could start a match. What brings a token of its own cannot be such a page's doing.
func crossSiteGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if safe || r.Header.Get("Authorization") != "" || isStopOrInput(r.URL.Path) || isSameOrigin(r) {
			next.ServeHTTP(w, r)
			return
		}
		log.Printf("Refused %s %s: a page of %q asked for it", r.Method, r.URL.Path, r.Header.Get("Origin"))
		writeJsonError(w, http.StatusForbidden, "requests from other sites' pages are refused")
	})
}

// hostGuard refuses pages of a website whose name was made to lead to this computer (DNS rebinding): to the browser they
// are the FMS's own, so crossSiteGuard cannot tell. Such a page can send any header, so only a token that the field gave out
// speaks for a request.
func (web *Web) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		device := r.URL.Path == "/api/v1/devices/ws" || strings.HasPrefix(r.URL.Path, "/api/v1/devices/") &&
			strings.HasSuffix(r.URL.Path, "/out")
		if !network.IsWebsiteName(r.Host) || device || isStopOrInput(r.URL.Path) || web.bringsToken(r) {
			next.ServeHTTP(w, r)
			return
		}
		log.Printf("Refused %s %s: %q is not a name of this field", r.Method, r.URL.Path, r.Host)
		writeJsonError(w, http.StatusMisdirectedRequest, "open Galaxia by its address, such as http://10.0.100.5:8080, or "+
			"as galaxiafms.local: "+r.Host+" is not a name of this field")
	})
}

// bringsToken reports whether a request has a token of this field: a program's, or the app's sign-in. A cookie or the
// address does not count, as a browser brings those along by itself.
func (web *Web) bringsToken(r *http.Request) (known bool) {
	if _, ok := bearerToken(r); ok {
		web.arena.Do(func() { known = web.requestIdentity(r) != nil })
	}
	return known
}

// isStopOrInput reports whether a path stops a robot or is a field device's own, such as a stop button made as a web
// page: nothing may stand in the way of those. Every device's input passes, since each brings a token of its own.
func isStopOrInput(path string) bool {
	device, ok := strings.CutPrefix(path, "/api/v1/devices/")
	return path == "/api/v1/stop" || ok && (strings.HasSuffix(device, "/manifest") || strings.Contains(device, "/in/"))
}

// mayManageAccounts reports whether the request may manage the accounts and what gives access as they do: an account
// with that permission, or, while the FMS's pages are open to everybody, whoever is at the field's own computer. The
// rest of the network could otherwise make itself an admin on a field that has no accounts yet or leaves its pages
// open. A computer that is let in by its address never may, whatever its role: an address is easily taken, and an
// account made from it would stay.
func (web *Web) mayManageAccounts(r *http.Request) bool {
	who := web.requestIdentity(r)
	if who != nil && who.can(model.PermAccounts) && !who.byAddress {
		return true
	}
	return !isAppRequest(r) && !web.authEnabled() && isFieldComputer(r)
}

// userMayManageAccounts lets the request through if it may manage accounts, and otherwise answers it.
func (web *Web) userMayManageAccounts(w http.ResponseWriter, r *http.Request) bool {
	if web.mayManageAccounts(r) {
		return true
	}
	who := web.requestIdentity(r)
	if who != nil && who.byAddress && who.can(model.PermAccounts) {
		who = nil // Its address is not enough here; a login would be.
	}
	if who == nil && !web.hasLogin() {
		message := "only the field's own computer can do this until the field has an account: open " +
			"http://localhost:8080/setup/users on it"
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJsonError(w, http.StatusForbidden, message)
		} else {
			http.Error(w, strings.ToUpper(message[:1])+message[1:]+".", http.StatusForbidden)
		}
		return false
	}
	web.refuse(w, r, who, model.PermAccounts)
	return false
}

// hasLogin reports whether there is anything to log in with.
func (web *Web) hasLogin() bool {
	if web.arena.EventSettings.AdminPassword != "" {
		return true
	}
	users, err := web.arena.Database.GetAllUsers()
	return err != nil || len(users) > 0
}

// checkAdminRemains refuses a change that would leave logins needed with nobody able to log in as an admin: no admin
// password in the settings and, among the users the change would leave, no admin.
func checkAdminRemains(adminPassword string, users []model.User) error {
	if adminPassword != "" || len(users) == 0 {
		return nil
	}
	for _, user := range users {
		if user.Role == model.RoleAdmin && user.Active() {
			return nil
		}
	}
	return &accountError{
		http.StatusConflict,
		"nobody could log in as an admin afterwards: there is no admin password in the settings, so keep at least " +
			"one user with the admin role",
	}
}

// checkAdminRemainsAfter is checkAdminRemains for one account's change: to changed, or gone if that is nil.
func (web *Web) checkAdminRemainsAfter(user *model.User, changed *model.User) error {
	users, err := web.otherUsers(user, changed)
	if err != nil {
		return err
	}
	return checkAdminRemains(web.arena.EventSettings.AdminPassword, users)
}

// changeUser stores a change to an account. An account that is turned off or whose role changes loses what it has
// open at once; its sign-ins stay, unless it is turned off.
func (web *Web) changeUser(user *model.User, changed *model.User) error {
	if err := model.CheckAccess(changed.Role, changed.Team, changed.Extra); err != nil {
		return err
	}
	if err := model.CheckWithheld(changed.Role, changed.Withheld); err != nil {
		return err
	}
	if err := model.CheckEnd(changed.Role, changed.EndsAt); err != nil {
		return err
	}
	if err := web.checkAdminRemainsAfter(user, changed); err != nil {
		return err
	}
	if err := web.arena.Database.UpdateUser(changed); err != nil {
		return err
	}
	if changed.Disabled {
		if err := web.arena.Database.DeleteUserSessionsOf(changed.Username); err != nil {
			return err
		}
	}
	web.recheckConnections()
	return nil
}

// deleteUser removes an account.
func (web *Web) deleteUser(user *model.User) error {
	if err := web.checkAdminRemainsAfter(user, nil); err != nil {
		return err
	}
	if err := web.arena.Database.DeleteUser(user.Id); err != nil {
		return err
	}
	web.recheckConnections()
	return nil
}

// setUserPassword replaces an account's password and signs it out everywhere but on the sign-in to keep, if any.
func (web *Web) setUserPassword(id int, password string, keep int) error {
	hash, err := web.hashPassword(password)
	if err != nil {
		return err
	}
	// The user is read again: the arena was let go while the password was hashed.
	user, err := web.arena.Database.GetUserById(id)
	if err != nil {
		return err
	}
	if user == nil {
		return &accountError{http.StatusNotFound, "that user is no longer there"}
	}
	user.PasswordHash = hash
	if err = web.arena.Database.UpdateUser(user); err != nil {
		return err
	}
	if err = web.arena.Database.DeleteOtherUserSessionsOf(user.Username, keep); err != nil {
		return err
	}
	web.recheckConnections()
	return nil
}

// addUser makes an account with a password. allow is asked again once the password is hashed, as the arena was let
// go for it.
func (web *Web) addUser(user *model.User, password string, allow func() error) error {
	if err := web.arena.Database.CheckNewUser(user.Username, user.Role); err != nil {
		return err
	}
	if err := model.CheckAccess(user.Role, user.Team, user.Extra); err != nil {
		return err
	}
	if err := model.CheckEnd(user.Role, user.EndsAt); err != nil {
		return err
	}
	if err := allow(); err != nil {
		return err
	}
	hash, err := web.hashPassword(password)
	if err != nil {
		return err
	}
	if err = allow(); err != nil {
		return err
	}
	user.PasswordHash, user.CreatedAt = hash, time.Now()
	return web.arena.Database.AddUser(user)
}

// setUpAccess is what follows the first account: the field's name, and whether the FMS's own pages now need a login.
// What only shows the event stays open, so that displays, cameras and overlays carry on without an account.
func (web *Web) setUpAccess(name string, pagesOpen bool) error {
	info := web.fieldInfo()
	if strings.TrimSpace(name) != "" {
		info.Name = name
	}
	info.PagesOpen, info.OpenReading = pagesOpen, true
	if err := web.arena.Database.UpdateFieldInfo(info); err != nil {
		return err
	}
	if !pagesOpen {
		web.giveFieldAppToken()
	}
	web.recheckConnections()
	return nil
}

// giveFieldAppToken leaves an API token for the field app in this user's own folder, so that it keeps working once the
// FMS's pages need a login. It is not beside the database, as that folder may be shared on the network.
func (web *Web) giveFieldAppToken() {
	folder := filepath.Dir(web.arena.Database.Path)
	web.withdrawOldFieldAppToken(filepath.Join(folder, oldFieldAppTokenFile))
	path, err := secrets.FieldAppTokenPath(folder)
	if err != nil {
		log.Printf("There is no place to leave the field app an API token, so give it one in its Setup: %v", err)
		return
	}
	if data, err := os.ReadFile(path); err == nil {
		if record, err := web.arena.Database.GetApiTokenByToken(strings.TrimSpace(string(data))); err == nil &&
			record != nil && record.Role == model.RoleAdmin {
			return
		}
	}
	record, token, err := web.arena.Database.CreateApiToken(fieldAppTokenName, model.RoleAdmin)
	if err != nil {
		log.Printf("Failed to make an API token for the field app: %v", err)
		return
	}
	if err = secrets.Write(path, []byte(token+"\n")); err != nil {
		log.Printf("Failed to leave the field app its API token: %v", err)
		_ = web.arena.Database.DeleteApiToken(record.Id)
	}
}

// withdrawOldFieldAppToken revokes the token that builds from before 2026-12-27 left beside the database.
func (web *Web) withdrawOldFieldAppToken(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	record, err := web.arena.Database.GetApiTokenByToken(strings.TrimSpace(string(data)))
	if err == nil && record != nil && record.Name == fieldAppTokenName {
		err = web.arena.Database.DeleteApiToken(record.Id)
	}
	if err == nil {
		err = os.Remove(path)
	}
	if err != nil {
		log.Printf("Failed to withdraw the field app's old API token in %s: %v", path, err)
	}
}

// renewFieldAppToken gives the field app its token at the start of the FMS, for a field whose folder was moved to
// another place or computer since its accounts were made.
func (web *Web) renewFieldAppToken() {
	web.arena.Do(func() {
		if users, err := web.arena.Database.GetAllUsers(); err == nil && len(users) > 0 && web.authEnabled() {
			web.giveFieldAppToken()
		}
	})
}

// keepAccounts puts the field's accounts and its record into a database about to be restored. The admin password goes
// with the accounts, being one of them; a field without any login takes what the backup has.
func (web *Web) keepAccounts(restored *model.Database) error {
	if err := web.arena.Database.CarryAccountsTo(restored); err != nil {
		return err
	}
	if !web.hasLogin() {
		return nil
	}
	settings, err := restored.GetEventSettings()
	if err != nil {
		return err
	}
	settings.AdminPassword = web.arena.EventSettings.AdminPassword
	return restored.UpdateEventSettings(settings)
}

// checkNoMatch refuses a change that would log people out while a match is on.
func (web *Web) checkNoMatch() error {
	if web.arena.MatchState == field.Countdown || web.arena.MatchState == field.InMatch {
		return &accountError{http.StatusConflict, "a match is running: wait for it to end"}
	}
	return nil
}

// openConnection is a websocket or a stream that stays open after its request was let through.
type openConnection struct {
	r      *http.Request
	access string
	close  func()
	ended  bool
}

// openConnections are the connections to look at again when somebody's access changes.
type openConnections struct {
	mutex sync.Mutex
	byKey map[any]*openConnection
}

// accessOf describes what the request may do, so that a change can be seen.
func (web *Web) accessOf(r *http.Request) string {
	access := fmt.Sprintf("%t %t", web.authEnabled(), web.fieldInfo().OpenReading)
	if who := web.requestIdentity(r); who != nil {
		access += fmt.Sprintf(" %q %s %v %d", who.Name, who.Role, who.Permissions, who.team())
	}
	return access
}

// trackConnection remembers a connection that stays open. The arena's lock is held.
func (web *Web) trackConnection(key any, r *http.Request, closeConnection func()) {
	connection := &openConnection{r: r, access: web.accessOf(r), close: closeConnection}
	web.connections.mutex.Lock()
	defer web.connections.mutex.Unlock()
	if web.connections.byKey == nil {
		web.connections.byKey = map[any]*openConnection{}
	}
	web.connections.byKey[key] = connection
}

func (web *Web) forgetConnection(key any) {
	web.connections.mutex.Lock()
	defer web.connections.mutex.Unlock()
	delete(web.connections.byKey, key)
}

// connectionEnded reports whether the connection has been closed because its access changed: a command read from it
// just before must not be carried out.
func (web *Web) connectionEnded(key any) bool {
	web.connections.mutex.Lock()
	defer web.connections.mutex.Unlock()
	connection := web.connections.byKey[key]
	return connection != nil && connection.ended
}

// connectionStands reports whether a connection's sender may still do what they could when it was opened, and closes it
// if not. The arena's lock is held.
func (web *Web) connectionStands(key any) bool {
	web.connections.mutex.Lock()
	connection := web.connections.byKey[key]
	web.connections.mutex.Unlock()
	if connection == nil || web.accessOf(connection.r) == connection.access {
		return true
	}
	web.endConnection(connection)
	return false
}

func (web *Web) endConnection(connection *openConnection) {
	web.connections.mutex.Lock()
	connection.ended = true
	web.connections.mutex.Unlock()
	// Closing may wait for a message being sent to a slow client; the arena does not wait with it.
	go connection.close()
}

// recheckConnections closes every open connection whose sender may now do something else than when it was opened. The
// page or app connects again and is told what it may do. It is called with the arena's lock held, after every change
// to accounts, sign-ins and the settings about them.
func (web *Web) recheckConnections() {
	web.connections.mutex.Lock()
	connections := make([]*openConnection, 0, len(web.connections.byKey))
	for _, connection := range web.connections.byKey {
		connections = append(connections, connection)
	}
	web.connections.mutex.Unlock()
	for _, connection := range connections {
		if web.accessOf(connection.r) == connection.access {
			continue
		}
		web.endConnection(connection)
	}
}

// auditNote is what a request's handler has told the activity log.
type auditNote struct{ done bool }

type auditNoteKey struct{}

// withAuditNote lets the activity log see whether the handler wrote to it itself.
func withAuditNote(ctx context.Context) (context.Context, *auditNote) {
	note := &auditNote{}
	return context.WithValue(ctx, auditNoteKey{}, note), note
}

// audit writes to the activity log who did what: action is a short name such as "devices.approve", detail says to
// what, and err is why it was not done, or nil. The arena's lock is held.
func (web *Web) audit(r *http.Request, action, detail string, err error) {
	web.auditFrom(r, web.requestIdentity(r), action, detail, err)
}

// auditFrom is audit for what may have ended the sender's own sign-in: who is asked for before it.
func (web *Web) auditFrom(r *http.Request, who *identity, action, detail string, err error) {
	name := ""
	if who != nil {
		name = who.Name
	} else if isFieldComputer(r) {
		name = "the field's computer"
	}
	web.auditAs(r, name, who, action, detail, err)
}

func (web *Web) auditAs(r *http.Request, name string, who *identity, action, detail string, err error) {
	if note, ok := r.Context().Value(auditNoteKey{}).(*auditNote); ok {
		note.done = true
	}
	entry := model.AuditEntry{
		At: time.Now(), Who: name, Address: web.requestAddress(r), Action: action, Detail: detail, Ok: err == nil,
	}
	if who != nil {
		entry.Role = who.Role
		if who.session != nil {
			entry.Device = who.session.Device
		}
	}
	if err != nil {
		entry.Detail = strings.TrimSpace(entry.Detail + " (" + err.Error() + ")")
	}
	if err := web.arena.Database.AddAuditEntry(&entry); err != nil {
		log.Printf("Failed to write to the activity log: %v", err)
	}
}

// auditCommand writes a command of a page's websocket to the activity log as it is asked for. Scoring is left out:
// the score keeps a log of its own.
func (web *Web) auditCommand(r *http.Request, page, command string, data any) {
	if command == "score" || command == "undo" || command == "foul" {
		return
	}
	detail := ""
	if data != nil {
		detail = fmt.Sprintf("%v", data)
	}
	web.audit(r, page+"."+command, detail, nil)
}
