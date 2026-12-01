package fieldctl

import (
	"os/exec"
	"syscall"
)

// detach starts the FMS in a console window of its own, where its log can be read, and lets it outlive the app.
func detach(command *exec.Cmd) {
	const createNewConsole = 0x00000010
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
}
