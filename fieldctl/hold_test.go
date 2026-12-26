package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHoldKeepsModeChangesAway(t *testing.T) {
	profile := DefaultProfile()
	hardware := NewSimulatedHardware(profile, "normal")
	controller := NewController(profile, hardware, true)
	assert.NoError(t, controller.Interruptible())
	release, err := controller.Hold()
	assert.NoError(t, err)
	assert.ErrorIs(t, controller.Start("fms"), errHeld)
	assert.ErrorIs(t, controller.ApplyNetwork("test"), errHeld)
	release()

	controller.mutex.Lock()
	controller.network.apply.Running = true
	controller.mutex.Unlock()
	_, err = controller.Hold()
	assert.Error(t, err)
	assert.Error(t, controller.Interruptible())
}

func TestStartFmsWhenReady(t *testing.T) {
	profile := DefaultProfile()
	hardware := NewSimulatedHardware(profile, "normal")
	hardware.Speed = 1000
	controller := NewController(profile, hardware, true)
	setMode := func(mode string) {
		controller.mutex.Lock()
		controller.state.Mode = mode
		controller.mutex.Unlock()
	}
	setMode("normal")
	done := make(chan struct{})
	go func() {
		controller.StartFmsWhenReady(t.Context(), 5*time.Millisecond)
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	assert.False(t, hardware.FmsRunning(t.Context()), "normal mode leaves Galaxia as it is")
	setMode("fms")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it did not start")
	}
	assert.True(t, hardware.FmsRunning(t.Context()))
}

func TestInstalledProgramsAreTheOnesStarted(t *testing.T) {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	profile.Fms.Exe = filepath.Join(t.TempDir(), "other.exe")
	assert.Equal(t, profile.Fms.Exe, profile.FmsProgram())
	programs := t.TempDir()
	profile.SetPrograms(programs)
	assert.Equal(t, programs, filepath.Dir(profile.FmsProgram()))
	assert.True(t, strings.HasPrefix(filepath.Base(profile.FmsProgram()), "galaxia-fms"))
	assert.Equal(t, filepath.Join(programs, "static"), profile.ProgramFile("static"))
}
