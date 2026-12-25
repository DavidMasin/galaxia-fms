package main

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/autostart"
	"github.com/DavidMasin/galaxia-fms/camera"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const firewallRule = "Galaxia cameras"

func prepareAgent(agent *camera.Agent) {
	self := agent.Program
	agent.Autostart = func() bool { return autostart.IsSet(runValue) }
	agent.SetAutostart = func(on bool) error { return setAutostart(self, on) }
	agent.OpenFirewall = func() error { return openFirewall(self) }
	agent.FirewallIsOpen = func() bool { return firewallIsOpen(self, false) }
}

func firewallIsOpen(program string, everywhere bool) bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`, registry.QUERY_VALUE)
	if err != nil {
		return true // Nobody can tell, and a false alarm would send a person looking for nothing.
	}
	defer key.Close()
	names, _ := key.ReadValueNames(0)
	rules := []string{}
	for _, name := range names {
		if rule, _, err := key.GetStringValue(name); err == nil {
			rules = append(rules, rule)
		}
	}
	return lets(rules, program, everywhere)
}

// openFirewall lets the cameras in from the networks this computer is on, whatever kind Windows takes them for. Windows
// asks an administrator once. What Windows itself set up for this program goes first: it blocks a program whose first
// question was closed.
func openFirewall(program string) error {
	if firewallIsOpen(program, true) {
		return nil
	}
	commands := []string{`netsh advfirewall firewall delete rule name=all program="` + program + `"`}
	for _, need := range firewallNeeds {
		commands = append(commands, `netsh advfirewall firewall add rule name="`+firewallRule+`" program="`+program+
			`" dir=in action=allow profile=any remoteip=localsubnet protocol=`+need.protocol+
			` localport=`+strings.Join(need.ports, ","))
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
		if firewallIsOpen(program, true) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("the permission did not come through")
}
