package fieldctl

import (
	"context"
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"slices"
	"testing"
	"time"
)

// robotAddressField is a pretend field with team 5987's robot, looked at once.
func robotAddressField(t *testing.T, mode string) (*Controller, *SimulatedHardware) {
	controller, hardware := simulatedController(t, mode)
	controller.Profile.RobotRadio.TeamNumber = 5987
	hardware.robotRadio = RobotRadioSettings{TeamNumber: 5987, WpaKey6: "robotKey5987"}
	controller.Refresh(t.Context())
	require.Equal(t, mode, controller.State().Mode)
	return controller, hardware
}

func addressesNow(hardware *SimulatedHardware) []string {
	have, _ := hardware.AdapterAddresses("")
	return have
}

func TestReachTheRobotAndLeave(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	before := addressesNow(hardware)
	view := controller.RobotAddress()
	assert.False(t, view.On)
	assert.Empty(t, view.Why)

	view, err := controller.SetRobotAddress(t.Context(), true)
	require.NoError(t, err)
	assert.Equal(t, RobotAddressView{Team: 5987, On: true, Address: "10.59.87.250", Answers: true}, view)
	assert.Equal(t, view, *controller.State().RobotAddress)
	_, err = controller.SetRobotAddress(t.Context(), true)
	require.NoError(t, err, "a second press changes nothing")
	assert.Len(t, addressesNow(hardware), len(before)+1)

	// Another start of the app sees it, without having put it on.
	again := NewController(controller.Profile, hardware, true)
	again.Refresh(t.Context())
	again.keepRobotAddress(t.Context())
	assert.Equal(t, "10.59.87.250", again.State().RobotAddress.Address)

	view, err = controller.SetRobotAddress(t.Context(), false)
	require.NoError(t, err)
	assert.False(t, view.On)
	assert.Equal(t, before, addressesNow(hardware))
}

func TestReachTheRobotTakesAFreeAddress(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	before := addressesNow(hardware)
	hardware.addressTaken = map[string]bool{"10.59.87.250": true}
	view, err := controller.SetRobotAddress(t.Context(), true)
	require.NoError(t, err)
	assert.Equal(t, "10.59.87.251", view.Address)

	// Another computer turns out to have that one too.
	hardware.mutex.Lock()
	hardware.addressTaken["10.59.87.251"] = true
	hardware.mutex.Unlock()
	controller.keepRobotAddress(t.Context())
	assert.Equal(t, before, addressesNow(hardware))
	assert.Contains(t, controller.State().RobotAddress.Problem, "another address")

	hardware.addressTaken["10.59.87.252"], hardware.addressTaken["10.59.87.253"] = true, true
	_, err = controller.SetRobotAddress(t.Context(), true)
	assert.ErrorContains(t, err, "10.59.87.250 to 253")
	assert.Equal(t, before, addressesNow(hardware))
}

func TestReachTheRobotIsRefused(t *testing.T) {
	for name, test := range map[string]struct {
		mode   string
		change func(controller *Controller, hardware *SimulatedHardware)
		why    string
	}{
		"FMS mode": {"fms", nil, "normal mode"},
		"driver stations in control": {"fms", func(controller *Controller, _ *SimulatedHardware) {
			for id, mode := range controller.Profile.Modes {
				if mode.DriverStationsInControl() {
					controller.state.Mode = id
				}
			}
		}, "normal mode"},
		"no team":     {"normal", func(c *Controller, _ *SimulatedHardware) { c.Profile.RobotRadio.TeamNumber = 0 }, "team number"},
		"a match":     {"normal", func(c *Controller, _ *SimulatedHardware) { c.matchRunning = true }, "match"},
		"the switch":  {"normal", func(c *Controller, _ *SimulatedHardware) { c.lastSwitchMode = "fms" }, "switch"},
		"an update":   {"normal", func(c *Controller, _ *SimulatedHardware) { c.held = true }, "update"},
		"a change":    {"normal", func(c *Controller, _ *SimulatedHardware) { c.state.Change = &Change{State: "running"} }, "changing"},
		"no radio":    {"normal", func(c *Controller, _ *SimulatedHardware) { c.state.Mode = "" }, "not known"},
		"an old look": {"normal", func(c *Controller, _ *SimulatedHardware) { c.state.Checked = time.Now().Add(-time.Minute) }, "not known"},
	} {
		t.Run(name, func(t *testing.T) {
			controller, hardware := robotAddressField(t, test.mode)
			before := addressesNow(hardware)
			if test.change != nil {
				test.change(controller, hardware)
			}
			view, err := controller.SetRobotAddress(t.Context(), true)
			assert.ErrorContains(t, err, test.why)
			assert.Contains(t, view.Why, test.why)
			assert.Equal(t, before, addressesNow(hardware))
		})
	}
}

// Every mode with Galaxia takes the address off before anything else, one that somebody typed too.
func TestAChangeLeavesTheRobotsNetworkFirst(t *testing.T) {
	probe, _ := simulatedController(t, "normal")
	for _, target := range probe.Profile.ModeIds() {
		t.Run(target, func(t *testing.T) {
			controller, hardware := robotAddressField(t, "normal")
			before := addressesNow(hardware)
			_, err := controller.SetRobotAddress(t.Context(), true)
			require.NoError(t, err)
			require.NoError(t, hardware.SetExtraAddress(t.Context(), "", "10.59.87.77", true))
			require.NoError(t, controller.Start(target))
			change := waitForChange(t, controller)
			require.Equal(t, "done", change.State)
			if isRobotMode(controller.Profile.Modes[target]) {
				assert.NotEqual(t, "robot-address", change.Steps[0].Id)
				assert.Contains(t, addressesNow(hardware), "10.59.87.250/24", "the same mode again leaves it")
				return
			}
			assert.Equal(t, "robot-address", change.Steps[0].Id)
			assert.Equal(t, StepDone, change.Steps[0].State)
			assert.Equal(t, before, addressesNow(hardware))
			assert.False(t, controller.State().RobotAddress.On)
		})
	}
}

func TestAnAddressThatStaysStopsTheChange(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	_, err := controller.SetRobotAddress(t.Context(), true)
	require.NoError(t, err)
	hardware.mutex.Lock()
	hardware.keepsAddresses = true
	hardware.mutex.Unlock()
	require.NoError(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "failed", change.State)
	assert.Contains(t, change.Steps[0].Error, "restart this computer")
	for _, step := range change.Steps[1:] {
		assert.Equal(t, StepPending, step.State, step.Id)
	}
	assert.Equal(t, "normal", controller.State().Mode)
	assert.True(t, controller.State().RobotAddress.On, "it says what the computer has")
	assert.NotEmpty(t, controller.State().RobotAddress.Problem)
}

// A change that begins while Windows is still taking the address does not leave it behind.
func TestAChangeEndsAPressUnderWay(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	before := addressesNow(hardware)
	hardware.Speed = 20 // Taking an address: a fifth of a second.
	pressed := make(chan error, 1)
	go func() {
		_, err := controller.SetRobotAddress(context.Background(), true)
		pressed <- err
	}()
	require.Eventually(t, func() bool { return controller.RobotAddress().Busy == "on" }, time.Second, time.Millisecond)
	require.NoError(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Error(t, <-pressed)
	assert.Equal(t, before, addressesNow(hardware))
}

func TestTheAddressGoesByItself(t *testing.T) {
	put := func(t *testing.T, hardware *SimulatedHardware, ip string) {
		require.NoError(t, hardware.SetExtraAddress(t.Context(), "", ip, true))
	}
	t.Run("found in FMS mode, as after a crash", func(t *testing.T) {
		controller, hardware := robotAddressField(t, "fms")
		before := addressesNow(hardware)
		put(t, hardware, "10.59.87.250")
		put(t, hardware, "10.59.87.77")
		controller.keepRobotAddress(t.Context())
		assert.Equal(t, append(slices.Clone(before), "10.59.87.77/24"), addressesNow(hardware),
			"one that somebody typed is asked about")
		controller.Refresh(t.Context())
		assert.True(t, slices.ContainsFunc(controller.State().Problems, func(p Problem) bool { return p.Id == "robot-address" }))
		require.NoError(t, controller.FixProblem(t.Context(), "robot-address"))
		assert.Equal(t, before, addressesNow(hardware))
		assert.False(t, slices.ContainsFunc(controller.State().Problems, func(p Problem) bool { return p.Id == "robot-address" }))
	})
	t.Run("the team is another one", func(t *testing.T) {
		controller, hardware := robotAddressField(t, "normal")
		before := addressesNow(hardware)
		_, err := controller.SetRobotAddress(t.Context(), true)
		require.NoError(t, err)
		controller.Profile.RobotRadio.TeamNumber = 1690
		controller.keepRobotAddress(t.Context())
		assert.Equal(t, before, addressesNow(hardware))
	})
	t.Run("the radio does not answer", func(t *testing.T) {
		controller, hardware := robotAddressField(t, "normal")
		_, err := controller.SetRobotAddress(t.Context(), true)
		require.NoError(t, err)
		controller.update(func(state *FieldState) { state.Mode = "" })
		controller.keepRobotAddress(t.Context())
		assert.Contains(t, addressesNow(hardware), "10.59.87.250/24", "nothing says that it does harm")
	})
	t.Run("the app closes", func(t *testing.T) {
		controller, hardware := robotAddressField(t, "normal")
		before := addressesNow(hardware)
		_, err := controller.SetRobotAddress(t.Context(), true)
		require.NoError(t, err)
		put(t, hardware, "10.59.87.77")
		controller.Close()
		assert.Equal(t, append(slices.Clone(before), "10.59.87.77/24"), addressesNow(hardware))
		_, err = controller.SetRobotAddress(t.Context(), true)
		assert.Error(t, err)
	})
}

// The way for signed-in devices has an address of its own there, which is not this button's.
func TestTheRelaysAddressIsLeftAlone(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	controller.Profile.Access.On, controller.Profile.Access.Robot = true, true
	require.NoError(t, hardware.SetExtraAddress(t.Context(), "", "10.59.87.9", true))
	assert.False(t, controller.RobotAddress().On)
	require.NoError(t, controller.leaveRobotNetwork(t.Context(), true))
	assert.Contains(t, addressesNow(hardware), "10.59.87.9/24")
}

func TestReachTheRobotWithoutAdministrator(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	controller.Hardware = refusingHardware{hardware}
	_, err := controller.SetRobotAddress(t.Context(), true)
	assert.ErrorContains(t, err, "administrator")
	assert.Empty(t, controller.RobotAddress().Busy)
}

type refusingHardware struct{ *SimulatedHardware }

func (refusingHardware) TakeRobotAddress(adapter, ip string) error {
	return errors.New("Windows wants an administrator for this")
}

// Nobody comes in to Galaxia or this app at this computer's addresses on the robot's network.
func TestTheRobotsNetworkIsNoWayIn(t *testing.T) {
	controller, hardware := robotAddressField(t, "normal")
	own := []string{"10.59.87.250", "10.59.87.251", "10.59.87.252", "10.59.87.253"}
	assert.Equal(t, own, controller.robotDoors())
	require.NoError(t, hardware.SetExtraAddress(t.Context(), "", "10.59.87.77", true))
	controller.Profile.Access.On, controller.Profile.Access.Robot = true, true
	assert.Equal(t, append(slices.Clone(own), "10.59.87.77", "10.59.87.9"), controller.robotDoors())
	assert.True(t, controller.IsRobotDoor("10.59.87.77"))
	assert.False(t, controller.IsRobotDoor("10.0.100.5"))
	assert.False(t, controller.IsRobotDoor("10.59.87.78"))

	// A field whose own network is that one keeps its door open.
	for _, mode := range controller.Profile.Modes {
		mode.Address.Ip = "10.59.87.250"
	}
	assert.Empty(t, controller.robotDoors())
	controller.Profile.RobotRadio.TeamNumber = 0
	assert.False(t, controller.IsRobotDoor("10.0.0.250"))
}
