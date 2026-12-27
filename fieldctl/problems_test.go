package fieldctl

import (
	"context"
	"errors"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

// goodFacts is a field in a mode with nothing wrong.
func goodFacts(mode string) problemFacts {
	profile := DefaultProfile()
	profile.UseHP1700()
	config := profile.Modes[mode]
	if config.Radio.TeamAccessPoint != nil {
		config.Radio.TeamAccessPoint.WpaKey6 = "robotKey5987"
	}
	link := func(state string) *Link { return &Link{State: state, Since: time.Unix(0, 0)} }
	snapshot := &SwitchSnapshot{}
	for port := 1; port <= 24; port++ {
		snapshot.Ports = append(snapshot.Ports, SwitchPort{Port: port, Enabled: true, Up: true})
	}
	facts := problemFacts{
		profile: profile, mode: mode, likelyMode: "fms",
		radio:       RadioView{Reachable: true, Address: config.Radio.Address},
		radioStatus: &RadioStatus{Mode: "TEAM_ACCESS_POINT", TeamNumber: 5987},
		addresses:   []string{"10.0.100.5/24", "192.168.69.5/24"},
		adapters:    []AdapterState{{Name: "Ethernet", Plugged: true}, {Name: "Wi-Fi", Plugged: true}},
		links: map[string]*Link{"radio": link(LinkConnected), "switch": link(LinkConnected),
			"devices-ap": link(LinkConnected)},
		snapshot: snapshot, switchReadable: true, now: time.Unix(1000, 0),
		slowFacts: slowFacts{firewallKnown: true, firewallOpen: true, vlanMode: mode},
	}
	if config.Fms == "start" {
		facts.fmsRunning = true
		facts.status = &FieldStatus{AccessPointConfigured: true, AccessPointAddress: config.Radio.Address}
	}
	return facts
}

func problemIds(problems []Problem) []string {
	ids := []string{}
	for _, problem := range problems {
		ids = append(ids, problem.Level+" "+problem.Id)
	}
	return ids
}

func TestNoProblemsOnAGoodField(t *testing.T) {
	for _, mode := range []string{"fms", "fms-ds", "normal"} {
		assert.Empty(t, findProblems(goodFacts(mode)), mode)
	}
}

func TestFindProblems(t *testing.T) {
	lost := func(facts *problemFacts, id string, since time.Time) {
		facts.links[id] = &Link{Id: id, State: LinkLost, Since: since, Error: "no answer"}
	}
	silent := func(facts *problemFacts) {
		facts.mode, facts.radio, facts.radioStatus, facts.vlanMode = "", RadioView{}, nil, ""
		lost(facts, "radio", time.Unix(0, 0))
	}
	tests := []struct {
		name   string
		mode   string
		break_ func(facts *problemFacts)
		ids    []string
		title  string
		fix    string
	}{
		{"cable out", "normal", func(facts *problemFacts) {
			silent(facts)
			lost(facts, "switch", time.Unix(0, 0))
			facts.adapters[0].Plugged, facts.addresses = false, nil
		}, []string{"bad adapter"}, "The field cable is out of this computer", ""},
		{"USB adapter renamed", "normal", func(facts *problemFacts) {
			silent(facts)
			facts.adapters = []AdapterState{{Name: "Ethernet 7", Plugged: true}, {Name: "Wi-Fi", Plugged: true},
				{Name: "vEthernet (WSL)", Plugged: true}}
		}, []string{"bad adapter"}, "The field's network adapter is not on this computer", "Use Ethernet 7"},
		{"two other adapters: nothing is guessed", "normal", func(facts *problemFacts) {
			silent(facts)
			facts.adapters = []AdapterState{{Name: "Ethernet 7", Plugged: true}, {Name: "Ethernet 8", Plugged: true}}
		}, []string{"bad adapter"}, "The field's network adapter is not on this computer", ""},
		{"no address", "normal", func(facts *problemFacts) {
			silent(facts)
			lost(facts, "switch", time.Unix(0, 0))
			facts.addresses = []string{"169.254.1.2/16"}
		}, []string{"bad address"}, "This computer does not have its field address", "Set the address"},
		{"started on a driver station computer", "normal", func(facts *problemFacts) {
			silent(facts)
			facts.addresses = []string{"10.0.100.20/24"}
			facts.otherApps = map[string]string{"10.0.100.5": "Galaxia"}
		}, []string{"bad address"}, "Another computer runs this field", ""},
		{"the only cable is the internet's", "normal", func(facts *problemFacts) {
			silent(facts)
			facts.profile.Adapter, facts.adapters = "", []AdapterState{{Name: "Ethernet", Plugged: true,
				Addresses: []string{"10.10.3.7/20"}}}
		}, []string{"bad adapter"}, "Choose the network adapter the field cable is in", ""},
		{"the internet's cable is not offered", "normal", func(facts *problemFacts) {
			silent(facts)
			facts.adapters = []AdapterState{{Name: "Ethernet 2", Plugged: true, Addresses: []string{"10.10.3.7/20"}},
				{Name: "Ethernet 7", Plugged: true}}
		}, []string{"bad adapter"}, "The field's network adapter is not on this computer", "Use Ethernet 7"},
		{"only the radio's address is missing", "fms", func(facts *problemFacts) {
			facts.addresses = []string{"10.0.100.5/24"}
		}, []string{"warn address"}, "This computer is missing one of its field addresses", "Set the address"},
		{"nothing answers", "fms", func(facts *problemFacts) {
			silent(facts)
			lost(facts, "switch", time.Unix(0, 0))
		}, []string{"bad field"}, "Neither the switch nor the field radio answers", ""},
		{"switch moved", "fms", func(facts *problemFacts) {
			lost(facts, "switch", time.Unix(0, 0))
			facts.switchElsewhere, facts.vlanMode = "192.168.2.10", ""
		}, []string{"warn switch"}, "The switch is at another address", "Use 192.168.2.10"},
		{"switch silent", "fms", func(facts *problemFacts) {
			lost(facts, "switch", time.Unix(0, 0))
			facts.vlanMode = ""
		}, []string{"warn switch"}, "The switch does not answer at 10.0.100.3", ""},
		{"radio unplugged", "fms", func(facts *problemFacts) {
			silent(facts)
			facts.snapshot.Ports[6].Up = false
		}, []string{"bad radio"}, "The field radio is off or unplugged", ""},
		{"radio restarting", "fms", func(facts *problemFacts) {
			silent(facts)
			lost(facts, "radio", facts.now.Add(-20*time.Second))
		}, []string{"wait radio"}, "The field radio is starting", ""},
		{"radio silent for long", "fms", silent, []string{"bad radio"}, "The field radio does not answer", ""},
		{"radio on other firmware", "fms", func(facts *problemFacts) {
			facts.mode, facts.vlanMode = "", ""
		}, []string{"bad radio-firmware"}, "The field radio is in none of the field's modes", ""},
		{"switch set for the other mode", "fms", func(facts *problemFacts) {
			facts.vlanDifferences, facts.vlanMatches = "port 1 has PVID 1, not 10", "Normal mode"
		}, []string{"bad vlans"}, "The switch is not set for FMS mode", "Hold to set the switch"},
		{"differences of the mode before are not used", "fms", func(facts *problemFacts) {
			facts.vlanMode, facts.vlanDifferences = "normal", "port 1 has PVID 10, not 1"
		}, []string{}, "", ""},
		{"field radio for another team", "normal", func(facts *problemFacts) {
			facts.profile.RobotRadio = RobotRadioSettings{TeamNumber: 5987, WpaKey6: "robotKey5987"}
			facts.radioStatus.TeamNumber = 1690
		}, []string{"bad field-radio"}, "The field radio is set for team 1690", "Set the field radio"},
		{"no key saved for the robot", "normal", func(facts *problemFacts) {
			facts.profile.Modes["normal"].Radio.TeamAccessPoint.WpaKey6 = ""
		}, []string{"warn robot-key"}, "The robot's Wi-Fi key is not saved in this app", ""},
		{"Galaxia closed", "fms", func(facts *problemFacts) {
			facts.fmsRunning, facts.status = false, nil
		}, []string{"bad fms"}, "Galaxia FMS is not running", "Start Galaxia"},
		{"Galaxia wants a login", "fms", func(facts *problemFacts) {
			facts.status, facts.statusErr = nil, errors.New("Galaxia FMS wants a login")
		}, []string{"warn fms-login"}, "Galaxia FMS does not let this app in", ""},
		{"Galaxia set up for another radio", "fms", func(facts *problemFacts) {
			facts.status.AccessPointAddress = "10.0.100.7"
		}, []string{"bad network"}, "Galaxia is not set up for this field's radio", "Set it up"},
		{"what matters comes first", "fms", func(facts *problemFacts) {
			facts.firewallOpen = false
			facts.fmsRunning, facts.status = false, nil
		}, []string{"bad fms", "warn firewall"}, "Galaxia FMS is not running", "Start Galaxia"},
		{"second field app", "fms", func(facts *problemFacts) {
			facts.otherApps = map[string]string{"10.0.100.20": "Galaxia"}
		}, []string{"warn other-app-10.0.100.20"}, "Galaxia Field also runs at 10.0.100.20", ""},
		{"Wi-Fi router off", "normal", func(facts *problemFacts) {
			lost(facts, "devices-ap", time.Unix(0, 0))
		}, []string{"warn devices-ap"}, "The field Wi-Fi router is off or unplugged", ""},
		{"driver station not plugged in", "fms", func(facts *problemFacts) {
			facts.health = []StationHealth{{Station: "B2", Team: 1690}}
			facts.links["robot-B2"] = &Link{State: LinkTrying}
			facts.snapshot.Ports[4].Up = false
		}, []string{"wait robot-B2"}, "Blue 2: team 1690's driver station is not connected", ""},
		{"robot without code", "fms", func(facts *problemFacts) {
			facts.health = []StationHealth{{Station: "R1", Team: 5987, DriverStation: true, RadioLinked: true}}
			facts.links["robot-R1"] = &Link{State: LinkTrying}
		}, []string{"wait robot-R1"}, "Red 1: robot 5987 is on, but its code does not answer", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			facts := goodFacts(test.mode)
			test.break_(&facts)
			problems := findProblems(facts)
			assert.Equal(t, test.ids, problemIds(problems))
			if len(problems) == 0 {
				return
			}
			assert.Equal(t, test.title, problems[0].Title)
			assert.Equal(t, test.fix, problems[0].FixLabel)
			for _, problem := range problems {
				assert.NotEmpty(t, problem.Detail)
				assert.Equal(t, problem.fix != "", problem.FixLabel != "")
				if problem.Level != ProblemWait {
					assert.True(t, len(problem.Steps) > 0 || problem.fix != "" || problem.Tab != "",
						"%s says nothing to do", problem.Id)
				}
			}
		})
	}
}

// brokenField is a controller on a pretend field with a fault, after one look.
func brokenField(t *testing.T, fault string) (*Controller, *SimulatedHardware) {
	controller, hardware := simulatedController(t, "normal")
	controller.Profile.UseHP1700()
	hardware.firewall = true
	assert.Nil(t, hardware.SetFault(fault))
	look(t, controller)
	return controller, hardware
}

// look does what the app's watchers do once.
func look(t *testing.T, controller *Controller) {
	identity, err := controller.Hardware.Switch().Identify(t.Context())
	controller.linkUpdate(func(all links, now time.Time) {
		all.get("switch", "switch", "switch", "", "").report(err, true, now)
	})
	if err == nil {
		assert.NotNil(t, identity)
		controller.readSwitchPorts(t.Context())
	}
	controller.Refresh(t.Context())
	controller.findSlowFacts(t.Context(), true)
	controller.Refresh(t.Context())
}

func badOrWarn(controller *Controller) []string {
	ids := []string{}
	for _, problem := range controller.State().Problems {
		if problem.Level != ProblemWait {
			ids = append(ids, problem.Id)
		}
	}
	return ids
}

// Each fault of the pretend field is named, and the ones with a button are gone after a press on it.
func TestSimulatedFaults(t *testing.T) {
	assert.NotNil(t, (&SimulatedHardware{}).SetFault("gremlins"))
	expected := map[string]struct {
		id      string
		fixable bool
	}{
		"": {}, "cable": {"adapter", false}, "adapter": {"adapter", true}, "address": {"address", true},
		"other-network":  {"address", true},
		"switch-address": {"switch", true}, "vlans": {"vlans", true}, "radio": {"radio", false},
		"second-app": {"other-app-10.0.100.20", false},
	}
	for _, fault := range append(SimulatedFaults, "") {
		t.Run("fault "+fault, func(t *testing.T) {
			controller, hardware := brokenField(t, fault)
			want := expected[fault]
			if want.id == "" {
				assert.Empty(t, badOrWarn(controller))
				return
			}
			assert.Equal(t, []string{want.id}, badOrWarn(controller))
			err := controller.FixProblem(t.Context(), want.id)
			if !want.fixable {
				assert.ErrorContains(t, err, "follow the steps")
				return
			}
			assert.Nil(t, err)
			if fault == "vlans" {
				assert.Equal(t, "done", waitForChange(t, controller).State)
				assert.Equal(t, "normal", hardware.switchMode)
			}
			look(t, controller)
			assert.Empty(t, badOrWarn(controller))
			assert.ErrorContains(t, controller.FixProblem(t.Context(), want.id), "not a problem any more")
		})
	}
}

// The pretend field has the school's internet on ports 22 and 23 as well, set by hand; see hp1700Plan.
func TestModeChangeLeavesOtherVlansAlone(t *testing.T) {
	for _, router := range []string{"", DefaultInternetRouter} {
		controller, hardware := brokenField(t, "other-vlan")
		controller.Profile.Internet.Router = router
		controller.Profile.Modes["normal"].Radio.TeamAccessPoint.WpaKey6 = "robotKey5987"
		for _, mode := range []string{"fms", "normal"} {
			notes := controller.SwitchNotes(t.Context(), mode)
			if router == "" {
				assert.Equal(t, []string{"Ports 22-23 are in VLAN 900, which Galaxia did not set up for them, and stay " +
					"there."}, notes)
			} else {
				assert.Empty(t, notes)
			}
			assert.Nil(t, controller.Start(mode))
			assert.Equal(t, "done", waitForChange(t, controller).State)
			vlans, _ := hardware.Switch().(vlanReader).ReadVlans(t.Context())
			assert.ElementsMatch(t, []int{22, 23}, vlans.Members[900])
			assert.NotContains(t, vlans.Members[1], 22)
			assert.Equal(t, "", vlans.differencesFrom(controller.Profile, mode))
		}
	}

	controller, hardware := brokenField(t, "other-vlan")
	hardware.otherVlans = map[int]int{9: 77}
	assert.Contains(t, controller.SwitchNotes(t.Context(), "fms")[0], "This change would stop")
	radio := hardware.radioMode
	assert.Nil(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "failed", change.State)
	for _, step := range change.Steps {
		if step.Id == "switch" {
			assert.Contains(t, step.Error, "port 9 (the field devices' Wi-Fi) is in VLAN 77")
		}
	}
	assert.Equal(t, radio, hardware.radioMode, "it stops before the radio")
	assert.Equal(t, map[int]int{9: 77}, hardware.otherVlans)
}

// Looking for problems, over and over, changes nothing on the field.
func TestProblemsOnlyRead(t *testing.T) {
	controller, hardware := brokenField(t, "vlans")
	was := hardware.switchMode
	assert.NotEqual(t, "normal", was)
	for i := 0; i < 3; i++ {
		look(t, controller)
	}
	assert.Equal(t, was, hardware.switchMode)
	assert.Nil(t, controller.State().Change)

	controller, hardware = brokenField(t, "address")
	look(t, controller)
	assert.Equal(t, []string{"169.254.31.7/16"}, hardware.addresses)
}

func TestFixesWaitForTheMatch(t *testing.T) {
	controller, hardware := brokenField(t, "vlans")
	hardware.fmsRunning, hardware.field.MatchRunning = true, true
	assert.ErrorContains(t, controller.FixProblem(t.Context(), "vlans"), "match is running")
	hardware.fieldStatusErr = errors.New("Galaxia FMS wants a login")
	assert.ErrorContains(t, controller.FixProblem(t.Context(), "vlans"), "cannot tell whether a match")
	assert.Nil(t, controller.State().Change)
}

func TestMaybeCableAdapter(t *testing.T) {
	for name, want := range map[string]bool{"Ethernet": true, "Ethernet 6": true, "Wi-Fi": false,
		"vEthernet (Default Switch)": false, "Tailscale": false, "Bluetooth Network Connection": false, "eth0": true,
		"Local Area Connection* 9": false} {
		assert.Equal(t, want, MaybeCableAdapter(name), name)
	}
}

func TestDescribeAdapters(t *testing.T) {
	profile := DefaultProfile()
	cable := func(name string, addresses ...string) AdapterState {
		return AdapterState{Name: name, Plugged: true, Addresses: addresses}
	}
	notes, only := DescribeAdapters(profile, []AdapterState{{Name: "Ethernet"}, cable("Ethernet 6", "169.254.7.8/16"),
		cable("Wi-Fi", "192.168.1.30/24")})
	assert.Equal(t, map[string]string{"Ethernet": "no cable", "Ethernet 6": "cable is in", "Wi-Fi": "not a cable"}, notes)
	assert.Equal(t, "Ethernet 6", only)
	_, only = DescribeAdapters(profile, []AdapterState{cable("Ethernet"), cable("Ethernet 6")})
	assert.Equal(t, "", only)
	// The internet's cable is not taken for the field's.
	notes, only = DescribeAdapters(profile, []AdapterState{cable("Ethernet", "10.10.3.7/20"), cable("Ethernet 6")})
	assert.Equal(t, "cable is in, on another network: 10.10.3.7/20", notes["Ethernet"])
	assert.Equal(t, "Ethernet 6", only)
	_, only = DescribeAdapters(profile, []AdapterState{cable("Ethernet", "10.10.3.7/20")})
	assert.Equal(t, "", only)
	for _, address := range []string{"10.0.100.77/24", "192.168.69.5/24", "10.59.87.5/24"} {
		_, only = DescribeAdapters(profile, []AdapterState{cable("Ethernet", address)})
		assert.Equal(t, "Ethernet", only, address)
	}
}

// countingSwitch is a ProCurve that counts how often its VLANs are read.
type countingSwitch struct {
	simulatedHP1700
	vlans  *SwitchVlans
	err    error
	asked  int
	looked int
}

func (counting *countingSwitch) ReadVlans(context.Context) (*SwitchVlans, error) {
	counting.asked++
	return counting.vlans, counting.err
}

type countingHardware struct {
	*SimulatedHardware
	driver *countingSwitch
}

func (hardware countingHardware) Switch() SwitchDriver { return hardware.driver }

func (hardware countingHardware) FindSwitch(context.Context, []string) string {
	hardware.driver.looked++
	return ""
}

func TestSwitchIsLeftAloneWhenSilentOrRight(t *testing.T) {
	assert.Equal(t, []time.Duration{slowLook, slowLook, 2 * slowLook, 4 * slowLook, longestPause, longestPause},
		[]time.Duration{backOff(0), backOff(1), backOff(2), backOff(3), backOff(5), backOff(50)})

	controller, simulated := simulatedController(t, "normal")
	controller.Profile.UseHP1700()
	driver := &countingSwitch{}
	controller.Hardware = countingHardware{simulated, driver}
	slow := &slowFacts{}
	controller.links = links{}
	switchIs := func(state string) { controller.links["switch"] = &Link{Id: "switch", State: state} }
	look := func(state string) time.Duration {
		switchIs(state)
		controller.lookAtVlans(t.Context(), "normal", slow)
		return time.Until(controller.problems.vlans.next).Round(time.Second)
	}
	due := func() { controller.problems.vlans.next = time.Time{} }

	look(LinkOff)
	assert.Equal(t, 0, driver.asked+driver.looked, "nobody has heard yet whether it is there")

	// Silent: its VLANs are not read, and its other addresses are tried less and less often.
	assert.Equal(t, slowLook, look(LinkTrying))
	look(LinkTrying)
	assert.Equal(t, 1, driver.looked)
	for _, pause := range []time.Duration{2 * slowLook, 4 * slowLook, 8 * slowLook, longestPause} {
		due()
		assert.Equal(t, pause, look(LinkLost))
	}
	assert.Equal(t, 0, driver.asked)

	// It answers now, but does not say its VLANs.
	driver.err = errors.New("no answer")
	assert.Equal(t, slowLook, look(LinkConnected))
	due()
	assert.Equal(t, 2*slowLook, look(LinkConnected))
	assert.Equal(t, "", slow.vlanMode)

	// VLANs that are wrong are read at the usual pace, and right ones less often. Both are remembered in between.
	driver.err, driver.vlans = nil, &SwitchVlans{Pvid: map[int]int{1: 10}}
	due()
	assert.Equal(t, slowLook, look(LinkConnected))
	assert.NotEqual(t, "", slow.vlanDifferences)
	read, err := simulated.Switch().(vlanReader).ReadVlans(t.Context())
	assert.Nil(t, err)
	driver.vlans = read
	due()
	assert.Equal(t, vlansRightFor, look(LinkConnected))
	asked := driver.asked
	look(LinkConnected)
	assert.Equal(t, asked, driver.asked)
	assert.Equal(t, []string{"normal", ""}, []string{slow.vlanMode, slow.vlanDifferences})
	// Another mode is compared at once.
	controller.lookAtVlans(t.Context(), "fms", slow)
	assert.Equal(t, asked+1, driver.asked)
	assert.Equal(t, "fms", slow.vlanMode)
	assert.NotEqual(t, "", slow.vlanDifferences)
}

// The computer the tests run on has an adapter that is on, whichever system it runs.
func TestRealAdapterStates(t *testing.T) {
	states := (&RealHardware{Profile: DefaultProfile()}).AdapterStates()
	t.Logf("%+v", states)
	for _, state := range states {
		assert.NotEmpty(t, state.Name)
	}
}
