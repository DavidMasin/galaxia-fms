//go:build !windows

package camera

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func HideWindow(*exec.Cmd) {}

// startChild starts a program that ends when this one does; the service manager sees to that here.
func startChild(command *exec.Cmd) error { return command.Start() }

// devicesMark changes when a camera is plugged in or pulled out.
func devicesMark() string {
	paths, _ := filepath.Glob("/dev/v4l/by-*/*")
	targets := []string{}
	for _, path := range paths {
		target, _ := os.Readlink(path)
		targets = append(targets, path+" "+target)
	}
	return strings.Join(targets, "\n")
}

// stepBack lets every other program on this computer go first; what this one starts does so too.
func stepBack() { _ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 19) }
