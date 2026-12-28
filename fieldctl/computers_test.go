package fieldctl

import (
	"context"
	"crypto/ed25519"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const (
	dsMac     = "b8:af:67:00:00:12" // 10.0.100.20 in the simulated field.
	laptopMac = "8c:16:45:00:00:14" // 10.0.100.30
	piMac     = "2c:cf:67:00:00:43" // 10.0.100.43
)

// pretendGuard is a computer's guard without the computer.
type pretendGuard struct {
	t          *testing.T
	controller *Controller
	key        ed25519.PrivateKey
	from       string
	report     guard.Report
}

func newPretendGuard(t *testing.T, controller *Controller, name, ip, mac string) *pretendGuard {
	_, key, _ := ed25519.GenerateKey(nil)
	return &pretendGuard{t, controller, key, ip, guard.Report{Name: name, Addresses: []guard.Address{{Ip: ip, Mac: mac}}}}
}

func (computer *pretendGuard) id() string {
	return guard.KeyId(computer.key.Public().(ed25519.PublicKey))
}

// ask reports, a second time when the field gives its word first, and puts the policy on.
func (computer *pretendGuard) ask() guard.Verdict {
	for {
		computer.report.Count++
		computer.report.Key = computer.key.Public().(ed25519.PublicKey)
		signed, err := computer.controller.Guard(guard.SignReport(computer.key, computer.report), computer.from)
		require.NoError(computer.t, err)
		verdict, err := guard.OpenVerdict(signed, computer.report)
		require.NoError(computer.t, err)
		computer.report.Session, computer.report.Count = verdict.Session, max(computer.report.Count, verdict.Count)
		if verdict.State == "" {
			continue
		}
		if verdict.Policy != nil {
			computer.report.Applied, computer.report.Field = verdict.Policy.Revision(), signed.Key
		}
		return verdict
	}
}

func allowed(policy *guard.Policy, ip string) bool {
	return slices.ContainsFunc(policy.Allow, func(entry guard.Address) bool { return entry.Ip == ip })
}

func newComputersField(t *testing.T) *Controller {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	profile.RobotRadio.TeamNumber = 5987
	return NewController(profile, NewSimulatedHardware(profile, "normal"), true)
}

func TestComputersRules(t *testing.T) {
	profile := newComputersField(t).Profile
	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "chosen",
		ComputersFrom: "2C-CF-67-00-00-43, " + laptopMac + "," + laptopMac}))
	assert.Equal(t, piMac+","+laptopMac, profile.NetworkRules().Devices[dsMac].ComputersFrom)
	assert.Error(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "some"}))
	assert.Error(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "none", ComputersFrom: laptopMac}))
	assert.Error(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "chosen", ComputersFrom: "laptop"}))
	assert.Error(t, profile.SetPortAccess(12, &PortAccess{Access: Access{Computers: "none"}}))
}

func TestComputersPolicy(t *testing.T) {
	controller := newComputersField(t)
	profile, ctx := controller.Profile, context.Background()
	reach := func() ComputerReach { return controller.ComputerReach(controller.RefreshNetwork(ctx))[dsMac] }
	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{Name: "DS", Computers: "chosen", ComputersFrom: laptopMac}))
	assert.Equal(t, ReachNotPossible, reach().State)

	ds := newPretendGuard(t, controller, "DS\x00-PC", "10.0.100.20", dsMac)
	verdict := ds.ask()
	assert.Equal(t, guard.Asking, verdict.State)
	assert.Nil(t, verdict.Policy)
	asking := reach()
	assert.True(t, asking.Asking)
	assert.Equal(t, ds.id(), asking.Key)
	assert.Equal(t, "10.0.100.20", asking.Address)

	require.NoError(t, controller.LetGuardIn(ds.id()))
	assert.Equal(t, "DS-PC", profile.NetworkRules().Guards[ds.id()].Name)
	verdict = ds.ask()
	require.NotNil(t, verdict.Policy)
	assert.Equal(t, []string{"10.0.100.0/24", "10.59.87.0/24"}, verdict.Policy.Networks)
	// The field's own equipment and the robot always come in.
	for _, ip := range []string{"10.0.100.5", "10.0.100.2", profile.Switch.Address, "10.59.87.1", "10.59.87.2", "10.0.100.30"} {
		assert.True(t, allowed(verdict.Policy, ip), ip)
	}
	assert.False(t, allowed(verdict.Policy, "10.0.100.43"))
	assert.Equal(t, ReachWaiting, reach().State)
	ds.ask()
	assert.Equal(t, ReachEnforced, reach().State)
	assert.Len(t, reach().Weak, 1) // The laptop has no guard.

	// Kept in the profile, and read again.
	loaded, err := LoadProfile(profile.Path())
	require.NoError(t, err)
	assert.Contains(t, loaded.Network.Guards, ds.id())

	// Something wrong on the computer is told.
	ds.report.Problem = "it is off"
	ds.ask()
	assert.Contains(t, reach().Why, "it is off")
	ds.report.Problem = ""
	ds.ask()

	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "none"}))
	assert.False(t, allowed(ds.ask().Policy, "10.0.100.30"))
	require.NoError(t, profile.SetDeviceAccess(dsMac, nil))
	assert.Equal(t, guard.Policy{}, *ds.ask().Policy)

	require.NoError(t, controller.RemoveGuard(ds.id()))
	assert.Equal(t, guard.Out, ds.ask().State)
	assert.False(t, reach().Guarded)
}

func TestComputersReplayAndImpostors(t *testing.T) {
	controller := newComputersField(t)
	controller.RefreshNetwork(context.Background())
	ds := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	ds.ask()
	require.NoError(t, controller.LetGuardIn(ds.id()))
	ds.report.Count++
	old := guard.SignReport(ds.key, ds.report)
	ds.ask()
	ds.ask()
	at := controller.guards.seen[ds.id()].at
	_, err := controller.Guard(old, "10.0.100.66")
	require.NoError(t, err) // It is answered, but nothing is learned from it.
	assert.Equal(t, at, controller.guards.seen[ds.id()].at)
	assert.Equal(t, "10.0.100.20", controller.guards.seen[ds.id()].address)
	// Nor after the app started again.
	again := NewController(controller.Profile, controller.Hardware, true)
	_, err = again.Guard(old, "10.0.100.66")
	require.NoError(t, err)
	assert.Empty(t, again.guards.seen)

	// Another key for the same computer does not take its place, and cannot be let in beside it.
	thief := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	assert.Equal(t, guard.Asking, thief.ask().State)
	reach := controller.ComputerReach(controller.RefreshNetwork(context.Background()))[dsMac]
	assert.Equal(t, ds.id(), reach.Key)
	assert.Error(t, controller.LetGuardIn(thief.id()))

	// Nor can one address fill the list of those that ask.
	for range maxAskingFromOne - 1 {
		newPretendGuard(t, controller, "x", "10.0.100.20", dsMac).ask()
	}
	more := newPretendGuard(t, controller, "x", "10.0.100.20", dsMac)
	more.report.Session, more.report.Count, more.report.Key = controller.guards.session, 1, more.key.Public().(ed25519.PublicKey)
	_, err = controller.Guard(guard.SignReport(more.key, more.report), "10.0.100.20")
	assert.Error(t, err)
}

func TestComputersAddresses(t *testing.T) {
	controller := newComputersField(t)
	ctx, profile := context.Background(), controller.Profile
	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "chosen", ComputersFrom: laptopMac + "," + piMac}))
	networkMap := controller.RefreshNetwork(ctx)
	ds := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	pi := newPretendGuard(t, controller, "Pi", "10.0.100.43", piMac)
	for _, computer := range []*pretendGuard{ds, pi} {
		computer.ask()
		require.NoError(t, controller.LetGuardIn(computer.id()))
	}
	pi.report.Addresses = append(pi.report.Addresses, guard.Address{Ip: "10.59.87.43", Mac: piMac},
		guard.Address{Ip: "10.0.100.41", Mac: piMac}) // The last is another device's on the map.
	pi.ask()
	policy := ds.ask().Policy
	assert.True(t, allowed(policy, "10.0.100.30"))
	assert.True(t, allowed(policy, "10.0.100.43"))
	assert.True(t, allowed(policy, "10.59.87.43"))
	assert.False(t, allowed(policy, "10.0.100.41"))

	// A computer without a guard that has been quiet keeps its way in; one with a guard has it from the guard alone.
	quiet := *networkMap
	quiet.Nodes = slices.DeleteFunc(slices.Clone(networkMap.Nodes),
		func(node MapNode) bool { return node.Mac == laptopMac })
	set := func(networkMap *NetworkMap) {
		controller.mutex.Lock()
		controller.network.current = networkMap
		controller.mutex.Unlock()
	}
	set(&quiet)
	controller.guards.seen[pi.id()].at = time.Now().Add(-guardGone - time.Second)
	policy = ds.ask().Policy
	assert.True(t, allowed(policy, "10.0.100.30"))
	assert.False(t, allowed(policy, "10.0.100.43"))

	// Until somebody else has the address.
	taken := quiet
	taken.Nodes = append(slices.Clone(quiet.Nodes), MapNode{Id: "x", Kind: "computer", Mac: "02:00:00:00:00:66",
		Ip: "10.0.100.30"})
	set(&taken)
	assert.False(t, allowed(ds.ask().Policy, "10.0.100.30"))
	ds.ask()
	assert.Contains(t, controller.ComputerReach(&taken)[dsMac].Why, "not seen its address")
}

func TestComputersTries(t *testing.T) {
	controller := newComputersField(t)
	networkMap := controller.RefreshNetwork(context.Background())
	require.NoError(t, controller.Profile.SetDeviceAccess(dsMac, &Access{Computers: "none"}))
	ds := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	laptop := newPretendGuard(t, controller, "Laptop", "10.0.100.30", laptopMac)
	for _, computer := range []*pretendGuard{ds, laptop} {
		computer.ask()
		require.NoError(t, controller.LetGuardIn(computer.id()))
	}
	ds.ask()
	ds.ask()
	assert.Equal(t, []string{"10.0.100.20"}, laptop.ask().Try)
	laptop.report.Tried = map[string]bool{"10.0.100.20": false}
	laptop.ask()
	reach := controller.ComputerReach(networkMap)[dsMac]
	assert.Equal(t, ReachEnforced, reach.State)
	require.Len(t, reach.Tried, 1)
	assert.False(t, reach.Tried[0].In)
	assert.False(t, reach.Tried[0].Should)
	laptop.report.Tried = map[string]bool{"10.0.100.20": true}
	laptop.ask()
	reach = controller.ComputerReach(networkMap)[dsMac]
	assert.Equal(t, ReachWaiting, reach.State)
	assert.Contains(t, reach.Why, "still got in")
}

func TestCameraViewers(t *testing.T) {
	controller := newComputersField(t)
	profile, ctx := controller.Profile, context.Background()
	assert.Error(t, profile.SetDeviceAccess(dsMac, &Access{CamerasFrom: "laptop"}))
	assert.Error(t, profile.SetPortAccess(12, &PortAccess{Access: Access{CamerasFrom: laptopMac}}))
	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{CamerasFrom: "field, " + laptopMac}))
	reach := func() ComputerReach { return controller.ComputerReach(controller.RefreshNetwork(ctx))[dsMac] }
	assert.Contains(t, reach().CamerasWhy, "needs galaxia-guard")
	assert.Equal(t, []string{laptopMac, "field"}, reach().Cameras)

	ds := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	assert.Nil(t, ds.ask().Viewers)
	require.NoError(t, controller.LetGuardIn(ds.id()))
	verdict := ds.ask()
	assert.Equal(t, []string{"10.0.100.30", "10.0.100.5"}, verdict.Viewers)
	assert.Equal(t, guard.Policy{}, *verdict.Policy, "looking at the cameras opens nothing else, and closes nothing")
	assert.Contains(t, reach().CamerasWhy, "is taking")
	ds.report.Viewers = verdict.Viewers
	ds.ask()
	assert.Contains(t, reach().CamerasWhy, "has the list")

	require.NoError(t, profile.SetDeviceAccess(dsMac, nil))
	assert.Equal(t, []string{}, ds.ask().Viewers)
	assert.Empty(t, reach().CamerasWhy)
}
