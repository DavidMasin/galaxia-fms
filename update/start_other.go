//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

func goOn(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
