package main

import (
	"errors"
	"os"
	"os/exec"
)

const (
	unitName = "galaxia-join.service"
	unitPath = "/etc/systemd/system/" + unitName
	unit     = `[Unit]
Description=Galaxia Join: lets this computer reach the robot on the field's network, once the field has let it in
After=network.target

[Service]
ExecStart=/usr/local/bin/galaxia-join run
Restart=on-failure
RestartSec=2
# It changes an address and asks the network who has one, and needs nothing else of root's.
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW CAP_DAC_OVERRIDE
PrivateTmp=true
ProtectHome=true

[Install]
WantedBy=multi-user.target
`
	whereItSays = "see what \"systemctl status galaxia-join\" says"
)

func dataFolder() string { return "/var/lib/galaxia-join" }

func programPath() string { return "/usr/local/bin/galaxia-join" }

// serviceFits says before anything is changed whether this Linux can keep the program running.
func serviceFits() error {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("this Linux does not run systemd, which would keep the program running. Start it yourself while you " +
			"are at the field: sudo ./galaxia-join run. Its page is then " + page)
	}
	if _, err := exec.LookPath("ip"); err != nil {
		return errors.New("this program needs the command ip: install the package iproute2")
	}
	return nil
}

func startService() error {
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return err
	}
	// SELinux, where it is on, wants to know that this is a program.
	if restore, err := exec.LookPath("restorecon"); err == nil {
		_ = run(restore, programPath(), unitPath)
	}
	return errors.Join(run("systemctl", "daemon-reload"), run("systemctl", "enable", unitName),
		run("systemctl", "restart", unitName))
}

func stopService() error {
	if _, err := os.Stat(unitPath); err != nil {
		return nil
	}
	return run("systemctl", "stop", unitName)
}

func forgetService() error {
	if _, err := os.Stat(unitPath); err != nil {
		return nil
	}
	return errors.Join(run("systemctl", "disable", unitName), os.Remove(unitPath), run("systemctl", "daemon-reload"))
}

func removeFolders() error { return nil }

func openPage() {
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		_ = exec.Command("xdg-open", page).Start()
	}
}
