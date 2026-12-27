// What an update of the installed programs needs of the field app: where the programs are, whether the field may be
// interrupted, and Galaxia FMS started again after the computer was.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"path/filepath"
	"runtime"
	"time"
)

var errHeld = errors.New("the field app is about to close for an update: change the mode once it is back")

// SetPrograms says which folder the installed programs are in.
func (profile *Profile) SetPrograms(folder string) {
	profile.programs = folder
}

// FmsProgram is the Galaxia FMS this app starts.
func (profile *Profile) FmsProgram() string {
	if profile.programs == "" {
		return profile.Resolve(profile.Fms.Exe)
	}
	// This app runs as administrator, and the profile is a file that every program of this user can write to.
	name := "galaxia-fms"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(profile.programs, name)
}

// StrangeFms is the folder of a running Galaxia FMS that is not the installed one, or "". It has the matches of that
// folder, so this app must not take it for its own.
func (profile *Profile) StrangeFms() string {
	installation, _ := update.Find()
	if profile.programs == "" || installation == nil {
		return ""
	}
	if stranger := installation.Stranger("fms"); stranger != nil {
		return stranger.Folder
	}
	return ""
}

// strangeFmsError says what to do about it.
func strangeFmsError(folder string) error {
	return fmt.Errorf("a Galaxia FMS that was copied by hand runs from %s, with the matches of that folder: when no "+
		"match is running, close its window and start the installed Galaxia FMS", folder)
}

// SetVersion notes the version of this app, for the driver station apps.
func (controller *Controller) SetVersion(version string) {
	controller.update(func(state *FieldState) { state.Version = version })
}

// ProgramFile is a file that comes with the programs, by its path below their folder.
func (profile *Profile) ProgramFile(path string) string {
	if profile.programs == "" {
		return profile.Resolve(path)
	}
	return filepath.Join(profile.programs, path)
}

// Interruptible says why the field app and Galaxia FMS must not be closed now, if they must not. It asks Galaxia
// itself, and takes no answer for a no.
func (controller *Controller) Interruptible() error {
	if folder := controller.Profile.StrangeFms(); folder != "" && !controller.Simulated {
		return strangeFmsError(folder)
	}
	running, err := controller.liveMatchState()
	if err != nil {
		return errors.New("Galaxia FMS is running, but does not say whether a match is under way (" + err.Error() + ")")
	}
	if running {
		return errors.New("a match is running: wait for it to end")
	}
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	return controller.busyLocked()
}

func (controller *Controller) busyLocked() error {
	if controller.state.Change != nil && controller.state.Change.State == "running" || controller.network.apply.Running {
		return errors.New("the field's mode or the switch is being changed: wait for that to finish")
	}
	return nil
}

// Hold keeps mode changes from starting, for an update that is about to close the app. Release lets them again.
func (controller *Controller) Hold() (release func(), err error) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	if err := controller.busyLocked(); err != nil {
		return nil, err
	}
	controller.held = true
	return func() {
		controller.mutex.Lock()
		controller.held = false
		controller.mutex.Unlock()
	}, nil
}

// StartFmsWhenReady starts Galaxia FMS after the computer has started, once the field is seen to be in a mode that
// uses it and this computer has the address it listens on. It gives up when somebody changes the mode, which starts
// Galaxia itself, and never starts it twice.
func (controller *Controller) StartFmsWhenReady(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	said := ""
	for {
		controller.mutex.Lock()
		mode := controller.Profile.Modes[controller.state.Mode]
		changed, held := controller.state.Change != nil, controller.held
		controller.mutex.Unlock()
		if changed || held {
			return
		}
		if mode != nil && mode.Fms == "start" {
			address := galaxiaServerAddress(controller.Profile.Fms.Args)
			if controller.Simulated || address == "" || hasAddress(address) {
				err := controller.Hardware.StartFms(ctx)
				if err == nil {
					log.Printf("Galaxia FMS runs: the field is in %s", mode.Title)
					return
				}
				if said != err.Error() {
					said = err.Error()
					log.Printf("Starting Galaxia FMS: %v", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Interruption is the field app's answer to a driver station app that wants to close for an update.
type Interruption struct {
	Busy bool   `json:"busy"`
	Why  string `json:"why,omitempty"`
}
