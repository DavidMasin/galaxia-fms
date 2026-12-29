// Package dsctl is the driver station computer's side: its screens, the windows of the FRC Driver Station and
// Elastic, and the stop panel. The layout is worked out here, apart from Windows, so it can be tested anywhere.

package dsctl

// Rect is a screen rectangle in physical pixels.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r Rect) Right() int  { return r.X + r.Width }
func (r Rect) Bottom() int { return r.Y + r.Height }

// Monitor is one screen.
type Monitor struct {
	Id      string  `json:"id"` // Windows' name for it, such as \\.\DISPLAY2
	Name    string  `json:"name"`
	Bounds  Rect    `json:"bounds"`
	Work    Rect    `json:"work"` // Without the taskbar.
	Primary bool    `json:"primary"`
	Scale   float64 `json:"scale"`
}

// LayoutOptions say how the chosen screen is shared out.
type LayoutOptions struct {
	// The stop panel's width; it sits beside the Driver Station, at the bottom right.
	PanelWidth int `json:"panelWidth"`
	// The Driver Station's own size, which it keeps; zero uses its usual size.
	DriverStation Rect `json:"driverStation"`
	// What the screen is arranged for; "" is a match. The programming layout puts the code editor on another screen
	// when Others has one.
	Kind   string    `json:"kind"`
	Others []Monitor `json:"-"`
}

// What a screen is arranged for.
const (
	KindMatch       = "match"       // The Driver Station, the dashboard and the stops.
	KindPractice    = "practice"    // The same, under the strip.
	KindProgramming = "programming" // The strip, and the code editor beside the dashboard.
)

// Layout is where each window goes.
type Layout struct {
	DriverStation Rect `json:"driverStation"`
	Dashboard     Rect `json:"dashboard"`
	Panel         Rect `json:"panel"`
	// Empty in a layout without them.
	Strip  Rect `json:"strip"`
	Editor Rect `json:"editor"`
	// The screen the code editor goes on, when it is not the one arranged.
	EditorMonitor string `json:"editorMonitor,omitempty"`
}

// The FRC Driver Station is a fixed-height strip, about this size at 100% scaling.
const (
	defaultDriverStationWidth  = 1100
	defaultDriverStationHeight = 240
	defaultPanelWidth          = 340
	stripHeight                = 40
)

// ComputeLayout puts the Driver Station along the bottom left of the screen at its own size, the stop panel to its
// right along the bottom, and the dashboard over everything above, as the Driver Station's own docking does.
func ComputeLayout(monitor Monitor, options LayoutOptions) Layout {
	work := monitor.Work
	if work.Width == 0 || work.Height == 0 {
		work = monitor.Bounds
	}
	scale := monitor.Scale
	if scale <= 0 {
		scale = 1
	}
	dsWidth, dsHeight := options.DriverStation.Width, options.DriverStation.Height
	if dsWidth <= 0 || dsHeight <= 0 {
		dsWidth, dsHeight = int(defaultDriverStationWidth*scale), int(defaultDriverStationHeight*scale)
	}
	panelWidth := options.PanelWidth
	if panelWidth <= 0 {
		panelWidth = int(defaultPanelWidth * scale)
	}
	// On a narrow screen the Driver Station gives up width to the panel, never more than half; the panel takes the
	// rest of the row.
	if dsWidth+panelWidth > work.Width {
		dsWidth = max(work.Width-panelWidth, work.Width/2)
	}
	dsHeight = min(dsHeight, work.Height/2)
	bottom := work.Bottom() - dsHeight
	layout := Layout{
		DriverStation: Rect{X: work.X, Y: bottom, Width: dsWidth, Height: dsHeight},
		Panel:         Rect{X: work.X + dsWidth, Y: bottom, Width: work.Width - dsWidth, Height: dsHeight},
		Dashboard:     Rect{X: work.X, Y: work.Y, Width: work.Width, Height: work.Height - dsHeight},
	}
	if options.Kind == KindPractice || options.Kind == KindProgramming {
		// The Driver Station and the stops stay where they are in a match, which is where hands look for them.
		height := int(stripHeight * scale)
		layout.Strip = Rect{X: work.X, Y: work.Y, Width: work.Width, Height: height}
		layout.Dashboard.Y += height
		layout.Dashboard.Height -= height
	}
	if options.Kind == KindProgramming {
		if other := editorMonitor(options.Others, monitor.Id); other != nil {
			layout.Editor, layout.EditorMonitor = other.Work, other.Id
		} else {
			layout.Editor = layout.Dashboard
			layout.Editor.Width = work.Width * 3 / 5
			layout.Dashboard.X += layout.Editor.Width
			layout.Dashboard.Width -= layout.Editor.Width
		}
	}
	return layout
}

// editorMonitor is the screen for the code editor: the main one, or another, but not the one arranged.
func editorMonitor(monitors []Monitor, arranged string) *Monitor {
	var other *Monitor
	for i := range monitors {
		if monitors[i].Id != arranged && (other == nil || monitors[i].Primary) {
			other = &monitors[i]
		}
	}
	return other
}

// WithStrip gives a screen back the line that a strip on it has reserved: Windows leaves it out of the work area, and
// the layout would take it off a second time.
func (monitor Monitor) WithStrip(strip Rect) Monitor {
	if strip.Height > 0 && monitor.Work.X == strip.X && monitor.Work.Y == strip.Bottom() {
		monitor.Work.Y -= strip.Height
		monitor.Work.Height += strip.Height
	}
	return monitor
}
