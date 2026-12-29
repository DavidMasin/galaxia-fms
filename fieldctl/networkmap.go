// The network map: everything on the field network, where it is plugged in, and what talks to what. It is put
// together from the switch (which MAC address is on which port), this computer's ARP table (which address each MAC
// has), Galaxia (driver stations, field devices, phones and pages open in a browser) and the stations' health
// (robots). The app keeps it fresh while the Network tab is open, and while any rule needs addresses kept up to date
// in Galaxia.

package fieldctl

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"time"
)

// NetworkMap is the map as the Network tab draws it.
type NetworkMap struct {
	Time      time.Time `json:"time"`
	Simulated bool      `json:"simulated"`
	// The mode the switch's VLANs are in, as far as the app knows.
	Mode   string    `json:"mode"`
	Switch MapSwitch `json:"switch"`
	Nodes  []MapNode `json:"nodes"`
	Flows  []Flow    `json:"flows"`
	// Rules saved but not yet on the switch, and the switch commands that would put them there.
	Pending  bool     `json:"pending"`
	Commands []string `json:"commands"`
	Apply    ApplyRun `json:"apply"`
	// What could not be read, in plain words.
	Problems []string `json:"problems"`
	// The choices the panel offers.
	Stations []string `json:"stations"`
	// The shared folder on this computer, and who may open it.
	Share ShareView `json:"share"`
}

// MapSwitch is the switch and its ports.
type MapSwitch struct {
	Model string `json:"model"`
	// The app read the ports and MAC addresses from it.
	Read   bool      `json:"read"`
	Driver string    `json:"driver"`
	Ports  []MapPort `json:"ports"`
}

// MapPort is one switch port.
type MapPort struct {
	Port int `json:"port"`
	// Its role under switch.ports (red1, ap, fms, devices, ...) and what to call it.
	Role  string `json:"role"`
	Label string `json:"label"`
	// Link and whether it is switched on, when the switch was read.
	Known   bool   `json:"known"`
	Up      bool   `json:"up"`
	Enabled bool   `json:"enabled"`
	Speed   string `json:"speed"`
	// The VLAN it is untagged in, in the switch's mode, and what that lets it reach.
	Vlan     int    `json:"vlan"`
	VlanName string `json:"vlanName"`
	Trunk    bool   `json:"trunk"`
	Reach    string `json:"reach"`
	// One of the internet's two cables: what the switch hears there is the venue's, and is left off the map.
	Venue bool `json:"venue"`
	// Its rule, if any.
	Rule  *PortAccess `json:"rule"`
	Nodes []string    `json:"nodes"`
}

// MapNode is one thing on the map.
type MapNode struct {
	Id string `json:"id"`
	// fms, switch, radio, robot, ds, device, phone, router, camera (a computer with field cameras), computer.
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Detail   string `json:"detail"`
	Mac      string `json:"mac"`
	Ip       string `json:"ip"`
	Vendor   string `json:"vendor"`
	Port     int    `json:"port"`
	Parent   string `json:"parent"`
	Wireless bool   `json:"wireless"`
	Online   bool   `json:"online"`
	Team     int    `json:"team,omitempty"`
	Station  string `json:"station,omitempty"`
	// The Galaxia page it has open, and as whom.
	Page string `json:"page,omitempty"`
	Who  string `json:"who,omitempty"`
	// Its own rule (by MAC), and what it may do once its port's rule is added in.
	Rule      *Access `json:"rule"`
	Effective Access  `json:"effective"`
	// The field cameras plugged into it, and whether it collects all cameras' pictures.
	Cameras         []string `json:"cameras,omitempty"`
	CollectsCameras bool     `json:"collectsCameras,omitempty"`
	// Its rules need an address the app does not know yet.
	NoAddress bool `json:"noAddress,omitempty"`
	// Whether the field is reaching it, and how that is going, for what the field keeps trying to reach.
	Link *Link `json:"link,omitempty"`
}

// Flow is data travelling between two things, along the cables in Path.
type Flow struct {
	From string `json:"from"`
	To   string `json:"to"`
	// control (driver station and FMS), drive (driver station and robot), device, web, config (FMS and radio), camera.
	Kind   string   `json:"kind"`
	Label  string   `json:"label"`
	Active bool     `json:"active"`
	Path   []string `json:"path"`
}

// ApplyRun is the last time the rules were sent to the switch from the map.
type ApplyRun struct {
	Running bool      `json:"running"`
	Log     []string  `json:"log"`
	Error   string    `json:"error"`
	Manual  bool      `json:"manual"`
	Done    time.Time `json:"done"`
	// Why it ran: David pressed Apply, or a team moved station.
	Reason string `json:"reason"`
}

// networkInputs is everything a map is made from.
type networkInputs struct {
	profile   *Profile
	rules     NetworkSettings
	mode      string
	snapshot  *SwitchSnapshot
	neighbors []Neighbor
	// fieldNets are the subnets of the field adapter: computers this computer knows only from its ARP table are
	// put on the map only when they are in one, so the school's Wi-Fi (or any other adapter) stays off it.
	fieldNets  []*net.IPNet
	ownMacs    []string
	clients    *FmsClients
	health     []StationHealth
	fmsRunning bool
	links      map[string]*Link
}

var stationIds = map[string]string{"R1": "red1", "R2": "red2", "R3": "red3", "B1": "blue1", "B2": "blue2",
	"B3": "blue3"}

// StationTitle is "Red 1" for red1.
func StationTitle(role string) string {
	for _, color := range []string{"red", "blue"} {
		if strings.HasPrefix(role, color) {
			return strings.ToUpper(color[:1]) + color[1:] + " " + strings.TrimPrefix(role, color)
		}
	}
	return role
}

func roleLabel(role string) string {
	switch role {
	case "ap":
		return "Field radio"
	case "fms":
		return "FMS computer"
	case "devices":
		return "Field devices Wi-Fi"
	case "":
		return ""
	}
	if containsString(StationRoles, role) {
		return StationTitle(role) + " driver station"
	}
	return role
}

// reach says what a port in a VLAN can talk to.
func reach(profile *Profile, mode *ModeConfig, vlan int, enabled bool) string {
	if !enabled {
		return "Nothing: the port is switched off."
	}
	if vlan == profile.Network.isolatedVlan() {
		return "Nothing: it has a VLAN to itself."
	}
	if profile.Internet.Router != "" && vlan == profile.Internet.vlan() {
		return "The venue's internet, and nothing on the field."
	}
	if mode == nil {
		return ""
	}
	if fms, ok := mode.Switch.Ports["fms"]; ok && fms.Untagged == vlan {
		return "The FMS, Galaxia, field devices and every other computer on the field network."
	}
	for _, station := range StationRoles {
		if ports, ok := mode.Switch.Ports[station]; ok && ports.Untagged == vlan {
			return StationTitle(station) + "'s robot, and the FMS through the field radio, as that station's " +
				"driver station does."
		}
	}
	return fmt.Sprintf("Whatever else is in VLAN %d.", vlan)
}

// buildNetworkMap puts the map together.
func buildNetworkMap(in networkInputs) *NetworkMap {
	profile := in.profile
	mode := profile.Modes[in.mode]
	result := &NetworkMap{Time: time.Now(), Mode: in.mode, Stations: StationRoles}
	result.Switch = MapSwitch{Model: profile.Switch.Model, Driver: profile.Switch.Driver, Read: in.snapshot != nil}

	// A MAC address can be in the ARP table more than once: a laptop that was on the school's Wi-Fi with the field
	// PC keeps that old address there beside its field one. The address on the field network is the one to show,
	// and the one Galaxia sees it under.
	if in.fieldNets == nil {
		in.fieldNets = fieldNets(nil, mode)
	}
	ipOf, macOfIp := map[string]string{}, map[string]string{}
	for _, neighbor := range in.neighbors {
		macOfIp[neighbor.Ip] = neighbor.Mac
		if ipOf[neighbor.Mac] == "" || !onNets(in.fieldNets, ipOf[neighbor.Mac]) && onNets(in.fieldNets, neighbor.Ip) {
			ipOf[neighbor.Mac] = neighbor.Ip
		}
	}
	own := map[string]bool{}
	for _, mac := range in.ownMacs {
		own[mac] = true
	}

	nodes := map[string]*MapNode{}
	var order []string
	add := func(node *MapNode) *MapNode {
		if nodes[node.Id] == nil {
			order = append(order, node.Id)
			nodes[node.Id] = node
		}
		return nodes[node.Id]
	}
	fmsPort, apPort, devicesPort := profile.Switch.Ports["fms"], profile.Switch.Ports["ap"],
		profile.Switch.Ports["devices"]
	add(&MapNode{Id: "switch", Kind: "switch", Name: nonEmpty(profile.Switch.Model, "Field switch"),
		Detail: profile.Switch.Address, Online: true})
	add(&MapNode{Id: "fms", Kind: "fms", Name: "This computer", Detail: "Galaxia FMS and the field app",
		Port: fmsPort, Parent: "switch", Ip: "10.0.100.5", Online: true})
	if mode != nil {
		add(&MapNode{Id: "radio", Kind: "radio", Name: nonEmpty(profile.Radio.Model, "Field radio"),
			Detail: mode.Radio.Address, Ip: mode.Radio.Address, Port: apPort, Parent: "switch", Online: true})
		if address := mode.Address; address.Kind == "static" && address.Ip != "" {
			nodes["fms"].Ip = address.Ip
		}
	}

	// What the switch has learned, port by port.
	layout := map[int]PortVlans{}
	if mode != nil {
		layout = profile.portLayout(mode)
	}
	portCount := 24
	for _, number := range profile.Switch.Ports {
		portCount = max(portCount, number)
	}
	for number := range in.rules.Ports {
		portCount = max(portCount, number)
	}
	seen := map[int]SwitchPort{}
	if in.snapshot != nil {
		for _, port := range in.snapshot.Ports {
			seen[port.Port] = port
			portCount = max(portCount, port.Port)
		}
	}
	// What is behind the internet's two cables (the venue's network, and the Wi-Fi router's WAN side) is not on the
	// field: a school's switch port alone can hear a hundred of the school's computers.
	venuePort := func(number int) bool {
		return containsInt(profile.Internet.ports(), number) && profile.roleOfPort(number) == ""
	}
	venueMacs := map[string]bool{}
	var router *MapNode
	routerIp := nonEmpty(profile.Internet.Router, DefaultInternetRouter)
	for number := 1; number <= portCount; number++ {
		port, known := seen[number]
		role := profile.roleOfPort(number)
		if !known || role == "ap" || role == "fms" {
			continue
		}
		if venuePort(number) {
			for _, entry := range port.Macs {
				venueMacs[entry.Mac] = true
			}
			continue
		}
		for _, entry := range port.Macs {
			if own[entry.Mac] {
				continue
			}
			// An address off the field network is one the device had before (the school's Wi-Fi, or a robot
			// radio's DHCP) still in the ARP table: it is not where the device is now, so the map leaves it out.
			ip := ipOf[entry.Mac]
			if !onNets(in.fieldNets, ip) {
				ip = ""
			}
			node := add(&MapNode{Id: "mac:" + entry.Mac, Kind: "computer", Mac: entry.Mac, Ip: ip,
				Vendor: Vendor(entry.Mac), Port: number, Parent: "switch", Online: port.Up})
			if containsString(StationRoles, role) {
				node.Kind, node.Station = "ds", role
			}
			if role == "devices" {
				if router == nil && (strings.HasPrefix(node.Vendor, "TP-Link") || ip != "" && ip == routerIp) {
					node.Kind, router = "router", node
				} else {
					node.Wireless = true
				}
			}
		}
	}
	// Computers this computer has talked to that the switch did not place (a switch set up by hand cannot say), on
	// the field network only: the ARP table also holds whatever else this computer is connected to.
	for _, neighbor := range in.neighbors {
		if nodes["mac:"+neighbor.Mac] != nil || own[neighbor.Mac] || venueMacs[neighbor.Mac] || neighbor.Ip == profile.Switch.Address ||
			(nodes["radio"] != nil && neighbor.Ip == nodes["radio"].Ip) || !onNets(in.fieldNets, neighbor.Ip) {
			continue
		}
		add(&MapNode{Id: "mac:" + neighbor.Mac, Kind: "computer", Mac: neighbor.Mac, Ip: neighbor.Ip,
			Vendor: Vendor(neighbor.Mac), Online: true})
	}
	if devicesPort > 0 {
		if router == nil {
			router = add(&MapNode{Id: "router", Kind: "router", Port: devicesPort, Parent: "switch",
				Online: seen[devicesPort].Up || in.snapshot == nil})
		}
		router.Name = "Field devices Wi-Fi"
		router.Detail = "galaxia-devices"
		for _, id := range order {
			if node := nodes[id]; node.Wireless && node.Port == devicesPort {
				node.Parent = router.Id
			}
		}
	}

	// Who is who, from Galaxia.
	byIp := map[string]*MapNode{}
	for _, id := range order {
		if node := nodes[id]; node.Ip != "" {
			byIp[node.Ip] = node
		}
	}
	// Galaxia names a computer by the address it came from; the ARP table says which MAC address, and so which
	// port, that is.
	nodeAt := func(address string) *MapNode {
		if node := byIp[address]; node != nil {
			return node
		}
		if node := nodes["mac:"+macOfIp[address]]; node != nil && macOfIp[address] != "" {
			if node.Ip == "" || !onNets(in.fieldNets, node.Ip) {
				node.Ip = address
			}
			byIp[address] = node
			return node
		}
		return nil
	}
	if in.clients != nil {
		for _, ds := range in.clients.DriverStations {
			role := stationIds[ds.Station]
			node := nodeAt(ds.Address)
			if node == nil {
				// On a station's network the switch sees the driver station's MAC address on that station's port,
				// but this computer's ARP table never does: it is reached through the radio.
				for _, id := range order {
					if candidate := nodes[id]; candidate.Kind == "ds" && candidate.Station == role {
						node = candidate
						break
					}
				}
			}
			if node == nil {
				node = add(&MapNode{Id: "ds-" + ds.Station, Kind: "ds", Port: profile.Switch.Ports[role],
					Parent: "switch", Station: role})
			}
			node.Kind, node.Team, node.Station, node.Online = "ds", ds.Team, role, true
			if node.Ip == "" {
				node.Ip = ds.Address
			}
			node.Name = fmt.Sprintf("Driver station %d", ds.Team)
			node.Detail = StationTitle(role)
		}
		for _, device := range in.clients.Devices {
			if device.Address == "" {
				continue
			}
			node := nodeAt(device.Address)
			if node == nil {
				node = add(&MapNode{Id: "ip:" + device.Address, Ip: device.Address, Wireless: true})
				if router != nil {
					node.Port, node.Parent = router.Port, router.Id
				}
				byIp[device.Address] = node
			}
			node.Kind, node.Name, node.Online = "device", device.Name, device.Online
			node.Link = in.links["device:"+device.Id]
			node.Detail = "Field device " + device.Id
			if device.Sdk == "galaxia-phone" {
				node.Kind, node.Detail = "phone", "Phone or tablet as a field element"
			}
		}
		for _, client := range in.clients.Web {
			if client.Address == "" || isLoopbackText(client.Address) {
				continue
			}
			node := nodeAt(client.Address)
			if node == nil {
				node = add(&MapNode{Id: "ip:" + client.Address, Kind: "computer", Ip: client.Address})
				byIp[client.Address] = node
			}
			node.Page, node.Who = client.Page, client.Who
			if time.Since(client.LastSeen) < 30*time.Second {
				node.Online = true
			}
		}
	}

	// The cameras: the computers they are plugged into, and the one that collects their pictures.
	type cameraFlow struct {
		from, to string
		live     bool
	}
	var cameraFlows []cameraFlow
	if in.clients != nil {
		at := func(address string) *MapNode {
			if address == "" || isLoopbackText(address) {
				return nodes["fms"]
			}
			node := nodeAt(address)
			if node == nil {
				node = add(&MapNode{Id: "ip:" + address, Kind: "computer", Ip: address})
				byIp[address] = node
			}
			return node
		}
		for _, receiver := range in.clients.Cameras.Receivers {
			collector := at(receiver.Address)
			collector.CollectsCameras = true
			collector.Online = collector.Online || receiver.Live
			index := map[string]int{}
			for _, camera := range receiver.Cameras {
				if camera.From == "" {
					continue
				}
				// A camera on the collecting computer itself comes from its own loopback address.
				node := collector
				if !isLoopbackText(camera.From) {
					node = at(camera.From)
				}
				node.Cameras = append(node.Cameras, nonEmpty(camera.Label, camera.Name))
				if camera.Live && receiver.Live {
					node.Online = true
				}
				if node.Kind == "computer" && node != collector {
					node.Kind = "camera"
				}
				if node == collector {
					continue
				}
				if known, ok := index[node.Id]; ok {
					cameraFlows[known].live = cameraFlows[known].live || camera.Live && receiver.Live
					continue
				}
				index[node.Id] = len(cameraFlows)
				cameraFlows = append(cameraFlows, cameraFlow{node.Id, collector.Id, camera.Live && receiver.Live})
			}
		}
	}

	// Robots, from the stations' health; in a mode for one team, that team's robot.
	for _, station := range in.health {
		if station.Team == 0 {
			continue
		}
		role := stationIds[station.Station]
		detail := StationTitle(role)
		if station.RobotLinked {
			detail += fmt.Sprintf(" · %.1f V · %d ms", station.Battery, station.TripTimeMs)
		}
		add(&MapNode{Id: "robot-" + station.Station, Kind: "robot", Name: fmt.Sprintf("Robot %d", station.Team),
			Detail: detail, Team: station.Team, Station: role, Parent: "radio", Wireless: true,
			Online: station.RadioLinked || station.RobotLinked})
	}
	if mode != nil && mode.Radio.TeamAccessPoint != nil && mode.Radio.TeamAccessPoint.TeamNumber > 0 {
		team := mode.Radio.TeamAccessPoint.TeamNumber
		node := add(&MapNode{Id: "robot-team", Kind: "robot", Name: fmt.Sprintf("Robot %d", team),
			Detail: "Linked to the field radio as at home", Team: team, Parent: "radio", Wireless: true, Online: true})
		if link := in.links["robot-team"]; link != nil && link.State != LinkConnected {
			node.Detail, node.Online = "Not linked to the field radio yet", false
		}
	}
	for _, id := range []string{"radio", "switch"} {
		if node := nodes[id]; node != nil {
			node.Link = in.links[id]
			if node.Link != nil && (node.Link.State == LinkTrying || node.Link.State == LinkLost) {
				node.Online = false
			}
		}
	}
	for _, id := range order {
		if node := nodes[id]; node.Kind == "robot" {
			node.Link = in.links[id]
		}
	}

	// Names and access.
	for _, id := range order {
		node := nodes[id]
		var portRule *PortAccess
		if node.Port > 0 && node.Kind != "fms" && node.Kind != "radio" && node.Kind != "switch" {
			portRule = in.rules.Ports[node.Port]
		}
		if portRule != nil {
			node.Effective = portRule.Access
			if node.Name == "" && portRule.Name != "" && !node.Wireless {
				node.Name = portRule.Name
			}
		}
		if node.Mac != "" {
			if rule := in.rules.Devices[node.Mac]; rule != nil {
				copied := *rule
				node.Rule = &copied
				if rule.Name != "" {
					node.Name = rule.Name
				}
				if rule.Galaxia != "" {
					node.Effective.Galaxia = rule.Galaxia
				}
				if rule.FieldApp != "" {
					node.Effective.FieldApp = rule.FieldApp
				}
				if rule.Share != "" {
					node.Effective.Share = rule.Share
				}
			}
		}
		node.Effective.Name = node.Name
		if node.Name == "" {
			switch {
			case node.Kind == "camera":
				node.Name = "Camera " + strings.Join(node.Cameras, ", ")
			case node.Vendor != "" && !strings.HasPrefix(node.Vendor, "private"):
				node.Name = node.Vendor
			case node.Kind == "phone" || strings.HasPrefix(node.Vendor, "private"):
				node.Name = "Phone or tablet"
			default:
				node.Name = "Computer"
			}
			if node.Ip != "" {
				node.Effective.Name = node.Name + " " + node.Ip
			}
		}
		if node.Detail == "" {
			node.Detail = node.Ip
		}
		node.NoAddress = node.Ip == "" && (node.Effective.Galaxia != "" || node.Effective.FieldApp != "" ||
			node.Effective.Share == "read" || node.Effective.Share == "write")
	}

	// Ports.
	for number := 1; number <= portCount; number++ {
		role := profile.roleOfPort(number)
		port := MapPort{Port: number, Role: role, Label: roleLabel(role), Enabled: true, Venue: venuePort(number)}
		if switchPort, known := seen[number]; known {
			port.Known, port.Up, port.Enabled, port.Speed = true, switchPort.Up, switchPort.Enabled, switchPort.Speed
		}
		if vlans, ok := layout[number]; ok {
			port.Vlan, port.Trunk = vlans.Untagged, len(vlans.Tagged) > 0
		} else if mode != nil {
			if fms, ok := mode.Switch.Ports["fms"]; ok {
				port.Vlan = fms.Untagged
			}
		}
		if rule := in.rules.Ports[number]; rule != nil {
			copied := *rule
			port.Rule = &copied
			if rule.Network == NetworkOff {
				port.Enabled = false
			}
			if port.Label == "" {
				port.Label = rule.Name
			}
		}
		if port.Label == "" && profile.Internet.Router != "" {
			// The internet's two cables, named as Setup's cable table names them.
			switch number {
			case profile.Internet.uplinkPort():
				port.Label = "Venue's internet"
			case profile.Internet.routerPort():
				port.Label = nonEmpty(profile.DevicesAccessPoint, "Wi-Fi router") + " WAN"
			}
		}
		if port.Vlan > 0 {
			port.VlanName = vlanName(profile, port.Vlan)
		}
		port.Reach = reach(profile, mode, port.Vlan, port.Enabled)
		if port.Trunk {
			port.Reach = "Every station's network, tagged, and the field network: the field radio routes between them."
		}
		for _, id := range order {
			if node := nodes[id]; node.Port == number && (node.Parent == "switch" || node.Kind == "router") {
				port.Nodes = append(port.Nodes, id)
			}
		}
		result.Switch.Ports = append(result.Switch.Ports, port)
	}

	// Where data travels.
	chain := func(id string) []string {
		var path []string
		for id != "" && len(path) < 6 {
			path = append(path, id)
			if id == "switch" {
				break
			}
			if nodes[id] == nil {
				break
			}
			id = nonEmpty(nodes[id].Parent, "switch")
		}
		return path
	}
	route := func(from, to string, throughRadio bool) []string {
		up, down := chain(from), chain(to)
		path := append([]string{}, up...)
		if throughRadio {
			// Between a station's network and the field network, the field radio routes.
			path = append(path, "radio", "switch")
		}
		for i := len(down) - 2; i >= 0; i-- {
			path = append(path, down[i])
		}
		return path
	}
	fieldVlan := 100
	if mode != nil {
		if fms, ok := mode.Switch.Ports["fms"]; ok {
			fieldVlan = fms.Untagged
		}
	}
	vlanOf := func(node *MapNode) int {
		for _, port := range result.Switch.Ports {
			if port.Port == node.Port {
				return port.Vlan
			}
		}
		return fieldVlan
	}
	flow := func(from, to, kind, label string, active bool) {
		if nodes[from] == nil || nodes[to] == nil {
			return
		}
		through := nodes["radio"] != nil && nodes[from].Parent == "switch" && vlanOf(nodes[from]) != fieldVlan &&
			(to == "fms")
		result.Flows = append(result.Flows, Flow{From: from, To: to, Kind: kind, Label: label, Active: active,
			Path: route(from, to, through)})
	}
	for _, id := range order {
		node := nodes[id]
		switch node.Kind {
		case "ds":
			if node.Team > 0 {
				flow(id, "fms", "control", "Driver station and FMS: enable, stops, match time", node.Online)
				for _, robotId := range order {
					if robot := nodes[robotId]; robot.Kind == "robot" && robot.Station == node.Station {
						flow(id, robotId, "drive", "Driver station and robot: joysticks and telemetry", robot.Online)
					}
				}
			}
		case "device", "phone":
			flow(id, "fms", "device", "Field device and FMS: inputs, lights, field actions", node.Online)
		}
		if node.Page != "" && node.Kind != "fms" {
			flow(id, "fms", "web", "Galaxia in a browser: "+node.Page, node.Online)
		}
	}
	for _, cameras := range cameraFlows {
		flow(cameras.from, cameras.to, "camera", "Field cameras: live video", cameras.live)
	}
	if nodes["radio"] != nil && in.fmsRunning && mode != nil && mode.Radio.TeamAccessPoint == nil {
		flow("fms", "radio", "config", "FMS and field radio: each match's team networks", true)
	}

	for _, id := range order {
		result.Nodes = append(result.Nodes, *nodes[id])
	}
	sort.SliceStable(result.Nodes, func(i, j int) bool { return result.Nodes[i].Port < result.Nodes[j].Port })
	return result
}

func isLoopbackText(address string) bool {
	return address == "::1" || strings.HasPrefix(address, "127.")
}

// grantsOf is what Galaxia should be told, and what this app lets each address do, from a map.
func grantsOf(networkMap *NetworkMap) ([]AddressGrant, map[string]string) {
	var grants []AddressGrant
	fieldApp := map[string]string{}
	for _, node := range networkMap.Nodes {
		if node.Ip == "" || node.Kind == "fms" || node.Kind == "radio" || node.Kind == "switch" {
			continue
		}
		if node.Effective.Galaxia != "" {
			grants = append(grants, AddressGrant{Address: node.Ip, Name: node.Effective.Name,
				Access: node.Effective.Galaxia})
		}
		if node.Effective.FieldApp != "" {
			fieldApp[node.Ip] = node.Effective.FieldApp
		}
	}
	sort.Slice(grants, func(i, j int) bool { return grants[i].Address < grants[j].Address })
	return grants, fieldApp
}

// networkState is the controller's part of the map.
type networkState struct {
	current   *NetworkMap
	wanted    time.Time
	snapshot  *SwitchSnapshot
	inspected time.Time
	pushed    string
	pushedAt  time.Time
	fieldApp  map[string]string
	apply     ApplyRun
	// The commands last sent to the switch, by a mode change or from the map.
	applied string
}

// switchModeLocked is the mode the switch's VLANs are in, as far as the app knows.
func (controller *Controller) switchModeLocked() string {
	if controller.lastSwitchMode != "" {
		return controller.lastSwitchMode
	}
	return controller.state.Mode
}

// NetworkMap returns the map, made fresh when it is more than a few seconds old, and keeps it fresh for a minute.
func (controller *Controller) NetworkMap(ctx context.Context) *NetworkMap {
	controller.mutex.Lock()
	controller.network.wanted = time.Now()
	current := controller.network.current
	controller.mutex.Unlock()
	if current == nil || time.Since(current.Time) > 4*time.Second {
		return controller.RefreshNetwork(ctx)
	}
	return controller.withApply(current)
}

func (controller *Controller) withApply(networkMap *NetworkMap) *NetworkMap {
	copied := *networkMap
	controller.mutex.Lock()
	copied.Apply = controller.network.apply
	copied.Apply.Log = append([]string(nil), controller.network.apply.Log...)
	copied.Pending = controller.network.applied != strings.Join(copied.Commands, "\n") && len(copied.Commands) > 0 &&
		controller.hasNetworkRules()
	controller.mutex.Unlock()
	copied.fillLists()
	return &copied
}

// wifiProblems says what keeps TVs, laptops and phones on the field devices' Wi-Fi from Galaxia's pages, the
// audience display among them. The port's network is the modes' to decide and stays on the FMS's in every mode, so
// what is left is a rule keeping the port out of Galaxia, and a Wi-Fi router left in router mode: it hides everything
// behind its own address, so Galaxia sees the router asking for pages, and per-device rules cannot tell them apart.
func wifiProblems(networkMap *NetworkMap) []string {
	var problems []string
	devicesPort := 0
	for _, port := range networkMap.Switch.Ports {
		if port.Role != "devices" {
			continue
		}
		devicesPort = port.Port
		if port.Rule != nil && port.Rule.Galaxia == AddressBlocked {
			problems = append(problems, fmt.Sprintf("Port %d, the field Wi-Fi, is kept out of Galaxia: no TV, laptop, "+
				"phone or field device on the Wi-Fi can open the audience display or any other page. Choose "+
				"another Galaxia access for the port, and block single devices instead.", port.Port))
		}
	}
	for _, node := range networkMap.Nodes {
		if node.Kind == "router" && node.Port == devicesPort && devicesPort > 0 && node.Page != "" {
			problems = append(problems, fmt.Sprintf("The Wi-Fi router on port %d asks Galaxia for pages itself, so it "+
				"is in router mode: whatever joins its Wi-Fi hides behind its address %s. Set its operation mode to "+
				"access point, or give it the field's own addresses as Setup → Internet's steps do, so TVs and phones get "+
				"field addresses and their own rules.", devicesPort, node.Ip))
		}
	}
	return problems
}

// AddressBlocked is the Galaxia access that keeps a computer out.
const AddressBlocked = "blocked"

// fillLists turns every empty list into [] rather than null, which the Network tab loops over: a field with no
// flows yet (nothing talking, or a switch that cannot be read) sent "flows": null and broke the tab.
func (networkMap *NetworkMap) fillLists() {
	networkMap.Nodes = orEmpty(networkMap.Nodes)
	networkMap.Commands = orEmpty(networkMap.Commands)
	networkMap.Problems = orEmpty(networkMap.Problems)
	networkMap.Stations = orEmpty(networkMap.Stations)
	networkMap.Share.Readers = orEmpty(networkMap.Share.Readers)
	networkMap.Share.Writers = orEmpty(networkMap.Share.Writers)
	networkMap.Share.Waiting = orEmpty(networkMap.Share.Waiting)
	networkMap.Apply.Log = orEmpty(networkMap.Apply.Log)
	networkMap.Switch.Ports = orEmpty(append([]MapPort(nil), networkMap.Switch.Ports...))
	for i := range networkMap.Switch.Ports {
		networkMap.Switch.Ports[i].Nodes = orEmpty(networkMap.Switch.Ports[i].Nodes)
	}
	// Copies, so the map the app keeps is not changed under another request.
	networkMap.Flows = append([]Flow(nil), networkMap.Flows...)
	for i := range networkMap.Flows {
		networkMap.Flows[i].Path = orEmpty(networkMap.Flows[i].Path)
	}
	networkMap.Flows = orEmpty(networkMap.Flows)
}

func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func (controller *Controller) hasNetworkRules() bool {
	for _, rule := range controller.Profile.NetworkRules().Ports {
		if rule.Network != NetworkLeave {
			return true
		}
	}
	return false
}

// FieldAppAccess is what an address may do in this app: "", "blocked" or "control".
func (controller *Controller) FieldAppAccess(address string) string {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	return controller.network.fieldApp[address]
}

// RefreshNetwork reads everything the map is made from, sends Galaxia the addresses it should let in or keep out
// when they changed, and moves ports that follow a team that changed station.
func (controller *Controller) RefreshNetwork(ctx context.Context) *NetworkMap {
	profile := controller.Profile
	controller.mutex.Lock()
	mode := controller.switchModeLocked()
	running := controller.state.Fms.Running
	health := append([]StationHealth(nil), controller.state.Health...)
	snapshot, inspected := controller.network.snapshot, controller.network.inspected
	linked := controller.linksLocked()
	controller.mutex.Unlock()

	var problems []string
	if inspector, ok := controller.Hardware.Switch().(SwitchInspector); ok {
		if time.Since(inspected) > 4*time.Second {
			fresh, err := inspector.Inspect(ctx)
			if err != nil {
				problems = append(problems, "Could not read the switch: "+err.Error())
				snapshot = nil
			} else {
				snapshot = fresh
			}
			controller.mutex.Lock()
			controller.network.snapshot, controller.network.inspected = snapshot, time.Now()
			controller.mutex.Unlock()
		}
	} else {
		problems = append(problems, "The switch is set up by hand, so the map cannot see which port each computer "+
			"is on. Choose the ProCurve driver on Setup to see it.")
	}
	neighbors, err := controller.Hardware.Neighbors(ctx)
	if err != nil {
		problems = append(problems, "Could not read this computer's ARP table: "+err.Error())
	}
	var clients *FmsClients
	if running {
		if clients, err = controller.Hardware.FmsClients(ctx); err != nil {
			problems = append(problems, "Galaxia did not say who is connected: "+err.Error())
			clients = nil
		}
	}
	adapterAddresses, _ := controller.Hardware.AdapterAddresses(profile.Adapter)
	networkMap := buildNetworkMap(networkInputs{profile: profile, rules: profile.NetworkRules(), mode: mode,
		snapshot: snapshot, neighbors: neighbors, fieldNets: fieldNets(adapterAddresses, profile.Modes[mode]), ownMacs: controller.Hardware.OwnMacs(), clients: clients,
		health: health, fmsRunning: running, links: linked})
	networkMap.Simulated = controller.Simulated
	networkMap.Problems = append(problems, wifiProblems(networkMap)...)
	if mode != "" {
		networkMap.Commands = controller.Hardware.Switch().Commands(mode)
	}

	controller.updateShare(ctx, networkMap)
	grants, fieldApp := grantsOf(networkMap)
	for _, ip := range controller.robotDoors() {
		grants = append(grants, AddressGrant{Address: ip, Name: "This computer on the robot's network", Access: "blocked"})
	}
	encoded, _ := json.Marshal(grants)
	controller.mutex.Lock()
	controller.network.current = networkMap
	controller.network.fieldApp = fieldApp
	// Galaxia keeps the rules in memory, so one that has started again has none until they are sent.
	forgotten := clients != nil && clients.AccessSet != nil && !*clients.AccessSet
	push := running && (forgotten || string(encoded) != controller.network.pushed ||
		time.Since(controller.network.pushedAt) > time.Minute)
	controller.mutex.Unlock()
	if push {
		if err := controller.Hardware.SetFmsAccess(ctx, grants); err != nil {
			networkMap.Problems = append(networkMap.Problems, "Could not give Galaxia the access rules: "+err.Error())
		} else {
			controller.mutex.Lock()
			controller.network.pushed, controller.network.pushedAt = string(encoded), time.Now()
			controller.mutex.Unlock()
		}
	}

	// Rules waiting to be set by hand on a switch the app can read: done once the switch has them.
	controller.mutex.Lock()
	waiting := controller.network.apply.Manual
	controller.mutex.Unlock()
	if manual, ok := controller.Hardware.Switch().(ManualSwitchDriver); ok && waiting && mode != "" {
		if differences, err := manual.Verify(ctx, mode); err == nil && differences == "" {
			controller.ConfirmNetworkByHand()
		}
	}

	// A team on a port that follows it moved station: move the port too, on a switch the app can reach.
	stations := map[int]string{}
	for _, station := range health {
		if station.Team > 0 {
			stations[station.Team] = stationIds[station.Station]
		}
	}
	if profile.SetTeamStations(stations) && profile.Switch.Driver != "manual" && mode != "" {
		controller.ApplyNetwork("A team that a port follows is in another station now.")
	}
	return controller.withApply(networkMap)
}

// ApplyNetwork sends the rules to the switch, by setting its mode's VLANs again, in the background.
func (controller *Controller) ApplyNetwork(reason string) error {
	controller.mutex.Lock()
	if controller.held {
		controller.mutex.Unlock()
		return errHeld
	}
	if controller.network.apply.Running {
		controller.mutex.Unlock()
		return ErrBusy
	}
	if controller.state.Change != nil && controller.state.Change.State == "running" {
		controller.mutex.Unlock()
		return ErrBusy
	}
	mode := controller.switchModeLocked()
	if mode == "" {
		controller.mutex.Unlock()
		return fmt.Errorf("the app does not know which mode the switch is in yet: switch modes once first")
	}
	controller.network.apply = ApplyRun{Running: true, Reason: reason}
	controller.mutex.Unlock()

	go func() {
		driver := controller.Hardware.Switch()
		commands := driver.Commands(mode)
		logLine := func(line string) {
			controller.mutex.Lock()
			controller.network.apply.Log = append(controller.network.apply.Log, line)
			if len(controller.network.apply.Log) > 300 {
				controller.network.apply.Log = controller.network.apply.Log[1:]
			}
			controller.mutex.Unlock()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := driver.Apply(ctx, mode, logLine)
		controller.mutex.Lock()
		run := &controller.network.apply
		run.Running, run.Done = false, time.Now()
		switch {
		case err == ErrManualStep:
			run.Manual = true
			run.Log = append([]string{"The switch is set up by hand: type these on it, or set them on its web page."},
				commands...)
			if manual, ok := driver.(ManualSwitchDriver); ok {
				controller.mutex.Unlock()
				steps := manual.ManualSteps(ctx, mode)
				controller.mutex.Lock()
				run.Log = steps
				if len(steps) == 0 {
					run.Manual = false
					controller.network.applied = strings.Join(commands, "\n")
				}
			}
		case err != nil:
			run.Error = err.Error()
		default:
			controller.network.applied = strings.Join(commands, "\n")
			_ = os.WriteFile(controller.statePath+".network", []byte(controller.network.applied), 0o600)
		}
		controller.network.inspected = time.Time{}
		controller.mutex.Unlock()
		controller.lookAgain()
		controller.RefreshNetwork(context.Background())
	}()
	return nil
}

// ConfirmNetworkByHand records that David typed the commands on a switch set up by hand.
func (controller *Controller) ConfirmNetworkByHand() {
	controller.mutex.Lock()
	mode := controller.switchModeLocked()
	controller.mutex.Unlock()
	commands := controller.Hardware.Switch().Commands(mode)
	controller.mutex.Lock()
	controller.network.applied = strings.Join(commands, "\n")
	controller.network.apply.Manual = false
	_ = os.WriteFile(controller.statePath+".network", []byte(controller.network.applied), 0o600)
	controller.mutex.Unlock()
	controller.lookAgain()
}

// watchNetwork keeps the map fresh while the Network tab is open, and while any rule needs addresses kept up to
// date: an address that changes must be let in or kept out under its new one.
func (controller *Controller) watchNetwork(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		controller.mutex.Lock()
		wanted := time.Since(controller.network.wanted) < time.Minute
		controller.mutex.Unlock()
		ended := controller.Profile.endRules(time.Now())
		if ended {
			if err := controller.Profile.Save(); err != nil {
				log.Printf("Failed to save that a device's rule is over: %v", err)
			}
		}
		rules := controller.Profile.NetworkRules()
		if ended || wanted || len(rules.Ports) > 0 || len(rules.Devices) > 0 || len(rules.Guards) > 0 ||
			controller.Profile.ShareSettings().On {
			controller.RefreshNetwork(ctx)
		}
	}
}

// fieldNets are the subnets the field adapter is on, from its addresses ("10.0.100.5/24"); when Windows does not
// say (the adapter is unplugged or misnamed), from the mode's own addresses, and failing that the field's
// 10.0.100.0/24. A mask wider than /16 is narrowed to the address's /24, so a 10.0.0.0/8 address cannot take in
// the school's 10.10.x.x network.
func fieldNets(adapterAddresses []string, mode *ModeConfig) []*net.IPNet {
	var nets []*net.IPNet
	add := func(cidr string) {
		ip, network, err := net.ParseCIDR(cidr)
		if err != nil || ip.To4() == nil {
			return
		}
		if ones, _ := network.Mask.Size(); ones < 16 {
			network = &net.IPNet{IP: ip.To4().Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}
		}
		nets = append(nets, network)
	}
	for _, address := range adapterAddresses {
		add(address)
	}
	if len(nets) == 0 && mode != nil && mode.Address.Kind == "static" {
		for _, address := range append([]string{mode.Address.Ip + "/" + nonEmpty(mode.Address.Mask, "255.255.255.0")},
			mode.Address.Extra...) {
			if ip, mask, err := SplitAddress(address); err == nil {
				if ones, _ := net.IPMask(net.ParseIP(mask).To4()).Size(); ones > 0 {
					add(fmt.Sprintf("%s/%d", ip, ones))
				}
			}
		}
	}
	if len(nets) == 0 {
		add("10.0.100.0/24")
	}
	return nets
}

// onNets says whether ip is in one of nets.
func onNets(nets []*net.IPNet, ip string) bool {
	parsed := net.ParseIP(ip)
	for _, network := range nets {
		if parsed != nil && network.Contains(parsed) {
			return true
		}
	}
	return false
}
