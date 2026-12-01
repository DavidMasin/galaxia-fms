// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Web routes for authenticating with the server.

package web

import (
	"crypto/subtle"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/google/uuid"
	"log"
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
	address := clientAddress(r)
	if web.logins.blocked(address, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		web.renderLogin(w, r, "Too many failed logins from this address. Wait a minute, then try again.")
		return
	}
	username, err := web.checkAuthPassword(r.PostFormValue("username"), r.PostFormValue("password"))
	if err != nil {
		web.logins.failed(address, time.Now())
		web.renderLogin(w, r, err.Error())
		return
	}
	web.logins.succeeded(address)

	redirectUrl := r.URL.Query().Get("redirect")
	if redirectUrl == "" || !strings.HasPrefix(redirectUrl, "/") || strings.HasPrefix(redirectUrl, "//") {
		// Only addresses on this server, so that a link cannot use the login page to send someone elsewhere.
		redirectUrl = "/"
	}

	session := model.UserSession{Token: uuid.New().String(), Username: username, CreatedAt: time.Now()}
	// SameSite keeps other sites from sending requests with the login, and HttpOnly keeps scripts from reading it.
	cookie := http.Cookie{
		Name: sessionTokenCookie, Value: session.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
	if isTeamEStopDisplayUrl(redirectUrl) {
		// A team E-stop display is left logged in all day, so its login survives the browser restarting, but only for
		// a limited time. Other logins last until the browser is closed.
		session.ExpiresAt = session.CreatedAt.Add(teamEStopSessionDuration)
		cookie.MaxAge = int(teamEStopSessionDuration.Seconds())
	}
	if err := web.arena.Database.CreateUserSession(&session); err != nil {
		handleWebErr(w, err)
		return
	}

	http.SetCookie(w, &cookie)
	http.Redirect(w, r, redirectUrl, 303)
}

// Ends the login session of the request, if any.
func (web *Web) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if session := web.getUserSessionFromCookie(r); session != nil {
		if err := web.arena.Database.DeleteUserSession(session.Id); err != nil {
			handleWebErr(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionTokenCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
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
		ErrorMessage string
	}{web.arena.EventSettings, errorMessage}
	err = template.ExecuteTemplate(w, "base", data)
	if err != nil {
		handleWebErr(w, err)
		return
	}
}

func (web *Web) getUserSessionFromCookie(r *http.Request) *model.UserSession {
	token, err := r.Cookie(sessionTokenCookie)
	if err != nil {
		return nil
	}
	session, err := web.arena.Database.GetUserSessionByToken(token.Value)
	if err != nil {
		log.Printf("Failed to get user session by token: %v", err)
	}
	if session != nil && !session.ExpiresAt.IsZero() && time.Now().After(session.ExpiresAt) {
		// The expiry is enforced here too, so that a copied or long-lived cookie stops working.
		if err := web.arena.Database.DeleteUserSession(session.Id); err != nil {
			log.Printf("Failed to delete expired user session: %v", err)
		}
		return nil
	}
	return session
}

// isTeamEStopDisplayUrl reports whether the given address, from the login page's redirect, is a team E-stop display.
func isTeamEStopDisplayUrl(rawUrl string) bool {
	parsedUrl, err := url.Parse(rawUrl)
	return err == nil && parsedUrl.Path == "/displays/team_estop"
}

// checkAuthPassword returns the login to keep in the session, if the password is right: "admin" with the admin
// password from the settings, or a user's name with that user's password.
func (web *Web) checkAuthPassword(username, password string) (string, error) {
	adminPassword := web.arena.EventSettings.AdminPassword
	if username == model.AdminUsername && adminPassword != "" &&
		subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) == 1 {
		return model.AdminUsername, nil
	}
	user, err := web.arena.Database.GetUserByUsername(username)
	if err != nil {
		return "", err
	}
	if user != nil {
		// Checking a password takes a noticeable time, which is what makes guessing slow. The arena is not kept
		// waiting for it.
		var matches bool
		web.arena.Unlocked(func() {
			matches = model.CheckPassword(user.PasswordHash, password)
		})
		if matches {
			return user.Username, nil
		}
	}
	return "", fmt.Errorf("Invalid login credentials.")
}
