//go:build !windows

package main

import "github.com/DavidMasin/galaxia-fms/camera"

// Only Windows needs this: on Linux the service manager starts the program (see field-devices/camera/pi/install.sh).

func prepareAgent(*camera.Agent) {}
