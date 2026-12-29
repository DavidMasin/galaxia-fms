package desktop

import (
	"errors"
	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

// iconId is the icon resource that each app's rsrc_windows_amd64.syso holds (see tools/winres).
const iconId = 1

const (
	gwlpWndProc       = ^uintptr(3) // -4
	wmSysCommand      = 0x0112
	scClose           = 0xF060
	swRestore         = 9
	spiGetWorkArea    = 0x0030
	swpNoZOrder       = 0x0004
	mbYesNo           = 0x0004
	mbIconQuestion    = 0x0020
	mbDefButton2      = 0x0100
	mbIconWarning     = 0x0030
	mbSetForeground   = 0x10000
	idYes             = 6
	dpiPerMonitorV2   = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, -4
	coinitApartment   = 0x2
	defaultDpi        = 96
	windowClassName   = "webview" // The class go-webview2 registers its windows under.
	consoleProcessMax = 4
	dwmDarkMode       = 20       // DWMWA_USE_IMMERSIVE_DARK_MODE, Windows 10 2004 and later.
	dwmCaptionColor   = 35       // DWMWA_CAPTION_COLOR, Windows 11; before that the bar is only dark.
	captionColor      = 0x1b1710 // --bg-2 of look/tokens.css, as Windows writes colours: blue, green, red.
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	dwmapi                  = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	ole32                   = windows.NewLazySystemDLL("ole32.dll")
	procSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc      = user32.NewProc("CallWindowProcW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procShowWindowAsync     = user32.NewProc("ShowWindowAsync")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
	procFindWindow          = user32.NewProc("FindWindowW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")
	procMessageBox          = user32.NewProc("MessageBoxW")
	procSystemParametersInf = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
	procSetDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	procDwmSetWindowAttr    = dwmapi.NewProc("DwmSetWindowAttribute")
	procGetConsoleWindow    = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcesses = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole         = kernel32.NewProc("FreeConsole")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")

	availableOnce sync.Once
	available     bool

	// Every native window is subclassed through the one callback, since Windows allows a program only so many.
	subclassOnce sync.Once
	subclassProc uintptr
	subclassed   sync.Map // hwnd -> *nativeWindow
)

type nativeWindow struct {
	view          webview2.WebView
	hwnd          uintptr
	original      uintptr
	closeQuestion func() string
	title         string
}

type rect struct{ left, top, right, bottom int32 }

func init() {
	// Sharp text on scaled screens; each app's manifest says the same, this covers a build without one.
	if procSetDpiAwarenessCtx.Find() == nil {
		_, _, _ = procSetDpiAwarenessCtx.Call(dpiPerMonitorV2)
	}
}

// NativeAvailable says whether this computer has the WebView2 runtime, which Windows 10 and 11 normally do.
func NativeAvailable() bool {
	availableOnce.Do(func() {
		version, err := webviewloader.GetInstalledVersion()
		available = err == nil && version != ""
	})
	return available
}

func openNative(options Options) (*Window, error) {
	window := &Window{done: make(chan struct{})}
	opened := make(chan error, 1)
	go func() {
		// A window belongs to the thread that made it, and that thread must pump its messages until it closes.
		runtime.LockOSThread()
		_, _, _ = procCoInitializeEx.Call(0, coinitApartment)
		view := webview2.NewWithOptions(webview2.WebViewOptions{
			DataPath: dataPath(),
			WindowOptions: webview2.WindowOptions{
				Title: options.Title, Width: uint(options.Width), Height: uint(options.Height), IconId: iconId,
			},
		})
		if view == nil {
			// The window was made before the page engine failed to start in it; take it down again.
			if hwnd := findWindow(options.Title); hwnd != 0 {
				_, _, _ = procDestroyWindow.Call(hwnd)
			}
			opened <- errors.New("WebView2 could not start")
			close(window.done)
			return
		}
		native := &nativeWindow{view: view, hwnd: uintptr(view.Window()), closeQuestion: options.CloseQuestion,
			title: options.Title}
		darkTitleBar(native.hwnd)
		native.place(options)
		native.subclass()
		view.Navigate(options.URL)
		window.native = native
		opened <- nil
		view.Run()
		subclassed.Delete(native.hwnd)
		close(window.done)
	}()
	if err := <-opened; err != nil {
		return nil, err
	}
	return window, nil
}

// dataPath keeps the window's browser data (local storage, cache) out of the folder the app runs from.
func dataPath() string {
	base := os.Getenv("LocalAppData")
	if base == "" {
		base = os.TempDir()
	}
	exe, _ := os.Executable()
	return filepath.Join(base, "Galaxia", strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
}

// place sizes the window and puts it in the middle of the main screen's work area, or where it was asked to be.
func (native *nativeWindow) place(options Options) {
	x, y, width, height := options.X, options.Y, options.Width, options.Height
	if !options.Placed {
		dpi := uintptr(defaultDpi)
		if procGetDpiForSystem.Find() == nil {
			dpi, _, _ = procGetDpiForSystem.Call()
		}
		width, height = width*int(dpi)/defaultDpi, height*int(dpi)/defaultDpi
		var work rect
		_, _, _ = procSystemParametersInf.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
		workWidth, workHeight := int(work.right-work.left), int(work.bottom-work.top)
		if workWidth > 0 && workHeight > 0 {
			width, height = min(width, workWidth), min(height, workHeight)
			x = int(work.left) + (workWidth-width)/2
			y = int(work.top) + (workHeight-height)/2
		}
	}
	if width <= 0 || height <= 0 {
		return
	}
	_, _, _ = procSetWindowPos.Call(native.hwnd, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		swpNoZOrder)
}

// subclass puts the window's messages through windowProc first, to ask before the person closes it.
func (native *nativeWindow) subclass() {
	subclassOnce.Do(func() { subclassProc = windows.NewCallback(windowProc) })
	subclassed.Store(native.hwnd, native)
	native.original, _, _ = procSetWindowLongPtr.Call(native.hwnd, gwlpWndProc, subclassProc)
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	value, ok := subclassed.Load(hwnd)
	if !ok {
		result, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	}
	native := value.(*nativeWindow)
	// The title bar's X and Alt+F4 come as SC_CLOSE before WM_CLOSE; taskkill sends WM_CLOSE alone.
	if message == wmSysCommand && wParam&0xFFF0 == scClose && native.closeQuestion != nil {
		if question := native.closeQuestion(); question != "" && !native.ask(question) {
			return 0
		}
	}
	result, _, _ := procCallWindowProc.Call(native.original, hwnd, message, wParam, lParam)
	return result
}

func (native *nativeWindow) ask(question string) bool {
	title, _ := windows.UTF16PtrFromString(native.title)
	text, _ := windows.UTF16PtrFromString(question)
	answer, _, _ := procMessageBox.Call(native.hwnd, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)),
		mbYesNo|mbIconQuestion|mbDefButton2)
	return answer == idYes
}

// Say puts a message up and waits until it was read.
func Say(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _, _ = procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconWarning|mbSetForeground)
}

func (native *nativeWindow) close() {
	native.view.Destroy()
}

func (native *nativeWindow) show() {
	bringToFront(native.hwnd)
}

// darkTitleBar makes the title bar go on in the colour of the page's own top bar. An older Windows refuses what it does
// not know and keeps its ordinary bar.
func darkTitleBar(hwnd uintptr) {
	for _, set := range []struct {
		attribute uintptr
		value     uint32
	}{{dwmDarkMode, 1}, {dwmCaptionColor, captionColor}} {
		if procDwmSetWindowAttr.Find() == nil {
			_, _, _ = procDwmSetWindowAttr.Call(hwnd, set.attribute, uintptr(unsafe.Pointer(&set.value)),
				unsafe.Sizeof(set.value))
		}
	}
}

func bringToFront(hwnd uintptr) {
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindowAsync.Call(hwnd, swRestore)
	}
	_, _, _ = procSetForegroundWindow.Call(hwnd)
}

func findWindow(title string) uintptr {
	class, _ := windows.UTF16PtrFromString(windowClassName)
	text, _ := windows.UTF16PtrFromString(title)
	hwnd, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(text)))
	return hwnd
}

// ShowExisting brings an already open native window with this title to the front, for a second start of an app,
// and says whether there was one.
func ShowExisting(title string) bool {
	hwnd := findWindow(title)
	if hwnd == 0 {
		return false
	}
	bringToFront(hwnd)
	return true
}

// LeaveConsole closes the console window that Windows opened for the app when it was started by a double-click,
// and says whether it did. A console the app shares (a Command Prompt it was typed in) is left alone, so command
// line use keeps its output.
func LeaveConsole() bool {
	if console, _, _ := procGetConsoleWindow.Call(); console == 0 {
		return false
	}
	processes := make([]uint32, consoleProcessMax)
	count, _, _ := procGetConsoleProcesses.Call(uintptr(unsafe.Pointer(&processes[0])), uintptr(len(processes)))
	if count != 1 {
		return false
	}
	freed, _, _ := procFreeConsole.Call()
	return freed != 0
}
