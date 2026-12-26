package camera

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Only on Linux: no other system gives cameras such names, and Windows allows no file with a colon in its name.
func TestLinuxDevices(t *testing.T) {
	folder := t.TempDir()
	link := func(name, target string) {
		path := filepath.Join(folder, name)
		assert.Nil(t, os.MkdirAll(filepath.Dir(path), 0o755))
		assert.Nil(t, os.WriteFile(filepath.Join(folder, target), nil, 0o644))
		assert.Nil(t, os.Symlink(filepath.Join(folder, target), path))
	}
	// Two cameras of one model without serial numbers: by-id shows only one of them.
	link("by-id/usb-Cheap_Cam-video-index0", "video2")
	link("by-id/usb-Cheap_Cam-video-index1", "video3")
	link("by-path/platform-1-usb-0:1.1:1.0-video-index0", "video0")
	link("by-path/platform-1-usb-0:1.2:1.0-video-index0", "video2")
	link("by-path/platform-1-usbv2-0:1.2:1.0-video-index0", "video2")
	link("by-path/platform-bcm2835-codec-video-index0", "video10")
	names := []string{}
	for _, device := range linuxDevices(folder) {
		names = append(names, device.Name)
	}
	assert.Equal(t, []string{"Cheap Cam", "platform-1-usb-0:1.1:1.0"}, names)
}
