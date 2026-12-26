package main

import (
	"golang.org/x/sys/windows"
	"log"
)

// runAheadOfOthers lets the FMS go first when the processor is full. It enables and stops the robots, and other programs
// on the same computer, such as the field cameras' video, otherwise delay the arena loop. The FMS needs a few percent of
// one core, so the others hardly notice. Above normal is enough; high could hold up Windows itself.
func runAheadOfOthers() {
	if err := windows.SetPriorityClass(windows.CurrentProcess(), windows.ABOVE_NORMAL_PRIORITY_CLASS); err != nil {
		log.Printf("Windows did not let the FMS go ahead of other programs: %v", err)
	}
}
