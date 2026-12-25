package camera

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
)

// It only reads the names: it opens no camera, so none is turned on.
func TestCameraNames(t *testing.T) {
	_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	defer windows.CoUninitialize()
	assert.Nil(t, eachCamera(func(name string, _ *comObject) bool {
		t.Logf("camera %q", name)
		assert.NotEmpty(t, name)
		return false
	}))
	_, err := findFilter("no such camera")
	assert.ErrorContains(t, err, "not there")
}
