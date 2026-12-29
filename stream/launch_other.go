//go:build !windows

package stream

import (
	"errors"
	"os/exec"
	"syscall"
)

func obsRunning() (bool, error) {
	var none *exec.ExitError
	err := exec.Command("pgrep", "-x", "obs").Run()
	if errors.As(err, &none) {
		return false, nil
	}
	return err == nil, err
}

func obsProgram() string {
	program, _ := exec.LookPath("obs")
	return program
}

func startObs(options ...string) error {
	command := exec.Command(obsProgram(), options...)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }() // Else it would still seem to run once it is closed.
	return nil
}

// ByHand says that a person started this program in a window of its own.
func ByHand() bool { return false }

// OpenPage shows the page in the person's browser.
func OpenPage() error { return nil }

func freeSpace(folder string) (uint64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(folder, &disk); err != nil {
		return 0, err
	}
	return disk.Bavail * uint64(disk.Bsize), nil
}

// inBackground keeps a program out of the way of everything else. Only Windows has a way to say so beforehand; the
// computer at the field runs Windows.
func inBackground(*exec.Cmd) {}
