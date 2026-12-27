package guard

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// ViewersPath is where the guard leaves the addresses that may look at this computer's cameras, for the camera program
// to read. Its folder is one that only the system changes and everybody on this computer reads.
func ViewersPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramFiles"), "Galaxia Guard", "camera-viewers.json")
	}
	return "/var/lib/galaxia-camera-viewers.json"
}

// ReadViewers returns the addresses in the file, and none when there is no file or it does not read.
func ReadViewers(path string) []string {
	var viewers []string
	if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &viewers) != nil {
		return nil
	}
	return viewers
}

// setViewers leaves the camera program its list. No list from the field leaves the last one.
func (guard *Guard) setViewers(viewers []string) error {
	if guard.ViewersFile == "" || viewers == nil || slices.Equal(ReadViewers(guard.ViewersFile), viewers) {
		return nil
	}
	if len(viewers) == 0 {
		return RemoveViewers(guard.ViewersFile)
	}
	if err := write(guard.ViewersFile, viewers); err != nil {
		return err
	}
	return os.Chmod(guard.ViewersFile, 0o644)
}

// RemoveViewers takes the list away: then nobody looks but this computer, and whom the camera program was told of itself.
func RemoveViewers(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
