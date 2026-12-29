package dsctl

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestComputeLayout(t *testing.T) {
	monitor := Monitor{Bounds: Rect{1920, 0, 1920, 1080}, Work: Rect{1920, 0, 1920, 1040}, Scale: 1}
	layout := ComputeLayout(monitor, LayoutOptions{DriverStation: Rect{Width: 1100, Height: 240}})
	assert.Equal(t, Rect{1920, 800, 1100, 240}, layout.DriverStation)
	assert.Equal(t, Rect{3720, 0, 120, 1040}, layout.Panel, "the whole right edge, beside the Driver Station")
	assert.Equal(t, Rect{1920, 0, 1800, 800}, layout.Dashboard)

	without := ComputeLayout(monitor, LayoutOptions{DriverStation: Rect{Width: 1100, Height: 240}, NoPanel: true})
	assert.Equal(t, Rect{1920, 0, 1920, 800}, without.Dashboard)
	assert.Equal(t, layout.Panel, without.Panel, "where they come when the field changes its mode")
}

// The FIRST Driver Station takes 1280 at 100% and no less: on a laptop's screen the stops have to end above it.
func TestTheDriverStationNeverLiesOverTheStops(t *testing.T) {
	overlap := func(a, b Rect) bool {
		return a.X < b.Right() && b.X < a.Right() && a.Y < b.Bottom() && b.Y < a.Bottom()
	}
	for _, scale := range []float64{1, 1.25, 1.5} {
		for _, width := range []int{1280, 1366, 1536, 1920, 2560} {
			monitor := Monitor{Work: Rect{0, 0, int(float64(width) * scale), int(800 * scale)}, Scale: scale}
			for _, kind := range []string{KindMatch, KindPractice, KindProgramming} {
				ds := Rect{Width: int(1280 * scale), Height: int(200 * scale)}
				layout := ComputeLayout(monitor, LayoutOptions{DriverStation: ds, Kind: kind})
				assert.Equal(t, ds.Width, layout.DriverStation.Width, "it is not asked to be narrower than it can be")
				for name, other := range map[string]Rect{"Driver Station": layout.DriverStation, "dashboard": layout.Dashboard,
					"editor": layout.Editor, "strip": layout.Strip} {
					assert.False(t, overlap(layout.Panel, other), "%s at %d, scale %v, %s", name, width, scale, kind)
				}
				assert.Equal(t, monitor.Work.Right(), layout.Panel.Right())
			}
		}
	}
	// Docked, it has taken its line out of the work area itself, and is left where it is.
	docked := Rect{0, 840, 1920, 200}
	layout := ComputeLayout(Monitor{Work: Rect{0, 0, 1920, 840}, Scale: 1}, LayoutOptions{DriverStation: docked})
	assert.Equal(t, docked, layout.DriverStation)
	assert.Equal(t, Rect{1800, 0, 120, 840}, layout.Panel)
	assert.Equal(t, 840, layout.Dashboard.Height)
}

func TestComputeLayoutScalesDefaults(t *testing.T) {
	monitor := Monitor{Work: Rect{0, 0, 2560, 1400}, Scale: 1.5}
	layout := ComputeLayout(monitor, LayoutOptions{})
	assert.Equal(t, 360, layout.DriverStation.Height)
	assert.Equal(t, 1650, layout.DriverStation.Width)
}

func TestComputeLayoutForProgramming(t *testing.T) {
	laptop := Monitor{Id: "1", Bounds: Rect{0, 0, 1920, 1080}, Work: Rect{0, 0, 1920, 1040}, Scale: 1, Primary: true}
	second := Monitor{Id: "2", Bounds: Rect{1920, 0, 1920, 1080}, Work: Rect{1920, 0, 1920, 1040}, Scale: 1}
	third := Monitor{Id: "3", Bounds: Rect{3840, 0, 1920, 1080}, Work: Rect{3840, 0, 1920, 1040}, Scale: 1}
	match := ComputeLayout(laptop, LayoutOptions{Kind: KindMatch})
	assert.Equal(t, match, ComputeLayout(laptop, LayoutOptions{}))
	assert.Zero(t, match.Strip)
	assert.Zero(t, match.Editor)

	alone := ComputeLayout(laptop, LayoutOptions{Kind: KindProgramming, Others: []Monitor{laptop}})
	assert.Equal(t, match.DriverStation, alone.DriverStation, "it stays where it is")
	assert.Equal(t, Rect{1800, 40, 120, 1000}, alone.Panel)
	assert.Equal(t, Rect{0, 0, 1920, 40}, alone.Strip)
	assert.Equal(t, Rect{0, 40, 1080, 760}, alone.Editor)
	assert.Equal(t, Rect{1080, 40, 720, 760}, alone.Dashboard)
	assert.Empty(t, alone.EditorMonitor)
	assert.Equal(t, Rect{0, 40, 1800, 760}, alone.Middle(), "with the editor's place, up to the stops")

	two := ComputeLayout(second, LayoutOptions{Kind: KindProgramming, Others: []Monitor{laptop, second, third}})
	assert.Equal(t, laptop.Work, two.Editor, "the main screen before another")
	assert.Equal(t, "1", two.EditorMonitor)
	assert.Equal(t, Rect{1920, 40, 1800, 760}, two.Dashboard)
	assert.Equal(t, two.Dashboard, two.Middle(), "the editor is on another screen")

	practice := ComputeLayout(laptop, LayoutOptions{Kind: KindPractice})
	assert.Equal(t, Rect{0, 40, 1800, 760}, practice.Dashboard)
	assert.Zero(t, practice.Editor)
}

// Once the strip has its line, Windows leaves it out of the work area: arranging again must not take off another.
func TestArrangingAgainUnderAStrip(t *testing.T) {
	monitor := Monitor{Id: "1", Work: Rect{0, 0, 1920, 1040}, Scale: 1}
	first := ComputeLayout(monitor, LayoutOptions{Kind: KindPractice})
	docked := monitor
	docked.Work = Rect{0, 40, 1920, 1000}
	assert.Equal(t, first, ComputeLayout(docked.WithStrip(first.Strip), LayoutOptions{Kind: KindPractice}))
	assert.Equal(t, monitor, monitor.WithStrip(first.Strip), "before Windows has said so")
	assert.Equal(t, monitor, monitor.WithStrip(Rect{}))

	docked.Bounds, docked.Work = Rect{0, 0, 1920, 1080}, Rect{0, 40, 1800, 1000}
	monitor.Bounds = docked.Bounds
	assert.Equal(t, monitor, docked.WithStrip(first.Strip).WithStops(first.Panel))
	assert.Equal(t, monitor, monitor.WithStops(first.Panel).WithStops(Rect{}), "nothing is reserved")
}
