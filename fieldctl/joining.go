// Computers that come to work on the robot (package join): a programmer's laptop runs galaxia-join, which asks here to be
// let in, with a key of its own. A person says yes once. What the yes gives is the robot, all of it: whoever has an
// address on its network can put code on it and can drive it.
//
// Letting one in does two things, and undoes both when it is taken off or its time ends:
//   - It gets an address on the robot's network, 10.TE.AM.220 to 249, always the same one and never one that somebody else
//     has. Its program takes it in normal mode only, while it is on the field's network.
//   - It is put on the robot's own list, once the robot can be asked: in normal mode, outside a match. The list is
//     what holds others back when it is on. It is never switched on or off from here, and no line comes off it that did not
//     get on it from here.
//
// A computer is known by its key, so it stays let in on Wi-Fi and on a cable, and its line on the list follows it. The key
// says nothing in Galaxia, and does not change the field: that is the driver station app's own key (driverstations.go).
// A computer with that app asks with both, and one yes answers both.

package fieldctl

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	// WantsRobot and WantsFieldMode are what a waiting computer gets with the yes.
	WantsRobot     = "robot"
	WantsFieldMode = "field_mode"

	// Stands for an adapter in robotAddressesInUse.
	fieldsOwn = "the field's"

	maxRobotComputers = 200
	maxSentAway       = 200
	// How many may wait from one address, and in all: with a full share from every address of the field's network there is
	// still room, so that one computer that asks under many names leaves nobody without a place. A page shows the first few.
	maxWaitingFromOne = 8
	maxWaiting        = 256 * maxWaitingFromOne
	maxShown          = 12
	// How long a computer that was refused may not ask again.
	refusedFor = 10 * time.Minute
	// How often the robot is asked while there is something to do about its list, and after it did not answer.
	robotListTick  = 3 * time.Second
	robotListRetry = 30 * time.Second
)

// What a waiting computer gets, in the words of the page and the phone.
var wantsText = map[string]string{
	WantsRobot:     "put code on the robot and drive it",
	WantsFieldMode: "switch the field's mode",
}

// RobotComputer is a computer that was let in to the robot, by its key under NetworkSettings.RobotComputers.
type RobotComputer struct {
	Name string `yaml:"name" json:"name"`
	// The last number of its address on the robot's network; 0 until it needs one.
	Host int `yaml:"host,omitempty" json:"host"`
	// When it ends by itself, as 2027-01-31T18:00:00Z; empty for never.
	Until string `yaml:"until,omitempty" json:"until"`
	// It has the driver station app. It has no end when an admin let it in.
	Station bool `yaml:"station,omitempty" json:"station"`
	// The adapter it was last here with, and those that were put on the robot's list from here.
	Mac    string `yaml:"mac,omitempty" json:"mac"`
	Listed string `yaml:"listed,omitempty" json:"listed"`
	// Whose own computer it is: the username and name of an account in Galaxia, or "".
	Owner     string `yaml:"owner,omitempty" json:"owner"`
	OwnerName string `yaml:"owner_name,omitempty" json:"ownerName"`
}

func (computer *RobotComputer) over(now time.Time) bool {
	until := computer.untilTime()
	return !until.IsZero() && !now.Before(until)
}

// WaitingComputer is one that waits for a yes, after its code was compared with the one on its own screen.
type WaitingComputer struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Code    string `json:"code"`
	// What the yes gives, and the same in a sentence.
	Wants []string  `json:"wants"`
	Text  string    `json:"text"`
	Since time.Time `json:"since"`
	// Another one waits under the same name.
	SameName bool `json:"sameName"`
	// Another one waits with the same code, which does not happen by itself: neither is let in.
	SameCode bool `json:"sameCode"`
	// It drives, so an admin lets it in without an end.
	Station bool `json:"station"`

	// The key of its galaxia-join, when that asks too.
	join string
}

// ComputerAtRobot is one that was let in.
type ComputerAtRobot struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Here bool   `json:"here"`
	// It said a moment ago that the robot answers it.
	Robot        bool   `json:"robot"`
	Address      string `json:"address"`
	RobotAddress string `json:"robotAddress"`
	// join.ListOn, ListOff or ListWaiting, or "" when nobody knows.
	List    string  `json:"list"`
	Until   *string `json:"until"`
	Station bool    `json:"station"`
	// How it stands, in words.
	State string `json:"state"`
	// Whose own it is, or "".
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	// Its time ends soon or is over; see computerends.go.
	Ending *join.Ending `json:"ending"`
}

// RobotComputers is all of them.
type RobotComputers struct {
	Waiting []WaitingComputer `json:"waiting"`
	// How many more wait than Waiting shows: those are found by the code on their own screen.
	More      int               `json:"more"`
	Computers []ComputerAtRobot `json:"computers"`
	// The page a new computer opens, and the sum of the program it gets there; "" when this app does not have it.
	Page string `json:"page"`
	Sum  string `json:"sum"`
	// The same page by its short name, or "" while that does not answer.
	Short string `json:"short"`
	// The programs for every kind of computer.
	Programs []JoinProgram `json:"programs"`
	// An address on the robot's network that nobody has, for a computer set up by hand; "" without a team number.
	Free      string `json:"free"`
	Simulated bool   `json:"simulated"`
}

// ComputerAnswer is a person's answer to a computer.
type ComputerAnswer struct {
	LetIn bool `json:"letIn"`
	// The code the person saw, and what they were told it gives: another one is not let in. Without Wants it is the robot.
	Code  string   `json:"code"`
	Wants []string `json:"wants"`
	// "tonight", "week", a time, or "" for until it is taken off; see EndTime.
	Ends string `json:"ends"`
	// Whose own computer it is, or "".
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	// Whoever says yes is no admin, so it has to end some time.
	Limited bool `json:"limited"`
	// Whoever asks knows that it takes the robot from a computer that may be driving.
	Confirm bool `json:"confirm"`
}

// Given is what the person was told the yes gives.
func (answer ComputerAnswer) Given() []string {
	if answer.Wants == nil {
		return []string{WantsRobot}
	}
	return answer.Wants
}

type seenJoin struct {
	key       ed25519.PublicKey
	hello     join.Hello
	address   string
	mac       string
	since, at time.Time
	count     int64
	refused   time.Time
}

func (seen *seenJoin) here() bool { return seen != nil && time.Since(seen.at) < guardQuiet }

// joins is the controller's part of it.
type joins struct {
	mutex   sync.Mutex
	session string
	seen    map[string]*seenJoin
	// The adapters that are on the robot's list, as it said itself since this app started.
	listed map[string]bool
	looked time.Time
	// No look at the robot before this.
	wait time.Time
	// See SetJoinPrograms.
	programs []JoinProgram
	// See computerends.go.
	ends computerEnds
}

// JoinProgram is Galaxia Join for one kind of computer, with its SHA-256 for people to compare.
type JoinProgram struct {
	System string `json:"system"`
	File   string `json:"file"`
	Sum    string `json:"sum"`
}

// SetJoinPrograms says which programs the page for new computers gives out. It comes before Run.
func (controller *Controller) SetJoinPrograms(programs []JoinProgram) {
	controller.joins.programs = programs
}

// JoinStart is where a new computer starts.
type JoinStart struct {
	Field string `json:"field"`
	Team  int    `json:"team"`
	// The address of the page, for a QR code, and its short name for typing, or "" while that does not answer.
	Page  string `json:"page"`
	Short string `json:"short"`
	// This computer has the program.
	Ready bool `json:"ready"`
	// Why nobody gets to the robot now, or "".
	Waits string `json:"waits"`
}

// JoinStart is where a new computer starts.
func (controller *Controller) JoinStart() JoinStart {
	own, _, _ := controller.Profile.fieldAddressing()
	start := JoinStart{Field: controller.Profile.FieldName, Team: controller.Profile.RobotRadio.TeamNumber,
		Page:  "http://" + net.JoinHostPort(own, strconv.Itoa(FieldAppPort)) + join.PagePath,
		Ready: len(controller.joins.programs) > 0, Waits: controller.WhyJoiningWaits()}
	if controller.shortName.answers() {
		start.Short = "http://" + JoinName
	}
	return start
}

// ErrJoinHello is a hello that cannot be taken.
var ErrJoinHello = errors.New("the hello does not read")

// SaysToJoin answers a computer that wants to work on the robot, at an address.
func (controller *Controller) SaysToJoin(signed guard.Signed, address string) (guard.Signed, error) {
	hello, err := join.OpenHello(signed)
	if err != nil {
		return guard.Signed{}, ErrJoinHello
	}
	id := guard.KeyId(hello.Key)
	key, err := controller.fieldPrivateKey()
	if err != nil {
		return guard.Signed{}, err
	}
	profile := controller.Profile
	mac := controller.Access.macOf(address)
	rules := profile.NetworkRules()
	known := rules.RobotComputers[id]
	inUse := controller.robotAddressesInUse()
	network, why := controller.robotNetwork()
	keptOut := controller.FieldAppAccess(address) == "blocked"

	desk := &controller.joins
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	if desk.seen == nil {
		desk.seen, desk.session = map[string]*seenJoin{}, rand.Text()
	}
	answer := join.Answer{Session: desk.session}
	seen := desk.seen[id]
	if seen != nil {
		answer.Count = seen.count
	}
	if hello.Session != desk.session || hello.Count <= answer.Count {
		// It may be an old one that somebody recorded, or the first, which only asks who is here: nothing is learned from it.
		return join.SignAnswer(key, hello, answer), nil
	}
	if hello.Leaving {
		// The session and the count above say that its own key signed this now, so nobody leaves for it.
		return join.SignAnswer(key, hello, join.Answer{State: join.Out, Session: desk.session, Count: hello.Count}),
			controller.computerLeaves(id)
	}
	if keptOut {
		if known != nil {
			// Somebody keeps the whole computer out on Who can reach what: that is a no to the robot too.
			networkMutex.Lock()
			profile.Network.forget(id, true)
			networkMutex.Unlock()
			if err = profile.Save(); err != nil {
				return guard.Signed{}, err
			}
			log.Printf("%s was taken off the robot, because the field keeps it out", known.Name)
		}
		answer.State, answer.Why = join.Out, "Somebody at the field keeps this computer out."
		return join.SignAnswer(key, hello, answer), nil
	}
	if seen == nil {
		if known == nil && !desk.roomFor(address, rules) {
			return guard.Signed{}, errors.New("too many computers are asking to be let in: try again in a few minutes")
		}
		seen = &seenJoin{key: hello.Key, since: time.Now()}
		desk.seen[id] = seen
	}
	if !seen.here() {
		seen.since = time.Now()
	}
	hello.Name = guardName(hello.Name)
	// The robot's list goes by the adapter, so it has to be the one the computer itself says: a hello that somebody else
	// sends on does not put that one's adapter on the list.
	if NormalizeMac(hello.Mac) != mac {
		mac = ""
	}
	hello.Taken = hello.Taken[:min(len(hello.Taken), 64)]
	seen.hello, seen.address, seen.mac, seen.at, seen.count = hello, address, mac, time.Now(), hello.Count
	answer.Field, answer.Team = profile.FieldName, profile.RobotRadio.TeamNumber
	if known == nil {
		since := seen.since
		answer.State, answer.Since, answer.Asked = join.Asking, &since, whoSaysYes
		if slices.Contains(rules.RobotSentAway, id) {
			answer.State, answer.Since, answer.Asked = join.Out, nil, ""
			answer.Why = "Somebody at the field took this computer off."
			if left := refusedFor - time.Since(seen.refused); left > 0 {
				answer.Why = fmt.Sprintf("Somebody at the field said no. This computer can ask again in %d minutes.",
					int(left.Minutes())+1)
			} else if hello.Again {
				answer.State, answer.Why, seen.since = join.Asking, "", time.Now()
				answer.Since, answer.Asked = &seen.since, whoSaysYes
				if err = profile.sentAway(id, false); err != nil {
					return guard.Signed{}, err
				}
			}
		}
		return join.SignAnswer(key, hello, answer), nil
	}
	answer.State = join.In
	if known, err = controller.settleComputer(id, seen, inUse); err != nil {
		return guard.Signed{}, err
	}
	if answer.Team > 0 && known.Host > 0 {
		answer.Address = robotAddress(answer.Team, known.Host)
	}
	answer.Network, answer.Why = network, why
	answer.List = controller.listStand(mac)
	if until, err := time.Parse(time.RFC3339, known.Until); err == nil {
		answer.Until = &until
	}
	desk.sawEnding(id, known, hello.EndSeen)
	desk.askedForMore(id, known, hello.More)
	answer.Ending = desk.ending(id, known, time.Now())
	return join.SignAnswer(key, hello, answer), nil
}

// It goes to everybody who asks, so it names nobody.
const whoSaysYes = "Your request is on the field computer's screen, in Galaxia Field. Whoever may let computers in also has " +
	"it in Galaxia, under Who can reach what, and in the phone app."

// computerLeaves forgets a computer whose own person took the program off. The caller holds the desk's mutex.
func (controller *Controller) computerLeaves(id string) error {
	delete(controller.joins.seen, id)
	networkMutex.Lock()
	known := controller.Profile.Network.RobotComputers[id]
	controller.Profile.Network.forget(id, false)
	networkMutex.Unlock()
	if known == nil {
		return nil
	}
	controller.joins.wait = time.Time{}
	log.Printf("%s took itself off the robot", known.Name)
	return controller.Profile.Save()
}

// fieldPrivateKey is this field's key.
func (controller *Controller) fieldPrivateKey() (ed25519.PrivateKey, error) {
	controller.guards.mutex.Lock()
	defer controller.guards.mutex.Unlock()
	return controller.guardKey()
}

// roomFor says whether one more may ask, and forgets those that stopped. The caller holds the mutex.
func (desk *joins) roomFor(address string, rules NetworkSettings) bool {
	asking, fromOne := 0, 0
	for id, seen := range desk.seen {
		switch {
		case rules.RobotComputers[id] != nil:
		case time.Since(seen.at) > 5*time.Minute && time.Since(seen.refused) > refusedFor:
			delete(desk.seen, id)
		default:
			asking++
			if seen.address == address {
				fromOne++
			}
		}
	}
	return asking < maxWaiting && fromOne < maxWaitingFromOne
}

// WhyJoiningWaits is why a computer cannot get to the robot now, whoever it is, or "".
func (controller *Controller) WhyJoiningWaits() string {
	if network, why := controller.robotNetwork(); network == join.Closed {
		return why
	}
	return ""
}

// robotNetwork says whether the robot's network is there for a computer on the field's, and if not why.
func (controller *Controller) robotNetwork() (state, why string) {
	controller.mutex.Lock()
	modeId, checked := controller.state.Mode, controller.state.Checked
	changing := controller.state.Change != nil && controller.state.Change.State == "running"
	lastSwitchMode := controller.lastSwitchMode
	controller.mutex.Unlock()
	profile := controller.Profile
	mode := profile.Modes[modeId]
	switch {
	case changing:
		return join.Closed, "The field is changing its mode. Wait until it is done."
	case mode == nil || time.Since(checked) > robotModeAge:
		return join.Unknown, "The field's radio does not answer now, so the robot may not either."
	case mode.Radio.TeamAccessPoint == nil || mode.Fms == "start":
		return join.Closed, "The field is in " + cmp.Or(mode.Title, "FMS mode") + ", where every team's robot has a network " +
			"of its own. Ask for normal mode, or put code on the robot over a cable."
	case switchBehind(profile, modeId, lastSwitchMode):
		return join.Unknown, "The field's switch is still set for another mode. Choose normal mode again in Galaxia Field."
	case profile.RobotRadio.TeamNumber <= 0:
		return join.Closed, "The field does not know your team number yet. Set it in Galaxia Field, on the Radio tab."
	}
	return join.Open, ""
}

// robotAddressesInUse are the last numbers on the robot's network that somebody has, as far as this app sees.
func (controller *Controller) robotAddressesInUse() map[int]string {
	team := controller.Profile.RobotRadio.TeamNumber
	inUse := map[int]string{}
	note := func(ip, mac string) {
		parsed := net.ParseIP(ip).To4()
		if parsed != nil && team > 0 && strings.HasPrefix(ip, strings.TrimSuffix(robotAddress(team, 0), "0")) {
			inUse[int(parsed[3])] = NormalizeMac(mac)
		}
	}
	controller.mutex.Lock()
	current, view := controller.network.current, controller.robotList.current(team)
	controller.mutex.Unlock()
	if current != nil {
		for _, node := range current.Nodes {
			note(node.Ip, node.Mac)
		}
	}
	if view != nil {
		for _, device := range append(slices.Clone(view.Devices), view.Nearby...) {
			note(device.Ip, device.Mac)
		}
	}
	settings := controller.Profile.AccessSettings()
	for _, host := range append([]int{settings.ownHost()}, settings.MoreHosts...) {
		inUse[host] = fieldsOwn
	}
	return inUse
}

// settleComputer keeps what is known of a computer that was let in up to date: its name, its adapter, and an address that
// nobody else has. The caller holds the desk's mutex, so that two computers never get the same one.
func (controller *Controller) settleComputer(id string, seen *seenJoin, inUse map[int]string) (*RobotComputer, error) {
	profile, desk := controller.Profile, &controller.joins
	networkMutex.Lock()
	known := profile.Network.RobotComputers[id]
	if known == nil {
		networkMutex.Unlock()
		return nil, errors.New("this computer was just taken off")
	}
	before := *known
	known.Mac = cmp.Or(seen.mac, known.Mac)
	taken := func(host int) bool {
		if slices.Contains(seen.hello.Taken, robotAddress(profile.RobotRadio.TeamNumber, host)) {
			return true
		}
		// One it has already stays: its program asks who has it before it takes it, and what is seen here may be old.
		owner, there := inUse[host]
		return there && (host != before.Host || owner == fieldsOwn) && (owner == "" || owner != known.Mac)
	}
	if known.Host < join.FirstHost || known.Host > join.LastHost || taken(known.Host) {
		known.Host = 0
		// One that is not here gives its address up when there is no other left.
		var spare *RobotComputer
		for host := join.FirstHost; host <= join.LastHost && known.Host == 0; host++ {
			var holder *RobotComputer
			holderHere := false
			for other, computer := range profile.Network.RobotComputers {
				if other != id && computer.Host == host {
					holder, holderHere = computer, desk.seen[other].here()
				}
			}
			switch {
			case taken(host):
			case holder == nil:
				known.Host = host
			case !holderHere && spare == nil:
				spare = holder
			}
		}
		if known.Host == 0 && spare != nil {
			known.Host, spare.Host = spare.Host, 0
		}
	}
	after := *known
	networkMutex.Unlock()
	if after != before {
		return &after, profile.Save()
	}
	return &after, nil
}

// listStand is how an adapter stands on the robot's own list. The caller holds the desk's mutex.
func (controller *Controller) listStand(mac string) string {
	controller.mutex.Lock()
	view := controller.robotList.current(controller.Profile.RobotRadio.TeamNumber)
	controller.mutex.Unlock()
	switch {
	case view != nil && view.State == "ready" && !view.On || view != nil && view.State == "prepare":
		return join.ListOff
	case mac != "" && controller.joins.listed[mac]:
		return join.ListOn
	}
	return join.ListWaiting
}

// linkedStation is the driver station app on the same computer as a galaxia-join, by both their words and the address
// they come from; or "".
func (controller *Controller) linkedStation(id string, seen *seenJoin) (key string, station *seenStation) {
	if key = seen.hello.Station; key == "" {
		return "", nil
	}
	other := controller.stations.seen[key]
	if other == nil || other.join != id || other.address != seen.address || time.Since(other.at) > stationQuiet {
		return "", nil
	}
	return key, other
}

// RobotComputers is who waits for a yes and who was let in. Of many that wait it has the first few.
func (controller *Controller) RobotComputers() (*RobotComputers, error) {
	return controller.FindRobotComputers("")
}

// FindRobotComputers is RobotComputers, but with a code it has of those that wait only the one whose screen shows it.
func (controller *Controller) FindRobotComputers(code string) (*RobotComputers, error) {
	view, err := controller.allRobotComputers()
	if err != nil {
		return nil, err
	}
	all := len(view.Waiting)
	if code = plainCode(code); code != "" {
		view.Waiting = slices.DeleteFunc(view.Waiting, func(waiting WaitingComputer) bool {
			return plainCode(waiting.Code) != code
		})
	}
	view.Waiting = view.Waiting[:min(len(view.Waiting), maxShown)]
	view.More = all - len(view.Waiting)
	return view, nil
}

// plainCode is a code as somebody may type it.
func plainCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
}

func (controller *Controller) allRobotComputers() (*RobotComputers, error) {
	field, err := controller.fieldKey()
	if err != nil {
		return nil, err
	}
	rules := controller.Profile.NetworkRules()
	start := controller.JoinStart()
	view := &RobotComputers{Waiting: []WaitingComputer{}, Computers: []ComputerAtRobot{}, Programs: []JoinProgram{}, Simulated: controller.Simulated}
	network, why := controller.robotNetwork()
	inUse := controller.robotAddressesInUse()
	desk := &controller.joins
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	if start.Ready {
		view.Page, view.Short, view.Programs = start.Page, start.Short, desk.programs
		if at := slices.IndexFunc(desk.programs, func(program JoinProgram) bool {
			return program.File == "galaxia-join.exe"
		}); at >= 0 {
			view.Sum = desk.programs[at].Sum
		}
	}
	controller.stations.mutex.Lock()
	defer controller.stations.mutex.Unlock()
	wait := func(key string, public ed25519.PublicKey, name, address string, since time.Time, station bool,
		joinKey string, wants ...string) {
		view.Waiting = append(view.Waiting, WaitingComputer{Key: key, Name: name, Address: address, Since: since,
			Code: guard.Code(public, field), Wants: wants, Text: describeWants(wants), Station: station, join: joinKey})
	}
	together := map[string]bool{} // Driver station apps that ask together with their computer.
	for id, seen := range desk.seen {
		if rules.RobotComputers[id] != nil || !seen.here() || slices.Contains(rules.RobotSentAway, id) {
			continue
		}
		key, station := controller.linkedStation(id, seen)
		if station != nil && rules.DriverStations[key] == nil {
			together[key] = true
			wait(key, station.key, station.name, seen.address, seen.since, true, id, WantsRobot, WantsFieldMode)
			continue
		}
		wait(id, seen.key, seen.hello.Name, seen.address, seen.since, station != nil, id, WantsRobot)
	}
	for id, seen := range controller.stations.seen {
		if rules.DriverStations[id] == nil && !together[id] && time.Since(seen.at) < stationQuiet &&
			time.Since(seen.refused) > refusedFor {
			wait(id, seen.key, seen.name, seen.address, seen.made, true, "", WantsFieldMode)
		}
	}
	markAlike(view.Waiting)
	given := map[int]bool{}
	for id, known := range rules.RobotComputers {
		given[known.Host] = true
		computer := ComputerAtRobot{Key: id, Name: known.Name, Station: known.Station, Owner: known.Owner,
			OwnerName: known.OwnerName, Ending: desk.ending(id, known, time.Now())}
		if known.Until != "" {
			computer.Until = &known.Until
		}
		if team := controller.Profile.RobotRadio.TeamNumber; team > 0 && known.Host > 0 {
			computer.RobotAddress = robotAddress(team, known.Host)
		}
		seen := desk.seen[id]
		if computer.Here = seen.here(); computer.Here {
			computer.Address, computer.Robot = seen.address, seen.hello.Robot && network != join.Closed
			computer.RobotAddress = cmp.Or(seen.hello.Address, computer.RobotAddress)
			computer.List = controller.listStand(seen.mac)
		}
		switch {
		case !computer.Here:
			computer.State = "not here now"
		case !seen.hello.Confirmed:
			computer.State = "somebody has to say on it that the code is the same"
		case computer.Robot:
			computer.State = "reaches the robot"
		case network == join.Closed:
			computer.State = "waits, because the robot's network is closed: " + strings.TrimSuffix(why, ".")
		case computer.List == join.ListWaiting:
			computer.State = "waits for the robot, to be put on its list"
		default:
			computer.State = "the robot does not answer it"
		}
		view.Computers = append(view.Computers, computer)
	}
	if team := controller.Profile.RobotRadio.TeamNumber; team > 0 {
		// From the end, since the others are given from the start.
		for host := join.LastHost; host >= join.FirstHost && view.Free == ""; host-- {
			if _, used := inUse[host]; !used && !given[host] {
				view.Free = robotAddress(team, host)
			}
		}
	}
	slices.SortFunc(view.Waiting, func(a, b WaitingComputer) int {
		return cmp.Or(a.Since.Compare(b.Since), strings.Compare(a.Key, b.Key))
	})
	// The first of every address before the second of any.
	place, before := map[string]int{}, map[string]int{}
	for _, waiting := range view.Waiting {
		place[waiting.Key] = before[waiting.Address]
		before[waiting.Address]++
	}
	slices.SortStableFunc(view.Waiting, func(a, b WaitingComputer) int { return cmp.Compare(place[a.Key], place[b.Key]) })
	slices.SortFunc(view.Computers, func(a, b ComputerAtRobot) int {
		return cmp.Or(-cmp.Compare(boolNumber(a.Here), boolNumber(b.Here)), strings.Compare(a.Name, b.Name),
			strings.Compare(a.Key, b.Key))
	})
	return view, nil
}

// markAlike says of those that wait which have a name or a code in common. A name that holds a code of the list is not
// shown: beside the computer's real code it would look like the one to compare.
func markAlike(all []WaitingComputer) {
	names, codes, plain := map[string]int{}, map[string]int{}, map[string]bool{}
	for _, waiting := range all {
		names[strings.ToLower(waiting.Name)]++
		codes[waiting.Code]++
		plain[plainCode(waiting.Code)] = true
	}
	for i := range all {
		if holdsCode(all[i].Name, plain) {
			all[i].Name = "Computer with a code for a name"
		}
		all[i].SameName, all[i].SameCode = names[strings.ToLower(all[i].Name)] > 1, codes[all[i].Code] > 1
	}
}

// holdsCode says whether a name has one of the codes in it, however it is written.
func holdsCode(name string, codes map[string]bool) bool {
	const length = 8 // Of a code (guard.Code).
	letters := strings.Map(func(r rune) rune {
		if r = unicode.ToUpper(r); r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, name)
	for at := 0; at+length <= len(letters); at++ {
		if codes[letters[at:at+length]] {
			return true
		}
	}
	return false
}

func boolNumber(value bool) int {
	if value {
		return 1
	}
	return 0
}

func describeWants(wants []string) string {
	words := make([]string, len(wants))
	for i, want := range wants {
		words[i] = wantsText[want]
	}
	return "It can then " + strings.Join(words, ", and ") + "."
}

// AnswerComputer does what a person said about a computer: lets one in that waits, sends it away, or takes one off that
// was let in.
func (controller *Controller) AnswerComputer(key string, answer ComputerAnswer) (said string, err error) {
	view, err := controller.allRobotComputers()
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(view.Waiting, func(waiting WaitingComputer) bool { return waiting.Key == key })
	if at < 0 {
		in := slices.IndexFunc(view.Computers, func(computer ComputerAtRobot) bool { return computer.Key == key })
		switch {
		case in < 0:
			return "", errors.New("this computer is not asking any more: see whether it is on and on the field's network")
		case answer.LetIn:
			return "", errors.New("this computer was let in already")
		case !answer.Confirm:
			return "", fmt.Errorf("%s loses the robot within seconds, also while it drives. "+
				"Confirm to take it off", view.Computers[in].Name)
		}
		return view.Computers[in].Name + ": taken off the robot", controller.takeOff(key)
	}
	waiting := view.Waiting[at]
	if !answer.LetIn {
		return waiting.Name + ": refused", controller.refuseComputer(waiting)
	}
	if err = mayAnswer(waiting, answer); err != nil {
		return "", err
	}
	until, err := answer.endOf(&waiting)
	if err != nil {
		return "", err
	}
	if slices.Contains(waiting.Wants, WantsFieldMode) {
		if err = controller.LetStationIn(key); err != nil {
			return "", err
		}
	}
	said = waiting.Name + ": let in to " + strings.Join(waiting.Wants, " and ")
	if slices.Contains(waiting.Wants, WantsRobot) {
		if err = controller.letComputerIn(waiting, until, answer); err != nil {
			return "", err
		}
		if until != "" {
			said += " until " + until
		}
		if answer.Owner != "" {
			said += ", as the own computer of " + answer.Owner
		}
	}
	return said, nil
}

// mayAnswer says why a yes does not count for a computer.
func mayAnswer(waiting WaitingComputer, answer ComputerAnswer) error {
	switch {
	case waiting.SameCode:
		return errors.New("two computers show the same code, which does not happen by itself: let neither in. Take " +
			"Galaxia Join off the one that you know, put it on again, and compare its new code")
	case !strings.EqualFold(strings.TrimSpace(answer.Code), waiting.Code):
		return errors.New("the code is another one than this computer's: look again at the code on its own screen")
	case !slices.Equal(answer.Given(), waiting.Wants):
		return errors.New("this computer asks for something else than a moment ago: look again")
	}
	return nil
}

func (controller *Controller) letComputerIn(waiting WaitingComputer, until string, answer ComputerAnswer) error {
	profile, desk, id := controller.Profile, &controller.joins, waiting.join
	inUse := controller.robotAddressesInUse()
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	seen := desk.seen[id]
	if !seen.here() {
		return errors.New("this computer is not asking any more: see whether it is on and on the field's network")
	}
	networkMutex.Lock()
	if len(profile.Network.RobotComputers) >= maxRobotComputers {
		networkMutex.Unlock()
		return fmt.Errorf("%d computers were let in already: take one off first", maxRobotComputers)
	}
	if profile.Network.RobotComputers == nil {
		profile.Network.RobotComputers = map[string]*RobotComputer{}
	}
	profile.Network.RobotComputers[id] = &RobotComputer{Name: seen.hello.Name, Until: until, Station: waiting.Station,
		Owner: answer.Owner, OwnerName: answer.OwnerName}
	networkMutex.Unlock()
	if _, err := controller.settleComputer(id, seen, inUse); err != nil {
		return err
	}
	desk.wait = time.Time{}
	log.Printf("%s was let in to the robot, from %s", seen.hello.Name, seen.address)
	return profile.Save()
}

func (controller *Controller) refuseComputer(waiting WaitingComputer) error {
	controller.stations.mutex.Lock()
	if seen := controller.stations.seen[waiting.Key]; seen != nil {
		seen.refused = time.Now()
	}
	controller.stations.mutex.Unlock()
	id := waiting.join
	if id == "" {
		return nil
	}
	desk := &controller.joins
	desk.mutex.Lock()
	if seen := desk.seen[id]; seen != nil {
		seen.refused = time.Now()
	}
	desk.mutex.Unlock()
	return controller.Profile.sentAway(id, true)
}

// sentAway keeps which computers do not ask by themselves any more: only when somebody at that computer wants it to.
func (profile *Profile) sentAway(id string, away bool) error {
	networkMutex.Lock()
	kept := slices.DeleteFunc(slices.Clone(profile.Network.RobotSentAway), func(other string) bool { return other == id })
	if away {
		kept = append(kept[max(0, len(kept)-maxSentAway+1):], id)
	}
	profile.Network.RobotSentAway = kept
	networkMutex.Unlock()
	return profile.Save()
}

// forget takes a computer out of the list, and leaves its lines for the robot's list to lose. The caller holds
// networkMutex.
func (settings *NetworkSettings) forget(id string, away bool) {
	known := settings.RobotComputers[id]
	if known == nil {
		return
	}
	delete(settings.RobotComputers, id)
	settings.RobotLeaving = append(settings.RobotLeaving, splitMacs(known.Listed)...)
	if !away {
		return
	}
	kept := slices.DeleteFunc(slices.Clone(settings.RobotSentAway), func(other string) bool { return other == id })
	settings.RobotSentAway = append(kept[max(0, len(kept)-maxSentAway+1):], id)
}

// takeOff takes the robot from a computer: its program gives the address back at its next question.
func (controller *Controller) takeOff(id string) error {
	networkMutex.Lock()
	known := controller.Profile.Network.RobotComputers[id]
	controller.Profile.Network.forget(id, true)
	networkMutex.Unlock()
	if known == nil {
		return errors.New("this computer is not on the list")
	}
	controller.joins.mutex.Lock()
	controller.joins.wait = time.Time{}
	controller.joins.mutex.Unlock()
	log.Printf("%s was taken off the robot", known.Name)
	return controller.Profile.Save()
}

// robotComputerAt says whether the computer with an adapter was let in and is here.
func (controller *Controller) robotComputerAt(mac string) bool {
	rules := controller.Profile.NetworkRules()
	desk := &controller.joins
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	for id := range rules.RobotComputers {
		if seen := desk.seen[id]; mac != "" && seen.here() && seen.mac == mac {
			return true
		}
	}
	return false
}

// noteRobotList learns from what the robot said who is on its list.
func (controller *Controller) noteRobotList(view *RobotAccessView) {
	if view.State != "ready" {
		return
	}
	desk := &controller.joins
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	desk.listed, desk.looked = map[string]bool{}, time.Now()
	for _, device := range view.Devices {
		desk.listed[device.Mac] = true
	}
}

// takenOffByHand is for a line that a person took off the robot's list: the computer it was put there for has lost the
// robot, so it is not put back.
func (controller *Controller) takenOffByHand(mac string) {
	for id, known := range controller.Profile.NetworkRules().RobotComputers {
		if mac != "" && (known.Mac == mac || slices.Contains(splitMacs(known.Listed), mac)) {
			if err := controller.takeOff(id); err != nil {
				log.Printf("Taking %s off: %v", known.Name, err)
			}
		}
	}
}

// watchRobotComputers keeps the robot's list as the computers here need it.
func (controller *Controller) watchRobotComputers(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(robotListTick):
		}
		if controller.endComputers(ctx, time.Now()) {
			if err := controller.Profile.Save(); err != nil {
				log.Printf("Could not keep whose time is over: %v", err)
			}
		}
		controller.keepRobotLines(ctx)
	}
}

// robotLines is what has to change on the robot's list: the adapters to put on it, by computer, and those to take off.
func (controller *Controller) robotLines() (on map[string]string, off []string) {
	rules := controller.Profile.NetworkRules()
	desk := &controller.joins
	desk.mutex.Lock()
	defer desk.mutex.Unlock()
	on = map[string]string{}
	needed := map[string]bool{}
	for id, known := range rules.RobotComputers {
		seen := desk.seen[id]
		if known.Mac != "" {
			needed[known.Mac] = true
		}
		if seen.here() && seen.hello.Confirmed && seen.mac != "" {
			// One that does not get to the robot may have lost its line, as with another robot or a new SD card.
			if !desk.listed[seen.mac] || !seen.hello.Robot && time.Since(desk.looked) > time.Minute {
				on[id] = seen.mac
			}
			// It proved its key from this adapter, so the line of the one it had before goes.
			for _, mac := range splitMacs(known.Listed) {
				if mac != seen.mac {
					off = append(off, mac)
				}
			}
		}
	}
	off = append(off, rules.RobotLeaving...)
	off = slices.DeleteFunc(off, func(mac string) bool { return needed[mac] })
	slices.Sort(off)
	return on, slices.Compact(off)
}

// keepRobotLines puts the computers here on the robot's list, and takes off the lines that this put there and nobody
// needs any more. The robot is only asked when there is something to do, in normal mode and outside a match.
func (controller *Controller) keepRobotLines(ctx context.Context) {
	on, off := controller.robotLines()
	desk := &controller.joins
	desk.mutex.Lock()
	early := time.Now().Before(desk.wait)
	desk.mutex.Unlock()
	if len(on)+len(off) == 0 || early {
		return
	}
	if closed, _ := controller.robotListClosed(); closed != "" {
		return
	}
	wait := func(how time.Duration) {
		desk.mutex.Lock()
		desk.wait = time.Now().Add(how)
		desk.mutex.Unlock()
	}
	ctx, cancel := context.WithTimeout(ctx, robotListWait)
	defer cancel()
	view, err := controller.RobotAccess(ctx, RobotAccessRequest{})
	if err != nil || view.State != "ready" {
		// The robot is off, or it has no list: then the list holds nobody back either.
		if err == nil && view.State != "unreachable" {
			wait(robotListOld) // Only a person can help: a program, a password or a team number is missing.
			return
		}
		wait(robotListRetry)
		return
	}
	listed := func(mac string) *RobotDevice {
		if at := slices.IndexFunc(view.Devices, func(device RobotDevice) bool { return device.Mac == mac }); at >= 0 {
			return &view.Devices[at]
		}
		return nil
	}
	for _, mac := range off {
		line := listed(mac)
		if closed, _ := controller.robotListClosed(); closed != "" {
			return
		}
		if line != nil && !line.This {
			if _, err = controller.RobotAccess(ctx, RobotAccessRequest{Action: "remove", Name: line.Name, own: true}); err != nil {
				log.Printf("The robot's list: %s could not be taken off: %v", line.Name, err)
				wait(robotListRetry)
				return
			}
			log.Printf("The robot's list: took off %s (%s)", line.Name, mac)
		}
		controller.changeLines("", mac, false)
	}
	for id, mac := range on {
		if listed(mac) != nil {
			continue // Somebody put it there: that line is theirs.
		}
		known := controller.Profile.NetworkRules().RobotComputers[id]
		if closed, _ := controller.robotListClosed(); closed != "" || known == nil {
			continue
		}
		// Written down first, so that the line is known as ours whatever happens in between.
		controller.changeLines(id, mac, true)
		name := cmp.Or(robotDeviceNameFrom(known.Name), "Computer-"+strings.ReplaceAll(mac[len(mac)-5:], ":", ""))
		if _, err = controller.RobotAccess(ctx, RobotAccessRequest{Action: "add", Name: name, Mac: mac}); err != nil {
			log.Printf("The robot's list: %s could not be put on it: %v", known.Name, err)
			wait(robotListRetry)
			return
		}
		log.Printf("The robot's list: put on %s (%s)", known.Name, mac)
	}
}

// changeLines keeps which lines on the robot's list were put there from here.
func (controller *Controller) changeLines(id, mac string, on bool) {
	profile := controller.Profile
	networkMutex.Lock()
	for other, known := range profile.Network.RobotComputers {
		macs := slices.DeleteFunc(splitMacs(known.Listed), func(listed string) bool { return listed == mac })
		if on && other == id {
			macs = append(macs, mac)
		}
		known.Listed = strings.Join(macs, ",")
	}
	profile.Network.RobotLeaving = slices.DeleteFunc(slices.Clone(profile.Network.RobotLeaving),
		func(leaving string) bool { return leaving == mac })
	networkMutex.Unlock()
	if err := profile.Save(); err != nil {
		log.Printf("Could not keep the robot's list: %v", err)
	}
}
