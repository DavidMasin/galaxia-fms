package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	serviceName = "GalaxiaGuard"
	title       = "Galaxia guard"
	// Not one of the guard's own rules, which come and go with the list.
	triesRule = "Galaxia guard's tries"
)

// The program runs as the system, so it lies where only administrators can change it, and so does what it keeps.
func programPath() string {
	return filepath.Join(os.Getenv("ProgramFiles"), "Galaxia Guard", "galaxia-guard.exe")
}

func dataFolder() string { return filepath.Join(os.Getenv("ProgramData"), "Galaxia Guard") }

func messageBox(text string, kind uintptr) uintptr {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	answer, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), kind|0x10000)
	return answer
}

// interactive is a double click.
func interactive() error {
	const information, warning, question, yesNo, secondButton, yes = 0x40, 0x30, 0x20, 0x4, 0x100, 6
	if !windows.GetCurrentProcessToken().IsElevated() {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		verb, _ := windows.UTF16PtrFromString("runas")
		file, _ := windows.UTF16PtrFromString(self)
		// Windows asks for an administrator; a No there is an answer as well.
		_ = windows.ShellExecute(0, verb, file, nil, nil, windows.SW_HIDE)
		return nil
	}
	if installed() {
		status, err := guard.ReadStatus(dataFolder())
		if err != nil {
			status.Problem = err.Error()
		}
		if err == nil && status.State != "" && !status.Confirmed {
			return confirm(status)
		}
		text := describe(status) + "\n\nPut this copy of the guard on and ask the field again?"
		if messageBox(text, question|yesNo|secondButton) != yes {
			return offerRemoval()
		}
	}
	if err := install(""); err != nil {
		messageBox("The guard could not be put on this computer: "+err.Error(), warning)
		return err
	}
	status := waitForField()
	if status.State != "" && !status.Confirmed {
		return confirm(status)
	}
	messageBox(describe(status), information)
	return nil
}

// offerRemoval is how a person at this computer gets out of any list, whatever the field says.
func offerRemoval() error {
	const information, warning, question, yesNo, secondButton, yes = 0x40, 0x30, 0x20, 0x4, 0x100, 6
	if messageBox("Take the guard off this computer? Every computer of the field can then open it as before.",
		question|yesNo|secondButton) != yes {
		return nil
	}
	if err := uninstall(); err != nil {
		messageBox("The guard could not be taken off: "+err.Error(), warning)
		return err
	}
	messageBox("The guard is gone.", information)
	return nil
}

// confirm asks the person at this computer about the code.
func confirm(status guard.Status) error {
	const warning, question, yesNo, secondButton, yes = 0x30, 0x20, 0x4, 0x100, 6
	if messageBox(describe(status)+"\n\nDoes the field computer show the same code?", question|yesNo|secondButton) != yes {
		messageBox("Then this computer follows no field. Run galaxia-guard again to compare once more. If the codes "+
			"differ, do not let this computer in: another computer may be answering in the field's place.", warning)
		return offerRemoval()
	}
	if err := guard.Confirm(dataFolder(), status.Code); err != nil {
		messageBox(err.Error(), warning)
		return err
	}
	messageBox("Done. Who can open this computer is now chosen on the field computer.", 0x40)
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

func install(field string) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("this needs an administrator")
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
	if err = guard.FollowAnew(dataFolder(), field); err != nil {
		return err
	}
	_ = run("netsh", "advfirewall", "firewall", "delete", "rule", "name="+triesRule)
	if err = run("netsh", "advfirewall", "firewall", "add", "rule", "name="+triesRule, "dir=in", "action=allow",
		"profile=any", "protocol=TCP", "localport="+strconv.Itoa(guard.TryPort), "program="+programPath()); err != nil {
		return err
	}
	return startService()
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
			Description: "Keeps other computers of the field out of this one, as the field computer's list says.",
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
	for range 100 {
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
		return errors.New("the guard that runs does not stop")
	}
	// The process ends a moment after it said it stopped.
	time.Sleep(300 * time.Millisecond)
	if remove {
		return service.Delete()
	}
	return nil
}

func uninstall() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("this needs an administrator")
	}
	if err := stopService(true); err != nil {
		return err
	}
	_ = run("netsh", "advfirewall", "firewall", "delete", "rule", "name="+triesRule)
	err := errors.Join(clearFirewall(), os.RemoveAll(dataFolder()), guard.RemoveViewers(guard.ViewersPath()))
	if self, _ := os.Executable(); strings.EqualFold(self, programPath()) {
		// A program cannot delete itself in Windows; it goes at the next start.
		path, _ := windows.UTF16PtrFromString(programPath())
		return errors.Join(err, windows.MoveFileEx(path, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT))
	}
	return errors.Join(err, os.RemoveAll(filepath.Dir(programPath())))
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
				log.Printf("The guard ended: %v", err)
				return false, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				changes <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				stop()
			}
		}
	}
}

func serve(folder, field string) error {
	if isService, err := svc.IsWindowsService(); err != nil || !isService {
		return errors.Join(err, runInForeground(folder, field))
	}
	if file, err := os.OpenFile(filepath.Join(folder, "guard.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(file)
	}
	return svc.Run(serviceName, service{folder, field})
}
