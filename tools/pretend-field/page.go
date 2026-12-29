package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/look"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

//go:embed ui
var uiFiles embed.FS

// SensorState is a sensor as the page shows it.
type SensorState struct {
	Sensor
	On     bool    `json:"on"`
	Number float64 `json:"number"`
	Text   string  `json:"text"`
	Count  int64   `json:"count"`
	Away   bool    `json:"away"`
	Used   bool    `json:"used"` // The robot code reads it.
}

// State is all that the page shows.
type State struct {
	Connected bool              `json:"connected"`
	Problem   string            `json:"problem"`
	Silent    bool              `json:"silent"`
	Stopped   bool              `json:"stopped"`
	File      string            `json:"file"`
	Sensors   []SensorState     `json:"sensors"`
	Unknown   []string          `json:"unknown"` // Names the code uses that no sensor can have.
	Lamps     []Shown           `json:"lamps"`
	Marks     []MarkState       `json:"marks"`
	Watches   []StopwatchState  `json:"stopwatches"`
	Code      map[string]string `json:"code"`
}

// MarkState is a mark of the robot code.
type MarkState struct {
	Name  string  `json:"name"`
	On    bool    `json:"on"`
	Count int     `json:"count"`
	Ago   float64 `json:"ago"`
}

// StopwatchState is a stopwatch as the page shows it.
type StopwatchState struct {
	Stopwatch
	Running float64  `json:"running"` // Seconds, or 0.
	Last    *float64 `json:"last"`
	Count   int      `json:"count"`
}

// State says how everything stands.
func (field *Field) State() State {
	field.mu.Lock()
	defer field.mu.Unlock()
	state := State{Connected: field.connected, Problem: field.problem, Silent: field.silent, Stopped: field.stopped,
		File: field.file, Sensors: []SensorState{}, Unknown: []string{}, Lamps: []Shown{}, Marks: []MarkState{},
		Watches: []StopwatchState{}, Code: maps.Clone(field.code)}
	for _, sensor := range field.sensors {
		used := field.uses[sensor.Name]
		state.Sensors = append(state.Sensors, SensorState{Sensor: *sensor, On: sensor.on, Number: sensor.number,
			Text: sensor.text, Count: sensor.count, Away: field.away[deviceOf(sensor.Name)],
			Used: used != "" && used != "lamp" && used != "sound"})
	}
	for _, name := range slices.Sorted(maps.Keys(field.uses)) {
		if as := field.uses[name]; as != "lamp" && as != "sound" && field.sensor(name) == nil {
			state.Unknown = append(state.Unknown, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(field.lamps)) {
		state.Lamps = append(state.Lamps, show(name, field.lamps[name]))
	}
	for _, name := range slices.Sorted(maps.Keys(field.marks)) {
		mark := field.marks[name]
		state.Marks = append(state.Marks,
			MarkState{Name: name, On: mark.on, Count: mark.count, Ago: time.Since(mark.at).Seconds()})
	}
	for _, watch := range field.watches {
		one := StopwatchState{Stopwatch: *watch, Count: watch.count}
		if watch.count > 0 {
			last := watch.last
			one.Last = &last
		}
		if !watch.started.IsZero() {
			one.Running = time.Since(watch.started).Seconds()
		}
		state.Watches = append(state.Watches, one)
	}
	return state
}

// Order is one press on the page.
type Order struct {
	Do     string   `json:"do"`
	Name   string   `json:"name"`
	On     bool     `json:"on"`
	Kind   string   `json:"kind"`
	Number *float64 `json:"number"`
	Text   string   `json:"text"`
	After  *After   `json:"after"`
	Start  string   `json:"start"`
	Stop   string   `json:"stop"`
}

// Do carries out one press.
func (field *Field) Do(order Order) error {
	field.mu.Lock()
	defer field.mu.Unlock()
	switch order.Do {
	case "silent":
		field.silent = order.On
		field.wake()
		return nil
	case "stop":
		field.stopped = order.On
		field.shareStop()
		return nil
	case "away":
		if field.away[order.Name] != order.On {
			field.away[order.Name] = order.On
			field.send("Field/"+order.Name+"/Online", "boolean", !order.On)
		}
		return nil
	case "add":
		sensor := &Sensor{Name: strings.TrimSpace(order.Name), Kind: order.Kind, After: order.After}
		if err := field.addSensor(sensor); err != nil {
			return err
		}
		field.send("Field/"+deviceOf(sensor.Name)+"/Online", "boolean", !field.away[deviceOf(sensor.Name)])
		field.share(sensor)
		return field.save()
	case "addStopwatch":
		err := field.addStopwatch(&Stopwatch{Id: strings.TrimSpace(order.Name), Start: order.Start, Stop: order.Stop})
		if err != nil {
			return err
		}
		return field.save()
	case "removeStopwatch":
		field.watches = slices.DeleteFunc(field.watches, func(watch *Stopwatch) bool { return watch.Id == order.Name })
		return field.save()
	}
	sensor := field.sensor(order.Name)
	if sensor == nil {
		return fmt.Errorf("there is no sensor %s any more", order.Name)
	}
	switch order.Do {
	case "remove":
		// The code gets no more of it, as from a device that is gone.
		field.sensors = slices.DeleteFunc(field.sensors, func(other *Sensor) bool { return other == sensor })
		id := deviceOf(sensor.Name)
		if !slices.ContainsFunc(field.sensors, func(other *Sensor) bool { return deviceOf(other.Name) == id }) {
			field.send("Field/"+id+"/Online", "boolean", false)
		}
		return field.save()
	case "change":
		changed := &Sensor{Name: sensor.Name, Kind: order.Kind, After: order.After}
		rest := slices.DeleteFunc(slices.Clone(field.sensors), func(other *Sensor) bool { return other == sensor })
		before := field.sensors
		field.sensors = rest
		if err := field.addSensor(changed); err != nil {
			field.sensors = before
			return err
		}
		if changed.Kind == sensor.Kind {
			changed.on, changed.number, changed.text, changed.count = sensor.on, sensor.number, sensor.text, sensor.count
			sensor.turn++
		} else {
			// A topic keeps its type as long as somebody publishes it.
			field.generation++
			field.wake()
		}
		return field.save()
	}
	if field.away[deviceOf(sensor.Name)] {
		return fmt.Errorf("%s is not connected now", deviceOf(sensor.Name))
	}
	switch {
	case order.Do == "pass" && (sensor.Kind == Switch || sensor.Kind == Counter):
		field.pass(sensor)
	case order.Do == "set" && sensor.Kind == Switch:
		field.set(sensor, order.On)
	case order.Do == "set" && sensor.Kind == Text:
		sensor.text = order.Text
		field.share(sensor)
	case order.Do == "set" && sensor.Kind == Number && order.Number != nil:
		sensor.number = *order.Number
		field.share(sensor)
	default:
		return errors.New("that sensor cannot do this")
	}
	return nil
}

// Page serves the page, to this computer only.
func (field *Field) Page() http.Handler {
	mux := http.NewServeMux()
	for path, kind := range map[string]string{"/{$}": "text/html", "/page.js": "text/javascript"} {
		name := "ui/page" + map[string]string{"text/html": ".html", "text/javascript": ".js"}[kind]
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			data, _ := uiFiles.ReadFile(name)
			w.Header().Set("Content-Type", kind+"; charset=utf-8")
			_, _ = w.Write(data)
		})
	}
	look.Handle(mux, "/")
	answer := func(w http.ResponseWriter, status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, field.State())
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		var order Order
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&order)
		if err == nil {
			err = field.Do(order)
		}
		if err != nil {
			answer(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		answer(w, http.StatusOK, field.State())
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		// No page of another site, open in this computer's browser, clicks here.
		host, _, err := net.SplitHostPort(r.Host)
		origin := r.Header.Get("Origin")
		if err != nil || !slices.Contains([]string{"127.0.0.1", "localhost"}, host) ||
			origin != "" && origin != "http://"+r.Host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "requests from other pages are refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
