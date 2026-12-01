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
}

// Layout is where each window goes.
type Layout struct {
	DriverStation Rect `json:"driverStation"`
	Dashboard     Rect `json:"dashboard"`
	Panel         Rect `json:"panel"`
}

// The FRC Driver Station is a fixed-height strip, about this size at 100% scaling.
const (
	defaultDriverStationWidth  = 1100
	defaultDriverStationHeight = 240
	defaultPanelWidth          = 340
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
	// On a narrow screen the Driver Station gives up width to the panel, never the other way round.
	if dsWidth+panelWidth > work.Width {
		dsWidth = max(work.Width-panelWidth, work.Width/2)
		panelWidth = work.Width - dsWidth
	}
	dsHeight = min(dsHeight, work.Height/2)
	bottom := work.Bottom() - dsHeight
	return Layout{
		DriverStation: Rect{X: work.X, Y: bottom, Width: dsWidth, Height: dsHeight},
		Panel:         Rect{X: work.X + dsWidth, Y: bottom, Width: work.Width - dsWidth, Height: dsHeight},
		Dashboard:     Rect{X: work.X, Y: work.Y, Width: work.Width, Height: work.Height - dsHeight},
	}
}
