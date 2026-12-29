package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	serviceName = "GalaxiaJoin"
	title       = "Galaxia Join"

	information, warning, question = 0x40, 0x30, 0x20
	yesNo, yesNoCancel, second     = 0x4, 0x3, 0x100
	yes, no                        = 6, 7
)

// The program runs as the system, so it lies where only administrators can change it, and so does what it keeps.
func programPath() string {
	return filepath.Join(os.Getenv("ProgramFiles"), title, "galaxia-join.exe")
}

func dataFolder() string { return filepath.Join(os.Getenv("ProgramData"), title) }

func shortcutPath() string {
	return filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs", title+".lnk")
}

func messageBox(text string, kind uintptr) uintptr {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	answer, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), kind|0x10000)
	return answer
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// tell shows why something did not work: the program has no console.
func tell(err error) {
	log.Print(err)
	if isService, serviceErr := svc.IsWindowsService(); serviceErr == nil && !isService && os.Getenv("GALAXIA_QUIET") == "" {
		messageBox(strings.ToUpper(err.Error()[:1])+err.Error()[1:]+".", warning)
	}
}

// asAdministrator starts this program again as an administrator, for which Windows asks.
func asAdministrator(arguments string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(self)
	text, _ := windows.UTF16PtrFromString(arguments)
	if err = windows.ShellExecute(0, verb, file, text, nil, windows.SW_HIDE); err != nil {
		return errors.New("nothing was changed: Windows needs an administrator's yes for this program, since it gives this " +
			"computer an address on the robot's network")
	}
	return nil
}

func openPage() error {
	verb, _ := windows.UTF16PtrFromString("open")
	page, _ := windows.UTF16PtrFromString("http://" + join.PageAddress + "/")
	return windows.ShellExecute(0, verb, page, nil, nil, windows.SW_SHOWNORMAL)
}

// interactive is a double click. The browser is opened from here and not by the administrator's part, since it would run
// as one too.
func interactive() error {
	if installed() {
		if !pageAnswers() {
			if messageBox("Galaxia Join is on this computer, but it does not run. Put it on again?", question|yesNo) != yes {
				return nil
			}
		} else {
			switch messageBox("Galaxia Join is on this computer.\n\nYes: see how this computer stands with the field.\n"+
				"No: put this copy on again, or take it off this computer.", question|yesNoCancel) {
			case yes:
				return openPage()
			case no:
				return asAdministrator("change")
			}
			return nil
		}
	}
	if err := asAdministrator("add"); err != nil {
		return err
	}
	if !waitForPage(time.Minute) {
		return errors.New("Galaxia Join did not start on this computer. Open it once more")
	}
	return openPage()
}

// change is the administrator's part of a double click on a computer that has the program.
func change() error {
	switch messageBox("Put this copy of Galaxia Join on this computer again? Do that when the field computer was replaced. "+
		"You compare the code with the field's again.\n\nNo: take it off instead.", question|yesNoCancel|second) {
	case yes:
		if err := add("", ""); err != nil {
			return err
		}
		messageBox("Done. Open Galaxia Join in the Start menu to see the code.", information)
	case no:
		if messageBox("Take Galaxia Join off this computer? It then no longer reaches the robot through the field's network.",
			question|yesNo|second) != yes {
			return nil
		}
		if err := remove(); err != nil {
			return err
		}
		messageBox("Galaxia Join is gone from this computer.", information)
	}
	return nil
}

func installed() bool {
	_, err := os.Stat(programPath())
	return err == nil
}

func run(name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %s (%w)", name, strings.Join(strings.Fields(string(output)), " "), err)
	}
	return nil
}

func add(field, station string) error {
	if !elevated() {
		arguments := "add"
		if field != "" {
			arguments += " -field " + syscall.EscapeArg(field)
		}
		if station != "" {
			arguments += " -station " + syscall.EscapeArg(station)
		}
		return asAdministrator(arguments)
	}
	if err := stopService(false); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !strings.EqualFold(self, programPath()) {
		if err = copyProgram(self, programPath()); err != nil {
			return err
		}
	}
	if err = os.MkdirAll(dataFolder(), 0o700); err != nil {
		return err
	}
	// Anybody may make a folder in ProgramData, so what is there is taken over first. *S-1-5-32-544 are the
	// administrators and *S-1-5-18 is the system, in every language of Windows.
	for _, arguments := range [][]string{{"/setowner", "*S-1-5-32-544", "/T", "/C"}, {"/reset", "/T", "/C"},
		{"/inheritance:r", "/grant:r", "*S-1-5-32-544:(OI)(CI)F", "*S-1-5-18:(OI)(CI)F"}} {
		if err = run("icacls", append([]string{dataFolder()}, arguments...)...); err != nil {
			return err
		}
	}
	if err = join.Prepare(dataFolder(), field, station); err != nil {
		return err
	}
	if err = makeShortcut(); err != nil {
		log.Printf("The shortcut: %v", err)
	}
	return startService()
}

func makeShortcut() error {
	command := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`$link = (New-Object -ComObject WScript.Shell).CreateShortcut($env:GALAXIA_LINK); `+
			`$link.TargetPath = $env:GALAXIA_TARGET; $link.Save()`)
	command.Env = append(os.Environ(), "GALAXIA_LINK="+shortcutPath(), "GALAXIA_TARGET="+programPath())
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return command.Run()
}

func startService() error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		service, err = manager.CreateService(serviceName, programPath(), mgr.Config{DisplayName: title,
			Description: "Lets this computer reach the robot on the field's network, once the field has let it in.",
			StartType:   mgr.StartAutomatic}, "run")
		if err != nil {
			return err
		}
	}
	defer service.Close()
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 2 * time.Second}
	if err = service.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 3600); err != nil {
		return err
	}
	return service.Start()
}

// stopService ends the service, and with remove takes it off.
func stopService(remove bool) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer service.Close()
	status, err := service.Control(svc.Stop)
	if errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
		status, err = service.Query() // It is ending already.
	}
	// It takes off its address first, for which Windows needs a moment.
	for range 200 {
		if err != nil || status.State == svc.Stopped {
			break
		}
		time.Sleep(100 * time.Millisecond)
		status, err = service.Query()
	}
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	if err == nil && status.State != svc.Stopped {
		return errors.New("Galaxia Join runs on this computer and does not stop: restart the computer and try again")
	}
	// The process ends a moment after it said it stopped.
	time.Sleep(300 * time.Millisecond)
	if remove {
		return service.Delete()
	}
	return nil
}

func remove() error {
	if !elevated() {
		return asAdministrator("remove")
	}
	if err := stopService(true); err != nil {
		return err
	}
	var err error
	if _, missing := os.Stat(dataFolder()); missing == nil {
		// It gives the address back when it stops, but not when it was ended by force.
		if err = join.Clear(dataFolder(), join.NewAddresses()); err != nil {
			return err
		}
	}
	err = errors.Join(os.RemoveAll(dataFolder()), os.RemoveAll(shortcutPath()))
	if self, _ := os.Executable(); strings.EqualFold(self, programPath()) {
		// A program cannot delete itself in Windows. Renamed, it no longer counts as installed, and it goes at the next start.
		old := programPath() + ".old"
		_ = os.Remove(old)
		if renamed := os.Rename(programPath(), old); renamed != nil {
			return errors.Join(err, renamed)
		}
		path, _ := windows.UTF16PtrFromString(old)
		return errors.Join(err, windows.MoveFileEx(path, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT))
	}
	return errors.Join(err, os.RemoveAll(filepath.Dir(programPath())))
}

// takeSelfOff is for the service itself, whose page was asked for it: another copy goes on when this one has ended.
func takeSelfOff(string) error {
	command := exec.Command(programPath(), "remove")
	command.Env = append(os.Environ(), "GALAXIA_QUIET=1")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return command.Start()
}

func copyProgram(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

type service struct{ folder, field string }

func (s service) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- runUntilStopped(ctx, s.folder, s.field) }()
	changes <- svc.Status{State: svc.Running, Accepts: accepts}
	for {
		select {
		case err := <-done:
			if err != nil {
				log.Printf("The program ended: %v", err)
				return false, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				changes <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending, WaitHint: 10000}
				stop()
			}
		}
	}
}

func serve(folder, field string) error {
	if isService, err := svc.IsWindowsService(); err != nil || !isService {
		return errors.Join(err, runInForeground(folder, field))
	}
	if file, err := os.OpenFile(filepath.Join(folder, "join.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(file)
	}
	return svc.Run(serviceName, service{folder, field})
}
