// The arena's side of the Automation page: it builds the engine, which runs from the device manager's output ticks,
// carries out what automations ask of the field, and plays a match without robots to rehearse them.

package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// arenaAutomation is embedded in Arena, so that the engine is reached as arena.Automation.
type arenaAutomation struct {
	Automation *automation.Engine
	rehearsing bool // The match that is running was started as a rehearsal: no robot is to be enabled in it.
}

// newAutomation builds the engine. It is made after the Lighting engine, so that on every tick what an automation
// shows goes on top of the lighting. applyAutomationDatabase loads it.
func (arena *Arena) newAutomation() {
	folders := soundFolders() // Now, as the engine asks from a goroutine of its own.
	arena.Automation = automation.NewEngine(automation.Options{
		Devices: arena.Devices, Database: arena.Database, Bus: arena.Bus,
		Sounds:    func() []string { return soundsIn(folders...) },
		Field:     func() automation.FieldInfo { return automation.FieldInfo{Stop: arena.motionStopReason()} },
		PlaySound: arena.PlaySound, Do: arena.doForAutomation,
	})
}

// applyAutomationDatabase gives the engine the database, after the device manager has it and the game is settled.
func (arena *Arena) applyAutomationDatabase() error {
	err := arena.Automation.SetDatabase(arena.Database, arena.Game)
	if err != nil {
		log.Printf("Automations: %v", err)
	}
	return err
}

// AudienceSounds returns the names of the sounds the audience display can play: the files in static/audio, the
// program's and those put into the data folder.
func AudienceSounds() []string {
	return soundsIn(soundFolders()...)
}

func soundFolders() []string {
	folders := []string{filepath.Join(model.BaseDir, "static", "audio")}
	if model.DataDir != "" {
		folders = append(folders, model.DataPath("static", "audio"))
	}
	return folders
}

func soundsIn(folders ...string) []string {
	var sounds []string
	for _, folder := range folders {
		entries, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		if sounds == nil {
			sounds = []string{} // Known to have none, which is not the same as not known.
		}
		for _, entry := range entries {
			if name, ok := strings.CutSuffix(entry.Name(), ".wav"); ok && !entry.IsDir() {
				sounds = append(sounds, name)
			}
		}
	}
	slices.Sort(sounds)
	return slices.Compact(sounds)
}

// doForAutomation carries out a field action of an automation. It runs on the arena goroutine. Starting a match,
// pressing the start gate and committing a score are not here on purpose: a person does those.
func (arena *Arena) doForAutomation(action string, report func(error)) {
	switch action {
	case automation.DoFieldReset, automation.DoVolunteers, automation.DoFieldClosed:
		report(arena.SignalField(action))
		return
	case automation.DoAbortMatch:
		report(arena.AbortMatch())
		return
	case automation.DoStopMoving:
		arena.Devices.StopMotion("an automation stopped them")
	case automation.DoNextMatch:
		arena.queueFieldActionHandler(device.FieldAction{Action: device.ActionNextMatch, Report: report})
		return
	default:
		report(fmt.Errorf("the arena does not carry out %q", action))
		return
	}
	report(nil)
}

// SignalField tells the people around the field that volunteers may enter (automation.DoVolunteers), that everyone may
// (DoFieldReset), or that the field is closed again (DoFieldClosed). Nobody is called in while a match is in progress.
func (arena *Arena) SignalField(signal string) error {
	if signal == automation.DoFieldClosed {
		arena.ClearFieldSignals()
		return nil
	}
	if signal != automation.DoFieldReset && signal != automation.DoVolunteers {
		return fmt.Errorf("%q is not a signal: use %s, %s or %s", signal, automation.DoVolunteers,
			automation.DoFieldReset, automation.DoFieldClosed)
	}
	if arena.MatchState != PreMatch && arena.MatchState != PostMatch && arena.MatchState != TimeoutActive {
		return fmt.Errorf("not while a match is in progress")
	}
	if signal == automation.DoFieldReset {
		arena.SignalReset()
	} else {
		arena.SignalVolunteers()
	}
	return nil
}

// ClearFieldSignals takes back the signals that volunteers may enter the field or that it is safe to: people are off
// the field again.
func (arena *Arena) ClearFieldSignals() {
	if !arena.FieldReset && !arena.FieldVolunteers {
		return
	}
	arena.FieldReset, arena.FieldVolunteers = false, false
	arena.Plc.SetFieldResetLight(false)
	if arena.AllianceStationDisplayMode == "fieldReset" || arena.AllianceStationDisplayMode == "signalCount" {
		arena.AllianceStationDisplayMode = "match"
		arena.AllianceStationDisplayModeNotifier.Notify()
	}
	arena.Bus.Publish("field.closed", nil)
}

// DryRunOf collects what a dry run of a whole match with the given configuration needs. Nothing of the field is touched
// by running it, so the caller lets go of the arena's lock meanwhile.
func (arena *Arena) DryRunOf(config *automation.Config) (automation.DryRun, error) {
	run, err := automation.DryRunOf(arena.Devices, arena.Lighting, arena.Game, fieldStationIdList(), config)
	run.Params, run.Sounds = arena.gameParams, AudienceSounds()
	return run, err
}

// StartRehearsal plays a match on the real field with every station bypassed, so that no robot is enabled, to see
// lights, sounds and moving parts do what they do in a match. Everything that keeps a match from starting keeps this
// one from starting too.
func (arena *Arena) StartRehearsal() error {
	if arena.EventSettings.DriverStationsInControl {
		return fmt.Errorf("the driver stations control the robots, so the FMS cannot keep them still " +
			"(Settings > Field)")
	}
	// A test match that is loaded already is kept: loading it again would forget the press of the start button and the
	// checks a person ignored, which the rehearsal was refused for.
	if arena.MatchState != PreMatch || arena.CurrentMatch.Type != model.Test {
		if err := arena.LoadTestMatch(); err != nil {
			return err
		}
	}
	for _, stationId := range fieldStationIdList() {
		arena.AllianceStations[stationId].Bypass = true
	}
	arena.ArenaStatusNotifier.Notify()
	if err := arena.StartMatch(); err != nil {
		return fmt.Errorf("the test match is loaded, but: %w", err)
	}
	arena.rehearsing = true
	return nil
}

// Rehearsing reports whether a match without robots is being played or counted down to.
func (arena *Arena) Rehearsing() bool {
	return arena.rehearsing && (arena.MatchState == Countdown || arena.MatchState == InMatch)
}

// noteRehearsal remembers for the guide for a new field that a rehearsal was played to its end.
func (arena *Arena) noteRehearsal() {
	info, err := arena.Database.GetFieldInfo()
	if err == nil && !info.Guide.Rehearsed {
		err = arena.Database.ChangeSetupGuide(func(guide *model.SetupGuide) { guide.Rehearsed = true })
	}
	if err != nil {
		log.Printf("Failed to remember the rehearsal: %v", err)
	}
}
