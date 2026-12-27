package camera

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// fakeCamera is a camera whose settings are in a file, as each task runs in a program of its own.
type fakeCamera string

type fakeControls struct {
	Now, Locked Controls
	Broken      bool
}

func (camera fakeCamera) load() fakeControls {
	var controls fakeControls
	data, _ := os.ReadFile(string(camera))
	_ = json.Unmarshal(data, &controls)
	return controls
}

func (camera fakeCamera) save(controls fakeControls) {
	data, _ := json.Marshal(controls)
	_ = os.WriteFile(string(camera), data, 0o600)
}

func (camera fakeCamera) read() Controls {
	controls := camera.load()
	if controls.Broken {
		os.Exit(3) // As a driver would do to the program.
	}
	return controls.Now
}

func (camera fakeCamera) lock(controls Controls) Controls {
	camera.save(fakeControls{Now: controls, Locked: controls})
	return controls
}

func (camera fakeCamera) unlock() error {
	camera.save(fakeControls{Now: camera.load().Now})
	return nil
}

func (camera fakeCamera) close() {}

func TestLock(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_CONTROLS", "1")
	folder := t.TempDir()
	webcam := fakeCamera(filepath.Join(folder, "webcam"))
	chosen := Controls{controlExposure: -6, controlFocus: 30}
	webcam.save(fakeControls{Now: chosen})
	agent, err := NewAgent("ffmpeg", folder)
	assert.Nil(t, err)
	agent.Program = os.Args[0]
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.Cameras = []CameraSettings{{Name: "a", Kind: KindUSB, ID: string(webcam), On: true, Allowed: true},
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
	assert.Empty(t, webcam.load().Locked, "nothing is locked before somebody asks for it")
	assert.Nil(t, agent.Do(Command{Camera: "a", Lock: &on}))
	assert.Equal(t, chosen, webcam.load().Locked)
	assert.True(t, agent.report().Cameras[0].Locked)

	// The camera was without power.
	webcam.save(fakeControls{Now: Controls{controlExposure: -3, controlFocus: 99}})
	agent.began("a")
	assert.Equal(t, chosen, webcam.load().Locked, "as it was, not as it is now")

	// Its driver breaks down: that is tried twice, and only the settings are lost.
	webcam.save(fakeControls{Now: chosen, Broken: true})
	agent.began("a")
	agent.began("a")
	assert.Equal(t, failedLock{2, "the camera's driver broke down"}, agent.unlocked["a"])
	webcam.save(fakeControls{Now: chosen})
	agent.began("a")
	assert.Empty(t, webcam.load().Locked, "not tried a third time")

	assert.Nil(t, agent.Do(Command{Camera: "a", Lock: &on}))
	assert.Empty(t, agent.unlocked)
	webcam.save(fakeControls{Now: chosen, Broken: true})
	assert.ErrorContains(t, agent.Do(Command{Camera: "a", Lock: &off}), "broke down")
	assert.False(t, agent.report().Cameras[0].Locked, "it is not locked again")

	webcam.save(fakeControls{})
	assert.ErrorContains(t, agent.Do(Command{Camera: "a", Lock: &on}), errNoControls.Error())
	assert.False(t, agent.report().Cameras[0].Locked)
}

func TestLockFromTheReceiver(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	setUpBefore(receiver, "a")
	report := Report{ID: "pc", Name: "FIELD", Cameras: []ReportCamera{{Name: "a", Kind: KindUSB, CanLock: true, Locked: true,
		SenderState: SenderState{State: StateLive, Since: time.Now()}}}}
	sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", report)
	assert.True(t, receiver.status().Cameras[0].Locked)
	assert.Equal(t, http.StatusNoContent, sendJSON(t, receiver, "POST", "/api/cameras/a", "127.0.0.1", "localhost:8791",
		map[string]any{"lock": false}).Code)
	assert.Contains(t, sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", report).Body.String(), `"lock":false`)
}
