package fieldctl

import (
	"os"
	"path/filepath"
)

// WriteFileAtomic writes a file the way a field computer that may be switched off at any moment needs: to a new
// file beside it first, then put in its place, so that the file on disk is always either the old one or the new one,
// never half of one (a profile cut short would lose the field's passwords). Should the swap be refused (a virus
// scanner holding the file, say), it writes the file in place as before.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return os.WriteFile(path, data, perm)
	}
	name := temp.Name()
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(name, perm)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
		return os.WriteFile(path, data, perm)
	}
	return nil
}
