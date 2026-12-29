package camera

import (
	"golang.org/x/sys/windows"
	"os"
)

// runLast lets a program have only what of the processor nothing else wants.
func runLast(process *os.Process) {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(process.Pid))
	if err != nil {
		return
	}
	_ = windows.SetPriorityClass(handle, windows.IDLE_PRIORITY_CLASS)
	_ = windows.CloseHandle(handle)
}
