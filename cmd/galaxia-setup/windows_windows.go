package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/autostart"
	"github.com/DavidMasin/galaxia-fms/update"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\`
	// runName is the driver station program's line among the programs that start at sign-in.
	runName = "Galaxia Driver Station"
)

func defaultFolders(kind update.Kind) (root, data string) {
	if kind == update.DriverStationPc {
		// Of one user, so that neither installing nor updating asks for an administrator.
		local, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
		return filepath.Join(local, "Programs", "Galaxia"), filepath.Join(local, "Galaxia")
	}
	programs, _ := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	data, _ = windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	return filepath.Join(programs, "Galaxia"), filepath.Join(data, "Galaxia")
}

func currentUser() string {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return user.User.Sid.String()
}

func validUser(user string) bool {
	_, err := windows.StringToSid(user)
	return err == nil && strings.HasPrefix(user, "S-1-")
}

// asAdministrator starts this program again as administrator when it is not, and says whether it did.
func asAdministrator(arguments []string) (bool, error) {
	if windows.GetCurrentProcessToken().IsElevated() {
		return false, nil
	}
	if quiet {
		return false, errors.New("installing on the field computer needs an administrator: start this from an " +
			"administrator's command prompt")
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	quoted := make([]string, len(arguments))
	for i, argument := range arguments {
		quoted[i] = syscall.EscapeArg(argument)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	line, err := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return false, err
	}
	if windows.ShellExecute(0, verb, file, line, nil, windows.SW_SHOWNORMAL) != nil {
		return false, errors.New("nothing was installed: Windows' question has to be answered with Yes, since the " +
			"programs go to a folder that only an administrator can change")
	}
	return true, nil
}

func system(name string) string {
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		folder = `C:\Windows\System32`
	}
	return filepath.Join(folder, name)
}

// command runs one of Windows' own programs without a window.
func command(program string, environment []string, arguments ...string) error {
	run := exec.Command(system(program), arguments...)
	run.Env = append(os.Environ(), environment...)
	run.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if output, err := run.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", program, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func powershell(script string, environment ...string) error {
	return command(`WindowsPowerShell\v1.0\powershell.exe`, environment, "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", "$ErrorActionPreference = 'Stop'; "+script)
}

// protect keeps a data folder to its user, administrators and Windows. It holds the field's passwords, and everybody
// on the computer can read what is made in C:\ProgramData otherwise. It belongs to the administrators afterwards, so
// that somebody who made the folder first gets no say in it.
func protect(folder, user string) error {
	const administrators, windowsItself = "*S-1-5-32-544", "*S-1-5-18"
	if err := command("icacls.exe", nil, folder, "/setowner", administrators, "/Q"); err != nil {
		return err
	}
	return command("icacls.exe", nil, folder, "/inheritance:r", "/grant:r", administrators+":(OI)(CI)F",
		windowsItself+":(OI)(CI)F", "*"+user+":(OI)(CI)M", "/Q")
}

type shortcut struct {
	name, app, icon string
	menuOnly        bool   // Not on the desktop.
	command         string // Instead of "start" with the app.
}

func shortcuts(kind update.Kind) []shortcut {
	if kind == update.DriverStationPc {
		return []shortcut{{name: "Galaxia Driver Station", app: "ds", icon: "ds.ico"},
			{name: "Galaxia Guard", app: "guard", icon: "ds.ico", menuOnly: true},
			{name: goBackTitle, icon: "ds.ico", menuOnly: true, command: "back"}}
	}
	return []shortcut{{name: "Galaxia Field", app: "field", icon: "field.ico"},
		{name: "Galaxia FMS", app: "fms", icon: "fms.ico"},
		{name: "Galaxia Device Setup", app: "devices", icon: "fms.ico", menuOnly: true},
		{name: "Galaxia Guard", app: "guard", icon: "field.ico", menuOnly: true},
		{name: goBackTitle, icon: "field.ico", menuOnly: true, command: "back"}}
}

// shortcutFolders are the Start menu and then the desktop: everybody's for the field computer, whose installation belongs
// to the computer, and the user's own for a driver station computer.
func shortcutFolders(kind update.Kind) []string {
	menu, desk := windows.FOLDERID_CommonPrograms, windows.FOLDERID_PublicDesktop
	if kind == update.DriverStationPc {
		menu, desk = windows.FOLDERID_Programs, windows.FOLDERID_Desktop
	}
	var folders []string
	for _, id := range []*windows.KNOWNFOLDERID{menu, desk} {
		if folder, err := windows.KnownFolderPath(id, 0); err == nil {
			folders = append(folders, folder)
		}
	}
	return folders
}

func settleWindows(installation *update.Installation, user string, start bool) error {
	kind, root := installation.Kind, installation.Root()
	for i, folder := range shortcutFolders(kind) {
		for _, link := range shortcuts(kind) {
			if link.menuOnly && i > 0 {
				continue
			}
			arguments := link.command
			if arguments == "" {
				arguments = "start " + link.app
			}
			err := powershell(`$link = (New-Object -ComObject WScript.Shell).CreateShortcut($env:GALAXIA_LINK); `+
				`$link.TargetPath = $env:GALAXIA_TARGET; $link.Arguments = $env:GALAXIA_ARGUMENTS; `+
				`$link.WorkingDirectory = $env:GALAXIA_ROOT; $link.IconLocation = $env:GALAXIA_ICON; $link.Save()`,
				"GALAXIA_LINK="+filepath.Join(folder, link.name+".lnk"), "GALAXIA_TARGET="+installation.Setup(),
				"GALAXIA_ARGUMENTS="+arguments, "GALAXIA_ROOT="+root,
				"GALAXIA_ICON="+filepath.Join(root, "icons", link.icon))
			if err != nil {
				return fmt.Errorf("the shortcut %s could not be made: %w", link.name, err)
			}
		}
	}
	if err := setStart(installation, user, start); err != nil {
		return err
	}
	if err := openFirewall(installation, ""); err != nil {
		return err
	}
	hive := registry.LOCAL_MACHINE
	if kind == update.DriverStationPc {
		hive = registry.CURRENT_USER
	}
	key, _, err := registry.CreateKey(hive, uninstallKey+"Galaxia "+string(kind), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	for name, value := range map[string]string{
		"DisplayName": "Galaxia (" + kind.Title() + ")", "Publisher": "Galaxia", "InstallLocation": root,
		"DisplayIcon":          filepath.Join(root, "icons", shortcuts(kind)[0].icon),
		"UninstallString":      `"` + installation.Setup() + `" uninstall`,
		"QuietUninstallString": `"` + installation.Setup() + `" uninstall -quiet`,
	} {
		if err = key.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for _, name := range []string{"NoModify", "NoRepair"} {
		if err = key.SetDWordValue(name, 1); err != nil {
			return err
		}
	}
	return nil
}

func setStart(installation *update.Installation, user string, start bool) error {
	if installation.Kind == update.DriverStationPc {
		if !start {
			return autostart.Remove(runName)
		}
		return autostart.Set(runName, `"`+installation.Setup()+`" start ds `+atSignIn)
	}
	if !start {
		_ = command("schtasks.exe", nil, "/Delete", "/TN", taskName, "/F") // It may not be there.
		return nil
	}
	file := filepath.Join(installation.Root(), "task.xml")
	defer os.Remove(file)
	task := signInTask(user, installation.Setup(), "start field "+atSignIn, installation.Root())
	if err := os.WriteFile(file, task, 0o644); err != nil {
		return err
	}
	if err := command("schtasks.exe", nil, "/Create", "/TN", taskName, "/XML", file, "/F"); err != nil {
		return fmt.Errorf("the start with Windows could not be set up: %w", err)
	}
	return nil
}

func unsettleWindows(installation *update.Installation) error {
	err := setStart(installation, "", false)
	if installation.Kind == update.FieldPc {
		closeFirewall()
	}
	for _, folder := range shortcutFolders(installation.Kind) {
		for _, link := range shortcuts(installation.Kind) {
			_ = os.Remove(filepath.Join(folder, link.name+".lnk"))
		}
	}
	hive := registry.LOCAL_MACHINE
	if installation.Kind == update.DriverStationPc {
		hive = registry.CURRENT_USER
	}
	if keyErr := registry.DeleteKey(hive, uninstallKey+"Galaxia "+string(installation.Kind)); keyErr != nil &&
		!errors.Is(keyErr, registry.ErrNotExist) {
		err = errors.Join(err, keyErr)
	}
	return err
}

// removeSelf removes what is left when everything else is gone: this program, which runs, and its folder. Windows does not
// delete a program that runs, but it can be moved out of the way. It goes at the next start of the computer, which only an
// administrator can ask for; otherwise it stays in the folder for temporary files.
// It must not be left under its own name: Galaxia can be installed again before that start, which would then delete the
// new one, and with it every shortcut and the start at sign-in.
func removeSelf(root string) {
	self := filepath.Join(root, update.Program(update.SetupName))
	name := "galaxia-setup-removed-" + rand.Text() + ".exe"
	for _, folder := range []string{os.TempDir(), root} { // The first can be on another drive.
		away := filepath.Join(folder, name)
		if os.Rename(self, away) == nil {
			deleteAtRestart(away)
			break
		}
	}
	if os.Remove(root) != nil {
		deleteAtRestart(root) // Windows leaves a folder with something in it alone, such as a new installation.
	}
}

func deleteAtRestart(path string) {
	name, err := windows.UTF16PtrFromString(path)
	if err == nil {
		_ = windows.MoveFileEx(name, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

// openFirewall lets the programs of the versions on this computer, and of the one about to come, through Windows'
// firewall. It replaces what Windows noted about them itself: an unanswered question leaves a rule that blocks, and that
// would count for more. Only the field computer's setup runs as an administrator, which this needs; the driver station
// app reaches the field without being reached itself.
func openFirewall(installation *update.Installation, coming string) error {
	if installation.Kind != update.FieldPc {
		return nil
	}
	closeFirewall()
	for _, program := range listeningPrograms(installation, coming) {
		_ = command("netsh.exe", nil, "advfirewall", "firewall", "delete", "rule", "name=all", "program="+program)
		if err := command("netsh.exe", nil, "advfirewall", "firewall", "add", "rule", "name="+firewallRule, "dir=in",
			"action=allow", "program="+program, "profile=any"); err != nil {
			return fmt.Errorf("Windows' firewall could not be opened for %s: %w", filepath.Base(program), err)
		}
	}
	return nil
}

func closeFirewall() {
	_ = command("netsh.exe", nil, "advfirewall", "firewall", "delete", "rule", "name="+firewallRule)
}

// tidyFirewall takes away the rules of versions that are gone. The others stay as they are, since Galaxia runs: without
// its rule nobody would reach it, be it for a moment.
func tidyFirewall(installation *update.Installation) {
	if installation.Kind != update.FieldPc {
		return
	}
	show := exec.Command(system("netsh.exe"), "advfirewall", "firewall", "show", "rule", "name="+firewallRule, "verbose")
	show.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	rules, err := show.Output()
	if err != nil {
		return
	}
	for _, program := range strangeRules(string(rules), installation.Root(), listeningPrograms(installation, "")) {
		_ = command("netsh.exe", nil, "advfirewall", "firewall", "delete", "rule", "name="+firewallRule, "program="+program)
	}
}

func showMessage(title, text string, problem bool) {
	style := uint32(windows.MB_ICONINFORMATION)
	if problem {
		style = windows.MB_ICONERROR
	}
	box(title, text, style)
}

func ask(title, text string) bool {
	const yes = 6
	return box(title, text, windows.MB_YESNO|windows.MB_ICONQUESTION) == yes
}

func box(title, text string, style uint32) int32 {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	answer, _ := windows.MessageBox(0, m, t, style|windows.MB_SETFOREGROUND)
	return answer
}
