package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An installed Galaxia is started from its programs' folder, where nothing may be written. A database named without a
// folder, as in "-db practice.db", belongs with the rest of the data.
func TestADatabaseNamedWithoutAFolderIsInTheDataFolder(t *testing.T) {
	before, err := os.Getwd()
	require.NoError(t, err)
	dataDir := model.DataDir
	t.Cleanup(func() {
		require.NoError(t, os.Chdir(before))
		model.DataDir = dataDir
	})
	programs, data := t.TempDir(), filepath.Join(t.TempDir(), "data")
	require.NoError(t, os.Chdir(programs))

	for given, want := range map[string]string{
		defaultEventDbPath:                  filepath.Join(data, "event.db"),
		"practice.db":                       filepath.Join(data, "practice.db"),
		filepath.Join("events", "one.db"):   filepath.Join(data, "events", "one.db"),
		filepath.Join(programs, "whole.db"): filepath.Join(programs, "whole.db"),
	} {
		path := given
		require.NoError(t, useDataFolder(data, &path))
		assert.Equal(t, want, path, given)
		assert.DirExists(t, filepath.Dir(path), given)
	}

	// A database that an older Galaxia left in the working folder is not taken silently for gone.
	var said bytes.Buffer
	log.SetOutput(&said)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	require.NoError(t, os.WriteFile(filepath.Join(programs, "older.db"), []byte("x"), 0o600))
	older := "older.db"
	require.NoError(t, useDataFolder(data, &older))
	assert.Equal(t, filepath.Join(data, "older.db"), older)
	assert.Contains(t, said.String(), "There is a older.db in ")
	said.Reset()
	fresh := "fresh.db"
	require.NoError(t, useDataFolder(data, &fresh))
	assert.Empty(t, said.String())

	// Without a data folder nothing changes: the name is taken from the working folder.
	path := "practice.db"
	model.DataDir = dataDir
	require.NoError(t, useDataFolder("", &path))
	assert.Equal(t, "practice.db", path)
}
