package fieldctl

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	aliceIp, aliceMac   = "10.0.100.30", laptopMac
	bobIp, bobMac       = "10.0.100.120", "a4:5e:60:12:34:56"
	bobCable, bobPlug   = "10.0.100.121", "a4:5e:60:12:34:57"
	theRobot, fromRobot = "10.59.87.2", "10.59.87."
)

// moreNeighbors is the simulated field with more computers on it.
type moreNeighbors struct{ *SimulatedHardware }

func (hardware moreNeighbors) Neighbors(ctx context.Context) ([]Neighbor, error) {
	neighbors, err := hardware.SimulatedHardware.Neighbors(ctx)
	for i := range 40 {
		neighbors = append(neighbors, Neighbor{Ip: fmt.Sprintf("10.0.100.%d", 130+i), Mac: fmt.Sprintf("a4:5e:60:00:00:%02x", i)})
	}
	return append(neighbors, Neighbor{Ip: bobIp, Mac: bobMac}, Neighbor{Ip: bobCable, Mac: bobPlug}), err
}

func newJoinField(t *testing.T) (*Controller, *SimulatedHardware) {
	controller, hardware := newRobotListField(t)
	controller.Hardware = moreNeighbors{hardware}
	return controller, hardware
}

// laptop is galaxia-join on a computer, without its adapter.
type laptop struct {
	t       *testing.T
	field   *Controller
	key     ed25519.PrivateKey
	ip      string
	session string
	count   int64
	hello   join.Hello
}

func newLaptop(t *testing.T, field *Controller, name, ip, mac string) *laptop {
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	return &laptop{t: t, field: field, key: key, ip: ip, hello: join.Hello{Name: name, Mac: mac, Confirmed: true, Robot: true}}
}

func (laptop *laptop) id() string { return guard.KeyId(laptop.key.Public().(ed25519.PublicKey)) }

func (laptop *laptop) sign() (guard.Signed, join.Hello) {
	laptop.count++
	hello := laptop.hello
	hello.Key = laptop.key.Public().(ed25519.PublicKey)
	hello.Session, hello.Count, hello.Nonce = laptop.session, laptop.count, guard.NewNonce()
	return join.SignHello(laptop.key, hello), hello
}

func (laptop *laptop) try() (join.Answer, error) {
	var answer join.Answer
	for range 2 {
		signed, hello := laptop.sign()
		back, err := laptop.field.SaysToJoin(signed, laptop.ip)
		if err != nil {
			return answer, err
		}
		answer, err = join.OpenAnswer(back, hello)
		require.NoError(laptop.t, err)
		if laptop.session = answer.Session; answer.State != "" {
			break
		}
	}
	return answer, nil
}

func (laptop *laptop) asks() join.Answer {
	answer, err := laptop.try()
	require.NoError(laptop.t, err)
	return answer
}

func waitingComputer(t *testing.T, field *Controller, key string) WaitingComputer {
	view, err := field.RobotComputers()
	require.NoError(t, err)
	at := slices.IndexFunc(view.Waiting, func(waiting WaitingComputer) bool { return waiting.Key == key })
	require.GreaterOrEqual(t, at, 0, "it waits")
	return view.Waiting[at]
}

func letIn(t *testing.T, field *Controller, key, ends string) {
	waiting := waitingComputer(t, field, key)
	_, err := field.AnswerComputer(key, ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants, Ends: ends})
	require.NoError(t, err)
}

func onRobot(hardware *SimulatedHardware) []string {
	hardware.mutex.Lock()
	defer hardware.mutex.Unlock()
	macs := []string{}
	for _, device := range hardware.robot.devices {
		macs = append(macs, device.Mac)
	}
	return macs
}

func TestAComputerJoinsWithOneYes(t *testing.T) {
	field, hardware := newJoinField(t)
	bob := newLaptop(t, field, "Bob's laptop", bobIp, bobMac)

	// The first question says nothing but its key, and leaves nothing behind.
	signed, hello := bob.sign()
	back, err := field.SaysToJoin(signed, bobIp)
	require.NoError(t, err)
	answer, err := join.OpenAnswer(back, hello)
	require.NoError(t, err)
	assert.Empty(t, answer.State)
	assert.Empty(t, answer.Field, "a stranger's first question is told nothing of the field")
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Empty(t, view.Waiting)

	answer = bob.asks()
	assert.Equal(t, join.Asking, answer.State)
	assert.Empty(t, answer.Address, "nothing is given before the yes")
	waiting := waitingComputer(t, field, bob.id())
	fieldKey, err := field.fieldKey()
	require.NoError(t, err)
	assert.Equal(t, guard.Code(bob.key.Public().(ed25519.PublicKey), fieldKey), waiting.Code)
	assert.Equal(t, "Bob's laptop", waiting.Name)
	assert.Contains(t, waiting.Text, "put code on the robot and drive it")
	assert.NotContains(t, waiting.Text, "mode")

	// The yes has to carry the code the person saw, and what it gives.
	for label, wrong := range map[string]ComputerAnswer{"no code": {LetIn: true, Wants: waiting.Wants},
		"another code": {LetIn: true, Code: "AAAA-AAAA", Wants: waiting.Wants},
		"other wants":  {LetIn: true, Code: waiting.Code, Wants: []string{WantsRobot, WantsFieldMode}},
		"a bad end":    {LetIn: true, Code: waiting.Code, Wants: waiting.Wants, Ends: "later"}} {
		_, err = field.AnswerComputer(bob.id(), wrong)
		assert.Error(t, err, label)
		assert.Equal(t, join.Asking, bob.asks().State, label)
	}
	letIn(t, field, bob.id(), "")
	answer = bob.asks()
	assert.Equal(t, join.In, answer.State)
	assert.Equal(t, join.Open, answer.Network)
	assert.True(t, join.GivenAddress(answer.Address, 5987), answer.Address)
	assert.Equal(t, 5987, answer.Team)
	assert.Nil(t, answer.Until)

	// The robot has no list yet, so nobody is put on one, and none is made.
	field.keepRobotLines(t.Context())
	assert.Empty(t, onRobot(hardware))
	assert.False(t, hardware.robot.prepared)

	// It says nothing in Galaxia, and does not change the field.
	assert.NotEqual(t, "control", field.FieldAppAccess(bobIp))
	assert.Empty(t, field.Profile.NetworkRules().Devices[bobMac])
	assert.Empty(t, field.Profile.NetworkRules().DriverStations)

	// It is remembered over a restart of the field app, with the same address.
	loaded, err := LoadProfile(field.Profile.Path())
	require.NoError(t, err)
	again := NewController(loaded, moreNeighbors{hardware}, true)
	again.Refresh(t.Context())
	again.guards.key = field.guards.key
	bob.field = again
	assert.Equal(t, answer.Address, bob.asks().Address)
}

func TestARecordedHelloTeachesNothing(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "")
	signed, _ := bob.sign()
	_, err := field.SaysToJoin(signed, bobIp)
	require.NoError(t, err)
	_, err = field.SaysToJoin(signed, "10.0.100.130")
	require.NoError(t, err)
	assert.Equal(t, bobMac, field.joins.seen[bob.id()].mac)

	// One that was held back and sent on by another computer does not put that one on the list.
	signed, _ = bob.sign()
	_, err = field.SaysToJoin(signed, "10.0.100.130")
	require.NoError(t, err)
	on, _ := field.robotLines()
	assert.Empty(t, on)

	broken := signed
	broken.Body = slices.Clone(signed.Body)
	broken.Body[5] ^= 1
	_, err = field.SaysToJoin(broken, bobIp)
	assert.ErrorIs(t, err, ErrJoinHello)
}

func TestTheAddressesAreNobodyElses(t *testing.T) {
	field, _ := newJoinField(t)
	taken := join.FirstHost + 1
	field.Profile.Access.MoreHosts = []int{join.FirstHost}
	field.mutex.Lock()
	field.robotList.view = &RobotAccessView{Team: 5987, State: "ready",
		Nearby: []RobotDevice{{Mac: "00:11:22:33:44:55", Ip: fmt.Sprint(fromRobot, taken)}}}
	field.robotList.at = time.Now()
	field.mutex.Unlock()

	// Two that are let in at the same moment get two addresses.
	laptops := []*laptop{}
	for i := range 10 {
		laptop := newLaptop(t, field, fmt.Sprint("Laptop ", i), fmt.Sprintf("10.0.100.%d", 130+i),
			fmt.Sprintf("a4:5e:60:00:00:%02x", i))
		laptop.asks()
		laptops = append(laptops, laptop)
	}
	var together sync.WaitGroup
	for _, laptop := range laptops {
		waiting := waitingComputer(t, field, laptop.id())
		together.Go(func() {
			_, err := field.AnswerComputer(laptop.id(), ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants})
			assert.NoError(t, err)
		})
	}
	together.Wait()
	given := map[string]bool{theRobot: true, "10.59.87.9": true, fmt.Sprint(fromRobot, taken): true,
		fmt.Sprint(fromRobot, join.FirstHost): true}
	for _, laptop := range laptops {
		address := laptop.asks().Address
		assert.False(t, given[address], address)
		assert.True(t, join.GivenAddress(address, 5987), address)
		given[address] = true
		assert.Equal(t, address, laptop.asks().Address, "it stays the same")
	}
	// One that turns out to be somebody's is changed for another.
	first := laptops[0].asks().Address
	laptops[0].hello.Taken = []string{first}
	second := laptops[0].asks().Address
	assert.False(t, given[second], second)

	// When there is none left, one that is not here gives its own up.
	rules := field.Profile.NetworkRules()
	for i := 0; len(field.Profile.Network.RobotComputers) < join.LastHost-join.FirstHost-1; i++ {
		used := map[int]bool{join.FirstHost: true, taken: true}
		for _, known := range field.Profile.Network.RobotComputers {
			used[known.Host] = true
		}
		for host := join.FirstHost; host <= join.LastHost; host++ {
			if !used[host] {
				field.Profile.Network.RobotComputers[fmt.Sprint("away", i)] = &RobotComputer{Name: "Away", Host: host}
				break
			}
		}
	}
	require.Greater(t, len(field.Profile.Network.RobotComputers), len(rules.RobotComputers))
	last := newLaptop(t, field, "Last", "10.0.100.150", "a4:5e:60:00:00:14")
	last.asks()
	letIn(t, field, last.id(), "")
	assert.True(t, join.GivenAddress(last.asks().Address, 5987))
	hosts := map[int]bool{}
	for _, known := range field.Profile.NetworkRules().RobotComputers {
		assert.False(t, known.Host != 0 && hosts[known.Host], known.Host)
		hosts[known.Host] = true
	}
}

func TestTheRobotsListFollowsTheComputers(t *testing.T) {
	field, hardware := newJoinField(t)
	ctx := t.Context()
	const drives = dsMac
	for _, request := range []RobotAccessRequest{{Action: "prepare"}, {Action: "add", Name: "Drives", Mac: drives},
		{Action: "on"}} {
		_, err := field.RobotAccess(ctx, request)
		require.NoError(t, err)
	}
	before := onRobot(hardware)
	keep := func() {
		field.joins.wait = time.Time{}
		field.keepRobotLines(ctx)
	}

	bob := newLaptop(t, field, "Bob's laptop", bobIp, bobMac)
	bob.asks()
	keep()
	assert.Equal(t, before, onRobot(hardware), "nobody gets on the list by asking")
	letIn(t, field, bob.id(), "")

	// Not before a person at the computer confirmed the field, and not in a match.
	bob.hello.Confirmed = false
	bob.asks()
	keep()
	assert.Equal(t, before, onRobot(hardware))
	bob.hello.Confirmed = true
	assert.Equal(t, join.ListWaiting, bob.asks().List)
	field.mutex.Lock()
	field.matchRunning = true
	field.mutex.Unlock()
	keep()
	assert.Equal(t, before, onRobot(hardware))
	field.mutex.Lock()
	field.matchRunning = false
	field.mutex.Unlock()
	keep()
	assert.Equal(t, append(slices.Clone(before), bobMac), onRobot(hardware))
	assert.Equal(t, join.ListOn, bob.asks().List)
	assert.True(t, hardware.robot.on, "the list itself stays as it is")

	// On a cable it is the same computer, by its key: that line comes and the other goes.
	bob.ip, bob.hello.Mac = bobCable, bobPlug
	address := bob.asks().Address
	keep()
	assert.Equal(t, append(slices.Clone(before), bobPlug), onRobot(hardware))
	bob.ip, bob.hello.Mac = bobIp, bobMac
	assert.Equal(t, address, bob.asks().Address)
	keep()
	assert.Equal(t, append(slices.Clone(before), bobMac), onRobot(hardware))

	// A line that a person made is never taken off from here.
	alice := newLaptop(t, field, "Alice", aliceIp, aliceMac)
	alice.asks()
	_, err := field.RobotAccess(ctx, RobotAccessRequest{Action: "add", Name: "Alice", Mac: aliceMac})
	require.NoError(t, err)
	letIn(t, field, alice.id(), "tonight")
	keep()
	_, err = field.AnswerComputer(alice.id(), ComputerAnswer{Confirm: true})
	require.NoError(t, err)
	keep()
	assert.Contains(t, onRobot(hardware), aliceMac)

	// Taking off asks first, and works while the robot is away: the line goes when it is back.
	_, err = field.AnswerComputer(bob.id(), ComputerAnswer{})
	assert.ErrorContains(t, err, "Confirm")
	assert.Equal(t, join.In, bob.asks().State)
	hardware.mutex.Lock()
	hardware.radioMode = "fms"
	hardware.mutex.Unlock()
	_, err = field.AnswerComputer(bob.id(), ComputerAnswer{Confirm: true})
	require.NoError(t, err)
	answer := bob.asks()
	assert.Equal(t, join.Out, answer.State)
	assert.Empty(t, answer.Address)
	keep()
	assert.Contains(t, onRobot(hardware), bobMac)
	hardware.mutex.Lock()
	hardware.radioMode = "normal"
	hardware.mutex.Unlock()
	keep()
	assert.NotContains(t, onRobot(hardware), bobMac)
	assert.Subset(t, onRobot(hardware), before, "the field computer and the one that drives stay")
	assert.Empty(t, field.Profile.NetworkRules().RobotLeaving)

	// Taken off, it does not turn up again by itself; a person at it has to want that.
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Empty(t, view.Waiting)
	bob.hello.Again = true
	assert.Equal(t, join.Asking, bob.asks().State)
	bob.hello.Again = false
	letIn(t, field, bob.id(), "")
	bob.asks()
	keep()
	require.Contains(t, onRobot(hardware), bobMac)

	// Somebody takes its line off by hand: that is a no to the computer, and the line does not come back.
	_, _, err = field.ChangeRobotDevice(ctx, bobMac, AccessChange{Things: toRobot(false).Things, Confirm: true})
	require.NoError(t, err)
	assert.Equal(t, join.Out, bob.asks().State)
	keep()
	assert.NotContains(t, onRobot(hardware), bobMac)
}

func TestTheTimeOfAComputerEnds(t *testing.T) {
	field, hardware := newJoinField(t)
	_, err := field.RobotAccess(t.Context(), RobotAccessRequest{Action: "prepare"})
	require.NoError(t, err)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "tonight")
	until := bob.asks().Until
	require.NotNil(t, until)
	assert.Equal(t, EveningEnds, until.Local().Hour())
	field.keepRobotLines(t.Context())
	assert.Equal(t, []string{bobMac}, onRobot(hardware))
	assert.False(t, field.endComputers(t.Context(), until.Add(-time.Second)))
	bob.hello.Robot = false
	bob.asks()
	assert.True(t, field.endComputers(t.Context(), *until), "it does not reach the robot, so nobody drives from it")
	field.keepRobotLines(t.Context())
	assert.Empty(t, onRobot(hardware))
	assert.Equal(t, join.Asking, bob.asks().State, "it asks again, and somebody has to say yes again")
}

func TestARefusedComputerWaits(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	_, err := field.AnswerComputer(bob.id(), ComputerAnswer{})
	require.NoError(t, err)
	bob.hello.Again = true
	answer := bob.asks()
	assert.Equal(t, join.Out, answer.State)
	assert.Contains(t, answer.Why, "10 minutes")
	field.joins.seen[bob.id()].refused = time.Now().Add(-refusedFor)
	assert.Equal(t, join.Asking, bob.asks().State)
}

func TestTheRobotsNetworkIsClosedInOtherModes(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "")
	assert.Equal(t, join.Open, bob.asks().Network)
	field.Profile.RobotRadio.TeamNumber = 0
	answer := bob.asks()
	assert.Equal(t, join.Closed, answer.Network)
	assert.Contains(t, answer.Why, "team number")
	field.Profile.RobotRadio.TeamNumber = 5987
	require.NoError(t, field.Start("fms"))
	assert.Equal(t, join.Closed, bob.asks().Network, "already while the field changes")
	require.Equal(t, "done", waitForChange(t, field).State)
	field.Refresh(t.Context())
	answer = bob.asks()
	assert.Equal(t, join.Closed, answer.Network)
	assert.Contains(t, answer.Why, "normal mode")
	field.mutex.Lock()
	field.state.Checked = time.Now().Add(-time.Hour)
	field.mutex.Unlock()
	assert.Equal(t, join.Unknown, bob.asks().Network)
}

// One computer that asks under many names, from many addresses, leaves nobody without a place, and nobody unfound.
func TestManyThatAsk(t *testing.T) {
	field, _ := newJoinField(t)
	refused := 0
	for range maxWaitingFromOne + 2 {
		if _, err := newLaptop(t, field, "Many", aliceIp, aliceMac).try(); err != nil {
			refused++
		}
	}
	assert.Equal(t, 2, refused)
	for i := range 6 {
		for range maxWaitingFromOne {
			newLaptop(t, field, "Many", fmt.Sprintf("10.0.100.%d", 130+i), "").asks()
		}
	}
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	assert.Equal(t, join.Asking, bob.asks().State)
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Len(t, view.Waiting, maxShown)
	assert.Equal(t, 7*maxWaitingFromOne+1-maxShown, view.More)
	code := waitingComputer(t, field, bob.id()).Code // One of every address comes before the second of any.
	for i := range 40 {
		_, _ = newLaptop(t, field, "Many", fmt.Sprintf("10.0.100.%d", 140+i), "").try()
	}
	for _, typed := range []string{code, strings.ToLower(code), " " + strings.ReplaceAll(code, "-", " ")} {
		view, err = field.FindRobotComputers(typed)
		require.NoError(t, err)
		require.Len(t, view.Waiting, 1, typed)
		assert.Equal(t, "Bob", view.Waiting[0].Name)
	}
	view, err = field.FindRobotComputers("AAAA-AAAA")
	require.NoError(t, err)
	assert.Empty(t, view.Waiting)
	_, err = field.AnswerComputer(bob.id(), ComputerAnswer{LetIn: true, Code: code})
	require.NoError(t, err)
	assert.Equal(t, join.In, bob.asks().State)
}

func TestTwoWithTheSameCode(t *testing.T) {
	waiting := []WaitingComputer{{Key: "a", Code: "ABCD-EFGH"}, {Key: "b", Code: "ABCD-EFGH"}, {Key: "c", Code: "ABCD-EFGJ"}}
	markAlike(waiting)
	assert.True(t, waiting[0].SameCode && waiting[1].SameCode)
	assert.False(t, waiting[2].SameCode)
	err := mayAnswer(waiting[0], ComputerAnswer{LetIn: true, Code: "ABCD-EFGH", Wants: waiting[0].Wants})
	assert.ErrorContains(t, err, "let neither in")
}

func TestANameThatHoldsACode(t *testing.T) {
	for name, hidden := range map[string]bool{"Dana CODE WHEB-6PM3": true, "whe b_6pm3!": true, "TEAM-5987": false,
		"JOHN-ASUS": false, "WHEB": false} {
		waiting := []WaitingComputer{{Key: "a", Code: "WHEB-6PM3", Name: "Honest"}, {Key: "b", Code: "ABCD-EFGJ", Name: name}}
		markAlike(waiting)
		assert.Equal(t, hidden, waiting[1].Name != name, name)
		assert.Equal(t, "Honest", waiting[0].Name)
	}
}

func TestLeaving(t *testing.T) {
	field, hardware := newJoinField(t)
	_, err := field.RobotAccess(t.Context(), RobotAccessRequest{Action: "prepare"})
	require.NoError(t, err)
	alice, bob := newLaptop(t, field, "Alice", aliceIp, aliceMac), newLaptop(t, field, "Bob", bobIp, bobMac)
	for _, one := range []*laptop{alice, bob} {
		one.asks()
		letIn(t, field, one.id(), "")
		one.asks()
	}
	field.keepRobotLines(t.Context())
	require.Contains(t, onRobot(hardware), bobMac)

	// Alice signs with her own key, so she cannot leave for Bob, and what Bob said once does not count again.
	stolen, _ := bob.sign()
	alice.hello.Leaving = true
	signed, hello := alice.sign()
	hello.Key = bob.key.Public().(ed25519.PublicKey)
	forged := join.SignHello(alice.key, hello)
	forged.Key = hello.Key
	_, err = field.SaysToJoin(forged, bobIp)
	assert.Error(t, err)
	assert.NotNil(t, field.Profile.NetworkRules().RobotComputers[bob.id()])

	bob.hello.Leaving = true
	leaves, _ := bob.sign()
	_, err = field.SaysToJoin(leaves, bobIp)
	require.NoError(t, err)
	assert.Nil(t, field.Profile.NetworkRules().RobotComputers[bob.id()])
	field.keepRobotLines(t.Context())
	assert.NotContains(t, onRobot(hardware), bobMac)
	assert.Contains(t, onRobot(hardware), aliceMac)

	// Bob comes back and is let in anew. The recorded goodbye does not take him off again.
	bob.hello.Leaving = false
	assert.Equal(t, join.Asking, bob.asks().State, "nobody said no to him")
	letIn(t, field, bob.id(), "")
	for _, old := range []guard.Signed{leaves, stolen} {
		_, err = field.SaysToJoin(old, bobIp)
		require.NoError(t, err)
	}
	assert.NotNil(t, field.Profile.NetworkRules().RobotComputers[bob.id()])
	_, err = field.SaysToJoin(signed, aliceIp)
	require.NoError(t, err)
	assert.Nil(t, field.Profile.NetworkRules().RobotComputers[alice.id()])
}

func TestWhatOneThatWaitsIsTold(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	answer := bob.asks()
	assert.Contains(t, answer.Asked, "field computer")
	require.NotNil(t, answer.Since)
	letIn(t, field, bob.id(), "")
	answer = bob.asks()
	assert.Empty(t, answer.Asked)
	assert.Nil(t, answer.Since)
}

func TestADriverStationComputerIsLetInOnce(t *testing.T) {
	field, _ := newJoinField(t)
	const ip = "10.0.100.20"
	station := stationKeyIn(t, t.TempDir())
	stationId := guard.KeyId(station.key.Public().(ed25519.PublicKey))
	computer := newLaptop(t, field, "DS", ip, dsMac)
	computer.hello.Station = stationId
	says := func(joinKey string) StationAnswer {
		var answer StationAnswer
		for range 2 {
			body, _ := json.Marshal(StationHello{Name: "DS", Join: joinKey})
			proof := field.CheckStation(station.Sign("field", "POST", StationHelloPath, body), "POST", StationHelloPath, body)
			require.NotNil(t, proof)
			var err error
			answer, err = field.StationSaysHello(proof, StationHello{Name: "DS", Join: joinKey}, ip)
			require.NoError(t, err)
			station.Take("field", answer)
		}
		return answer
	}

	// Only when both say that they belong together, from the same address.
	computer.asks()
	says("")
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Len(t, view.Waiting, 2)
	says(computer.id())
	view, err = field.RobotComputers()
	require.NoError(t, err)
	require.Len(t, view.Waiting, 1)
	waiting := view.Waiting[0]
	assert.Equal(t, stationId, waiting.Key)
	assert.Equal(t, []string{WantsRobot, WantsFieldMode}, waiting.Wants)
	assert.Contains(t, waiting.Text, "drive it, and switch the field's mode")

	_, err = field.AnswerComputer(stationId, ComputerAnswer{LetIn: true, Code: waiting.Code})
	assert.ErrorContains(t, err, "something else", "without a word about the field's mode, only the robot is given")
	letIn(t, field, stationId, "tonight")
	assert.Equal(t, StationIn, says(computer.id()).State)
	answer := computer.asks()
	assert.Equal(t, join.In, answer.State)
	assert.Nil(t, answer.Until, "a computer that drives does not lose the robot by the clock")

	// The old way in gives a driver station what it always gave, and no robot.
	other := newLaptop(t, field, "Other", bobIp, bobMac)
	other.asks()
	assert.Error(t, field.LetStationIn(other.id()))
}

func TestChangingTheSetupKeepsTheComputers(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "")
	field.Profile.Network.RobotLeaving = []string{aliceMac}
	field.Profile.Network.RobotSentAway = []string{"x"}
	rules := field.Profile.NetworkRules()
	assert.Equal(t, field.Profile.Network.RobotComputers, rules.RobotComputers)
	assert.Equal(t, field.Profile.Network.RobotLeaving, rules.RobotLeaving)
	assert.Equal(t, field.Profile.Network.RobotSentAway, rules.RobotSentAway)
}

func TestAComputerThatIsKeptOutLosesTheRobot(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "")
	alice := newLaptop(t, field, "Alice", aliceIp, aliceMac)
	alice.asks()
	letIn(t, field, alice.id(), "")
	old, _ := bob.sign()
	assert.Equal(t, join.In, bob.asks().State)
	require.NoError(t, field.Profile.SetDeviceAccess(aliceMac, &Access{FieldApp: "blocked"}))
	field.RefreshNetwork(t.Context())
	require.Equal(t, "blocked", field.FieldAppAccess(aliceIp))
	// An old hello of Bob's, sent from there, takes nothing from Bob.
	_, err := field.SaysToJoin(old, aliceIp)
	require.NoError(t, err)
	assert.Equal(t, join.In, bob.asks().State)
	alice.hello.Again = true
	answer := alice.asks()
	assert.Equal(t, join.Out, answer.State)
	assert.Empty(t, answer.Address)
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Len(t, view.Computers, 1)
	assert.Empty(t, view.Waiting)
}
