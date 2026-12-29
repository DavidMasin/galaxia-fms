// The field profile: what the field's hardware is and what each field mode asks of it. It is a YAML file kept
// beside galaxia-field.exe, written with defaults on first start, so that a new switch or a new firmware file is a
// change to a file rather than to code.

package fieldctl

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"go.yaml.in/yaml/v3"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// The ports the field app and the driver station app listen on.
const (
	FieldAppPort      = 8770
	DiscoveryPort     = 8771
	DriverStationPort = 8780
)

// Profile is the whole field description.
type Profile struct {
	// Shown in both apps, so that two fields are never mixed up.
	FieldName string `yaml:"field_name" json:"fieldName"`
	// A shared key the driver station app must present to change anything. Empty leaves the field app open, as
	// Galaxia's own pages are by default.
	Key   string        `yaml:"key,omitempty" json:"-"`
	Fms   FmsSettings   `yaml:"fms" json:"fms"`
	Radio RadioSettings `yaml:"radio" json:"radio"`
	// The team's own robot radio: the one Wi-Fi network it joins in every mode. See robotradio.go.
	RobotRadio RobotRadioSettings `yaml:"robot_radio,omitempty" json:"robotRadio"`
	Switch     SwitchSettings     `yaml:"switch" json:"switch"`
	Adapter    string             `yaml:"network_adapter" json:"networkAdapter"`
	// The Wi-Fi access point field devices join, on the switch's "devices" port; a name for the Health tab.
	DevicesAccessPoint string                 `yaml:"devices_access_point,omitempty" json:"devicesAccessPoint"`
	Modes              map[string]*ModeConfig `yaml:"modes" json:"modes"`
	// Who may do what from each switch port and device, set on the Network tab. See network.go.
	Network NetworkSettings `yaml:"network,omitempty" json:"network"`
	// The field's way to the internet, through the field devices' Wi-Fi router. See internet.go.
	Internet InternetSettings `yaml:"internet,omitempty" json:"internet"`
	// A network folder on this computer, set on the Network tab. See share.go.
	Share ShareSettings `yaml:"share,omitempty" json:"share"`
	// How the app signs in to the robot, to choose which devices can reach it. See robotaccess.go.
	RobotLogin RobotLogin `yaml:"robot_login,omitempty" json:"robotLogin"`
	// Who may reach what by signing in with an account of this field, set on the Access tab. See access.go.
	Access AccessSettings `yaml:"access,omitempty" json:"access"`
	// The first-run guide has been through once.
	SetupDone bool `yaml:"setup_done,omitempty" json:"setup_done"`
	// Where the profile was read from; firmware paths are relative to its folder.
	path string
	// The folder of the installed programs, for an app that was installed: Galaxia FMS is started from there and
	// nowhere else, whatever the profile says. Empty for programs that run from a folder of their own with their data.
	programs string
}

// FmsSettings says where Galaxia FMS is and how to start it.
type FmsSettings struct {
	// The FMS program, relative to the profile's folder unless absolute.
	Exe  string   `yaml:"exe" json:"exe"`
	Args []string `yaml:"args,omitempty" json:"args"`
	// The FMS web address as seen from this computer.
	Url string `yaml:"url" json:"url"`
	// The address driver stations reach the FMS at, for the driver station app's stop panel.
	DriverStationUrl string `yaml:"driver_station_url" json:"driverStationUrl"`
	// A Galaxia API token with the admin role, needed only once logins are turned on in Galaxia.
	Token string `yaml:"token,omitempty" json:"-"`
}

// RadioSettings describes the Vivid-Hosting radio that serves the field.
type RadioSettings struct {
	Model    string `yaml:"model" json:"model"`
	Password string `yaml:"password,omitempty" json:"-"`
}

// RobotRadioSettings is the team's robot radio (a VH-109 in robot radio mode): its team number and Wi-Fi keys. They
// are the single place these are kept: normal mode's field radio is made an access point with them, and FMS mode
// gives Galaxia the same 6 GHz key for the team, so a robot radio programmed once links in both modes.
type RobotRadioSettings struct {
	TeamNumber int `yaml:"team_number,omitempty" json:"teamNumber"`
	// The 6 GHz key the robot radio joins the field with; 8 to 16 letters and digits, as the radio takes.
	WpaKey6 string `yaml:"wpa_key_6ghz,omitempty" json:"-"`
	// The key of the 2.4 GHz network the robot radio puts up for a laptop when it has no field to join.
	WpaKey24 string `yaml:"wpa_key_24ghz,omitempty" json:"-"`
	// Where the field app looks for a robot radio to program: its management address on the wired port.
	Address string `yaml:"address,omitempty" json:"address"`
}

// SwitchSettings describes the field switch and how to reach it.
type SwitchSettings struct {
	Model string `yaml:"model" json:"model"`
	// procurve (HP ProCurve and Aruba switches with the ProVision command line), hp1700 (the web-managed ProCurve
	// 1700 series, read over SNMP; see hp1700.go) or manual. See switch.go.
	Driver   string `yaml:"driver" json:"driver"`
	Address  string `yaml:"address" json:"address"`
	Protocol string `yaml:"protocol" json:"protocol"` // ssh or telnet
	Username string `yaml:"username" json:"username"`
	Password string `yaml:"password,omitempty" json:"-"`
	// The enable password, for switches that ask for one.
	Enable string `yaml:"enable,omitempty" json:"-"`
	// The SNMP read community, for switches read over SNMP; empty is "public".
	Community string `yaml:"community,omitempty" json:"community"`
	// Physical port numbers by role: red1..blue3, ap, fms, and any others the field uses.
	Ports map[string]int `yaml:"ports" json:"ports"`
}

// ModeConfig is one field mode: what the radio, the switch, this computer and the FMS should look like in it.
type ModeConfig struct {
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`
	// A colour for the mode in both apps.
	Color string `yaml:"color" json:"color"`
	Order int    `yaml:"order" json:"order"`

	Radio   RadioMode   `yaml:"radio" json:"radio"`
	Switch  SwitchMode  `yaml:"switch" json:"switch"`
	Address AddressMode `yaml:"address" json:"address"`
	// start, stop or leave: whether the FMS should run in this mode.
	Fms string `yaml:"fms" json:"fms"`
	// With the FMS running: "fms" (or empty) for the FMS to enable robots, "own" for each driver station to enable
	// its own while the field's network stays as it is for matches.
	DriverStations string `yaml:"driver_stations,omitempty" json:"driverStations"`
	// Another mode whose radio this mode shares: its address, firmware file, version text and checksum. FMS mode
	// with the driver stations in control shares FMS mode's, since it is the same firmware. The shared settings
	// are copied in when the profile is checked, so the rest of the app reads Radio as usual.
	RadioFrom string `yaml:"radio_from,omitempty" json:"radioFrom"`
}

// DriverStationsInControl reports whether this mode leaves enabling robots to the driver stations.
func (mode *ModeConfig) DriverStationsInControl() bool {
	return mode.DriverStations == "own"
}

// RadioMode is the radio in one mode.
type RadioMode struct {
	// The radio's API address in this mode, for example 10.0.100.2.
	Address string `yaml:"address" json:"address"`
	// Text the radio's reported firmware version contains in this mode, for example "AP_PRACTICE". The mode is
	// taken to be in force on the radio when it does.
	VersionContains string `yaml:"version_contains" json:"versionContains"`
	// The firmware image to flash when the radio is not in this mode, relative to the profile's folder. Empty
	// means the app never flashes for this mode, only checks.
	Firmware string `yaml:"firmware,omitempty" json:"firmware"`
	// The SHA-256 Vivid-Hosting publishes beside the firmware, which the radio checks after decrypting it. Empty
	// uses a .sha256 file beside the image.
	Checksum string `yaml:"checksum,omitempty" json:"checksum"`
	// For the robot radio firmware: the configuration that makes it an access point for one robot, sent to its
	// /configuration endpoint once it runs this mode's firmware. Nil sends nothing.
	TeamAccessPoint *TeamAccessPoint `yaml:"team_access_point,omitempty" json:"teamAccessPoint"`
}

// TeamAccessPoint is a VH-109 running the ordinary radio firmware in "access point" mode, as Vivid-Hosting's
// "Practicing At Home" page describes, for the robot radio of one team to link to.
type TeamAccessPoint struct {
	TeamNumber int    `yaml:"team_number" json:"teamNumber"`
	WpaKey6    string `yaml:"wpa_key_6ghz,omitempty" json:"-"`
	WpaKey24   string `yaml:"wpa_key_24ghz,omitempty" json:"-"`
	SsidSuffix string `yaml:"ssid_suffix,omitempty" json:"ssidSuffix"`
	// 0 lets the radio choose.
	Channel int `yaml:"channel,omitempty" json:"channel"`
}

// SwitchMode is the switch's VLAN layout in one mode.
type SwitchMode struct {
	// Each port role, as in SwitchSettings.Ports, and what it carries.
	Ports map[string]PortVlans `yaml:"ports" json:"ports"`
	// Commands sent as they are, after the generated ones, for anything the layout cannot say.
	ExtraCommands []string `yaml:"extra_commands,omitempty" json:"extraCommands"`
}

// PortVlans is one port's VLANs: an access port carries Untagged only; a trunk also carries Tagged.
type PortVlans struct {
	Untagged int   `yaml:"untagged" json:"untagged"`
	Tagged   []int `yaml:"tagged,omitempty" json:"tagged"`
}

// AddressMode is this computer's field network address in one mode.
type AddressMode struct {
	// dhcp, static or leave.
	Kind    string `yaml:"kind" json:"kind"`
	Ip      string `yaml:"ip,omitempty" json:"ip"`
	Mask    string `yaml:"mask,omitempty" json:"mask"`
	Gateway string `yaml:"gateway,omitempty" json:"gateway"`
	// More addresses on the same adapter, as "address/mask", for example the radio's management subnet
	// 192.168.69.5/255.255.255.0, so the radio can be reached whichever firmware it runs.
	Extra []string `yaml:"extra,omitempty" json:"extra"`
}

// The station roles, in the order the FMS numbers them.
var StationRoles = []string{"red1", "red2", "red3", "blue1", "blue2", "blue3"}

// DefaultProfile is David's field: a VH-109 that runs Vivid-Hosting's practice access point firmware in FMS mode
// and the ordinary radio firmware in access point mode in normal mode, and an HP ProCurve switch. The FMS computer's
// port and the switch's own address stay in VLAN 100 in both modes, so the app never cuts itself off: FMS mode puts
// each station in its own VLAN, 10 to 60, tagged to the access point; normal mode puts every port in VLAN 100.
func DefaultProfile() *Profile {
	stationVlans := []int{10, 20, 30, 40, 50, 60}
	// "devices" is for a 2.4 GHz access point that field devices (ESP32s, Raspberry Pis) join: it stays on the
	// FMS's network in both modes.
	ports := map[string]int{"ap": 7, "fms": 8, "devices": 9}
	fmsVlans := map[string]PortVlans{
		"ap":      {Untagged: 100, Tagged: stationVlans},
		"fms":     {Untagged: 100},
		"devices": {Untagged: 100},
	}
	normalVlans := map[string]PortVlans{"ap": {Untagged: 100}, "fms": {Untagged: 100}, "devices": {Untagged: 100}}
	for i, role := range StationRoles {
		ports[role] = i + 1
		fmsVlans[role] = PortVlans{Untagged: stationVlans[i]}
		normalVlans[role] = PortVlans{Untagged: 100}
	}
	address := AddressMode{
		Kind: "static", Ip: "10.0.100.5", Mask: "255.255.255.0", Gateway: "10.0.100.2",
		Extra: []string{"192.168.69.5/255.255.255.0"},
	}
	return &Profile{
		FieldName: "Galaxia field",
		Fms: FmsSettings{
			Exe: "galaxia-fms.exe", Url: "http://localhost:8080", DriverStationUrl: "http://10.0.100.5:8080",
		},
		Radio:      RadioSettings{Model: "VH-109"},
		RobotRadio: RobotRadioSettings{TeamNumber: 5987},
		Switch: SwitchSettings{
			Model: "HP ProCurve", Driver: "manual", Address: "10.0.100.3", Protocol: "telnet", Ports: ports,
		},
		Adapter:            "Ethernet",
		DevicesAccessPoint: "TP-Link Archer C54",
		Modes: map[string]*ModeConfig{
			"fms": {
				Title:       "FMS mode",
				Description: "Galaxia runs the matches. Up to six robots, each team on its own VLAN.",
				Color:       "#4f8cff",
				Order:       1,
				Radio:       RadioMode{Address: "10.0.100.2", VersionContains: "AP"},
				Switch:      SwitchMode{Ports: fmsVlans},
				Address:     address,
				Fms:         "start",
			},
			"fms-ds": {
				Title:          "FMS mode, driver stations in control",
				Description:    "The field set up for matches, but each driver station enables its own robot.",
				Color:          "#a855f7",
				Order:          2,
				Radio:          RadioMode{Address: "10.0.100.2", VersionContains: "AP"},
				RadioFrom:      "fms",
				Switch:         SwitchMode{Ports: fmsVlans},
				Address:        address,
				Fms:            "start",
				DriverStations: "own",
			},
			"normal": {
				Title:       "Normal mode",
				Description: "Practice without the FMS. One robot links to the VH-109 as a plain access point.",
				Color:       "#22c55e",
				Order:       3,
				Radio: RadioMode{
					Address: "192.168.69.1", VersionContains: "",
					TeamAccessPoint: &TeamAccessPoint{TeamNumber: 5987},
				},
				Switch:  SwitchMode{Ports: normalVlans},
				Address: address,
				Fms:     "leave",
			},
		},
	}
}

// LoadProfile reads the profile at path, writing the default one there first if there is none.
func LoadProfile(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		profile := DefaultProfile()
		// David's switch is a ProCurve 1700-24.
		profile.UseHP1700()
		profile.path = path
		return profile, profile.Save()
	}
	if err != nil {
		return nil, err
	}
	profile := &Profile{}
	if err = yaml.Unmarshal(data, profile); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	profile.path = path
	if err = profile.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	added := profile.addDevicesPort()
	// A profile that still names the switch as the defaults did was made before the app knew it is a 1700.
	if profile.Switch.Model == oldDefaultSwitchModel {
		added = profile.UseHP1700() || added
	}
	added = profile.addDriverStationMode() || added
	added = profile.shareFmsRadio() || added
	added = profile.adoptTeamAccessPoint() || added
	if err = profile.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if added {
		return profile, profile.Save()
	}
	return profile, nil
}

// addDriverStationMode adds FMS mode with the driver stations in control to a profile saved before it existed, made
// from that profile's own FMS mode.
func (profile *Profile) addDriverStationMode() bool {
	fms := profile.Modes["fms"]
	if fms == nil || profile.Modes["fms-ds"] != nil {
		return false
	}
	for _, mode := range profile.Modes {
		if mode.DriverStationsInControl() {
			return false
		}
	}
	mode := *fms
	defaults := DefaultProfile().Modes["fms-ds"]
	mode.Title, mode.Description, mode.Color, mode.DriverStations = defaults.Title, defaults.Description,
		defaults.Color, "own"
	mode.Fms = "start"
	mode.RadioFrom = "fms"
	mode.Order = 0
	for _, other := range profile.Modes {
		mode.Order = max(mode.Order, other.Order+1)
	}
	profile.Modes["fms-ds"] = &mode
	return true
}

// shareFmsRadio makes a driver-station-control mode saved before modes could share a radio use FMS mode's, which
// is the same firmware. A firmware file chosen only on the driver station mode moves to FMS mode first.
func (profile *Profile) shareFmsRadio() bool {
	fms := profile.Modes["fms"]
	if fms == nil || fms.RadioFrom != "" || fms.Radio.TeamAccessPoint != nil {
		return false
	}
	changed := false
	for id, mode := range profile.Modes {
		if id == "fms" || mode == nil || !mode.DriverStationsInControl() || mode.RadioFrom != "" ||
			mode.Radio.TeamAccessPoint != nil {
			continue
		}
		if fms.Radio.Firmware == "" && mode.Radio.Firmware != "" {
			fms.Radio.Firmware, fms.Radio.Checksum = mode.Radio.Firmware, mode.Radio.Checksum
		}
		mode.RadioFrom = "fms"
		changed = true
	}
	return changed
}

// RadioOwner is the mode whose radio settings a mode uses: its own id, or the mode it shares the radio with.
func (profile *Profile) RadioOwner(modeId string) string {
	if mode := profile.Modes[modeId]; mode != nil && mode.RadioFrom != "" {
		return mode.RadioFrom
	}
	return modeId
}

// ShareRadios copies each shared radio into the modes that use it.
func (profile *Profile) ShareRadios() {
	for _, mode := range profile.Modes {
		if mode == nil || mode.RadioFrom == "" {
			continue
		}
		if owner := profile.Modes[mode.RadioFrom]; owner != nil && owner.RadioFrom == "" {
			mode.Radio = owner.Radio
			if owner.Radio.TeamAccessPoint != nil {
				teamAp := *owner.Radio.TeamAccessPoint
				mode.Radio.TeamAccessPoint = &teamAp
			}
		}
	}
}

// addDevicesPort gives a profile saved before the field devices' port existed that port, when the default port
// for it is free, in VLAN 100 in every mode.
func (profile *Profile) addDevicesPort() bool {
	defaults := DefaultProfile()
	port := defaults.Switch.Ports["devices"]
	if _, ok := profile.Switch.Ports["devices"]; ok || profile.Switch.Ports == nil {
		return false
	}
	for _, used := range profile.Switch.Ports {
		if used == port {
			return false
		}
	}
	profile.Switch.Ports["devices"] = port
	for _, mode := range profile.Modes {
		if mode.Switch.Ports == nil {
			mode.Switch.Ports = map[string]PortVlans{}
		}
		mode.Switch.Ports["devices"] = PortVlans{Untagged: 100}
	}
	return true
}

// Save writes the profile back to where it was read from.
func (profile *Profile) Save() error {
	// The rules change while others are saved, and one save at a time writes the file.
	networkMutex.Lock()
	defer networkMutex.Unlock()
	data, err := yaml.Marshal(profile)
	if err != nil {
		return err
	}
	header := "# Galaxia field profile: the field's hardware and what each mode asks of it.\n" +
		"# Edit it here or from the field app's Setup tab. See docs/field-modes.md.\n"
	return WriteFileAtomic(profile.path, append([]byte(header), data...), 0o600)
}

// Path is the file Save writes: the one the profile was read from, or galaxia-field.yaml in the working folder for a
// profile that was not read from a file. The simulated field's is galaxia-field-simulated.yaml, never the real one.
func (profile *Profile) Path() string {
	if profile.path == "" {
		return profile.Resolve("galaxia-field.yaml")
	}
	return profile.path
}

// SetPath says where Save writes, for a profile that was not read from a file.
func (profile *Profile) SetPath(path string) {
	profile.path = path
}

// healthPath is where the field's health over the event is kept: beside the profile, named after it, so that the
// simulated field keeps its own. Empty for a profile that was not read from a file.
func (profile *Profile) healthPath() string {
	if profile.path == "" {
		return ""
	}
	return strings.TrimSuffix(profile.path, filepath.Ext(profile.path)) + "-health.json"
}

// statePath is where the field app keeps what it last set the switch to: beside the profile and named after it, like
// the health record, so that the simulated field (galaxia-field-simulated.yaml) never overwrites the real field's
// record of its switch. The real profile's is galaxia-field.state, as it always was.
func (profile *Profile) statePath() string {
	if profile.path == "" {
		return profile.Resolve("galaxia-field.state")
	}
	return strings.TrimSuffix(profile.path, filepath.Ext(profile.path)) + ".state"
}

// Resolve turns a path from the profile into one on disk.
func (profile *Profile) Resolve(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(filepath.Dir(profile.path), path)
}

// FmsAccess is how to reach Galaxia, with the token Galaxia left for this app when Setup has none (see giveFieldAppToken
// in web/accounts.go). Galaxia keeps its database beside its program, or beside this profile when they were installed.
func (profile *Profile) FmsAccess() FmsSettings {
	settings := profile.Fms
	if settings.Token == "" {
		folder := filepath.Dir(profile.Resolve(settings.Exe))
		if profile.programs != "" {
			folder = filepath.Dir(profile.path)
		}
		if path, err := secrets.FieldAppTokenPath(folder); err == nil {
			if data, err := os.ReadFile(path); err == nil {
				settings.Token = strings.TrimSpace(string(data))
			}
		}
	}
	return settings
}

var modeIdPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Validate checks what would otherwise fail half way through a mode change.
func (profile *Profile) Validate() error {
	var problems []string
	if len(profile.Modes) == 0 {
		problems = append(problems, "no modes are defined")
	}
	switch profile.Switch.Driver {
	case "manual", "procurve", "hp1700":
	default:
		problems = append(problems, fmt.Sprintf("switch driver %q is not procurve, hp1700 or manual",
			profile.Switch.Driver))
	}
	if profile.Switch.Driver != "manual" && profile.Switch.Address == "" {
		problems = append(problems, "the switch needs an address for its driver")
	}
	if profile.Switch.Driver == "hp1700" {
		// The 1700's own address is in VLAN 1 and cannot be moved: the FMS computer must be there to reach it.
		for id, mode := range profile.Modes {
			if mode == nil {
				continue
			}
			if fms, ok := mode.Switch.Ports["fms"]; ok && fms.Untagged != 1 {
				problems = append(problems, fmt.Sprintf("mode %s: on a ProCurve 1700 the FMS computer's port must be "+
					"in VLAN 1, where the switch's own address is, not %d", id, fms.Untagged))
			}
		}
	}
	if profile.Switch.Driver == "procurve" {
		if profile.Switch.Protocol != "ssh" && profile.Switch.Protocol != "telnet" {
			problems = append(problems, "switch protocol must be ssh or telnet")
		}
	}
	for id, mode := range profile.Modes {
		if !modeIdPattern.MatchString(id) {
			problems = append(problems, fmt.Sprintf("mode id %q must be lowercase letters, digits and dashes", id))
		}
		if mode == nil {
			problems = append(problems, fmt.Sprintf("mode %s is empty", id))
			continue
		}
		for role, vlans := range mode.Switch.Ports {
			if _, ok := profile.Switch.Ports[role]; !ok {
				problems = append(problems, fmt.Sprintf("mode %s: port %q has no number under switch.ports", id, role))
			}
			for _, vlan := range append([]int{vlans.Untagged}, vlans.Tagged...) {
				if vlan < 1 || vlan > 4094 {
					problems = append(problems, fmt.Sprintf("mode %s: port %s: VLAN %d is out of range", id, role, vlan))
				}
			}
		}
		if mode.RadioFrom != "" {
			if owner := profile.Modes[mode.RadioFrom]; owner == nil || mode.RadioFrom == id {
				problems = append(problems, fmt.Sprintf("mode %s: radio_from %q is not another mode", id, mode.RadioFrom))
			} else if owner.RadioFrom != "" {
				problems = append(problems, fmt.Sprintf("mode %s: radio_from %q shares its own radio; name %q",
					id, mode.RadioFrom, owner.RadioFrom))
			}
		}
		switch mode.DriverStations {
		case "", "fms":
		case "own":
			if mode.Fms != "start" {
				problems = append(problems, fmt.Sprintf("mode %s: driver stations in control needs fms: start", id))
			}
		default:
			problems = append(problems, fmt.Sprintf("mode %s: driver_stations %q is not fms or own", id,
				mode.DriverStations))
		}
		switch mode.Address.Kind {
		case "dhcp", "leave", "":
		case "static":
			for _, address := range []string{mode.Address.Ip, mode.Address.Mask} {
				if net.ParseIP(address).To4() == nil {
					problems = append(problems, fmt.Sprintf("mode %s: %q is not an IPv4 address", id, address))
				}
			}
			if mode.Address.Gateway != "" && net.ParseIP(mode.Address.Gateway).To4() == nil {
				problems = append(problems, fmt.Sprintf("mode %s: gateway %q is not an IPv4 address", id,
					mode.Address.Gateway))
			}
			for _, extra := range mode.Address.Extra {
				if _, _, err := SplitAddress(extra); err != nil {
					problems = append(problems, fmt.Sprintf("mode %s: %v", id, err))
				}
			}
		default:
			problems = append(problems, fmt.Sprintf("mode %s: address kind must be dhcp, static or leave", id))
		}
		switch mode.Fms {
		case "start", "stop", "leave", "":
		default:
			problems = append(problems, fmt.Sprintf("mode %s: fms must be start, stop or leave", id))
		}
	}
	problems = append(problems, profile.validateNetwork()...)
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New(strings.Join(problems, "; "))
	}
	profile.applyRobotRadio()
	profile.ShareRadios()
	return nil
}

// ValidateEdit checks a profile edited on Setup: Validate, and what a profile already on disk is not refused for (so
// the app still starts with it) but the radio would refuse when a mode change sends it.
func (profile *Profile) ValidateEdit() error {
	if err := profile.Validate(); err != nil {
		return err
	}
	problems := profile.validateInternet()
	problems = append(problems, profile.validateRobotRadio()...)
	// Two jobs on one switch port would each set its VLANs in turn, and the cable table would send two cables there.
	byPort := map[int][]string{}
	for role, port := range profile.Switch.Ports {
		if port < 0 || port > 512 {
			problems = append(problems, fmt.Sprintf("switch port %d for %s is not a port number", port, roleLabel(role)))
		} else if port > 0 {
			byPort[port] = append(byPort[port], role)
		}
	}
	for _, port := range slices.Sorted(maps.Keys(byPort)) {
		if roles := byPort[port]; len(roles) > 1 {
			sort.Strings(roles)
			labels := make([]string, len(roles))
			for i, role := range roles {
				labels[i] = roleLabel(role)
			}
			problems = append(problems, fmt.Sprintf("switch port %d is given to both %s", port,
				strings.Join(labels, " and ")))
		}
	}
	for _, id := range profile.ModeIds() {
		mode := profile.Modes[id]
		if teamAp := mode.Radio.TeamAccessPoint; teamAp != nil && mode.RadioFrom == "" {
			// The radio would be asked for team 0's network, which no robot radio joins.
			if teamAp.TeamNumber < 1 || teamAp.TeamNumber > 25599 {
				problems = append(problems, fmt.Sprintf("mode %s: the radio's team number must be 1 to 25599, not %d",
					id, teamAp.TeamNumber))
			}
			for _, key := range []string{teamAp.WpaKey6, teamAp.WpaKey24} {
				if key != "" && (len(key) < 8 || len(key) > 63) {
					problems = append(problems, fmt.Sprintf("mode %s: a WPA key has 8 to 63 characters", id))
				}
			}
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// SplitAddress reads "address/mask", with the mask as dotted quad or prefix length.
func SplitAddress(text string) (string, string, error) {
	address, mask, ok := strings.Cut(text, "/")
	if !ok || net.ParseIP(address).To4() == nil {
		return "", "", fmt.Errorf("%q is not an address/mask", text)
	}
	if net.ParseIP(mask).To4() != nil {
		return address, mask, nil
	}
	if _, network, err := net.ParseCIDR(text); err == nil {
		return address, net.IP(network.Mask).String(), nil
	}
	return "", "", fmt.Errorf("%q is not an address/mask", text)
}

// ModeIds lists the modes in their display order.
func (profile *Profile) ModeIds() []string {
	ids := make([]string, 0, len(profile.Modes))
	for id := range profile.Modes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := profile.Modes[ids[i]], profile.Modes[ids[j]]
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return ids[i] < ids[j]
	})
	return ids
}
