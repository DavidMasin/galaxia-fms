package fieldctl

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestRobotRadioIsTheOnePlaceForTheTeamAndKey(t *testing.T) {
	profile := DefaultProfile()
	// A profile from before the robot radio had a place takes normal mode's team.
	assert.Nil(t, profile.Validate())
	assert.Equal(t, 5987, profile.RobotRadio.TeamNumber)

	profile.RobotRadio = RobotRadioSettings{TeamNumber: 1690, WpaKey6: "robotKey1690", WpaKey24: "laptopKey1690"}
	assert.Nil(t, profile.ValidateEdit())
	teamAp := profile.Modes["normal"].Radio.TeamAccessPoint
	assert.Equal(t, TeamAccessPoint{TeamNumber: 1690, WpaKey6: "robotKey1690", WpaKey24: "laptopKey1690"}, *teamAp)
	assert.Nil(t, profile.Modes["fms"].Radio.TeamAccessPoint)
}

func TestRobotRadioKeysAreWhatTheRadioTakes(t *testing.T) {
	for _, settings := range []RobotRadioSettings{
		{TeamNumber: 5987, WpaKey6: "short"},
		{TeamNumber: 5987, WpaKey6: "has-a-dash1"},
		{TeamNumber: 5987, WpaKey6: "seventeenletters1"},
		{TeamNumber: 5987, WpaKey6: "goodKey123", WpaKey24: "bad key 24"},
		{TeamNumber: 30000, WpaKey6: "goodKey123"},
	} {
		assert.NotNil(t, settings.Check(), "%+v", settings)
	}
	assert.Nil(t, RobotRadioSettings{TeamNumber: 5987, WpaKey6: "goodKey123", WpaKey24: "16charactersKey1"}.Check())
	assert.Equal(t, "10.59.87.1", RobotRadioTeamAddress(5987))
	assert.Equal(t, "10.0.1.1", RobotRadioTeamAddress(1))
}

func TestKeyIs(t *testing.T) {
	sum := sha256.Sum256([]byte("goodKey123" + "salt"))
	link := &RadioLinkState{HashedWpaKey: hex.EncodeToString(sum[:]), WpaKeySalt: "salt"}
	assert.True(t, *link.KeyIs("goodKey123"))
	assert.False(t, *link.KeyIs("otherKey123"))
	assert.Nil(t, (&RadioLinkState{}).KeyIs("goodKey123"))
	var none *RadioLinkState
	assert.Nil(t, none.KeyIs("goodKey123"))
}

func TestRobotRadioProgrammedOnceLinksInBothModes(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	profile := controller.Profile
	profile.RobotRadio = RobotRadioSettings{TeamNumber: 5987, WpaKey6: "robotKey5987"}
	assert.Nil(t, profile.ValidateEdit())

	// To FMS mode: Galaxia gets the robot's key for its team.
	controller.Refresh(t.Context())
	assert.Nil(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	states := map[string]string{}
	for _, step := range change.Steps {
		states[step.Id] = step.State
	}
	assert.Equal(t, StepDone, states["galaxia-team-key"])
	key, exists, err := hardware.TeamWpaKey(t.Context(), 5987)
	assert.Nil(t, err)
	assert.True(t, exists)
	assert.Equal(t, "robotKey5987", key)
	assert.Equal(t, "ok", controller.RadioSetup(t.Context()).Galaxia.Level)

	// A robot radio on its factory settings, at its management address while the field radio is at 10.0.100.2.
	report := CheckRobotRadio(t.Context(), hardware, DefaultRobotRadioAddress, "", profile.RobotRadio)
	assert.True(t, report.Reachable)
	assert.Equal(t, "robot radio", report.Kind)
	assert.Equal(t, 1, report.TeamNumber)
	assert.False(t, report.Ready)

	report, err = ProgramRobotRadio(t.Context(), hardware, DefaultRobotRadioAddress, "", profile.RobotRadio)
	assert.Nil(t, err)
	assert.True(t, report.Ready, report.Detail)
	assert.True(t, report.Linked)
	// With no 2.4 GHz key saved, the radio gets the 6 GHz one, which it needs.
	assert.Equal(t, "robotKey5987", hardware.robotRadio.WpaKey24)
	// The radio is also at its team's address now.
	report = CheckRobotRadio(t.Context(), hardware, "10.59.87.1", "", profile.RobotRadio)
	assert.True(t, report.Ready)

	// To normal mode: the field radio is the team's access point with the same key, and the robot links to it.
	assert.Nil(t, controller.Start("normal"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	controller.Refresh(t.Context())
	place := controller.RadioSetup(t.Context()).FieldRadio
	assert.Equal(t, "ok", place.Level, place.Detail)
	assert.Contains(t, place.Detail, "the robot is linked")

	// The field radio now answers at the management address, and is not programmed as a robot.
	report, err = ProgramRobotRadio(t.Context(), hardware, DefaultRobotRadioAddress, "", profile.RobotRadio)
	assert.NotNil(t, err)
	assert.Equal(t, "access point", report.Kind)
	assert.Equal(t, "robotKey5987", hardware.teamAp.WpaKey6)
}

func TestANewKeyReachesTheNormalModeAccessPoint(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	profile := controller.Profile
	profile.RobotRadio = RobotRadioSettings{TeamNumber: 5987, WpaKey6: "firstKey5987"}
	assert.Nil(t, profile.ValidateEdit())
	controller.Refresh(t.Context())
	assert.Nil(t, controller.Start("normal"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "firstKey5987", hardware.teamAp.WpaKey6)

	// The same team with another key: the access point is configured again, not skipped.
	profile.RobotRadio.WpaKey6 = "secondKey5987"
	assert.Nil(t, profile.ValidateEdit())
	controller.Refresh(t.Context())
	place := controller.RadioSetup(t.Context()).FieldRadio
	assert.Equal(t, "bad", place.Level, place.Detail)
	assert.True(t, place.CanFix)
	assert.Nil(t, controller.Start("normal"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "secondKey5987", hardware.teamAp.WpaKey6)

	// Or straight from the Radio tab, without a mode change.
	profile.RobotRadio.WpaKey6 = "thirdKey5987"
	assert.Nil(t, profile.ValidateEdit())
	assert.Nil(t, controller.ApplyFieldRadio(t.Context()))
	assert.Equal(t, "thirdKey5987", hardware.teamAp.WpaKey6)
	controller.Refresh(t.Context())
	assert.Equal(t, "ok", controller.RadioSetup(t.Context()).FieldRadio.Level)
}
