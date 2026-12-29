package camera

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func knownFolder(id *windows.KNOWNFOLDERID) string {
	folder, _ := windows.KnownFolderPath(id, 0)
	return folder
}

// ownFolder is where clips go until somebody chooses another folder.
func shareOwnFolder() string {
	videos := knownFolder(windows.FOLDERID_Videos)
	if videos == "" {
		videos, _ = os.UserHomeDir()
	}
	return filepath.Join(videos, "Galaxia clips")
}

func sharePlaces() []sharePlace {
	found := []sharePlace{{"Galaxia clips", shareOwnFolder()}}
	for _, one := range []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{{"Desktop", windows.FOLDERID_Desktop}, {"Videos", windows.FOLDERID_Videos}, {"Documents", windows.FOLDERID_Documents}} {
		if path := knownFolder(one.id); path != "" {
			found = append(found, sharePlace{one.name, path})
		}
	}
	drives, _ := windows.GetLogicalDrives()
	for i := range 26 {
		if drives&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		name := "Drive " + root[:2]
		letter, err := windows.UTF16PtrFromString(root)
		if err == nil && windows.GetDriveType(letter) == windows.DRIVE_REMOVABLE {
			name = "Thumb drive " + root[:2]
		}
		found = append(found, sharePlace{name, root})
	}
	return found
}

// showInFolder opens Windows' own window of the folder, with the file chosen. Its command line is not like that of other
// programs, so it is written here whole; a path on Windows cannot have a quotation mark in it.
func showInFolder(path string) error {
	command := exec.Command("explorer.exe")
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return command.Start()
}

// lowest lets everything else on this computer go first.
func lowestPriority(process *os.Process) {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(process.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(handle)
	_ = windows.SetPriorityClass(handle, windows.IDLE_PRIORITY_CLASS)
}
