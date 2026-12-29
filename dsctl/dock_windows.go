package dsctl

import (
	"errors"
	"golang.org/x/sys/windows"
	"sync"
	"unsafe"
)

var (
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	procAppBarMessage       = shell32.NewProc("SHAppBarMessage")
	procSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	gwlStyle                = ^uintptr(15) // -16
	wsPopup                 = uintptr(0x80000000)
	wsVisible               = uintptr(0x10000000)
	wsClipChildren          = uintptr(0x02000000)
	swpFrameChanged         = uintptr(0x0020)
	swpNoMove               = uintptr(0x0002)
	swpNoSize               = uintptr(0x0001)
	abmNew, abmRemove       = uintptr(0), uintptr(1)
	abmQueryPos             = uintptr(2)
	abmSetPos               = uintptr(3)
	abeTop                  = uint32(1)
	wmUser                  = uint32(0x0400)
	errNoReservation        = errors.New("Windows did not keep a line of the screen free")
	errReservationElsewhere = errors.New("Windows kept another line of the screen free than the one asked for")
)

// appBarData is Windows' APPBARDATA.
type appBarData struct {
	Size     uint32
	Window   uintptr
	Callback uint32
	Edge     uint32
	Rect     winRect
	Param    uintptr
}

func appBar(message uintptr, data *appBarData) bool {
	result, _, _ := procAppBarMessage.Call(message, uintptr(unsafe.Pointer(data)))
	return result != 0
}

// Frameless takes the title bar and the borders off a window of this program.
func (window *Window) Frameless() {
	_, _, _ = procSetWindowLongPtr.Call(window.handle, gwlStyle, wsPopup|wsVisible|wsClipChildren)
	_, _, _ = procSetWindowPos.Call(window.handle, 0, 0, 0, 0, 0,
		swpFrameChanged|swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate)
}

// Dock puts the window at the top edge of a screen as Windows' own taskbar is at the bottom: the line is taken out of the
// work area, so that a maximized editor ends below it. The function it returns gives the line back, and has to be called
// before the window closes. When Windows gives no line the window is there all the same, and other windows may cover it.
func (window *Window) Dock(edge Rect) (func(), error) {
	data := appBarData{Window: window.handle, Callback: wmUser + 0x5D5}
	data.Size = uint32(unsafe.Sizeof(data))
	if !appBar(abmNew, &data) {
		window.Place(edge)
		return func() {}, errNoReservation
	}
	var once sync.Once
	remove := func() {
		once.Do(func() { appBar(abmRemove, &data) })
	}
	data.Edge = abeTop
	data.Rect = winRect{int32(edge.X), int32(edge.Y), int32(edge.Right()), int32(edge.Bottom())}
	appBar(abmQueryPos, &data)
	if data.Rect.Top != int32(edge.Y) || data.Rect.Left != int32(edge.X) {
		// Another bar is there. The rest of the layout was worked out for this place, so nothing is reserved.
		remove()
		window.Place(edge)
		return func() {}, errReservationElsewhere
	}
	data.Rect.Bottom = data.Rect.Top + int32(edge.Height)
	appBar(abmSetPos, &data)
	window.Place(edge)
	return remove, nil
}
