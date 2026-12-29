// What is wrong on the field right now, in words, and what to do about it: the Field tab's list. Each problem is
// worked out from what the app already reads (it only looks, and changes nothing), and says what a person does next,
// with a button where the app can do it once somebody presses it. A cable out of this computer makes the radio, the
// switch and every robot disappear, so what only follows from another problem is left out.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

// Problem levels.
const (
	ProblemBad  = "bad"  // The field cannot do what its mode is for.
	ProblemWarn = "warn" // It works, but something is not as it should be.
	ProblemWait = "wait" // Nothing is broken: the field waits for something that has not arrived yet.
)

// Problem is one thing that is wrong, or that the field waits for.
type Problem struct {
	Id     string   `json:"id"`
	Level  string   `json:"level"`
	Title  string   `json:"title"`
	Detail string   `json:"detail"`
	Steps  []string `json:"steps,omitempty"`
	// What a press on its button does, for FixProblem; no button when it is empty.
	FixLabel string `json:"fixLabel,omitempty"`
	// Asked before the fix, for one that belongs on the field computer only.
	Confirm string `json:"confirm,omitempty"`
	// The fix changes the switch: its button is held, like a mode's.
	Hold bool `json:"hold,omitempty"`
	// The tab that helps, or "internet" for the internet's guide.
	Tab      string `json:"tab,omitempty"`
	TabLabel string `json:"tabLabel,omitempty"`

	// The fix: address, adapter, switch-address, mode, field-radio, fms, network, robot-address or firewall; and what it takes.
	fix, value string
}

// AdapterState is one of this computer's network adapters.
type AdapterState struct {
	Name string
	// Its cable is in and the other end is on (or its Wi-Fi is joined).
	Plugged bool
	// IPv4 only: "10.0.100.5/24".
	Addresses []string
}

// elsewhere is the address that shows that an adapter's cable goes to some other network, one of a home or a school,
// or "". This computer may need that one for its internet.
func (adapter AdapterState) elsewhere(profile *Profile) string {
	for _, address := range adapter.Addresses {
		ip, _, err := net.ParseCIDR(address)
		if err != nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() || profile.fieldAddress(ip) {
			return ""
		}
	}
	return strings.Join(adapter.Addresses, ", ")
}

// fieldAddress says whether an address is on one of the networks this computer is on in some mode, or on a robot's.
func (profile *Profile) fieldAddress(ip net.IP) bool {
	for _, mode := range profile.Modes {
		for _, want := range append([]string{mode.Address.Ip + "/" + mode.Address.Mask}, mode.Address.Extra...) {
			address, mask, _ := strings.Cut(want, "/")
			own, parsed := net.ParseIP(address).To4(), net.ParseIP(mask).To4()
			if own != nil && parsed != nil && own.Mask(net.IPMask(parsed)).Equal(ip.Mask(net.IPMask(parsed))) {
				return true
			}
		}
	}
	team := profile.RobotRadio.TeamNumber
	return team > 0 && strings.HasPrefix(ip.String(), fmt.Sprintf("10.%d.%d.", team/100, team%100))
}

// radioGrace is how long a radio that has just stopped answering is taken to be starting again.
const radioGrace = 90 * time.Second

// problemFacts is what the problems are worked out from.
type problemFacts struct {
	profile *Profile
	mode    string
	// The mode the field was in, for what a mode needs while the radio cannot say which it is.
	likelyMode  string
	radio       RadioView
	radioStatus *RadioStatus
	addresses   []string
	adapters    []AdapterState
	fmsRunning  bool
	status      *FieldStatus
	statusErr   error
	health      []StationHealth
	links       map[string]*Link
	snapshot    *SwitchSnapshot
	internetErr string
	// This computer's own on the robot's network.
	robotAddresses []string
	// The app reads its switch by itself.
	switchReadable bool
	switchBehind   bool
	now            time.Time
	slowFacts
}

// slowFacts are the ones that take a while to find out, looked at now and then by watchProblems.
type slowFacts struct {
	firewallKnown, firewallOpen bool
	// Where the switch answers, when it does not at the address on Setup.
	switchElsewhere string
	// How the switch's VLANs differ from those of vlanMode, and the title of the mode they do match.
	vlanMode, vlanDifferences, vlanMatches string
	// Other computers on the field network that run the field app, by address, with their field's name.
	otherApps map[string]string
}

// The names of adapters a field cable never goes in: Wi-Fi, Bluetooth, and those programs make.
var notCableAdapters = []string{"wi-fi", "wifi", "wlan", "bluetooth", "vethernet", "virtual", "vmware", "vpn",
	"tailscale", "wireguard", "zerotier", "local area connection*", "loopback", "docker", "npcap", "tunnel"}

// MaybeCableAdapter says whether a field cable can go into the adapter with this name.
func MaybeCableAdapter(name string) bool {
	name = strings.ToLower(name)
	return !slices.ContainsFunc(notCableAdapters, func(part string) bool { return strings.Contains(name, part) })
}

// DescribeAdapters says of each adapter whether a cable is in it, for the list to choose from, and names the one the
// field's cable must be in when only one can be.
func DescribeAdapters(profile *Profile, adapters []AdapterState) (notes map[string]string, only string) {
	notes = map[string]string{}
	cabled := 0
	for _, adapter := range adapters {
		switch {
		case !MaybeCableAdapter(adapter.Name):
			notes[adapter.Name] = "not a cable"
		case adapter.Plugged && adapter.elsewhere(profile) != "":
			// Not counted: a computer with only its internet cable in has no field cable yet.
			notes[adapter.Name] = "cable is in, on another network: " + adapter.elsewhere(profile)
		case adapter.Plugged:
			notes[adapter.Name] = "cable is in"
			only = adapter.Name
			cabled++
		default:
			notes[adapter.Name] = "no cable"
		}
	}
	if cabled != 1 {
		only = ""
	}
	return notes, only
}

// findProblems lists what is wrong, the first one to fix first.
func findProblems(facts problemFacts) []Problem {
	var problems []Problem
	add := func(problem Problem) { problems = append(problems, problem) }
	profile := facts.profile
	mode := profile.Modes[facts.mode]
	likely := mode
	if likely == nil {
		likely = profile.Modes[facts.likelyMode]
	}

	// This computer's own cable and address first: without them it sees nothing of the field.
	cut := adapterProblem(facts, likely, add)
	if !cut {
		cut = addressProblem(facts, likely, add)
	}
	if !cut {
		cut = hardwareProblems(facts, mode, add)
	}
	if !cut {
		networkProblems(facts, mode, add)
	}
	if problem := robotAddressProblem(facts.robotAddresses, mode); problem != nil {
		add(*problem)
	}
	galaxiaProblems(facts, mode, add)
	if !cut {
		surroundingProblems(facts, add)
		if facts.radio.Reachable {
			waitingFor(facts, mode, add)
		}
	}
	slices.SortStableFunc(problems, func(a, b Problem) int { return problemOrder(a.Level) - problemOrder(b.Level) })
	return problems
}

func problemOrder(level string) int {
	return map[string]int{ProblemBad: 0, ProblemWarn: 1, ProblemWait: 2}[level]
}

// adapterProblem is about the network adapter the field's cable is in.
func adapterProblem(facts problemFacts, mode *ModeConfig, add func(Problem)) bool {
	name := facts.profile.Adapter
	found, plugged := false, false
	var others, elsewhere []string
	for _, adapter := range facts.adapters {
		switch {
		case adapter.Name == name:
			found, plugged = true, adapter.Plugged
		case adapter.Plugged && MaybeCableAdapter(adapter.Name) && adapter.elsewhere(facts.profile) != "":
			elsewhere = append(elsewhere, fmt.Sprintf("%q (%s)", adapter.Name, adapter.elsewhere(facts.profile)))
		case adapter.Plugged && MaybeCableAdapter(adapter.Name):
			others = append(others, adapter.Name)
		}
	}
	if found && plugged || len(facts.adapters) == 0 {
		return false
	}
	port := "the switch port for this computer"
	if number := facts.profile.Switch.Ports["fms"]; number > 0 {
		port = fmt.Sprintf("switch port %d", number)
	}
	problem := Problem{Id: "adapter", Level: ProblemBad, Tab: "setup", TabLabel: "Choose it on Setup"}
	if found {
		problem.Title = "The field cable is out of this computer"
		problem.Detail = fmt.Sprintf("Nothing answers on the network adapter %q, so this app cannot see the field.",
			name)
		problem.Steps = []string{
			fmt.Sprintf("Put the cable from %s into this computer. The small light beside the plug comes on.", port),
			"No light? Check that the switch has power, then try another cable.",
		}
		problem.Tab, problem.TabLabel = "", ""
	} else {
		problem.Title = "The field's network adapter is not on this computer"
		problem.Detail = fmt.Sprintf("There is no adapter called %q now. Windows gives a USB network adapter a new "+
			"name when it goes into another USB port.", name)
		if name == "" {
			problem.Title = "Choose the network adapter the field cable is in"
			problem.Detail = "This app does not know yet which of this computer's network plugs goes to the field."
		}
		problem.Steps = []string{
			fmt.Sprintf("Put the cable from %s into this computer.", port),
			"Choose the adapter it is in on Setup, or put the USB adapter back in the port it was in.",
		}
	}
	if len(others) == 1 {
		problem.Detail += fmt.Sprintf(" The adapter %q has a cable in it.", others[0])
		if !found {
			problem.Steps = nil
		}
		problem.fix, problem.value, problem.FixLabel = "adapter", others[0], "Use "+others[0]
	} else if len(others) == 0 && len(elsewhere) > 0 {
		problem.Detail += fmt.Sprintf(" The cable in %s goes to another network, not to the field.",
			strings.Join(elsewhere, " and "))
	}
	add(problem)
	return true
}

// addressProblem is about the addresses this computer has on the field network. It ends the search (true) when the
// field cannot be seen because of it.
func addressProblem(facts problemFacts, mode *ModeConfig, add func(Problem)) bool {
	if mode == nil {
		return false
	}
	missing := missingAddresses(mode.Address, facts.addresses)
	if len(missing) == 0 {
		return false
	}
	main := slices.Contains(missing, mode.Address.Ip)
	if name, ok := facts.otherApps[mode.Address.Ip]; ok && main {
		add(Problem{
			Id: "address", Level: ProblemBad, Title: "Another computer runs this field",
			Detail: fmt.Sprintf("Galaxia Field already runs at %s (%s). Two of them read and set the same switch and "+
				"radio, and each shows its own answer.", mode.Address.Ip, name),
			Steps: []string{"Use Galaxia Field on that computer, and close it here.",
				"On a driver station computer, start Galaxia Driver Station instead."},
		})
		return true
	}
	level, title := ProblemWarn, "This computer is missing one of its field addresses"
	if main {
		level, title = ProblemBad, "This computer does not have its field address"
	}
	have := nonEmpty(strings.Join(facts.addresses, ", "), "none")
	problem := Problem{
		Id: "address", Level: level, Title: title,
		Detail: fmt.Sprintf("%s needs %s on %s. It has %s now.", nonEmpty(mode.Title, "The field"),
			strings.Join(missing, " and "), nonEmpty(facts.profile.Adapter, "its adapter"), have),
		fix: "address", FixLabel: "Set the address",
		Confirm: fmt.Sprintf("Set this computer's address on %s to %s?\n\nOnly the field computer may have it: on "+
			"any other computer, press Cancel.", facts.profile.Adapter, mode.Address.Ip),
	}
	if facts.radio.Reachable {
		problem.Detail += " The radio still answers."
	}
	for _, adapter := range facts.adapters {
		if other := adapter.elsewhere(facts.profile); main && adapter.Name == facts.profile.Adapter && other != "" {
			// A first start on a computer whose only cable is its internet's.
			problem.Detail = fmt.Sprintf("The cable in %s goes to another network now (%s). %s needs %s on the adapter "+
				"that the field's cable is in.", adapter.Name, other, nonEmpty(mode.Title, "The field"),
				strings.Join(missing, " and "))
			problem.Steps = []string{"Is it this computer's internet? Then leave it, put the field's cable into another " +
				"network plug, and choose that one on Setup.",
				"Is it the field's cable? Then press the button."}
			problem.Confirm = fmt.Sprintf("Set this computer's address on %s to %s?\n\nIt is connected to another "+
				"network now (%s) and will leave it, with the internet if that came from there. Only the field computer "+
				"may have this address.", adapter.Name, mode.Address.Ip, other)
			problem.Tab, problem.TabLabel = "setup", "Choose it on Setup"
		}
	}
	add(problem)
	return main || !facts.radio.Reachable
}

// down says whether a link the app wants does not answer.
func down(link *Link) bool {
	return link != nil && (link.State == LinkTrying || link.State == LinkLost)
}

func (facts problemFacts) port(role string) *SwitchPort {
	number := facts.profile.Switch.Ports[role]
	if facts.snapshot == nil || number == 0 || down(facts.links["switch"]) {
		return nil
	}
	for i := range facts.snapshot.Ports {
		if facts.snapshot.Ports[i].Port == number {
			return &facts.snapshot.Ports[i]
		}
	}
	return nil
}

// hardwareProblems is about the switch and the field radio answering at all.
func hardwareProblems(facts problemFacts, mode *ModeConfig, add func(Problem)) bool {
	profile := facts.profile
	silent := facts.switchReadable && down(facts.links["switch"])
	radioLink := facts.links["radio"]
	fmsPort := profile.Switch.Ports["fms"]
	if silent && !facts.radio.Reachable && facts.switchElsewhere == "" {
		add(Problem{
			Id: "field", Level: ProblemBad, Title: "Neither the switch nor the field radio answers",
			Detail: "This computer has its cable and address, but nothing on the field replies.",
			Steps: []string{
				"Check that the switch has power: its lights are on.",
				fmt.Sprintf("Check that this computer's cable is in switch port %d.", fmsPort),
				fmt.Sprintf("Check that the field radio has power and its cable is in %s.", radioPortText(profile)),
				"Just switched on? Give the switch and the radio two minutes.",
			},
		})
		return true
	}
	if silent {
		problem := Problem{
			Id: "switch", Level: ProblemWarn, Title: "The switch does not answer at " + profile.Switch.Address,
			Detail: "Until it does, the map cannot show the ports, and a mode change cannot set them.",
			Steps: []string{
				"Open the switch's address on Setup and compare it with the one on the switch's own page (System, IP).",
				"A switch put back to its factory settings is at 192.168.2.10.",
				"Check that SNMP is on, on the switch's page.",
			},
			Tab: "setup", TabLabel: "Open Setup",
		}
		if facts.switchElsewhere != "" {
			problem.Title = "The switch is at another address"
			problem.Detail = fmt.Sprintf("Setup says %s, but it answers at %s.", profile.Switch.Address,
				facts.switchElsewhere)
			problem.Steps = nil
			problem.fix, problem.value = "switch-address", facts.switchElsewhere
			problem.FixLabel = "Use " + facts.switchElsewhere
		}
		add(problem)
	}
	if !facts.radio.Reachable {
		add(radioSilent(facts, radioLink))
		return false
	}
	if mode == nil {
		add(Problem{
			Id: "radio-firmware", Level: ProblemBad, Title: "The field radio is in none of the field's modes",
			Detail: fmt.Sprintf("It answers at %s with %s %s, which no mode uses.", facts.radio.Address,
				strings.ToLower(facts.radio.Firmware), facts.radio.Version),
			Steps: []string{"Hold the mode you want below: the change puts the right firmware on the radio.",
				"The change stops at the radio? The Radio tab says which firmware file is missing."},
		})
	}
	return false
}

func radioSilent(facts problemFacts, link *Link) Problem {
	where := radioPortText(facts.profile)
	problem := Problem{Id: "radio", Level: ProblemBad, Title: "The field radio does not answer",
		Detail: "Robots cannot connect until it does."}
	port := facts.port("ap")
	switch {
	case port != nil && !port.Enabled:
		problem.Detail = fmt.Sprintf("%s, where its cable goes, is turned off in the switch.", capitalize(where))
		problem.Steps = []string{"Turn the port on, on the Network tab, and press Apply to switch."}
		problem.Tab, problem.TabLabel = "network", "Open Network"
	case port != nil && !port.Up:
		problem.Title = "The field radio is off or unplugged"
		problem.Detail = fmt.Sprintf("Nothing is on at the other end of %s.", where)
		problem.Steps = []string{"Check the radio's power: its lights are on.",
			fmt.Sprintf("Check its cable, from the radio to %s.", where)}
	case link != nil && link.State == LinkLost && facts.now.Sub(link.Since) < radioGrace:
		problem.Level, problem.Title = ProblemWait, "The field radio is starting"
		problem.Detail = "It answered a moment ago. It takes a minute or two to come back after it is switched on or set."
	default:
		problem.Steps = []string{
			"Just switched on? It takes two minutes to answer.",
			fmt.Sprintf("Check its power, and that its cable is in %s.", where),
			"Switch it off, wait ten seconds, and switch it on again.",
		}
		if port != nil {
			problem.Detail = fmt.Sprintf("Its cable in %s is fine and it has power, but its page does not answer.", where)
			problem.Steps = []string{problem.Steps[0], problem.Steps[2]}
		}
	}
	return problem
}

// networkProblems is about the switch and the radio answering, but not being set as the mode needs.
func networkProblems(facts problemFacts, mode *ModeConfig, add func(Problem)) {
	if mode == nil {
		return
	}
	if facts.vlanMode == facts.mode && facts.vlanDifferences != "" && !down(facts.links["switch"]) {
		detail := "Robots or driver stations may not reach each other. Different now: " + facts.vlanDifferences + "."
		if facts.vlanMatches != "" {
			detail = fmt.Sprintf("Its ports are set for %s, but the radio is in %s, so driver stations do not reach "+
				"their robots.", facts.vlanMatches, mode.Title)
		}
		add(Problem{Id: "vlans", Level: ProblemBad, Title: "The switch is not set for " + mode.Title, Detail: detail,
			fix: "mode", value: facts.mode, FixLabel: "Hold to set the switch", Hold: true,
			Tab: "network", TabLabel: "See the ports"})
	} else if facts.switchBehind && facts.vlanMode == "" {
		add(Problem{Id: "vlans", Level: ProblemWarn, Title: "The switch was last set for another mode",
			Detail: fmt.Sprintf("The radio is in %s, but this app last set the switch's ports for a mode that "+
				"differs.", mode.Title),
			fix: "mode", value: facts.mode, FixLabel: "Hold to set the switch", Hold: true})
	}
	if mode.Radio.TeamAccessPoint != nil && mode.Radio.TeamAccessPoint.WpaKey6 == "" {
		add(Problem{Id: "robot-key", Level: ProblemWarn, Title: "The robot's Wi-Fi key is not saved in this app",
			Detail: "Without it, a change to " + mode.Title + " stops at the field radio.",
			Steps:  []string{"Type the team number and the 6 GHz key your robot's radio has on the Radio tab, and save."},
			Tab:    "radio", TabLabel: "Open Radio"})
	}
	status := facts.radioStatus
	robot := facts.profile.RobotRadio
	if mode.Radio.TeamAccessPoint == nil || status == nil || status.IsAccessPointFirmware() || !robot.Ready() {
		return
	}
	problem := Problem{Id: "field-radio", Level: ProblemBad, fix: "field-radio", FixLabel: "Set the field radio",
		Tab: "radio", TabLabel: "Open Radio", Confirm: "Set the field radio for your robot now?\n\nIt restarts, and " +
			"a robot that is connected drops for a minute."}
	same := status.NetworkStatus6.KeyIs(robot.WpaKey6)
	switch {
	case status.Mode != "TEAM_ACCESS_POINT":
		problem.Title = "The field radio is not an access point"
		problem.Detail = "It is set up as a robot's radio, so your robot has nothing to join."
	case status.TeamNumber != robot.TeamNumber:
		problem.Title = fmt.Sprintf("The field radio is set for team %d", status.TeamNumber)
		problem.Detail = fmt.Sprintf("Your robot is team %d, so it does not join.", robot.TeamNumber)
	case same != nil && !*same:
		problem.Title = "The field radio has another Wi-Fi key than your robot"
		problem.Detail = "The Radio tab has the key your robot was set with. The field radio has a different one."
	default:
		return
	}
	add(problem)
}

// galaxiaProblems is about Galaxia FMS on this computer, which no field cable is needed for.
func galaxiaProblems(facts problemFacts, mode *ModeConfig, add func(Problem)) {
	if mode != nil && mode.Fms == "start" {
		switch {
		case !facts.fmsRunning:
			add(Problem{Id: "fms", Level: ProblemBad, Title: "Galaxia FMS is not running",
				Detail: mode.Title + " needs it: driver stations connect to it.", fix: "fms",
				FixLabel: "Start Galaxia"})
		case facts.statusErr != nil:
			add(Problem{Id: "fms-login", Level: ProblemWarn, Title: "Galaxia FMS does not let this app in",
				Detail: capitalize(facts.statusErr.Error()), Tab: "setup", TabLabel: "Open Setup"})
		case facts.status != nil && (facts.status.SwitchManaged || !facts.status.AccessPointConfigured ||
			facts.status.AccessPointAddress != mode.Radio.Address):
			problem := Problem{Id: "network", Level: ProblemBad, Title: "Galaxia is not set up for this field's radio",
				Detail: "Galaxia does not set the radio for each match, so robots cannot join their team's network.",
				fix:    "network", value: facts.mode, FixLabel: "Set it up"}
			if facts.status.SwitchManaged {
				problem.Detail = "Its Layer 3 switch setting is on, which sends this switch commands it does not know."
			} else if facts.status.AccessPointConfigured {
				problem.Detail = fmt.Sprintf("Galaxia looks for the radio at %s. It is at %s.",
					facts.status.AccessPointAddress, mode.Radio.Address)
			}
			add(problem)
		}
	}
	if facts.firewallKnown && !facts.firewallOpen {
		add(Problem{Id: "firewall", Level: ProblemWarn, Title: "Windows may block the field from this computer",
			Detail: "The firewall has no rule for Galaxia, so driver stations, phones and field devices may not " +
				"reach it.", fix: "firewall", FixLabel: "Open the firewall"})
	}
}

// surroundingProblems is about what works beside the field: the devices' Wi-Fi, the internet, another field app.
func surroundingProblems(facts problemFacts, add func(Problem)) {
	for _, address := range sortedKeys(facts.otherApps) {
		add(Problem{Id: "other-app-" + address, Level: ProblemWarn, Title: "Galaxia Field also runs at " + address,
			Detail: "Two of them read and set the same switch and radio, and each shows its own answer.",
			Steps:  []string{"Close Galaxia Field on that computer. A driver station needs only Galaxia Driver Station."}})
	}
	if link := facts.links["devices-ap"]; down(link) {
		add(Problem{Id: "devices-ap", Level: ProblemWarn, Title: "The field Wi-Fi router is off or unplugged",
			Detail: fmt.Sprintf("%s. Phones, tablets and field devices have no Wi-Fi.", strings.TrimSuffix(link.Error, ".")),
			Steps: []string{"Check the router's power.",
				fmt.Sprintf("Check its cable, from the router's LAN side to switch port %d.",
					facts.profile.Switch.Ports["devices"])}})
	}
	if facts.internetErr != "" {
		add(Problem{Id: "internet", Level: ProblemWarn, Title: "The internet is not working",
			Detail: facts.internetErr, Tab: "internet", TabLabel: "Find out why"})
	}
}

// waitingFor is what the field waits for with nothing broken: robots that have not connected yet.
func waitingFor(facts problemFacts, mode *ModeConfig, add func(Problem)) {
	if mode == nil {
		return
	}
	if link := facts.links["robot-team"]; down(link) {
		add(Problem{Id: "robot-team", Level: ProblemWait, Title: link.Name + " is not connected",
			Detail: "The field radio is ready for it.",
			Steps: []string{"Switch the robot on and give its radio two minutes.",
				"Still nothing? The robot's radio may have another team number or key: program it on the Radio tab."},
			Tab: "radio", TabLabel: "Open Radio"})
	}
	if mode.Fms != "start" || !facts.fmsRunning {
		return
	}
	for _, station := range facts.health {
		link := facts.links["robot-"+station.Station]
		if station.Team == 0 || station.Bypassed || station.RobotLinked || !down(link) {
			continue
		}
		role := stationIds[station.Station]
		problem := Problem{Id: "robot-" + station.Station, Level: ProblemWait}
		port := facts.profile.Switch.Ports[role]
		switch {
		case !station.DriverStation && !mode.DriverStationsInControl():
			problem.Title = fmt.Sprintf("%s: team %d's driver station is not connected", StationTitle(role), station.Team)
			problem.Detail = fmt.Sprintf("Its computer goes in switch port %d, with the FIRST Driver Station open and "+
				"set to team %d.", port, station.Team)
			if read := facts.port(role); read != nil && !read.Up {
				problem.Detail = fmt.Sprintf("Nothing is plugged into switch port %d.", port)
				problem.Steps = []string{fmt.Sprintf("Plug that computer into switch port %d.", port)}
			}
		case !station.RadioLinked:
			problem.Title = fmt.Sprintf("%s: robot %d's radio is not connected", StationTitle(role), station.Team)
			problem.Detail = "Switch the robot on and give its radio two minutes. If it never joins, its key is not " +
				"the one Galaxia has for the team."
			problem.Tab, problem.TabLabel = "radio", "Open Radio"
		default:
			problem.Title = fmt.Sprintf("%s: robot %d is on, but its code does not answer", StationTitle(role),
				station.Team)
			problem.Detail = "The radio is connected. Wait for the robot's computer to start; if it has been up for a " +
				"minute, put robot code on it."
		}
		add(problem)
	}
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// problemWatch is what the controller keeps between looks for problems.
type problemWatch struct {
	mutex sync.Mutex
	slow  slowFacts
	// The field has been changed since vlans was read. Guarded by mutex.
	stale bool
	vlans vlanLook
	// When each computer on the field network was last asked in vain whether it runs a field app.
	asked map[string]time.Time
	// Asks watchProblems to look again now, after a fix.
	again chan struct{}
}

// vlanLook is the last read of the switch's VLANs, and when the next one is due. Only watchProblems uses it.
type vlanLook struct {
	address, mode string
	answers       bool
	vlans         *SwitchVlans
	next          time.Time
	failed        int
}

const (
	slowLook = 30 * time.Second
	// VLANs that are right are read less often, and so is a switch, or whatever is at its other addresses, that does
	// not answer: every read costs an old switch some of its small processor.
	vlansRightFor = 2 * time.Minute
	longestPause  = 5 * time.Minute
	// A computer that runs no field app is not asked again for a while.
	askAgainAfter = 5 * time.Minute
)

// backOff is the pause after so many failures in a row: half a minute, then twice as long each time.
func backOff(failed int) time.Duration {
	pause := slowLook
	for ; failed > 1 && pause < longestPause; failed-- {
		pause *= 2
	}
	return min(pause, longestPause)
}

// lookForProblems works out the problems from one look at the field.
func (controller *Controller) lookForProblems(mode string, radio RadioView, radioStatus *RadioStatus,
	addresses []string, fmsRunning bool, status *FieldStatus, statusErr error, health []StationHealth,
	internetErr string) []Problem {
	controller.problems.mutex.Lock()
	slow := controller.problems.slow
	controller.problems.mutex.Unlock()
	given, byHand := controller.robotNetworkAddresses()
	onRobot := slices.DeleteFunc(append(given, byHand...), func(ip string) bool {
		return controller.Profile.Modes[mode] != nil && controller.Profile.Modes[mode].Address.configured(ip)
	})
	controller.mutex.Lock()
	facts := problemFacts{profile: controller.Profile, mode: mode, likelyMode: controller.lastSwitchMode, radio: radio,
		radioStatus: radioStatus, addresses: addresses, fmsRunning: fmsRunning, status: status, statusErr: statusErr,
		health: health, links: controller.linksLocked(), snapshot: controller.network.snapshot,
		internetErr: internetErr, switchBehind: switchBehind(controller.Profile, mode, controller.lastSwitchMode),
		now: time.Now(), robotAddresses: onRobot, slowFacts: slow}
	changing := controller.busyLocked() != nil
	controller.mutex.Unlock()
	if changing {
		// The change says what it does step by step; the field between two modes is not a problem.
		return nil
	}
	if facts.likelyMode == "" {
		// A new profile: every mode of a field gives this computer the same address, as a rule.
		if ids := controller.Profile.ModeIds(); len(ids) > 0 {
			facts.likelyMode = ids[0]
		}
	}
	facts.switchReadable = controller.switchReadable()
	facts.adapters = controller.Hardware.AdapterStates()
	return findProblems(facts)
}

// watchProblems finds out what takes a while, every half minute and after a fix. It only reads.
func (controller *Controller) watchProblems(ctx context.Context) {
	firewallChecked := time.Time{}
	for {
		wait := slowLook
		if controller.Busy() {
			wait = time.Second
		} else {
			lookFirewall := time.Since(firewallChecked) > time.Minute
			controller.findSlowFacts(ctx, lookFirewall)
			if lookFirewall {
				firewallChecked = time.Now()
			}
			if look := controller.problems.vlans; look.address != "" && look.next.IsZero() {
				wait = 2 * time.Second // The app has just started, and has not heard yet whether the switch is there.
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-controller.problems.again:
			firewallChecked = time.Time{}
		case <-time.After(wait):
		}
	}
}

// lookAgain has watchProblems look at everything now: what it read before a change says nothing about the field after.
func (controller *Controller) lookAgain() {
	controller.problems.mutex.Lock()
	controller.problems.stale = true
	controller.problems.slow.vlanMode = ""
	controller.problems.mutex.Unlock()
	select {
	case controller.problems.again <- struct{}{}:
	default:
	}
}

// switchState is what watchSwitch, which asks the switch every few seconds anyway, last found.
func (controller *Controller) switchState() string {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	if link := controller.links["switch"]; link != nil {
		return link.State
	}
	return LinkOff
}

func (controller *Controller) findSlowFacts(ctx context.Context, firewall bool) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	hardware := controller.Hardware
	controller.problems.mutex.Lock()
	slow := controller.problems.slow
	if controller.problems.stale {
		controller.problems.stale, controller.problems.vlans = false, vlanLook{}
	}
	controller.problems.mutex.Unlock()
	if firewall {
		open, err := hardware.FirewallOpen(ctx)
		slow.firewallKnown, slow.firewallOpen = err == nil, open
	}
	state := controller.State()

	controller.lookAtVlans(ctx, state.Mode, &slow)
	slow.otherApps = controller.otherFieldApps(ctx, state)
	controller.problems.mutex.Lock()
	controller.problems.slow = slow
	controller.problems.mutex.Unlock()
}

// lookAtVlans compares the switch's VLANs with the mode's, and looks for a switch that is not where Setup says.
func (controller *Controller) lookAtVlans(ctx context.Context, mode string, slow *slowFacts) {
	profile, hardware, look := controller.Profile, controller.Hardware, &controller.problems.vlans
	reader, ok := hardware.Switch().(vlanReader)
	if !ok || !controller.switchReadable() {
		*look = vlanLook{}
		slow.switchElsewhere, slow.vlanMode, slow.vlanDifferences, slow.vlanMatches = "", "", "", ""
		return
	}
	if look.address != profile.Switch.Address || look.mode != mode {
		*look = vlanLook{address: profile.Switch.Address, mode: mode}
		slow.switchElsewhere = ""
	}
	state := controller.switchState()
	if state == LinkOff {
		return // Not asked yet.
	}
	if answers := state == LinkConnected; answers != look.answers {
		// It is back, or gone: the pauses of before no longer count.
		look.answers, look.next, look.failed = answers, time.Time{}, 0
	}
	if !time.Now().Before(look.next) {
		look.vlans, slow.switchElsewhere = nil, ""
		if look.answers {
			look.vlans, _ = reader.ReadVlans(ctx)
		} else {
			slow.switchElsewhere = hardware.FindSwitch(ctx, otherSwitchAddresses(profile))
		}
		look.failed++
		if look.vlans != nil || slow.switchElsewhere != "" {
			look.failed = 0
		}
		look.next = time.Now().Add(backOff(look.failed))
		if look.vlans != nil && look.vlans.differencesFrom(profile, mode) == "" {
			look.next = time.Now().Add(vlansRightFor)
		}
	}

	slow.vlanMode, slow.vlanDifferences, slow.vlanMatches = "", "", ""
	if look.vlans == nil || profile.Modes[mode] == nil || len(profile.Modes[mode].Switch.Ports) == 0 {
		return
	}
	slow.vlanMode = mode
	slow.vlanDifferences = look.vlans.differencesFrom(profile, mode)
	if slow.vlanDifferences == "" {
		return
	}
	for _, id := range profile.ModeIds() {
		if look.vlans.differencesFrom(profile, id) == "" {
			slow.vlanMatches = profile.Modes[id].Title
			return
		}
	}
}

// SwitchNotes says what a mode change leaves alone on the switch, from what it has now, or why it would stop.
func (controller *Controller) SwitchNotes(ctx context.Context, modeId string) []string {
	reader, ok := controller.Hardware.Switch().(vlanReader)
	if !ok || !controller.switchReadable() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	current, err := reader.ReadVlans(ctx)
	if err != nil {
		return []string{"The switch does not answer now. When it does, a port in a VLAN that Galaxia did not set up " +
			"stays there."}
	}
	plan := planHP1700(controller.Profile, modeId, current)
	notes := plan.notes()
	if refusal := plan.refusal(controller.Profile); refusal != nil {
		notes = append(notes, "This change would stop: "+refusal.Error()+".")
	}
	return notes
}

// otherSwitchAddresses is where else a ProCurve 1700 may be: this field's usual address and the factory's.
func otherSwitchAddresses(profile *Profile) []string {
	return slices.DeleteFunc([]string{"10.0.100.3", "192.168.2.10"},
		func(address string) bool { return address == profile.Switch.Address })
}

// otherFieldApps asks the field computer's address, when it is not this computer's, and the computers this one has
// talked to on the field network, whether they run the field app too.
func (controller *Controller) otherFieldApps(ctx context.Context, state FieldState) map[string]string {
	own := map[string]bool{}
	for _, address := range state.Computer.Addresses {
		own[strings.Split(address, "/")[0]] = true
	}
	ask := map[string]bool{}
	for _, mode := range controller.Profile.Modes {
		if ip := mode.Address.Ip; ip != "" && !own[ip] {
			ask[ip] = true
		}
	}
	asked := controller.problems.asked
	maps.DeleteFunc(asked, func(_ string, at time.Time) bool { return time.Since(at) > askAgainAfter })
	network := controller.Profile.fieldNetwork()
	neighbors, _ := controller.Hardware.Neighbors(ctx)
	for _, neighbor := range neighbors {
		if network != nil && network.Contains(net.ParseIP(neighbor.Ip)) && !own[neighbor.Ip] &&
			asked[neighbor.Ip].IsZero() && len(ask) < 40 {
			ask[neighbor.Ip] = true
		}
	}
	found := map[string]string{}
	var mutex sync.Mutex
	var group sync.WaitGroup
	for ip := range ask {
		group.Add(1)
		go func() {
			defer group.Done()
			askCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			name, ok := controller.Hardware.FieldAppAt(askCtx, ip)
			mutex.Lock()
			defer mutex.Unlock()
			if ok {
				found[ip] = nonEmpty(name, "no name")
			} else {
				asked[ip] = time.Now()
			}
		}()
	}
	group.Wait()
	return found
}

// FixProblem does what a problem's button says. It only runs on a press, and only while the problem is there.
func (controller *Controller) FixProblem(ctx context.Context, id string) error {
	controller.mutex.Lock()
	var problem *Problem
	for i := range controller.state.Problems {
		if controller.state.Problems[i].Id == id {
			copied := controller.state.Problems[i]
			problem = &copied
		}
	}
	busy := controller.busyLocked()
	if controller.held {
		busy = errHeld
	}
	mode := controller.state.Mode
	if controller.Profile.Modes[mode] == nil {
		mode = nonEmpty(controller.lastSwitchMode, mode)
	}
	controller.mutex.Unlock()
	switch {
	case problem == nil:
		return errors.New("this is not a problem any more: look at the list again")
	case problem.fix == "":
		return errors.New("the app cannot fix this by itself: follow the steps")
	case busy != nil:
		return busy
	}
	switch problem.fix {
	case "address", "adapter", "switch-address", "field-radio", "mode", "network":
		// Each of these may cut robots off for a moment. Not knowing whether a match runs is not the same as none.
		running, err := controller.liveMatchState()
		if err != nil {
			return fmt.Errorf("Galaxia is running, but the field app cannot tell whether a match is under way, so "+
				"nothing was changed (%v)", err)
		}
		if running {
			return errors.New("a match is running in Galaxia: wait for it to end")
		}
	}
	log.Printf("Fixing %q (%s) from the Field tab", problem.Title, problem.fix)
	if err := controller.fixProblem(ctx, problem, mode); err != nil {
		return err
	}
	switch problem.fix {
	case "address", "adapter", "switch-address":
		// That the switch did not answer over the old way to it says nothing any more, until it has been asked again.
		controller.linkUpdate(func(all links, now time.Time) {
			if link := all["switch"]; down(link) {
				link.off("Not asked yet since the change", now)
			}
		})
	}
	controller.lookAgain()
	if problem.fix != "mode" {
		controller.Refresh(ctx)
	}
	return nil
}

func (controller *Controller) fixProblem(ctx context.Context, problem *Problem, modeId string) error {
	profile := controller.Profile
	switch problem.fix {
	case "address":
		mode := profile.Modes[modeId]
		if mode == nil {
			ids := profile.ModeIds()
			if len(ids) == 0 {
				return errors.New("the field has no modes: look at Setup")
			}
			mode = profile.Modes[ids[0]]
		}
		// The way to the robot has an address of its own on the adapter, which setting the adapter takes away.
		controller.Access.relay.shut(ctx, "this computer's address is being set")
		return controller.Hardware.SetAddress(ctx, profile.Adapter, mode.Address)
	case "adapter":
		profile.Adapter = problem.value
		return profile.Save()
	case "switch-address":
		profile.Switch.Address = problem.value
		return profile.Save()
	case "mode":
		return controller.Start(problem.value)
	case "field-radio":
		return controller.ApplyFieldRadio(ctx)
	case "fms":
		return controller.Hardware.StartFms(ctx)
	case "robot-address":
		return controller.leaveRobotNetwork(ctx, true)
	case "network", "firewall":
		if err := controller.Fix(ctx, problem.value, problem.fix); err != nil {
			return err
		}
		if problem.fix == "firewall" {
			// Known at once, rather than at the next look.
			controller.problems.mutex.Lock()
			controller.problems.slow.firewallOpen = true
			controller.problems.mutex.Unlock()
		}
		return nil
	}
	return fmt.Errorf("there is no fix %q", problem.fix)
}
