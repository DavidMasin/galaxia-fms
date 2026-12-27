package secrets

import (
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFolderAndFiles(t *testing.T) {
	Base = filepath.Join(t.TempDir(), "user")
	defer func() { Base = "" }()
	field, other := t.TempDir(), t.TempDir()
	path, err := FieldAppTokenPath(field)
	assert.Nil(t, err)
	assert.Equal(t, filepath.Join(Base, "private"), filepath.Dir(path))
	same, _ := FieldAppTokenPath(field + string(filepath.Separator) + ".")
	assert.Equal(t, path, same)
	different, _ := FieldAppTokenPath(other)
	assert.NotEqual(t, path, different)

	assert.Nil(t, os.WriteFile(path, []byte("old"), 0o644))
	assert.Nil(t, Write(path, []byte("new")))
	data, _ := os.ReadFile(path)
	assert.Equal(t, "new", string(data))
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestShareHolding(t *testing.T) {
	shares := map[string]string{"Galaxia": `C:\Galaxia`, "Stick": `E:\`, "Printer": ""}
	for path, share := range map[string]string{
		`C:\Galaxia\event.db`: "Galaxia", `c:\galaxia\fms\event.db`: "Galaxia", `E:\event.db`: "Stick",
		`C:\Galaxia2\event.db`: "", `C:\Users\Field\event.db`: "",
	} {
		assert.Equal(t, share, shareHolding(shares, path), path)
	}
}

func TestSharedAsOfAFolderThatIsNot(t *testing.T) {
	assert.Empty(t, SharedAs(filepath.Join(t.TempDir(), "event.db")))
}
