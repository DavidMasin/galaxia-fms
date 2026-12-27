package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bbolterrors "go.etcd.io/bbolt/errors"
)

func TestADamagedEventIsToldAndNotAPanic(t *testing.T) {
	// Windows keeps a file that failed to open locked until the program ends, so it cannot be cleaned up or used again.
	folder, err := os.MkdirTemp("", "galaxia-damaged")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	path := filepath.Join(folder, "event.db")
	arena, err := openArena(path)
	require.NoError(t, err)
	require.NoError(t, arena.Database.Close())
	whole, err := os.ReadFile(path)
	require.NoError(t, err)

	for name, damaged := range map[string][]byte{
		"zeros":        make([]byte, len(whole)),
		"no pages":     append(bytes.Clone(whole[:2*4096]), bytes.Repeat([]byte{0xa5}, len(whole)-2*4096)...),
		"cut":          whole[:len(whole)/3],
		"another file": []byte("this is no event"),
	} {
		t.Run(name, func(t *testing.T) {
			damagedPath := filepath.Join(folder, name+".db")
			require.NoError(t, os.WriteFile(damagedPath, damaged, 0o600))
			_, err := openArena(damagedPath)
			require.Error(t, err)
			assert.NotContains(t, cannotStart(damagedPath, err), "Earlier ones are in")
		})
	}
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "before updates", "2026-12-27 20-00-00 to 1.2.0"), 0o700))
	assert.Contains(t, cannotStart(path, os.ErrInvalid), filepath.Join(folder, "before updates"))
	assert.Contains(t, cannotStart(path, bbolterrors.ErrTimeout), "running already")
}
