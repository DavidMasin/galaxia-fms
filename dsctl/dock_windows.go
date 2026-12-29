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
	swpTopmost              = ^uintptr(0) // HWND_TOPMOST, -1
	wmUser                  = uint32(0x0400)
	errNoReservation        = errors.New("Windows did not keep its place free")
	errReservationElsewhere = errors.New("another bar has that edge of the screen")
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

// Topmost keeps the window over every other, whichever of them has the keyboard.
func (window *Window) Topmost() {
	_, _, _ = procSetWindowPos.Call(window.handle, swpTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

// Dock puts the window along an edge of a screen as Windows' own taskbar is at the bottom: its place is taken out of the
// work area, so that a maximized editor ends beside it. The function it returns gives the place back, and has to be called
// before the window closes. When Windows gives no place the window is there all the same, and other windows may cover it.
func (window *Window) Dock(place Rect, edge Edge) (func(), error) {
	data := appBarData{Window: window.handle, Callback: wmUser + 0x5D5}
	data.Size = uint32(unsafe.Sizeof(data))
	if !appBar(abmNew, &data) {
		window.Place(place)
		return func() {}, errNoReservation
	}
	var once sync.Once
	remove := func() {
		once.Do(func() {
			// Nothing kept free first: with two bars Windows still held the place of the one that went a second later.
			switch edge {
			case EdgeRight:
				data.Rect.Left = data.Rect.Right
			default:
				data.Rect.Bottom = data.Rect.Top
			}
			appBar(abmSetPos, &data)
			appBar(abmRemove, &data)
		})
	}
	data.Edge = uint32(edge)
	data.Rect = winRect{int32(place.X), int32(place.Y), int32(place.Right()), int32(place.Bottom())}
	appBar(abmQueryPos, &data)
	if data.Rect.Top != int32(place.Y) || edge == EdgeTop && data.Rect.Left != int32(place.X) ||
		edge == EdgeRight && data.Rect.Right != int32(place.Right()) {
		// Another bar is there. The rest of the layout was worked out for this place, so nothing is reserved.
		remove()
		window.Place(place)
		return func() {}, errReservationElsewhere
	}
	data.Rect = winRect{int32(place.X), int32(place.Y), int32(place.Right()), int32(place.Bottom())}
	appBar(abmSetPos, &data)
	window.Place(place)
	return remove, nil
}
