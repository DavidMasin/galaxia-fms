package fieldctl

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// endsIn sets when the time of a computer ends, as whoever let it in could not: tests do not wait for 5:00.
func endsIn(t *testing.T, field *Controller, id string, left time.Duration) time.Time {
	until := time.Now().Add(left).UTC().Truncate(time.Second)
	networkMutex.Lock()
	defer networkMutex.Unlock()
	require.NotNil(t, field.Profile.Network.RobotComputers[id])
	field.Profile.Network.RobotComputers[id].Until = until.Format(time.RFC3339)
	return until
}

func letInLaptop(t *testing.T) (*Controller, *laptop) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	letIn(t, field, bob.id(), "tonight")
	bob.asks()
	return field, bob
}

func TestTheEndOfAComputersTimeWaitsForTheRobot(t *testing.T) {
	type look struct {
		after          time.Duration // Since its end.
		enabled, known bool
		ends           bool
	}
	for label, test := range map[string]struct {
		seen, noRobot bool
		looks         []look
	}{
		"the robot stands still": {looks: []look{{-30 * time.Second, false, true, false}, {0, false, true, true}}},
		"driving, then disabled": {looks: []look{
			{0, true, true, false}, {5 * time.Minute, true, true, false}, {6 * time.Minute, false, true, false},
			{6*time.Minute + 10*time.Second, false, true, false}, {6*time.Minute + 20*time.Second, false, true, true}}},
		"between two parts of a run": {looks: []look{
			{0, false, true, false}, {3 * time.Second, true, true, false}, {21 * time.Second, false, true, false}}},
		"driving, and warned": {seen: true, looks: []look{
			{9 * time.Minute, true, true, false}, {10 * time.Minute, true, true, true}}},
		"driving, and not warned": {looks: []look{
			{10 * time.Minute, true, true, false}, {59 * time.Minute, true, true, false}, {time.Hour, true, true, true}}},
		"nobody can tell": {looks: []look{{59 * time.Minute, false, false, false}, {time.Hour, false, false, true}}},
		"nobody can tell, and warned": {seen: true, looks: []look{
			{9 * time.Minute, false, false, false}, {10 * time.Minute, false, false, true}}},
		"it does not reach the robot":      {noRobot: true, looks: []look{{0, false, false, true}}},
		"a hello was lost while it drives": {noRobot: true, looks: []look{{0, true, true, false}}},
	} {
		t.Run(label, func(t *testing.T) {
			field, bob := letInLaptop(t)
			until := endsIn(t, field, bob.id(), 10*time.Minute)
			bob.hello.Robot = !test.noRobot
			if test.seen {
				bob.hello.EndSeen = &until
			}
			answer := bob.asks()
			require.NotNil(t, answer.Ending)
			assert.Equal(t, test.seen, answer.Ending.Seen)
			assert.False(t, answer.Ending.Over)
			for _, look := range test.looks {
				field.joins.ends.enabled = func(context.Context) (bool, bool) { return look.enabled, look.known }
				assert.Equal(t, look.ends, field.endComputers(t.Context(), until.Add(look.after)), look.after)
			}
			last := test.looks[len(test.looks)-1].ends
			assert.Equal(t, last, field.Profile.NetworkRules().RobotComputers[bob.id()] == nil)
		})
	}
}

func TestAComputerIsWarnedBeforeItsEnd(t *testing.T) {
	field, bob := letInLaptop(t)
	endsIn(t, field, bob.id(), 16*time.Minute)
	assert.Nil(t, bob.asks().Ending)
	until := endsIn(t, field, bob.id(), 14*time.Minute)
	ending := bob.asks().Ending
	require.NotNil(t, ending)
	assert.Equal(t, until, ending.At)
	assert.Equal(t, until.Add(time.Hour), ending.Latest)
	assert.Contains(t, ending.Text, until.Local().Format("15:04"))
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Equal(t, ending, view.Computers[0].Ending)

	// The word about another end counts for nothing, and one that comes late still leaves ten minutes.
	other := until.Add(time.Hour)
	bob.hello.EndSeen = &other
	assert.False(t, bob.asks().Ending.Seen)
	until = endsIn(t, field, bob.id(), -30*time.Minute)
	bob.hello.EndSeen = &until
	ending = bob.asks().Ending
	assert.True(t, ending.Over)
	assert.True(t, ending.Seen)
	assert.WithinDuration(t, time.Now().Add(10*time.Minute), ending.Latest, 5*time.Second)
	assert.Equal(t, join.In, bob.asks().State)
	// Never later than without a word.
	until = endsIn(t, field, bob.id(), -55*time.Minute)
	bob.hello.EndSeen = &until
	assert.Equal(t, until.Add(time.Hour), bob.asks().Ending.Latest)
}

func TestAskingForMoreTimeChangesNothingByItself(t *testing.T) {
	field, bob := letInLaptop(t)
	until := endsIn(t, field, bob.id(), 10*time.Minute)
	other := until.Add(time.Hour)
	bob.hello.More = &other
	assert.False(t, bob.asks().Ending.Asked)
	bob.hello.More = &until
	answer := bob.asks()
	assert.True(t, answer.Ending.Asked)
	assert.Equal(t, until, *answer.Until)
	_, err := field.ExtendComputer(bob.id(), 1)
	require.NoError(t, err)
	endsIn(t, field, bob.id(), 5*time.Minute)
	assert.False(t, bob.asks().Ending.Asked, "the wish was about the end before")
}

func TestTheRobotsNetworkClosedEndsAtOnce(t *testing.T) {
	field, bob := letInLaptop(t)
	until := endsIn(t, field, bob.id(), 10*time.Minute)
	field.joins.ends.enabled = func(context.Context) (bool, bool) { return true, true }
	field.mutex.Lock()
	field.state.Mode = "fms"
	field.mutex.Unlock()
	assert.True(t, field.endComputers(t.Context(), until), "in FMS mode it has no address on the robot's network")
}

func TestOneMoreHour(t *testing.T) {
	field, bob := letInLaptop(t)
	until := endsIn(t, field, bob.id(), 10*time.Minute)
	said, err := field.ExtendComputer(bob.id(), 1)
	require.NoError(t, err)
	assert.Contains(t, said, "Bob: keeps the robot until")
	answer := bob.asks()
	assert.Equal(t, until.Add(time.Hour), *answer.Until)
	assert.Nil(t, answer.Ending)

	// After its end, the hour starts now.
	endsIn(t, field, bob.id(), -5*time.Minute)
	_, err = field.ExtendComputer(bob.id(), 1)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), *bob.asks().Until, 5*time.Second)

	for _, hours := range []int{0, -1, MaxExtendHours + 1} {
		_, err = field.ExtendComputer(bob.id(), hours)
		assert.Error(t, err)
	}
	for range 2 * MaxExtendHours {
		_, err = field.ExtendComputer(bob.id(), 1)
	}
	assert.ErrorContains(t, err, "already")
	assert.Less(t, time.Until(*bob.asks().Until), (MaxExtendHours+1)*time.Hour)
	_, err = field.ExtendComputer("nobody", 1)
	assert.Error(t, err)

	networkMutex.Lock()
	field.Profile.Network.RobotComputers[bob.id()].Until = ""
	networkMutex.Unlock()
	_, err = field.ExtendComputer(bob.id(), 1)
	assert.Error(t, err, "one without an end does not get one by this")
	assert.Nil(t, bob.asks().Until)
}

func TestSomebodysOwnComputerEndsWithTheirAccount(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	waiting := waitingComputer(t, field, bob.id())
	answer := ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants, Owner: "bob", OwnerName: "Bob B."}
	said, err := field.AnswerComputer(bob.id(), answer)
	require.NoError(t, err)
	assert.Contains(t, said, "own computer of bob")
	view, err := field.RobotComputers()
	require.NoError(t, err)
	assert.Equal(t, "bob", view.Computers[0].Owner)
	assert.Nil(t, bob.asks().Until)

	_, err = field.EndComputerSoon(bob.id())
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(endWarning), *bob.asks().Until, 5*time.Second)
	assert.NotNil(t, bob.asks().Ending)
	assert.Empty(t, field.Profile.NetworkRules().RobotComputers[bob.id()].Owner)
	// An end that comes sooner stays.
	until := endsIn(t, field, bob.id(), 5*time.Minute)
	_, err = field.EndComputerSoon(bob.id())
	require.NoError(t, err)
	assert.Equal(t, until, *bob.asks().Until)
}

func TestOnlyAnAdminLetsAComputerInWithoutAnEnd(t *testing.T) {
	field, _ := newJoinField(t)
	bob := newLaptop(t, field, "Bob", bobIp, bobMac)
	bob.asks()
	waiting := waitingComputer(t, field, bob.id())
	answer := ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants, Limited: true}
	_, err := field.AnswerComputer(bob.id(), answer)
	assert.ErrorContains(t, err, "only an admin")
	assert.Equal(t, join.Asking, bob.asks().State)

	station := WaitingComputer{Station: true}
	end, err := ComputerAnswer{Ends: "tonight"}.endOf(&station)
	assert.NoError(t, err)
	assert.Empty(t, end, "an admin's yes to a driver station has no end")
	end, err = ComputerAnswer{Limited: true}.endOf(&station)
	require.NoError(t, err)
	until, err := time.Parse(time.RFC3339, end)
	require.NoError(t, err)
	assert.Greater(t, time.Until(until), 6*24*time.Hour)
	end, err = ComputerAnswer{Limited: true, Ends: "tonight", Owner: "bob"}.endOf(&station)
	require.NoError(t, err)
	assert.NotEmpty(t, end, "somebody's own one keeps to the time the admin chose")
}

func TestWhetherTheRobotDrives(t *testing.T) {
	field, _ := newJoinField(t)
	field.Simulated = false
	robot := map[string]any{"team": field.Profile.RobotRadio.TeamNumber, "enabled": true}
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/robot", r.URL.Path)
		_ = json.NewEncoder(w).Encode(robot)
	}))
	defer fms.Close()
	field.Profile.Fms.Url = fms.URL
	asks := func() [2]bool {
		enabled, known := field.robotDriving(t.Context())
		return [2]bool{enabled, known}
	}
	assert.Equal(t, [2]bool{true, true}, asks())
	robot["enabled"] = false
	assert.Equal(t, [2]bool{false, true}, asks())
	robot["enabled"] = nil
	assert.Equal(t, [2]bool{false, false}, asks())
	robot["enabled"], robot["team"] = true, 1
	assert.Equal(t, [2]bool{false, false}, asks(), "another team's robot says nothing of ours")
	fms.Close()
	assert.Equal(t, [2]bool{false, false}, asks())
}
