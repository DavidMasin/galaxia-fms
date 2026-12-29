package load

import (
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// ObsRuns says whether OBS runs on this computer.
func ObsRuns() (bool, error) {
	// Asked every few seconds while OBS is closed, so without starting a program for it.
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(list)
	process := windows.ProcessEntry32{}
	process.Size = uint32(unsafe.Sizeof(process))
	for err = windows.Process32First(list, &process); err == nil; err = windows.Process32Next(list, &process) {
		if strings.EqualFold(windows.UTF16ToString(process.ExeFile[:]), "obs64.exe") {
			return true, nil
		}
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		err = nil
	}
	return false, err
}

var getSystemTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")

// processor is how long this computer's processors had something to do, and how long there was in all, since it started.
func processor() (busy, all time.Duration, err error) {
	var idle, kernel, user windows.Filetime
	if ok, _, err := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user))); ok == 0 {
		return 0, 0, err
	}
	length := func(span windows.Filetime) time.Duration {
		return time.Duration(int64(span.HighDateTime)<<32|int64(span.LowDateTime)) * 100
	}
	all = length(kernel) + length(user) // The kernel's time has the idle time in it.
	return all - length(idle), all, nil
}

// Background makes a program, before it starts, stay out of the way of everything else on this computer.
func Background(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.IDLE_PRIORITY_CLASS}
}
