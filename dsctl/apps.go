package dsctl

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"
)

// The programs the driver station screen holds.
const (
	DriverStationExe = "DriverStation.exe"
	ElasticExe       = "elastic_dashboard.exe"
	// The stop panel's window title, by which it is found to be placed.
	PanelTitle = "Galaxia Stops"
)

// FindDriverStation returns where the FRC Driver Station is installed, or "".
func FindDriverStation() string {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		path := filepath.Join(base, "FRC Driver Station", DriverStationExe)
		if base != "" && fileExists(path) {
			return path
		}
	}
	return ""
}

// FindElastic returns the newest Elastic that WPILib installed, or one installed on its own, or "".
func FindElastic() string {
	public := os.Getenv("PUBLIC")
	if public == "" {
		public = `C:\Users\Public`
	}
	years, _ := filepath.Glob(filepath.Join(public, "wpilib", "*", "elastic", ElasticExe))
	sort.Sort(sort.Reverse(sort.StringSlice(years)))
	if len(years) > 0 {
		return years[0]
	}
	for _, base := range []string{os.Getenv("LocalAppData"), os.Getenv("ProgramFiles")} {
		for _, folder := range []string{"elastic", "Elastic", filepath.Join("Programs", "elastic")} {
			path := filepath.Join(base, folder, ElasticExe)
			if base != "" && fileExists(path) {
				return path
			}
		}
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// EnsureRunning starts the program if it has no window, and waits for one.
func EnsureRunning(path, exeName string, wait time.Duration) (*Window, error) {
	if window := FindWindow(exeName); window != nil {
		return window, nil
	}
	if path == "" {
		return nil, fmt.Errorf("%s is not installed where it usually is; set its place in Settings", exeName)
	}
	command := exec.Command(path)
	command.Dir = filepath.Dir(path)
	if err := command.Start(); err != nil {
		return nil, err
	}
	go func() { _ = command.Wait() }()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		if window := FindWindow(exeName); window != nil {
			// A window that has only just appeared is often still sizing itself.
			time.Sleep(700 * time.Millisecond)
			return window, nil
		}
	}
	return nil, fmt.Errorf("%s started but showed no window", exeName)
}
