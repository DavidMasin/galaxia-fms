// Both apps show their pages in a window of their own: Edge (always on Windows) or Chrome in app mode, which has
// no address bar or tabs, so the app looks and feels like a program rather than a web page.

package fieldctl

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// WindowPlacement is where to open a window, in screen pixels; zero sizes leave it to the browser.
type WindowPlacement struct {
	X, Y, Width, Height int
	// A folder for the window's browser profile, so that the window is its own process and opens where asked.
	ProfileDir string
	Kiosk      bool
}

// FindAppBrowser returns Edge or Chrome, or "" when neither is installed.
func FindAppBrowser() string {
	if runtime.GOOS != "windows" {
		for _, name := range []string{"microsoft-edge", "google-chrome", "chromium", "chromium-browser"} {
			if path, err := exec.LookPath(name); err == nil {
				return path
			}
		}
		return ""
	}
	var candidates []string
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"),
		os.Getenv("LocalAppData")} {
		if base == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// OpenAppWindow opens url in an app window, or in the default browser when there is no app browser.
func OpenAppWindow(url string, placement WindowPlacement) (*exec.Cmd, error) {
	browser := FindAppBrowser()
	if browser == "" {
		return nil, openDefault(url)
	}
	args := []string{"--app=" + url, "--no-first-run", "--no-default-browser-check", "--disable-features=Translate"}
	if placement.ProfileDir != "" {
		args = append(args, "--user-data-dir="+placement.ProfileDir)
	}
	if placement.Width > 0 && placement.Height > 0 {
		args = append(args, fmt.Sprintf("--window-position=%d,%d", placement.X, placement.Y),
			fmt.Sprintf("--window-size=%d,%d", placement.Width, placement.Height))
	}
	if placement.Kiosk {
		args = append(args, "--kiosk")
	}
	command := exec.Command(browser, args...)
	if err := command.Start(); err != nil {
		return nil, openDefault(url)
	}
	go func() { _ = command.Wait() }()
	return command, nil
}

func openDefault(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
