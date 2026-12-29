// The app's own windows on the driver station screen, the strip and the stops, each along an edge of it.

package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"log"
	"sync"
	"time"
)

// bar is one of them. Windows keeps its place free of other windows, as it does for the taskbar.
type bar struct {
	title string
	page  string
	edge  dsctl.Edge
	// Without WebView2 the window is a browser's, with a title bar. The stops are shown even so.
	browserToo bool

	// Held while the window opens, moves or closes: a press on Arrange and the app's own start can fall together.
	mutex   sync.Mutex
	window  *desktop.Window
	release func()
	place   dsctl.Rect
}

func (b *bar) shown() bool {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.window != nil || !dsctl.Supported // Away from Windows its page is opened by hand.
}

// reserved is the place that Windows keeps free for it now, or nothing.
func (b *bar) reserved() dsctl.Rect {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.place
}

// open shows it at a place. An open one is moved, and never away in between.
func (b *bar) open(port int, place dsctl.Rect) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if place.Height == 0 || !desktop.NativeAvailable() && !b.browserToo {
		b.closeLocked()
		return
	}
	shown := dsctl.FindWindowByTitle(b.title)
	if shown != nil && b.window != nil && b.window.Native() {
		if b.place != place {
			b.release()
			b.dockLocked(shown, place)
		}
		return
	}
	if shown != nil {
		shown.Place(place) // A browser's.
		shown.Topmost()
		return
	}
	window, err := desktop.Open(desktop.Options{Title: b.title, URL: fmt.Sprintf("http://localhost:%d/%s", port, b.page),
		Placed: true, X: place.X, Y: place.Y, Width: place.Width, Height: place.Height})
	if err != nil {
		log.Printf("Opening %s: %v", b.title, err)
		return
	}
	b.window, b.release, b.place = window, func() {}, dsctl.Rect{}
	if window.Native() {
		if shown = dsctl.FindWindowByTitle(b.title); shown != nil {
			shown.Frameless()
			b.dockLocked(shown, place)
		}
	} else {
		go placeSoon(b.title, place)
	}
	go func() {
		<-window.Done() // Closed past this app, such as with Alt+F4: its place goes back all the same.
		b.mutex.Lock()
		defer b.mutex.Unlock()
		if b.window == window {
			b.release()
			b.window, b.release, b.place = nil, nil, dsctl.Rect{}
		}
	}()
}

// dockLocked puts the window at its edge, over every other window. b.place stays empty when Windows keeps nothing free.
func (b *bar) dockLocked(shown *dsctl.Window, place dsctl.Rect) {
	release, err := shown.Dock(place, b.edge)
	b.release, b.place = release, place
	if err != nil {
		log.Printf("%s lies over other windows: %v", b.title, err)
		b.place = dsctl.Rect{}
	}
	shown.Topmost()
}

// placeSoon puts a browser's window right once it shows: browsers place their windows themselves at first.
func placeSoon(title string, place dsctl.Rect) {
	for i := 0; i < 20; i++ {
		time.Sleep(300 * time.Millisecond)
		if window := dsctl.FindWindowByTitle(title); window != nil {
			window.Place(place)
			window.Topmost()
			return
		}
	}
}

func (b *bar) close() {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.closeLocked()
}

// closeLocked gives the place back first: Windows keeps it free for a window that is gone.
func (b *bar) closeLocked() {
	if b.window == nil {
		return
	}
	b.release()
	b.window.Close()
	b.window, b.release, b.place = nil, nil, dsctl.Rect{}
}
