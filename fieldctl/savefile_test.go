package fieldctl

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "galaxia-field.yaml")
	assert.NoError(t, WriteFileAtomic(path, []byte("first"), 0o600))
	assert.NoError(t, WriteFileAtomic(path, []byte("second"), 0o600))
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, "second", string(data))
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1, "no temporary file is left behind")
}
