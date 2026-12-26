package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"testing"
)

func TestFmsAccessTakesTheTokenGalaxiaLeft(t *testing.T) {
	folder := t.TempDir()
	profile := &Profile{Fms: FmsSettings{Exe: filepath.Join(folder, "galaxia-fms.exe")}}
	assert.Empty(t, profile.FmsAccess().Token)
	assert.Nil(t, os.WriteFile(filepath.Join(folder, fmsTokenFile), []byte("gfms_left\n"), 0o600))
	assert.Equal(t, "gfms_left", profile.FmsAccess().Token)
	assert.Empty(t, profile.Fms.Token, "it is not written into the setup")
	profile.Fms.Token = "gfms_own"
	assert.Equal(t, "gfms_own", profile.FmsAccess().Token)
}
