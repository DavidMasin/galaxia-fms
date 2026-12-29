// The robot's own list of devices (robotaccess.go) in what every device reaches (accessoverview.go), so that Galaxia's
// page Who can reach what shows it and changes it.
//
// The list is on the robot, and asking takes seconds over SSH, or longer when the robot is off. So the page gets the
// answer of the last time, and the robot is asked again meanwhile, while somebody looks (LookAtRobot). It is only asked
// where the list can be kept: in normal mode, and not while a match runs.

package fieldctl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"
)

const (
	// How old the robot's answer gets while somebody looks, and when it is too old to show.
	robotListFresh = 30 * time.Second
	robotListOld   = 5 * time.Minute
	robotListWait  = 40 * time.Second
	// robotListed is the choice that puts a device on the robot's list.
	robotListed = "listed"
	// robotNotKnown is what the Robot column says when nobody can tell.
	robotNotKnown = "Not known"
)

// RobotList is how the robot's list stands, for a page.
type RobotList struct {
	// closed (not now: the mode, a match), notAsked, asking, or as in RobotAccessView.
	State string `json:"state"`
	On    bool   `json:"on"`
	// The state in plain words.
	Text string `json:"text"`
	// What can be asked of the list now: prepare, on, off, look.
	Actions []string `json:"actions"`
	// When the robot said so, which is all this can be true of; or null.
	Checked *time.Time `json:"checked"`
}

// RobotListRequest changes the whole list, or asks the robot again.
type RobotListRequest struct {
	Action string `json:"action"`
	// Whoever asks knows that it leaves no computer to drive the robot from.
	Confirm bool `json:"confirm"`
}

// robotListState is the robot's last answer. Guarded by Controller.mutex.
type robotListState struct {
	view   *RobotAccessView
	at     time.Time
	asking bool
}

// RobotAccess changes who can reach the robot, if the request asks for a change, and says how it is afterwards; see
// robotAccess, which does it. What it learns is kept for the pages.
func (controller *Controller) RobotAccess(ctx context.Context, request RobotAccessRequest) (*RobotAccessView, error) {
	before := controller.Profile.RobotLoginSettings()
	removed := ""
	controller.mutex.Lock()
	if view := controller.robotList.view; view != nil && request.Action == "remove" && !request.own {
		for _, device := range view.Devices {
			if device.Name == request.Name {
				removed = device.Mac
			}
		}
	}
	controller.mutex.Unlock()
	view, err := controller.robotAccess(ctx, request)
	controller.mutex.Lock()
	switch {
	case err == nil:
		controller.robotList.view, controller.robotList.at = view, time.Now()
	case request.Action == "":
		controller.robotList.view = &RobotAccessView{Team: controller.Profile.RobotRadio.TeamNumber,
			State: "unreachable", Problem: capitalize(err.Error()) + "."}
		controller.robotList.at = time.Now()
	default:
		// How far a change that failed came is not known, so the next look asks the robot.
		controller.robotList.at = time.Time{}
	}
	controller.mutex.Unlock()
	if err == nil {
		controller.noteRobotList(view)
		controller.takenOffByHand(removed)
	}
	if controller.RobotLoginChanged != nil && controller.Profile.RobotLoginSettings() != before {
		controller.RobotLoginChanged()
	}
	return view, err
}

// robotListClosed says why the list is left alone now, or "". known says that what the robot said before still counts.
func (controller *Controller) robotListClosed() (why string, known bool) {
	controller.mutex.Lock()
	modeId, checked, match := controller.state.Mode, controller.state.Checked, controller.matchRunning
	changing := controller.state.Change != nil && controller.state.Change.State == "running"
	lastSwitchMode := controller.lastSwitchMode
	controller.mutex.Unlock()
	mode := controller.Profile.Modes[modeId]
	switch {
	case changing:
		return "The field is changing mode. The robot's list can be seen again after that.", false
	case mode == nil || time.Since(checked) > robotModeAge:
		return "The field's mode is not known, because its radio does not answer, so the robot is not asked who may " +
			"reach it.", false
	case mode.Radio.TeamAccessPoint == nil || mode.Fms == "start":
		return "The robot's list is for normal mode. In this mode every team has a network of its own.", false
	case switchBehind(controller.Profile, modeId, lastSwitchMode):
		return "The switch is still set for another mode than the field's radio, so what reaches the robot is not known. " +
			"Choose the field's mode again in the field app.", false
	case match:
		return "A match is running. The robot's list can be changed when it is over.", true
	}
	return "", true
}

// LookAtRobot asks the robot for its list when the last answer is getting old, and does not wait for it.
func (controller *Controller) LookAtRobot() {
	if closed, _ := controller.robotListClosed(); closed != "" {
		return
	}
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	list := &controller.robotList
	if list.asking || list.current(controller.Profile.RobotRadio.TeamNumber) != nil &&
		time.Since(list.at) < robotListFresh {
		return
	}
	list.asking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), robotListWait)
		defer cancel()
		// An error is kept as the answer.
		_, _ = controller.RobotAccess(ctx, RobotAccessRequest{})
		controller.mutex.Lock()
		controller.robotList.asking = false
		controller.mutex.Unlock()
	}()
}

// current is the robot's last answer while it is worth showing, or nil. The caller holds Controller.mutex.
func (list *robotListState) current(team int) *RobotAccessView {
	if list.view == nil || list.view.Team != team || time.Since(list.at) > robotListOld {
		return nil
	}
	return list.view
}

// robotListNow is the list as last heard, with the robot's own answer when it gave one. It asks nothing.
func (controller *Controller) robotListNow() (*RobotList, *RobotAccessView) {
	closed, known := controller.robotListClosed()
	if !known {
		return &RobotList{State: "closed", Text: closed, Actions: []string{}}, nil
	}
	controller.mutex.Lock()
	view := controller.robotList.current(controller.Profile.RobotRadio.TeamNumber)
	at, asking := controller.robotList.at, controller.robotList.asking
	controller.mutex.Unlock()
	result := describeRobotList(view)
	if view != nil {
		result.Checked = &at
	} else if asking {
		result = &RobotList{State: "asking", Text: "Asking the robot who may reach it.", Actions: []string{}}
	}
	if closed != "" {
		result.State, result.Text, result.Actions = "closed", closed, []string{}
	}
	if view != nil && view.State != "ready" {
		view = nil
	}
	return result, view
}

func describeRobotList(view *RobotAccessView) *RobotList {
	const atFieldComputer = " On the field's computer, open the field app, Network, Who can reach the robot."
	if view == nil {
		return &RobotList{State: "notAsked", Text: "The robot was not asked lately who may reach it.",
			Actions: []string{"look"}}
	}
	list := &RobotList{State: view.State, On: view.On, Actions: []string{"look"}}
	switch view.State {
	case "team":
		list.Text = "The field does not know which robot is yours. Set your team number in the field app, on the Radio tab."
	case "login":
		list.Text = "The robot did not take the password the field has for it." + atFieldComputer
	case "hostkey":
		list.Text = "Another robot has your robot's address, or its SD card was written again. Nothing is changed until " +
			"you say which." + atFieldComputer
	case "prepare":
		list.Text = "The robot needs the small program that keeps its list, or a newer one. Setting it up blocks nobody."
		list.Actions = []string{"prepare", "look"}
	case "ready":
		switch {
		case view.On:
			list.Text = "The list is on: only the devices on it reach the robot."
			list.Actions = []string{"off", "look"}
		case view.Problem != "":
			list.Text = view.Problem
			list.Actions = []string{"on", "off", "look"}
		default:
			list.Text = "The list is off: every device on the field's network can reach the robot."
			list.Actions = []string{"on", "look"}
		}
		if view.Blocked != "" && !view.On {
			list.Text += " It cannot be switched on now. " + view.Blocked
			list.Actions = slices.DeleteFunc(list.Actions, func(action string) bool { return action == "on" })
		}
	default:
		list.Text = "The robot does not answer, so nobody can see or change its list now. Is it switched on? A list that " +
			"was on stays on."
	}
	return list
}

// robotOnlyNodes are the devices that only the robot knows: on its list and not on the map, or heard by it alone.
func (controller *Controller) robotOnlyNodes(view *RobotAccessView, seen map[string]bool) []MapNode {
	if view == nil {
		return nil
	}
	own := controller.Hardware.OwnMacs()
	var nodes []MapNode
	add := func(device RobotDevice, name string, online bool) {
		if device.Mac != "" && !device.This && !seen[device.Mac] && !slices.Contains(own, device.Mac) {
			nodes = append(nodes, MapNode{Kind: "computer", Mac: device.Mac, Ip: device.Ip, Vendor: Vendor(device.Mac),
				Name: name, Online: online})
		}
	}
	for _, device := range view.Devices {
		add(device, device.Name, false)
	}
	for _, device := range view.Nearby {
		// The ones with a name were on the map when the robot was asked, and are gone from it now.
		if device.Name == "" {
			add(device, "A device the robot hears", true)
		}
	}
	return nodes
}

// joinRobotList puts the robot's list in the Robot column.
func (controller *Controller) joinRobotList(overview *AccessOverview, list *RobotList, view *RobotAccessView) {
	overview.Robot = list
	if _, known := controller.robotListClosed(); !known {
		return
	}
	if view != nil && list.State == "ready" {
		overview.Things = slices.Clone(overview.Things)
		for i := range overview.Things {
			if overview.Things[i].Id == ReachRobot {
				overview.Things[i].Choices = []AccessChoice{
					{Value: "", Name: "Not on its list", Closes: view.On}, {Value: robotListed, Name: "On its list"}}
			}
		}
	}
	_, gateErr := controller.Access.relay.gate()
	for i := range overview.Devices {
		device := &overview.Devices[i]
		for j := range device.Reach {
			// What the mode itself keeps apart needs no list.
			if reach := &device.Reach[j]; reach.Thing == ReachRobot && reach.Level != LevelNo {
				robotListReach(reach, device.Mac, list, view, gateErr == nil)
			}
		}
	}
}

func robotListReach(reach *Reach, mac string, list *RobotList, view *RobotAccessView, mayAsk bool) {
	if view == nil {
		if reach.Level == LevelOpen {
			reach.Text, reach.Limit = robotNotKnown, list.Text
		}
		return
	}
	if slices.ContainsFunc(view.Devices, func(device RobotDevice) bool { return device.Mac == mac }) {
		reach.Choice = robotListed
	}
	switch {
	case !view.On:
		if reach.Level == LevelOpen {
			reach.Limit = "The robot's list is off, so every device on the field's network can reach the robot."
			if reach.Choice != "" {
				reach.Text = "On its list, which is off"
			}
		}
	case reach.Choice != "":
		reach.Level, reach.Text = LevelYes, "On its list"
		reach.Limit = "The robot knows it only by its MAC address, which another device can copy."
		if madeUpMac(mac) {
			reach.Limit += " This one is a private Wi-Fi address, which may change: turn that off on the device for " +
				"this Wi-Fi."
		}
	case reach.Level == LevelYes:
		// Somebody signed in on it, and comes in through the field's computer, which is always on the list.
		reach.Limit = "Only through the field's computer, and never to drive. The robot's list keeps the rest out."
	case mayAsk:
		reach.Level, reach.Text = LevelAsks, "After signing in"
		reach.Limit = "Only through the field's computer, and never to drive. The robot's list keeps the rest out."
	default:
		reach.Level, reach.Text = LevelNo, "Kept out"
		reach.Limit = "It goes by MAC address: a device that copies one on the list gets in. A USB cable to the robot " +
			"always works."
	}
}

// onRobotList says whether the device is on the robot's list, on or off.
func (device *DeviceReach) onRobotList() bool {
	return slices.ContainsFunc(device.Reach, func(reach Reach) bool {
		return reach.Thing == ReachRobot && reach.Choice == robotListed
	})
}

// madeUpMac says whether a device made its MAC address up, as phones and new laptops do for each Wi-Fi.
func madeUpMac(mac string) bool {
	address, err := net.ParseMAC(mac)
	return err == nil && address[0]&2 != 0
}

// ForRobot says whether the change is about the robot's list. That one is ChangeRobotDevice's: it waits on the robot,
// so nothing else may be kept waiting for it.
func (change AccessChange) ForRobot() bool {
	_, asked := change.Things[ReachRobot]
	return asked
}

// readyRobotList reads the list from the robot, or says in plain words why it cannot be changed now.
func (controller *Controller) readyRobotList(ctx context.Context) (*RobotAccessView, error) {
	if closed, _ := controller.robotListClosed(); closed != "" {
		return nil, errors.New(closed)
	}
	view, err := controller.RobotAccess(ctx, RobotAccessRequest{})
	if err != nil {
		return nil, err
	}
	if view.State != "ready" {
		return nil, errors.New(describeRobotList(view).Text)
	}
	// Reading took a while: a match may have started meanwhile.
	if closed, _ := controller.robotListClosed(); closed != "" {
		return nil, errors.New(closed)
	}
	return view, nil
}

// nobodyLeftToDrive says who loses the robot when a list with nothing but the field's computer on it is switched on, or
// "" when there is another device on it.
func (controller *Controller) nobodyLeftToDrive(view *RobotAccessView) string {
	own := controller.Hardware.OwnMacs()
	if slices.ContainsFunc(view.Devices, func(device RobotDevice) bool {
		return !device.This && !slices.Contains(own, device.Mac)
	}) {
		return ""
	}
	var names []string
	for _, device := range view.Nearby {
		name := cmp.Or(device.Name, "a device")
		if device.Ip != "" {
			name += " (" + device.Ip + ")"
		}
		names = append(names, name)
	}
	losing := "Every other device loses it at once, also while it drives."
	if len(names) > 0 {
		losing = "These lose it at once, also while they drive: " + strings.Join(names, ", ") + "."
	}
	return "nothing but the field's own computer is on the robot's list, so no computer could drive the robot. " +
		losing + " Put the computers that drive on the list first, or confirm"
}

// ChangeRobotDevice puts one device on the robot's list or takes it off. The field's own computer stays on it.
func (controller *Controller) ChangeRobotDevice(ctx context.Context, mac string, change AccessChange) (*AccessOverview,
	string, error) {
	mac = NormalizeMac(mac)
	wanted := change.Things[ReachRobot]
	switch {
	case mac == "":
		return nil, "", errors.New("that is not a MAC address")
	case wanted != "" && wanted != robotListed:
		return nil, "", fmt.Errorf("Robot: %q cannot be chosen", wanted)
	case len(change.Things) != 1 || change.Name != nil || change.ComputersFrom != nil || change.Preset != "" ||
		change.SkipsSignIn != nil || change.EndsAt != nil || change.SignOut:
		return nil, "", errors.New("the robot's list is changed by itself, with nothing else in the same change")
	case slices.Contains(controller.Hardware.OwnMacs(), mac):
		return nil, "", errors.New("the field's own computer always reaches the robot: the list is changed through it")
	}
	networkMap := controller.recentMap(ctx)
	name := ""
	for i := range networkMap.Nodes {
		if node := &networkMap.Nodes[i]; node.Mac == mac {
			if fixedKind(node.Kind) != "" {
				return nil, "", errors.New("this is part of the field: nothing is chosen about it here")
			}
			name = node.Name
		}
	}
	if rule := controller.Profile.NetworkRules().Devices[mac]; rule != nil {
		name = cmp.Or(rule.Name, name)
	}
	view, err := controller.readyRobotList(ctx)
	if err != nil {
		return nil, "", err
	}
	at := slices.IndexFunc(view.Devices, func(device RobotDevice) bool { return device.Mac == mac })
	said := "nothing new"
	switch {
	case wanted == robotListed && at < 0:
		said = "put on the robot's list"
		// The robot takes only English letters and digits, and a name in another script may leave nothing.
		request := RobotAccessRequest{Action: "add", Mac: mac, Name: cmp.Or(robotDeviceNameFrom(name),
			"Device-"+strings.ReplaceAll(mac[len(mac)-5:], ":", ""))}
		_, err = controller.RobotAccess(ctx, request)
	case wanted == "" && at >= 0:
		said = "taken off the robot's list"
		name = cmp.Or(name, view.Devices[at].Name)
		if view.On && !change.Confirm {
			return nil, "", fmt.Errorf("%s loses the robot at once, also while it drives. Confirm to take it off the "+
				"robot's list", name)
		}
		_, err = controller.RobotAccess(ctx, RobotAccessRequest{Action: "remove", Name: view.Devices[at].Name})
	}
	if err != nil {
		return nil, "", err
	}
	return controller.AccessOverview(ctx), cmp.Or(name, "A device") + " (" + mac + "): " + said, nil
}

// ChangeRobotList sets the robot up for its list, switches the list on or off, or asks the robot again.
func (controller *Controller) ChangeRobotList(ctx context.Context, request RobotListRequest) (*AccessOverview, string,
	error) {
	said, known := map[string]string{"prepare": "set up", "on": "switched on", "off": "switched off",
		"look": "read"}[request.Action]
	if !known {
		return nil, "", fmt.Errorf("the robot's list knows no %q", request.Action)
	}
	if closed, _ := controller.robotListClosed(); closed != "" {
		return nil, "", errors.New(closed)
	}
	var err error
	switch request.Action {
	case "look":
		_, err = controller.RobotAccess(ctx, RobotAccessRequest{})
	case "prepare":
		var view *RobotAccessView
		if view, err = controller.RobotAccess(ctx, RobotAccessRequest{Action: "prepare"}); err == nil &&
			view.State != "ready" {
			err = errors.New(describeRobotList(view).Text)
		}
	default:
		var view *RobotAccessView
		if view, err = controller.readyRobotList(ctx); err == nil {
			if request.Action == "on" && !view.On && !request.Confirm {
				if losing := controller.nobodyLeftToDrive(view); losing != "" {
					return nil, "", errors.New(losing)
				}
			}
			_, err = controller.RobotAccess(ctx, RobotAccessRequest{Action: request.Action})
		}
	}
	if err != nil {
		return nil, "", err
	}
	return controller.AccessOverview(ctx), "The robot's list: " + said, nil
}
