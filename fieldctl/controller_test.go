package fieldctl

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain keeps the tests out of this user's own folder of secrets.
func TestMain(m *testing.M) {
	folder, err := os.MkdirTemp("", "galaxia-secrets")
	if err != nil {
		log.Fatal(err)
	}
	secrets.Base = folder
	code := m.Run()
	_ = os.RemoveAll(folder)
	os.Exit(code)
}

func simulatedController(t *testing.T, start string) (*Controller, *SimulatedHardware) {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	for id, mode := range profile.Modes {
		mode.Radio.Firmware = "firmware/" + id + ".bin"
		if mode.Radio.TeamAccessPoint != nil {
			mode.Radio.TeamAccessPoint.WpaKey6 = "robotKey5987"
		}
	}
	hardware := NewSimulatedHardware(profile, start)
	hardware.Speed = 200
	radioPollInterval = 20 * time.Millisecond
	return NewController(profile, hardware, true), hardware
}

func waitForChange(t *testing.T, controller *Controller) *Change {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if change := controller.State().Change; change != nil && change.State != "running" {
			return change
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the change did not finish")
	return nil
}

func TestModeChangeToFmsAndBack(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.Refresh(t.Context())
	assert.Equal(t, "normal", controller.State().Mode)

	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, ErrBusy, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	states := map[string]string{}
	for _, step := range change.Steps {
		states[step.Id] = step.State
	}
	assert.Equal(t, map[string]string{"address": StepSkipped, "switch": StepDone, "radio": StepDone,
		"fms": StepDone, "galaxia-network": StepDone, "driver-stations": StepSkipped, "verify": StepDone}, states)
	assert.Equal(t, "fms", controller.State().Mode)
	assert.True(t, controller.State().Fms.Running)

	assert.Nil(t, controller.Start("normal"))
	change = waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	assert.Equal(t, "normal", controller.State().Mode)
	assert.Equal(t, "normal", controller.State().Switch.LastMode)
}

func TestNormalModeTurnsDriverStationsAwayFromGalaxia(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	own, _ := hardware.DriverStationControl(t.Context())
	assert.False(t, own)

	// Galaxia keeps running in normal mode, but no driver station may connect to it.
	assert.Nil(t, controller.Start("normal"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	states := map[string]string{}
	for _, step := range change.Steps {
		states[step.Id] = step.State
	}
	assert.Equal(t, StepDone, states["driver-stations"])
	assert.True(t, controller.State().Fms.Running)
	own, _ = hardware.DriverStationControl(t.Context())
	assert.True(t, own)

	// Back in FMS mode, Galaxia enables the robots again.
	assert.Nil(t, controller.Start("fms"))
	change = waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "driver-stations" {
			assert.Equal(t, StepDone, step.State)
		}
	}
	own, _ = hardware.DriverStationControl(t.Context())
	assert.False(t, own)
	assert.Equal(t, "fms", controller.State().Mode)
}

func TestNormalModeWithoutGalaxiaSkipsDriverStations(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	assert.Nil(t, controller.Start("normal"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "driver-stations" {
			assert.Equal(t, StepSkipped, step.State)
		}
	}
}

func TestGalaxiaStartedInNormalModeTurnsDriverStationsAway(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	controller.Refresh(t.Context())
	assert.Equal(t, "normal", controller.State().Mode)
	assert.Nil(t, hardware.StartFms(t.Context()))
	own, _ := hardware.DriverStationControl(t.Context())
	assert.False(t, own)

	controller.Refresh(t.Context())
	own, _ = hardware.DriverStationControl(t.Context())
	assert.True(t, own)
	assert.Equal(t, "normal", controller.State().Mode)
}

func TestFmsModeRefreshLeavesDriverStationControlAlone(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	controller.Refresh(t.Context())
	own, _ := hardware.DriverStationControl(t.Context())
	assert.False(t, own)
	assert.Equal(t, "fms", controller.State().Mode)
}

func TestDriverStationsInControlMode(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "fms", controller.State().Mode)

	assert.Nil(t, controller.Start("fms-ds"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		switch step.Id {
		case "radio", "switch", "fms":
			assert.Equal(t, StepSkipped, step.State, step.Id)
		case "driver-stations":
			assert.Equal(t, StepDone, step.State)
		}
	}
	own, _ := hardware.DriverStationControl(t.Context())
	assert.True(t, own)
	assert.Equal(t, "fms-ds", controller.State().Mode)

	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "fms", controller.State().Mode)
}

func TestModeChangeAgainSkipsWhatIsRight(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "radio" {
			assert.Equal(t, StepSkipped, step.State)
		}
	}
}

func TestModeChangeWaitsForManualSwitch(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.Hardware = &manualSwitchHardware{controller.Hardware.(*SimulatedHardware)}
	assert.Nil(t, controller.Start("fms"))
	deadline := time.Now().Add(5 * time.Second)
	for {
		change := controller.State().Change
		if change.Steps[1].State == StepWaiting {
			assert.NotEmpty(t, change.Steps[1].Manual)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the switch step never waited")
		}
		time.Sleep(10 * time.Millisecond)
	}
	controller.ConfirmManual("switch")
	assert.Equal(t, "done", waitForChange(t, controller).State)
}

type manualSwitchHardware struct {
	*SimulatedHardware
}

func (hardware *manualSwitchHardware) Switch() SwitchDriver {
	return &ManualSwitch{profile: hardware.Profile}
}

func TestProfileValidate(t *testing.T) {
	assert.Nil(t, DefaultProfile().Validate())
	profile := DefaultProfile()
	profile.Switch.Driver = "netgear"
	profile.Modes["fms"].Address.Ip = "nope"
	profile.Modes["fms"].Switch.Ports["red1"] = PortVlans{Untagged: 5000}
	err := profile.Validate()
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "netgear")
		assert.Contains(t, err.Error(), "nope")
		assert.Contains(t, err.Error(), "5000")
	}
}

func TestProfileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field.yaml")
	profile, err := LoadProfile(path)
	assert.Nil(t, err)
	profile.Switch.Password = "pw"
	assert.Nil(t, profile.Save())
	again, err := LoadProfile(path)
	assert.Nil(t, err)
	assert.Equal(t, "pw", again.Switch.Password)
	assert.Equal(t, 5987, again.Modes["normal"].Radio.TeamAccessPoint.TeamNumber)
	assert.Equal(t, []string{"fms", "fms-ds", "normal"}, again.ModeIds())
}

func TestUndoAfterCancelledChange(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.Refresh(t.Context())
	assert.NotNil(t, controller.Undo())

	assert.Nil(t, controller.Start("fms"))
	controller.Cancel()
	change := waitForChange(t, controller)
	assert.Equal(t, "cancelled", change.State)
	assert.Equal(t, "normal", change.From)

	assert.Nil(t, controller.Undo())
	change = waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	assert.True(t, change.Undo)
	assert.Equal(t, "normal", change.Target)
	assert.Equal(t, "fms", change.From)
	assert.Equal(t, "normal", controller.State().Mode)
}

func TestModeChangeRefusedDuringMatch(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	hardware.mutex.Lock()
	hardware.field.MatchRunning = true
	hardware.mutex.Unlock()
	controller.Refresh(t.Context())

	err := controller.Start("normal")
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "match is running")
	}
	assert.NotNil(t, controller.Start("fms-ds"))
	for _, mode := range controller.State().Modes {
		assert.Equal(t, mode.Id != "fms", mode.Blocker != "", mode.Id)
	}
	// Nothing was touched.
	assert.Equal(t, "fms", controller.State().Mode)
	assert.Equal(t, "done", controller.State().Change.State)

	hardware.mutex.Lock()
	hardware.field.MatchRunning = false
	hardware.mutex.Unlock()
	controller.Refresh(t.Context())
	assert.Nil(t, controller.Start("normal"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
}

func TestModeChangeRefusedWithoutFirmware(t *testing.T) {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	hardware := NewSimulatedHardware(profile, "fms")
	hardware.Speed = 200
	radioPollInterval = 20 * time.Millisecond
	// Not the simulated field: the firmware files count, and there are none.
	controller := NewController(profile, hardware, false)
	controller.Refresh(t.Context())
	assert.Equal(t, "fms", controller.State().Mode)

	// Normal mode needs a flash, so it is refused before the address or the switch is touched.
	err := controller.Start("normal")
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "No firmware for Normal mode")
	}
	assert.Nil(t, controller.State().Change)
	assert.Equal(t, "", controller.State().Switch.LastMode)

	// The other FMS mode runs the firmware the radio already has: no file is needed.
	for _, mode := range controller.State().Modes {
		assert.Equal(t, mode.Id == "normal", mode.Blocker != "", mode.Id)
	}
	assert.Nil(t, controller.Start("fms-ds"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "fms-ds", controller.State().Mode)
}

func TestConfirmWithNothingWaitingDoesNotPileUp(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.Hardware = &manualSwitchHardware{controller.Hardware.(*SimulatedHardware)}
	// More presses than the channel holds, with no change at all: none blocks, none is kept.
	for i := 0; i < 10; i++ {
		controller.ConfirmManual("switch")
	}
	assert.Nil(t, controller.Start("fms"))
	deadline := time.Now().Add(5 * time.Second)
	for controller.State().Change.Steps[1].State != StepWaiting {
		if time.Now().After(deadline) {
			t.Fatal("the switch step never waited")
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, StepWaiting, controller.State().Change.Steps[1].State, "an old press answered the step")
	controller.ConfirmManual("switch")
	assert.Equal(t, "done", waitForChange(t, controller).State)
}

func TestModeChangeRefusedWhileNetworkIsApplied(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.mutex.Lock()
	controller.network.apply.Running = true
	controller.mutex.Unlock()
	assert.Equal(t, ErrBusy, controller.Start("fms"))
}

func TestAMatchStartedSinceTheLastLookStopsAChange(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.NoError(t, hardware.StartFms(t.Context()))
	controller.Refresh(t.Context())
	assert.Equal(t, "fms", controller.State().Mode)

	// A match starts in Galaxia between two looks at the field.
	hardware.mutex.Lock()
	hardware.field.MatchRunning = true
	hardware.mutex.Unlock()
	err := controller.Start("normal")
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "A match is running")
	}
	assert.Nil(t, controller.State().Change)
}

// A Galaxia that runs but does not say whether a match is under way (it wants a login the field app has no token
// for) stops a change, rather than counting as no match.
func TestAGalaxiaThatDoesNotSayStopsAChange(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	assert.NoError(t, hardware.StartFms(t.Context()))
	controller.Refresh(t.Context())
	hardware.mutex.Lock()
	hardware.fieldStatusErr = errors.New("Galaxia FMS wants a login")
	hardware.mutex.Unlock()
	err := controller.Start("normal")
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "cannot tell whether a match is under way")
		assert.Contains(t, err.Error(), "wants a login")
	}
	assert.Nil(t, controller.State().Change)

	hardware.mutex.Lock()
	hardware.fieldStatusErr = nil
	hardware.mutex.Unlock()
	assert.NoError(t, controller.Start("normal"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
}

func TestCancelWhileTheRadioFlashesSaysItFlashesAnyway(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	controller.Refresh(t.Context())
	hardware.mutex.Lock()
	hardware.Speed = 4 // a flash long enough to cancel in
	hardware.mutex.Unlock()
	assert.Nil(t, controller.Start("fms"))
	flashing := func() bool {
		change := controller.State().Change
		for _, step := range change.Steps {
			if step.Id == "radio" && step.State == StepRunning && strings.HasPrefix(step.Detail, "Flashing") {
				return true
			}
		}
		return false
	}
	if !assert.Eventually(t, flashing, 30*time.Second, 10*time.Millisecond) {
		return
	}
	controller.Cancel()
	change := waitForChange(t, controller)
	assert.Equal(t, "cancelled", change.State)
	for _, step := range change.Steps {
		if step.Id == "radio" {
			assert.Contains(t, step.Error, "already taken the new firmware")
		}
	}
}

func TestASlowListenerGetsTheNewestState(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	states, cancel := controller.Subscribe()
	defer cancel()
	for i := range 20 {
		controller.update(func(state *FieldState) { state.FieldName = fmt.Sprintf("field %d", i) })
	}
	var last FieldState
	for len(states) > 0 {
		last = <-states
	}
	assert.Equal(t, "field 19", last.FieldName)
}

func TestMissingAddresses(t *testing.T) {
	want := AddressMode{Kind: "static", Ip: "10.0.100.5", Extra: []string{"192.168.2.5/24", "192.168.69.5/24"}}
	assert.Equal(t, []string{"192.168.2.5"}, missingAddresses(want, []string{"10.0.100.5/24", "192.168.69.5/24"}))
	assert.Empty(t, missingAddresses(want, []string{"10.0.100.5/24", "192.168.2.5/24", "192.168.69.5/24"}))
	assert.Empty(t, missingAddresses(AddressMode{Kind: "dhcp"}, nil))
}

func TestSwitchBehind(t *testing.T) {
	profile := DefaultProfile()
	assert.False(t, switchBehind(profile, "fms", "fms"))
	assert.False(t, switchBehind(profile, "fms-ds", "fms"), "the two FMS modes share their VLANs")
	assert.True(t, switchBehind(profile, "normal", "fms"))
	assert.False(t, switchBehind(profile, "", "fms"), "a mode that cannot be told says nothing")
}

// A change cancelled while the radio flashes leaves the radio flashing. Undo right after waits for that flash to end
// instead of skipping the radio (which still answers with its old firmware for a moment) or calling it unplugged, so
// that the field really ends up back in its old mode.
func TestUndoWaitsForTheFlashItCancelled(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	controller.Refresh(t.Context())
	hardware.mutex.Lock()
	hardware.Speed = 20
	hardware.mutex.Unlock()
	assert.Nil(t, controller.Start("fms"))
	flashing := func() bool {
		for _, step := range controller.State().Change.Steps {
			if step.Id == "radio" && step.State == StepRunning && strings.HasPrefix(step.Detail, "Flashing") {
				return true
			}
		}
		return false
	}
	if !assert.Eventually(t, flashing, 30*time.Second, 5*time.Millisecond) {
		return
	}
	controller.Cancel()
	assert.Equal(t, "cancelled", waitForChange(t, controller).State)
	assert.Nil(t, controller.Undo())
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "radio" {
			assert.Contains(t, strings.Join(step.Log, "\n"), "still flashing")
			assert.NotEqual(t, StepSkipped, step.State, "the radio was flashing to FMS mode's firmware")
		}
	}
	assert.Equal(t, "normal", controller.State().Mode)
}

// A change to normal mode cancelled while the radio takes its access point settings leaves it rebooting at normal
// mode's address. Undo right after looks for it at every mode's address, not only FMS mode's, and finds it.
func TestUndoFindsARadioRebootingAtItsOldAddress(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	controller.Refresh(t.Context())
	hardware.mutex.Lock()
	hardware.Speed = 20
	hardware.mutex.Unlock()
	assert.Nil(t, controller.Start("normal"))
	configuring := func() bool {
		for _, step := range controller.State().Change.Steps {
			if step.Id == "radio-config" && step.State != StepPending {
				return true
			}
		}
		return false
	}
	if !assert.Eventually(t, configuring, 30*time.Second, 2*time.Millisecond) {
		return
	}
	controller.Cancel()
	hardware.mutex.Lock()
	hardware.Speed = 200
	hardware.mutex.Unlock()
	if change := waitForChange(t, controller); change.State != "cancelled" {
		t.Skipf("the change finished before the cancel (%s)", change.State)
	}
	assert.Nil(t, controller.Undo())
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "fms", controller.State().Mode)
}
