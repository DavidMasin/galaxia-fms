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
	// The width of the stops along the right edge; zero uses the usual one. NoPanel gives their place to the others.
	PanelWidth int  `json:"panelWidth"`
	NoPanel    bool `json:"noPanel"`
	// The Driver Station's window. It keeps its size, and its place if it has docked itself; zero uses its usual size.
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
	defaultPanelWidth          = 120
	stripHeight                = 40
)

// ComputeLayout puts the Driver Station along the bottom left of the screen at its own size, the stops along the right edge,
// and the dashboard over what is left. The Driver Station takes the width it needs whatever it is given (1280 at 100% for
// the FIRST one), so the stops end above it where both do not fit side by side: they must never lie under it.
func ComputeLayout(monitor Monitor, options LayoutOptions) Layout {
	work := monitor.Work
	if work.Width == 0 || work.Height == 0 {
		work = monitor.Bounds
	}
	scale := monitor.Scale
	if scale <= 0 {
		scale = 1
	}
	ds := options.DriverStation
	if ds.Width > 0 && ds.Height > 0 && ds.Y >= work.Bottom() && ds.Right() > work.X && ds.X < work.Right() {
		// Docked: its line is out of the work area already, and it holds its place itself.
	} else {
		if ds.Width <= 0 || ds.Height <= 0 {
			ds.Width, ds.Height = int(defaultDriverStationWidth*scale), int(defaultDriverStationHeight*scale)
		}
		ds.Width, ds.Height = min(ds.Width, work.Width), min(ds.Height, work.Height/2)
		ds.X, ds.Y = work.X, work.Bottom()-ds.Height
	}
	panelWidth := options.PanelWidth
	if panelWidth <= 0 {
		panelWidth = int(defaultPanelWidth * scale)
	}
	panelWidth = min(panelWidth, work.Width/3)
	bottom := min(ds.Y, work.Bottom())
	layout := Layout{
		DriverStation: ds,
		Panel:         Rect{X: work.Right() - panelWidth, Y: work.Y, Width: panelWidth, Height: bottom - work.Y},
		Dashboard:     Rect{X: work.X, Y: work.Y, Width: work.Width - panelWidth, Height: bottom - work.Y},
	}
	if ds.Right() <= layout.Panel.X {
		layout.Panel.Height = work.Height
	}
	if options.NoPanel {
		layout.Dashboard.Width = work.Width
	}
	if options.Kind == KindPractice || options.Kind == KindProgramming {
		height := int(stripHeight * scale)
		layout.Strip = Rect{X: work.X, Y: work.Y, Width: work.Width, Height: height}
		for _, below := range []*Rect{&layout.Dashboard, &layout.Panel} {
			below.Y += height
			below.Height -= height
		}
	}
	if options.Kind == KindProgramming {
		if other := editorMonitor(options.Others, monitor.Id); other != nil {
			layout.Editor, layout.EditorMonitor = other.Work, other.Id
		} else {
			layout.Editor = layout.Dashboard
			layout.Editor.Width = layout.Dashboard.Width * 3 / 5
			layout.Dashboard.X += layout.Editor.Width
			layout.Dashboard.Width -= layout.Editor.Width
		}
	}
	return layout
}

// Middle is what the strip, the stops and the Driver Station leave of the screen: the dashboard's place, with that of a
// code editor beside it.
func (layout Layout) Middle() Rect {
	middle := layout.Dashboard
	if layout.EditorMonitor == "" && layout.Editor.Width > 0 {
		middle.X, middle.Width = layout.Editor.X, layout.Dashboard.Right()-layout.Editor.X
	}
	return middle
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

// WithStops does the same with the column of the stops.
func (monitor Monitor) WithStops(stops Rect) Monitor {
	if stops.Width > 0 && monitor.Work.Right() == stops.X && monitor.Work.Y <= stops.Y && stops.Y < monitor.Bounds.Bottom() {
		monitor.Work.Width += stops.Width
	}
	return monitor
}

// Edge is the side of a screen that a window is docked to.
type Edge uint32

const (
	EdgeTop   Edge = 1 // As Windows counts them.
	EdgeRight Edge = 2
)

// Program is a program with a window, to choose from the open ones.
type Program struct {
	Title string `yaml:"title,omitempty" json:"title"`
	Path  string `yaml:"path,omitempty" json:"path"`
}
