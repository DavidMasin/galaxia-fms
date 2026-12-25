package stream

import (
	"errors"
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
			if err := command.Start(); err != nil {
				return err
			}
			return command.Process.Release()
		}
	}
	return errors.New("OBS Studio is not installed on this computer. Get it from https://obsproject.com, then press " +
		"this button again")
}
