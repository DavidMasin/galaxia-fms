// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Model and datastore CRUD methods for a user login session.

package model

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"
)

const (
	// AppTokenPrefix starts the token of a phone's sign-in, so that it is told from an API token.
	AppTokenPrefix = "gapp_"
	// hashedTokenPrefix marks a stored token as the hash of the real one.
	hashedTokenPrefix = "sha256:"
	// How long an app's sign-in and a browser's last without being used.
	appSessionIdle     = 90 * 24 * time.Hour
	browserSessionIdle = 30 * 24 * time.Hour
)

type UserSession struct {
	Id        int `db:"id"`
	Token     string
	Username  string
	CreatedAt time.Time
	// When the session stops being valid, or zero if it lasts until the browser is closed.
	ExpiresAt time.Time
	// What the sign-in is on, such as "Anna's iPhone" or a browser's name.
	Device string
	// Made by the app, whose token goes in a header, rather than by a browser, whose token is a cookie.
	App bool
	// The app's sign-in this browser session was opened from, or zero. It ends with it.
	Parent int
	// Good for nothing but hearing the notices over a connection that stays open, for the part of the app that listens on a
	// locked phone. Its Parent is the app's own sign-in.
	NoticesOnly bool
	// What Apple's push service knows the phone by, while the person wants notices there and the field can send them.
	PushToken  string
	LastSeenAt time.Time
	Address    string // Where it was last used from.
}

// NewUserSession stores a sign-in and returns its token, of which only a hash is kept: a copy of the database signs
// nobody in.
func (database *Database) NewUserSession(session *UserSession) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	if session.App {
		token = AppTokenPrefix + token
	}
	session.Token = hashedTokenPrefix + hashApiToken(token)
	session.CreatedAt = time.Now()
	session.LastSeenAt = session.CreatedAt
	return token, database.CreateUserSession(session)
}

func (database *Database) CreateUserSession(session *UserSession) error {
	return database.userSessionTable.create(session)
}

// Expired reports whether the sign-in has run out.
func (session *UserSession) Expired(now time.Time) bool {
	if !session.ExpiresAt.IsZero() {
		return now.After(session.ExpiresAt)
	}
	if session.App {
		return now.Sub(session.LastSeenAt) > appSessionIdle
	}
	// A page that is used every week never asks for a login in the middle of an evening of matches. An older record
	// has no last use.
	lastUse := session.LastSeenAt
	if lastUse.Before(session.CreatedAt) {
		lastUse = session.CreatedAt
	}
	return now.Sub(lastUse) > browserSessionIdle
}

func (database *Database) GetUserSessionByToken(token string) (*UserSession, error) {
	userSessions, err := database.userSessionTable.getAll()
	if err != nil {
		return nil, err
	}

	hashed := hashedTokenPrefix + hashApiToken(token)
	for _, userSession := range userSessions {
		// A session from before tokens were hashed is stored as it is. What is stored for the others is not itself
		// a token: whoever read it in a copy of the database cannot sign in with it.
		if userSession.Token == hashed ||
			userSession.Token == token && !strings.HasPrefix(userSession.Token, hashedTokenPrefix) {
			return &userSession, nil
		}
	}
	return nil, nil
}

// GetAllUserSessions returns every sign-in that has not run out, and drops those that have.
func (database *Database) GetAllUserSessions() ([]UserSession, error) {
	userSessions, err := database.userSessionTable.getAll()
	if err != nil {
		return nil, err
	}
	valid := []UserSession{}
	for _, session := range userSessions {
		if !session.Expired(time.Now()) {
			valid = append(valid, session)
		} else if err = database.userSessionTable.delete(session.Id); err != nil {
			return nil, err
		}
	}
	return valid, nil
}

func (database *Database) GetUserSessionById(id int) (*UserSession, error) {
	return database.userSessionTable.getById(id)
}

func (database *Database) UpdateUserSession(session *UserSession) error {
	return database.userSessionTable.update(session)
}

// DeleteUserSession ends a sign-in, and the browser sessions opened from it.
func (database *Database) DeleteUserSession(id int) error {
	userSessions, err := database.userSessionTable.getAll()
	if err != nil {
		return err
	}
	for _, session := range userSessions {
		if id != 0 && session.Parent == id {
			if err = database.userSessionTable.delete(session.Id); err != nil {
				return err
			}
		}
	}
	return database.userSessionTable.delete(id)
}

// DeleteUserSessionsOf logs a user out everywhere.
func (database *Database) DeleteUserSessionsOf(username string) error {
	return database.DeleteOtherUserSessionsOf(username, 0)
}

// DeleteOtherUserSessionsOf logs a user out everywhere but on the sign-in with the given id and what was opened from
// it.
func (database *Database) DeleteOtherUserSessionsOf(username string, keep int) error {
	userSessions, err := database.userSessionTable.getAll()
	if err != nil {
		return err
	}
	for _, userSession := range userSessions {
		if !strings.EqualFold(userSession.Username, username) {
			continue
		}
		if keep != 0 && (userSession.Id == keep || userSession.Parent == keep) {
			continue
		}
		if err = database.userSessionTable.delete(userSession.Id); err != nil {
			return err
		}
	}
	return nil
}

func (database *Database) TruncateUserSessions() error {
	return database.userSessionTable.truncate()
}
