package join

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a command's black window off the screen of whoever sits at this computer.
func hideWindow(command *exec.Cmd) { command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
