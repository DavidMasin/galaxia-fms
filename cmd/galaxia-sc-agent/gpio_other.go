//go:build !linux

package main

import "errors"

// openLamp only works on Linux, where the Pi's pins are.
func openLamp(pin int, activeLow bool) (lamp, error) {
	return nil, errors.New("the robot signal light only works on the Pi")
}
