// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package model

import (
	"bytes"
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenUnreachableDatabase(t *testing.T) {
	_, err := OpenDatabase("nonexistentdir/test.db")
	assert.NotNil(t, err)
}

func setupTestDb(t *testing.T) *Database {
	return SetupTestDb(t)
}

func useTestDataDir(t *testing.T) {
	previous := DataDir
	DataDir = t.TempDir()
	t.Cleanup(func() { DataDir = previous })
}

func TestBackupThatFailsLeavesNoFile(t *testing.T) {
	db := setupTestDb(t)
	useTestDataDir(t)
	assert.Nil(t, db.Close())

	_, err := db.Backup("Event", "test")
	assert.NotNil(t, err)
	files, err := os.ReadDir(DataPath(backupsDir))
	assert.Nil(t, err)
	assert.Empty(t, files)
}

func TestBackupOfAnEventWithAnyName(t *testing.T) {
	db := setupTestDb(t)
	useTestDataDir(t)

	path, err := db.Backup(`Finals: 27/12 "A\B" é`, "post_match")
	assert.Nil(t, err)
	assert.Equal(t, DataPath(backupsDir), filepath.Dir(path))
	assert.Regexp(t, `^Finals__27_12__A_B__é_\d{14}_post_match\.db$`, filepath.Base(path))
	assert.FileExists(t, path)
}

// A power cut can leave any part of the file unwritten.
func TestDamagedDatabaseIsAnErrorAndNotACrash(t *testing.T) {
	db := setupTestDb(t)
	for i := 1; i <= 200; i++ {
		assert.Nil(t, db.CreateTeam(&Team{Id: i, Name: strings.Repeat("name ", 20)}))
	}
	assert.Nil(t, db.Close())
	whole, err := os.ReadFile(db.Path)
	assert.Nil(t, err)

	page := os.Getpagesize()
	for name, contents := range map[string][]byte{
		"first quarter only": whole[:len(whole)/4],
		"nothing but zeros":  make([]byte, len(whole)),
		"zeros after start":  append(bytes.Clone(whole[:2*page]), make([]byte, len(whole)-2*page)...),
		"another file":       bytes.Repeat([]byte("not a database\n"), 2000),
	} {
		path := filepath.Join(t.TempDir(), "event.db")
		assert.Nil(t, os.WriteFile(path, contents, 0644))
		_, err := OpenDatabase(path)
		assert.ErrorIs(t, err, ErrDamagedDatabase, name)
		if err != nil {
			assert.Contains(t, err.Error(), path, name)
		}

		// The file is let go of, so that another can be put in its place.
		assert.Nil(t, os.WriteFile(path, whole, 0644))
		again, err := OpenDatabase(path)
		if assert.Nil(t, err, name) {
			assert.Nil(t, again.Close())
		}
	}
}
