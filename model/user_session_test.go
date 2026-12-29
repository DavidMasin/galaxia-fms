// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package model

import (
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestGetNonexistentUserSession(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	session, err := db.GetUserSessionByToken("blorpy")
	assert.Nil(t, err)
	assert.Nil(t, session)
}

func TestUserSessionCrud(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	session := UserSession{Token: "token1", Username: "Bertha", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	err := db.CreateUserSession(&session)
	assert.Nil(t, err)
	session2, err := db.GetUserSessionByToken("token1")
	assert.Nil(t, err)
	assert.Equal(t, session.Token, session2.Token)
	assert.Equal(t, session.Username, session2.Username)
	assert.True(t, session.CreatedAt.Equal(session2.CreatedAt))
	assert.True(t, session.ExpiresAt.Equal(session2.ExpiresAt))

	db.DeleteUserSession(session.Id)
	session2, err = db.GetUserSessionByToken("token1")
	assert.Nil(t, err)
	assert.Nil(t, session2)
}

func TestTruncateUserSessions(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	session := UserSession{Token: "token1", Username: "Bertha", CreatedAt: time.Now()}
	db.CreateUserSession(&session)
	db.TruncateUserSessions()
	session2, err := db.GetUserSessionByToken("token1")
	assert.Nil(t, err)
	assert.Nil(t, session2)
}

func TestForgetAccounts(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()
	settings, _ := db.GetEventSettings()
	settings.Name, settings.AdminPassword = "Event", "lost password"
	assert.Nil(t, db.UpdateEventSettings(settings))
	_, err := db.CreateUser("anna", "password-of-anna", RoleAdmin)
	assert.Nil(t, err)
	assert.Nil(t, db.CreateUserSession(&UserSession{Token: "x", Username: "anna"}))
	assert.Nil(t, db.ForgetAccounts())
	users, _ := db.GetAllUsers()
	sessions, _ := db.GetAllUserSessions()
	assert.Empty(t, users)
	assert.Empty(t, sessions)
	settings, _ = db.GetEventSettings()
	assert.Equal(t, "Event", settings.Name)
	assert.Empty(t, settings.AdminPassword)
}

func TestBrowserSessionInUseDoesNotExpire(t *testing.T) {
	now, day := time.Now(), 24*time.Hour
	session := UserSession{CreatedAt: now.Add(-100 * day), LastSeenAt: now.Add(-29 * day)}
	assert.False(t, session.Expired(now))
	session.LastSeenAt = now.Add(-31 * day)
	assert.True(t, session.Expired(now))
	// A record without a last use counts from when it was made, and a fixed end stays one.
	assert.False(t, (&UserSession{CreatedAt: now.Add(-29 * day)}).Expired(now))
	assert.True(t, (&UserSession{CreatedAt: now.Add(-31 * day)}).Expired(now))
	assert.True(t, (&UserSession{CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(-day)}).Expired(now))
}
