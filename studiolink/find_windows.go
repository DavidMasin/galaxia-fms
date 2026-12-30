package studiolink

import (
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	createNoWindow       = 0x08000000
	createBreakawayOfJob = 0x01000000
	studioProgram        = "doglog-studio.exe"
)

// findCommand gives Studio's own program. What Windows finds as "doglog" is bin\doglog.cmd beside it, which hands its
// arguments on to that program; a .cmd reads them again as a shell does, so it is never started from here.
func findCommand() (string, error) {
	var folders []string
	for _, place := range []string{"LOCALAPPDATA", "ProgramFiles"} {
		if folder := os.Getenv(place); folder != "" {
			folders = append(folders, filepath.Join(folder, "DogLog Studio"))
		}
	}
	// Installed somewhere else. The registry too, as this program may have started before Studio was installed.
	for _, bin := range append(filepath.SplitList(os.Getenv("PATH")), userPath()...) {
		if about, err := os.Stat(filepath.Join(bin, "doglog.cmd")); err == nil && about.Mode().IsRegular() {
			folders = append(folders, filepath.Dir(filepath.Clean(bin)))
		}
	}
	for _, folder := range folders {
		if !filepath.IsAbs(folder) {
			continue
		}
		path := filepath.Join(folder, studioProgram)
		if about, err := os.Stat(path); err == nil && about.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", ErrNotInstalled
}

func userPath() []string {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	value, _, err := key.GetStringValue("Path")
	if err != nil {
		return nil
	}
	if expanded, err := registry.ExpandString(value); err == nil {
		value = expanded
	}
	return strings.Split(value, ";")
}

// apart lets a Studio that this starts go on when this program ends, and keeps a console from flashing up.
func apart(command *exec.Cmd, leave bool) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if leave {
		command.SysProcAttr.CreationFlags |= createBreakawayOfJob
	}
}
