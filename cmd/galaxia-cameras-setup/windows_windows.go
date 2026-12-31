package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"
)

func programsFolder() string {
	local, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return filepath.Join(local, "Programs", "Galaxia cameras")
}

// strangers are the folders that camera programs run from, other than the installed ones, which end when they are asked
// to. One that was started by hand has its cameras and ports as long as its window is open.
func (job *Job) strangers() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	folders := []string{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if name != "galaxia-camera.exe" && name != "galaxia-stream.exe" {
			continue
		}
		folder := filepath.Dir(programPath(entry.ProcessID))
		if folder != "." && !strings.EqualFold(folder, filepath.Dir(job.installed())) && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return folders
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

// makeShortcuts puts the pages on the desktop and in the Start menu. The setup page's starts the program too, for when
// somebody has ended it.
func makeShortcuts(job *Job, receive bool) error {
	menu, menuErr := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	desk, deskErr := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err := errors.Join(menuErr, deskErr); err != nil {
		return err
	}
	const cameras, camerasSetup = "Galaxia Cameras.url", "Galaxia Camera Setup.lnk"
	err := shortcut(filepath.Join(menu, camerasSetup), job.installed())
	if receive {
		page := "[InternetShortcut]\r\nURL=" + camerasPage + "\r\nIconFile=" + job.installed() + "\r\nIconIndex=0\r\n"
		for _, folder := range []string{menu, desk} {
			err = errors.Join(err, os.WriteFile(filepath.Join(folder, cameras), []byte(page), 0o644))
		}
		return err
	}
	// The cameras page is only on the driver station computer; this one may have been taken for it before.
	_ = os.Remove(filepath.Join(menu, cameras))
	_ = os.Remove(filepath.Join(desk, cameras))
	return errors.Join(err, shortcut(filepath.Join(desk, camerasSetup), job.installed()))
}

func shortcut(link, program string) error {
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	command := exec.Command(filepath.Join(folder, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", `$ErrorActionPreference = 'Stop'; `+
			`$link = (New-Object -ComObject WScript.Shell).CreateShortcut($env:GALAXIA_LINK); `+
			`$link.TargetPath = $env:GALAXIA_TARGET; $link.Arguments = 'start'; $link.WindowStyle = 7; $link.Save()`)
	command.Env = append(os.Environ(), "GALAXIA_LINK="+link, "GALAXIA_TARGET="+program)
	command.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if output, err := command.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(output)) + " " + err.Error())
	}
	return nil
}

func openPage(page string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", page).Start()
}

func showMessage(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _ = windows.MessageBox(0, m, t, windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
