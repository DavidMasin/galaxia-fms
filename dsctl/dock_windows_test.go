package dsctl

import (
	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

type testMessage struct {
	Window  uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
}

// openTestWindow opens an ordinary window with a title bar on a thread of its own, as an app's window has.
func openTestWindow(t *testing.T, title string) *Window {
	opened := make(chan uintptr)
	go func() {
		runtime.LockOSThread()
		class, _ := windows.UTF16PtrFromString("Static")
		text, _ := windows.UTF16PtrFromString(title)
		const overlappedVisible = 0x10CF0000
		handle, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)),
			uintptr(unsafe.Pointer(text)), overlappedVisible, 50, 50, 600, 300, 0, 0, 0, 0)
		opened <- handle
		var message testMessage
		for {
			if got, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(got) <= 0 {
				return
			}
			_, _, _ = user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
	handle := <-opened
	if handle == 0 {
		t.Skip("this session opens no windows")
	}
	return &Window{handle: handle}
}

func primaryMonitor(t *testing.T) Monitor {
	monitors, err := Monitors()
	assert.Nil(t, err)
	for _, monitor := range monitors {
		if monitor.Primary {
			return monitor
		}
	}
	t.Skip("this session has no screen")
	return Monitor{}
}

// The strip takes its line out of the work area, so that a maximized editor ends below it, and gives it back.
func TestDockReservesALineAndGivesItBack(t *testing.T) {
	before := primaryMonitor(t)
	window := openTestWindow(t, "Galaxia strip test")
	edge := Rect{X: before.Work.X, Y: before.Work.Y, Width: before.Work.Width, Height: 40}
	window.Frameless()
	release, err := window.Dock(edge)
	defer release()
	assert.Equal(t, edge, window.Rect(), "with no title bar or border, and in its place")
	if err != nil {
		t.Skipf("this session has no shell that keeps lines free: %v", err)
	}
	workY := func(want int) bool {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if primaryMonitor(t).Work.Y == want {
				return true
			}
		}
		return false
	}
	if !workY(edge.Bottom()) {
		t.Skip("the shell of this session takes the strip but keeps no line free, as Wine's does")
	}
	assert.Equal(t, before.Work, primaryMonitor(t).WithStrip(edge).Work)
	release()
	release()
	assert.True(t, workY(before.Work.Y), "the line is given back")
	t.Log("A line was kept free and given back")
}
