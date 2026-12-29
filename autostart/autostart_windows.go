package autostart

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os/exec"
	"path/filepath"
	"syscall"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// Set lets the command line run at each sign-in, under a name that people see in Windows' settings.
func Set(name, command string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(name, command)
}

// Remove takes it away again.
func Remove(name string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil // Nothing has ever been set to start for this user.
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(name); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// IsSet says whether something starts under a name.
func IsSet(name string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetStringValue(name)
	return err == nil
}

// Detached starts a program that goes on without a window when this one ends.
func Detached(program string, arguments ...string) error {
	command := exec.Command(program, arguments...)
	command.Dir = filepath.Dir(program)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
