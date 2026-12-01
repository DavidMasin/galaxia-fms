// A pretend field, for trying the app on any computer (galaxia-field.exe -simulate) and for the tests. It behaves
// like the real one in the ways a mode change notices: the radio takes a while to flash and comes back on the other
// firmware at the other address, and the switch answers like a ProCurve.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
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
	firewall    bool
	teamAp      *TeamAccessPoint
}

func NewSimulatedHardware(profile *Profile, startMode string) *SimulatedHardware {
	sim := &SimulatedHardware{
		Profile: profile, Speed: 1, radioMode: startMode, switchMode: startMode,
		addresses: []string{"10.0.100.5/24", "192.168.69.5/24"},
	}
	if mode := profile.Modes[startMode]; mode != nil && mode.Radio.TeamAccessPoint != nil {
		config := *mode.Radio.TeamAccessPoint
		sim.teamAp = &config
	}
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

func (sim *SimulatedHardware) Switch() SwitchDriver {
	return &simulatedSwitch{sim: sim}
}

func (sim *SimulatedHardware) Adapters() []string {
	return []string{"Ethernet", "Wi-Fi"}
}

func (sim *SimulatedHardware) AdapterAddresses(adapter string) ([]string, error) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return append([]string(nil), sim.addresses...), nil
}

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
	stations := []StationHealth{{Station: "R1", Team: 5987, DriverStation: !sim.dsControl, RadioLinked: true,
		RobotLinked: !sim.dsControl, Battery: 12.4, TripTimeMs: 4, SignalNoise: 38}}
	for _, id := range []string{"R2", "R3", "B1", "B2", "B3"} {
		stations = append(stations, StationHealth{Station: id})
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
	return true
}

type simulatedRadio struct {
	sim     *SimulatedHardware
	address string
}

func (radio *simulatedRadio) Status(ctx context.Context) (*RadioStatus, error) {
	sim := radio.sim
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if time.Now().Before(sim.flashingTil) {
		return nil, fmt.Errorf("dial tcp %s:80: i/o timeout", radio.address)
	}
	if sim.nextMode != "" {
		sim.radioMode, sim.nextMode = sim.nextMode, ""
		sim.teamAp = nil
	}
	mode := sim.Profile.Modes[sim.radioMode]
	if mode == nil || mode.Radio.Address != radio.address {
		return nil, fmt.Errorf("dial tcp %s:80: i/o timeout", radio.address)
	}
	if mode.Radio.TeamAccessPoint == nil {
		return &RadioStatus{Version: "VH-109_AP_PRACTICE_1.2.9", Status: "ACTIVE", Channel: 5,
			StationStatuses: map[string]*RadioLinkState{"red1": {Ssid: "5987", IsLinked: true}}}, nil
	}
	status := &RadioStatus{Version: "1.2.9", Status: "ACTIVE", Mode: "TEAM_ROBOT_RADIO", TeamNumber: 1}
	if sim.teamAp != nil {
		status.Mode, status.TeamNumber = "TEAM_ACCESS_POINT", sim.teamAp.TeamNumber
	}
	return status, nil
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
			sim.nextMode = id
		}
	}
	sim.flashingTil = time.Now().Add(sim.wait(25 * time.Second))
	return nil
}

func (radio *simulatedRadio) ConfigureTeamAccessPoint(ctx context.Context, config TeamAccessPoint) error {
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

func (sw *simulatedSwitch) Identify(ctx context.Context) (*SwitchIdentity, error) {
	return ParseSwitchIdentity("ProCurve J9021A Switch 2810-24G\n System Name : Galaxia-Field\n" +
		" Software revision  : N.11.25\n"), nil
}
