// The Automation page, where what the field does by itself is set up and tried without hardware, and the Field control
// page, which people touch while matches are played. What the second one does goes through api_automations.go, as the
// phone app does.

package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

const (
	maxAutomationRequestBytes = 1 << 20
	// How often the pages' feed looks whether anything changed.
	fieldControlPeriod = 200 * time.Millisecond
	// Entries of the log the feed sends on connecting and keeps up to date.
	fieldControlLogEntries = 60
)

// automationChoice is one entry of a list on the page.
type automationChoice struct {
	ID    string `json:"id"`
	Words string `json:"words"`
}

// automationChannel is an input or output the page offers.
type automationChannel struct {
	Ref    string `json:"ref"` // device/channel
	Name   string `json:"name"`
	Device string `json:"device"`
	Type   string `json:"type"`
	Safety bool   `json:"safety,omitempty"`
	Moving bool   `json:"moving,omitempty"`
	Online bool   `json:"online"`
}

type automationWords struct {
	When       string   `json:"when"`
	Conditions []string `json:"conditions"`
	Steps      []string `json:"steps"`
}

// automationPageData is everything the Automation page needs beside the live status.
type automationPageData struct {
	Game         string                     `json:"game"`
	Profile      string                     `json:"profile"`
	Config       *automation.Config         `json:"config"`
	Problems     automation.Problems        `json:"problems"`
	Words        map[string]automationWords `json:"words"`
	Templates    []*automation.Template     `json:"templates"`
	Inputs       []automationChannel        `json:"inputs"`
	Outputs      []automationChannel        `json:"outputs"`
	Events       []automationChoice         `json:"events"`
	Phases       []automationChoice         `json:"phases"`
	Alliances    []automationChoice         `json:"alliances"`
	FieldActions []automationChoice         `json:"fieldActions"`
	Sounds       []string                   `json:"sounds"`
	Expressions  []automationChoice         `json:"expressions"` // Conditions people often want.
}

func (web *Web) automationPageGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayManageAutomation(w, r) {
		web.renderDevicesPage(w, "templates/setup_automation.html")
	}
}

func (web *Web) fieldControlGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.userCanRead(w, r) {
		web.renderDevicesPage(w, "templates/field_control.html")
	}
}

func (web *Web) automationDataHandler(w http.ResponseWriter, r *http.Request) {
	if !web.mayManageAutomation(w, r) {
		return
	}
	data, err := web.automationPageData()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, data)
}

func (web *Web) automationPageData() (*automationPageData, error) {
	game, profile := web.arena.Game, web.arena.Devices.Profile()
	config, problems, err := web.arena.Automation.Load(game, profile)
	if err != nil {
		return nil, err
	}
	templates, err := automation.Templates()
	if err != nil {
		return nil, err
	}
	words := web.arena.Automation.Words(game)
	data := &automationPageData{
		Game: game.Name, Profile: profile, Config: config, Problems: problems, Templates: templates,
		Words: make(map[string]automationWords), Inputs: []automationChannel{}, Outputs: []automationChannel{},
		Events: automationEvents(game, words), Sounds: field.AudienceSounds(),
	}
	if data.Problems == nil {
		data.Problems = automation.Problems{}
	}
	if config.Automations == nil {
		config.Automations = []*automation.Automation{}
	}
	if config.MovingParts == nil {
		config.MovingParts = []*automation.MovingPart{}
	}
	if config.Checks == nil {
		config.Checks = []*automation.Check{}
	}
	for _, rule := range config.Automations {
		data.Words[rule.ID] = automationInWords(words, rule)
	}
	for _, info := range web.arena.Devices.Devices() {
		if info.BuiltIn || info.Manifest == nil {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			entry := automationChannel{
				Ref: info.ID + "/" + channel.ID, Name: words.Channel(info.ID + "/" + channel.ID), Device: info.Name,
				Type: channel.Type, Safety: channel.Safety, Moving: channel.Moving, Online: info.Online,
			}
			if channel.Dir == device.DirIn {
				data.Inputs = append(data.Inputs, entry)
			} else {
				data.Outputs = append(data.Outputs, entry)
			}
		}
	}
	for _, phase := range game.Match.Phases {
		data.Phases = append(data.Phases, automationChoice{phase.ID, phase.Name})
	}
	for _, alliance := range game.Alliances.List {
		data.Alliances = append(data.Alliances, automationChoice{alliance.ID, alliance.Name})
	}
	for _, action := range automation.FieldActions {
		data.FieldActions = append(data.FieldActions, automationChoice{action, automation.FieldActionWords(action)})
	}
	data.Expressions = automationExpressions(game, data.Inputs)
	return data, nil
}

func automationInWords(words automation.Describer, rule *automation.Automation) automationWords {
	result := automationWords{
		When: words.Trigger(&rule.When), Conditions: words.Conditions(rule), Steps: make([]string, len(rule.Steps)),
	}
	for i := range rule.Steps {
		result.Steps[i] = words.Step(&rule.Steps[i])
	}
	return result
}

// automationEvents lists the events of a match and the field, in the order they come.
func automationEvents(game *gamedef.Game, words automation.Describer) []automationChoice {
	ids := []string{
		automation.EventMatchLoaded, device.EventCountdownStart, device.EventCountdownBeat, device.EventCountdownGo,
		device.EventCountdownCancel, device.EventMatchStart,
	}
	for _, phase := range game.Match.Phases {
		ids = append(ids, "phase."+phase.ID+".start")
		for _, cue := range phase.Cues {
			if cue.ID != "" {
				ids = append(ids, "cue."+cue.ID)
			}
		}
		ids = append(ids, "phase."+phase.ID+".end")
	}
	ids = append(ids, device.EventMatchEnd, device.EventMatchAbort, device.EventScorePosted, automation.EventVolunteers,
		automation.EventFieldReset, automation.EventFieldClosed, automation.EventStopPressed,
		automation.EventStopReleased)
	choices := make([]automationChoice, len(ids))
	for i, id := range ids {
		choices[i] = automationChoice{id, words.Event(id)}
	}
	return choices
}

// automationExpressions are ready conditions, so that most people never write one.
func automationExpressions(game *gamedef.Game, inputs []automationChannel) []automationChoice {
	choices := []automationChoice{
		{"match_state == 'running'", "A match is running"}, {"match_state != 'running'", "No match is running"},
		{"stopped", "A stop is pressed"}, {"!stopped", "No stop is pressed"},
		{"field_reset", "The field is marked safe to enter"}, {"volunteers", "Volunteers were called"},
		{"fault", "A device has a fault"},
	}
	for _, phase := range game.Match.Phases {
		choices = append(choices, automationChoice{fmt.Sprintf("phase == '%s'", phase.ID), "During " + phase.Name})
	}
	choices = append(choices, automationChoice{"phase_remaining <= 10", "10 seconds of the phase are left"})
	for _, input := range inputs {
		ref, err := automation.ParseRef(input.Ref)
		if err != nil {
			continue
		}
		value := fmt.Sprintf("inputs['%s'].%s", ref.Device, ref.Channel)
		switch input.Type {
		case device.TypeDigital:
			choices = append(choices, automationChoice{value + " == 1", input.Name + " is on"},
				automationChoice{value + " == 0", input.Name + " is off"})
		case device.TypeCounter, device.TypeAnalog:
			choices = append(choices, automationChoice{value + " > 0", input.Name + " is above 0"})
		}
	}
	return choices
}

// automationRequest is what the page posts to change something. Previous is what the thing was called before, or empty
// for a new one.
type automationRequest struct {
	Previous   string                 `json:"previous"`
	Automation *automation.Automation `json:"automation"`
	Part       *automation.MovingPart `json:"part"`
	Check      *automation.Check      `json:"check"`
	Answers    templateAnswers        `json:"answers"`
}

// templateAnswers are the answers to the questions of a ready-made automation. An app may send a number or a yes as
// such, and does not have to make text of it.
type templateAnswers map[string]string

func (answers *templateAnswers) UnmarshalJSON(data []byte) error {
	var values map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&values); err != nil {
		return err
	}
	*answers = make(templateAnswers, len(values))
	for id, value := range values {
		switch value := value.(type) {
		case nil:
		case string, bool, json.Number:
			(*answers)[id] = fmt.Sprint(value)
		default:
			return fmt.Errorf("the answer %q must be text, a number or true or false", id)
		}
	}
	return nil
}

// automationChange is the shape of the page's changing requests: admin only, one JSON body, answered with the problems
// there are, and why it was refused if it was.
func (web *Web) automationChange(
	change func(game *gamedef.Game, profile string, r *http.Request, request *automationRequest) (
		automation.Problems, []string, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !web.mayManageAutomation(w, r) {
			return
		}
		request := new(automationRequest)
		if !readApiRequest(w, r, request) {
			return
		}
		problems, added, err := change(web.arena.Game, web.arena.Devices.Profile(), r, request)
		writeAutomationResult(w, problems, added, err)
	}
}

func writeAutomationResult(w http.ResponseWriter, problems automation.Problems, added []string, err error) {
	if problems == nil {
		problems = automation.Problems{}
	}
	if err != nil {
		writeJson(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "problems": problems})
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"problems": problems, "added": added})
}

func (web *Web) automationSave(
	game *gamedef.Game, profile string, _ *http.Request, request *automationRequest,
) (automation.Problems, []string, error) {
	engine := web.arena.Automation
	var problems automation.Problems
	var err error
	switch {
	case request.Automation != nil:
		problems, err = engine.SaveAutomation(game, profile, request.Previous, request.Automation)
	case request.Part != nil:
		problems, err = engine.SavePart(game, profile, request.Previous, request.Part)
	case request.Check != nil:
		problems, err = engine.SaveCheck(game, profile, request.Previous, request.Check)
	default:
		err = fmt.Errorf("the request has nothing to save")
	}
	return problems, nil, err
}

func (web *Web) automationDelete(
	game *gamedef.Game, profile string, r *http.Request, request *automationRequest,
) (automation.Problems, []string, error) {
	engine := web.arena.Automation
	switch r.PathValue("kind") {
	case "automation":
		return nil, nil, engine.DeleteAutomation(game, profile, request.Previous)
	case "part":
		return nil, nil, engine.DeletePart(game, profile, request.Previous)
	case "check":
		return nil, nil, engine.DeleteCheck(game, profile, request.Previous)
	}
	return nil, nil, fmt.Errorf("there is no such thing to delete")
}

func (web *Web) automationTemplateAdd(
	game *gamedef.Game, profile string, r *http.Request, request *automationRequest,
) (automation.Problems, []string, error) {
	added, problems, err := web.arena.Automation.AddTemplate(game, profile, r.PathValue("id"), request.Answers)
	return problems, added, err
}

// Checks an automation that is being edited, and says it in words, without storing anything.
func (web *Web) automationDraftHandler(w http.ResponseWriter, r *http.Request) {
	request := new(automationRequest)
	if !web.mayManageAutomation(w, r) || !readApiRequest(w, r, request) {
		return
	}
	if request.Automation == nil {
		writeJsonError(w, http.StatusBadRequest, "the request has no automation")
		return
	}
	web.notAudited(r)
	engine := web.arena.Automation
	config, err := web.automationConfigWith(request)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := request.Automation.ID
	if id == "" {
		// It gets one when it is saved.
		request.Automation.ID, id = "draft", "draft"
	}
	problems := engine.Check(web.arena.Game, config).Of("automation", id)
	if problems == nil {
		problems = automation.Problems{}
	}
	writeJson(w, http.StatusOK, map[string]any{
		"problems": problems, "words": automationInWords(engine.Words(web.arena.Game), request.Automation),
	})
}

// automationConfigWith is the stored configuration with the automation of a request in it, saved or not.
func (web *Web) automationConfigWith(request *automationRequest) (*automation.Config, error) {
	config, _, err := web.arena.Automation.Load(web.arena.Game, web.arena.Devices.Profile())
	if err != nil || request.Automation == nil {
		return config, err
	}
	for i, rule := range config.Automations {
		if request.Previous != "" && rule.ID == request.Previous {
			config.Automations[i] = request.Automation
			return config, nil
		}
	}
	config.Automations = append(config.Automations, request.Automation)
	return config, nil
}

// Plays a whole match without hardware and answers with everything that happened. The arena goes on meanwhile.
func (web *Web) automationDryRunHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Script   []automation.ScriptItem `json:"script"`
		PressAll bool                    `json:"pressAll"`
	}
	if !web.mayManageAutomation(w, r) || !readApiRequest(w, r, &request) {
		return
	}
	web.notAudited(r)
	config, _, err := web.arena.Automation.Load(web.arena.Game, web.arena.Devices.Profile())
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	run, err := web.arena.DryRunOf(config)
	if err != nil {
		writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	run.Script, run.PressAll = request.Script, request.PressAll
	var result *automation.DryResult
	web.arena.Unlocked(func() { result, err = run.Run() })
	if err != nil {
		writeJsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJson(w, http.StatusOK, result)
}

// Plays a match on the real field with no robot enabled.
func (web *Web) automationRehearsalHandler(w http.ResponseWriter, r *http.Request) {
	if web.userMay(w, r, model.PermRunMatches) {
		web.writeDone(w, r, "automation.rehearse", "", web.arena.StartRehearsal())
	}
}

func (web *Web) automationExportHandler(w http.ResponseWriter, r *http.Request) {
	if !web.mayManageAutomation(w, r) {
		return
	}
	profile := web.arena.Devices.Profile()
	config, _, err := web.arena.Automation.Load(web.arena.Game, profile)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, err := config.YAML()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	filename := fmt.Sprintf("automation-%s-%s.yaml", profile, web.arena.Game.ID)
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(filename))
	w.Write(data)
}

// Replaces the configuration with an exported file, sent as a JSON string so that no other site's page can.
func (web *Web) automationImportHandler(w http.ResponseWriter, r *http.Request) {
	if !web.mayManageAutomation(w, r) {
		return
	}
	var request struct {
		Yaml string `json:"yaml"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAutomationRequestBytes)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "the file could not be read: "+err.Error())
		return
	}
	problems, err := web.arena.Automation.Import(
		web.arena.Game, web.arena.Devices.Profile(), []byte(request.Yaml),
	)
	writeAutomationResult(w, problems, nil, err)
}

// The feed of both pages: how everything stands, whenever it changes, and the end of the log. It is compared a few
// times a second instead of following events, because a moving part, a run and a check each change without one.
func (web *Web) fieldControlWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userCanRead(w, r) {
		return
	}
	may := map[string]bool{
		"run": web.requestMay(r, runFieldPermissions...), "stop": web.requestMay(r, stopFieldPermissions...),
		"rehearse": web.requestMay(r, model.PermRunMatches), "manage": web.requestMay(r, model.PermDevices),
		"signal": web.requestMay(r, model.PermRunMatches, model.PermReferee, model.PermDevices),
	}
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	if ws.Write("may", may) != nil {
		return
	}
	done := make(chan struct{})
	defer close(done)
	go web.sendFieldControl(ws, done)
	for {
		if _, _, err = ws.Read(); err != nil {
			if err != io.EOF {
				log.Println(err)
			}
			return
		}
	}
}

func (web *Web) sendFieldControl(ws *websocket.Websocket, done <-chan struct{}) {
	ticker := time.NewTicker(fieldControlPeriod)
	defer ticker.Stop()
	var lastStatus, lastLog []byte
	send := func(messageType string, value any, last *[]byte) bool {
		encoded, err := json.Marshal(value)
		if err != nil {
			log.Printf("Field control page: %v", err)
			return true
		}
		if bytes.Equal(encoded, *last) {
			return true
		}
		*last = encoded
		return ws.Write(messageType, json.RawMessage(encoded)) == nil
	}
	for {
		var status fieldControlStatus
		web.withArena(ws, func() { status = web.fieldControlStatus() })
		if !send("status", status, &lastStatus) ||
			!send("log", web.arena.Automation.Log(fieldControlLogEntries), &lastLog) {
			return
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}
