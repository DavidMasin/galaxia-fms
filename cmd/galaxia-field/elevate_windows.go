package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// relaunchElevated starts the app again as administrator, which setting the network adapter's address needs, and
// says whether it did. If Windows refuses (David presses No), the app carries on and that one step will say why.
func relaunchElevated() bool {
	if windows.GetCurrentProcessToken().IsElevated() {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	args, _ := windows.UTF16PtrFromString(strings.Join(quoteArgs(os.Args[1:]), " "))
	dir, _ := os.Getwd()
	cwd, _ := windows.UTF16PtrFromString(dir)
	return windows.ShellExecute(0, verb, file, args, cwd, windows.SW_SHOWNORMAL) == nil
}

func quoteArgs(args []string) []string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = syscall.EscapeArg(arg)
	}
	return quoted
}

// onAnotherComputer says whether a folder is another computer's: by its share's path, or on a drive letter given to one.
func onAnotherComputer(folder string) bool {
	if networkPath(folder) {
		return true
	}
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(folder) + `\`)
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_REMOTE
}

// showError puts a message box up, since the app has no console of its own.
func showError(title, message string) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	_, _, _ = messageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

// askYesNo puts a question up and says whether Yes was pressed.
func askYesNo(title, message string) bool {
	user32 := windows.NewLazySystemDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	// MB_YESNO | MB_ICONQUESTION | MB_SETFOREGROUND; IDYES is 6.
	answer, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x4|0x20|0x10000)
	return answer == 6
}
