// The recordings: a window of this app with the films and the robot's values. The camera program on this computer has
// them and serves the pages; without it, or with one from before those pages, the window shows this app's own page.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	recordingsTitle = "Galaxia Recordings"
	// Only on this computer: it shows its recordings to no other.
	cameraProgram = "http://localhost:8791"
	libraryPath   = "/recordings/library"
	// Thousands of recordings with all their marks are some megabytes.
	largestList = 64 << 20
)

// What the camera program on this computer can do.
const (
	recordingsOff   = "off"   // It does not run.
	recordingsNone  = "none"  // It runs, and keeps no recordings.
	recordingsOld   = "old"   // It has recordings, and no library.
	recordingsReady = "ready" // It has the library.
)

// recordingsView is what this app's own page shows.
type recordingsView struct {
	State   string `json:"state"`
	Address string `json:"address"` // The library, or the camera program's page.
	// The recordings of an older camera program, newest first.
	List json.RawMessage `json:"list,omitempty"`
}

// recordingsWindow is the window, once it was opened.
type recordingsWindow struct {
	mutex  sync.Mutex
	window *desktop.Window
}

// askCameras looks at the camera program at an address.
func askCameras(ctx context.Context, client *http.Client, address string) recordingsView {
	view := recordingsView{State: recordingsOff, Address: address + "/"}
	get := func(path string) (int, []byte) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+path, nil)
		if err != nil {
			return 0, nil
		}
		response, err := client.Do(request)
		if err != nil {
			return 0, nil
		}
		defer response.Body.Close()
		data, err := io.ReadAll(io.LimitReader(response.Body, largestList))
		if err != nil {
			return 0, nil
		}
		return response.StatusCode, data
	}
	if code, data := get(libraryPath); code == http.StatusOK && strings.Contains(string(data), "/recordings/library.js") {
		return recordingsView{State: recordingsReady, Address: address + libraryPath}
	} else if code == 0 {
		return view
	}
	code, data := get("/recordings.json")
	var list struct {
		Recordings json.RawMessage `json:"recordings"`
	}
	if code != http.StatusOK || json.Unmarshal(data, &list) != nil || list.Recordings == nil {
		view.State = recordingsNone
		return view
	}
	view.State, view.List = recordingsOld, list.Recordings
	return view
}

// openRecordings shows the window, over everything between the strip, the stops and the Driver Station.
func (a *app) openRecordings(ctx context.Context) error {
	ready := askCameras(ctx, a.client, cameraProgram).State == recordingsReady
	place, err := a.recordingsPlace()
	if err != nil {
		return err
	}
	a.recordings.mutex.Lock()
	defer a.recordings.mutex.Unlock()
	if window := a.recordings.window; window != nil {
		if ready {
			window.Show() // Where the person left it. This app's own page goes on to the library by itself.
			return nil
		}
		window.Close() // Its page may be one of a program that ended, which cannot say so.
		a.recordings.window = nil
	}
	address := fmt.Sprintf("http://localhost:%d/recordings.html", a.port)
	if ready {
		address = cameraProgram + libraryPath
	}
	window, err := desktop.Open(desktop.Options{Title: recordingsTitle, URL: address, Placed: true,
		X: place.X, Y: place.Y, Width: place.Width, Height: place.Height})
	if err != nil {
		return err
	}
	if !window.Native() {
		return nil // A browser's window can be handed on to one that was open: it cannot be found again.
	}
	if shown := dsctl.FindWindowByTitle(recordingsTitle); shown != nil {
		shown.Place(place) // Windows counts borders that do not show.
	}
	window.Show()
	a.recordings.window = window
	go func() {
		<-window.Done()
		a.recordings.mutex.Lock()
		defer a.recordings.mutex.Unlock()
		if a.recordings.window == window {
			a.recordings.window = nil
		}
	}()
	return nil
}

func (a *app) closeRecordings() {
	a.recordings.mutex.Lock()
	defer a.recordings.mutex.Unlock()
	if a.recordings.window != nil {
		a.recordings.window.Close()
		a.recordings.window = nil
	}
}

// recordingsPlace is where the window goes on the driver station screen: that of the dashboard and the code editor.
func (a *app) recordingsPlace() (dsctl.Rect, error) {
	monitors, err := dsctl.Monitors()
	if err != nil {
		return dsctl.Rect{}, err
	}
	monitor, err := a.chosenMonitor(monitors)
	if err != nil {
		return dsctl.Rect{}, err
	}
	a.mutex.Lock()
	settings := *a.settings
	a.mutex.Unlock()
	monitor, options := a.layoutFor(monitor, monitors, settings)
	program := nonEmpty(settings.DriverStation, dsctl.FindDriverStation())
	if ds := dsctl.FindWindow(dsctl.DriverStationNames(program)...); ds != nil {
		options.DriverStation = ds.Rect()
	}
	return dsctl.ComputeLayout(monitor, options).Middle(), nil
}

func (a *app) recordingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/recordings", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		writeJson(w, http.StatusOK, askCameras(ctx, a.client, cameraProgram))
	})
	mux.HandleFunc("POST /api/recordings/open", func(w http.ResponseWriter, r *http.Request) {
		if err := a.openRecordings(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "the recordings' window did not open: "+err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/recordings/mark", func(w http.ResponseWriter, r *http.Request) {
		if err := markNow(r.Context(), a.client, cameraProgram); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// markNow marks this moment on what is being recorded.
func markNow(ctx context.Context, client *http.Client, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"/recordings/mark",
		strings.NewReader(`{"ago": 0}`))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var answer struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&answer)
	return errors.New(nonEmpty(answer.Error, "the camera program answered "+response.Status))
}

// cameraLight is what the camera program says of its recording at /rec-light.json, in words to show as they are.
type cameraLight struct {
	State string `json:"state"`
	Level string `json:"level"` // "rec", "warn" or "".
	Text  string `json:"text"`
	Title string `json:"title"`
	// A film grows now, also where something is wrong with one of the cameras.
	Recording bool `json:"recording"`
	// The camera program can mark this moment.
	canMark bool
}

// runCameraLight asks for it while there is a strip to show it on.
func (a *app) runCameraLight(ctx context.Context, address string) {
	for {
		if a.stripBar.shown() {
			a.readCameraLight(ctx, address)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (a *app) readCameraLight(ctx context.Context, address string) {
	var light cameraLight
	if a.askGalaxia(ctx, address, "/rec-light.json", &light) != http.StatusOK {
		return // No camera program here, or an older one. What it said last is soon too old to show.
	}
	if light.Recording {
		var marks struct {
			Recording bool `json:"recording"`
		}
		light.canMark = a.askGalaxia(ctx, address, "/recordings/mark", &marks) == http.StatusOK && marks.Recording
	}
	a.strip.mutex.Lock()
	defer a.strip.mutex.Unlock()
	a.strip.cameras, a.strip.camerasAt = &light, time.Now()
}

func (facts stripFacts) camerasItem() *stripItem {
	light := facts.cameras
	if light == nil || light.Text == "" || light.State == "none" {
		return nil
	}
	item := &stripItem{Kind: "cameras", Label: "Cameras", Text: light.Text, Title: light.Title, Link: cameraProgram + "/",
		Mark: light.canMark}
	if light.Level == "rec" || light.Level == "warn" {
		item.Level = light.Level
	}
	return item
}
