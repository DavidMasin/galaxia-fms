//go:build !windows

package main

import (
	"errors"
	"os"
)

// canFlash is left to the operating system elsewhere: writing a device that needs root fails and says so.
func canFlash() bool {
	return true
}

func relaunchElevated() bool {
	return false
}

// listDisks finds no disks by itself outside Windows: give the device with -disk, such as /dev/sdb.
func listDisks() ([]sdCard, error) {
	return nil, errors.New("on this system give the card's device with -disk, such as -disk /dev/sdb")
}

func flashDisk(d sdCard, imagePath string) error {
	target, err := os.OpenFile(d.id, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(writeImage(target, imagePath), target.Close())
}
