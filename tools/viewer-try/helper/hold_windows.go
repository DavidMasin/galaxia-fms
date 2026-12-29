package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"time"
)

const processSuspendResume = 0x0800

// hold stops whole programs. What it leaves out of a real sleep: the network cards do not go away, and the clock is not
// set anew.
func hold(length time.Duration, pids []uint32) error {
	ntdll := windows.NewLazySystemDLL("ntdll.dll")
	var held []windows.Handle
	defer func() {
		for _, process := range held {
			_, _, _ = ntdll.NewProc("NtResumeProcess").Call(uintptr(process))
			_ = windows.CloseHandle(process)
		}
	}()
	for _, pid := range pids {
		process, err := windows.OpenProcess(processSuspendResume, false, pid)
		if err != nil {
			return fmt.Errorf("program %d: %w", pid, err)
		}
		if status, _, _ := ntdll.NewProc("NtSuspendProcess").Call(uintptr(process)); status != 0 {
			_ = windows.CloseHandle(process)
			return fmt.Errorf("program %d cannot be stopped: %x", pid, status)
		}
		held = append(held, process)
	}
	time.Sleep(length)
	return nil
}
