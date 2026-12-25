package stream

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func obsRunning() (bool, error) {
	command := exec.Command("tasklist", "/FI", "IMAGENAME eq obs64.exe", "/NH", "/FO", "CSV")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.Output()
	return strings.Contains(strings.ToLower(string(output)), "obs64.exe"), err
}

func startObs(options ...string) error {
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam", "steamapps", "common")} {
		for _, name := range []string{"obs-studio", "OBS Studio"} {
			program := filepath.Join(base, name, "bin", "64bit", "obs64.exe")
			if _, err := os.Stat(program); base == "" || err != nil {
				continue
			}
			// OBS looks for its files from the folder it starts in.
			command := exec.Command(program, options...)
			command.Dir = filepath.Dir(program)
			return startApart(command)
		}
	}
	return errors.New("OBS Studio is not installed on this computer. Get it from https://obsproject.com, then press " +
		"this button again")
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
