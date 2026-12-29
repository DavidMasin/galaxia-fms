package main

import (
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

// A press says what became of the robot, and not that it was sent.
func TestPressResult(t *testing.T) {
	a := &app{settings: &settings{Station: "R2"}}
	now := time.Now()
	assert.Nil(t, a.pressResult(now))
	look := func(robot *galaxiaRobot, after time.Duration) string {
		a.pressed = &lastPress{kind: "estop", route: "driver-station", at: now}
		a.strip.robot, a.strip.robotAt = robot, now.Add(after)
		result := a.pressResult(now.Add(after))
		assert.Equal(t, "estop", result.Kind)
		return result.State
	}
	on, off := true, false
	enabled := &galaxiaRobot{Connected: true, Enabled: &on}
	assert.Equal(t, "sent", look(enabled, time.Second))
	assert.Equal(t, "moving", look(enabled, 2*time.Second))
	assert.Equal(t, "stopped", look(&galaxiaRobot{Connected: true, Enabled: &on, EStop: true}, time.Second))
	assert.Equal(t, "stopped", look(&galaxiaRobot{Connected: true, Enabled: &off}, time.Second))
	assert.Equal(t, "sent", look(&galaxiaRobot{Connected: true, Enabled: &off}, 100*time.Millisecond), "read before the press")
	old := 1.9
	assert.Equal(t, "unknown", look(&galaxiaRobot{Connected: true, Enabled: &off, Age: &old}, 2*time.Second), "said before the press")
	assert.Equal(t, "unknown", look(nil, 2*time.Second))
	assert.Equal(t, "unknown", look(&galaxiaRobot{Connected: false, Enabled: &off}, 2*time.Second))
	assert.Contains(t, a.pressResult(now.Add(2*time.Second)).Text, "space bar")
	a.field = fieldView{Found: true, State: &fieldctl.FieldState{Mode: "fms", Modes: []fieldctl.ModeView{{Id: "fms", UsesFms: true}}}}
	assert.Equal(t, "Not stopped? Use the field's E-stop", a.pressResult(now.Add(2*time.Second)).Text, "it ignores its keys there")
	a.field = fieldView{}
	assert.Nil(t, a.pressResult(now.Add(time.Minute)))

	// Enabled again on purpose, a while after the stop was seen.
	assert.Equal(t, "stopped", look(&galaxiaRobot{Connected: true, Enabled: &off}, time.Second))
	a.strip.robot, a.strip.robotAt = enabled, now.Add(6*time.Second)
	assert.Nil(t, a.pressResult(now.Add(6*time.Second)))
}

func TestPressResultThroughGalaxia(t *testing.T) {
	a := &app{settings: &settings{Station: "R2"}}
	now := time.Now()
	a.pressed = &lastPress{kind: "estop", route: "fms", at: now}
	a.noteStop([]fieldctl.StationHealth{{Station: "R1", EStop: true}, {Station: "R2", AStop: true}})
	assert.Equal(t, "sent", a.pressResult(now.Add(time.Second)).State, "another station's, and another stop")
	assert.Equal(t, "unknown", a.pressResult(now.Add(5*time.Second)).State)
	a.noteStop([]fieldctl.StationHealth{{Station: "R2", EStop: true}})
	a.noteStop([]fieldctl.StationHealth{{Station: "R2"}})
	assert.Equal(t, "stopped", a.pressResult(now.Add(time.Second)).State)
}

func TestStopsHiddenOnlyWhereNothingGoesThroughGalaxia(t *testing.T) {
	a := &app{settings: &settings{HideStops: true}}
	assert.False(t, a.stopsHidden(), "nothing is known of the field")
	a.field = fieldView{Found: true, State: &fieldctl.FieldState{Mode: "normal",
		Modes: []fieldctl.ModeView{{Id: "fms", UsesFms: true}, {Id: "normal"}}}}
	assert.True(t, a.stopsHidden())
	a.field.State.Mode = "fms"
	assert.False(t, a.stopsHidden())
	a.field.State.Mode = "normal"
	a.settings.HideStops = false
	assert.False(t, a.stopsHidden())
}

func TestDashboards(t *testing.T) {
	assert.Equal(t, "Elastic", settings{Dashboard: dashboardTuner}.dashboard(dsctl.KindMatch).name)
	assert.Equal(t, "Elastic", settings{}.dashboard(dsctl.KindProgramming).name)
	assert.Equal(t, "Tuner X", settings{Dashboard: dashboardTuner}.dashboard(dsctl.KindProgramming).name)
	other := settings{Dashboard: dashboardOther, OtherProgram: dsctl.Program{Title: "REV", Path: `C:\\Apps\\REV Client.exe`}}
	assert.Equal(t, []string{"REV Client.exe"}, other.dashboard(dsctl.KindProgramming).exes)
	other.OtherProgram.Path = `C:\\Windows\\System32\\ApplicationFrameHost.exe`
	assert.True(t, other.dashboard(dsctl.KindProgramming).is("REV", "ApplicationFrameHost.exe"))
	assert.True(t, isTuner("Phoenix Tuner X", "Anything.exe"))
	assert.True(t, isTuner("", "Phoenix Tuner X.exe"))
	assert.False(t, isTuner("Phoenix Tuner X - Google Chrome", "chrome.exe"))
	assert.False(t, isTuner("my tuner notes", "notepad.exe"))
	assert.True(t, validDashboard(dashboardNone) && validDashboard("") && !validDashboard("x"))

	a := &app{settings: &settings{}}
	err := a.placeDashboard(settings{Dashboard: dashboardOther}.dashboard(dsctl.KindProgramming), false, dsctl.Rect{})
	assert.ErrorContains(t, err, "choose which program")
	assert.Nil(t, a.placeDashboard(settings{Dashboard: dashboardNone}.dashboard(dsctl.KindProgramming), false, dsctl.Rect{}))
}
