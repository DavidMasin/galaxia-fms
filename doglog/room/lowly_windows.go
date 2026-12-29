package room

import (
	"golang.org/x/sys/windows"
	"log"
)

func lowly(program string, arguments []string) (string, []string) { return program, arguments }

// lower gives a program that just started the priority of a screen saver: it runs only while no other wants the processor.
func lower(pid int) {
	process, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err == nil {
		err = windows.SetPriorityClass(process, windows.IDLE_PRIORITY_CLASS)
		_ = windows.CloseHandle(process)
	}
	if err != nil {
		log.Printf("Could not lower the priority of what makes smaller films: %v", err)
	}
}
