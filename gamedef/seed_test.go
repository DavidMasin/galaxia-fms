package gamedef

import (
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestSeedUpdates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "games")
	registry := NewRegistry(dir)
	shipped := func(files map[string]string) fstest.MapFS {
		result := fstest.MapFS{"games.go": {Data: []byte("package games")}}
		for name, content := range files {
			result[name] = &fstest.MapFile{Data: []byte(content)}
		}
		return result
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "none"
		}
		return string(data)
	}
	first := shipped(map[string]string{"plain/game.yaml": "1", "changed/game.yaml": "1", "deleted/game.yaml": "1"})
	assert.NoError(t, registry.SeedUpdates(first))
	assert.Equal(t, "none", read("games.go"))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "changed", "game.yaml"), []byte("mine"), 0644))
	assert.NoError(t, os.RemoveAll(filepath.Join(dir, "deleted")))
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "own"), 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "own", "game.yaml"), []byte("own"), 0644))

	second := shipped(map[string]string{"plain/game.yaml": "2", "changed/game.yaml": "2", "deleted/game.yaml": "2",
		"added/game.yaml": "2", "own/game.yaml": "2"})
	for range 2 {
		assert.NoError(t, registry.SeedUpdates(second))
		assert.Equal(t, "2", read("plain/game.yaml"))
		assert.Equal(t, "mine", read("changed/game.yaml"))
		assert.Equal(t, "none", read("deleted/game.yaml"))
		assert.Equal(t, "2", read("added/game.yaml"))
		assert.Equal(t, "own", read("own/game.yaml"), "a game made here that a newer program also has")
	}
}
