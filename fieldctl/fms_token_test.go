package fieldctl

import (
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
)

func TestFmsAccessTakesTheTokenGalaxiaLeft(t *testing.T) {
	secrets.Base = t.TempDir()
	defer func() { secrets.Base = "" }()
	folder := t.TempDir()
	profile := &Profile{Fms: FmsSettings{Exe: filepath.Join(folder, "galaxia-fms.exe")}}
	assert.Empty(t, profile.FmsAccess().Token)
	path, err := secrets.FieldAppTokenPath(folder)
	assert.Nil(t, err)
	assert.Nil(t, secrets.Write(path, []byte("gfms_left\n")))
	assert.Equal(t, "gfms_left", profile.FmsAccess().Token)
	assert.Empty(t, profile.Fms.Token, "it is not written into the setup")
	profile.Fms.Token = "gfms_own"
	assert.Equal(t, "gfms_own", profile.FmsAccess().Token)
}
