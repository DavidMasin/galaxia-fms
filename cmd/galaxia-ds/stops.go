// The stops' window, and whether a press stopped the robot: said from what Galaxia sees, never from the press itself.

package main

import (
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"strings"
	"time"
)

const (
	// How long what a press did stays on the button.
	pressShown   = 10 * time.Second
	stoppedShown = 4 * time.Second
	// How long a stop may take to show in what Galaxia says, before the button says that nothing is known.
	pressAnswer    = 1500 * time.Millisecond
	pressAnswerFms = 4 * time.Second
	// What Galaxia had read before the press says nothing about it.
	pressSettles = 300 * time.Millisecond
)

// lastPress is the last press on a stop here.
type lastPress struct {
	kind  string
	route string
	at    time.Time
	// Galaxia had the station stopped at some time since.
	seen bool
	// When the stop first showed. A robot that is enabled again later is not one that a press failed to stop.
	stopped time.Time
}

// pressResult is what a press did, for the button.
type pressResult struct {
	Kind string `json:"kind"`
	// "sent" (not known yet), "stopped", "moving" (the robot is still enabled) or "unknown".
	State string `json:"state"`
	Text  string `json:"text"`
}

// press sends a stop, and keeps what to look for afterwards.
func (a *app) press(kind string) (string, error) {
	at := time.Now()
	route, err := a.panel.Press(kind)
	if err == nil {
		a.mutex.Lock()
		a.pressed = &lastPress{kind: kind, route: route, at: at}
		a.mutex.Unlock()
	}
	return route, err
}

// noteStop looks for the last press among the stops that Galaxia has in force. The caller holds the mutex.
func (a *app) noteStop(health []fieldctl.StationHealth) {
	if a.pressed == nil {
		return
	}
	for _, station := range health {
		if station.Station == a.settings.Station &&
			(station.EStop || a.pressed.kind == "astop" && station.AStop) {
			a.pressed.seen = true
		}
	}
}

// pressResult is what the last press did, or nil when there was none lately.
func (a *app) pressResult(now time.Time) *pressResult {
	result, pressed := a.lookAtPress(now)
	if result == nil {
		return nil
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if result.State == "stopped" && pressed.stopped.IsZero() {
		pressed.stopped = now
	}
	if !pressed.stopped.IsZero() && now.Sub(pressed.stopped) > stoppedShown {
		return nil
	}
	return result
}

func (a *app) lookAtPress(now time.Time) (*pressResult, *lastPress) {
	a.mutex.Lock()
	pressed := a.pressed
	if pressed == nil || now.Sub(pressed.at) > pressShown {
		a.mutex.Unlock()
		return nil, nil
	}
	last := *pressed
	a.mutex.Unlock()
	result := &pressResult{Kind: last.kind, State: "sent", Text: "Sent"}
	waited := now.Sub(last.at)
	if last.route == "fms" {
		switch {
		case last.seen:
			result.State, result.Text = "stopped", "Galaxia has the stop"
		case waited > pressAnswerFms:
			result.State, result.Text = "unknown", "Galaxia has not confirmed it: use the field's stop"
		}
		return result, pressed
	}
	instead := "press the space bar"
	if a.fieldHoldsRobots() {
		instead = "use the field's E-stop" // The Driver Station ignores its keys in a match with the FMS.
	}
	a.strip.mutex.Lock()
	robot, at := a.strip.robot, a.strip.robotAt
	a.strip.mutex.Unlock()
	if robot != nil && robot.Age != nil {
		at = at.Add(-time.Duration(*robot.Age * float64(time.Second))) // When the robot said it, not when it was read.
	}
	known := robot != nil && robot.Connected && robot.Enabled != nil && at.After(last.at.Add(pressSettles))
	switch {
	case known && robot.EStop:
		result.State, result.Text = "stopped", "The robot is E-stopped"
	case known && !*robot.Enabled:
		result.State, result.Text = "stopped", "The robot is disabled"
	case waited <= pressAnswer:
	case known:
		result.State, result.Text = "moving", "STILL ENABLED: "+instead
	default:
		result.State, result.Text = "unknown", "Not stopped? "+strings.ToUpper(instead[:1])+instead[1:]
	}
	return result, pressed
}

// openStops shows the stops where the layout puts them, or not at all in normal mode when they are not wanted there.
func (a *app) openStops(place dsctl.Rect) {
	if a.stopsHidden() {
		a.stops.close()
		return
	}
	a.stops.open(a.port, place)
}

// fieldMode is the mode the field is in, or nil when that is not known. The caller holds the mutex.
func (a *app) fieldMode() *fieldctl.ModeView {
	if !a.field.Found {
		return nil
	}
	return checkFacts{field: a.field}.mode()
}

// fieldHoldsRobots says whether Galaxia enables the robots and not the driver stations.
func (a *app) fieldHoldsRobots() bool {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	mode := a.fieldMode()
	return mode != nil && mode.UsesFms && !mode.DriverStationsInControl
}

// stopsHidden says whether the field is known to be in a mode without the FMS, and the stops are not wanted there. When
// nothing is known they show.
func (a *app) stopsHidden() bool {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	mode := a.fieldMode()
	return a.settings.HideStops && mode != nil && !mode.UsesFms
}

// tendStops shows and hides the stops as the field changes its mode.
func (a *app) tendStops() {
	a.mutex.Lock()
	arranged, wanted := a.arranged, a.settings.HideStops
	a.mutex.Unlock()
	if arranged == nil || !wanted || !dsctl.Supported || a.stopsHidden() == !a.stops.shown() {
		return
	}
	a.openStops(arranged.Layout.Panel)
}
