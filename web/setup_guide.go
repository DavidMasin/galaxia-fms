// The guide for a new field: the order in which to set it up, from its name to a match without robots. Each step is done
// on the page it belongs to, or with a form that page has too; the guide only says what is next and sees by itself what
// is done.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const (
	setupGuidePath = "/setup/guide"

	guideName       = "name"
	guideOwner      = "owner"
	guideApp        = "app"
	guideDevice     = "device"
	guideAutomation = "automation"
	guideRehearsal  = "rehearsal"

	guideDone    = "done"
	guideSkipped = "skipped"
	guideOpen    = "open"

	// How many ready-made automations the guide offers.
	guideSuggestions = 4
)

// guideStep is one step of the guide.
type guideStep struct {
	Id    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
	Needs string `json:"-"` // What to have at hand for it.
	Note  string `json:"-"` // What there is already, if anything.
	Next  bool   `json:"next"`
}

// setupGuide is how far a field's setup is.
type setupGuide struct {
	Steps     []guideStep `json:"steps"`
	Rehearsal bool        `json:"rehearsal"` // One is being played now.
}

// Done counts the steps that are done.
func (guide *setupGuide) Done() int {
	count := 0
	for _, step := range guide.Steps {
		if step.State == guideDone {
			count++
		}
	}
	return count
}

// Next is the first step that is neither done nor left out, or nil.
func (guide *setupGuide) Next() *guideStep {
	for i := range guide.Steps {
		if guide.Steps[i].Next {
			return &guide.Steps[i]
		}
	}
	return nil
}

// guideSuggestion is a ready-made automation that fits a device the field has.
type guideSuggestion struct {
	Title  string
	Device string
	Link   string
}

// setupGuidePage is what the guide's page shows.
type setupGuidePage struct {
	*model.EventSettings
	*setupGuide
	Field         *model.FieldInfo
	Message       string
	ErrorMessage  string
	HasLogin      bool
	Admin         bool // May name the field and make accounts.
	Technician    bool // May set up devices and automations.
	Operator      bool // May play a rehearsal.
	FieldComputer bool
	AppLink       string
	Address       string
	FieldCheck    string // What the app shows of the field's certificate, or "" for a field without HTTPS.
	Waiting       int    // Devices that connected and nobody has let in.
	GameName      string
	Suggestions   []guideSuggestion
}

func fromSetupGuide(r *http.Request) bool {
	return r.Method == http.MethodPost && r.PostFormValue("from") == "guide"
}

func (web *Web) setupGuideGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.userMay(w, r, model.PermAccounts, model.PermDevices) {
		web.renderSetupGuide(w, r, r.URL.Query().Get("message"), nil)
	}
}

func (web *Web) setupGuideStateHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermAccounts, model.PermDevices) {
		return
	}
	guide, err := web.setupGuide()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, guide)
}

// setupGuideNamePostHandler names the field.
func (web *Web) setupGuideNamePostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	name := r.PostFormValue("name")
	err := web.changeField(&name, nil, nil)
	if err == nil {
		err = web.arena.Database.ChangeSetupGuide(func(guide *model.SetupGuide) { guide.Named = true })
	}
	web.audit(r, "field.change", name, err)
	if err != nil {
		web.renderSetupGuide(w, r, "", err)
		return
	}
	http.Redirect(w, r, setupGuidePath, http.StatusSeeOther)
}

// setupGuideChangeHandler leaves a step out, takes that back, or takes the guide off the home page.
func (web *Web) setupGuideChangeHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Step   string `json:"step"`
		Skip   bool   `json:"skip"`
		Hidden *bool  `json:"hidden"`
	}
	if !web.userMay(w, r, model.PermAccounts, model.PermDevices) || !readApiRequest(w, r, &request) {
		return
	}
	steps := []string{guideOwner, guideApp, guideDevice, guideAutomation, guideRehearsal}
	if request.Hidden == nil && !slices.Contains(steps, request.Step) {
		writeJsonError(w, http.StatusBadRequest, fmt.Sprintf("there is no step %q to leave out", request.Step))
		return
	}
	web.notAudited(r)
	err := web.arena.Database.ChangeSetupGuide(func(guide *model.SetupGuide) {
		if request.Hidden != nil {
			guide.Hidden = *request.Hidden
			return
		}
		guide.Skipped = slices.DeleteFunc(guide.Skipped, func(step string) bool { return step == request.Step })
		if request.Skip {
			guide.Skipped = append(guide.Skipped, request.Step)
		}
	})
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.setupGuideStateHandler(w, r)
}

func (web *Web) renderSetupGuide(w http.ResponseWriter, r *http.Request, message string, problem error) {
	guide, err := web.setupGuide()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	page := setupGuidePage{
		EventSettings: web.arena.EventSettings, setupGuide: guide, Field: web.fieldInfo(), Message: message,
		HasLogin: web.hasLogin(), Admin: web.mayManageAccounts(r), Technician: web.requestMay(r, model.PermDevices),
		Operator: web.requestMay(r, model.PermRunMatches), FieldComputer: isFieldComputer(r),
		AppLink: web.joinLink(r, "", ""), Address: fieldHost(r), GameName: web.arena.Game.Name,
		Suggestions: web.guideSuggestions(),
	}
	// Only a build with HTTPS has a certificate to compare.
	if secured, ok := any(web).(interface{ certificateWords() string }); ok {
		page.FieldCheck = secured.certificateWords()
	}
	for _, info := range web.arena.Devices.Devices() {
		if info.State == model.DevicePending && !info.BuiltIn {
			page.Waiting++
		}
	}
	template, err := web.parseFiles("templates/setup_guide.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if problem != nil {
		page.ErrorMessage = problem.Error()
		w.WriteHeader(http.StatusBadRequest)
	}
	if err = template.ExecuteTemplate(w, "base", page); err != nil {
		handleWebErr(w, err)
	}
}

// setupGuide looks at the field to see what is done.
func (web *Web) setupGuide() (*setupGuide, error) {
	database := web.arena.Database
	info, err := database.GetFieldInfo()
	if err != nil {
		return nil, err
	}
	guide := &setupGuide{Rehearsal: web.arena.Rehearsing()}
	add := func(id, title, needs string, done bool, note string) {
		step := guideStep{Id: id, Title: title, State: guideOpen, Needs: needs, Note: note}
		if done {
			step.State = guideDone
		} else if slices.Contains(info.Guide.Skipped, id) {
			step.State = guideSkipped
		} else {
			step.Next = guide.Next() == nil
		}
		guide.Steps = append(guide.Steps, step)
	}

	add(guideName, "Name the field", "At the field's own computer.",
		info.Guide.Named || info.Name != model.DefaultFieldName, info.Name)

	users, err := database.GetAllUsers()
	if err != nil {
		return nil, err
	}
	owner := slices.IndexFunc(users, func(user model.User) bool { return user.Role == model.RoleAdmin && user.Active() })
	note := ""
	if owner >= 0 {
		note = users[owner].DisplayName()
	}
	add(guideOwner, "Make the owner's account", "At the field's own computer. You choose a username and a password.",
		owner >= 0, note)

	sessions, err := database.GetAllUserSessions()
	if err != nil {
		return nil, err
	}
	phone := slices.IndexFunc(sessions, func(session model.UserSession) bool { return session.App })
	note = ""
	if phone >= 0 {
		note = sessions[phone].Device
	}
	add(guideApp, "Connect a phone", "You need a phone with the Galaxia app, on the field's Wi-Fi.",
		phone >= 0, note)

	var names []string
	for _, info := range web.approvedDevices() {
		names = append(names, info.Name)
	}
	add(guideDevice, "Add the first device", "You need a board and a USB cable, or nothing for a simulated one.",
		len(names) > 0, listNames(names))

	config, _, err := web.arena.Automation.Load(web.arena.Game, web.arena.Devices.Profile())
	if err != nil {
		return nil, err
	}
	names = nil
	for _, rule := range config.Automations {
		if !rule.Off {
			name := rule.Name
			if name == "" {
				name = rule.ID
			}
			names = append(names, name)
		}
	}
	add(guideAutomation, "Let something happen by itself", "You need the device from the step before.",
		len(names) > 0, listNames(names))

	add(guideRehearsal, "Play a match without robots", "Everybody has to be off the field for one whole match.",
		info.Guide.Rehearsed, "")
	return guide, nil
}

// setupGuideForHome is the guide if the home page has to offer it to who asks, or nil.
func (web *Web) setupGuideForHome(r *http.Request) *setupGuide {
	if web.fieldInfo().Guide.Hidden || !web.requestMay(r, model.PermAccounts, model.PermDevices) {
		return nil
	}
	guide, err := web.setupGuide()
	if err != nil {
		log.Printf("Failed to see how far the field's setup is: %v", err)
		return nil
	}
	if guide.Next() == nil {
		return nil
	}
	return guide
}

func (web *Web) approvedDevices() []device.Info {
	return slices.DeleteFunc(web.arena.Devices.Devices(), func(info device.Info) bool {
		return info.BuiltIn || info.State != model.DeviceApproved
	})
}

// listNames shortens a list of names to what fits beside a step's title.
func listNames(names []string) string {
	if len(names) > 2 {
		return fmt.Sprintf("%s and %d more", names[0], len(names)-1)
	}
	return strings.Join(names, ", ")
}

// guideSuggestions finds ready-made automations for the devices there are. Those that move something are left out: a
// first try should not.
func (web *Web) guideSuggestions() []guideSuggestion {
	templates, err := automation.Templates()
	if err != nil {
		log.Printf("Failed to read the ready-made automations: %v", err)
		return nil
	}
	devices := web.approvedDevices()
	// Those that still ask something else come after those that can be added as they are.
	asks := func(template *automation.Template) int {
		count := 0
		for _, field := range template.Fields {
			if field.Kind != "output" && field.Kind != "input" && field.Default == "" && !field.Optional {
				count++
			}
		}
		return count
	}
	slices.SortStableFunc(templates, func(a, b *automation.Template) int { return asks(a) - asks(b) })
	var suggestions []guideSuggestion
	for _, template := range templates {
		if template.Moving != "" || len(suggestions) == guideSuggestions {
			continue
		}
		answers, used, fits := url.Values{"add": {template.ID}}, []string{}, false
		for _, field := range template.Fields {
			if field.Kind != "output" && field.Kind != "input" {
				continue
			}
			ref, name := channelFor(&field, devices)
			if ref == "" {
				if fits = field.Optional; !fits {
					break
				}
				continue
			}
			fits = true
			answers.Set(field.ID, ref)
			if !slices.Contains(used, name) {
				used = append(used, name)
			}
		}
		if fits && len(used) > 0 {
			suggestions = append(suggestions, guideSuggestion{
				Title: template.Title, Device: strings.Join(used, " and "),
				Link: "/setup/automation?" + answers.Encode(),
			})
		}
	}
	return suggestions
}

// channelFor returns the first channel that answers a ready-made automation's question, and its device's name.
func channelFor(field *automation.Field, devices []device.Info) (ref, name string) {
	for _, info := range devices {
		if info.Manifest == nil {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			if channel.Dir == map[string]string{"output": device.DirOut, "input": device.DirIn}[field.Kind] &&
				!channel.Moving && !channel.Safety && slices.Contains(field.Types, channel.Type) {
				return info.ID + "/" + channel.ID, info.Name
			}
		}
	}
	return "", ""
}
