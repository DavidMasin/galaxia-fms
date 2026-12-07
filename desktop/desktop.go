// Package desktop shows an app's pages in a window of its own. On Windows that is a native window with the app's
// icon and title and nothing of a browser about it: the page is drawn by WebView2, the Edge engine that comes with
// Windows 10 and 11. Where WebView2 is missing, and away from Windows, it falls back to Edge or Chrome in app mode.
//
// The pages stay ordinary web pages served by the app, so tablets, phones and other computers still open them in a
// browser as before.

package desktop

import (
	"os/exec"
)

// Options says what a window shows and where.
type Options struct {
	Title string
	URL   string
	// Width and Height are the window's size at 100% display scale; the window opens in the middle of the main
	// screen, scaled with it.
	Width, Height int
	// Placed puts the window at X, Y with Width and Height in screen pixels instead, for a window that fills a
	// place worked out by the app.
	Placed bool
	X, Y   int
	// CloseQuestion, when set, is asked before a close by the person (the title bar's X, Alt+F4) goes ahead: it
	// returns the question to put to them, or "" to close without asking. A close by another program (taskkill) is
	// never asked.
	CloseQuestion func() string
}

// Window is an open window.
type Window struct {
	done    chan struct{}
	native  *nativeWindow
	command *exec.Cmd
}

// Open opens a window: a native one where it can, otherwise a browser window.
func Open(options Options) (*Window, error) {
	if NativeAvailable() {
		if window, err := openNative(options); err == nil {
			return window, nil
		}
	}
	return openBrowser(options)
}

// Native says whether this is a native window, which the app owns: when it closes, the app may quit with it. A
// browser window can hand its page to a browser that was already open, so its closing says nothing.
func (window *Window) Native() bool {
	return window.native != nil
}

// Done is closed once the window has closed.
func (window *Window) Done() <-chan struct{} {
	return window.done
}

// Close closes the window without asking.
func (window *Window) Close() {
	switch {
	case window.native != nil:
		window.native.close()
	case window.command != nil && window.command.Process != nil:
		_ = window.command.Process.Kill()
	}
}

// Show brings the window to the front, restoring it if it was minimized.
func (window *Window) Show() {
	if window.native != nil {
		window.native.show()
	}
}
