package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// newRobotListField is a field in normal mode whose robot is set up for its list.
func newRobotListField(t *testing.T) (*Controller, *SimulatedHardware) {
	controller, hardware := simulatedController(t, "normal")
	controller.Profile.RobotRadio.TeamNumber = 5987
	controller.Refresh(t.Context())
	controller.RefreshNetwork(t.Context())
	return controller, hardware
}

func toRobot(listed bool) AccessChange {
	return AccessChange{Things: map[string]string{ReachRobot: map[bool]string{true: robotListed}[listed]}}
}

func TestRobotListInTheOverview(t *testing.T) {
	controller, hardware := newRobotListField(t)
	ctx := t.Context()
	reach := func(overview *AccessOverview, mac string) Reach {
		return overviewDevice(t, overview, mac).to(ReachRobot)
	}
	choices := func(overview *AccessOverview) int {
		for _, thing := range overview.Things {
			if thing.Id == ReachRobot {
				return len(thing.Choices)
			}
		}
		return -1
	}

	// The page does not wait for the robot, which is asked meanwhile.
	overview := controller.AccessOverview(ctx)
	assert.Equal(t, "notAsked", overview.Robot.State, "only a page that shows it asks the robot")
	controller.robotMutex.Lock() // The robot answers only once the page has been looked at.
	controller.LookAtRobot()
	overview = controller.AccessOverview(ctx)
	controller.robotMutex.Unlock()
	assert.Equal(t, "asking", overview.Robot.State)
	assert.Equal(t, "Not known", reach(overview, laptopMac).Text)
	assert.Zero(t, choices(overview))
	require.Eventually(t, func() bool { return controller.AccessOverview(ctx).Robot.State == "prepare" },
		5*time.Second, 10*time.Millisecond)
	_, _, err := controller.ChangeRobotDevice(ctx, laptopMac, toRobot(true))
	assert.ErrorContains(t, err, "small program")

	overview, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "prepare"})
	require.NoError(t, err)
	assert.Equal(t, []string{"on", "look"}, overview.Robot.Actions)
	assert.Equal(t, 2, choices(overview))
	assert.Equal(t, LevelOpen, reach(overview, laptopMac).Level)

	// On the list while it is off changes nothing yet, and the page does not say it does.
	overview, said, err := controller.ChangeRobotDevice(ctx, laptopMac, toRobot(true))
	require.NoError(t, err)
	assert.Contains(t, said, "put on the robot's list")
	assert.Equal(t, LevelOpen, reach(overview, laptopMac).Level)
	assert.Equal(t, robotListed, reach(overview, laptopMac).Choice)

	overview, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "on"})
	require.NoError(t, err)
	assert.True(t, overview.Robot.On)
	assert.Equal(t, LevelYes, reach(overview, laptopMac).Level)
	assert.Equal(t, LevelNo, reach(overview, dsMac).Level)

	// An end time is the rule's: the robot does not know it, and the words say so.
	ends := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	overview, _, err = controller.ChangeAccess(ctx, laptopMac,
		AccessChange{Things: map[string]string{ReachGalaxia: "scorer"}, EndsAt: &ends})
	require.NoError(t, err)
	assert.Contains(t, overviewDevice(t, overview, laptopMac).Can, "reach the robot")
	assert.Contains(t, overviewDevice(t, overview, laptopMac).Can, "The robot's list does not end by itself")
	assert.Contains(t, overviewDevice(t, overview, dsMac).Can, "kept out of the robot")

	// Keeping a device out of the rest leaves the robot's list, and the column goes on saying so.
	overview, _, err = controller.ChangeAccess(ctx, laptopMac, AccessChange{Preset: "out"})
	require.NoError(t, err)
	assert.Equal(t, LevelYes, reach(overview, laptopMac).Level)

	// Nobody loses the robot by one careless request.
	_, _, err = controller.ChangeRobotDevice(ctx, laptopMac, toRobot(false))
	assert.ErrorContains(t, err, "loses the robot at once")
	sure := toRobot(false)
	sure.Confirm = true
	overview, _, err = controller.ChangeRobotDevice(ctx, laptopMac, sure)
	require.NoError(t, err)
	assert.Equal(t, LevelNo, reach(overview, laptopMac).Level)

	// A device that only the robot knows is in the list too, also by a name the robot does not take.
	name := "דוד"
	const stranger = "a4:5e:60:12:34:56"
	require.NoError(t, controller.Profile.SetDeviceAccess(stranger, &Access{Name: name}))
	overview, said, err = controller.ChangeRobotDevice(ctx, stranger, toRobot(true))
	require.NoError(t, err)
	assert.Contains(t, said, name)
	assert.Equal(t, LevelYes, reach(overview, stranger).Level)
	require.NoError(t, controller.Profile.SetDeviceAccess(stranger, &Access{}))
	assert.Equal(t, "Device-3456", overviewDevice(t, controller.AccessOverview(ctx), stranger).Name)

	// A robot that went off is not told as one that keeps devices out, or lets them in.
	hardware.radioMode = "fms"
	_, _, err = controller.ChangeRobotDevice(ctx, laptopMac, toRobot(true))
	assert.ErrorContains(t, err, "does not answer")
	overview = controller.AccessOverview(ctx)
	assert.Equal(t, "unreachable", overview.Robot.State)
	assert.Equal(t, "Not known", reach(overview, laptopMac).Text)
	assert.Zero(t, choices(overview))
	assert.NotContains(t, overviewDevice(t, overview, laptopMac).Can, "reach the robot")
}

func TestTheRobotListRefuses(t *testing.T) {
	controller, _ := newRobotListField(t)
	ctx := t.Context()
	_, _, err := controller.ChangeRobotList(ctx, RobotListRequest{Action: "prepare"})
	require.NoError(t, err)
	_, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "on"})
	assert.ErrorContains(t, err, "10.0.100.20", "it says who loses the robot")
	assert.False(t, controller.AccessOverview(ctx).Robot.On)
	_, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "on", Confirm: true})
	require.NoError(t, err)

	// The field's own computer, whether the list is on or not, and the field's equipment.
	for _, mac := range append(controller.Hardware.OwnMacs(), "50:c7:bf:aa:00:09", "laptop") {
		_, _, err = controller.ChangeRobotDevice(ctx, mac, toRobot(false))
		assert.Error(t, err, mac)
	}
	share := toRobot(true)
	share.Things[ReachShare] = "write"
	for label, change := range map[string]AccessChange{"with another": share, "with a preset": {Preset: "out",
		Things: toRobot(true).Things}, "no such choice": {Things: map[string]string{ReachRobot: "none"}}} {
		_, _, err = controller.ChangeRobotDevice(ctx, laptopMac, change)
		assert.Error(t, err, label)
	}
	_, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "login"})
	assert.Error(t, err)

	// Not in FMS mode, not while the mode is unknown or changing, and not while a match runs.
	refused := func(label, state string) {
		overview := controller.AccessOverview(ctx)
		assert.Equal(t, state, overview.Robot.State, label)
		assert.Empty(t, overview.Robot.Actions, label)
		for _, thing := range overview.Things {
			assert.True(t, thing.Id != ReachRobot || len(thing.Choices) == 0, label)
		}
		_, _, err := controller.ChangeRobotDevice(ctx, laptopMac, toRobot(true))
		assert.Error(t, err, label)
		_, _, err = controller.ChangeRobotList(ctx, RobotListRequest{Action: "off"})
		assert.Error(t, err, label)
	}
	controller.matchRunning = true
	refused("a match", "closed")
	assert.Equal(t, LevelNo, overviewDevice(t, controller.AccessOverview(ctx), laptopMac).to(ReachRobot).Level,
		"what is known still shows")
	controller.matchRunning = false
	controller.state.Change = &Change{State: "running"}
	refused("a change", "closed")
	controller.state.Change = nil
	controller.lastSwitchMode = "fms"
	refused("a switch left in another mode", "closed")
	controller.lastSwitchMode = ""
	for _, mode := range []string{"fms", "", "normal"} {
		if controller.state.Mode = mode; mode == "normal" {
			controller.state.Checked = time.Now().Add(-time.Minute)
		}
		refused("mode "+mode, "closed")
	}
	view, err := controller.RobotAccess(ctx, RobotAccessRequest{})
	require.NoError(t, err)
	assert.True(t, view.On)
	assert.Len(t, view.Devices, 1)
}

// What is learned of the robot is saved whoever asked, or another robot could pass for it after a restart.
func TestRobotLoginIsSaved(t *testing.T) {
	controller, _ := newRobotListField(t)
	saved := 0
	controller.RobotLoginChanged = func() { saved++ }
	_, err := controller.RobotAccess(t.Context(), RobotAccessRequest{Action: "login", Password: "new"})
	require.NoError(t, err)
	_, err = controller.RobotAccess(t.Context(), RobotAccessRequest{})
	require.NoError(t, err)
	assert.Equal(t, 1, saved)
}
