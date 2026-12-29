// Everything each computer, phone and device on the field network can reach, in one list, and one way to change it: for
// the FMS's Access page (web/setup_access.go), which puts the people beside it.
//
// Nothing is kept here. What a device may do is its rule on the network map (network.go) with its port's under it, and
// who is signed in on it is access.go's. Each answer says where it comes from and, where today's equipment cannot hold
// a device back, says that too: a page that calls something blocked when it is not is worse than none.

package fieldctl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"net"
	"slices"
	"strings"
	"time"
)

// What a device can reach.
const (
	ReachGalaxia  = "galaxia"
	ReachFieldApp = "field"
	ReachRobot    = "robot"
	ReachCameras  = "cameras"
	ReachShare    = "share"
	ReachInternet = "internet"
	// Who may open this computer, the other way round from the rest: that is the side it can be held on.
	ReachComputers = "computers"
)

// How far a device gets.
const (
	LevelYes  = "yes"
	LevelNo   = "no"
	LevelAsks = "asks" // Somebody has to sign in on it first.
	LevelOpen = "open" // It can, because nothing holds it back.
)

// AccessOverview is all of it.
type AccessOverview struct {
	Things  []AccessThing  `json:"things"`
	Presets []AccessPreset `json:"presets"`
	Devices []DeviceReach  `json:"devices"`
	// Computers that wait to be let in: a guard, see computers.go, or a driver station app, see driverstations.go.
	Asking []AskingComputer `json:"asking"`
	// The robot's own list; see robotlist.go.
	Robot *RobotList `json:"robot"`
	// The driver station apps that were let in, by their own key.
	Stations []StationView `json:"stations"`
	// The sign-in page on the field's Wi-Fi is on.
	SignInPage bool `json:"signInPage"`
	Simulated  bool `json:"simulated"`
	// What could not be read, in plain words.
	Problems []string `json:"problems"`
}

// What asks to be let in.
const (
	AskingGuard   = "guard"
	AskingStation = "station"
)

// AskingComputer is a computer that waits to be let in, after comparing the code with the one on its screen.
type AskingComputer struct {
	Kind    string `json:"kind"`
	Key     string `json:"key"`
	Name    string `json:"name"`
	Mac     string `json:"mac"`
	Address string `json:"address"`
	Code    string `json:"code"`
}

// AccessThing is one thing to reach, and what can be chosen about it for a device.
type AccessThing struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	// Empty when it is not decided device by device.
	Choices []AccessChoice `json:"choices"`
}

// AccessChoice is one choice; the empty value leaves it to the port and the field's own settings.
type AccessChoice struct {
	Value string `json:"value"`
	Name  string `json:"name"`
	// It takes something away, so a device the field needs does not get it.
	Closes bool `json:"closes"`
	// It is kept where it was chosen, and not offered any more.
	Old bool `json:"old"`
}

// AccessPreset is a set of choices with one name.
type AccessPreset struct {
	Id     string            `json:"id"`
	Name   string            `json:"name"`
	Text   string            `json:"text"`
	Things map[string]string `json:"things"`
	Closes bool              `json:"closes"`
}

// DeviceReach is one device and what it reaches.
type DeviceReach struct {
	Mac    string `json:"mac"`
	Ip     string `json:"ip"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Vendor string `json:"vendor"`
	Port   int    `json:"port"`
	// On the field's Wi-Fi.
	Wireless bool `json:"wireless"`
	Online   bool `json:"online"`
	// Who signed in on it, on the Wi-Fi's page or in Galaxia.
	Person   string `json:"person"`
	WifiOnly bool   `json:"wifiOnly"`
	// It has choices of its own.
	Changed bool `json:"changed"`
	// When those end by themselves, or "" for never.
	EndsAt string `json:"endsAt"`
	// It is never sent to the sign-in page.
	SkipsSignIn bool `json:"skipsSignIn"`
	// Why it cannot be changed here, or "".
	Fixed string `json:"fixed"`
	// Why the field needs it, so that it cannot be kept out of Galaxia or the field app here; or "".
	Needed string  `json:"needed"`
	Reach  []Reach `json:"reach"`
	// All of it in words, or "" for the field's own.
	Can string `json:"can"`
	// Who may open it and whether that holds, or null for what nobody opens.
	OpenedBy *ComputerReach `json:"openedBy"`
	// The names of the computers that keep this one out.
	KeptOutBy []string `json:"keptOutBy"`
}

// Reach is how far a device gets to one thing.
type Reach struct {
	Thing string `json:"thing"`
	Level string `json:"level"`
	Text  string `json:"text"`
	// The device's own choice, "" for none.
	Choice string `json:"choice"`
	// The port whose rule decides it, or 0.
	FromPort int `json:"fromPort"`
	// What it does not hold against, in plain words, or "".
	Limit string `json:"limit"`
}

// AccessChange is a change to one device; what is not in it stays.
type AccessChange struct {
	Name *string `json:"name"`
	// Choices by thing.
	Things map[string]string `json:"things"`
	// Who may open the computer, by MAC address, when the choice about that is "chosen".
	ComputersFrom *[]string `json:"computersFrom"`
	// A preset: its choices in place of all the device has.
	Preset      string `json:"preset"`
	SkipsSignIn *bool  `json:"skipsSignIn"`
	// When what is chosen for the device ends, as 2027-01-31T18:00:00Z, or "" for never.
	EndsAt  *string `json:"endsAt"`
	SignOut bool    `json:"signOut"`
	// Whoever asks knows that the device loses the robot; see ChangeRobotDevice.
	Confirm bool `json:"confirm"`
	// The address of whoever asks, who is not to lock themselves out.
	Asker string `json:"asker"`
}

// knownByMac is the weakness of everything a device may do without anybody signing in on it.
const knownByMac = "It is known only by its MAC address, which another device can copy. Signing in on it is safer."

// keptByMac is the weakness of everything a device is kept out of.
const keptByMac = "It goes by its MAC address: a device that changes it is asked who it is, like everybody."

// notHereNow is why a device that is off is not kept out: nobody can tell that it is no driver station.
const notHereNow = "It is not here now, so the field cannot tell whether a match or a stop button needs it. " +
	"Turn it on first."

var accessThings = []AccessThing{
	{ReachGalaxia, "Galaxia", []AccessChoice{
		{Value: "", Name: "Asks who they are"}, {Value: "read-only", Name: "Watches, without signing in"},
		{Value: "referee", Name: "Referee, without signing in"}, {Value: "scorer", Name: "Scorer, without signing in"},
		// An address is easily taken: whoever is to change everything signs in.
		{Value: "admin", Name: "Admin, without signing in", Old: true},
		{Value: AddressBlocked, Name: "Kept out", Closes: true},
	}},
	{ReachFieldApp, "Field's mode", []AccessChoice{
		{Value: "", Name: "Asks who they are"}, {Value: "control", Name: "Changes it, without signing in", Old: true},
		{Value: AddressBlocked, Name: "Kept out", Closes: true},
	}},
	{ReachRobot, "Robot", []AccessChoice{}},
	{ReachCameras, "Cameras", []AccessChoice{}},
	{ReachShare, "Shared folder", []AccessChoice{
		{Value: "", Name: "Follows its switch port"}, {Value: "read", Name: "Opens files"},
		{Value: "write", Name: "Opens and changes files"},
		{Value: "none", Name: "Kept out", Closes: true},
	}},
	{ReachInternet, "Internet", []AccessChoice{
		{Value: "", Name: "Follows the Wi-Fi"}, {Value: "allow", Name: "Always, while it is on"},
		{Value: "block", Name: "Kept out", Closes: true},
	}},
	{ReachComputers, "Opened by", []AccessChoice{
		{Value: guard.Everybody, Name: "Everybody"}, {Value: guard.Nobody, Name: "Nobody", Closes: true},
		{Value: guard.Chosen, Name: "Only the computers chosen here", Closes: true},
	}},
}

var accessPresets = []AccessPreset{
	{"usual", "As everybody", "Nothing special: it asks who they are, and their account decides.",
		map[string]string{}, false},
	{"trusted", "Trusted computer",
		"Changes files in the shared folder and always has the internet. Galaxia still asks who it is.",
		map[string]string{ReachShare: "write", ReachInternet: "allow"}, false},
	{"internet", "Internet only", "The internet, and nothing of the field.",
		map[string]string{ReachGalaxia: AddressBlocked, ReachFieldApp: AddressBlocked, ReachShare: "none",
			ReachInternet: "allow"}, true},
	{"out", "Keep out", "Nothing: not Galaxia, the field's mode, the shared folder or the internet.",
		map[string]string{ReachGalaxia: AddressBlocked, ReachFieldApp: AddressBlocked, ReachShare: "none",
			ReachInternet: "block"}, true},
}

// choiceOf is the field of a rule that holds the choice about a thing, or nil.
func (rule *Access) choiceOf(thing string) *string {
	switch thing {
	case ReachGalaxia:
		return &rule.Galaxia
	case ReachFieldApp:
		return &rule.FieldApp
	case ReachShare:
		return &rule.Share
	case ReachInternet:
		return &rule.Internet
	case ReachComputers:
		return &rule.Computers
	}
	return nil
}

func isOld(thing AccessThing, value string) bool {
	return slices.ContainsFunc(thing.Choices, func(choice AccessChoice) bool {
		return choice.Value == value && choice.Old
	})
}

func closes(thing, value string) bool {
	for _, known := range accessThings {
		for _, choice := range known.Choices {
			if known.Id == thing && choice.Value == value {
				return choice.Closes
			}
		}
	}
	return false
}

// neededBy says why the field does not work when a device is kept out of Galaxia or this app, or "". A stop button that
// stops working because somebody tidied up a list is the worst thing this page could do.
func neededBy(node *MapNode) string {
	switch {
	case node == nil:
		return notHereNow
	case node.Kind == "ds":
		return "It is a driver station: its stop panel works through Galaxia and the field app."
	case node.Kind == "device" || node.Kind == "phone" && strings.HasPrefix(node.Detail, "Phone or tablet as"):
		return "It is a field device: it works through Galaxia."
	case node.CollectsCameras:
		return "It collects the cameras, and tells Galaxia about them."
	case !node.Online:
		return notHereNow
	}
	return ""
}

// fixedKind says why a thing on the map has no choices here, or "".
func fixedKind(kind string) string {
	switch kind {
	case "fms":
		return "This is the field's own computer: whoever sits at it can do everything."
	case "switch", "radio", "router":
		return "It is part of the field's network."
	case "robot":
		return "What reaches a robot is in the Robot column of the others."
	}
	return ""
}

// AccessOverview puts it together from the map as last read, so that it answers at once.
func (controller *Controller) AccessOverview(ctx context.Context) *AccessOverview {
	return controller.accessOverview(controller.recentMap(ctx))
}

// recentMap is the map as last read, which watchNetwork then keeps fresh; it is only waited for when there is none.
func (controller *Controller) recentMap(ctx context.Context) *NetworkMap {
	controller.mutex.Lock()
	current := controller.network.current
	controller.mutex.Unlock()
	if current == nil {
		return controller.NetworkMap(ctx)
	}
	controller.mutex.Lock()
	controller.network.wanted = time.Now()
	controller.mutex.Unlock()
	return controller.withApply(current)
}

func (controller *Controller) accessOverview(networkMap *NetworkMap) *AccessOverview {
	profile := controller.Profile
	rules, settings := profile.NetworkRules(), profile.AccessSettings()
	overview := &AccessOverview{Things: accessThings, Presets: accessPresets, Devices: []DeviceReach{},
		Asking: []AskingComputer{}, Stations: []StationView{}, SignInPage: settings.On, Simulated: networkMap.Simulated,
		Problems: slices.Clone(networkMap.Problems)}
	people := map[string]*accessPass{}
	for _, pass := range controller.Access.all() {
		people[pass.address] = pass
	}
	stations, err := controller.DriverStations()
	if err != nil {
		overview.Problems = append(overview.Problems, "The driver stations' keys cannot be read: "+err.Error())
	}
	keyed := map[string]bool{}
	for _, station := range stations {
		if station.State == StationAsking {
			overview.Asking = append(overview.Asking, AskingComputer{Kind: AskingStation, Key: station.Key,
				Name: station.Name, Mac: station.Mac, Address: station.Address, Code: station.Code})
			continue
		}
		overview.Stations = append(overview.Stations, station)
		if station.Here && station.Mac != "" {
			keyed[station.Mac] = true
		}
	}
	computers := controller.ComputerReach(networkMap)
	seen := map[string]bool{}
	add := func(node *MapNode) {
		if node.Mac != "" {
			seen[node.Mac] = true
		}
		device := DeviceReach{Mac: node.Mac, Ip: node.Ip, Name: node.Name, Kind: node.Kind, Detail: node.Detail,
			Vendor: node.Vendor, Port: node.Port, Wireless: node.Wireless, Online: node.Online,
			Fixed: fixedKind(node.Kind), Needed: neededBy(node), Reach: []Reach{},
			KeptOutBy: []string{}}
		if node.Mac == "" && device.Fixed == "" {
			device.Fixed = "Its MAC address is not known here, so nothing can be kept about it."
		}
		// The rules as they are now: the map may be from before the last change.
		own := Access{}
		if rule := rules.Devices[node.Mac]; rule != nil {
			own = *rule
			device.Name = cmp.Or(own.Name, device.Name)
		}
		device.Changed, device.EndsAt = own.forever() != Access{Name: own.Name}, own.Until
		if computer, there := computers[node.Mac]; there && node.Mac != "" {
			device.OpenedBy = &computer
		}
		_, device.SkipsSignIn = settings.NoSignIn[node.Mac]
		pass := people[node.Ip]
		if pass != nil && node.Mac != "" && pass.mac == node.Mac {
			device.Person, device.WifiOnly = pass.person(), pass.wifiOnly
		} else {
			pass = nil
		}
		if fixedKind(node.Kind) == "" {
			port := &Access{}
			if rule := rules.Ports[node.Port]; rule != nil {
				port = &rule.Access
			}
			for _, thing := range accessThings {
				if thing.Id == ReachComputers {
					device.Reach = append(device.Reach, openedBy(networkMap, node, device.OpenedBy, own,
						profile.Network.isolatedVlan()))
					continue
				}
				reach := controller.reachOf(networkMap, node, thing.Id, own, *port, pass)
				if thing.Id == ReachFieldApp && reach.Level == LevelAsks && keyed[node.Mac] {
					reach.Level, reach.Text = LevelYes, "Its driver station app, by its key"
				}
				device.Reach = append(device.Reach, reach)
			}
		}
		overview.Devices = append(overview.Devices, device)
	}
	for i := range networkMap.Nodes {
		add(&networkMap.Nodes[i])
	}
	// Devices with a choice of their own that are not here now: the choice counts when they come back.
	for mac, rule := range rules.Devices {
		if !seen[mac] {
			add(&MapNode{Kind: "computer", Mac: mac, Vendor: Vendor(mac),
				Name: cmp.Or(rule.Name, Vendor(mac), "A device")})
		}
	}
	for mac, name := range settings.NoSignIn {
		if !seen[mac] {
			add(&MapNode{Kind: "computer", Mac: mac, Vendor: Vendor(mac), Name: name})
		}
	}
	for mac, computer := range computers {
		if !seen[mac] && (computer.Asking || computer.Guarded) {
			seen[mac] = true
			add(&MapNode{Kind: "computer", Mac: mac, Vendor: Vendor(mac), Name: computer.Name})
		}
		if computer.Asking {
			overview.Asking = append(overview.Asking, AskingComputer{Kind: AskingGuard, Key: computer.Key,
				Name: computer.Name, Mac: mac, Address: computer.Address, Code: computer.Code})
		}
	}
	robotList, robotView := controller.robotListNow()
	for _, node := range controller.robotOnlyNodes(robotView, seen) {
		add(&node)
	}
	controller.joinRobotList(overview, robotList, robotView)
	slices.SortFunc(overview.Asking, func(a, b AskingComputer) int { return strings.Compare(a.Mac+a.Key, b.Mac+b.Key) })
	keptOut(overview.Devices)
	for i := range overview.Devices {
		overview.Devices[i].Can = overview.Devices[i].can()
	}
	slices.SortStableFunc(overview.Devices, func(a, b DeviceReach) int {
		rank := func(device DeviceReach) int {
			switch {
			case fixedKind(device.Kind) != "":
				return 2
			case !device.Online:
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Mac+a.Ip, b.Mac+b.Ip))
	})
	return overview
}

func (controller *Controller) reachOf(networkMap *NetworkMap, node *MapNode, thing string, own, port Access,
	pass *accessPass) Reach {
	reach := Reach{Thing: thing}
	value := ""
	if choice := own.choiceOf(thing); choice != nil {
		reach.Choice = *choice
		value = *choice
		if value == "" {
			if value = *port.choiceOf(thing); value != "" {
				reach.FromPort = node.Port
			}
		}
	}
	profile := controller.Profile
	needsAddress := func() {
		if node.Online && node.Ip == "" {
			reach.Limit = "Its address is not known yet. This counts once the device has been heard from."
		}
	}
	switch thing {
	case ReachGalaxia:
		switch value {
		case "":
			reach.Level, reach.Text = LevelAsks, "Asks who they are"
		case AddressBlocked:
			reach.Level, reach.Text, reach.Limit = LevelNo, "Kept out", keptByMac
			needsAddress()
		default:
			reach.Level, reach.Text = LevelYes, capitalize(value)+", without signing in"
			reach.Limit = knownByMac
			needsAddress()
		}
	case ReachFieldApp:
		switch {
		case value == AddressBlocked:
			reach.Level, reach.Text, reach.Limit = LevelNo, "Kept out", keptByMac
			needsAddress()
		case value == "control":
			reach.Level, reach.Text = LevelYes, "Changes it, without signing in"
			reach.Limit = knownByMac
			needsAddress()
		case profile.Key != "":
			reach.Level, reach.Text = LevelAsks, "With the field key"
		case pass != nil && pass.may(permFieldMode):
			reach.Level, reach.Text = LevelYes, pass.person()+" may change it"
		default:
			reach.Level, reach.Text = LevelAsks, "Asks who they are"
		}
	case ReachRobot:
		controller.robotReach(&reach, networkMap, node, pass)
	case ReachCameras:
		controller.cameraReach(&reach, networkMap, node)
	case ReachShare:
		switch {
		case !profile.ShareSettings().On:
			reach.Level, reach.Text = LevelNo, "No folder is shared"
		case value == "read":
			reach.Level, reach.Text = LevelYes, "Opens files"
			needsAddress()
		case value == "write":
			reach.Level, reach.Text = LevelYes, "Opens and changes files"
			needsAddress()
		default:
			reach.Level, reach.Text = LevelNo, "Kept out"
			if value == "none" {
				reach.Limit = "It goes by its MAC address: a device that changes it gets what its switch port allows."
			}
		}
	case ReachInternet:
		controller.internetReach(&reach, value, pass)
	}
	return reach
}

// openedBy says who may open a computer. A rule that does not hold is told as what it is: everybody still can.
func openedBy(networkMap *NetworkMap, node *MapNode, computer *ComputerReach, own Access, isolated int) Reach {
	reach := Reach{Thing: ReachComputers, Choice: own.Computers, Level: LevelOpen, Text: "Everybody"}
	if node.Port > 0 && vlanOfPort(networkMap, node.Port) == isolated {
		reach.Level, reach.Text = LevelNo, "Alone on its port"
		return reach
	}
	if own.Computers == guard.Everybody {
		reach.Limit = "Whatever it shares, every computer on its network can try to open. The switch cannot keep them " +
			"apart."
		return reach
	}
	reach.Text = "Everybody, until its guard runs"
	if computer == nil {
		reach.Limit = "The field does not know this computer yet."
		return reach
	}
	reach.Limit = computer.Why
	if computer.State != ReachEnforced {
		if computer.Guarded {
			reach.Text = "Not sure right now"
		}
		return reach
	}
	reach.Limit += " Ping and camera pictures still come in, and it only holds on the field's own networks."
	reach.Level, reach.Text = LevelNo, "Nobody"
	if len(computer.From) > 0 {
		reach.Level, reach.Text = LevelYes, "1 computer"
		if len(computer.From) > 1 {
			reach.Text = fmt.Sprintf("%d computers", len(computer.From))
		}
	}
	return reach
}

// keptOut writes on each device which computers keep it out, for the ones that really do.
func keptOut(devices []DeviceReach) {
	for _, target := range devices {
		if target.OpenedBy == nil || target.OpenedBy.Computers == "" || target.OpenedBy.State != ReachEnforced {
			continue
		}
		for i := range devices {
			other := &devices[i]
			if other.Fixed == "" && other.Mac != target.Mac && !slices.Contains(target.OpenedBy.From, other.Mac) {
				other.KeptOutBy = append(other.KeptOutBy, target.Name)
			}
		}
	}
}

func vlanOfPort(networkMap *NetworkMap, number int) int {
	for _, port := range networkMap.Switch.Ports {
		if port.Port == number {
			return port.Vlan
		}
	}
	return 0
}

func (controller *Controller) robotReach(reach *Reach, networkMap *NetworkMap, node *MapNode, pass *accessPass) {
	mode := controller.Profile.Modes[networkMap.Mode]
	switch {
	case mode == nil:
		reach.Level, reach.Text = LevelOpen, robotNotKnown
		reach.Limit = "The field's mode is not known, so nobody can say what reaches the robot."
		return
	case mode.Radio.TeamAccessPoint == nil:
		// Every station has a network of its own.
		reach.Level, reach.Text = LevelNo, "Not in this mode"
		if node.Kind == "ds" && node.Station != "" {
			reach.Level, reach.Text = LevelYes, "Its own robot"
		}
		return
	}
	// In normal mode the field is one network with the robot's.
	reach.Limit = "In normal mode a device that gives itself an address on the robot's network gets there without " +
		"signing in. Only a list on the robot itself can stop that."
	if node.Ip != "" {
		if _, err := controller.Access.relay.check(node.Ip, robotWebPort, 2); err == nil && pass != nil {
			reach.Level, reach.Text = LevelYes, pass.person()+" is signed in"
			if pass.may(permRobotCode) {
				reach.Text += ", code too"
			}
			return
		}
	}
	reach.Level, reach.Text = LevelOpen, "Not blocked"
}

func (controller *Controller) cameraReach(reach *Reach, networkMap *NetworkMap, node *MapNode) {
	if node.CollectsCameras {
		reach.Level, reach.Text = LevelYes, "Shows and keeps the pictures"
		return
	}
	reach.Level, reach.Text = LevelNo, "No pictures"
	if len(node.Cameras) > 0 {
		reach.Text = "Sends its own"
	}
	rules := controller.Profile.NetworkRules()
	for _, other := range networkMap.Nodes {
		if other.CollectsCameras {
			if rule := rules.Devices[other.Mac]; rule != nil && node.Mac != "" &&
				slices.Contains(splitMacs(rule.CamerasFrom), node.Mac) {
				reach.Level, reach.Text = LevelYes, "Looks at the pictures"
				reach.Limit = "It was chosen on the field app's Network tab, and counts once " + other.Name +
					" has galaxia-guard and has taken the list."
				return
			}
			reach.Limit = "The pictures stay on " + other.Name + ", unless its camera program was started with a list " +
				"of computers that may watch."
			return
		}
	}
}

func (controller *Controller) internetReach(reach *Reach, value string, pass *accessPass) {
	profile := controller.Profile
	if profile.Internet.Router == "" {
		reach.Level, reach.Text = LevelNo, "Not set up"
		return
	}
	allowed := profile.Internet.Wifi
	if value != "" {
		allowed = value == "allow"
	}
	controller.mutex.Lock()
	on := controller.internetOn
	controller.mutex.Unlock()
	settings := profile.AccessSettings()
	switch {
	case !allowed:
		reach.Level, reach.Text = LevelNo, "Kept out"
		reach.Limit = "A courtesy, not a lock: a device with another name server typed in gets out."
	case !on:
		reach.Level, reach.Text = LevelNo, "When it is switched on"
	case settings.On && settings.Welcome && value == "" && pass == nil:
		reach.Level, reach.Text = LevelAsks, "After the sign-in page"
	default:
		reach.Level, reach.Text = LevelYes, "Yes"
	}
}

// ChangeAccess changes what one device may do, and leaves what the change does not name as it was. The caller keeps
// other changes to the profile out meanwhile.
func (controller *Controller) ChangeAccess(ctx context.Context, mac string, change AccessChange) (*AccessOverview,
	string, error) {
	mac = NormalizeMac(mac)
	if mac == "" {
		return nil, "", errors.New("that is not a MAC address")
	}
	networkMap := controller.recentMap(ctx)
	var node *MapNode
	for i := range networkMap.Nodes {
		if networkMap.Nodes[i].Mac == mac {
			node = &networkMap.Nodes[i]
		}
	}
	profile := controller.Profile
	rules := profile.NetworkRules()
	previous := rules.Devices[mac]
	rule := Access{}
	if previous != nil {
		rule = *previous
	}
	before := rule
	things := change.Things
	if change.Preset != "" {
		at := slices.IndexFunc(accessPresets, func(preset AccessPreset) bool { return preset.Id == change.Preset })
		if at < 0 {
			return nil, "", fmt.Errorf("there is no preset %q", change.Preset)
		}
		things = map[string]string{}
		if change.EndsAt == nil {
			rule.Until = "" // It would end what was not chosen for a time.
		}
		for _, thing := range accessThings {
			// Who may open it is no part of a preset: that is about what the computer itself keeps closed.
			if len(thing.Choices) > 0 && thing.Id != ReachComputers {
				things[thing.Id] = accessPresets[at].Things[thing.Id]
				// What it may do from before is not lost by trusting it.
				if current := *rule.choiceOf(thing.Id); change.Preset == "trusted" && isOld(thing, current) {
					things[thing.Id] = current
				}
			}
		}
	}
	if node != nil && fixedKind(node.Kind) != "" || slices.Contains(controller.Hardware.OwnMacs(), mac) {
		return nil, "", errors.New("this is part of the field: nothing is chosen about it here")
	}
	var said []string
	for _, thing := range accessThings {
		value, asked := things[thing.Id]
		if !asked {
			continue
		}
		choice := rule.choiceOf(thing.Id)
		at := slices.IndexFunc(thing.Choices, func(choice AccessChoice) bool { return choice.Value == value })
		if choice == nil || at < 0 {
			return nil, "", fmt.Errorf("%s: %q cannot be chosen", thing.Name, value)
		}
		if thing.Id == ReachGalaxia || thing.Id == ReachFieldApp {
			if closes(thing.Id, value) && *choice != value {
				if needed := neededBy(node); needed != "" {
					return nil, "", fmt.Errorf("%s cannot be kept out. %s", cmp.Or(rule.Name, mac), needed)
				}
				if change.Asker != "" && sameAddress(change.Asker, node.Ip) {
					return nil, "", errors.New("this is the device you are using: you would lock yourself out")
				}
			}
		}
		if *choice != value {
			if thing.Choices[at].Old {
				return nil, "", fmt.Errorf("%s: %q is not given to a device any more. Sign in on it instead",
					thing.Name, thing.Choices[at].Name)
			}
			*choice = value
			said = append(said, thing.Name+": "+thing.Choices[at].Name)
		}
	}
	if rule.Computers == guard.Chosen && change.ComputersFrom != nil {
		rule.ComputersFrom = tidyMacs(strings.Join(*change.ComputersFrom, ","))
		if rule.ComputersFrom != before.ComputersFrom {
			names := controller.namesOf(networkMap, splitMacs(rule.ComputersFrom))
			said = append(said, "opened by: "+cmp.Or(names, "nobody"))
		}
	} else if rule.Computers != guard.Chosen {
		rule.ComputersFrom = ""
	}
	for thing := range things {
		if !slices.ContainsFunc(accessThings, func(known AccessThing) bool { return known.Id == thing }) {
			return nil, "", fmt.Errorf("there is nothing called %q to reach", thing)
		}
	}
	if change.EndsAt != nil && rule.forever() == rule.lasting() && *change.EndsAt != "" {
		return nil, "", errors.New("nothing is chosen for this device that could end")
	}
	if change.EndsAt != nil && rule.Until != *change.EndsAt {
		if rule.Until = *change.EndsAt; rule.Until == "" {
			said = append(said, "without an end")
		} else if until, err := time.Parse(time.RFC3339, rule.Until); err == nil {
			said = append(said, "until "+until.Local().Format("January 2, 15:04"))
		}
	}
	if change.Name != nil {
		name := []rune(strings.TrimSpace(*change.Name))
		if rule.Name = string(name[:min(len(name), 60)]); rule.Name != before.Name {
			said = append(said, "called "+cmp.Or(rule.Name, "nothing"))
		}
	}
	name := mac
	if node != nil {
		name = node.Name
	}
	name = cmp.Or(rule.Name, name)
	if rule != before {
		if err := profile.SetDeviceAccess(mac, &rule); err != nil {
			return nil, "", err
		}
		if err := profile.Save(); err != nil {
			_ = profile.SetDeviceAccess(mac, previous)
			return nil, "", err
		}
	}
	if change.SkipsSignIn != nil {
		if _, skips := profile.AccessSettings().NoSignIn[mac]; skips != *change.SkipsSignIn {
			action := "unexempt"
			said = append(said, "asked to sign in")
			if *change.SkipsSignIn {
				action = "exempt"
				said[len(said)-1] = "never asked to sign in"
			}
			request := AccessRequest{Action: action, Mac: mac, Name: name}
			if _, err := controller.Access.Change(ctx, request); err != nil {
				return nil, "", err
			}
		}
	}
	if change.SignOut && node != nil && node.Ip != "" {
		if _, err := controller.Access.Change(ctx, AccessRequest{Action: "signout", Address: node.Ip}); err != nil {
			return nil, "", err
		}
		said = append(said, "signed out")
	}
	// Galaxia, the firewall and this app get the new list now, and not at the next look.
	fresh := controller.RefreshNetwork(ctx)
	changes := cmp.Or(strings.Join(said, "; "), "nothing new")
	return controller.accessOverview(fresh), name + " (" + mac + "): " + changes, nil
}

// namesOf writes devices for people.
func (controller *Controller) namesOf(networkMap *NetworkMap, macs []string) string {
	rules := controller.Profile.NetworkRules()
	names := make([]string, len(macs))
	for i, mac := range macs {
		names[i] = mac
		for _, node := range networkMap.Nodes {
			if node.Mac == mac {
				names[i] = node.Name
			}
		}
		if rule := rules.Devices[mac]; rule != nil && rule.Name != "" {
			names[i] = rule.Name
		}
	}
	return strings.Join(names, ", ")
}

// AnswerAsking lets a computer's guard or driver station app in, or takes one off the list, and gives the list as it is
// then. Each has a key of its own, which says which of the two it is.
func (controller *Controller) AnswerAsking(ctx context.Context, key string, letIn bool) (*AccessOverview, string,
	error) {
	stations, err := controller.DriverStations()
	if err != nil {
		return nil, "", err
	}
	if at := slices.IndexFunc(stations, func(station StationView) bool { return station.Key == key }); at >= 0 {
		answer, said := controller.LetStationIn, "driver station let in"
		if !letIn {
			answer, said = controller.RemoveStation, "driver station taken off the list"
		}
		if err = answer(key); err != nil {
			return nil, "", err
		}
		return controller.accessOverview(controller.recentMap(ctx)), stations[at].Name + ": " + said, nil
	}
	name, said := "", "guard let in"
	for _, computer := range controller.ComputerReach(controller.recentMap(ctx)) {
		if computer.Key == key {
			name = computer.Name
		}
	}
	answer := controller.LetGuardIn
	if !letIn {
		answer, said = controller.RemoveGuard, "guard taken off the list"
	}
	if err := answer(key); err != nil {
		return nil, "", err
	}
	return controller.accessOverview(controller.RefreshNetwork(ctx)), cmp.Or(name, "A computer") + ": " + said, nil
}

func sameAddress(a, b string) bool {
	first, second := net.ParseIP(a), net.ParseIP(b)
	return first != nil && second != nil && first.Equal(second)
}
