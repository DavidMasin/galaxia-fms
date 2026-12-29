// The program over the Driver Station: Elastic, or for the programmers whatever they work with.

package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"path"
	"slices"
	"strings"
	"time"
)

const (
	dashboardElastic = "elastic"
	dashboardTuner   = "tuner"
	dashboardScope   = "advantagescope"
	dashboardOther   = "other"
	dashboardNone    = "none"
)

func validDashboard(id string) bool {
	return slices.Contains([]string{"", dashboardElastic, dashboardTuner, dashboardScope, dashboardOther, dashboardNone}, id)
}

// dashboard is the program that goes over the Driver Station.
type dashboard struct {
	id   string
	name string
	// Where it is, if that is known, and the file names its window may belong to.
	path string
	exes []string
	// Tells its window by title and file name instead, for one that is not found by a file name alone.
	is func(title, exe string) bool
}

// dashboard is the one to place for a kind of layout: Elastic, but for the one chosen for programming.
func (s settings) dashboard(kind string) dashboard {
	id := s.Dashboard
	if kind != dsctl.KindProgramming || id == "" {
		id = dashboardElastic
	}
	switch id {
	case dashboardTuner:
		return dashboard{id: id, name: "Tuner X", is: isTuner}
	case dashboardScope:
		where := nonEmpty(s.AdvantageScope, dsctl.FindAdvantageScope())
		return dashboard{id: id, name: "AdvantageScope", path: where, exes: dsctl.AdvantageScopeNames(where)}
	case dashboardOther:
		exe := exeName(s.OtherProgram.Path)
		found := dashboard{id: id, name: nonEmpty(s.OtherProgram.Title, "the other program"), path: s.OtherProgram.Path,
			exes: []string{exe}}
		if strings.EqualFold(exe, storeAppFrame) {
			found.is, found.path = func(title, _ string) bool { return title == s.OtherProgram.Title }, ""
		}
		return found
	case dashboardNone:
		return dashboard{id: id, name: "Nothing"}
	}
	where := nonEmpty(s.Elastic, dsctl.FindElastic())
	return dashboard{id: id, name: "Elastic", path: where, exes: []string{dsctl.ElasticExe}}
}

// storeAppFrame has the windows of older apps from the Microsoft Store, whichever app they belong to.
const storeAppFrame = "ApplicationFrameHost.exe"

func exeName(windowsPath string) string {
	return path.Base(strings.ReplaceAll(windowsPath, `\`, "/"))
}

// isTuner tells CTRE's Phoenix Tuner X. A browser that shows its manual has the name in its title too.
func isTuner(title, exe string) bool {
	exe = strings.ToLower(exe)
	return strings.Contains(exe, "tuner") || strings.HasPrefix(title, "Phoenix Tuner") &&
		!slices.Contains([]string{"chrome.exe", "msedge.exe", "firefox.exe", "code.exe"}, exe)
}

func (d dashboard) find() *dsctl.Window {
	switch {
	case d.id == dashboardNone || d.id == dashboardOther && d.path == "" && d.is == nil:
		return nil
	case d.is != nil:
		return dsctl.FindProgram(d.is)
	}
	return dsctl.FindWindow(d.exes...)
}

// start opens it, if that is possible from here.
func (d dashboard) start() (*dsctl.Window, error) {
	const wait = 20 * time.Second
	switch {
	case d.id == dashboardOther && strings.Contains(strings.ToLower(d.path), `\windowsapps\`), d.is != nil && d.id == dashboardOther:
		// Windows starts a Store app by a name of its own, which its window does not tell.
		return nil, fmt.Errorf("%s is not open: open it, then press Arrange now again", d.name)
	case d.id == dashboardTuner:
		if err := dsctl.StartApp("Phoenix Tuner"); err != nil {
			return nil, fmt.Errorf("Tuner X is not open and was not found in the Start menu: open it, then press Arrange now again")
		}
		for end := time.Now().Add(wait); time.Now().Before(end); {
			time.Sleep(500 * time.Millisecond)
			if window := d.find(); window != nil {
				time.Sleep(700 * time.Millisecond) // Often still sizing itself.
				return window, nil
			}
		}
		return nil, fmt.Errorf("Tuner X was started but showed no window")
	case d.path == "":
		return nil, fmt.Errorf("%s is not installed where it usually is; set its place in Settings", d.name)
	}
	return dsctl.EnsureRunning(d.path, wait, d.exes...)
}

func (a *app) placeDashboard(d dashboard, dsRuns bool, place dsctl.Rect) error {
	if d.id == dashboardNone {
		return nil
	}
	if d.id == dashboardOther && d.path == "" && d.is == nil {
		return fmt.Errorf("choose which program goes over the Driver Station")
	}
	window := d.find()
	// The Driver Station often starts the dashboard itself; give it a moment before starting another.
	for i := 0; window == nil && dsRuns && d.id == dashboardElastic && i < 8; i++ {
		time.Sleep(500 * time.Millisecond)
		window = d.find()
	}
	if window == nil {
		var err error
		if window, err = d.start(); err != nil {
			return err
		}
	}
	window.Place(place)
	return nil
}
