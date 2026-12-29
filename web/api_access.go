// Who can reach what, in one answer: the people from this FMS's accounts, and the computers, phones and devices from
// the field app on the same computer (fieldctl/accessoverview.go). The page is in setup_access.go. Nothing is stored
// here: a person is changed through /api/v1/accounts and a device is passed on to the field app.

package web

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// How long after somebody's last request a device still shows as theirs.
	deviceInUse = 15 * time.Minute
	// An account nobody used for this long is worth a look.
	accountForgotten = 90 * 24 * time.Hour
)

// apiAccessPerson is an account with what decides its permissions, so that a page can show which ones are the role's.
type apiAccessPerson struct {
	*apiAccount
	RolePermissions []model.Permission `json:"rolePermissions"`
	// The devices the person is signed in on.
	Devices []string `json:"devices"`
	// All of it in words.
	Can string `json:"can"`
}

// apiAccessProgram is an API token: a program that is let in without a person.
type apiAccessProgram struct {
	Id         int        `json:"id"`
	Name       string     `json:"name"`
	Role       model.Role `json:"role"`
	RoleName   string     `json:"roleName"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// apiAccessNote is something about who may do what that is worth a look.
type apiAccessNote struct {
	Text string `json:"text"`
	// The page to change it on, or "" for this one.
	Link string `json:"link"`
}

type apiAccess struct {
	// The FMS's pages ask for a login, and whether watching is open without one.
	SignInRequired bool `json:"signInRequired"`
	OpenReading    bool `json:"openReading"`
	// The address of whoever asks, to find their own device in the list.
	Address string `json:"address"`
	// What this computer's clock shows. Whatever is given for a time ends by it, and without internet it may be wrong.
	Clock string `json:"clock"`
	// The permissions worth a column, in order.
	Columns  []model.PermissionInfo `json:"columns"`
	People   []apiAccessPerson      `json:"people"`
	Programs []apiAccessProgram     `json:"programs"`
	Notes    []apiAccessNote        `json:"notes"`
	// Why the devices are missing, or "".
	DevicesError string `json:"devicesError"`
	// The devices, or null while the field app does not answer.
	Network *fieldctl.AccessOverview `json:"network"`
}

// accessColumns are the permissions the page shows as columns: what decides over other people, the field and the robot.
// The rest is one press away.
var accessColumns = []model.Permission{
	model.PermRunMatches, model.PermScore, model.PermDevices, model.PermFieldMode, model.PermRobot, model.PermRobotCode,
	model.PermLetIn, model.PermSettings, model.PermAccounts,
}

func (web *Web) addAccessRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/access", web.setupAccessHandler)
	// Without the arena's lock while the field app is asked, which asks the FMS things itself meanwhile.
	mux.HandleUnlocked("GET /api/v1/access", web.apiAccessHandler)
	mux.HandleUnlocked("PATCH /api/v1/access/devices/{mac}", web.apiAccessDeviceHandler)
	mux.HandleUnlocked("POST /api/v1/access/robot", web.apiAccessRobotHandler)
	mux.HandleUnlocked("POST /api/v1/access/asking/{key}", web.apiAccessAskingHandler)
	mux.HandleUnlocked("POST /api/v1/access/try", web.apiAccessTryHandler)
	web.addComputerRoutes(mux)
}

func (web *Web) apiAccessHandler(w http.ResponseWriter, r *http.Request) {
	if !web.lockedPart(w, func(w http.ResponseWriter) bool { return web.userMayManageAccounts(w, r) }) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	overview := &fieldctl.AccessOverview{}
	path := "/api/access/overview"
	if r.URL.Query().Get("robot") != "" {
		path += "?robot=1"
	}
	fieldAppError := askFieldApp(ctx, "GET", path, nil, overview)
	if fieldAppError != nil {
		overview = nil
	}
	web.answerAccess(w, r, overview, fieldAppError)
}

// answerAccess puts the people beside the devices.
func (web *Web) answerAccess(
	w http.ResponseWriter, r *http.Request, overview *fieldctl.AccessOverview, fieldAppError error,
) {
	web.lockedPart(w, func(w http.ResponseWriter) bool {
		answer, err := web.accessView(r, overview)
		if err != nil {
			writeAccountError(w, err)
			return false
		}
		if fieldAppError != nil {
			answer.DevicesError = fieldAppError.Error()
		}
		writeJson(w, http.StatusOK, answer)
		return true
	})
}

func (web *Web) accessView(r *http.Request, overview *fieldctl.AccessOverview) (*apiAccess, error) {
	database := web.arena.Database
	view := &apiAccess{
		SignInRequired: web.authEnabled(), OpenReading: web.fieldInfo().OpenReading, Address: web.requestAddress(r),
		Clock: time.Now().Format("January 2, 15:04"), People: []apiAccessPerson{}, Programs: []apiAccessProgram{}, Network: overview,
	}
	for _, permission := range model.Permissions {
		for _, column := range accessColumns {
			if permission.Id == column {
				view.Columns = append(view.Columns, permission)
			}
		}
	}
	users, err := database.GetAllUsers()
	if err != nil {
		return nil, err
	}
	for i := range users {
		person := apiAccessPerson{
			apiAccount: describeAccount(&users[i]), RolePermissions: users[i].Role.Info().Permissions,
			Devices: []string{}, Can: personCan(&users[i], view.SignInRequired, time.Now()),
		}
		sessions, err := web.sessionsOf(users[i].Username, 0)
		if err != nil {
			return nil, err
		}
		for _, session := range sessions {
			person.Devices = append(person.Devices, session.Device)
		}
		view.People = append(view.People, person)
	}
	tokens, err := database.GetAllApiTokens()
	if err != nil {
		return nil, err
	}
	for _, token := range tokens {
		view.Programs = append(view.Programs, apiAccessProgram{
			Id: token.Id, Name: token.Name, Role: token.Role, RoleName: token.Role.Info().Name,
			LastUsedAt: timeOrNil(token.LastUsedAt),
		})
	}
	if overview != nil {
		if err = web.namePeopleOnDevices(overview); err != nil {
			return nil, err
		}
	}
	view.Notes = accessNotes(view, time.Now())
	return view, nil
}

// namePeopleOnDevices says who used Galaxia on a device lately, where the field app does not know: it only does while
// signing in on the field's network is switched on.
func (web *Web) namePeopleOnDevices(overview *fieldctl.AccessOverview) error {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		return err
	}
	names, newest := map[string]string{}, map[string]time.Time{}
	for _, session := range sessions {
		if time.Since(session.LastSeenAt) > deviceInUse || !session.LastSeenAt.After(newest[session.Address]) {
			continue
		}
		name := session.Username
		if user, err := web.arena.Database.GetUserByUsername(name); err == nil && user != nil {
			name = user.DisplayName()
		}
		names[session.Address], newest[session.Address] = name, session.LastSeenAt
	}
	for i := range overview.Devices {
		device := &overview.Devices[i]
		if device.Person == "" && !device.WifiOnly && device.Ip != "" {
			device.Person = names[device.Ip]
		}
	}
	return nil
}

// accessNotes finds what somebody who cares about access would want to know without reading the whole list.
func accessNotes(view *apiAccess, now time.Time) []apiAccessNote {
	notes := []apiAccessNote{}
	note := func(link, format string, args ...any) {
		notes = append(notes, apiAccessNote{Text: fmt.Sprintf(format, args...), Link: link})
	}
	const accounts = "/setup/users"
	if !view.SignInRequired {
		note(accounts, "Galaxia's pages ask nobody to sign in, so everybody on the field's network can change "+
			"everything.")
	}
	for _, person := range view.People {
		switch {
		case person.Pending:
			note(accounts, "%s asked for an account and waits for your answer.", person.Name)
		case person.Disabled || person.Ended:
		case person.LastSeenAt == nil && person.CreatedAt != nil && now.Sub(*person.CreatedAt) > accountForgotten:
			note("", "%s never used their account. Turn it off if they do not need it.", person.Name)
		case person.LastSeenAt != nil && now.Sub(*person.LastSeenAt) > accountForgotten:
			note("", "%s has not been here since %s. Turn the account off if they do not need it.", person.Name,
				person.LastSeenAt.Local().Format("January 2"))
		}
	}
	if view.Network == nil {
		return notes
	}
	for _, device := range view.Network.Devices {
		for _, reach := range device.Reach {
			if reach.Thing == fieldctl.ReachGalaxia && reach.Choice == string(model.RoleAdmin) {
				note("", "Whoever sits at %s is an admin without signing in.", device.Name)
			}
		}
	}
	return notes
}

func (web *Web) apiAccessDeviceHandler(w http.ResponseWriter, r *http.Request) {
	var change struct {
		fieldctl.AccessChange
		Ends *string `json:"ends"` // See endTime.
	}
	mac := r.PathValue("mac")
	web.changeAccess(w, r, "access.device", "/api/access/device/"+url.PathEscape(mac), mac, &change, func() (err error) {
		change.Asker, change.EndsAt = web.requestAddress(r), nil
		if change.Ends != nil {
			var at time.Time
			if at, err = fieldctl.EndTime(*change.Ends, time.Now()); err != nil {
				return err
			}
			text := ""
			if !at.IsZero() {
				text = at.UTC().Format(time.RFC3339)
			}
			change.EndsAt = &text
		}
		return nil
	})
}

// apiAccessTryHandler tries whether one computer can open another now, by MAC address: {"from": "...", "to": "..."}. No
// from is the field's computer. It can take half a minute, and changes nothing.
func (web *Web) apiAccessTryHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		return web.userMayManageAccounts(w, r) && readApiJson(w, r, &request)
	}) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	var result fieldctl.ComputerTest
	if err := askFieldApp(ctx, "POST", "/api/computers/test", request, &result); err != nil {
		writeFieldAppError(w, err)
		return
	}
	// The field app says it to whoever sits at it; this answer may be read on a phone.
	result.Text = strings.Replace(result.Text, "This computer", "The field's computer", 1)
	writeJson(w, http.StatusOK, result)
}

func writeFieldAppError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, errFieldAppOff) {
		status = http.StatusBadGateway
	}
	writeJsonError(w, status, err.Error())
}

// apiAccessAskingHandler lets a computer in that asks, or takes it off the list: {"letIn": true}.
func (web *Web) apiAccessAskingHandler(w http.ResponseWriter, r *http.Request) {
	var answer struct {
		LetIn bool `json:"letIn"`
	}
	key := r.PathValue("key")
	web.changeAccess(w, r, "access.guard", "/api/access/asking/"+url.PathEscape(key), key, &answer, func() error { return nil })
}

// apiAccessRobotHandler sets the robot up for its own list, or switches the list on or off: {"action": "on"}.
func (web *Web) apiAccessRobotHandler(w http.ResponseWriter, r *http.Request) {
	web.changeAccess(w, r, "access.robot", "/api/access/robot", "The robot's list", &fieldctl.RobotListRequest{},
		func() error { return nil })
}

// How long the field app may take: longer than its own limits for what waits on the robot (cmd/galaxia-field).
const (
	accessChangeLimit = 9 * time.Second
	robotDeviceLimit  = 45 * time.Second
	robotListLimit    = 95 * time.Second
)

func accessLimit(change any) time.Duration {
	switch change := change.(type) {
	case *fieldctl.RobotListRequest:
		return robotListLimit
	case *fieldctl.AccessChange:
		if change.ForRobot() {
			return robotDeviceLimit
		}
	}
	return accessChangeLimit
}

// changeAccess reads a change, passes it on to the field app, writes it down, and answers with everything as it is
// then.
func (web *Web) changeAccess(
	w http.ResponseWriter, r *http.Request, action, path, about string, change any, complete func() error,
) {
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		return web.userMayManageAccounts(w, r) && readApiJson(w, r, change)
	}) {
		return
	}
	if err := complete(); err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), accessLimit(change))
	defer cancel()
	var answer struct {
		Overview *fieldctl.AccessOverview `json:"overview"`
		Said     string                   `json:"said"`
	}
	err := askFieldApp(ctx, "PUT", path, change, &answer)
	if err != nil {
		answer.Said = strings.TrimSpace(about)
	}
	web.arena.Do(func() { web.audit(r, action, answer.Said, err) })
	if err != nil {
		writeFieldAppError(w, err)
		return
	}
	web.answerAccess(w, r, answer.Overview, nil)
}
