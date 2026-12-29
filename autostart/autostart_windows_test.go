package autostart

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows/registry"
)

func TestSetAndRemove(t *testing.T) {
	name := "Galaxia test " + t.Name() // Its own, so that what really starts here stays.
	t.Cleanup(func() { _ = Remove(name) })
	assert.False(t, IsSet(name))
	assert.Nil(t, Remove(name), "nothing to take away is no mistake")
	assert.Nil(t, Set(name, `cmd /c "exit 1"`))
	assert.Nil(t, Set(name, `cmd /c "exit 0"`))
	assert.True(t, IsSet(name))
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	assert.Nil(t, err)
	defer key.Close()
	command, _, err := key.GetStringValue(name)
	assert.Nil(t, err)
	assert.Equal(t, `cmd /c "exit 0"`, command, "the newest one counts")
	assert.Nil(t, Remove(name))
	assert.False(t, IsSet(name))
}

func TestDetached(t *testing.T) {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	written := filepath.Join(t.TempDir(), "written")
	assert.Nil(t, Detached(shell, "/c", "mkdir", written))
	assert.Eventually(t, func() bool {
		_, err := os.Stat(written)
		return err == nil
	}, 10*time.Second, 50*time.Millisecond)
	assert.NotNil(t, Detached(filepath.Join(t.TempDir(), "none.exe")))
}
