// The page Notices on phones: the name of the field's Wi-Fi, and the key with which Apple tells phones.

package web

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"strings"
	"time"
)

func (web *Web) phoneNoticesPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermSettings) {
		return
	}
	template, err := web.parseFiles("templates/setup_phone_notices.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		FieldComputer bool
	}{web.arena.EventSettings, isFieldComputer(r)}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// maySetUpPhones lets through who may change the settings, and not a page of another site.
func (web *Web) maySetUpPhones(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !isSameOrigin(r) {
		writeJsonError(w, http.StatusForbidden, "requests from other pages are refused")
		return false
	}
	return web.userMay(w, r, model.PermSettings)
}

func (web *Web) writePhoneSetup(w http.ResponseWriter) {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	state := web.arena.Phones.State()
	answer := map[string]any{
		"wifi": append([]string{}, state.Wifi...), "hasKey": state.HasKey, "keyId": state.KeyId, "teamId": state.TeamId,
		"problem": state.Problem, "sentAt": nil,
	}
	if !state.SentAt.IsZero() {
		answer["sentAt"] = state.SentAt
	}
	apple, listening := 0, 0
	for _, session := range sessions {
		if session.PushToken != "" {
			apple++
		}
		if session.NoticesOnly {
			listening++
		}
	}
	answer["applePhones"], answer["listeningPhones"] = apple, listening
	writeJson(w, http.StatusOK, answer)
}

func (web *Web) apiPhoneSetupHandler(w http.ResponseWriter, r *http.Request) {
	if web.maySetUpPhones(w, r) {
		web.writePhoneSetup(w)
	}
}

func (web *Web) apiPhoneWifiHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Wifi []string `json:"wifi"`
	}
	if !web.maySetUpPhones(w, r) || !readApiJson(w, r, &request) {
		return
	}
	err := web.arena.Phones.SetWifi(request.Wifi)
	web.audit(r, "phones.wifi", strings.Join(request.Wifi, ", "), err)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	web.writePhoneSetup(w)
}

// apiPhoneAppleKeyHandler takes the key, and only on the field's own computer: from anywhere else it would come over the
// network, where a page is not always encrypted.
func (web *Web) apiPhoneAppleKeyHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Key    string `json:"key"`
		KeyId  string `json:"keyId"`
		TeamId string `json:"teamId"`
	}
	if !web.maySetUpPhones(w, r) {
		return
	}
	if !isFieldComputer(r) {
		writeJsonError(w, http.StatusForbidden, "the key can only be put in on the field's computer itself")
		return
	}
	if !readApiJson(w, r, &request) {
		return
	}
	err := web.arena.Phones.SetKey(request.Key, request.KeyId, request.TeamId)
	web.audit(r, "phones.key", "", err)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	web.writePhoneSetup(w)
}

// apiPhoneAppleKeyRemoveHandler forgets the key, and with it what Apple knows the phones by.
func (web *Web) apiPhoneAppleKeyRemoveHandler(w http.ResponseWriter, r *http.Request) {
	if !web.maySetUpPhones(w, r) {
		return
	}
	err := web.arena.Phones.RemoveKey()
	if err == nil {
		err = web.forgetPushTokens(func(*model.UserSession) bool { return true })
	}
	web.audit(r, "phones.key_removed", "", err)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.writePhoneSetup(w)
}

// apiPhoneTryHandler sends the line to every phone now. The arena is not held while Apple answers.
func (web *Web) apiPhoneTryHandler(w http.ResponseWriter, r *http.Request) {
	var tokens []string
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.maySetUpPhones(w, r) {
			return false
		}
		sessions, err := web.arena.Database.GetAllUserSessions()
		if err != nil {
			writeJsonError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		for _, session := range sessions {
			if session.PushToken != "" && web.identityOf(&session) != nil {
				tokens = append(tokens, session.PushToken)
			}
		}
		web.audit(r, "phones.try", "", nil)
		return true
	}) {
		return
	}
	if len(tokens) == 0 {
		writeJsonError(w, http.StatusConflict, "no phone has asked for it yet: in the app, More, Notices, Notices on this phone")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	sent := 0
	var problem error
	for _, token := range tokens {
		if err := web.arena.Phones.Send(ctx, token); err != nil {
			problem = err
		} else {
			sent++
		}
	}
	if sent == 0 {
		writeJsonError(w, http.StatusBadGateway, problem.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]int{"sent": sent, "phones": len(tokens)})
}
