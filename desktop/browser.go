package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// findAppBrowser returns Edge or Chrome, or "" when neither is installed. It is the fallback for a computer without
// the WebView2 runtime, and the only window away from Windows.
func findAppBrowser() string {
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

// browserArgs opens the page in Edge's or Chrome's app mode, which has no address bar or tabs. Each window gets a
// profile of its own, so that it is its own process and opens where asked.
func browserArgs(options Options) []string {
	profile := filepath.Join(os.TempDir(), "galaxia-window-"+slug(options.Title))
	args := []string{"--app=" + options.URL, "--no-first-run", "--no-default-browser-check",
		"--disable-features=Translate", "--user-data-dir=" + profile}
	if options.Width > 0 && options.Height > 0 {
		x, y := options.X, options.Y
		if !options.Placed {
			x, y = 80, 60
		}
		args = append(args, fmt.Sprintf("--window-position=%d,%d", x, y),
			fmt.Sprintf("--window-size=%d,%d", options.Width, options.Height))
	}
	return args
}

// openBrowser opens the page in an app-mode browser window, or in the default browser when there is none.
func openBrowser(options Options) (*Window, error) {
	window := &Window{done: make(chan struct{})}
	browser := findAppBrowser()
	if browser == "" {
		return window, openDefault(options.URL)
	}
	command := exec.Command(browser, browserArgs(options)...)
	if err := command.Start(); err != nil {
		return window, openDefault(options.URL)
	}
	window.command = command
	go func() {
		_ = command.Wait()
		close(window.done)
	}()
	return window, nil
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

// slug makes a title safe for a folder name.
func slug(title string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out.WriteRune(r)
		case out.Len() > 0 && !strings.HasSuffix(out.String(), "-"):
			out.WriteRune('-')
		}
	}
	return strings.Trim(out.String(), "-")
}
