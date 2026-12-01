//go:build !windows

package fieldctl

import (
	"os/exec"
	"syscall"
)

// detach lets the FMS outlive the app.
func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
