//go:build !windows

package main

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/camera"
)

// Only Windows needs these: on Linux the service manager starts the program (see field-devices/camera/pi/install.sh).

func prepareAgent(*camera.Agent) {}

func setAutostart(string, bool) error { return errors.ErrUnsupported }

func startDetached(string, ...string) error { return errors.ErrUnsupported }

func firewallIsOpen() bool { return true }
