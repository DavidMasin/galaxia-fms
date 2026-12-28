package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"io"
	"os"
	"os/exec"
	"strings"
)

const (
	program  = "/usr/local/sbin/galaxia-guard"
	unitPath = "/etc/systemd/system/galaxia-guard.service"
	unit     = `[Unit]
Description=Galaxia guard (which computers of the field may open this one)
After=network.target

[Service]
ExecStart=/usr/local/sbin/galaxia-guard run
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
`
)

func dataFolder() string { return "/var/lib/galaxia-guard" }

func serve(folder, field string) error { return runInForeground(folder, field) }

func interactive() error {
	return errors.New("use: sudo galaxia-guard install, confirm CODE, status or remove")
}

func systemctl(arguments ...string) error {
	if output, err := exec.Command("systemctl", arguments...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %s (%w)", arguments[0], strings.TrimSpace(string(output)), err)
	}
	return nil
}

func install(field string) error {
	if os.Geteuid() != 0 {
		return errors.New("this needs sudo")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	_ = systemctl("stop", "galaxia-guard")
	if self != program {
		if err = copyProgram(self, program); err != nil {
			return err
		}
	}
	if err = guard.FollowAnew(dataFolder(), field); err != nil {
		return err
	}
	if err = os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return err
	}
	if err = systemctl("daemon-reload"); err != nil {
		return err
	}
	return systemctl("enable", "--now", "galaxia-guard")
}

func uninstall() error {
	if os.Geteuid() != 0 {
		return errors.New("this needs sudo")
	}
	_ = systemctl("disable", "--now", "galaxia-guard")
	return errors.Join(clearFirewall(), removeFile(unitPath), removeFile(program), os.RemoveAll(dataFolder()),
		guard.RemoveViewers(guard.ViewersPath()))
}

func removeFile(path string) error {
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func copyProgram(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if err = errors.Join(err, target.Close()); err != nil {
		return err
	}
	return os.Rename(to+".new", to)
}
