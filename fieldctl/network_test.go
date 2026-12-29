package fieldctl

import (
	"context"
	"encoding/json"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestNormalizeMacAndVendor(t *testing.T) {
	assert.Equal(t, "00:1b:3f:a1:b2:c3", NormalizeMac("001b3f-a1b2c3"))
	assert.Equal(t, "b8:27:eb:01:02:03", NormalizeMac("B8-27-EB-01-02-03"))
	assert.Equal(t, "", NormalizeMac("nope"))
	assert.Equal(t, "Raspberry Pi", Vendor("b8:27:eb:01:02:03"))
	assert.Equal(t, "private address (a phone or tablet)", Vendor("7a:11:22:33:44:55"))
}

func TestParseArp(t *testing.T) {
	windows := `
Interface: 10.0.100.5 --- 0x7
  Internet Address      Physical Address      Type
  10.0.100.2            00-80-2f-11-22-33     dynamic
  10.0.100.20           b8-af-67-00-00-12     dynamic
  10.0.100.255          ff-ff-ff-ff-ff-ff     static
  224.0.0.22            01-00-5e-00-00-16     static
`
	assert.Equal(t, []Neighbor{{"10.0.100.2", "00:80:2f:11:22:33"}, {"10.0.100.20", "b8:af:67:00:00:12"}},
		ParseArp(windows))
	linux := "IP address       HW type     Flags       HW address            Mask     Device\n" +
		"10.0.100.41      0x1         0x2         24:0a:c4:12:34:56     *        eth0\n" +
		"10.0.100.99      0x1         0x0         00:00:00:00:00:00     *        eth0\n"
	assert.Equal(t, []Neighbor{{"10.0.100.41", "24:0a:c4:12:34:56"}}, ParseArp(linux))
}

func TestParseSwitchSnapshot(t *testing.T) {
	interfaces := `
 Status and Counters - Port Status

                  | Intrusion                           MDI   Flow  Bcast
  Port  Type      | Alert     Enabled Status Mode       Mode  Ctrl  Limit
  ----- --------- + --------- ------- ------ ---------- ----- ----- ------
  1     100/1000T | No        Yes     Up     1000FDx    MDIX  off   0
  2     100/1000T | No        Yes     Down   1000FDx    MDI   off   0
  14    100/1000T | No        No      Down   1000FDx    MDI   off   0
`
	macs := `
 Status and Counters - Port Address Table

  MAC Address   Port   VLAN
  ------------- ------ ----
  d07e28-110001 1      10
  b8af67-000012 1      10
  0080 junk
`
	snapshot := ParseSwitchSnapshot(interfaces, macs)
	assert.Equal(t, 3, len(snapshot.Ports))
	assert.Equal(t, SwitchPort{Port: 1, Enabled: true, Up: true, Speed: "1000FDx", Macs: []MacEntry{
		{"d0:7e:28:11:00:01", 10}, {"b8:af:67:00:00:12", 10}}}, snapshot.Ports[0])
	assert.False(t, snapshot.Ports[2].Enabled)
}

func TestPortRulesOnTheSwitch(t *testing.T) {
	defer DefaultProfile().SetTeamStations(map[int]string{})
	profile := DefaultProfile()
	assert.Nil(t, profile.SetPortAccess(12, &PortAccess{Network: NetworkField, Access: Access{Galaxia: "scorer"}}))
	assert.Nil(t, profile.SetPortAccess(13, &PortAccess{Network: NetworkStation, Station: "blue2"}))
	assert.Nil(t, profile.SetPortAccess(14, &PortAccess{Network: NetworkOff}))
	assert.Nil(t, profile.SetPortAccess(15, &PortAccess{Network: NetworkTeam, Team: 5987}))
	assert.Nil(t, profile.SetPortAccess(16, &PortAccess{Network: NetworkIsolated}))
	// A role's port keeps the network its modes give it, and nonsense is refused.
	assert.NotNil(t, profile.SetPortAccess(1, &PortAccess{Network: NetworkField}))
	assert.Nil(t, profile.SetPortAccess(1, &PortAccess{Access: Access{Galaxia: "read-only"}}))
	assert.NotNil(t, profile.SetPortAccess(17, &PortAccess{Network: NetworkStation, Station: "green1"}))
	assert.NotNil(t, profile.SetPortAccess(17, &PortAccess{Access: Access{Galaxia: "boss"}}))
	assert.Nil(t, profile.Network.Ports[17])

	commands := strings.Join(ProCurveCommands(profile, "fms"), "\n")
	assert.Contains(t, commands, "vlan 100\nname \"FIELD\"\nuntagged 7-9,12\nexit")
	assert.Contains(t, commands, "vlan 50\nname \"BLUE2\"\nuntagged 5,13\ntagged 7\nexit")
	// The team is not on the field, so its port has nothing to see.
	assert.Contains(t, commands, "vlan 999\nname \"ISOLATED\"\nuntagged 14-16\nexit")
	assert.Contains(t, commands, "interface 12 enable\ninterface 13 enable\ninterface 14 disable\n"+
		"interface 15 enable\ninterface 16 enable\nwrite memory")

	// The team plays in Red 3: its port moves there.
	assert.True(t, profile.SetTeamStations(map[int]string{5987: "red3"}))
	assert.False(t, profile.SetTeamStations(map[int]string{5987: "red3"}))
	commands = strings.Join(ProCurveCommands(profile, "fms"), "\n")
	assert.Contains(t, commands, "vlan 30\nname \"RED3\"\nuntagged 3,15\ntagged 7\nexit")

	// In normal mode every station is on the field network, and so are the ports that see one.
	commands = strings.Join(ProCurveCommands(profile, "normal"), "\n")
	assert.Contains(t, commands, "untagged 1-9,12-13,15\n")
}

func TestNetworkMapAndGrants(t *testing.T) {
	defer DefaultProfile().SetTeamStations(map[int]string{})
	controller, hardware := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	controller.refreshHealth(t.Context())

	// The scoring laptop on port 12 is a scorer in Galaxia; the visitor on port 14 is kept out of everything.
	profile := controller.Profile
	assert.Nil(t, profile.SetPortAccess(12, &PortAccess{Network: NetworkField,
		Access: Access{Name: "Scoring laptop", Galaxia: "scorer", FieldApp: "control"}}))
	assert.Nil(t, profile.SetPortAccess(14, &PortAccess{Access: Access{Galaxia: "blocked", FieldApp: "blocked"}}))
	// The phone behind the devices Wi-Fi is a referee.
	assert.Nil(t, profile.SetDeviceAccess("7A-11-22-33-44-55", &Access{Galaxia: "referee"}))

	networkMap := controller.RefreshNetwork(t.Context())
	nodes := map[string]MapNode{}
	for _, node := range networkMap.Nodes {
		nodes[node.Id] = node
	}
	assert.Equal(t, "Scoring laptop", nodes["mac:b8:af:67:00:00:12"].Name)
	assert.Equal(t, "/panels/scoring/red_near", nodes["mac:b8:af:67:00:00:12"].Page)
	assert.Equal(t, "Driver station 5987", nodes["mac:d0:7e:28:11:00:01"].Name)
	assert.Equal(t, "red1", nodes["mac:d0:7e:28:11:00:01"].Station)
	assert.Equal(t, "router", nodes["mac:50:c7:bf:aa:00:09"].Kind)
	assert.Equal(t, "phone", nodes["mac:7a:11:22:33:44:55"].Kind)
	assert.Equal(t, "mac:50:c7:bf:aa:00:09", nodes["mac:7a:11:22:33:44:55"].Parent)
	assert.Equal(t, "Hub light", nodes["mac:24:0a:c4:12:34:56"].Name)
	assert.Equal(t, "robot", nodes["robot-R1"].Kind)
	_, ownSeen := nodes["mac:00:e0:4c:68:00:05"]
	assert.False(t, ownSeen)

	flows := map[string]Flow{}
	for _, flow := range networkMap.Flows {
		flows[flow.From+">"+flow.To] = flow
	}
	// The driver station reaches the FMS through the field radio, which routes between the station's network and
	// the field's; it reaches its robot through the radio too.
	assert.Equal(t, []string{"mac:d0:7e:28:11:00:01", "switch", "radio", "switch", "fms"},
		flows["mac:d0:7e:28:11:00:01>fms"].Path)
	assert.Equal(t, []string{"mac:d0:7e:28:11:00:01", "switch", "radio", "robot-R1"},
		flows["mac:d0:7e:28:11:00:01>robot-R1"].Path)
	assert.Equal(t, []string{"mac:24:0a:c4:12:34:56", "mac:50:c7:bf:aa:00:09", "switch", "fms"},
		flows["mac:24:0a:c4:12:34:56>fms"].Path)
	assert.True(t, flows["fms>radio"].Active)
	// The cameras' computers, and the one that collects the pictures; each keeps what else it is.
	pi := nodes["mac:2c:cf:67:00:00:43"]
	assert.Equal(t, []string{"camera", "Camera Bench side"}, []string{pi.Kind, pi.Name})
	assert.Equal(t, "fms", nodes["fms"].Kind)
	assert.Equal(t, []string{"field-pc", "field-pc-2"}, nodes["fms"].Cameras)
	assert.True(t, nodes["mac:b8:af:67:00:00:12"].CollectsCameras)
	assert.Equal(t, "camera", flows["mac:2c:cf:67:00:00:43>mac:b8:af:67:00:00:12"].Kind)
	assert.True(t, flows["fms>mac:b8:af:67:00:00:12"].Active)

	assert.Equal(t, []AddressGrant{
		{Address: "10.0.100.20", Name: "Scoring laptop", Access: "scorer"},
		{Address: "10.0.100.30", Name: "Computer 10.0.100.30", Access: "blocked"},
		{Address: "10.0.100.60", Name: "Referee phone", Access: "referee"},
		{Address: "10.59.87.250", Name: "This computer on the robot's network", Access: "blocked"},
		{Address: "10.59.87.251", Name: "This computer on the robot's network", Access: "blocked"},
		{Address: "10.59.87.252", Name: "This computer on the robot's network", Access: "blocked"},
		{Address: "10.59.87.253", Name: "This computer on the robot's network", Access: "blocked"},
	}, hardware.FmsGrants())
	assert.Equal(t, "control", controller.FieldAppAccess("10.0.100.20"))
	assert.Equal(t, "blocked", controller.FieldAppAccess("10.0.100.30"))

	// Port 12's network is saved but not on the switch until Apply.
	assert.True(t, networkMap.Pending)
	var port12 MapPort
	for _, port := range networkMap.Switch.Ports {
		if port.Port == 12 {
			port12 = port
		}
	}
	assert.Equal(t, 100, port12.Vlan)
	assert.Contains(t, port12.Reach, "Galaxia")
	assert.Nil(t, controller.ApplyNetwork("test"))
	deadline := time.Now().Add(10 * time.Second)
	for controller.NetworkMap(t.Context()).Apply.Running || controller.NetworkMap(t.Context()).Pending {
		if time.Now().After(deadline) {
			t.Fatal("the rules never reached the switch")
		}
		time.Sleep(50 * time.Millisecond)
	}
	assert.Empty(t, controller.NetworkMap(t.Context()).Apply.Error)
}

func TestNetworkMapWithSwitchSetByHand(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	controller.Hardware = &manualSwitchHardware{controller.Hardware.(*SimulatedHardware)}
	assert.Nil(t, controller.Profile.SetDeviceAccess("b8:af:67:00:00:12", &Access{Name: "Scoring laptop",
		Galaxia: "scorer"}))
	networkMap := controller.RefreshNetwork(t.Context())
	assert.False(t, networkMap.Switch.Read)
	assert.Contains(t, networkMap.Problems[0], "set up by hand")
	var laptop *MapNode
	for i, node := range networkMap.Nodes {
		if node.Mac == "b8:af:67:00:00:12" {
			laptop = &networkMap.Nodes[i]
		}
	}
	// The switch cannot say where it is plugged in, but its rule still holds by its MAC address.
	if assert.NotNil(t, laptop) {
		assert.Equal(t, 0, laptop.Port)
		assert.Equal(t, "scorer", laptop.Effective.Galaxia)
		assert.Equal(t, "10.0.100.20", laptop.Ip)
	}
	assert.NotNil(t, controller.ApplyNetwork("test"), "the switch's mode is not known yet")
	controller.lastSwitchMode = "fms"
	assert.Nil(t, controller.ApplyNetwork("test"))
	deadline := time.Now().Add(5 * time.Second)
	for !controller.NetworkMap(t.Context()).Apply.Manual {
		if time.Now().After(deadline) {
			t.Fatal("a switch set up by hand never asked for the commands to be typed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	controller.ConfirmNetworkByHand()
	assert.False(t, controller.NetworkMap(t.Context()).Apply.Manual)
}

// An empty field (no flows, a switch not read) is sent with every list as [], never null: the Network tab loops
// over them, and "flows": null showed "map.flows is not iterable".
func TestNetworkMapListsAreNeverNull(t *testing.T) {
	networkMap := &NetworkMap{Switch: MapSwitch{Ports: []MapPort{{Port: 1}}}, Flows: []Flow{{From: "a", To: "b"}}}
	networkMap.fillLists()
	encoded, err := json.Marshal(networkMap)
	require.NoError(t, err)
	for _, list := range []string{`"nodes":[]`, `"commands":[]`, `"problems":[]`, `"log":[]`, `"path":[]`} {
		assert.Contains(t, string(encoded), list)
	}

	empty := &NetworkMap{}
	empty.fillLists()
	encoded, err = json.Marshal(empty)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"flows":[]`)
	assert.Contains(t, string(encoded), `"ports":[]`)
}

func TestWifiProblems(t *testing.T) {
	// The field Wi-Fi in access point mode, open to Galaxia: nothing to say.
	networkMap := &NetworkMap{
		Switch: MapSwitch{Ports: []MapPort{{Port: 8, Role: "fms"}, {Port: 9, Role: "devices"}}},
		Nodes: []MapNode{{Id: "mac:50:c7:bf:aa:00:09", Kind: "router", Port: 9, Ip: "10.0.100.9"},
			{Id: "mac:7a:11:22:33:44:55", Kind: "phone", Port: 9, Ip: "10.0.100.60", Page: "/displays/audience"}},
	}
	assert.Empty(t, wifiProblems(networkMap))

	// The port kept out of Galaxia, and the router asking for pages itself, as it does in router mode.
	networkMap.Switch.Ports[1].Rule = &PortAccess{Access: Access{Galaxia: "blocked"}}
	networkMap.Nodes[0].Page = "/displays/audience"
	problems := wifiProblems(networkMap)
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0], "Port 9, the field Wi-Fi, is kept out of Galaxia")
	assert.Contains(t, problems[1], "router mode")
	assert.Contains(t, problems[1], "10.0.100.9")

	// The same rule on another port is that port's business.
	networkMap = &NetworkMap{Switch: MapSwitch{Ports: []MapPort{{Port: 14,
		Rule: &PortAccess{Access: Access{Galaxia: "blocked"}}}, {Port: 9, Role: "devices"}}}}
	assert.Empty(t, wifiProblems(networkMap))
}

func TestBlockedWifiPortShowsOnTheMap(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	defer func() { _ = controller.Profile.SetPortAccess(9, nil) }()
	assert.Nil(t, controller.Profile.SetPortAccess(9, &PortAccess{Access: Access{Galaxia: "blocked"}}))
	networkMap := controller.RefreshNetwork(t.Context())
	assert.Contains(t, strings.Join(networkMap.Problems, "\n"), "the field Wi-Fi, is kept out of Galaxia")
}

// The field PC can also be on the school's Wi-Fi: what its ARP table learned there stays off the map.
func TestNetworkMapLeavesOutOtherNetworks(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	profile := controller.Profile
	networkMap := buildNetworkMap(networkInputs{profile: profile, mode: "fms", rules: profile.NetworkRules(),
		fieldNets: fieldNets([]string{"10.0.100.5/24", "192.168.69.5/24"}, profile.Modes["fms"]),
		neighbors: []Neighbor{{Ip: "10.0.100.20", Mac: "b8:af:67:00:00:12"}, {Ip: "10.10.1.21", Mac: "aa:bb:cc:00:00:01"},
			{Ip: "10.10.10.104", Mac: "aa:bb:cc:00:00:02"}, {Ip: "192.168.69.7", Mac: "aa:bb:cc:00:00:03"}}})
	var ips []string
	for _, node := range networkMap.Nodes {
		if node.Kind == "computer" {
			ips = append(ips, node.Ip)
		}
	}
	assert.ElementsMatch(t, []string{"10.0.100.20", "192.168.69.7"}, ips)

	// A /8 address on the field adapter still leaves out 10.10.x.x.
	nets := fieldNets([]string{"10.0.100.5/8"}, nil)
	assert.True(t, onNets(nets, "10.0.100.9"))
	assert.False(t, onNets(nets, "10.10.1.21"))
	// With no addresses from Windows, the mode's own addresses say what the field network is.
	nets = fieldNets(nil, profile.Modes["fms"])
	assert.True(t, onNets(nets, "10.0.100.9"))
	assert.False(t, onNets(nets, "10.10.1.21"))
}

// A laptop that was on the school's Wi-Fi with the field PC is in the ARP table twice, under its old school address
// and its field one. The map still puts it on its port, under its field address, so it can get rules by MAC.
func TestNetworkMapPlacesComputerWithAnOldAddress(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	profile := controller.Profile
	laptop := "54:14:f3:59:9c:9b"
	clients := &FmsClients{}
	clients.Web = append(clients.Web, struct {
		Address  string    `json:"address"`
		LastSeen time.Time `json:"lastSeen"`
		Who      string    `json:"who"`
		Page     string    `json:"page"`
	}{Address: "10.0.100.101", LastSeen: time.Now(), Page: "/api/v1/auth"})
	for _, neighbors := range [][]Neighbor{
		{{Ip: "10.0.100.101", Mac: laptop}, {Ip: "10.10.10.117", Mac: laptop}},
		{{Ip: "10.10.10.117", Mac: laptop}, {Ip: "10.0.100.101", Mac: laptop}},
	} {
		networkMap := buildNetworkMap(networkInputs{profile: profile, mode: "normal", rules: profile.NetworkRules(),
			fieldNets: fieldNets([]string{"10.0.100.5/24", "192.168.69.5/24"}, profile.Modes["normal"]),
			snapshot: &SwitchSnapshot{Ports: []SwitchPort{{Port: 9, Enabled: true, Up: true,
				Macs: []MacEntry{{Mac: laptop, Vlan: 1}}}}},
			neighbors: neighbors, clients: clients})
		var found []MapNode
		for _, node := range networkMap.Nodes {
			if node.Ip == "10.0.100.101" || node.Mac == laptop {
				found = append(found, node)
			}
		}
		if assert.Len(t, found, 1) {
			assert.Equal(t, laptop, found[0].Mac)
			assert.Equal(t, "10.0.100.101", found[0].Ip)
			assert.Equal(t, 9, found[0].Port)
			assert.Equal(t, "/api/v1/auth", found[0].Page)
			assert.True(t, found[0].Online)
		}
	}

	// Galaxia's address for a computer the switch placed with no field address in the ARP table yet still finds it.
	networkMap := buildNetworkMap(networkInputs{profile: profile, mode: "normal", rules: profile.NetworkRules(),
		fieldNets: fieldNets([]string{"10.0.100.5/24"}, profile.Modes["normal"]),
		snapshot: &SwitchSnapshot{Ports: []SwitchPort{{Port: 9, Enabled: true, Up: true,
			Macs: []MacEntry{{Mac: laptop, Vlan: 1}}}}},
		neighbors: []Neighbor{{Ip: "10.10.10.117", Mac: laptop}, {Ip: "10.0.100.101", Mac: laptop}}, clients: clients})
	count := 0
	for _, node := range networkMap.Nodes {
		if node.Ip == "10.0.100.101" {
			count++
			assert.Equal(t, laptop, node.Mac)
		}
	}
	assert.Equal(t, 1, count)
}

// Old addresses still in the ARP table (the school's Wi-Fi, a robot radio's DHCP from before the Wi-Fi had a fixed
// address) never show on the map, and the devices Wi-Fi's own MAC on its port is the Wi-Fi itself.
func TestNetworkMapLeavesOutOldAddresses(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	profile := controller.Profile
	laptop, wifi, other := "54:14:f3:59:9c:9b", "a8:29:dc:0e:52:42", "02:11:22:33:44:55"
	networkMap := buildNetworkMap(networkInputs{profile: profile, mode: "normal", rules: profile.NetworkRules(),
		fieldNets: fieldNets([]string{"10.0.100.5/24", "192.168.69.5/24"}, profile.Modes["normal"]),
		snapshot: &SwitchSnapshot{Ports: []SwitchPort{{Port: 9, Enabled: true, Up: true,
			Macs: []MacEntry{{Mac: laptop, Vlan: 1}, {Mac: wifi, Vlan: 1}, {Mac: other, Vlan: 1}}}}},
		neighbors: []Neighbor{{Ip: "10.0.100.101", Mac: laptop}, {Ip: "10.0.100.9", Mac: wifi},
			{Ip: "10.10.10.117", Mac: laptop}, {Ip: "10.59.87.23", Mac: wifi}, {Ip: "10.59.87.24", Mac: other}}})
	byMac := map[string]MapNode{}
	for _, node := range networkMap.Nodes {
		assert.NotContains(t, []string{"10.10.10.117", "10.59.87.23", "10.59.87.24"}, node.Ip, node.Id)
		assert.NotEqual(t, "router", node.Id, "the Wi-Fi is drawn once, from its own MAC address")
		if node.Mac != "" {
			byMac[node.Mac] = node
		}
	}
	assert.Equal(t, "router", byMac[wifi].Kind)
	assert.Equal(t, "Field devices Wi-Fi", byMac[wifi].Name)
	assert.Equal(t, "10.0.100.9", byMac[wifi].Ip)
	assert.Equal(t, "10.0.100.101", byMac[laptop].Ip)
	assert.Equal(t, "mac:"+wifi, byMac[laptop].Parent)
	assert.Equal(t, "", byMac[other].Ip)
}

// The school's computers, heard on the internet's two ports, stay off the map; a device the switch also places on a
// field port stays on it, and without the internet set up those ports are ordinary ones.
func TestNetworkMapLeavesOutTheVenue(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	profile := controller.Profile
	saved := profile.Internet
	defer func() { profile.Internet = saved }()
	laptop, moved, school, wan := "54:14:f3:59:9c:9b", "54:14:f3:59:9c:9c", "00:1b:17:00:04:01", "30:de:4b:c8:00:01"
	build := func() (map[string]MapNode, map[int]MapPort) {
		networkMap := buildNetworkMap(networkInputs{profile: profile, mode: "normal", rules: profile.NetworkRules(),
			fieldNets: fieldNets([]string{"10.0.100.5/24"}, profile.Modes["normal"]),
			snapshot: &SwitchSnapshot{Ports: []SwitchPort{
				{Port: 9, Enabled: true, Up: true, Macs: []MacEntry{{Mac: laptop, Vlan: 1}}},
				{Port: 22, Enabled: true, Up: true, Macs: []MacEntry{{Mac: wan, Vlan: 900}}},
				{Port: 23, Enabled: true, Up: true, Macs: []MacEntry{{Mac: school, Vlan: 900},
					{Mac: moved, Vlan: 900}, {Mac: laptop, Vlan: 900}}}}},
			neighbors: []Neighbor{{Ip: "10.0.100.101", Mac: laptop}, {Ip: "10.0.100.102", Mac: moved}}})
		nodes, ports := map[string]MapNode{}, map[int]MapPort{}
		for _, node := range networkMap.Nodes {
			nodes[node.Mac] = node
		}
		for _, port := range networkMap.Switch.Ports {
			ports[port.Port] = port
		}
		return nodes, ports
	}

	profile.Internet = InternetSettings{Router: DefaultInternetRouter}
	nodes, ports := build()
	for _, mac := range []string{school, moved, wan} {
		assert.NotContains(t, nodes, mac)
	}
	assert.Equal(t, 9, nodes[laptop].Port)
	for _, number := range []int{22, 23} {
		assert.True(t, ports[number].Venue)
		assert.True(t, ports[number].Up)
		assert.Empty(t, ports[number].Nodes)
	}
	assert.False(t, ports[9].Venue)

	profile.Internet = InternetSettings{}
	nodes, ports = build()
	assert.Equal(t, 23, nodes[school].Port)
	assert.False(t, ports[23].Venue)
}

// restartingFms is Galaxia as far as its access rules go: it forgets them when it starts again.
type restartingFms struct {
	*SimulatedHardware
	set    *bool
	grants []AddressGrant
	pushes int
}

func (fms *restartingFms) FmsClients(ctx context.Context) (*FmsClients, error) {
	clients, err := fms.SimulatedHardware.FmsClients(ctx)
	if clients != nil {
		clients.AccessSet = fms.set
	}
	return clients, err
}

func (fms *restartingFms) SetFmsAccess(ctx context.Context, grants []AddressGrant) error {
	fms.pushes++
	fms.grants = grants
	if fms.set != nil {
		*fms.set = true
	}
	return nil
}

func TestRulesAreSentAgainWhenGalaxiaRestarts(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	fms := &restartingFms{SimulatedHardware: hardware, set: new(bool)}
	controller.Hardware = fms
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Nil(t, controller.Profile.SetDeviceAccess(laptopMac, &Access{Galaxia: AddressBlocked}))
	controller.RefreshNetwork(t.Context())
	sent := fms.pushes
	assert.True(t, *fms.set)
	controller.RefreshNetwork(t.Context())
	assert.Equal(t, sent, fms.pushes)

	*fms.set, fms.grants = false, nil
	controller.RefreshNetwork(t.Context())
	assert.Equal(t, sent+1, fms.pushes)
	assert.Contains(t, fms.grants, AddressGrant{Address: "10.0.100.30", Name: "Computer 10.0.100.30",
		Access: AddressBlocked})

	// An older Galaxia does not say, and gets them once a minute as before.
	fms.set = nil
	controller.RefreshNetwork(t.Context())
	assert.Equal(t, sent+1, fms.pushes)
}
