// Who may do what from each switch port and device on the field network, set from the Network tab's map.
//
// Two layers, because they are enforced in two places:
//   - The network a port is on, enforced by the switch: the field network (the FMS, Galaxia, field devices), one
//     station's network (that station's robot, and the FMS through the access point, as a driver station has), the
//     network of a team's robot wherever the team plays (the app moves the port when a match puts the team in
//     another station), a VLAN of its own with nothing else on it, or the port switched off.
//   - What a computer may do in Galaxia and in this app, enforced by them by its address: kept out, or let in as a
//     role without logging in, and kept out of, watching or controlling the field app. The map works out each
//     computer's address from the switch's MAC table and this computer's ARP table.
//
// Rules are kept per port, and per device (by MAC address) for what Galaxia and this app let it do, which wins over
// its port's: the field devices' Wi-Fi is one port with many devices behind it.

package fieldctl

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// The network choices for a port.
const (
	NetworkLeave    = ""         // The mode decides, as for any port without a rule.
	NetworkField    = "field"    // The FMS's network: Galaxia, field devices, phones.
	NetworkStation  = "station"  // One station's network: its robot, and the FMS as a driver station sees it.
	NetworkTeam     = "team"     // The network of whichever station a team is in.
	NetworkIsolated = "isolated" // A VLAN with no other port in it.
	NetworkOff      = "off"      // The port is switched off.
	NetworkInternet = "internet" // The venue's internet, and nothing on the field (see internet.go).
)

// The internet choices for a phone or tablet on the field devices' Wi-Fi: empty follows Setup → Internet.
var InternetAccessChoices = []string{"", "allow", "block"}

// The Galaxia choices: empty leaves it to logins, "blocked" keeps the computer out, a role lets it in as that role.
var GalaxiaAccessChoices = []string{"", "blocked", "read-only", "referee", "scorer", "admin"}

// The field app choices: empty lets it watch, as anyone on the network can; "blocked" keeps it out; "control"
// lets it change modes, undo and run the timer without the field key, as the driver station app does with it.
var FieldAppAccessChoices = []string{"", "blocked", "control"}

// DefaultIsolatedVlan carries the ports cut off from everything.
const DefaultIsolatedVlan = 999

// NetworkSettings is every rule on the map.
type NetworkSettings struct {
	// The VLAN of isolated ports; 0 is DefaultIsolatedVlan.
	IsolatedVlan int `yaml:"isolated_vlan,omitempty" json:"isolatedVlan"`
	// Ports by number.
	Ports map[int]*PortAccess `yaml:"ports,omitempty" json:"ports"`
	// Devices by MAC address, lowercase with colons.
	Devices map[string]*Access `yaml:"devices,omitempty" json:"devices"`
	// The computers whose guard was let in, by its key; see computers.go.
	Guards map[string]*GuardedComputer `yaml:"guards,omitempty" json:"guards,omitempty"`
	// The driver station apps that were let in, by their key; see driverstations.go.
	DriverStations map[string]*KnownStation `yaml:"driver_stations,omitempty" json:"driverStations,omitempty"`
	// The computers that were let in to the robot, by their key; the keys of those that were refused or taken off; and
	// the MAC addresses that are still to come off the robot's own list. See joining.go.
	RobotComputers map[string]*RobotComputer `yaml:"robot_computers,omitempty" json:"robotComputers,omitempty"`
	RobotSentAway  []string                  `yaml:"robot_sent_away,omitempty" json:"robotSentAway,omitempty"`
	RobotLeaving   []string                  `yaml:"robot_leaving,omitempty" json:"robotLeaving,omitempty"`
}

// Access is what a computer may do in Galaxia and in this app.
type Access struct {
	// What to call it on the map, in Galaxia (as who is logged in) and in the app.
	Name     string `yaml:"name,omitempty" json:"name"`
	Galaxia  string `yaml:"galaxia,omitempty" json:"galaxia"`
	FieldApp string `yaml:"field_app,omitempty" json:"fieldApp"`
	// For a phone or tablet on the field devices' Wi-Fi: "allow" or "block" the internet while it is on; empty
	// follows Setup → Internet. See internet.go.
	Internet string `yaml:"internet,omitempty" json:"internet"`
	// The shared folder on this computer: "read", "write", or "none" to keep a device out that its port lets in;
	// empty follows the port, and a port without it has no access. See share.go.
	Share string `yaml:"share,omitempty" json:"share"`
	// Which other computers may open this one: empty leaves it as Windows has it, "none" keeps them all out, and
	// "chosen" lets in only those in ComputersFrom, by MAC address with commas between. The computer itself keeps
	// it, with galaxia-guard: see computers.go. Only for a device, never for a port.
	Computers     string `yaml:"computers,omitempty" json:"computers"`
	ComputersFrom string `yaml:"computers_from,omitempty" json:"computersFrom"`
	// Who may look at the live cameras of this computer, which collects them: MAC addresses with commas between, and
	// CamerasField for this app's own computer. Its guard hands the list to the camera program.
	CamerasFrom string `yaml:"cameras_from,omitempty" json:"camerasFrom"`
	// When what the device was given or kept from ends by itself, as 2027-01-31T18:00:00Z; empty for never. Its name
	// and who may open it or look at its cameras stay. Only for a device.
	Until string `yaml:"until,omitempty" json:"until"`
}

// lasting is the part of a rule that stays when its time is over.
func (access Access) lasting() Access {
	return Access{Name: access.Name, Computers: access.Computers, ComputersFrom: access.ComputersFrom,
		CamerasFrom: access.CamerasFrom}
}

// forever is the rule without its end.
func (access Access) forever() Access {
	access.Until = ""
	return access
}

// at is the rule as it counts at a moment.
func (access Access) at(now time.Time) Access {
	if until, err := time.Parse(time.RFC3339, access.Until); err == nil && !now.Before(until) {
		return access.lasting()
	}
	return access
}

// PortAccess is one port's rule.
type PortAccess struct {
	Access  `yaml:",inline"`
	Network string `yaml:"network,omitempty" json:"network"`
	// For NetworkStation: red1..blue3.
	Station string `yaml:"station,omitempty" json:"station"`
	// For NetworkTeam.
	Team int `yaml:"team,omitempty" json:"team"`
}

// networkMutex guards every profile's Network and team stations, which the map's handlers change while mode
// changes and refreshes read them.
var networkMutex sync.Mutex

// teamStations is where each team plays in the loaded match, for ports that follow a team. It is the app's to know,
// never saved.
var teamStations = map[int]string{}

func (settings *NetworkSettings) isolatedVlan() int {
	if settings.IsolatedVlan > 0 {
		return settings.IsolatedVlan
	}
	return DefaultIsolatedVlan
}

// NetworkRules returns a copy of the rules as they count now, safe to read while they change.
func (profile *Profile) NetworkRules() NetworkSettings {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	copied := NetworkSettings{IsolatedVlan: profile.Network.IsolatedVlan, Ports: map[int]*PortAccess{},
		Devices: map[string]*Access{}}
	for port, rule := range profile.Network.Ports {
		value := *rule
		copied.Ports[port] = &value
	}
	for mac, rule := range profile.Network.Devices {
		if value := rule.at(time.Now()); value != (Access{}) {
			copied.Devices[mac] = &value
		}
	}
	for key, known := range profile.Network.Guards {
		if known != nil {
			value := *known
			if copied.Guards == nil {
				copied.Guards = map[string]*GuardedComputer{}
			}
			copied.Guards[key] = &value
		}
	}
	for key, known := range profile.Network.DriverStations {
		if known != nil {
			value := *known
			if copied.DriverStations == nil {
				copied.DriverStations = map[string]*KnownStation{}
			}
			copied.DriverStations[key] = &value
		}
	}
	for key, known := range profile.Network.RobotComputers {
		if known != nil {
			value := *known
			if copied.RobotComputers == nil {
				copied.RobotComputers = map[string]*RobotComputer{}
			}
			copied.RobotComputers[key] = &value
		}
	}
	copied.RobotSentAway = slices.Clone(profile.Network.RobotSentAway)
	copied.RobotLeaving = slices.Clone(profile.Network.RobotLeaving)
	return copied
}

// SetPortAccess sets one port's rule; nil, or a rule that says nothing, removes it.
func (profile *Profile) SetPortAccess(port int, rule *PortAccess) error {
	if rule != nil {
		rule.Name = strings.TrimSpace(rule.Name)
		if *rule == (PortAccess{}) {
			rule = nil
		}
	}
	networkMutex.Lock()
	previous := profile.Network.Ports[port]
	if profile.Network.Ports == nil {
		profile.Network.Ports = map[int]*PortAccess{}
	}
	if rule == nil {
		delete(profile.Network.Ports, port)
	} else {
		profile.Network.Ports[port] = rule
	}
	networkMutex.Unlock()
	if problems := profile.validateNetwork(); len(problems) > 0 {
		networkMutex.Lock()
		if previous == nil {
			delete(profile.Network.Ports, port)
		} else {
			profile.Network.Ports[port] = previous
		}
		networkMutex.Unlock()
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// SetDeviceAccess sets one device's rule by its MAC address; nil, or a rule that says nothing, removes it.
func (profile *Profile) SetDeviceAccess(mac string, rule *Access) error {
	normalized := NormalizeMac(mac)
	if normalized == "" {
		return fmt.Errorf("%q is not a MAC address", mac)
	}
	if rule != nil {
		rule.Name = strings.TrimSpace(rule.Name)
		rule.ComputersFrom, rule.CamerasFrom = tidyMacs(rule.ComputersFrom), tidyMacs(rule.CamerasFrom)
		if rule.lasting() == rule.forever() {
			rule.Until = ""
		}
		if problem := validateAccess("device "+normalized, *rule); problem != "" {
			return fmt.Errorf("%s", problem)
		}
		if *rule == (Access{}) {
			rule = nil
		}
	}
	networkMutex.Lock()
	defer networkMutex.Unlock()
	if profile.Network.Devices == nil {
		profile.Network.Devices = map[string]*Access{}
	}
	if rule == nil {
		delete(profile.Network.Devices, normalized)
	} else {
		profile.Network.Devices[normalized] = rule
	}
	return nil
}

// endRules takes out what is over, and reports whether there was any.
func (profile *Profile) endRules(now time.Time) bool {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	ended := false
	for mac, rule := range profile.Network.Devices {
		if left := rule.at(now); left != *rule {
			ended = true
			if left == (Access{}) {
				delete(profile.Network.Devices, mac)
			} else {
				profile.Network.Devices[mac] = &left
			}
		}
	}
	return ended
}

// SetTeamStations records where each team plays now, and reports whether a port that follows a team has to move.
func (profile *Profile) SetTeamStations(stations map[int]string) bool {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	moved := false
	for _, rule := range profile.Network.Ports {
		if rule.Network == NetworkTeam && stations[rule.Team] != teamStations[rule.Team] && stations[rule.Team] != "" {
			moved = true
		}
	}
	teamStations = map[int]string{}
	for team, station := range stations {
		teamStations[team] = station
	}
	return moved
}

// roleOfPort is the role a port has under switch.ports, or "".
func (profile *Profile) roleOfPort(port int) string {
	for role, number := range profile.Switch.Ports {
		if number == port {
			return role
		}
	}
	return ""
}

func validateAccess(where string, access Access) string {
	if !containsString(GalaxiaAccessChoices, access.Galaxia) {
		return fmt.Sprintf("%s: Galaxia access %q is not one of %s", where, access.Galaxia,
			strings.Join(GalaxiaAccessChoices[1:], ", "))
	}
	if !containsString(FieldAppAccessChoices, access.FieldApp) {
		return fmt.Sprintf("%s: field app access %q is not blocked or control", where, access.FieldApp)
	}
	if !containsString(InternetAccessChoices, access.Internet) {
		return fmt.Sprintf("%s: internet %q is not allow or block", where, access.Internet)
	}
	if !containsString(ShareAccessChoices, access.Share) {
		return fmt.Sprintf("%s: shared folder access %q is not none, read or write", where, access.Share)
	}
	if problem := validateComputers(access); problem != "" {
		return where + ": " + problem
	}
	if _, err := time.Parse(time.RFC3339, access.Until); access.Until != "" && err != nil {
		return fmt.Sprintf("%s: the end %q is not a time", where, access.Until)
	}
	return ""
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func (profile *Profile) validateNetwork() []string {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	var problems []string
	isolated := profile.Network.isolatedVlan()
	if isolated < 2 || isolated > 4094 {
		problems = append(problems, fmt.Sprintf("network: isolated VLAN %d is out of range", isolated))
	}
	for _, mode := range profile.Modes {
		if mode == nil {
			continue
		}
		for role, vlans := range mode.Switch.Ports {
			if vlans.Untagged == isolated || containsInt(vlans.Tagged, isolated) {
				problems = append(problems, fmt.Sprintf("network: isolated VLAN %d is used by port %s", isolated, role))
			}
		}
	}
	for port, rule := range profile.Network.Ports {
		where := fmt.Sprintf("network: port %d", port)
		if port < 1 || port > 512 {
			problems = append(problems, where+" is not a port number")
		}
		if rule == nil {
			continue
		}
		if problem := validateAccess(where, rule.Access); problem != "" {
			problems = append(problems, problem)
		}
		if rule.Computers != "" || rule.ComputersFrom != "" || rule.CamerasFrom != "" {
			problems = append(problems, where+": which computers may open another is set on the computer, not on its port")
		}
		if containsInt(profile.Internet.ports(), port) && rule.Network != NetworkLeave {
			problems = append(problems, fmt.Sprintf("%s is the internet's port (Setup → Internet): it stays on the "+
				"internet VLAN", where))
		}
		if role := profile.roleOfPort(port); role != "" && rule.Network != NetworkLeave {
			problems = append(problems, fmt.Sprintf("%s is the %s port: the modes decide its network", where, role))
		}
		if profile.Switch.Driver == "hp1700" && (rule.Network == NetworkOff || rule.Network == NetworkTeam) {
			problems = append(problems, fmt.Sprintf("%s: a ProCurve 1700 cannot switch a port off, and its VLANs are "+
				"set by hand, so a port cannot follow a team by itself", where))
		}
		switch rule.Network {
		case NetworkLeave, NetworkField, NetworkIsolated, NetworkOff:
		case NetworkInternet:
			if profile.Internet.Router == "" {
				problems = append(problems, fmt.Sprintf("%s: the internet is not set up on Setup → Internet", where))
			}
		case NetworkStation:
			if !containsString(StationRoles, rule.Station) {
				problems = append(problems, fmt.Sprintf("%s: station %q is not red1 to blue3", where, rule.Station))
			}
		case NetworkTeam:
			if rule.Team < 1 || rule.Team > 99999 {
				problems = append(problems, fmt.Sprintf("%s: team %d is not a team number", where, rule.Team))
			}
		default:
			problems = append(problems, fmt.Sprintf("%s: network %q is not field, station, team, isolated or off",
				where, rule.Network))
		}
	}
	for mac, rule := range profile.Network.Devices {
		if NormalizeMac(mac) != mac {
			problems = append(problems, fmt.Sprintf("network: device %q is not a MAC address like aa:bb:cc:dd:ee:ff", mac))
		}
		if rule != nil {
			if problem := validateAccess("network: device "+mac, *rule); problem != "" {
				problems = append(problems, problem)
			}
		}
	}
	return problems
}

// accessVlan is the VLAN a port with a network rule is untagged in, in a mode, or 0 for a port the rule leaves to
// the mode. The caller holds networkMutex.
func (profile *Profile) accessVlan(mode *ModeConfig, rule *PortAccess) int {
	field := 100
	if vlans, ok := mode.Switch.Ports["fms"]; ok {
		field = vlans.Untagged
	}
	stationVlan := func(station string) int {
		if vlans, ok := mode.Switch.Ports[station]; ok {
			return vlans.Untagged
		}
		return profile.Network.isolatedVlan()
	}
	switch rule.Network {
	case NetworkField:
		return field
	case NetworkStation:
		return stationVlan(rule.Station)
	case NetworkTeam:
		if station := teamStations[rule.Team]; station != "" {
			return stationVlan(station)
		}
		// The team is not on the field: there is no robot of theirs to see.
		return profile.Network.isolatedVlan()
	case NetworkIsolated, NetworkOff:
		return profile.Network.isolatedVlan()
	case NetworkInternet:
		if profile.Internet.Router != "" {
			return profile.Internet.vlan()
		}
		return profile.Network.isolatedVlan()
	}
	return 0
}

// portLayout is every port the app sets in a mode, by number: the roles' ports and the ports with a network rule.
func (profile *Profile) portLayout(mode *ModeConfig) map[int]PortVlans {
	layout := map[int]PortVlans{}
	for role, vlans := range mode.Switch.Ports {
		layout[profile.Switch.Ports[role]] = vlans
	}
	// The venue's internet cable and the Wi-Fi router's WAN port are on the internet VLAN in every mode.
	for _, port := range profile.Internet.ports() {
		if _, taken := layout[port]; !taken {
			layout[port] = PortVlans{Untagged: profile.Internet.vlan()}
		}
	}
	networkMutex.Lock()
	defer networkMutex.Unlock()
	for port, rule := range profile.Network.Ports {
		if _, taken := layout[port]; taken {
			continue
		}
		if vlan := profile.accessVlan(mode, rule); vlan > 0 {
			layout[port] = PortVlans{Untagged: vlan}
		}
	}
	return layout
}

// portPower is the ports with a network rule, and whether each should be on.
func (profile *Profile) portPower() map[int]bool {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	power := map[int]bool{}
	for port, rule := range profile.Network.Ports {
		if rule.Network != NetworkLeave && profile.roleOfPort(port) == "" {
			power[port] = rule.Network != NetworkOff
		}
	}
	return power
}

// NormalizeMac writes a MAC address as aa:bb:cc:dd:ee:ff, from that, from aa-bb-cc-dd-ee-ff (Windows) or from
// aabbcc-ddeeff (ProCurve); "" when it is not one.
func NormalizeMac(text string) string {
	hex := strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.ToLower(strings.TrimSpace(text)))
	if len(hex) != 12 {
		return ""
	}
	for _, char := range hex {
		if !strings.ContainsRune("0123456789abcdef", char) {
			return ""
		}
	}
	parts := make([]string, 6)
	for i := range parts {
		parts[i] = hex[2*i : 2*i+2]
	}
	return strings.Join(parts, ":")
}

// Neighbor is an address this computer has talked to on the local network, and its MAC address.
type Neighbor struct {
	Ip  string `json:"ip"`
	Mac string `json:"mac"`
}

// ParseArp reads "arp -a" on Windows and /proc/net/arp on Linux: any line with an IPv4 address and a MAC address.
func ParseArp(text string) []Neighbor {
	var neighbors []Neighbor
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		ip, mac := "", ""
		for _, field := range strings.Fields(line) {
			if parsed := net.ParseIP(field); parsed != nil && parsed.To4() != nil && ip == "" {
				ip = field
			} else if normalized := NormalizeMac(field); normalized != "" && strings.ContainsAny(field, ":-") {
				mac = normalized
			}
		}
		if ip == "" || mac == "" || mac == "00:00:00:00:00:00" || mac == "ff:ff:ff:ff:ff:ff" ||
			strings.HasPrefix(mac, "01:00:5e") || seen[ip] {
			continue
		}
		if parsed := net.ParseIP(ip).To4(); parsed[0] >= 224 || parsed[3] == 255 {
			continue
		}
		seen[ip] = true
		neighbors = append(neighbors, Neighbor{Ip: ip, Mac: mac})
	}
	sort.Slice(neighbors, func(i, j int) bool { return neighbors[i].Ip < neighbors[j].Ip })
	return neighbors
}

// vendors are the makers of what turns up on a field, by the first half of the MAC address.
var vendors = map[string]string{
	"b8:27:eb": "Raspberry Pi", "dc:a6:32": "Raspberry Pi", "d8:3a:dd": "Raspberry Pi", "e4:5f:01": "Raspberry Pi",
	"2c:cf:67": "Raspberry Pi", "28:cd:c1": "Raspberry Pi", "00:80:2f": "roboRIO (NI)",
	"24:0a:c4": "Espressif (ESP32)", "24:6f:28": "Espressif (ESP32)", "30:ae:a4": "Espressif (ESP32)",
	"3c:71:bf": "Espressif (ESP32)", "7c:9e:bd": "Espressif (ESP32)", "8c:aa:b5": "Espressif (ESP32)",
	"a4:cf:12": "Espressif (ESP32)", "ac:67:b2": "Espressif (ESP32)", "b4:e6:2d": "Espressif (ESP32)",
	"c4:4f:33": "Espressif (ESP32)", "cc:50:e3": "Espressif (ESP32)", "e8:db:84": "Espressif (ESP32)",
	"ec:62:60": "Espressif (ESP32)", "f0:08:d1": "Espressif (ESP32)", "fc:f5:c4": "Espressif (ESP32)",
	"34:85:18": "Espressif (ESP32)", "48:27:e2": "Espressif (ESP32)", "dc:54:75": "Espressif (ESP32)",
	"50:c7:bf": "TP-Link", "98:da:c4": "TP-Link", "b0:95:75": "TP-Link", "c0:06:c3": "TP-Link",
	"5c:62:8b": "TP-Link", "a8:29:dc": "TP-Link", "3c:52:a1": "TP-Link", "9c:53:22": "TP-Link", "60:a4:b7": "TP-Link",
	"00:1b:3f": "HP ProCurve", "00:1f:fe": "HP ProCurve", "00:24:a8": "HP ProCurve", "00:21:f7": "HP ProCurve",
	"d0:7e:28": "HP", "b8:af:67": "HP",
}

// Vendor guesses who made a device from its MAC address: "" when it is not known, and "private address" for the
// random ones phones use.
func Vendor(mac string) string {
	if len(mac) < 8 {
		return ""
	}
	if vendor := vendors[mac[:8]]; vendor != "" {
		return vendor
	}
	var first byte
	_, _ = fmt.Sscanf(mac[:2], "%x", &first)
	if first&2 != 0 {
		return "private address (a phone or tablet)"
	}
	return ""
}
