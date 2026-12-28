//go:build !windows

package desktop

import "errors"

type nativeWindow struct{}

// NativeAvailable says whether native windows can be opened; only on Windows.
func NativeAvailable() bool { return false }

func openNative(options Options) (*Window, error) {
	return nil, errors.New("native windows are only made on Windows")
}

func (native *nativeWindow) close() {}

func (native *nativeWindow) show() {}

// Say has no message box away from Windows; the program goes on and says it in its log.
func Say(title, text string) {}

// ShowExisting finds no native window away from Windows.
func ShowExisting(title string) bool { return false }

// LeaveConsole keeps the terminal away from Windows, where the app was started from one.
func LeaveConsole() bool { return false }
