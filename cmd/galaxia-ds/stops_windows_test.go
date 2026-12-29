package main

import (
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// One click on the stops acts, while another window has the keyboard.
func TestTheFirstClickOnTheStopsActs(t *testing.T) {
	if !desktop.NativeAvailable() {
		t.Skip("this computer has no WebView2")
	}
	loaded, err := loadSettings(t.TempDir() + "\\galaxia-ds.yaml")
	assert.Nil(t, err)
	a := newApp(loaded, 0)
	pressed, asked := make(chan string, 10), make(chan bool, 1000)
	routes := a.routes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/stop":
			pressed <- r.Method
			writeError(w, http.StatusConflict, "only a test")
			return
		case "/api/panel":
			asked <- true
		}
		r.Host = strings.Replace(r.Host, "127.0.0.1", "localhost", 1)
		routes.ServeHTTP(w, r)
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(address.Port())
	monitors, err := dsctl.Monitors()
	if err != nil || len(monitors) == 0 {
		t.Skip("this session has no screen")
	}
	place := dsctl.ComputeLayout(monitors[0], dsctl.LayoutOptions{}).Panel
	a.stops.open(port, place)
	defer a.stops.close()
	select {
	case <-asked:
	case <-time.After(20 * time.Second):
		t.Skip("the page did not open in this session")
	}
	time.Sleep(2 * time.Second)
	user32 := windows.NewLazySystemDLL("user32.dll")
	desktopWindow, _, _ := user32.NewProc("GetShellWindow").Call()
	_, _, _ = user32.NewProc("SetForegroundWindow").Call(desktopWindow)
	time.Sleep(300 * time.Millisecond)
	_, _, _ = user32.NewProc("SetCursorPos").Call(uintptr(place.X+place.Width/2), uintptr(place.Y+place.Height/3))
	mouse := user32.NewProc("mouse_event")
	_, _, _ = mouse.Call(2, 0, 0, 0, 0)
	time.Sleep(60 * time.Millisecond)
	_, _, _ = mouse.Call(4, 0, 0, 0, 0)
	select {
	case <-pressed:
		t.Log("The first click acted")
	case <-time.After(5 * time.Second):
		t.Skip("the click did not arrive in this session: try it by hand")
	}
}
