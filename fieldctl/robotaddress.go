// "Reach the robot": this computer's own address on the robot's network, for Galaxia's Robot page, its recordings and
// the field devices on the robot's NetworkTables.
//
// In normal mode the robot is on the field's one network with an address of its own, 10.TE.AM.2, which this computer
// reaches only with an address there too. In FMS mode that same address is in the way: the team's network is behind the
// access point then, and this computer would look for the team's driver station and robot on the wrong side. So a press
// puts it on in normal mode only, and it goes by itself: as the first step of a change to a mode with Galaxia, when the
// field turns out to be in such a mode, when the team is another one, and when this app closes.
//
// Whether it is on is read from the adapter each time and never remembered, since the app can end without tidying up,
// and somebody can change addresses by hand. The addresses the button gives are told by their last number.

package fieldctl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The last numbers of the addresses the button gives, the first that nobody has. The radios give out 20 to 219 and
// Galaxia Join has 220 to 249.
const (
	firstOwnRobotHost = 250
	lastOwnRobotHost  = 253
)

// robotAddressEvery is how often the adapter is looked at.
const robotAddressEvery = 5 * time.Second

// RobotAddressView is how this computer stands on the robot's network.
type RobotAddressView struct {
	Team int `json:"team"`
	// The adapter has an address there: the one the button gave, or one that somebody typed (ByHand).
	On      bool   `json:"on"`
	Address string `json:"address"`
	ByHand  bool   `json:"byHand"`
	// With an address: the robot takes connections.
	Answers bool `json:"answers"`
	// "on" or "off" while that is being done.
	Busy string `json:"busy"`
	// Why it cannot be put on now, and what went wrong.
	Why     string `json:"why"`
	Problem string `json:"problem"`
}

// robotAddressState guards the button. door lets one change of the address through at a time; the rest is guarded by
// mutex.
type robotAddressState struct {
	door    sync.Mutex
	mutex   sync.Mutex
	busy    string
	cancel  context.CancelFunc
	problem string
	answers bool
	closed  bool
}

// isRobotMode says whether the robot is on the field's own network in a mode.
func isRobotMode(mode *ModeConfig) bool {
	return mode != nil && mode.Radio.TeamAccessPoint != nil && mode.Fms != "start"
}

// robotAddressTeam is the team whose robot this computer may have an address for now, or why it may not.
func (controller *Controller) robotAddressTeam() (int, error) {
	team := controller.Profile.RobotRadio.TeamNumber
	controller.mutex.Lock()
	mode, checked, match := controller.Profile.Modes[controller.state.Mode], controller.state.Checked, controller.matchRunning
	changing := controller.state.Change != nil && controller.state.Change.State == "running"
	held, lastSwitchMode := controller.held, controller.lastSwitchMode
	modeId := controller.state.Mode
	controller.mutex.Unlock()
	switch {
	case held:
		return 0, errors.New("the field app is about to close for an update")
	case changing:
		return 0, errors.New("the field is changing mode")
	case team <= 0:
		return 0, errors.New("the team number is not set on the Radio tab")
	case mode == nil || time.Since(checked) > robotModeAge:
		return 0, errors.New("the field's mode is not known, because its radio does not answer")
	case !isRobotMode(mode):
		return 0, errors.New("this is for normal mode. In this mode the robot's network is behind the field radio")
	case switchBehind(controller.Profile, modeId, lastSwitchMode):
		return 0, errors.New("the switch is still set for another mode than the field's radio: choose normal mode again")
	case match:
		return 0, errors.New("a match is running in Galaxia: wait for it to end")
	case controller.Hardware.Forwarding():
		return 0, errors.New("Windows is set to pass traffic between this computer's networks (IPEnableRouter), " +
			"which would join them; set it to 0 and restart the computer")
	}
	return team, nil
}

// configured says whether a mode gives this computer the address itself.
func (address AddressMode) configured(ip string) bool {
	return address.Kind == "static" && (address.Ip == ip || slices.ContainsFunc(address.Extra, func(extra string) bool {
		own, _, _ := SplitAddress(extra)
		return own == ip
	}))
}

// robotNetworkAddresses is this computer's addresses on the robot's network: those the button gave, for any team, and
// those somebody typed for the team of now. The one of the way for signed-in devices (robotrelay.go) is that one's to
// keep, and Windows never uses it for anything else.
func (controller *Controller) robotNetworkAddresses() (given, byHand []string) {
	profile := controller.Profile
	have, _ := controller.Hardware.AdapterAddresses(profile.Adapter)
	team := profile.RobotRadio.TeamNumber
	relays := ""
	if settings := controller.Access.settings(); settings.On && settings.Robot && team > 0 {
		relays = robotAddress(team, settings.ownHost())
	}
	for _, address := range have {
		text, _, _ := strings.Cut(address, "/")
		ip := net.ParseIP(text).To4()
		if ip == nil || ip[0] != 10 || text == relays {
			continue
		}
		configured, fieldNetwork := false, false
		for _, mode := range profile.Modes {
			if mode == nil {
				continue
			}
			configured = configured || mode.Address.configured(text)
			// A field may have another network than 10.0.100.x, and its own addresses there are not the robot's.
			if sameNetwork24(mode.Address.Ip, text) {
				fieldNetwork = true
			}
		}
		ours := team > 0 && int(ip[1]) == team/100 && int(ip[2]) == team%100
		switch {
		case !configured && !fieldNetwork && ip[3] >= firstOwnRobotHost && ip[3] <= lastOwnRobotHost &&
			(ours || strings.HasSuffix(address, "/24")):
			given = append(given, text)
		case ours && !fieldNetwork:
			byHand = append(byHand, text)
		}
	}
	return given, byHand
}

// robotDoors is this computer's addresses on the robot's network, those it may take included. Nothing has to come in
// there: Galaxia goes out to the robot. A computer that is kept out by its address on the field's network has another one
// there, so nobody is let in to Galaxia or this app through them.
func (controller *Controller) robotDoors() []string {
	profile := controller.Profile
	team := profile.RobotRadio.TeamNumber
	if team <= 0 {
		return nil
	}
	given, byHand := controller.robotNetworkAddresses()
	doors := append(given, byHand...)
	for host := firstOwnRobotHost; host <= lastOwnRobotHost; host++ {
		doors = append(doors, robotAddress(team, host))
	}
	if settings := controller.Access.settings(); settings.On && settings.Robot {
		doors = append(doors, robotAddress(team, settings.ownHost()))
	}
	// A field whose own network is the team's is reached there.
	doors = slices.DeleteFunc(doors, func(door string) bool {
		for _, mode := range profile.Modes {
			if mode != nil && mode.Address.Ip != "" && sameNetwork24(mode.Address.Ip, door) {
				return true
			}
		}
		return false
	})
	slices.Sort(doors)
	return slices.Compact(doors)
}

func sameNetwork24(one, other string) bool {
	a, b := net.ParseIP(one).To4(), net.ParseIP(other).To4()
	return a != nil && b != nil && [3]byte(a[:3]) == [3]byte(b[:3])
}

// IsRobotDoor says whether an address this app was reached at is one of those.
func (controller *Controller) IsRobotDoor(ip string) bool {
	team := controller.Profile.RobotRadio.TeamNumber
	return team > 0 && sameNetwork24(ip, robotAddress(team, 0)) && slices.Contains(controller.robotDoors(), ip)
}

// RobotAddress is how this computer stands on the robot's network now.
func (controller *Controller) RobotAddress() RobotAddressView {
	given, byHand := controller.robotNetworkAddresses()
	team := controller.Profile.RobotRadio.TeamNumber
	view := RobotAddressView{Team: team}
	// One that somebody typed does the same, and the button's own is named first.
	for _, address := range append(given, byHand...) {
		if team > 0 && strings.HasPrefix(address, strings.TrimSuffix(robotAddress(team, 0), "0")) {
			view.On, view.Address, view.ByHand = true, address, slices.Contains(byHand, address)
			break
		}
	}
	if _, err := controller.robotAddressTeam(); err != nil && !view.On {
		view.Why = capitalize(err.Error()) + "."
	}
	state := &controller.robotAddress
	state.mutex.Lock()
	defer state.mutex.Unlock()
	view.Busy, view.Problem, view.Answers = state.busy, state.problem, view.On && state.answers
	return view
}

func (controller *Controller) showRobotAddress() RobotAddressView {
	view := controller.RobotAddress()
	controller.mutex.Lock()
	same := controller.state.RobotAddress != nil && *controller.state.RobotAddress == view
	controller.mutex.Unlock()
	if !same {
		controller.update(func(state *FieldState) { state.RobotAddress = &view })
	}
	return view
}

func (state *robotAddressState) set(change func()) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	change()
}

// SetRobotAddress does what the button says.
func (controller *Controller) SetRobotAddress(ctx context.Context, on bool) (RobotAddressView, error) {
	var err error
	if on {
		err = controller.takeRobotAddress(ctx)
	} else {
		err = controller.leaveRobotNetwork(ctx, true)
	}
	if err == nil {
		controller.tryRobotAddress(ctx)
	}
	have, _ := controller.Hardware.AdapterAddresses(controller.Profile.Adapter)
	controller.update(func(state *FieldState) { state.Computer.Addresses = have })
	return controller.showRobotAddress(), err
}

func (controller *Controller) takeRobotAddress(ctx context.Context) error {
	if _, err := controller.robotAddressTeam(); err != nil {
		return err
	}
	state := &controller.robotAddress
	if !state.door.TryLock() {
		return errors.New("this computer's address is being changed already")
	}
	defer state.door.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var closed bool
	state.set(func() {
		closed = state.closed
		state.busy, state.cancel, state.problem, state.answers = "on", cancel, "", false
	})
	defer state.set(func() { state.busy, state.cancel = "", nil })
	// A change of the mode that began since then sees this one, cancels it and waits for the door. One that began before
	// is seen here.
	team, err := controller.robotAddressTeam()
	if err != nil || closed {
		return cmp.Or(err, errors.New("the field app is closing"))
	}
	controller.showRobotAddress()
	adapter := controller.Profile.Adapter
	if view := controller.RobotAddress(); view.On {
		return nil
	}
	for host := firstOwnRobotHost; host <= lastOwnRobotHost && ctx.Err() == nil; host++ {
		ip := robotAddress(team, host)
		err = controller.Hardware.TakeRobotAddress(adapter, ip)
		if errors.Is(err, join.ErrTaken) {
			log.Printf("Reach the robot: another computer has %s", ip)
			continue
		}
		if err != nil {
			return fmt.Errorf("this computer did not take the address %s: %w", ip, err)
		}
		// The mode may have begun to change while Windows took the address.
		if _, err = controller.robotAddressTeam(); err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return errors.Join(err, controller.Hardware.DropRobotAddress(context.WithoutCancel(ctx), adapter, ip, false))
		}
		log.Printf("Reach the robot: this computer has %s now", ip)
		return nil
	}
	return cmp.Or(ctx.Err(), fmt.Errorf("other computers have all the addresses kept for this one, %s to %d",
		robotAddress(team, firstOwnRobotHost), lastOwnRobotHost))
}

// leaveRobotNetwork takes off the addresses the button gave, and with byHand, for when a person asked, those that
// somebody typed, for good. It ends a
// press on the button that is under way and waits for it, and goes on when ctx is cancelled: an address left behind
// does harm.
func (controller *Controller) leaveRobotNetwork(ctx context.Context, byHand bool) error {
	state := &controller.robotAddress
	state.set(func() {
		if state.cancel != nil {
			state.cancel()
		}
	})
	state.door.Lock()
	defer state.door.Unlock()
	remove, typed := controller.robotNetworkAddresses()
	if byHand {
		remove = append(remove, typed...)
	}
	if len(remove) == 0 {
		state.set(func() { state.problem = "" })
		return nil
	}
	state.set(func() { state.busy, state.answers = "off", false })
	controller.showRobotAddress()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var failed error
	for _, ip := range remove {
		if err := controller.Hardware.DropRobotAddress(ctx, controller.Profile.Adapter, ip, byHand); err != nil {
			failed = fmt.Errorf("this computer still has the address %s on the robot's network, which does not work with "+
				"FMS mode: restart this computer (%w)", ip, err)
			continue
		}
		log.Printf("Reach the robot: took %s off", ip)
	}
	state.set(func() {
		state.busy, state.problem = "", ""
		if failed != nil {
			state.problem = capitalize(failed.Error()) + "."
		}
	})
	controller.showRobotAddress()
	return failed
}

// tryRobotAddress looks whether the robot answers.
func (controller *Controller) tryRobotAddress(ctx context.Context) {
	view := controller.RobotAddress()
	answers := false
	if view.On {
		for _, port := range []int{5810, robotSshPort} {
			trying, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			answers = answers ||
				controller.Hardware.RobotAnswers(trying, view.Address, net.JoinHostPort(robotAddress(view.Team, 2), strconv.Itoa(port)))
			cancel()
		}
	}
	controller.robotAddress.set(func() { controller.robotAddress.answers = answers })
}

// keepRobotAddress takes the address off where it may not stay, and shows how things are.
func (controller *Controller) keepRobotAddress(ctx context.Context) {
	defer controller.showRobotAddress()
	controller.mutex.Lock()
	mode, checked := controller.Profile.Modes[controller.state.Mode], controller.state.Checked
	changing := controller.state.Change != nil && controller.state.Change.State == "running"
	controller.mutex.Unlock()
	if changing {
		return // Its own step does it.
	}
	given, _ := controller.robotNetworkAddresses()
	if len(given) == 0 {
		controller.tryRobotAddress(ctx)
		return
	}
	team := controller.Profile.RobotRadio.TeamNumber
	why := ""
	for _, ip := range given {
		switch {
		case mode != nil && time.Since(checked) <= robotModeAge && !isRobotMode(mode):
			why = "the field is in " + mode.Title
		case team <= 0 || !strings.HasPrefix(ip, strings.TrimSuffix(robotAddress(team, 0), "0")):
			why = "it is another team's"
		case controller.Hardware.RobotAddressLost(controller.Profile.Adapter, ip):
			why = "another computer has " + ip + " too"
		}
	}
	if why == "" {
		controller.tryRobotAddress(ctx)
		return
	}
	log.Printf("Reach the robot: leaving the robot's network, because %s", why)
	if err := controller.leaveRobotNetwork(ctx, false); err == nil && strings.HasPrefix(why, "another computer") {
		controller.robotAddress.set(func() {
			controller.robotAddress.problem = capitalize(why) + ". Press Reach the robot again for another address."
		})
	}
}

func (controller *Controller) watchRobotAddress(ctx context.Context) {
	for {
		controller.keepRobotAddress(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(robotAddressEvery):
		}
	}
}

// Close puts back what this app changed on this computer for as long as it runs. Nothing is put on afterwards.
func (controller *Controller) Close() {
	controller.robotAddress.set(func() { controller.robotAddress.closed = true })
	if err := controller.leaveRobotNetwork(context.Background(), false); err != nil {
		log.Printf("Reach the robot: %v", err)
	}
	controller.Access.Close()
}

// leaveRobotStep is the first step of a change to a mode where the robot's network is behind the access point. The
// change stops here, with nothing touched, when the address stays.
func (controller *Controller) leaveRobotStep() *Step {
	return &Step{
		Id: "robot-address", Title: "Leave the robot's network",
		Detail: "This computer gives back its own address there, which Reach the robot gave it",
		run: func(ctx context.Context, step *Step) error {
			given, byHand := controller.robotNetworkAddresses()
			if err := controller.leaveRobotNetwork(ctx, true); err != nil {
				return err
			}
			if len(given)+len(byHand) == 0 {
				return errSkip
			}
			controller.log(step, "Took %s off.", strings.Join(append(given, byHand...), " and "))
			return nil
		},
	}
}

// robotAddressProblem is an address on the robot's network in a mode where it does harm. One the button gave goes by
// itself, so this is one that somebody typed, or that Windows did not take off.
func robotAddressProblem(left []string, mode *ModeConfig) *Problem {
	if len(left) == 0 || mode == nil || isRobotMode(mode) {
		return nil
	}
	return &Problem{
		Id: "robot-address", Level: ProblemBad, Title: "This computer is still on the robot's network",
		Detail: fmt.Sprintf("It has %s. In %s it looks for that team's driver station and robot in the wrong place "+
			"with it.", strings.Join(left, " and "), mode.Title),
		fix: "robot-address", FixLabel: "Take it off",
	}
}
