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

// hideWindow keeps a console program the app runs often, such as arp, from flashing a window open.
func hideWindow(command *exec.Cmd) {
	const createNoWindow = 0x08000000
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
