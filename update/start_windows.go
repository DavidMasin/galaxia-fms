package update

import (
	"os/exec"
	"syscall"
)

// goOn lets a program run on after the one that started it. Galaxia FMS is a console program: it gets a console of its
// own, which it closes by itself.
func goOn(command *exec.Cmd) {
	const createNewConsole, createNewProcessGroup = 0x00000010, 0x00000200
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole | createNewProcessGroup}
}
