package main

import (
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
)

func TestNetworkPath(t *testing.T) {
	for _, path := range []string{`\\10.0.100.5\Galaxia`, `//10.0.100.5/Galaxia/fms`, `\\?\UNC\fieldpc\Galaxia`} {
		assert.True(t, networkPath(path), path)
	}
	for _, path := range []string{`C:\Galaxia shared`, `G:\Galaxia FMS`, `\\?\C:\Galaxia`, `\\.\COM3`, `\Galaxia`, ""} {
		assert.False(t, networkPath(path), path)
	}
	assert.True(t, mayRunFrom(filepath.Join(t.TempDir(), "galaxia-field.yaml"), true))
}
