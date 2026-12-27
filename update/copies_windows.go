package update

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

func runningCopies() []Copy {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var copies []Copy
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := nameOf(windows.UTF16ToString(entry.ExeFile[:]))
		if name == "" || entry.ProcessID == windows.GetCurrentProcessId() {
			continue
		}
		if path := programPath(entry.ProcessID); path != "" {
			copies = append(copies, Copy{Id: entry.ProcessID, Name: name, Folder: filepath.Dir(path)})
		}
	}
	return copies
}

func programPath(id uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if windows.QueryFullProcessImageName(process, 0, &buffer[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

// Close closes the program as its window's X would, without its question, and ends it if it stays. It says whether it
// is gone.
func (one *Copy) Close() bool {
	gone := func() bool { return programPath(one.Id) == "" }
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return false
	}
	for _, arguments := range [][]string{{}, {"/F"}} {
		command := exec.Command(filepath.Join(folder, "taskkill.exe"), append(arguments, "/PID", strconv.Itoa(int(one.Id)))...)
		command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		_ = command.Run()
		if waitFor(5*time.Second, gone) {
			return true
		}
	}
	return false
}
