package update

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// programs are the names a program may be started by, and its file.
var programs = map[string]string{"field": "galaxia-field", "fms": "galaxia-fms", "ds": "galaxia-ds",
	"devices": "galaxia-device-setup", "guard": "galaxia-guard",
	"join": "galaxia-join"}

// Process is a program that was started here.
type Process struct {
	command *exec.Cmd
	exited  chan struct{}
}

func (process *Process) running() bool {
	select {
	case <-process.exited:
		return false
	default:
		return true
	}
}

func (process *Process) kill() {
	_ = process.command.Process.Kill()
	select {
	case <-process.exited:
	case <-time.After(5 * time.Second):
	}
}

// Start starts a program ("field", "fms" or "ds") of the version in use. It goes on when this program ends.
func (installation *Installation) Start(name string, arguments ...string) (*Process, error) {
	file, ok := programs[name]
	if !ok {
		return nil, fmt.Errorf("there is no program %q", name)
	}
	folder := installation.VersionFolder(installation.Current)
	command := exec.Command(filepath.Join(folder, Program(file)), arguments...)
	command.Dir = folder
	if installation.watching {
		command.Env = append(os.Environ(), watchedVariable+"=1")
	}
	goOn(command)
	if err := command.Start(); err != nil {
		return nil, err
	}
	process := &Process{command: command, exited: make(chan struct{})}
	go func() {
		_ = command.Wait()
		close(process.exited)
	}()
	return process, nil
}

// watchedVariable tells a program that galaxia-setup watches whether it starts.
const watchedVariable = "GALAXIA_WATCHED"

// Watched says that a change of version started this program: if it cannot start it has to end at once, since the version
// before then comes back, and not wait on a message for somebody to read it.
func Watched() bool {
	return os.Getenv(watchedVariable) != ""
}

// HandOver is for the start of a program of an installation: when the version in use is another one, as for a
// shortcut on the taskbar that still leads to the old one, it starts that and says so, and the caller ends. An old
// version must not run on the data of the new one by mistake.
func HandOver(name string) bool {
	installation, version := Find()
	if installation == nil || installation.Current == version {
		return false
	}
	if _, err := installation.Start(name, os.Args[1:]...); err != nil {
		log.Printf("Version %s is in use but does not start (%v); this is %s", installation.Current, err, version)
		return false
	}
	return true
}

// RefreshSetup puts this version's own galaxia-setup in the installation's root, where the one of the version before
// may still be. That one can be running (it has just started this program), so it tries for a while.
func (installation *Installation) RefreshSetup() {
	fresh, err := os.ReadFile(filepath.Join(installation.VersionFolder(installation.Current), Program(SetupName)))
	if err != nil {
		return
	}
	if old, err := os.ReadFile(installation.Setup()); err == nil && bytes.Equal(old, fresh) {
		return
	}
	for range 30 {
		if err = writeProgram(installation.Setup(), fresh); err == nil {
			log.Printf("Updated %s", installation.Setup())
			return
		}
		time.Sleep(10 * time.Second)
	}
	log.Printf("%s stays as it was: %v", installation.Setup(), err)
}

func writeProgram(path string, data []byte) error {
	if err := writeFile(path, data); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}
