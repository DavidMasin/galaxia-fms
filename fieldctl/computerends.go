// How the time of a computer at the robot ends (joining.go lets it in). Somebody may be driving from it at that moment, and
// a robot that loses its driver station stops where it is. So:
//
//   - A quarter of an hour before, there is a warning: on the computer itself, here, and on Galaxia's pages. Whoever may let
//     computers in gives it one more hour with one press.
//   - At the end, a computer that is not here or does not reach the robot loses it, and so does every one once the robot has
//     been disabled for a moment.
//   - While the robot is enabled, or nobody can tell whether it is, the computer keeps it: ten minutes more when somebody at
//     the computer had the warning on the screen, and up to an hour when nobody did.
//
// There is always a last moment. That the robot is enabled is what the robot's own network says, and any computer there
// can say it: it may put an end off, and never prevent one. Taking a computer off by hand waits for nothing.

package fieldctl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"log"
	"net/http"
	"time"
)

const (
	endWarning = 15 * time.Minute
	// How long a computer keeps an enabled robot after its end: with the warning seen, from then on, and without.
	endSeenGrace   = 10 * time.Minute
	endUnseenGrace = time.Hour
	// A practice run disables the robot for a moment between its parts. That is not the end of the driving.
	endStill = 20 * time.Second

	// The most hours one press gives, and the most a computer can have ahead of it after that.
	MaxExtendHours = 12
)

// seenEnd is an end that the computer showed to somebody, and since when.
type seenEnd struct{ end, at time.Time }

// computerEnds is the controller's part of it; the mutex of joins guards it.
type computerEnds struct {
	seen map[string]seenEnd
	// The end past which somebody at a computer asked to stay.
	more map[string]time.Time
	// Since when the robot says that it is disabled, or zero.
	still time.Time
	// Says whether the robot is enabled, and whether that is known; the tests have their own.
	enabled func(ctx context.Context) (enabled, known bool)
}

// untilTime is when its time ends, or zero for never.
func (computer *RobotComputer) untilTime() time.Time {
	until, _ := time.Parse(time.RFC3339, computer.Until)
	return until
}

// sawEnding keeps that a computer showed its end to somebody. The caller holds the desk's mutex.
func (desk *joins) sawEnding(id string, known *RobotComputer, shown *time.Time) {
	until := known.untilTime()
	if shown == nil || until.IsZero() || !shown.Equal(until) || desk.ends.seen[id].end.Equal(until) {
		return
	}
	if desk.ends.seen == nil {
		desk.ends.seen = map[string]seenEnd{}
	}
	desk.ends.seen[id] = seenEnd{end: until, at: time.Now()}
}

// askedForMore keeps that somebody at a computer asks for more time. It changes nothing by itself.
func (desk *joins) askedForMore(id string, known *RobotComputer, end *time.Time) {
	until := known.untilTime()
	if end == nil || until.IsZero() || !end.Equal(until) {
		return
	}
	if desk.ends.more == nil {
		desk.ends.more = map[string]time.Time{}
	}
	desk.ends.more[id] = until
}

// latestEnd is when the time of a computer ends whatever the robot does. The caller holds the desk's mutex.
func (desk *joins) latestEnd(id string, until time.Time) (latest time.Time, seen bool) {
	latest = until.Add(endUnseenGrace)
	shown := desk.ends.seen[id]
	if !shown.end.Equal(until) {
		return latest, false
	}
	from := until
	if shown.at.After(until) {
		from = shown.at
	}
	if soon := from.Add(endSeenGrace); soon.Before(latest) {
		latest = soon
	}
	return latest, true
}

// ending is what a computer's people are told of its end, or nil while it is far or the computer is not here. The caller
// holds the desk's mutex.
func (desk *joins) ending(id string, known *RobotComputer, now time.Time) *join.Ending {
	until := known.untilTime()
	if until.IsZero() || now.Add(endWarning).Before(until) || !desk.seen[id].here() {
		return nil
	}
	latest, seen := desk.latestEnd(id, until)
	ending := &join.Ending{At: until.UTC(), Latest: latest.UTC(), Over: !now.Before(until), Seen: seen,
		Asked: desk.ends.more[id].Equal(until)}
	clock := func(at time.Time) string { return at.Local().Format("15:04") }
	if ending.Over {
		ending.Text = fmt.Sprintf("Its time at the robot ended at %s. It keeps the robot until the robot is disabled, and at most "+
			"until %s. Somebody who may let computers in can give it one more hour.", clock(until), clock(latest))
	} else {
		ending.Text = fmt.Sprintf("It loses the robot at %s. If the robot is enabled then, it keeps it until the robot is "+
			"disabled, and at most until %s. Somebody who may let computers in can give it one more hour.", clock(until), clock(latest))
	}
	return ending
}

// robotDriving asks Galaxia whether the robot says that it is enabled. Not knowing is no answer: in normal mode this
// computer often has no address on the robot's network.
func (controller *Controller) robotDriving(ctx context.Context) (enabled, known bool) {
	if controller.joins.ends.enabled != nil {
		return controller.joins.ends.enabled(ctx)
	}
	if controller.Simulated {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var robot struct {
		Team    int   `json:"team"`
		Enabled *bool `json:"enabled"`
	}
	err := NewFms(controller.Profile.FmsAccess()).request(ctx, http.MethodGet, "/api/v1/robot", nil, &robot)
	if err != nil || robot.Enabled == nil || robot.Team != controller.Profile.RobotRadio.TeamNumber {
		return false, false
	}
	return *robot.Enabled, true
}

// endComputers takes off those whose time is over, and reports whether there was any.
func (controller *Controller) endComputers(ctx context.Context, now time.Time) bool {
	profile, desk := controller.Profile, &controller.joins
	due := false
	for _, known := range profile.NetworkRules().RobotComputers {
		until := known.untilTime()
		// A little before, so that a robot which stands still by then is known to.
		due = due || !until.IsZero() && !now.Add(2*endStill).Before(until)
	}
	enabled, told := false, false
	if due {
		enabled, told = controller.robotDriving(ctx)
	}
	network, _ := controller.robotNetwork()

	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	if !told || enabled {
		desk.ends.still = time.Time{}
	} else if desk.ends.still.IsZero() {
		desk.ends.still = now
	}
	still := !desk.ends.still.IsZero() && now.Sub(desk.ends.still) >= endStill

	networkMutex.Lock()
	defer networkMutex.Unlock()
	ended := false
	for id, known := range profile.Network.RobotComputers {
		if known == nil {
			delete(profile.Network.RobotComputers, id)
			ended = true
			continue
		}
		if !known.over(now) {
			continue
		}
		seen := desk.seen[id]
		latest, _ := desk.latestEnd(id, known.untilTime())
		// Without the robot's word, one that reaches the robot may be driving it.
		mayDrive := seen.here() && network != join.Closed && !still && (told || seen.hello.Robot)
		if mayDrive && now.Before(latest) {
			continue
		}
		log.Printf("The time of %s at the robot is over", known.Name)
		// It may ask again by itself: nobody said no to it.
		profile.Network.forget(id, false)
		delete(desk.ends.seen, id)
		delete(desk.ends.more, id)
		ended = true
	}
	return ended
}

// errNotLetIn is for a computer that lost the robot in the meantime.
var errNotLetIn = errors.New("this computer is not let in any more: let it in again")

// ExtendComputer gives a computer that was let in more hours at the robot, from its end or from now.
func (controller *Controller) ExtendComputer(id string, hours int) (said string, err error) {
	if hours < 1 || hours > MaxExtendHours {
		return "", fmt.Errorf("give it 1 to %d hours", MaxExtendHours)
	}
	profile, now := controller.Profile, time.Now()
	networkMutex.Lock()
	known := profile.Network.RobotComputers[id]
	if known == nil {
		networkMutex.Unlock()
		return "", errNotLetIn
	}
	until := known.untilTime()
	if until.IsZero() {
		networkMutex.Unlock()
		return "", fmt.Errorf("the time of %s does not end", known.Name)
	}
	if until.Before(now) {
		until = now
	}
	// Pressed again and again it does not become a computer without an end.
	until = until.Add(time.Duration(hours) * time.Hour)
	if until.Sub(now) > (MaxExtendHours+1)*time.Hour {
		networkMutex.Unlock()
		return "", fmt.Errorf("%s has the robot until %s already", known.Name, known.untilTime().Local().Format("January 2, 15:04"))
	}
	known.Until = until.UTC().Format(time.RFC3339)
	name := known.Name
	networkMutex.Unlock()
	said = name + ": keeps the robot until " + until.Local().Format("January 2, 15:04")
	log.Print(said)
	return said, profile.Save()
}

// EndComputerSoon ends the time of somebody's own computer shortly, with the warning, because their account may no longer
// have it. It is nobody's own from then on, so that whoever gives it longer decides that anew.
func (controller *Controller) EndComputerSoon(id string) (said string, err error) {
	profile, soon := controller.Profile, time.Now().Add(endWarning)
	networkMutex.Lock()
	known := profile.Network.RobotComputers[id]
	if known == nil {
		networkMutex.Unlock()
		return "", errNotLetIn
	}
	said = known.Name + ": was " + cmp.Or(known.OwnerName, known.Owner, "nobody") + "'s own, and loses the robot"
	if until := known.untilTime(); until.IsZero() || until.After(soon) {
		known.Until = soon.UTC().Format(time.RFC3339)
	}
	said += " at " + known.untilTime().Local().Format("January 2, 15:04")
	known.Owner, known.OwnerName = "", ""
	networkMutex.Unlock()
	log.Print(said)
	return said, profile.Save()
}

// endOf is when a computer's time ends as whoever lets it in chose, or "" for never.
func (answer ComputerAnswer) endOf(waiting *WaitingComputer) (string, error) {
	ends := answer.Ends
	switch {
	case !answer.Limited && waiting.Station:
		return "", nil
	case answer.Limited && ends == "" && waiting.Station:
		// Older pages and phones do not ask how long for one of these.
		ends = "week"
	case answer.Limited && ends == "":
		return "", errors.New("only an admin lets a computer in without an end: choose tonight or a week")
	case ends == "":
		return "", nil
	}
	end, err := EndTime(ends, time.Now())
	if err != nil {
		return "", err
	}
	return end.UTC().Format(time.RFC3339), nil
}
