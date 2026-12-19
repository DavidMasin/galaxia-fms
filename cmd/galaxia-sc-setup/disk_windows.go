package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	fsctlLockVolume           = 0x00090018
	fsctlDismountVolume       = 0x00090020
	ioctlDiskUpdateProperties = 0x00070140
)

// canFlash says whether this program may write to a disk, which on Windows takes an administrator.
func canFlash() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// relaunchElevated starts this program again as administrator, in a window of its own, and says whether it did.
func relaunchElevated() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	args := make([]string, 0, len(os.Args))
	for _, arg := range os.Args[1:] {
		args = append(args, syscall.EscapeArg(arg))
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	line, _ := windows.UTF16PtrFromString(strings.Join(args, " "))
	dir, _ := os.Getwd()
	cwd, _ := windows.UTF16PtrFromString(dir)
	return windows.ShellExecute(0, verb, file, line, cwd, windows.SW_SHOWNORMAL) == nil
}

// The disks, in one PowerShell call: removable or USB ones only, never the disk Windows runs from.
const listDisksScript = `$ErrorActionPreference = 'SilentlyContinue'
$found = @(Get-CimInstance Win32_DiskDrive | ForEach-Object {
  $d = Get-Disk -Number $_.Index
  $letters = (Get-Partition -DiskNumber $_.Index | Where-Object DriveLetter |
    ForEach-Object { [string]$_.DriveLetter + ':' }) -join ' '
  [pscustomobject]@{ Number = [int]$_.Index; Model = [string]$_.Model; Size = [int64]$d.Size;
    Media = [string]$_.MediaType; Interface = [string]$_.InterfaceType;
    System = [bool]($d.IsSystem -or $d.IsBoot); Letters = [string]$letters }
})
ConvertTo-Json -Compress -InputObject $found`

func listDisks() ([]sdCard, error) {
	output, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", listDisksScript).Output()
	if err != nil {
		return nil, fmt.Errorf("listing the disks: %w", err)
	}
	var found []struct {
		Number    int
		Model     string
		Size      int64
		Media     string
		Interface string
		System    bool
		Letters   string
	}
	if err := json.Unmarshal(output, &found); err != nil {
		return nil, fmt.Errorf("listing the disks: %w", err)
	}
	var disks []sdCard
	for _, d := range found {
		removable := strings.Contains(strings.ToLower(d.Media), "removable") || strings.EqualFold(d.Interface, "USB")
		// A card bigger than 512 GB is more likely a backup drive than an SD card.
		if d.System || !removable || d.Size <= 0 || d.Size > 512e9 {
			continue
		}
		disks = append(disks, sdCard{id: strconv.Itoa(d.Number), model: strings.TrimSpace(d.Model), size: d.Size,
			letters: d.Letters})
	}
	return disks, nil
}

func ioctl(handle windows.Handle, code uint32) error {
	var returned uint32
	return windows.DeviceIoControl(handle, code, nil, 0, nil, 0, &returned, nil)
}

// flashDisk writes the image to the disk. Windows lets nobody write over a volume it has mounted, so the card's
// volumes are taken off first and its partition table cleared; it finds the new ones once the write ends.
func flashDisk(d sdCard, imagePath string) error {
	var held []windows.Handle
	defer func() {
		for _, handle := range held {
			windows.CloseHandle(handle)
		}
	}()
	for _, letter := range strings.Fields(d.letters) {
		name, _ := windows.UTF16PtrFromString(`\\.\` + strings.TrimSuffix(letter, `\`))
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		held = append(held, handle)
		if err := ioctl(handle, fsctlLockVolume); err != nil {
			return fmt.Errorf("drive %s is in use (a window or a program has a file open on it): close it and "+
				"try again", letter)
		}
		ioctl(handle, fsctlDismountVolume)
	}

	// diskpart's "clean" takes the partition table off, so that nothing is mounted while the image goes on.
	script := filepath.Join(os.TempDir(), "galaxia-sc-setup-diskpart.txt")
	if err := os.WriteFile(script, []byte("select disk "+d.id+"\r\nclean\r\n"), 0o644); err == nil {
		exec.Command("diskpart", "/s", script).Run()
		os.Remove(script)
	}

	name, _ := windows.UTF16PtrFromString(`\\.\PhysicalDrive` + d.id)
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH, 0)
	if err != nil {
		return fmt.Errorf("opening disk %s: %w", d.id, err)
	}
	target := os.NewFile(uintptr(handle), `\\.\PhysicalDrive`+d.id)
	err = writeImage(target, imagePath)
	ioctl(handle, ioctlDiskUpdateProperties)
	return errors.Join(err, target.Close())
}
