package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var uiFiles embed.FS

type app struct {
	settings *settings
	port     int
	panel    *dsctl.StopPanel
	client   *http.Client

	mutex      sync.Mutex
	field      fieldView
	discovered map[string]fieldctl.Beacon
	arranged   *arrangement
	lastJoin   string
	panelView  *desktop.Window
	message    string
}

// fieldView is the field app as this driver station sees it.
type fieldView struct {
	Address string               `json:"address"`
	Found   bool                 `json:"found"`
	Error   string               `json:"error"`
	State   *fieldctl.FieldState `json:"state"`
}

// arrangement is the last layout applied, which "keep arranged" holds the windows to.
type arrangement struct {
	Monitor dsctl.Monitor `json:"monitor"`
	Layout  dsctl.Layout  `json:"layout"`
	At      time.Time     `json:"at"`
}

func newApp(settings *settings, port int) *app {
	return &app{
		settings: settings, port: port, panel: dsctl.NewStopPanel(settings.DeviceId, settings.Token),
		client: &http.Client{Timeout: 4 * time.Second}, discovered: map[string]fieldctl.Beacon{},
	}
}

func (a *app) run(ctx context.Context) {
	go func() {
		_ = fieldctl.Listen(ctx, func(beacon fieldctl.Beacon) {
			a.mutex.Lock()
			a.discovered[beacon.Address] = beacon
			a.mutex.Unlock()
		})
	}()
	go a.panel.Run(ctx, a.joinField)
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		a.pollField(ctx)
		a.keepArranged()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *app) fieldAddress() string {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.settings.Field != "" {
		return a.settings.Field
	}
	for address := range a.discovered {
		return address
	}
	return ""
}

func (a *app) fieldRequest(ctx context.Context, method, path string, body any, result any) error {
	address := a.fieldAddress()
	if address == "" {
		return fmt.Errorf("no field app found on this network yet")
	}
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://"+address+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if a.settings.FieldKey != "" {
		request.Header.Set("X-Field-Key", a.settings.FieldKey)
	}
	response, err := a.client.Do(request)
	if err != nil {
		return fmt.Errorf("the field app at %s does not answer", address)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if response.StatusCode/100 != 2 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &problem)
		return fmt.Errorf("%s", nonEmpty(problem.Error, response.Status))
	}
	if result != nil {
		return json.Unmarshal(data, result)
	}
	return nil
}

func (a *app) pollField(ctx context.Context) {
	state := &fieldctl.FieldState{}
	err := a.fieldRequest(ctx, http.MethodGet, "/api/state", nil, state)
	view := fieldView{Address: a.fieldAddress(), Found: err == nil}
	if err != nil {
		view.Error = err.Error()
	} else {
		view.State = state
	}
	a.mutex.Lock()
	a.field = view
	a.mutex.Unlock()
	// The stop panel goes through the FMS only while it runs and enables the robots; with the driver stations in
	// control its E-STOP is the Driver Station's space bar.
	fmsUrl := ""
	if err == nil && state.Fms.Running && (state.Change == nil || state.Change.State != "running") {
		fmsUrl = state.Fms.DriverStationUrl
		for _, mode := range state.Modes {
			if mode.Id == state.Mode && mode.DriverStationsInControl {
				fmsUrl = ""
			}
		}
	}
	a.panel.SetFms(fmsUrl)
}

// joinField asks the field app to approve the stop panel and bind it to this station, once per station.
func (a *app) joinField() {
	a.mutex.Lock()
	key := a.settings.Station + "@" + a.fieldAddressLocked()
	if a.lastJoin == key && a.panel.State().Approved {
		a.mutex.Unlock()
		return
	}
	station := a.settings.Station
	a.mutex.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := a.fieldRequest(ctx, http.MethodPost, "/api/ds/join",
		fieldctl.StopPanel{DeviceId: a.settings.DeviceId, Station: station}, nil)
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if err != nil {
		a.message = "Stop panel: " + err.Error()
		log.Printf("Joining the field: %v", err)
		return
	}
	a.lastJoin = key
	a.message = ""
}

func (a *app) fieldAddressLocked() string {
	if a.settings.Field != "" {
		return a.settings.Field
	}
	for address := range a.discovered {
		return address
	}
	return ""
}

// chosenMonitor is the screen in the settings, or the first one that is not the main screen.
func (a *app) chosenMonitor(monitors []dsctl.Monitor) (dsctl.Monitor, error) {
	if len(monitors) == 0 {
		return dsctl.Monitor{}, fmt.Errorf("Windows reports no screens")
	}
	for _, monitor := range monitors {
		if monitor.Id == a.settings.Monitor {
			return monitor, nil
		}
	}
	for _, monitor := range monitors {
		if !monitor.Primary {
			return monitor, nil
		}
	}
	return monitors[0], nil
}

// arrange starts what is missing and puts the three windows on the chosen screen.
func (a *app) arrange() error {
	monitors, err := dsctl.Monitors()
	if err != nil {
		return err
	}
	monitor, err := a.chosenMonitor(monitors)
	if err != nil {
		return err
	}
	var problems []string
	dsPath := nonEmpty(a.settings.DriverStation, dsctl.FindDriverStation())
	ds, err := dsctl.EnsureRunning(dsPath, 20*time.Second, dsctl.DriverStationNames(dsPath)...)
	if err != nil {
		problems = append(problems, err.Error())
	}
	options := dsctl.LayoutOptions{PanelWidth: a.settings.PanelWidth}
	if ds != nil {
		// The Driver Station keeps its own size; the rest is fitted around it.
		size := ds.Rect()
		options.DriverStation = dsctl.Rect{Width: size.Width, Height: size.Height}
	}
	layout := dsctl.ComputeLayout(monitor, options)
	if ds != nil {
		ds.Place(layout.DriverStation)
	}
	// The Driver Station often starts the dashboard itself; give it a moment before starting another.
	elastic := dsctl.FindWindow(dsctl.ElasticExe)
	for i := 0; elastic == nil && ds != nil && i < 8; i++ {
		time.Sleep(500 * time.Millisecond)
		elastic = dsctl.FindWindow(dsctl.ElasticExe)
	}
	if elastic == nil {
		elastic, err = dsctl.EnsureRunning(nonEmpty(a.settings.Elastic, dsctl.FindElastic()), 20*time.Second,
			dsctl.ElasticExe)
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if elastic != nil {
		elastic.Place(layout.Dashboard)
	}
	a.openPanel(layout.Panel)
	a.mutex.Lock()
	a.arranged = &arrangement{Monitor: monitor, Layout: layout, At: time.Now()}
	a.mutex.Unlock()
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// openPanel shows the stop panel where the layout puts it, opening its window if it has none.
func (a *app) openPanel(place dsctl.Rect) {
	if window := dsctl.FindWindowByTitle(dsctl.PanelTitle); window != nil {
		window.Place(place)
		return
	}
	view, err := desktop.Open(desktop.Options{Title: dsctl.PanelTitle,
		URL:    fmt.Sprintf("http://localhost:%d/panel.html", a.port),
		Placed: true, X: place.X, Y: place.Y, Width: place.Width, Height: place.Height})
	if err == nil {
		a.mutex.Lock()
		a.panelView = view
		a.mutex.Unlock()
		// Browsers place app windows themselves at first, and Place allows for the invisible resize borders; put it
		// right once it shows.
		go func() {
			for i := 0; i < 20; i++ {
				time.Sleep(300 * time.Millisecond)
				if window := dsctl.FindWindowByTitle(dsctl.PanelTitle); window != nil {
					window.Place(place)
					return
				}
			}
		}()
	}
}

// keepArranged puts back a window that moved off its place, or a program that was restarted.
func (a *app) keepArranged() {
	a.mutex.Lock()
	arranged := a.arranged
	keep := a.settings.KeepArranged
	dsPath := a.settings.DriverStation
	a.mutex.Unlock()
	if arranged == nil || !keep || !dsctl.Supported || time.Since(arranged.At) < 3*time.Second {
		return
	}
	for _, item := range []struct {
		window *dsctl.Window
		place  dsctl.Rect
	}{
		{dsctl.FindWindow(dsctl.DriverStationNames(dsPath)...), arranged.Layout.DriverStation},
		{dsctl.FindWindow(dsctl.ElasticExe), arranged.Layout.Dashboard},
		{dsctl.FindWindowByTitle(dsctl.PanelTitle), arranged.Layout.Panel},
	} {
		if item.window == nil {
			continue
		}
		now := item.window.Rect()
		// Only a window that left the screen is put back, so a quick look elsewhere is not fought over.
		if now.X+now.Width/2 < arranged.Monitor.Bounds.X || now.X+now.Width/2 > arranged.Monitor.Bounds.Right() ||
			now.Y+now.Height/2 < arranged.Monitor.Bounds.Y || now.Y+now.Height/2 > arranged.Monitor.Bounds.Bottom() {
			item.window.Place(item.place)
		}
	}
}

// closePanel closes the stop panel's window, when the app closes.
func (a *app) closePanel() {
	a.mutex.Lock()
	view := a.panelView
	a.mutex.Unlock()
	if view != nil {
		view.Close()
	}
}

// identify shows each screen's number on it for a few seconds.
func (a *app) identify() error {
	monitors, err := dsctl.Monitors()
	if err != nil {
		return err
	}
	for i, monitor := range monitors {
		size := 260
		x := monitor.Bounds.X + (monitor.Bounds.Width-size)/2
		y := monitor.Bounds.Y + (monitor.Bounds.Height-size)/2
		view, err := desktop.Open(desktop.Options{Title: fmt.Sprintf("Screen %d", i+1),
			URL: fmt.Sprintf("http://localhost:%d/identify.html?n=%d&name=%s",
				a.port, i+1, strings.ReplaceAll(monitor.Name, " ", "%20")),
			Placed: true, X: x, Y: y, Width: size, Height: size})
		if err == nil {
			go func() {
				time.Sleep(3500 * time.Millisecond)
				view.Close()
			}()
		}
	}
	return nil
}

type appState struct {
	Settings  *settings              `json:"settings"`
	Monitors  []dsctl.Monitor        `json:"monitors"`
	Chosen    string                 `json:"chosen"`
	Preview   dsctl.Layout           `json:"preview"`
	Arranged  *arrangement           `json:"arranged"`
	Field     fieldView              `json:"field"`
	Panel     dsctl.PanelState       `json:"panel"`
	Programs  map[string]programView `json:"programs"`
	Message   string                 `json:"message"`
	Supported bool                   `json:"supported"`
	Fields    []fieldctl.Beacon      `json:"fields"`
}

type programView struct {
	Path    string `json:"path"`
	Running bool   `json:"running"`
}

func (a *app) state() appState {
	monitors, _ := dsctl.Monitors()
	chosen, _ := a.chosenMonitor(monitors)
	dsPath := nonEmpty(a.settings.DriverStation, dsctl.FindDriverStation())
	ds := dsctl.FindWindow(dsctl.DriverStationNames(dsPath)...)
	options := dsctl.LayoutOptions{PanelWidth: a.settings.PanelWidth}
	if ds != nil {
		size := ds.Rect()
		options.DriverStation = dsctl.Rect{Width: size.Width, Height: size.Height}
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	var fields []fieldctl.Beacon
	for _, beacon := range a.discovered {
		fields = append(fields, beacon)
	}
	return appState{
		Settings: a.settings, Monitors: monitors, Chosen: chosen.Id, Preview: dsctl.ComputeLayout(chosen, options),
		Arranged: a.arranged, Field: a.field, Panel: a.panel.State(), Message: a.message,
		Supported: dsctl.Supported, Fields: fields,
		Programs: map[string]programView{
			"driverStation": {Path: dsPath, Running: ds != nil},
			"elastic": {Path: nonEmpty(a.settings.Elastic, dsctl.FindElastic()),
				Running: dsctl.FindWindow(dsctl.ElasticExe) != nil},
		},
	}
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	ui, _ := fs.Sub(uiFiles, "ui")
	mux.Handle("GET /", http.FileServer(http.FS(ui)))
	mux.HandleFunc("GET /base.css", fieldctl.BaseCssHandler)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, a.state())
	})
	// The field app's practice timer, opened from here with the field key it needs to start and stop it.
	mux.HandleFunc("GET /timer", func(w http.ResponseWriter, r *http.Request) {
		address := a.fieldAddress()
		if address == "" {
			writeError(w, http.StatusServiceUnavailable, "the field app is not found yet")
			return
		}
		a.mutex.Lock()
		key := a.settings.FieldKey
		a.mutex.Unlock()
		target := "http://" + address + "/timer.html"
		if key != "" {
			target += "?key=" + url.QueryEscape(key)
		}
		http.Redirect(w, r, target, http.StatusFound)
	})
	mux.HandleFunc("GET /api/panel", func(w http.ResponseWriter, r *http.Request) {
		a.mutex.Lock()
		field := a.field
		station := a.settings.Station
		a.mutex.Unlock()
		writeJson(w, http.StatusOK, map[string]any{"panel": a.panel.State(), "station": station, "field": field})
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var update settings
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&update); err != nil {
			writeError(w, http.StatusBadRequest, "the settings do not read")
			return
		}
		a.mutex.Lock()
		stationChanged := update.Station != a.settings.Station
		a.settings.Monitor, a.settings.Station, a.settings.Field = update.Monitor, update.Station, update.Field
		a.settings.DriverStation, a.settings.Elastic = update.DriverStation, update.Elastic
		a.settings.PanelWidth = update.PanelWidth
		a.settings.ArrangeOnStart, a.settings.KeepArranged = update.ArrangeOnStart, update.KeepArranged
		if stationChanged {
			a.lastJoin = ""
		}
		err := a.settings.save()
		a.mutex.Unlock()
		if stationChanged {
			go a.joinField()
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJson(w, http.StatusOK, a.state())
	})
	mux.HandleFunc("POST /api/field-key", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Key string `json:"key"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request)
		a.mutex.Lock()
		a.settings.FieldKey = request.Key
		_ = a.settings.save()
		a.mutex.Unlock()
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/arrange", func(w http.ResponseWriter, r *http.Request) {
		if err := a.arrange(); err != nil {
			writeJson(w, http.StatusOK, map[string]string{"warning": err.Error()})
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/identify", func(w http.ResponseWriter, r *http.Request) {
		if err := a.identify(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Kind string `json:"kind"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request)
		route, err := a.panel.Press(request.Kind)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("%s pressed, sent by %s", strings.ToUpper(request.Kind), route)
		writeJson(w, http.StatusOK, map[string]string{"route": route})
	})
	mux.HandleFunc("POST /api/field/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if action != "mode" && action != "cancel" && action != "dismiss" {
			writeError(w, http.StatusNotFound, "unknown action")
			return
		}
		var body any
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		var result any
		if err := a.fieldRequest(r.Context(), http.MethodPost, "/api/"+action, body, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJson(w, http.StatusOK, result)
	})
	return localOnly(mux)
}

// localOnly refuses pages asked for under another host name, so that no web page elsewhere can drive the app
// through the browser (DNS rebinding).
func localOnly(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
		if host != "localhost" && host != "127.0.0.1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && r.Header.Get("Origin") != "" &&
			!strings.HasPrefix(r.Header.Get("Origin"), "http://localhost:") &&
			!strings.HasPrefix(r.Header.Get("Origin"), "http://127.0.0.1:") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func writeJson(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJson(w, status, map[string]string{"error": message})
}

func nonEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
