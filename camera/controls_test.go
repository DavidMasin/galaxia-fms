package camera

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// fakeCamera chooses its exposure by itself until it is locked.
type fakeCamera struct {
	now       Controls
	locked    Controls
	automatic bool
}

func (camera *fakeCamera) read() Controls { return camera.now }
func (camera *fakeCamera) lock(controls Controls) error {
	camera.locked, camera.automatic = controls, false
	return nil
}
func (camera *fakeCamera) unlock() error {
	camera.automatic = true
	return nil
}
func (camera *fakeCamera) close() {}

func TestLock(t *testing.T) {
	webcam := &fakeCamera{now: Controls{controlExposure: -6, controlFocus: 30}, automatic: true}
	openControls = func(string) (cameraControls, error) { return webcam, nil }
	defer func() { openControls = openCameraControls }()

	folder := t.TempDir()
	agent, err := NewAgent("ffmpeg", folder)
	assert.Nil(t, err)
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.Cameras = []CameraSettings{{Name: "a", Kind: KindUSB, ID: "x", On: true, Allowed: true},
			{Name: "net", Kind: KindNetwork, ID: "rtsp://10.0.100.60/", On: true, Allowed: true}}
		return nil
	}))
	on, off := true, false
	assert.ErrorContains(t, agent.Do(Command{Camera: "a", Lock: &on}), "no picture")
	assert.ErrorIs(t, agent.Do(Command{Camera: "net", Lock: &on}), errNoControls)
	assert.ErrorIs(t, agent.Do(Command{Camera: "none", Lock: &on}), errNoControls)

	sender := &Sender{Name: "a"}
	sender.setState(StateLive, "")
	agent.running["a"] = &runningCamera{sender: sender}
	agent.began("a")
	assert.True(t, webcam.automatic, "nothing is locked before somebody asks for it")
	assert.Nil(t, agent.Do(Command{Camera: "a", Lock: &on}))
	assert.Equal(t, webcam.now, webcam.locked)
	assert.False(t, webcam.automatic)
	assert.True(t, agent.report().Cameras[0].Locked)

	// The computer was off, and so was the camera.
	*webcam = fakeCamera{now: Controls{controlExposure: -3, controlFocus: 99}, automatic: true}
	settings, err := LoadSettings(filepath.Join(folder, "settings.json"))
	assert.Nil(t, err)
	agent.settings = settings
	agent.began("a")
	assert.Equal(t, Controls{controlExposure: -6, controlFocus: 30}, webcam.locked, "as it was, not as it is now")

	assert.Nil(t, agent.Do(Command{Camera: "a", Lock: &off}))
	assert.True(t, webcam.automatic)
	assert.False(t, agent.report().Cameras[0].Locked)
}

func TestLockFromTheReceiver(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	report := Report{ID: "pc", Name: "FIELD", Cameras: []ReportCamera{{Name: "a", Kind: KindUSB, CanLock: true, Locked: true,
		SenderState: SenderState{State: StateLive, Since: time.Now()}}}}
	sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", report)
	assert.True(t, receiver.status().Cameras[0].Locked)
	assert.Equal(t, http.StatusNoContent, sendJSON(t, receiver, "POST", "/api/cameras/a", "127.0.0.1", "localhost:8791",
		map[string]any{"lock": false}).Code)
	assert.Contains(t, sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", report).Body.String(), `"lock":false`)
}
