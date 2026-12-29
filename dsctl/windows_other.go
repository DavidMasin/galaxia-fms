//go:build !windows

package dsctl

import "errors"

var errNotWindows = errors.New("this computer is not Windows")

// SetDpiAware does nothing away from Windows.
func SetDpiAware() {}

// Monitors pretends there are two screens, so the app can be tried away from Windows.
func Monitors() ([]Monitor, error) {
	return []Monitor{
		{Id: `\\.\DISPLAY1`, Name: "Laptop screen", Primary: true, Scale: 1.25,
			Bounds: Rect{0, 0, 1920, 1080}, Work: Rect{0, 0, 1920, 1032}},
		{Id: `\\.\DISPLAY2`, Name: "DELL P2422H", Scale: 1,
			Bounds: Rect{1920, 0, 1920, 1080}, Work: Rect{1920, 0, 1920, 1040}},
	}, nil
}

// Window is a program's main window; there are none to find away from Windows.
type Window struct{}

func FindWindow(exeNames ...string) *Window { return nil }

func FindWindowByTitle(title string) *Window { return nil }

func (window *Window) Rect() Rect        { return Rect{} }
func (window *Window) Place(target Rect) {}
func (window *Window) Restore()          {}

// Frameless, Topmost and Dock do nothing where there are no windows.
func (window *Window) Frameless() {}
func (window *Window) Topmost()   {}
func (window *Window) Dock(place Rect, edge Edge) (func(), error) {
	return func() {}, nil
}

// OpenPrograms pretends that two are open.
func OpenPrograms() []Program {
	return []Program{{Title: "Phoenix Tuner X", Path: `C:\\Program Files\\Tuner\\Tuner.exe`},
		{Title: "Notes", Path: `C:\\Windows\\notepad.exe`}}
}

func FindProgram(is func(title, exe string) bool) *Window { return nil }

func StartApp(name string) error { return errNotWindows }

func PressSpace() {}

// Supported says whether this computer can arrange windows.
const Supported = false

// ShowError has no dialog away from Windows; the log has the message.
func ShowError(title, message string) {}

// Ask has no dialog away from Windows either.
func Ask(title, message string) bool { return false }
