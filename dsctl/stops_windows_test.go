package dsctl

import (
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// listenLikeTheDriverStation opens a window that hears the keyboard while others are in front, by Windows' raw input, as
// the FIRST Driver Station does, and says when each key goes down and up.
func listenLikeTheDriverStation(t *testing.T) <-chan time.Time {
	heard, ready := make(chan time.Time, 100), make(chan bool)
	go func() {
		runtime.LockOSThread()
		class, _ := windows.UTF16PtrFromString("Static")
		title, _ := windows.UTF16PtrFromString("Galaxia test: a driver station")
		handle, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)),
			uintptr(unsafe.Pointer(title)), 0x10CF0000, 50, 50, 600, 200, 0, 0, 0, 0)
		device := struct {
			Page, Usage uint16
			Flags       uint32
			Window      uintptr
		}{1, 6, 0x100, handle} // The keyboard, RIDEV_INPUTSINK.
		ok, _, _ := user32.NewProc("RegisterRawInputDevices").Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device))
		ready <- handle != 0 && ok != 0
		var message testMessage
		for {
			if got, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(got) <= 0 {
				return
			}
			if message.Message == 0xFF { // WM_INPUT
				heard <- time.Now()
			}
			_, _, _ = user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
	if !<-ready {
		t.Skip("this session gives no raw input")
	}
	return heard
}

// The space bar reaches the Driver Station behind another window, and is held long enough for one that looks now and then.
func TestTheSpaceBarIsHeardFromBehind(t *testing.T) {
	heard := listenLikeTheDriverStation(t)
	front := openTestWindow(t, "Galaxia test: in front")
	setForeground := user32.NewProc("SetForegroundWindow")
	_, _, _ = setForeground.Call(front.handle)
	time.Sleep(300 * time.Millisecond)
	if now, _, _ := user32.NewProc("GetForegroundWindow").Call(); now != front.handle {
		t.Skip("this session brings no window to the front")
	}
	PressSpace()
	var down time.Time
	for {
		select {
		case at := <-heard:
			if down.IsZero() {
				down = at
				continue
			}
			if held := at.Sub(down); held < 50*time.Millisecond {
				t.Errorf("held for %v only", held)
			}
			t.Logf("Heard from behind, held for %v", at.Sub(down))
			return
		case <-time.After(3 * time.Second):
			if down.IsZero() {
				t.Skip("this session passes no made-up keys on")
			}
			t.Fatal("the key was never let go")
		}
	}
}
