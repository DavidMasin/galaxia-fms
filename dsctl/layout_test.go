package dsctl

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestComputeLayout(t *testing.T) {
	monitor := Monitor{Bounds: Rect{1920, 0, 1920, 1080}, Work: Rect{1920, 0, 1920, 1040}, Scale: 1}
	layout := ComputeLayout(monitor, LayoutOptions{DriverStation: Rect{Width: 1100, Height: 240}})
	assert.Equal(t, Rect{1920, 800, 1100, 240}, layout.DriverStation)
	assert.Equal(t, Rect{3020, 800, 820, 240}, layout.Panel)
	assert.Equal(t, Rect{1920, 0, 1920, 800}, layout.Dashboard)
}

func TestComputeLayoutNarrowScreen(t *testing.T) {
	monitor := Monitor{Work: Rect{0, 0, 1280, 720}, Scale: 1}
	layout := ComputeLayout(monitor, LayoutOptions{DriverStation: Rect{Width: 1100, Height: 240}, PanelWidth: 340})
	assert.Equal(t, 940, layout.DriverStation.Width)
	assert.Equal(t, 340, layout.Panel.Width)
	assert.Equal(t, 1280, layout.Panel.Right())
	assert.Equal(t, 480, layout.Dashboard.Height)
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
	assert.Equal(t, match.DriverStation, alone.DriverStation, "the stops stay where hands know them")
	assert.Equal(t, match.Panel, alone.Panel)
	assert.Equal(t, Rect{0, 0, 1920, 40}, alone.Strip)
	assert.Equal(t, Rect{0, 40, 1152, 760}, alone.Editor)
	assert.Equal(t, Rect{1152, 40, 768, 760}, alone.Dashboard)
	assert.Empty(t, alone.EditorMonitor)

	two := ComputeLayout(second, LayoutOptions{Kind: KindProgramming, Others: []Monitor{laptop, second, third}})
	assert.Equal(t, laptop.Work, two.Editor, "the main screen before another")
	assert.Equal(t, "1", two.EditorMonitor)
	assert.Equal(t, Rect{1920, 40, 1920, 760}, two.Dashboard)

	practice := ComputeLayout(laptop, LayoutOptions{Kind: KindPractice})
	assert.Equal(t, Rect{0, 40, 1920, 760}, practice.Dashboard)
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
}
