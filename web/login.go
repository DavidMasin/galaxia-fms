// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for authenticating with the server.

package web

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Shows the login form.
func (web *Web) loginHandler(w http.ResponseWriter, r *http.Request) {
	web.renderLogin(w, r, "")
}

// Processes the login request.
func (web *Web) loginPostHandler(w http.ResponseWriter, r *http.Request) {
	username, err := web.checkLogin(r, r.PostFormValue("username"), r.PostFormValue("password"))
	if err != nil {
		web.audit(r, "login", r.PostFormValue("username"), err)
		var refused *accountError
		if errors.As(err, &refused) && refused.status == http.StatusTooManyRequests {
			w.WriteHeader(refused.status)
		}
		web.renderLogin(w, r, err.Error())
		return
	}

	redirectUrl := r.URL.Query().Get("redirect")
	if !isLocalPath(redirectUrl) {
		// Only addresses on this server, so that a link cannot use the login page to send someone elsewhere.
		redirectUrl = "/"
	}

	session := model.UserSession{Username: username, Device: browserName(r), Address: web.requestAddress(r)}
	var lasting time.Duration
	if isTeamEStopDisplayUrl(redirectUrl) {
		// A team E-stop display is left logged in all day, so its login survives the browser restarting, but only for
		// a limited time. Other logins last until the browser is closed.
		lasting = teamEStopSessionDuration
	}
	if err = web.startBrowserSession(w, r, &session, lasting); err != nil {
		handleWebErr(w, err)
		return
	}
	web.auditAs(r, username, nil, "login", session.Device, nil)

	http.Redirect(w, r, redirectUrl, 303)
}

// startBrowserSession stores a sign-in and gives the browser its cookie, which lasts until the browser is closed unless
// it is told how long.
func (web *Web) startBrowserSession(
	w http.ResponseWriter, r *http.Request, session *model.UserSession, lasting time.Duration,
) error {
	// SameSite keeps other sites from sending requests with the login, and HttpOnly keeps scripts from reading it.
	cookie := http.Cookie{Name: sessionTokenCookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if r.TLS != nil {
		cookie.Name, cookie.Secure = secureSessionTokenCookie, true
	}
	if lasting > 0 {
		session.ExpiresAt = time.Now().Add(lasting)
		cookie.MaxAge = int(lasting.Seconds())
	}
	var err error
	if cookie.Value, err = web.arena.Database.NewUserSession(session); err != nil {
		return err
	}
	http.SetCookie(w, &cookie)
	return nil
}

// browserName says which browser and system a request comes from, for the list of an account's sign-ins.
func browserName(r *http.Request) string {
	agent := r.UserAgent()
	find := func(names [][2]string) string {
		for _, name := range names {
			if strings.Contains(agent, name[0]) {
				return name[1]
			}
		}
		return ""
	}
	browser := find([][2]string{
		{"Edg/", "Edge"}, {"Firefox/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	})
	system := find([][2]string{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Mac OS X", "Mac"},
		{"Linux", "Linux"},
	})
	switch {
	case browser == "" && system == "":
		return "A browser"
	case browser == "" || system == "":
		return browser + system
	}
	return browser + " on " + system
}

// Ends the login session of the request, if any.
func (web *Web) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if session := web.getUserSessionFromCookie(r); session != nil {
		if err := web.arena.Database.DeleteUserSession(session.Id); err != nil {
			handleWebErr(w, err)
			return
		}
		web.recheckConnections()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionTokenCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	if r.TLS != nil {
		http.SetCookie(w, &http.Cookie{
			Name: secureSessionTokenCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true,
		})
	}
	http.Redirect(w, r, "/", 303)
}

func (web *Web) renderLogin(w http.ResponseWriter, r *http.Request, errorMessage string) {
	template, err := web.parseFiles("templates/login.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		ErrorMessage  string
		SecureAddress string
		FieldCheck    string
	}{web.arena.EventSettings, errorMessage, web.secureLoginAddress(r), web.certificateWords()}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

func (web *Web) getUserSessionFromCookie(r *http.Request) *model.UserSession {
	if r.TLS != nil {
		if token, err := r.Cookie(secureSessionTokenCookie); err == nil {
			if session := web.validSession(token.Value, false); session != nil {
				return session
			}
		}
	}
	token, err := r.Cookie(sessionTokenCookie)
	if err != nil {
		return nil
	}
	return web.validSession(token.Value, false)
}

// isTeamEStopDisplayUrl reports whether the given address, from the login page's redirect, is a team E-stop display.
func isTeamEStopDisplayUrl(rawUrl string) bool {
	parsedUrl, err := url.Parse(rawUrl)
	return err == nil && parsedUrl.Path == "/displays/team_estop"
}
