package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const (
	label     = "galaxia.join"
	target    = "system/" + label
	plistPath = "/Library/LaunchDaemons/" + label + ".plist"
	folder    = "/Library/Application Support/Galaxia Join"
	logPath   = "/Library/Logs/galaxia-join.log"
	plist     = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + label + `</string>
	<key>ProgramArguments</key><array><string>` + folder + `/galaxia-join</string><string>run</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>ThrottleInterval</key><integer>2</integer>
	<key>StandardErrorPath</key><string>` + logPath + `</string>
</dict>
</plist>
`
	whereItSays = "see what is in " + logPath
)

func dataFolder() string { return filepath.Join(folder, "data") }

func programPath() string { return filepath.Join(folder, "galaxia-join") }

func serviceFits() error { return nil }

func loaded() bool { return exec.Command("/bin/launchctl", "print", target).Run() == nil }

func startService() error {
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return err
	}
	// One that was switched off by hand stays off otherwise.
	_ = run("/bin/launchctl", "enable", target)
	return run("/bin/launchctl", "bootstrap", "system", plistPath)
}

func stopService() error {
	if !loaded() {
		return nil
	}
	if err := run("/bin/launchctl", "bootout", target); err != nil && loaded() {
		return err
	}
	// It may take a moment longer than the command, and one that is still there cannot be started anew.
	for deadline := time.Now().Add(10 * time.Second); loaded() && time.Now().Before(deadline); {
		time.Sleep(200 * time.Millisecond)
	}
	return nil
}

// forgetService is also for the service itself, which ends with it: the command goes on alone, away from what ends.
func forgetService() error {
	if err := os.RemoveAll(plistPath); err != nil {
		return err
	}
	_ = os.Remove(logPath)
	if !loaded() {
		return nil
	}
	command := exec.Command("/bin/launchctl", "bootout", target)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command.Start()
}

func removeFolders() error { return os.RemoveAll(folder) }

func openPage() { _ = exec.Command("/usr/bin/open", page).Run() }
