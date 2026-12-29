//go:build !windows

package camera

import (
	"os"
	"syscall"
)

// runLast lets a program have only what of the processor hardly anything else wants.
func runLast(process *os.Process) {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, process.Pid, 19)
}
