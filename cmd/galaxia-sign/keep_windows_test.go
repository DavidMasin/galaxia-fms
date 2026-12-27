package main

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
)

func TestWindowsKeepsThePassword(t *testing.T) {
	const name = "Galaxia signing key, test"
	t.Cleanup(func() { forgetPassword(name) })
	forgetPassword(name)
	assert.Empty(t, keptPassword(name))
	path := filepath.Join(t.TempDir(), "key.json")
	require.NoError(t, firstTimeKept(path, name))
	key, err := readKey(path)
	require.NoError(t, err)
	_, err = key.open(keptPassword(name))
	assert.NoError(t, err)

	before := keptPassword(name)
	assert.Error(t, firstTimeKept(filepath.Join(t.TempDir(), "other.json"), name), "it would lose the first key's")
	assert.Equal(t, before, keptPassword(name))
}
