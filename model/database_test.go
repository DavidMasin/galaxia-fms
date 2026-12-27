// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package model

import (
	"github.com/stretchr/testify/assert"
	"os"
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
