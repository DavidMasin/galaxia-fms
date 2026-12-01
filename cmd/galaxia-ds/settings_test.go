package main

import (
	"github.com/stretchr/testify/assert"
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
