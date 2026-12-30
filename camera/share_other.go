//go:build !windows

package camera

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// ownFolder is where clips go until somebody chooses another folder.
func shareOwnFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	return filepath.Join(home, "Videos", "Galaxia clips")
}

func sharePlaces() []sharePlace {
	found := []sharePlace{{"Galaxia clips", shareOwnFolder()}}
	if home, err := os.UserHomeDir(); err == nil {
		found = append(found, sharePlace{"Home", home})
	}
	for _, pattern := range []string{"/media/*/*", "/run/media/*/*", "/Volumes/*"} {
		drives, _ := filepath.Glob(pattern)
		for _, drive := range drives {
			found = append(found, sharePlace{filepath.Base(drive), drive})
		}
	}
	return found
}

func showInFolder(path string) error { return exec.Command("xdg-open", filepath.Dir(path)).Start() }

// lowest lets everything else on this computer go first.
func lowestPriority(process *os.Process) {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, process.Pid, 19)
}
