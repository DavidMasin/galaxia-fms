//go:build !windows

package studiolink

import (
	"os"
	"os/exec"
	"path/filepath"
)

// findCommand looks through the PATH, but never in the folder that this program happens to run in.
func findCommand() (string, error) {
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(folder) {
			continue
		}
		path := filepath.Join(folder, "doglog")
		if about, err := os.Stat(path); err == nil && about.Mode().IsRegular() && about.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	return "", ErrNotInstalled
}

func apart(*exec.Cmd, bool) {}
