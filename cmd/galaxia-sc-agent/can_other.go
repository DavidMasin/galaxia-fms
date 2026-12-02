//go:build !linux

package main

import (
	"context"
	"errors"
)

// readCan only works on Linux, where the robot's CAN buses are network interfaces.
func readCan(ctx context.Context, found func(volts float64, from string)) error {
	<-ctx.Done()
	return errors.New("CAN is only read on Linux")
}
