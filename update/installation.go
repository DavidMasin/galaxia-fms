// Package update is how Galaxia's Windows programs are installed, updated and put back. An installed computer has two
// folders. The programs are in one, each version complete in a folder of its own:
//
//	C:\Program Files\Galaxia\
//	    galaxia-setup.exe        starts the version in use, and switches between versions
//	    installed.json           which version is in use, and the one before it
//	    versions\1.2.0\          release.json, galaxia-fms.exe, galaxia-field.exe, static\ ...
//	    versions\1.1.4\
//
// Their data and settings are in the other (C:\ProgramData\Galaxia), which no update writes to. Changing the version
// is replacing installed.json, so a computer switched off at any moment has either the old version or the new one.
//
// See docs/installing.md for the use of it and switch.go for the order in which a version is changed.
package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Kind says what a computer is for, and so which programs it gets.
type Kind string

const (
	FieldPc         Kind = "field-pc"
	DriverStationPc Kind = "ds-pc"
)

// Title names the kind of computer to people.
func (kind Kind) Title() string {
	if kind == DriverStationPc {
		return "driver station computer"
	}
	return "field computer"
}

// App is the program a kind of computer starts with, and which has its Update button: "field" or "ds".
func (kind Kind) App() string {
	if kind == DriverStationPc {
		return "ds"
	}
	return "field"
}

const (
	stateFile      = "installed.json"
	versionsFolder = "versions"
	// SetupName is the program that installs, starts and switches, without its extension.
	SetupName = "galaxia-setup"
)

// Installation is an installed computer, as installed.json keeps it.
type Installation struct {
	Kind Kind `json:"kind"`
	// Data is the folder with the settings, the database and everything else that is not the program's.
	Data     string `json:"data"`
	Current  string `json:"current"`
	Previous string `json:"previous,omitempty"`
	// StartFms lets the field app start Galaxia FMS after the computer has started, if the field is in FMS mode.
	StartFms bool `json:"startFms,omitempty"`
	// Last is how the last change of version went.
	Last *Result `json:"last,omitempty"`

	root     string
	watching bool // The programs started now are watched, and put away if they do not stay.
}

// Result is how a change of version went.
type Result struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	At      time.Time `json:"at"`
	Ok      bool      `json:"ok"`
	Message string    `json:"message"`
}

var versionPattern = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// ValidVersion says whether a text is a version such as 1.2.0. A version names a folder, so nothing else is taken.
func ValidVersion(version string) bool {
	return versionPattern.MatchString(version)
}

// Compare is negative when version a is older than b, positive when it is newer and 0 when they are the same.
func Compare(a, b string) int {
	first, second := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(first), len(second)) {
		x, _ := strconv.Atoi(first[i])
		y, _ := strconv.Atoi(second[i])
		if x != y {
			return x - y
		}
	}
	return len(first) - len(second)
}

// Program is a program's file name on this system.
func Program(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// Open reads the installation in a folder.
func Open(root string) (*Installation, error) {
	data, err := os.ReadFile(filepath.Join(root, stateFile))
	if err != nil {
		return nil, err
	}
	installation := &Installation{root: root}
	if err = json.Unmarshal(data, installation); err != nil {
		return nil, fmt.Errorf("%s does not read: %w", filepath.Join(root, stateFile), err)
	}
	if !ValidVersion(installation.Current) || installation.Previous != "" && !ValidVersion(installation.Previous) ||
		!filepath.IsAbs(installation.Data) ||
		installation.Kind != FieldPc && installation.Kind != DriverStationPc {
		return nil, fmt.Errorf("%s does not hold an installation", filepath.Join(root, stateFile))
	}
	return installation, nil
}

// New is an installation that is not written yet.
func New(root, data string, kind Kind) *Installation {
	return &Installation{Kind: kind, Data: data, root: root}
}

// Find returns the installation the running program belongs to and the program's own version. The installation is nil
// for a program that runs from any other folder, as from a release's zip.
func Find() (*Installation, string) {
	exe, err := os.Executable()
	if err != nil {
		return nil, ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return find(exe)
}

func find(exe string) (*Installation, string) {
	folder := filepath.Dir(exe)
	version, versions := filepath.Base(folder), filepath.Dir(folder)
	if !ValidVersion(version) || filepath.Base(versions) != versionsFolder {
		return nil, ""
	}
	installation, err := Open(filepath.Dir(versions))
	if err != nil {
		return nil, ""
	}
	return installation, version
}

// Root is the folder of the installation.
func (installation *Installation) Root() string {
	return installation.root
}

// VersionFolder is where a version's programs are.
func (installation *Installation) VersionFolder(version string) string {
	return filepath.Join(installation.root, versionsFolder, version)
}

// Setup is the program that starts and switches.
func (installation *Installation) Setup() string {
	return filepath.Join(installation.root, Program(SetupName))
}

// reload reads the installation again, which another program may have changed.
func (installation *Installation) reload() error {
	fresh, err := Open(installation.root)
	if err == nil {
		*installation = *fresh
	}
	return err
}

// Save writes installed.json.
func (installation *Installation) Save() error {
	data, err := json.MarshalIndent(installation, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(installation.root, stateFile), data)
}

// writeFile replaces a file at once: whatever happens, it holds the old content or the new. A virus scanner can hold a
// file for a moment, so it tries for a while.
func writeFile(path string, data []byte) error {
	temporary := path + ".new"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return rename(temporary, path)
}

func rename(from, to string) error {
	var err error
	for range 20 {
		if err = os.Rename(from, to); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return err
}
