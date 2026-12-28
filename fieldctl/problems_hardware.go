// What the field's problems (problems.go) are read from on the real field, and the faults the pretend field can have.

package fieldctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

func (real *RealHardware) AdapterStates() []AdapterState {
	interfaces, _ := net.Interfaces()
	var states []AdapterState
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback == 0 {
			state := AdapterState{Name: iface.Name, Plugged: iface.Flags&net.FlagRunning != 0}
			addresses, _ := iface.Addrs()
			for _, address := range addresses {
				if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil {
					state.Addresses = append(state.Addresses, network.String())
				}
			}
			states = append(states, state)
		}
	}
	return states
}

func (real *RealHardware) FindSwitch(ctx context.Context, addresses []string) string {
	if real.Profile.Switch.Driver != "hp1700" {
		return ""
	}
	for _, address := range addresses {
		profile := *real.Profile
		profile.Switch.Address = address
		if identity, err := newHP1700(&profile).Identify(ctx); err == nil && identity != nil {
			return address
		}
	}
	return ""
}

func (real *RealHardware) FieldAppAt(ctx context.Context, host string) (string, bool) {
	url := "http://" + net.JoinHostPort(host, strconv.Itoa(FieldAppPort)) + "/api/state"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", false
	}
	defer response.Body.Close()
	var state FieldState
	if json.NewDecoder(response.Body).Decode(&state) != nil || len(state.Modes) == 0 || state.Simulated {
		return "", false
	}
	return state.FieldName, true
}

// SimulatedFaults are the faults the pretend field can start with, each one somebody has met on the real field.
var SimulatedFaults = []string{"cable", "adapter", "address", "other-network", "switch-address", "vlans", "radio",
	"second-app", "other-vlan"}

const (
	simulatedOtherAdapter  = "Ethernet 7"
	simulatedSwitchAddress = "10.0.100.3"
)

// SetFault breaks the pretend field, before it is used: "" leaves it whole.
func (sim *SimulatedHardware) SetFault(fault string) error {
	if fault != "" && !slices.Contains(SimulatedFaults, fault) {
		return fmt.Errorf("there is no fault %q to simulate; there are %s", fault, strings.Join(SimulatedFaults, ", "))
	}
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.fault = fault
	switch fault {
	case "adapter":
		sim.Profile.Adapter = "Ethernet 6"
	case "address":
		sim.addresses = []string{"169.254.31.7/16"}
	case "other-network":
		sim.addresses = []string{"192.168.1.30/24"}
	case "switch-address":
		sim.Profile.Switch.Address = "192.168.2.10"
	case "other-vlan":
		// David's switch on 2026-12-24: the school's internet on ports 22 and 23, in a VLAN set by hand.
		sim.otherVlans = map[int]int{22: 900, 23: 900}
	case "vlans":
		for _, id := range sim.Profile.ModeIds() {
			if switchBehind(sim.Profile, sim.radioMode, id) {
				sim.switchMode = id
				break
			}
		}
	}
	return nil
}

func (sim *SimulatedHardware) hasFault(fault string) bool {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	return sim.fault == fault
}

// connected says whether the pretend field can be reached from this computer. The caller holds the mutex.
func (sim *SimulatedHardware) connected() bool {
	switch sim.fault {
	case "cable":
		return false
	case "adapter":
		return sim.Profile.Adapter == simulatedOtherAdapter
	case "address", "other-network":
		return !strings.HasPrefix(sim.addresses[0], "169.254.") && !strings.HasPrefix(sim.addresses[0], "192.168.1.")
	}
	return true
}

// radioAnswers is connected, for the radio. The caller holds the mutex.
func (sim *SimulatedHardware) radioAnswers() bool {
	return sim.connected() && sim.fault != "radio"
}

func (sim *SimulatedHardware) switchError() error {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if !sim.connected() || sim.fault == "switch-address" && sim.Profile.Switch.Address != simulatedSwitchAddress {
		return errors.New("i/o timeout")
	}
	return nil
}

func (sim *SimulatedHardware) AdapterStates() []AdapterState {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	switch sim.fault {
	case "cable":
		return []AdapterState{{Name: nonEmpty(sim.Profile.Adapter, "Ethernet")}, {Name: "Wi-Fi", Plugged: true}}
	case "adapter":
		return []AdapterState{{Name: simulatedOtherAdapter, Plugged: true}, {Name: "Wi-Fi", Plugged: true}}
	}
	return []AdapterState{{Name: nonEmpty(sim.Profile.Adapter, "Ethernet"), Plugged: true, Addresses: sim.addresses},
		{Name: "Wi-Fi", Plugged: true}}
}

func (sim *SimulatedHardware) FindSwitch(ctx context.Context, addresses []string) string {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.connected() && slices.Contains(addresses, simulatedSwitchAddress) {
		return simulatedSwitchAddress
	}
	return ""
}

func (sim *SimulatedHardware) FieldAppAt(ctx context.Context, host string) (string, bool) {
	return "Galaxia Field", sim.hasFault("second-app") && host == "10.0.100.20"
}
