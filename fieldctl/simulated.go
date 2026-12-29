// A pretend field, for trying the app on any computer (galaxia-field.exe -simulate) and for the tests. It behaves
// like the real one in the ways a mode change notices: the radio takes a while to flash and comes back on the other
// firmware at the other address, and the switch answers like a ProCurve, or is set by hand like a ProCurve 1700.

package fieldctl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SimulatedHardware is the pretend field. Speed shortens every wait, so that tests run in moments.
type SimulatedHardware struct {
	Profile *Profile
	Speed   float64

	mutex       sync.Mutex
	radioMode   string // the mode whose firmware the radio runs
	flashingTil time.Time
	nextMode    string
	switchMode  string
	addresses   []string
	fmsRunning  bool
	dsControl   bool
	field       FieldStatus
	// What Galaxia answers instead of its status, for the tests: a login it wants, say.
	fieldStatusErr error
	firewall       bool
	teamAp         *TeamAccessPoint
	// The team's robot radio, as last programmed, and Galaxia's teams' WPA keys.
	robotRadio  RobotRadioSettings
	teamWpaKeys map[int]string
	grants      []AddressGrant
	// The shared folder: whether it is shared, how, and the addresses the firewall lets reach it.
	share         *ShareSetup
	shareFirewall []string
	// The pretend robot's list of who can reach it.
	robot simulatedRobot
	// The internet through the Wi-Fi router: its routes, as set.
	internet *InternetRouting
	// A pretend person setting a 1700's VLANs by hand: the mode they are setting, and when they will be done.
	handMode string
	handDone time.Time
	// What is wrong with the pretend field, on purpose; see problems_hardware.go.
	fault string
	// Ports that somebody put in a VLAN by hand, on the switch's own page.
	otherVlans map[int]int
	// For the tests of robotaddress.go: the addresses another computer has, and that none can be taken off.
	addressTaken   map[string]bool
	keepsAddresses bool
	// When the pretend field was switched on, for what changes over time: the switch's uptime and error counters,
	// and a field device that comes and goes.
	started time.Time
}

// simulatedThings is what is plugged into the pretend switch: port, MAC address, address on the field network
// ("" for one behind the access point or on a station's network).
var simulatedThings = []struct {
	port    int
	mac, ip string
}{
	{1, "d0:7e:28:11:00:01", ""},
	{7, "00:80:2f:30:59:87", ""},
	{8, "00:e0:4c:68:00:05", "10.0.100.5"},
	{9, "50:c7:bf:aa:00:09", "10.0.100.9"},
	{9, "24:0a:c4:12:34:56", "10.0.100.41"},
	{9, "dc:a6:32:00:00:42", "10.0.100.42"},
	{9, "7a:11:22:33:44:55", "10.0.100.60"},
	{12, "b8:af:67:00:00:12", "10.0.100.20"},
	{14, "8c:16:45:00:00:14", "10.0.100.30"},
	{15, "2c:cf:67:00:00:43", "10.0.100.43"},
}

func NewSimulatedHardware(profile *Profile, startMode string) *SimulatedHardware {
	sim := &SimulatedHardware{
		Profile: profile, Speed: 1, radioMode: startMode, switchMode: startMode, started: time.Now(),
		addresses: []string{"10.0.100.5/24", "192.168.69.5/24"},
	}
	if mode := profile.Modes[startMode]; mode != nil && mode.Radio.TeamAccessPoint != nil {
		config := *mode.Radio.TeamAccessPoint
		sim.teamAp = &config
	}
	// A robot radio still on its factory settings, plugged into the field, and Galaxia without the team's key.
	sim.robotRadio = RobotRadioSettings{TeamNumber: 1, WpaKey6: "factory6", WpaKey24: "factory24"}
	sim.teamWpaKeys = map[int]string{}
	return sim
}

func (sim *SimulatedHardware) wait(duration time.Duration) time.Duration {
	if sim.Speed <= 0 {
		return duration
	}
	return time.Duration(float64(duration) / sim.Speed)
}

func (sim *SimulatedHardware) Radio(address string) RadioApi {
	return &simulatedRadio{sim: sim, address: address}
}

// Switch is the pretend switch. With the ProCurve 1700 driver it is a 1700, set by hand like the real one, so that
// trying a mode change shows the clicks and the wait the field will; otherwise it answers like a ProCurve.
func (sim *SimulatedHardware) Switch() SwitchDriver {
	if sim.Profile.Switch.Driver == "hp1700" {
		return &simulatedHP1700{simulatedSwitch{sim: sim}}
	}
	return &simulatedSwitch{sim: sim}
}

func (sim *SimulatedHardware) Adapters() []string {
	if sim.hasFault("adapter") {
		return []string{simulatedOtherAdapter, "Wi-Fi"}
	}
	return []string{"Ethernet", "Wi-Fi"}
}

func (sim *SimulatedHardware) AdapterAddresses(adapter string) ([]string, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return append([]string(nil), sim.addresses...), nil
}

func (sim *SimulatedHardware) SetExtraAddress(ctx context.Context, adapter, ip string, on bool) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.addresses = slices.DeleteFunc(sim.addresses, func(address string) bool { return address == ip+"/24" })
	if on {
		sim.addresses = append(sim.addresses, ip+"/24")
	}
	return nil
}

func (sim *SimulatedHardware) TakeRobotAddress(adapter, ip string) error {
	time.Sleep(sim.wait(4 * time.Second)) // Windows makes sure that nobody else has it.
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.addressTaken[ip] {
		return join.ErrTaken
	}
	sim.addresses = append(sim.addresses, ip+"/24")
	return nil
}

func (sim *SimulatedHardware) DropRobotAddress(ctx context.Context, adapter, ip string, _ bool) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.keepsAddresses {
		return errors.New("the pretend computer keeps it")
	}
	sim.addresses = slices.DeleteFunc(sim.addresses, func(address string) bool { return strings.HasPrefix(address, ip+"/") })
	return nil
}

func (sim *SimulatedHardware) RobotAnswers(ctx context.Context, own, address string) bool {
	return sim.Answers(ctx, address)
}

func (sim *SimulatedHardware) RobotAddressLost(adapter, ip string) bool {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return sim.addressTaken[ip]
}

func (sim *SimulatedHardware) SetAccessFirewall(ctx context.Context, on bool) error { return nil }

func (sim *SimulatedHardware) OpenJoinFirewall(ctx context.Context) error { return nil }

func (sim *SimulatedHardware) Forwarding() bool { return false }

func (sim *SimulatedHardware) SetAddress(ctx context.Context, adapter string, address AddressMode) error {
	time.Sleep(sim.wait(800 * time.Millisecond))
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if address.Kind == "static" {
		sim.addresses = []string{address.Ip + "/24"}
		for _, extra := range address.Extra {
			ip, _, _ := SplitAddress(extra)
			sim.addresses = append(sim.addresses, ip+"/24")
		}
	} else if address.Kind == "dhcp" {
		sim.addresses = []string{"10.59.87.20/24"}
	}
	return nil
}

func (sim *SimulatedHardware) FmsRunning(ctx context.Context) bool {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return sim.fmsRunning
}

func (sim *SimulatedHardware) StartFms(ctx context.Context) error {
	time.Sleep(sim.wait(1500 * time.Millisecond))
	sim.mutex.Lock()
	sim.fmsRunning = true
	sim.mutex.Unlock()
	return nil
}

func (sim *SimulatedHardware) StopFms(ctx context.Context) error {
	sim.mutex.Lock()
	sim.fmsRunning = false
	sim.mutex.Unlock()
	return nil
}

func (sim *SimulatedHardware) DriverStationControl(ctx context.Context) (bool, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return false, errors.New("Galaxia FMS is not running")
	}
	return sim.dsControl, nil
}

func (sim *SimulatedHardware) SetDriverStationControl(ctx context.Context, on bool) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return errors.New("Galaxia FMS is not running")
	}
	sim.dsControl = on
	return nil
}

func (sim *SimulatedHardware) FieldStatus(ctx context.Context) (*FieldStatus, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return nil, errors.New("Galaxia FMS is not running")
	}
	if sim.fieldStatusErr != nil {
		return nil, sim.fieldStatusErr
	}
	status := sim.field
	status.DriverStationsInControl = sim.dsControl
	return &status, nil
}

func (sim *SimulatedHardware) SetFieldNetwork(ctx context.Context, accessPoint, password string) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return errors.New("Galaxia FMS is not running")
	}
	sim.field.AccessPointConfigured, sim.field.AccessPointAddress, sim.field.SwitchManaged = true, accessPoint, false
	sim.field.AccessPointPasswordSet = sim.field.AccessPointPasswordSet || password != ""
	return nil
}

func (sim *SimulatedHardware) TeamWpaKey(ctx context.Context, team int) (string, bool, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return "", false, errors.New("Galaxia FMS is not running")
	}
	key, exists := sim.teamWpaKeys[team]
	return key, exists, nil
}

func (sim *SimulatedHardware) SetTeamWpaKey(ctx context.Context, team int, key string) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return errors.New("Galaxia FMS is not running")
	}
	sim.teamWpaKeys[team] = key
	return nil
}

func (sim *SimulatedHardware) LockFms(ctx context.Context, adminPassword string) (string, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return "", errors.New("Galaxia FMS is not running")
	}
	if len(adminPassword) < 6 {
		return "", errors.New("the admin password needs at least 6 characters")
	}
	sim.field.AdminPasswordSet, sim.field.LoginsRequired = true, true
	return "simulated-token", nil
}

// StationHealth pretends team 5987's driver station and robot are linked at Red 1.
func (sim *SimulatedHardware) StationHealth(ctx context.Context) ([]StationHealth, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return nil, errors.New("Galaxia FMS is not running")
	}
	// With the radio as a plain access point (normal mode) the driver stations talk to their robots directly and
	// never reach Galaxia, which still has the match loaded: its teams show with nothing linked, as on the real field.
	linked := !sim.dsControl && usesGalaxiaStations(sim.Profile.Modes[sim.radioMode])
	stations := []StationHealth{{Station: "R1", Team: 5987, DriverStation: linked, RadioLinked: linked,
		RobotLinked: linked}}
	if linked {
		stations[0].Battery, stations[0].TripTimeMs, stations[0].SignalNoise = 12.4, 4, 38
	}
	if sim.dsControl {
		stations[0].RadioLinked = true // the access point still sees the robot's radio
	}
	// Team 1690's driver station is up at Blue 2, and its robot's radio has not linked yet.
	for _, id := range []string{"R2", "R3", "B1", "B2", "B3"} {
		station := StationHealth{Station: id}
		if id == "B2" {
			station.Team, station.DriverStation = 1690, linked
		}
		stations = append(stations, station)
	}
	return stations, nil
}

func (sim *SimulatedHardware) FirewallOpen(ctx context.Context) (bool, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return sim.firewall, nil
}

func (sim *SimulatedHardware) OpenFirewall(ctx context.Context) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.firewall = true
	return nil
}

func (sim *SimulatedHardware) Answers(ctx context.Context, address string) bool {
	if host, _, _ := net.SplitHostPort(address); host == robotAddress(sim.Profile.RobotRadio.TeamNumber, 2) {
		sim.mutex.Lock()
		defer sim.mutex.Unlock()
		return sim.robotLinked()
	}
	return true
}

func (sim *SimulatedHardware) Neighbors(ctx context.Context) ([]Neighbor, error) {
	var neighbors []Neighbor
	for _, thing := range simulatedThings {
		if thing.ip != "" && thing.ip != "10.0.100.5" {
			neighbors = append(neighbors, Neighbor{Ip: thing.ip, Mac: thing.mac})
		}
	}
	return neighbors, nil
}

func (sim *SimulatedHardware) OwnMacs() []string {
	return []string{"00:e0:4c:68:00:05"}
}

func (sim *SimulatedHardware) FmsClients(ctx context.Context) (*FmsClients, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return nil, errors.New("Galaxia FMS is not running")
	}
	clients := &FmsClients{}
	data := fmt.Sprintf(`{"driverStations": [%[1]s],
		"devices": [
			{"id": "esp32-123456", "name": "Hub light", "state": "approved", "sdk": "galaxia-esp32", "online": true,
			 "address": "10.0.100.41"},
			{"id": "rpi-scoring", "name": "Scoring table buttons", "state": "approved", "sdk": "galaxia-python",
			 "online": true, "address": "10.0.100.42"},
			{"id": "esp32-654321", "name": "Goal sensor", "state": "approved", "sdk": "galaxia-esp32",
			 "online": %[2]t, "address": ""},
			{"id": "phone-a1b2c3", "name": "Referee phone", "state": "approved", "sdk": "galaxia-phone",
			 "online": true, "address": "10.0.100.60"}],
		"web": [{"address": "10.0.100.20", "lastSeen": %[3]q, "who": "", "page": "/panels/scoring/red_near"},
			{"address": "10.0.100.60", "lastSeen": %[4]q, "who": "", "page": "/panels/element"}],
		"cameras": {"receivers": [{"address": "10.0.100.20", "computer": "GALAXIA", "live": true, "recording": false,
			"cameras": [
				{"name": "field-pc", "from": "10.0.100.5", "live": true, "width": 1280, "height": 720},
				{"name": "field-pc-2", "from": "10.0.100.5", "live": true, "width": 1280, "height": 720},
				{"name": "pi", "label": "Bench side", "from": "10.0.100.43", "live": %[2]t, "width": 1280,
				 "height": 720, "problem": ""}]}]}}`,
		map[bool]string{true: "", false: `{"station": "R1", "team": 5987, "address": "10.59.87.20",
			"robotLinked": true, "radioLinked": true},
			{"station": "B2", "team": 1690, "address": "10.16.90.20", "robotLinked": false, "radioLinked": false}`}[sim.dsControl],
		sim.goalSensorOnline(), time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339))
	if err := json.Unmarshal([]byte(data), clients); err != nil {
		return nil, err
	}
	for i := range clients.Web {
		for _, grant := range sim.grants {
			if grant.Address == clients.Web[i].Address && grant.Access != "blocked" {
				clients.Web[i].Who = grant.Name
			}
		}
	}
	return clients, nil
}

// goalSensorOnline makes the goal sensor come and go, so that the Health tab has drops to show: it is away for its
// first 45 seconds, then there for a minute and a half and away for a minute and a half, over and over.
func (sim *SimulatedHardware) goalSensorOnline() bool {
	phase := int(time.Since(sim.started)/(45*time.Second)) % 4
	return phase == 1 || phase == 2
}

func (sim *SimulatedHardware) SetFmsAccess(ctx context.Context, grants []AddressGrant) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.fmsRunning {
		return errors.New("Galaxia FMS is not running")
	}
	sim.grants = append([]AddressGrant(nil), grants...)
	return nil
}

// FmsGrants is what the pretend Galaxia was last told, for the tests.
func (sim *SimulatedHardware) FmsGrants() []AddressGrant {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return append([]AddressGrant(nil), sim.grants...)
}

type simulatedRadio struct {
	sim     *SimulatedHardware
	address string
}

func (radio *simulatedRadio) Status(ctx context.Context) (*RadioStatus, error) {
	sim := radio.sim
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.radioAnswers() || time.Now().Before(sim.flashingTil) {
		return nil, fmt.Errorf("dial tcp %s:80: i/o timeout", radio.address)
	}
	if sim.nextMode != "" {
		sim.radioMode, sim.nextMode = sim.nextMode, ""
		sim.teamAp = nil
	}
	mode := sim.Profile.Modes[sim.radioMode]
	if mode == nil || mode.Radio.Address != radio.address {
		// The robot radio answers at its management address, unless the field radio is there, and at its team's.
		robot := sim.robotRadio
		if radio.address == RobotRadioTeamAddress(robot.TeamNumber) ||
			radio.address == DefaultRobotRadioAddress && (mode == nil || mode.Radio.Address != radio.address) {
			return &RadioStatus{Version: RadioFirmwareVersion, Status: "ACTIVE", Mode: "TEAM_ROBOT_RADIO",
				TeamNumber: robot.TeamNumber, NetworkStatus6: simulatedLink(strconv.Itoa(robot.TeamNumber),
					robot.WpaKey6, sim.robotLinked())}, nil
		}
		return nil, fmt.Errorf("dial tcp %s:80: i/o timeout", radio.address)
	}
	if mode.Radio.TeamAccessPoint == nil {
		return &RadioStatus{Version: "VH-109_AP_PRACTICE_1.2.9", Status: "ACTIVE", Channel: 5,
			StationStatuses: map[string]*RadioLinkState{"red1": {Ssid: "5987", IsLinked: true}}}, nil
	}
	status := &RadioStatus{Version: RadioFirmwareVersion, Status: "ACTIVE", Mode: "TEAM_ROBOT_RADIO", TeamNumber: 1}
	if sim.teamAp != nil {
		status.Mode, status.TeamNumber = "TEAM_ACCESS_POINT", sim.teamAp.TeamNumber
		status.NetworkStatus6 = simulatedLink(strconv.Itoa(sim.teamAp.TeamNumber), sim.teamAp.WpaKey6,
			sim.robotLinked())
	}
	return status, nil
}

// robotLinked says whether the pretend robot radio would join the field radio as it is now: in normal mode, the
// access point's team and key are the robot's; in FMS mode, Galaxia has the robot team's key.
func (sim *SimulatedHardware) robotLinked() bool {
	robot := sim.robotRadio
	mode := sim.Profile.Modes[sim.radioMode]
	if mode == nil {
		return false
	}
	if mode.Radio.TeamAccessPoint != nil {
		return sim.teamAp != nil && sim.teamAp.TeamNumber == robot.TeamNumber && sim.teamAp.WpaKey6 == robot.WpaKey6
	}
	key, ok := sim.teamWpaKeys[robot.TeamNumber]
	return ok && key == robot.WpaKey6
}

// simulatedLink is a 6 GHz network as a radio reports it, with its key's hash.
func simulatedLink(ssid, key string, linked bool) *RadioLinkState {
	const salt = "simulatedsalt"
	sum := sha256.Sum256([]byte(key + salt))
	link := &RadioLinkState{Ssid: ssid, IsLinked: linked, HashedWpaKey: hex.EncodeToString(sum[:]), WpaKeySalt: salt}
	if linked {
		link.SignalNoiseRatio, link.RxRateMbps, link.TxRateMbps, link.BandwidthUsedMbps = 38, 516.2, 412.9, 1.8
	}
	return link
}

func (radio *simulatedRadio) ConfigureRobotRadio(ctx context.Context, config RobotRadioSettings) error {
	radio.sim.mutex.Lock()
	defer radio.sim.mutex.Unlock()
	radio.sim.robotRadio = config
	return nil
}

func (radio *simulatedRadio) UploadFirmware(
	ctx context.Context, path, checksum string, progress func(sent, total int64),
) error {
	const total = 24 << 20
	for sent := int64(0); sent <= total; sent += total / 20 {
		progress(sent, total)
		time.Sleep(radio.sim.wait(100 * time.Millisecond))
	}
	sim := radio.sim
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	for id, mode := range sim.Profile.Modes {
		if mode.Radio.Firmware != "" && strings.EqualFold(sim.Profile.Resolve(mode.Radio.Firmware), path) {
			sim.nextMode = sim.Profile.RadioOwner(id)
		}
	}
	sim.flashingTil = time.Now().Add(sim.wait(25 * time.Second))
	return nil
}

func (radio *simulatedRadio) ConfigureTeamAccessPoint(ctx context.Context, config TeamAccessPoint) error {
	// Refuse what the real radio refuses, so the simulation shows the same error.
	config.WpaKey24 = config.wpaKey24()
	for name, key := range map[string]string{"wpaKey6": config.WpaKey6, "wpaKey24": config.WpaKey24} {
		if !robotRadioKeyPattern.MatchString(key) {
			return fmt.Errorf("the radio answered 400 Bad Request: invalid configuration: invalid %s length: %d "+
				"(expecting 8-16)", name, len(key))
		}
	}
	radio.sim.mutex.Lock()
	defer radio.sim.mutex.Unlock()
	radio.sim.teamAp = &config
	radio.sim.flashingTil = time.Now().Add(radio.sim.wait(5 * time.Second))
	return nil
}

type simulatedSwitch struct {
	sim *SimulatedHardware
}

func (sw *simulatedSwitch) Commands(modeId string) []string {
	return ProCurveCommands(sw.sim.Profile, modeId)
}

func (sw *simulatedSwitch) Apply(ctx context.Context, modeId string, log func(string)) error {
	log("ProCurve J9021A Switch 2810-24G")
	for _, command := range sw.Commands(modeId) {
		log("> " + command)
		time.Sleep(sw.sim.wait(120 * time.Millisecond))
	}
	sw.sim.mutex.Lock()
	sw.sim.switchMode = modeId
	sw.sim.mutex.Unlock()
	return nil
}

func (sw *simulatedSwitch) Inspect(ctx context.Context) (*SwitchSnapshot, error) {
	if err := sw.sim.switchError(); err != nil {
		return nil, err
	}
	sw.sim.mutex.Lock()
	mode := sw.sim.Profile.Modes[sw.sim.switchMode]
	sw.sim.mutex.Unlock()
	layout := map[int]PortVlans{}
	if mode != nil {
		layout = sw.sim.Profile.portLayout(mode)
	}
	power := sw.sim.Profile.portPower()
	// Up since a while before the app started, with a cable at port 14 that picks up errors now and then.
	running := time.Since(sw.sim.started)
	snapshot := &SwitchSnapshot{Uptime: 3*time.Hour + running}
	for port := 1; port <= 24; port++ {
		entry := SwitchPort{Port: port, Enabled: true, Speed: "1000FDx"}
		if on, ruled := power[port]; ruled && !on {
			entry.Enabled = false
		}
		for _, thing := range simulatedThings {
			if thing.port == port && entry.Enabled {
				entry.Up = true
				vlan := layout[port].Untagged
				if vlan == 0 {
					vlan = 100
				}
				entry.Macs = append(entry.Macs, MacEntry{Mac: thing.mac, Vlan: vlan})
			}
		}
		if settings := sw.sim.Profile.Internet; containsInt(settings.ports(), port) {
			// The venue's cable and the Wi-Fi router's WAN port, once the internet is set up: each hears the other,
			// and the venue's side its gateway too.
			entry.Up = true
			entry.Macs = []MacEntry{{Mac: "30:de:4b:c8:00:01", Vlan: settings.vlan()}}
			if port == settings.uplinkPort() {
				entry.Macs = []MacEntry{{Mac: "00:1b:17:00:04:01", Vlan: settings.vlan()},
					{Mac: "00:1b:17:00:04:02", Vlan: settings.vlan()}}
			}
		}
		if port == sw.sim.Profile.Switch.Ports["ap"] && sw.sim.hasFault("radio") {
			entry.Up, entry.Macs = false, nil
		}
		if port == 14 {
			entry.InErrors = 1200 + uint64(running/(25*time.Second))
			entry.OutErrors = 40 + uint64(running/(4*time.Minute))
		}
		snapshot.Ports = append(snapshot.Ports, entry)
	}
	return snapshot, nil
}

func (sw *simulatedSwitch) Identify(ctx context.Context) (*SwitchIdentity, error) {
	if err := sw.sim.switchError(); err != nil {
		return nil, err
	}
	return ParseSwitchIdentity("ProCurve J9021A Switch 2810-24G\n System Name : Galaxia-Field\n" +
		" Software revision  : N.11.25\n"), nil
}

// simulatedHP1700 is a pretend ProCurve 1700, set through its pretend page and read as it would be over SNMP.
type simulatedHP1700 struct {
	simulatedSwitch
}

// simulatedHandWait is how long the pretend person takes to set the VLANs on the switch's page.
const simulatedHandWait = 15 * time.Second

func (sw *simulatedHP1700) Commands(modeId string) []string {
	return HP1700Steps(sw.sim.Profile, modeId, nil)
}

// Apply sets the pretend switch the way the real one is set, through its page, unless the pretend page is down
// (simulatedHP1700ByHand), when a pretend person makes the clicks a little later.
func (sw *simulatedHP1700) Apply(ctx context.Context, modeId string, log func(string)) error {
	plan := planHP1700(sw.sim.Profile, modeId, sw.vlans())
	if err := plan.refusal(sw.sim.Profile); err != nil {
		return err
	}
	for _, note := range plan.notes() {
		log(note)
	}
	sw.sim.mutex.Lock()
	defer sw.sim.mutex.Unlock()
	if !simulatedHP1700ByHand {
		log("Setting the VLANs on the switch's page (simulated).")
		sw.sim.switchMode, sw.sim.handMode = modeId, ""
		maps.DeleteFunc(sw.sim.otherVlans, func(port, _ int) bool { _, set := plan.want[port]; return set })
		log("Set on the switch's page and checked over SNMP.")
		return nil
	}
	if sw.sim.handMode != modeId {
		sw.sim.handMode, sw.sim.handDone = modeId, time.Now().Add(sw.sim.wait(simulatedHandWait))
	}
	return ErrManualStep
}

// simulatedHP1700ByHand makes the pretend 1700's page unreachable, so that a change falls back to the steps by hand.
var simulatedHP1700ByHand = false

func (sw *simulatedHP1700) ManualSteps(ctx context.Context, modeId string) []string {
	return HP1700Steps(sw.sim.Profile, modeId, sw.vlans())
}

func (sw *simulatedHP1700) Verify(ctx context.Context, modeId string) (string, error) {
	return sw.vlans().differencesFrom(sw.sim.Profile, modeId), nil
}

func (sw *simulatedHP1700) Identify(ctx context.Context) (*SwitchIdentity, error) {
	if err := sw.sim.switchError(); err != nil {
		return nil, err
	}
	return ParseSwitchIdentity("ProCurve J9080A Switch 1700-24, revision VA.02.09\n System Name : Galaxia-Field\n"), nil
}

func (sw *simulatedHP1700) ReadVlans(ctx context.Context) (*SwitchVlans, error) {
	return sw.vlans(), sw.sim.switchError()
}

// vlans is what the pretend switch would say over SNMP: the VLANs of the mode it was last set to.
func (sw *simulatedHP1700) vlans() *SwitchVlans {
	sim := sw.sim
	sim.mutex.Lock()
	if sim.handMode != "" && !time.Now().Before(sim.handDone) {
		sim.switchMode, sim.handMode = sim.handMode, ""
	}
	mode, others := sim.switchMode, maps.Clone(sim.otherVlans)
	sim.mutex.Unlock()
	vlans := &SwitchVlans{Members: map[int][]int{}, Untagged: map[int][]int{}, Pvid: map[int]int{}}
	for port, layout := range hp1700Layout(sim.Profile, mode) {
		if other, ok := others[port]; ok {
			layout = hp1700Port{pvid: other, members: []int{other}}
		}
		vlans.Pvid[port] = layout.pvid
		vlans.Untagged[layout.pvid] = append(vlans.Untagged[layout.pvid], port)
		for _, vlan := range layout.members {
			vlans.Members[vlan] = append(vlans.Members[vlan], port)
		}
	}
	return vlans
}

func (sim *SimulatedHardware) SetInternet(ctx context.Context, routing InternetRouting, on bool) error {
	time.Sleep(sim.wait(300 * time.Millisecond))
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.internet = nil
	if on {
		copied := routing
		sim.internet = &copied
	}
	return nil
}

// RouteNextHop routes as SetInternet left the pretend computer: 10.0.0.0/8 to the field radio always, the rest to the
// Wi-Fi router while the internet is on.
func (sim *SimulatedHardware) RouteNextHop(ctx context.Context, ip string) (string, error) {
	_, _, gateway := sim.Profile.fieldAddressing()
	if network := sim.Profile.fieldNetwork(); network != nil && network.Contains(net.ParseIP(ip)) {
		return "", nil
	}
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.internet != nil && !strings.HasPrefix(ip, "10.") {
		return sim.internet.Router, nil
	}
	return gateway, nil
}

// RouteHops pretends the venue's network is 172.16.4.x, past the Wi-Fi router.
func (sim *SimulatedHardware) RouteHops(ctx context.Context, ip string, hops int) []string {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.internet == nil {
		return nil
	}
	return []string{sim.internet.Router, "172.16.4.1"}
}

// AskDns pretends the Wi-Fi router is in router mode, and this computer's own lookups follow the internet switch.
func (sim *SimulatedHardware) AskDns(ctx context.Context, server, name string) (int, error) {
	ip, _, _ := sim.Profile.fieldAddressing()
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if server == ip && sim.internet == nil {
		return 0, ErrDnsRefused
	}
	return 1, nil
}

func (sim *SimulatedHardware) FetchText(ctx context.Context, url string) (string, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.internet == nil {
		return "", errors.New("no route to the internet")
	}
	return internetTestText, nil
}

func (sim *SimulatedHardware) SetupShare(ctx context.Context, setup ShareSetup) error {
	time.Sleep(sim.wait(400 * time.Millisecond))
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	copied := setup
	sim.share = &copied
	return nil
}

func (sim *SimulatedHardware) RemoveShare(ctx context.Context, setup ShareSetup) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.share = nil
	return nil
}

func (sim *SimulatedHardware) SetShareFirewall(ctx context.Context, addresses []string) error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.shareFirewall = append([]string(nil), addresses...)
	return nil
}

// Share is the pretend shared folder and the addresses its firewall rule lets in, for the tests.
func (sim *SimulatedHardware) Share() (*ShareSetup, []string) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return sim.share, append([]string(nil), sim.shareFirewall...)
}
