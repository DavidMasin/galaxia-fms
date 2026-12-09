// The field's cables, from the profile: which switch port each thing plugs into, and which VLANs that port is in
// in each mode. Setup and the first-run guide show it, so the cabling instructions always match the ports the app
// sets.

package fieldctl

import (
	"fmt"
	"sort"
	"strings"
)

// WiringRow is one switch port with something to plug into it.
type WiringRow struct {
	Port int    `json:"port"`
	What string `json:"what"`
	// Per mode id, the port's VLANs in that mode ("VLAN 10", "VLAN 1, and 10 to 60 tagged").
	Vlans map[string]string `json:"vlans"`
}

// WiringMode is a mode, in the order the field shows them.
type WiringMode struct {
	Id    string `json:"id"`
	Title string `json:"title"`
}

// Wiring is the whole cabling of the field.
type Wiring struct {
	Rows  []WiringRow  `json:"rows"`
	Modes []WiringMode `json:"modes"`
	// What the ports not in Rows are for.
	OtherPorts string `json:"otherPorts"`
	// Things to know about the cabling, one sentence each.
	Notes []string `json:"notes"`
}

// stationTitle is "Red 1" for red1.
func stationTitle(role string) string {
	for _, color := range []string{"red", "blue"} {
		if number, ok := strings.CutPrefix(role, color); ok {
			return strings.ToUpper(color[:1]) + color[1:] + " " + number
		}
	}
	return role
}

// wiringWhat says what plugs into a role's port.
func (profile *Profile) wiringWhat(role string) string {
	switch role {
	case "ap":
		return nonEmpty(profile.Radio.Model, "Field radio") + " field radio (its Ethernet cable)"
	case "fms":
		return "This computer, the FMS computer (" + nonEmpty(profile.Adapter, "its field adapter") + ")"
	case "devices":
		return nonEmpty(profile.DevicesAccessPoint, "The field devices' Wi-Fi") + ": one of its LAN ports " +
			"(the field devices' and phones' Wi-Fi)"
	}
	if strings.HasPrefix(role, "red") || strings.HasPrefix(role, "blue") {
		return stationTitle(role) + " driver station computer"
	}
	return strings.ToUpper(role)
}

// describePortVlans is a port's VLANs, in words.
func describePortVlans(vlans PortVlans) string {
	text := fmt.Sprintf("VLAN %d", vlans.Untagged)
	if len(vlans.Tagged) > 0 {
		tagged := make([]string, len(vlans.Tagged))
		for i, vlan := range vlans.Tagged {
			tagged[i] = fmt.Sprint(vlan)
		}
		text += ", and " + strings.Join(tagged, ", ") + " tagged"
	}
	return text
}

// Wiring is the field's cabling as the profile has it.
func (profile *Profile) Wiring() Wiring {
	wiring := Wiring{}
	ids := profile.ModeIds()
	for _, id := range ids {
		wiring.Modes = append(wiring.Modes, WiringMode{Id: id, Title: profile.Modes[id].Title})
	}
	what := map[int]string{}
	for role, port := range profile.Switch.Ports {
		if port > 0 {
			what[port] = profile.wiringWhat(role)
		}
	}
	if profile.Internet.Router != "" {
		name := nonEmpty(profile.DevicesAccessPoint, "The field devices' Wi-Fi router")
		what[profile.Internet.uplinkPort()] = "The venue's internet cable"
		what[profile.Internet.routerPort()] = name + ": its WAN port (marked Internet)"
	}
	networkMutex.Lock()
	for port, rule := range profile.Network.Ports {
		if _, taken := what[port]; !taken && rule.Network != "" && rule.Network != NetworkLeave {
			what[port] = nonEmpty(rule.Name, "Set on the Network tab")
		}
	}
	networkMutex.Unlock()
	layouts := map[string]map[int]PortVlans{}
	for _, id := range ids {
		layouts[id] = profile.portLayout(profile.Modes[id])
	}
	ports := make([]int, 0, len(what))
	for port := range what {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	for _, port := range ports {
		row := WiringRow{Port: port, What: what[port], Vlans: map[string]string{}}
		for _, id := range ids {
			if vlans, ok := layouts[id][port]; ok {
				row.Vlans[id] = describePortVlans(vlans)
			} else {
				row.Vlans[id] = "left as it is"
			}
		}
		wiring.Rows = append(wiring.Rows, row)
	}

	field := 0
	if fms := profile.Modes["fms"]; fms != nil {
		if vlans, ok := fms.Switch.Ports["fms"]; ok {
			field = vlans.Untagged
		}
	}
	if profile.Switch.Driver == "hp1700" {
		wiring.OtherPorts = fmt.Sprintf("Every other port is on the field network (VLAN %d) in every mode: a "+
			"spare port there reaches Galaxia and the switch's page.", nonZero(field, 1))
		wiring.Notes = append(wiring.Notes, fmt.Sprintf("The switch's own address (%s) is in VLAN %d only, so "+
			"this computer reaches its page from its own port, in every mode.",
			nonEmpty(profile.Switch.Address, "192.168.2.10"), nonZero(field, 1)))
	} else {
		wiring.OtherPorts = "The app leaves every other port as it is."
	}
	for _, id := range ids {
		mode := profile.Modes[id]
		if mode.Radio.TeamAccessPoint == nil {
			continue
		}
		wiring.Notes = append(wiring.Notes, fmt.Sprintf("In %s every station port is on the field network with "+
			"the Wi-Fi's own addresses, so a driver station on DHCP can get one of those instead of its team's: if "+
			"it cannot reach its robot, give it a static address on its team's network (10.TE.AM.5, mask "+
			"255.255.255.0).", mode.Title))
	}
	return wiring
}

func nonZero(value, fallback int) int {
	if value == 0 {
		return fallback
	}
	return value
}
