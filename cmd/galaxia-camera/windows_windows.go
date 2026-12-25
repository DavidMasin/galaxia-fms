package main

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/camera"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue     = "Galaxia cameras"
	firewallRule = "Galaxia cameras"
)

func prepareAgent(agent *camera.Agent) {
	self := agent.Program
	agent.Autostart = func() bool {
		key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
		if err != nil {
			return false
		}
		defer key.Close()
		_, _, err = key.GetStringValue(runValue)
		return err == nil
	}
	agent.SetAutostart = func(on bool) error { return setAutostart(self, on) }
	agent.OpenFirewall = func() error { return openFirewall(self) }
}

// setAutostart lets the program start when this user signs in. That is the way that needs no administrator, and a
// program that runs before anyone signs in could not open the cameras on every computer.
func setAutostart(program string, on bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if on {
		return key.SetStringValue(runValue, `"`+program+`" start -hidden`)
	}
	if err := key.DeleteValue(runValue); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// startDetached starts a program that goes on without a window when this one ends.
func startDetached(program string, arguments ...string) error {
	command := exec.Command(program, arguments...)
	command.Dir = filepath.Dir(program)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

func firewallIsOpen() bool {
	command := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name="+firewallRule)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return command.Run() == nil
}

// openFirewall lets the cameras in from the networks this computer is on. Windows asks an administrator once. What
// Windows itself set up for this program goes first: it blocks a program whose first question was closed, and a block
// is stronger than a permission.
func openFirewall(program string) error {
	if firewallIsOpen() {
		return nil
	}
	commands := []string{`netsh advfirewall firewall delete rule name=all program="` + program + `"`}
	for _, protocol := range []string{"TCP", "UDP"} {
		commands = append(commands, `netsh advfirewall firewall add rule name="`+firewallRule+
			`" dir=in action=allow profile=any remoteip=localsubnet protocol=`+protocol+` localport=8791`)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	arguments, err := windows.UTF16PtrFromString("/c " + strings.Join(commands, " & "))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, arguments, nil, windows.SW_HIDE); err != nil {
		return errors.New("the permission was not given")
	}
	for range 40 {
		if firewallIsOpen() {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("the permission did not come through")
}
