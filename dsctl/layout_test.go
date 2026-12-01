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
