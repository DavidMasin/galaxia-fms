package dsctl

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The programs the driver station screen holds.
const (
	// The FIRST Driver Station, which replaced NI's FRC Driver Station, and the FRC Driver Station before it.
	FirstDriverStationExe = "FirstDriverStation.exe"
	DriverStationExe      = "DriverStation.exe"
	ElasticExe            = "elastic_dashboard.exe"
	// The stop panel's window title, by which it is found to be placed.
	PanelTitle = "Galaxia Stops"
	// The strip's, for the same reason.
	StripTitle = "Galaxia Strip"
)

// driverStationInstalls are where the Driver Station installers put it, the FIRST Driver Station first.
var driverStationInstalls = []struct{ folder, exe string }{
	{"FIRST Driver Station", FirstDriverStationExe},
	{"FRC Driver Station", DriverStationExe},
}

// FindDriverStation returns where the Driver Station is installed, the FIRST Driver Station before the older FRC
// Driver Station, or "".
func FindDriverStation() string {
	for _, install := range driverStationInstalls {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			path := filepath.Join(base, install.folder, install.exe)
			if base != "" && fileExists(path) {
				return path
			}
		}
	}
	return ""
}

// DriverStationNames are the program file names a Driver Station window may belong to: the one at the chosen path,
// then both Driver Stations, so either is found running whichever is installed.
func DriverStationNames(path string) []string {
	candidates := []string{FirstDriverStationExe, DriverStationExe}
	if path != "" {
		candidates = append([]string{filepath.Base(path)}, candidates...)
	}
	var names []string
	for _, name := range candidates {
		duplicate := false
		for _, seen := range names {
			duplicate = duplicate || strings.EqualFold(seen, name)
		}
		if !duplicate {
			names = append(names, name)
		}
	}
	return names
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

// editorNames are the code editors robot code is written in: VS Code, which is also WPILib's, and IntelliJ IDEA.
var editorNames = []string{"Code.exe", "idea64.exe", "idea.exe", "VSCodium.exe", "Cursor.exe"}

// FindEditor returns the largest window of a code editor that is open, or nil. None is ever started: which project to
// open is for the person to say.
func FindEditor() *Window { return FindWindow(editorNames...) }

// AdvantageScopeNames are the program file names of AdvantageScope: the one at the chosen path, WPILib's and its own.
func AdvantageScopeNames(path string) []string {
	names := []string{"AdvantageScope (WPILib).exe", "AdvantageScope.exe"}
	if path != "" {
		names = append([]string{filepath.Base(path)}, names...)
	}
	return names
}

// FindAdvantageScope returns the newest AdvantageScope that WPILib installed, or one installed on its own, or "".
func FindAdvantageScope() string {
	public := os.Getenv("PUBLIC")
	if public == "" {
		public = `C:\Users\Public`
	}
	folders, _ := filepath.Glob(filepath.Join(public, "wpilib", "*", "advantagescope"))
	sort.Sort(sort.Reverse(sort.StringSlice(folders)))
	for _, base := range []string{os.Getenv("LocalAppData"), os.Getenv("ProgramFiles")} {
		if base != "" {
			folders = append(folders, filepath.Join(base, "Programs", "advantagescope"),
				filepath.Join(base, "Programs", "AdvantageScope"), filepath.Join(base, "AdvantageScope"))
		}
	}
	for _, folder := range folders {
		for _, name := range AdvantageScopeNames("") {
			if path := filepath.Join(folder, name); fileExists(path) {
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

// EnsureRunning starts the program at path if none of these programs has a window, and waits for one.
func EnsureRunning(path string, wait time.Duration, exeNames ...string) (*Window, error) {
	if window := FindWindow(exeNames...); window != nil {
		return window, nil
	}
	if path == "" {
		return nil, fmt.Errorf("%s is not installed where it usually is; set its place in Settings", exeNames[0])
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
		if window := FindWindow(exeNames...); window != nil {
			// A window that has only just appeared is often still sizing itself.
			time.Sleep(700 * time.Millisecond)
			return window, nil
		}
	}
	return nil, fmt.Errorf("%s started but showed no window", filepath.Base(path))
}
