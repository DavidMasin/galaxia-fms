package main

import (
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const ipUnicastInterface = 31

// Keeps a connection on one adapter, whatever the routes say.
func stayOnAdapter(index int) func(string, string, syscall.RawConn) error {
	return func(_, _ string, connection syscall.RawConn) error {
		var failed error
		err := connection.Control(func(handle uintptr) {
			// Windows wants the adapter's number in network byte order here.
			failed = syscall.SetsockoptInt(syscall.Handle(handle), syscall.IPPROTO_IP, ipUnicastInterface,
				int(int32(bits.ReverseBytes32(uint32(index)))))
		})
		if err != nil {
			return err
		}
		return failed
	}
}

const ruleName = "Galaxia relay (robot to Tailscale)"

// Lets the robots' addresses, and nobody else, reach this program. Windows asks for an administrator once.
func openFirewall() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	exists := func() bool {
		output, err := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name="+ruleName, "verbose").Output()
		return err == nil && strings.Contains(strings.ToLower(string(output)), strings.ToLower(program))
	}
	if exists() {
		return nil
	}
	fmt.Println("Windows will ask to allow a change: it opens the firewall for the robot, once.")
	arguments := fmt.Sprintf(`advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d `+
		`remoteip=%s-%s program="%s" profile=any`, ruleName, listenPort, firstRobot, lastRobot, program)
	quoted := strings.ReplaceAll(arguments, "'", "''")
	err = exec.Command("powershell", "-NoProfile", "-Command",
		"Start-Process netsh -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList '"+quoted+"'").Run()
	if err != nil {
		return err
	}
	if !exists() {
		return fmt.Errorf("the rule was not added")
	}
	return nil
}
