package dsctl

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	shcore                   = windows.NewLazySystemDLL("shcore.dll")
	dwmapi                   = windows.NewLazySystemDLL("dwmapi.dll")
	procEnumDisplayMonitors  = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfo       = user32.NewProc("GetMonitorInfoW")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindowThreadPid   = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowText        = user32.NewProc("GetWindowTextW")
	procGetWindowTextLength  = user32.NewProc("GetWindowTextLengthW")
	procGetWindow            = user32.NewProc("GetWindow")
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procShowWindow           = user32.NewProc("ShowWindow")
	procIsZoomed             = user32.NewProc("IsZoomed")
	procIsIconic             = user32.NewProc("IsIconic")
	procKeybdEvent           = user32.NewProc("keybd_event")
	procSetDpiAwarenessCtx   = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForMonitor     = shcore.NewProc("GetDpiForMonitor")
	procDwmGetWindowAttrib   = dwmapi.NewProc("DwmGetWindowAttribute")
	procEnumDisplayDevices   = user32.NewProc("EnumDisplayDevicesW")
	procFindWindow           = user32.NewProc("FindWindowW")
	enumMonitorsCallback     = syscall.NewCallback(enumMonitorsProc)
	enumWindowsCallback      = syscall.NewCallback(enumWindowsProc)
	collectedMonitors        []Monitor
	collectedWindows         []windowCandidate
	monitorInfoFlagPrimary   = uint32(1)
	dwmExtendedFrameBounds   = uintptr(9)
	gwOwner                  = uintptr(4)
	swRestore                = uintptr(9)
	swpNoZOrder              = uintptr(0x0004)
	swpNoActivate            = uintptr(0x0010)
	swpShowWindow            = uintptr(0x0040)
	vkSpace                  = uintptr(0x20)
	keyEventFKeyUp           = uintptr(0x0002)
	dpiAwarenessPerMonitorV2 = ^uintptr(3) // -4
)

// enumerating is held while Windows calls enumMonitorsProc or enumWindowsProc back, which leave what they find in
// collectedMonitors and collectedWindows: the app's pages and its own loop look for windows at the same time.
var enumerating sync.Mutex

type winRect struct{ Left, Top, Right, Bottom int32 }

func (r winRect) rect() Rect {
	return Rect{X: int(r.Left), Y: int(r.Top), Width: int(r.Right - r.Left), Height: int(r.Bottom - r.Top)}
}

type monitorInfoEx struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
	Device  [32]uint16
}

type displayDevice struct {
	Size         uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

// SetDpiAware makes window positions physical pixels on every screen, whatever its scaling.
func SetDpiAware() {
	if procSetDpiAwarenessCtx.Find() == nil {
		_, _, _ = procSetDpiAwarenessCtx.Call(dpiAwarenessPerMonitorV2)
	}
}

func enumMonitorsProc(handle, hdc, rect, data uintptr) uintptr {
	info := monitorInfoEx{}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 1
	}
	monitor := Monitor{
		Id: windows.UTF16ToString(info.Device[:]), Bounds: info.Monitor.rect(), Work: info.Work.rect(),
		Primary: info.Flags&monitorInfoFlagPrimary != 0, Scale: 1,
	}
	if procGetDpiForMonitor.Find() == nil {
		var dpiX, dpiY uint32
		if result, _, _ := procGetDpiForMonitor.Call(handle, 0, uintptr(unsafe.Pointer(&dpiX)),
			uintptr(unsafe.Pointer(&dpiY))); result == 0 && dpiX > 0 {
			monitor.Scale = float64(dpiX) / 96
		}
	}
	device := displayDevice{}
	device.Size = uint32(unsafe.Sizeof(device))
	name, _ := windows.UTF16PtrFromString(monitor.Id)
	if ok, _, _ := procEnumDisplayDevices.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&device)),
		0); ok != 0 {
		monitor.Name = windows.UTF16ToString(device.DeviceString[:])
	}
	collectedMonitors = append(collectedMonitors, monitor)
	return 1
}

func listMonitors() ([]Monitor, error) {
	enumerating.Lock()
	defer enumerating.Unlock()
	collectedMonitors = nil
	if ok, _, err := procEnumDisplayMonitors.Call(0, 0, enumMonitorsCallback, 0); ok == 0 {
		return nil, err
	}
	return collectedMonitors, nil
}

// Monitors lists the screens, left to right.
func Monitors() ([]Monitor, error) {
	monitors, err := listMonitors()
	if err != nil {
		return nil, err
	}
	sort.Slice(monitors, func(i, j int) bool {
		if monitors[i].Bounds.X != monitors[j].Bounds.X {
			return monitors[i].Bounds.X < monitors[j].Bounds.X
		}
		return monitors[i].Bounds.Y < monitors[j].Bounds.Y
	})
	for i := range monitors {
		if monitors[i].Name == "" || strings.Contains(monitors[i].Name, "Generic") {
			monitors[i].Name = fmt.Sprintf("Screen %d", i+1)
		}
	}
	return monitors, nil
}

type windowCandidate struct {
	handle uintptr
	pid    uint32
	area   int
}

func enumWindowsProc(handle, data uintptr) uintptr {
	if visible, _, _ := procIsWindowVisible.Call(handle); visible == 0 {
		return 1
	}
	if owner, _, _ := procGetWindow.Call(handle, gwOwner); owner != 0 {
		return 1
	}
	if length, _, _ := procGetWindowTextLength.Call(handle); length == 0 {
		return 1
	}
	var pid uint32
	_, _, _ = procGetWindowThreadPid.Call(handle, uintptr(unsafe.Pointer(&pid)))
	var rect winRect
	_, _, _ = procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&rect)))
	collectedWindows = append(collectedWindows, windowCandidate{handle: handle, pid: pid,
		area: int(rect.Right-rect.Left) * int(rect.Bottom-rect.Top)})
	return 1
}

func processImage(pid uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	buffer := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buffer))
	if err = windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

func listWindows() []windowCandidate {
	enumerating.Lock()
	defer enumerating.Unlock()
	collectedWindows = nil
	_, _, _ = procEnumWindows.Call(enumWindowsCallback, 0)
	return collectedWindows
}

// Window is a program's main window.
type Window struct {
	handle uintptr
}

// FindWindow returns the largest visible top-level window of a program with one of these file names, or nil.
func FindWindow(exeNames ...string) *Window {
	wanted := map[string]bool{}
	for _, exeName := range exeNames {
		wanted[strings.ToLower(exeName)] = true
	}
	candidates := listWindows()
	var best *windowCandidate
	names := map[uint32]string{}
	for i := range candidates {
		candidate := &candidates[i]
		name, ok := names[candidate.pid]
		if !ok {
			name = strings.ToLower(filepath.Base(processImage(candidate.pid)))
			names[candidate.pid] = name
		}
		if wanted[name] && (best == nil || candidate.area > best.area) {
			best = candidate
		}
	}
	if best == nil {
		return nil
	}
	return &Window{handle: best.handle}
}

func (candidate windowCandidate) title() string {
	text := make([]uint16, 256)
	_, _, _ = procGetWindowText.Call(candidate.handle, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return windows.UTF16ToString(text)
}

// FindProgram returns the largest window that is the one looked for by its title and its program's file name, or nil.
func FindProgram(is func(title, exe string) bool) *Window {
	candidates := listWindows()
	var best *windowCandidate
	for i := range candidates {
		candidate := &candidates[i]
		if (best == nil || candidate.area > best.area) && is(candidate.title(), filepath.Base(processImage(candidate.pid))) {
			best = candidate
		}
	}
	if best == nil {
		return nil
	}
	return &Window{handle: best.handle}
}

// OpenPrograms lists the programs that have a window, each once with its largest one, without this program and the Driver
// Station.
func OpenPrograms() []Program {
	candidates := listWindows()
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].area > candidates[j].area })
	seen := map[string]bool{}
	for _, name := range append(DriverStationNames(""), "explorer.exe", "textinputhost.exe") {
		seen[strings.ToLower(name)] = true
	}
	programs := []Program{}
	for _, candidate := range candidates {
		path, title := processImage(candidate.pid), candidate.title()
		key := strings.ToLower(filepath.Base(path))
		if path == "" || candidate.pid == windows.GetCurrentProcessId() || seen[key] {
			continue
		}
		// This one has a window for each app from the Microsoft Store.
		if key != "applicationframehost.exe" {
			seen[key] = true
		}
		programs = append(programs, Program{Title: title, Path: path})
	}
	return programs
}

// StartApp starts the app of the Start menu whose name begins so, for one that has no file to start, such as an app from
// the Microsoft Store.
func StartApp(name string) error {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-StartApps | Where-Object Name -like ($env:GALAXIA_APP + '*') | Select-Object -First 1).AppID")
	command.Env = append(os.Environ(), "GALAXIA_APP="+name)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.Output()
	if err != nil {
		return err
	}
	id := strings.TrimSpace(string(output))
	if id == "" {
		return fmt.Errorf("%s is not in the Start menu", name)
	}
	return exec.Command("explorer.exe", `shell:AppsFolder\`+id).Start()
}

// FindWindowByTitle returns the top-level window with exactly this title, or nil.
func FindWindowByTitle(title string) *Window {
	text, _ := windows.UTF16PtrFromString(title)
	handle, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(text)))
	if handle == 0 {
		return nil
	}
	return &Window{handle: handle}
}

// Rect is where the window shows, without Windows 10's invisible resize borders.
func (window *Window) Rect() Rect {
	var frame winRect
	if procDwmGetWindowAttrib.Find() == nil {
		if result, _, _ := procDwmGetWindowAttrib.Call(window.handle, dwmExtendedFrameBounds,
			uintptr(unsafe.Pointer(&frame)), unsafe.Sizeof(frame)); result == 0 {
			return frame.rect()
		}
	}
	_, _, _ = procGetWindowRect.Call(window.handle, uintptr(unsafe.Pointer(&frame)))
	return frame.rect()
}

// Restore takes the window out of being minimized or maximized, so that Rect gives its own size: a minimized
// window's is the size of its title bar, a maximized one's the whole screen's.
func (window *Window) Restore() {
	if zoomed, _, _ := procIsZoomed.Call(window.handle); zoomed != 0 {
		_, _, _ = procShowWindow.Call(window.handle, swRestore)
	}
	if iconic, _, _ := procIsIconic.Call(window.handle); iconic != 0 {
		_, _, _ = procShowWindow.Call(window.handle, swRestore)
	}
}

// Place moves and sizes the window so that what shows of it fills target exactly.
func (window *Window) Place(target Rect) {
	window.Restore()
	var outer winRect
	_, _, _ = procGetWindowRect.Call(window.handle, uintptr(unsafe.Pointer(&outer)))
	visible := window.Rect()
	left, top := visible.X-int(outer.Left), visible.Y-int(outer.Top)
	right, bottom := int(outer.Right)-visible.Right(), int(outer.Bottom)-visible.Bottom()
	_, _, _ = procSetWindowPos.Call(window.handle, 0,
		uintptr(target.X-left), uintptr(target.Y-top),
		uintptr(target.Width+left+right), uintptr(target.Height+top+bottom),
		swpNoZOrder|swpNoActivate|swpShowWindow)
}

// PressSpace presses the space bar, which the Driver Station takes as an E-stop whichever window has the keyboard. It is
// held as a finger holds it, for a program that looks at the keys now and then and not at each press.
func PressSpace() {
	_, _, _ = procKeybdEvent.Call(vkSpace, 0x39, 0, 0)
	time.Sleep(100 * time.Millisecond)
	_, _, _ = procKeybdEvent.Call(vkSpace, 0x39, keyEventFKeyUp, 0)
}

// Supported says whether this computer can arrange windows.
const Supported = true

// Ask puts a question up and says whether Yes was pressed.
func Ask(title, message string) bool {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	// MB_YESNO | MB_ICONQUESTION | MB_SETFOREGROUND; IDYES is 6.
	answer, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)),
		0x4|0x20|0x10000)
	return answer == 6
}

// ShowError puts a message box up, since the app has no console of its own.
func ShowError(title, message string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	// MB_ICONERROR | MB_SETFOREGROUND.
	_, _, _ = user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)),
		0x10|0x10000)
}
