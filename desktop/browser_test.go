package desktop

import (
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	assert.Equal(t, "galaxia-stops", slug("Galaxia Stops"))
	assert.Equal(t, "screen-2", slug("  Screen #2 "))
}

func TestBrowserArgs(t *testing.T) {
	args := strings.Join(browserArgs(Options{Title: "Galaxia Field", URL: "http://localhost:1/", Width: 800,
		Height: 600}), " ")
	assert.Contains(t, args, "--app=http://localhost:1/")
	assert.Contains(t, args, "galaxia-window-galaxia-field")
	assert.Contains(t, args, "--window-position=80,60")
	assert.Contains(t, args, "--window-size=800,600")

	args = strings.Join(browserArgs(Options{Title: "Galaxia Stops", URL: "u", Placed: true, X: -1900, Y: 10,
		Width: 400, Height: 300}), " ")
	assert.Contains(t, args, "--window-position=-1900,10")
}

func TestNoNativeWindowAwayFromWindows(t *testing.T) {
	if NativeAvailable() {
		t.Skip("this computer has WebView2")
	}
	_, err := openNative(Options{Title: "x"})
	assert.Error(t, err)
	assert.False(t, ShowExisting("Galaxia FMS"))
}
