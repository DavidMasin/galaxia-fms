package main

import (
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"testing"
)

func TestDeviceId(t *testing.T) {
	assert.Equal(t, "ds-field-laptop-2", deviceId("FIELD_Laptop 2"))
	assert.Equal(t, "ds-panel", deviceId(""))
	assert.LessOrEqual(t, len(deviceId("a-very-long-computer-name-that-goes-on-and-on-and-on")), 40)
}

func TestSettingsKeepTheirToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-ds.yaml")
	first, err := loadSettings(path)
	assert.Nil(t, err)
	assert.NotEmpty(t, first.Token)
	assert.Equal(t, "R1", first.Station)
	again, err := loadSettings(path)
	assert.Nil(t, err)
	assert.Equal(t, first.Token, again.Token)
}

func TestAStationTypedByHandIsRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-ds.yaml")
	assert.Nil(t, os.WriteFile(path, []byte("station: \" b2 \"\n"), 0o600))
	loaded, err := loadSettings(path)
	assert.Nil(t, err)
	assert.Equal(t, "B2", loaded.Station)

	assert.Nil(t, os.WriteFile(path, []byte("station: blue\n"), 0o600))
	loaded, err = loadSettings(path)
	assert.Nil(t, err)
	assert.Equal(t, "R1", loaded.Station)

	for _, wrong := range []string{"", "R4", "X1", "R12"} {
		_, ok := normalizeStation(wrong)
		assert.False(t, ok, wrong)
	}
}
