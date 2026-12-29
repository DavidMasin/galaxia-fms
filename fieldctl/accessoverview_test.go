package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"slices"
	"testing"
	"time"
)

func overviewDevice(t *testing.T, overview *AccessOverview, mac string) DeviceReach {
	at := slices.IndexFunc(overview.Devices, func(device DeviceReach) bool { return device.Mac == mac })
	require.GreaterOrEqual(t, at, 0, mac)
	return overview.Devices[at]
}

func (device DeviceReach) to(thing string) Reach {
	for _, reach := range device.Reach {
		if reach.Thing == thing {
			return reach
		}
	}
	return Reach{}
}

func TestAccessOverviewAndChanges(t *testing.T) {
	controller := newComputersField(t)
	ctx := t.Context()
	change := func(mac string, wanted AccessChange) (*AccessOverview, error) {
		overview, _, err := controller.ChangeAccess(ctx, mac, wanted)
		return overview, err
	}
	overview := controller.AccessOverview(ctx)
	laptop := overviewDevice(t, overview, laptopMac)
	assert.False(t, laptop.Changed)
	assert.Equal(t, LevelAsks, laptop.to(ReachGalaxia).Level)
	// In normal mode nothing holds a device back from the robot, and the list says so.
	assert.Equal(t, LevelOpen, laptop.to(ReachRobot).Level)
	assert.NotEmpty(t, laptop.to(ReachRobot).Limit)
	assert.Equal(t, LevelOpen, laptop.to(ReachComputers).Level)

	// One change leaves the rest of the rule.
	_, err := change(laptopMac, AccessChange{Things: map[string]string{ReachShare: "read"}})
	require.NoError(t, err)
	name := "Visitor"
	overview, err = change(laptopMac, AccessChange{Name: &name, Things: map[string]string{ReachGalaxia: "scorer"}})
	require.NoError(t, err)
	assert.Equal(t, Access{Name: "Visitor", Share: "read", Galaxia: "scorer"},
		*controller.Profile.NetworkRules().Devices[laptopMac])
	laptop = overviewDevice(t, overview, laptopMac)
	assert.Equal(t, "Visitor", laptop.Name)
	assert.Equal(t, LevelYes, laptop.to(ReachGalaxia).Level)
	assert.Equal(t, knownByMac, laptop.to(ReachGalaxia).Limit)

	// It is kept over a restart, and a preset takes the place of all of it but the name.
	kept, err := LoadProfile(controller.Profile.Path())
	require.NoError(t, err)
	assert.Equal(t, "scorer", kept.NetworkRules().Devices[laptopMac].Galaxia)
	overview, err = change(laptopMac, AccessChange{Preset: "out"})
	require.NoError(t, err)
	assert.Equal(t, LevelNo, overviewDevice(t, overview, laptopMac).to(ReachGalaxia).Level)
	assert.Equal(t, LevelNo, overviewDevice(t, overview, laptopMac).to(ReachFieldApp).Level)
	_, err = change(laptopMac, AccessChange{Preset: "usual"})
	require.NoError(t, err)
	assert.Equal(t, Access{Name: "Visitor"}, *controller.Profile.NetworkRules().Devices[laptopMac])

	for label, wrong := range map[string]AccessChange{
		"no such thing":  {Things: map[string]string{"moon": "read"}},
		"no such choice": {Things: map[string]string{ReachShare: "all"}},
		"not chosen":     {Things: map[string]string{ReachRobot: "none"}},
		"no such preset": {Preset: "friend"},
		"by address":     {Things: map[string]string{ReachGalaxia: "admin"}},
		"mode by MAC":    {Things: map[string]string{ReachFieldApp: "control"}},
	} {
		_, err = change(laptopMac, wrong)
		assert.Error(t, err, label)
	}
	_, err = change("laptop", AccessChange{})
	assert.Error(t, err)
	assert.Equal(t, Access{Name: "Visitor"}, *controller.Profile.NetworkRules().Devices[laptopMac])
}

// What was given to a computer before stays, also when it is trusted, and once taken away it does not come back.
func TestOldAccessStaysUntilTakenAway(t *testing.T) {
	controller := newComputersField(t)
	require.NoError(t, controller.Profile.SetDeviceAccess(dsMac, &Access{Galaxia: "admin", FieldApp: "control"}))
	overview, _, err := controller.ChangeAccess(t.Context(), dsMac, AccessChange{Preset: "trusted"})
	require.NoError(t, err)
	assert.Equal(t, LevelYes, overviewDevice(t, overview, dsMac).to(ReachFieldApp).Level)
	assert.Equal(t, Access{Galaxia: "admin", FieldApp: "control", Share: "write", Internet: "allow"},
		*controller.Profile.NetworkRules().Devices[dsMac])
	for _, value := range []string{"", "control"} {
		_, _, err = controller.ChangeAccess(t.Context(), dsMac,
			AccessChange{Things: map[string]string{ReachFieldApp: value}})
	}
	assert.Error(t, err)
}

func TestNobodyLocksTheFieldOut(t *testing.T) {
	controller := newComputersField(t)
	ctx := t.Context()
	// The field's own computer, also by an address it has on the network; and the switch and robot.
	for _, node := range controller.NetworkMap(ctx).Nodes {
		if node.Mac == "" || fixedKind(node.Kind) == "" {
			continue
		}
		_, _, err := controller.ChangeAccess(ctx, node.Mac, AccessChange{Preset: "out"})
		assert.Error(t, err, node.Name)
	}
	for _, own := range controller.Hardware.OwnMacs() {
		_, _, err := controller.ChangeAccess(ctx, own, AccessChange{Preset: "out"})
		assert.Error(t, err)
	}
	// Whoever asks does not lock themselves out, whichever way they write their address; another device may.
	things := map[string]string{ReachGalaxia: AddressBlocked}
	_, _, err := controller.ChangeAccess(ctx, laptopMac, AccessChange{Things: things, Asker: "::ffff:10.0.100.30"})
	assert.ErrorContains(t, err, "lock yourself out")
	_, _, err = controller.ChangeAccess(ctx, laptopMac, AccessChange{Things: things, Asker: "10.0.100.20"})
	assert.NoError(t, err)

	// What stops robots or feeds a match is never kept out of Galaxia and the field app.
	assert.NotEmpty(t, neededBy(&MapNode{Kind: "ds"}))
	assert.NotEmpty(t, neededBy(&MapNode{Kind: "device"}))
	assert.NotEmpty(t, neededBy(&MapNode{Kind: "computer", CollectsCameras: true}))
	assert.Empty(t, neededBy(&MapNode{Kind: "computer", Online: true}))

	// A device that is off may be any of them. What it was kept out of stays, and other things can change.
	const away = "8c:16:45:00:00:99"
	name := "Laptop at home"
	_, _, err = controller.ChangeAccess(ctx, away, AccessChange{Name: &name, Preset: "out"})
	assert.ErrorContains(t, err, "not here now")
	require.NoError(t, controller.Profile.SetDeviceAccess(away, &Access{Galaxia: AddressBlocked}))
	overview, _, err := controller.ChangeAccess(ctx, away,
		AccessChange{Name: &name, Things: map[string]string{ReachGalaxia: AddressBlocked, ReachInternet: "block"}})
	require.NoError(t, err)
	assert.NotEmpty(t, overviewDevice(t, overview, away).Needed)
	assert.Equal(t, keptByMac, overviewDevice(t, overview, away).to(ReachGalaxia).Limit)
}

func TestDriverStationIsNotKeptOut(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	require.NoError(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	controller.refreshHealth(t.Context())
	controller.RefreshNetwork(t.Context())
	const station = "d0:7e:28:11:00:01"
	assert.NotEmpty(t, overviewDevice(t, controller.AccessOverview(t.Context()), station).Needed)
	_, _, err := controller.ChangeAccess(t.Context(), station, AccessChange{Preset: "out"})
	assert.ErrorContains(t, err, "driver station")
	_, _, err = controller.ChangeAccess(t.Context(), station,
		AccessChange{Things: map[string]string{ReachInternet: "block"}})
	assert.NoError(t, err)
	// With a network for each station nobody else is told that the robot is within reach.
	for _, device := range controller.AccessOverview(t.Context()).Devices {
		if device.Kind == "computer" {
			assert.Equal(t, LevelNo, device.to(ReachRobot).Level, device.Name)
		}
	}
}

func TestOneComputerKeepsAnotherOut(t *testing.T) {
	controller := newComputersField(t)
	ctx := t.Context()
	from := []string{laptopMac}
	overview, _, err := controller.ChangeAccess(ctx, dsMac,
		AccessChange{Things: map[string]string{ReachComputers: "chosen"}, ComputersFrom: &from})
	require.NoError(t, err)
	// A rule nobody holds is not told as one.
	reach := overviewDevice(t, overview, dsMac).to(ReachComputers)
	assert.Equal(t, LevelOpen, reach.Level)
	assert.NotEmpty(t, reach.Limit)
	assert.Empty(t, overviewDevice(t, overview, piMac).KeptOutBy)

	ds := newPretendGuard(t, controller, "DS-PC", "10.0.100.20", dsMac)
	ds.ask()
	overview = controller.AccessOverview(ctx)
	require.Len(t, overview.Asking, 1)
	assert.Equal(t, ds.id(), overview.Asking[0].Key)
	assert.NotEmpty(t, overview.Asking[0].Code)
	_, _, err = controller.AnswerAsking(ctx, "nobody", true)
	assert.Error(t, err)
	_, _, err = controller.AnswerAsking(ctx, ds.id(), true)
	require.NoError(t, err)
	ds.ask()
	ds.ask()
	overview = controller.AccessOverview(ctx)
	assert.Empty(t, overview.Asking)
	reach = overviewDevice(t, overview, dsMac).to(ReachComputers)
	assert.Equal(t, LevelYes, reach.Level, reach.Limit)
	assert.Equal(t, "1 computer", reach.Text)
	assert.Len(t, overviewDevice(t, overview, piMac).KeptOutBy, 1)
	assert.Empty(t, overviewDevice(t, overview, laptopMac).KeptOutBy)

	// Another change leaves who may open it; opening it to everybody forgets the list.
	_, _, err = controller.ChangeAccess(ctx, dsMac, AccessChange{Preset: "trusted"})
	require.NoError(t, err)
	assert.Equal(t, laptopMac, controller.Profile.NetworkRules().Devices[dsMac].ComputersFrom)
	_, _, err = controller.ChangeAccess(ctx, dsMac, AccessChange{Things: map[string]string{ReachComputers: ""}})
	require.NoError(t, err)
	assert.Empty(t, controller.Profile.NetworkRules().Devices[dsMac].ComputersFrom)
	_, _, err = controller.AnswerAsking(ctx, ds.id(), false)
	assert.NoError(t, err)
}

func TestRuleEndsByItself(t *testing.T) {
	controller := newComputersField(t)
	ctx := t.Context()
	profile := controller.Profile
	name, end := "Visitor", time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	_, _, err := controller.ChangeAccess(ctx, laptopMac, AccessChange{Name: &name, EndsAt: &end})
	assert.ErrorContains(t, err, "nothing is chosen")
	overview, said, err := controller.ChangeAccess(ctx, laptopMac,
		AccessChange{Name: &name, Preset: "trusted", EndsAt: &end})
	require.NoError(t, err)
	assert.Contains(t, said, "until ")
	laptop := overviewDevice(t, overview, laptopMac)
	assert.Equal(t, end, laptop.EndsAt)
	assert.Contains(t, laptop.Can, "and then it is as everybody again")

	// The end is kept over a restart, and nothing of the rule counts after it but the name.
	kept, err := LoadProfile(profile.Path())
	require.NoError(t, err)
	rule := *kept.NetworkRules().Devices[laptopMac]
	assert.Equal(t, end, rule.Until)
	assert.Equal(t, Access{Name: name}, rule.at(time.Now().Add(2*time.Hour)))
	assert.False(t, profile.endRules(time.Now()))
	networkMutex.Lock()
	profile.Network.Devices[laptopMac].Until = time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
	networkMutex.Unlock()
	assert.Equal(t, Access{Name: name}, *profile.NetworkRules().Devices[laptopMac])
	assert.True(t, profile.endRules(time.Now()))
	assert.False(t, profile.endRules(time.Now()))

	// A choice made afresh does not end with the old one.
	_, _, err = controller.ChangeAccess(ctx, laptopMac, AccessChange{Preset: "trusted", EndsAt: &end})
	require.NoError(t, err)
	_, _, err = controller.ChangeAccess(ctx, laptopMac, AccessChange{Preset: "out"})
	require.NoError(t, err)
	assert.Empty(t, profile.NetworkRules().Devices[laptopMac].Until)
	broken := "soon"
	_, _, err = controller.ChangeAccess(ctx, laptopMac, AccessChange{EndsAt: &broken})
	assert.Error(t, err)
}

func TestDeviceInWords(t *testing.T) {
	controller, _ := newRobotListField(t)
	laptop := overviewDevice(t, controller.AccessOverview(t.Context()), laptopMac)
	assert.Contains(t, laptop.Can, "Whether it can get to the robot is not known now.")
	_, _, err := controller.ChangeRobotList(t.Context(), RobotListRequest{Action: "prepare"})
	require.NoError(t, err)
	laptop = overviewDevice(t, controller.AccessOverview(t.Context()), laptopMac)
	assert.Contains(t, laptop.Can, "For Galaxia and the field's mode it asks who they are first.")
	assert.Contains(t, laptop.Can, "reach the robot")
	overview, _, err := controller.ChangeAccess(t.Context(), laptopMac, AccessChange{Preset: "out"})
	require.NoError(t, err)
	assert.Contains(t, overviewDevice(t, overview, laptopMac).Can, "It is kept out of Galaxia and the field's mode")
	for _, device := range overview.Devices {
		assert.Equal(t, device.Fixed == "", device.Can != "", device.Name)
	}
}

func TestDriverStationIsLetInOnTheAccessPage(t *testing.T) {
	controller := newComputersField(t)
	ctx := t.Context()
	key := stationKeyIn(t, t.TempDir())
	_, code := sayHello(t, controller, key, "DS-PC", "10.0.100.20")
	overview := controller.AccessOverview(ctx)
	require.Len(t, overview.Asking, 1)
	asking := overview.Asking[0]
	assert.Equal(t, AskingComputer{Kind: AskingStation, Key: asking.Key, Name: "DS-PC", Mac: dsMac,
		Address: "10.0.100.20", Code: code}, asking)
	assert.Empty(t, overview.Stations)
	assert.Equal(t, LevelAsks, overviewDevice(t, overview, dsMac).to(ReachFieldApp).Level)

	overview, said, err := controller.AnswerAsking(ctx, asking.Key, true)
	require.NoError(t, err)
	assert.Equal(t, "DS-PC: driver station let in", said)
	assert.Empty(t, overview.Asking)
	require.Len(t, overview.Stations, 1)
	ds := overviewDevice(t, overview, dsMac)
	assert.Equal(t, LevelYes, ds.to(ReachFieldApp).Level)
	assert.Contains(t, ds.Can, "change the field's mode with the driver station app")

	// A computer that is kept out stays out, whatever key it has.
	require.NoError(t, controller.Profile.SetDeviceAccess(dsMac, &Access{FieldApp: AddressBlocked}))
	assert.Equal(t, LevelNo, overviewDevice(t, controller.AccessOverview(ctx), dsMac).to(ReachFieldApp).Level)

	overview, _, err = controller.AnswerAsking(ctx, asking.Key, false)
	require.NoError(t, err)
	assert.Empty(t, overview.Stations)
	_, _, err = controller.AnswerAsking(ctx, "nobody", true)
	assert.Error(t, err)
}
