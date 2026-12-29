package stream

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func obsRunning() (bool, error) {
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

// obsProgram finds OBS where its installer or Steam put it.
func obsProgram() string {
	folders := []string{}
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\OBS Studio`, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		if folder, _, err := key.GetStringValue(""); err == nil && folder != "" {
			folders = append(folders, folder)
		}
		_ = key.Close()
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam", "steamapps", "common")} {
		folders = append(folders, filepath.Join(base, "obs-studio"), filepath.Join(base, "OBS Studio"))
	}
	for _, folder := range folders {
		program := filepath.Join(folder, "bin", "64bit", "obs64.exe")
		if _, err := os.Stat(program); err == nil && filepath.IsAbs(program) {
			return program
		}
	}
	return ""
}

func startObs(options ...string) error {
	command := exec.Command(obsProgram(), options...)
	// OBS looks for its files from the folder it starts in.
	command.Dir = filepath.Dir(command.Path)
	return startApart(command)
}

// ByHand says that a person started this program in a window of its own, and not the camera program without one.
func ByHand() bool {
	window, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	return window != 0 && windows.IsWindowVisible(windows.HWND(window))
}

// OpenPage shows the page in the person's browser.
func OpenPage() error {
	page, err := windows.UTF16PtrFromString(fmt.Sprintf("http://localhost:%d", DefaultPort))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, page, nil, nil, windows.SW_SHOWNORMAL)
}

func freeSpace(folder string) (uint64, error) {
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil)
	return free, err
}

// inBackground keeps a program out of the way of everything else on this computer.
func inBackground(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.IDLE_PRIORITY_CLASS}
}

// startApart starts a program as if the person had opened it from the desktop. The camera program may have started this
// one, and Windows then ends everything that this one started together with the camera program: OBS would go away in the
// middle of a stream.
func startApart(command *exec.Cmd) error {
	var id uint32
	if _, err := windows.GetWindowThreadProcessId(windows.GetShellWindow(), &id); err == nil && id != 0 {
		desktop, err := windows.OpenProcess(windows.PROCESS_CREATE_PROCESS|windows.PROCESS_DUP_HANDLE, false, id)
		if err == nil {
			defer windows.CloseHandle(desktop)
			command.SysProcAttr = &syscall.SysProcAttr{ParentProcess: syscall.Handle(desktop),
				CreationFlags: windows.CREATE_NO_WINDOW} // The desktop has no console for a console program to share.
			if command.Start() == nil {
				return command.Process.Release()
			}
			// Not allowed, as with a desktop that runs with more rights. Better OBS in the ordinary way than none.
			again := exec.Command(command.Path, command.Args[1:]...)
			again.Dir = command.Dir
			command = again
		}
	}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
