package fieldctl

import (
	"context"
	"github.com/gosnmp/gosnmp"
	"github.com/stretchr/testify/assert"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeSnmp answers walks from a table of objects.
type fakeSnmp struct {
	objects map[string][]gosnmp.SnmpPDU
}

func (fake *fakeSnmp) Get(oids []string) (*gosnmp.SnmpPacket, error) {
	packet := &gosnmp.SnmpPacket{}
	for _, oid := range oids {
		for _, pdu := range fake.objects[oid] {
			packet.Variables = append(packet.Variables, pdu)
		}
	}
	return packet, nil
}
func (fake *fakeSnmp) BulkWalkAll(root string) ([]gosnmp.SnmpPDU, error) {
	return fake.objects[root], nil
}
func (fake *fakeSnmp) WalkAll(root string) ([]gosnmp.SnmpPDU, error) { return fake.objects[root], nil }
func (fake *fakeSnmp) Close()                                        {}

func ints(root string, values map[int]int) []gosnmp.SnmpPDU {
	var pdus []gosnmp.SnmpPDU
	for index, value := range values {
		pdus = append(pdus, gosnmp.SnmpPDU{Name: root + "." + strconv.Itoa(index), Type: gosnmp.Integer, Value: value})
	}
	return pdus
}

// bits makes a Q-BRIDGE PortList of 24 ports.
func bits(ports ...int) []byte {
	list := make([]byte, 3)
	for _, port := range ports {
		list[(port-1)/8] |= 0x80 >> ((port - 1) % 8)
	}
	return list
}

func lists(root string, values map[int][]byte) []gosnmp.SnmpPDU {
	var pdus []gosnmp.SnmpPDU
	for index, value := range values {
		pdus = append(pdus, gosnmp.SnmpPDU{Name: root + "." + strconv.Itoa(index), Type: gosnmp.OctetString, Value: value})
	}
	return pdus
}

func hp1700Profile() *Profile {
	profile := DefaultProfile()
	profile.UseHP1700()
	return profile
}

// factorySwitch is a 1700 as it comes: every port in VLAN 1.
func factorySwitch() map[string][]gosnmp.SnmpPDU {
	all := []int{}
	pvids := map[int]int{}
	for port := 1; port <= 24; port++ {
		all = append(all, port)
		pvids[port] = 1
	}
	return map[string][]gosnmp.SnmpPDU{
		oidVlanEgress:   lists(oidVlanEgress, map[int][]byte{1: bits(all...)}),
		oidVlanUntagged: lists(oidVlanUntagged, map[int][]byte{1: bits(all...)}),
		oidPvid:         ints(oidPvid, pvids),
	}
}

func TestHP1700StepsFromTheFactory(t *testing.T) {
	profile := hp1700Profile()
	fake := &fakeSnmp{objects: factorySwitch()}
	driver := newHP1700(profile)
	driver.snmp = func(ctx context.Context) (snmpReader, error) { return fake, nil }

	differences, err := driver.Verify(context.Background(), "normal")
	assert.Nil(t, err)
	assert.Equal(t, "", differences, "normal mode is the factory layout")

	steps := strings.Join(driver.ManualSteps(context.Background(), "fms"), "\n")
	// Stations' VLANs are made with their port and the radio's; then the PVIDs; then the stations leave VLAN 1.
	assert.Contains(t, steps, "Add VLAN 10 if it is not in the list, then modify it (RED1): tick ports 1,7. Apply.")
	assert.Contains(t, steps, "VLAN Port Config: PVID 10 on port 1, PVID 20 on port 2, PVID 30 on port 3, "+
		"PVID 40 on port 4, PVID 50 on port 5, PVID 60 on port 6.")
	assert.Contains(t, steps, "Modify VLAN 1 (FIELD): untick ports 1-6. Apply.")
	assert.Less(t, strings.Index(steps, "VLAN 10"), strings.Index(steps, "PVID"))
	assert.Less(t, strings.Index(steps, "PVID"), strings.Index(steps, "untick"))

	differences, _ = driver.Verify(context.Background(), "fms")
	assert.Contains(t, differences, "port 1 has PVID 1, not 10")

	// Set as the steps say: nothing left.
	fake.objects[oidVlanEgress] = lists(oidVlanEgress, map[int][]byte{
		1:  bits(7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24),
		10: bits(1, 7), 20: bits(2, 7), 30: bits(3, 7), 40: bits(4, 7), 50: bits(5, 7), 60: bits(6, 7)})
	fake.objects[oidVlanUntagged] = lists(oidVlanUntagged, map[int][]byte{
		1:  bits(7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24),
		10: bits(1), 20: bits(2), 30: bits(3), 40: bits(4), 50: bits(5), 60: bits(6)})
	pvids := map[int]int{1: 10, 2: 20, 3: 30, 4: 40, 5: 50, 6: 60}
	for port := 7; port <= 24; port++ {
		pvids[port] = 1
	}
	fake.objects[oidPvid] = ints(oidPvid, pvids)
	differences, _ = driver.Verify(context.Background(), "fms")
	assert.Equal(t, "", differences)
	assert.Empty(t, driver.ManualSteps(context.Background(), "fms"))

	// Back to normal: the stations rejoin VLAN 1 and the radio's port stops carrying theirs.
	steps = strings.Join(driver.ManualSteps(context.Background(), "normal"), "\n")
	assert.Contains(t, steps, "Modify VLAN 1 (FIELD): tick ports 1-6. Apply.")
	assert.Contains(t, steps, "PVID 1 on ports 1-6")
	assert.Contains(t, steps, "Modify VLAN 10 (RED1): untick ports 1,7. Apply.")

	// A radio port that sends a station's VLAN untagged would not be a trunk.
	fake.objects[oidVlanUntagged] = lists(oidVlanUntagged, map[int][]byte{1: bits(8), 10: bits(1, 7)})
	differences, _ = driver.Verify(context.Background(), "fms")
	assert.Contains(t, differences, "port 7 sends VLAN 10 untagged, not tagged")
}

func TestHP1700StepsWithoutSnmp(t *testing.T) {
	steps := strings.Join(HP1700Steps(hp1700Profile(), "fms", nil), "\n")
	assert.Contains(t, steps, "Open http://10.0.100.3/")
	assert.Contains(t, steps, "Modify VLAN 1 (FIELD): tick ports 7-9. Apply.")
	assert.Contains(t, steps, "Modify VLAN 1 (FIELD): untick ports 1-6. Apply.")
	assert.Contains(t, steps, "Modify VLAN 10 (RED1): untick ports 2-6,8-9. Apply.")
	// What the other ports carry is not known, so nobody is told to move them.
	assert.Contains(t, steps, "Leave every port that is not named here as it is")
	assert.NotContains(t, steps, "24")
}

func TestHP1700Inspect(t *testing.T) {
	profile := hp1700Profile()
	objects := factorySwitch()
	objects[oidIfOperStatus] = ints(oidIfOperStatus, map[int]int{1: 1, 2: 2, 9: 1, 25: 1})
	objects[oidIfSpeed] = ints(oidIfSpeed, map[int]int{1: 100_000_000, 9: 1_000_000_000})
	objects[oidQFdbPort] = []gosnmp.SnmpPDU{
		{Name: oidQFdbPort + ".1.208.126.40.17.0.1", Type: gosnmp.Integer, Value: 1},
		{Name: oidQFdbPort + ".1.36.10.196.18.52.86", Type: gosnmp.Integer, Value: 9},
	}
	objects[oidIfInErrors] = ints(oidIfInErrors, map[int]int{9: 17})
	objects[oidSysUpTime] = []gosnmp.SnmpPDU{{Name: oidSysUpTime, Type: gosnmp.TimeTicks, Value: uint32(360000)}}
	objects[oidSysDescr] = []gosnmp.SnmpPDU{{Name: oidSysDescr, Type: gosnmp.OctetString,
		Value: []byte("ProCurve J9080A Switch 1700-24, revision VA.02.03")}}
	driver := newHP1700(profile)
	driver.snmp = func(ctx context.Context) (snmpReader, error) { return &fakeSnmp{objects: objects}, nil }
	snapshot, err := driver.Inspect(context.Background())
	assert.Nil(t, err)
	assert.Equal(t, 24, len(snapshot.Ports))
	assert.Equal(t, SwitchPort{Port: 1, Enabled: true, Up: true, Speed: "100M",
		Macs: []MacEntry{{"d0:7e:28:11:00:01", 1}}}, snapshot.Ports[0])
	assert.False(t, snapshot.Ports[1].Up)
	assert.Equal(t, "24:0a:c4:12:34:56", snapshot.Ports[8].Macs[0].Mac)
	assert.Equal(t, uint64(17), snapshot.Ports[8].InErrors)
	assert.Equal(t, time.Hour, snapshot.Uptime)
	identity, err := driver.Identify(context.Background())
	assert.Nil(t, err)
	assert.Equal(t, "J9080A", identity.ProductCode)
}

// Firmware VB.02.09 numbers the ports' interfaces 5001-5024, with interface 1 the switch's own IP interface: the
// links are read through the base port table, so port 9 (the devices Wi-Fi) shows up.
func TestHP1700InspectInterfacesNumberedFrom5001(t *testing.T) {
	profile := hp1700Profile()
	objects := factorySwitch()
	bases := map[int]int{}
	for port := 1; port <= 24; port++ {
		bases[port] = 5000 + port
	}
	objects[oidBasePortIfIndex] = ints(oidBasePortIfIndex, bases)
	objects[oidIfOperStatus] = ints(oidIfOperStatus, map[int]int{1: 1, 5001: 1, 5002: 2, 5009: 1})
	objects[oidIfAdminStatus] = ints(oidIfAdminStatus, map[int]int{5001: 1, 5002: 2, 5009: 1})
	objects[oidIfSpeed] = ints(oidIfSpeed, map[int]int{1: 0, 5001: 100_000_000, 5009: 100_000_000})
	objects[oidIfInErrors] = ints(oidIfInErrors, map[int]int{5009: 3})
	objects[oidQFdbPort] = []gosnmp.SnmpPDU{
		{Name: oidQFdbPort + ".1.168.41.220.14.82.66", Type: gosnmp.Integer, Value: 9},
		{Name: oidQFdbPort + ".1.8.190.172.55.111.60", Type: gosnmp.Integer, Value: 1},
	}
	driver := newHP1700(profile)
	driver.snmp = func(ctx context.Context) (snmpReader, error) { return &fakeSnmp{objects: objects}, nil }
	snapshot, err := driver.Inspect(context.Background())
	assert.Nil(t, err)
	assert.Equal(t, 24, len(snapshot.Ports))
	assert.Equal(t, SwitchPort{Port: 1, Enabled: true, Up: true, Speed: "100M",
		Macs: []MacEntry{{"08:be:ac:37:6f:3c", 1}}}, snapshot.Ports[0])
	assert.False(t, snapshot.Ports[1].Up)
	assert.False(t, snapshot.Ports[1].Enabled)
	assert.Equal(t, SwitchPort{Port: 9, Enabled: true, Up: true, Speed: "100M", InErrors: 3,
		Macs: []MacEntry{{"a8:29:dc:0e:52:42", 1}}}, snapshot.Ports[8])
}

// byHandSwitch is a switch set by hand that the app can read: it has the mode's VLANs after a few reads.
type byHandSwitch struct {
	*simulatedSwitch
	reads int
}

func (sw *byHandSwitch) Apply(ctx context.Context, modeId string, log func(string)) error {
	return ErrManualStep
}
func (sw *byHandSwitch) ManualSteps(ctx context.Context, modeId string) []string {
	return []string{"Tick some boxes."}
}
func (sw *byHandSwitch) Verify(ctx context.Context, modeId string) (string, error) {
	sw.reads++
	if sw.reads < 3 {
		return "port 1 has PVID 1, not 10", nil
	}
	return "", nil
}

type byHandHardware struct {
	*SimulatedHardware
	sw *byHandSwitch
}

func (hardware *byHandHardware) Switch() SwitchDriver { return hardware.sw }

func TestModeChangeGoesOnOnceTheSwitchIsSetByHand(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	switchPollInterval = 20 * time.Millisecond
	sw := &byHandSwitch{simulatedSwitch: &simulatedSwitch{sim: hardware}}
	controller.Hardware = &byHandHardware{SimulatedHardware: hardware, sw: sw}
	assert.Nil(t, controller.Start("fms"))
	sawSteps := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		change := controller.State().Change
		for _, step := range change.Steps {
			if step.Id == "switch" && step.State == StepWaiting && len(step.Manual) == 1 {
				sawSteps = true
			}
		}
		if change.State != "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	assert.True(t, sawSteps, "the steps were never shown")
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "switch" {
			assert.Contains(t, strings.Join(step.Log, "\n"), "The switch has the mode's VLANs now")
		}
	}
}

// What the switch reads counts for more than the mode the app remembers setting: a mode with the same VLANs as the
// remembered one is not skipped when the switch no longer has them.
func TestSwitchReadBeatsRememberedMode(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	switchPollInterval = 20 * time.Millisecond
	assert.Nil(t, controller.Start("fms"))
	assert.Equal(t, "done", waitForChange(t, controller).State)
	assert.Equal(t, "fms", controller.State().Switch.LastMode)

	sw := &byHandSwitch{simulatedSwitch: &simulatedSwitch{sim: hardware}}
	controller.Hardware = &byHandHardware{SimulatedHardware: hardware, sw: sw}
	assert.Nil(t, controller.Start("fms-ds"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "switch" {
			assert.Equal(t, StepDone, step.State)
			assert.Contains(t, strings.Join(step.Log, "\n"), "Waiting for the VLANs to be set by hand")
		}
	}
	assert.Equal(t, "fms-ds", controller.State().Switch.LastMode)
}

// The pretend field with a 1700 is set by hand like the real one: the change shows the clicks, waits, and goes on
// once the pretend person has made them, which it reads as it would over SNMP.
func TestSimulatedHP1700IsSetByHand(t *testing.T) {
	simulatedHP1700ByHand = true
	t.Cleanup(func() { simulatedHP1700ByHand = false })
	controller, hardware := simulatedController(t, "normal")
	hardware.Profile.UseHP1700()
	switchPollInterval = 20 * time.Millisecond
	_, byHand := hardware.Switch().(ManualSwitchDriver)
	assert.True(t, byHand)
	identity, err := hardware.Switch().Identify(t.Context())
	assert.Nil(t, err)
	assert.Contains(t, identity.Model, "1700-24")

	assert.Nil(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "switch" {
			log := strings.Join(step.Log, "\n")
			assert.Contains(t, log, "Waiting for the VLANs to be set by hand")
			assert.Contains(t, log, "The switch has the mode's VLANs now")
			assert.NotContains(t, log, "> configure")
		}
	}
	differences, err := hardware.Switch().(ManualSwitchDriver).Verify(t.Context(), "fms")
	assert.Nil(t, err)
	assert.Equal(t, "", differences)
	differences, _ = hardware.Switch().(ManualSwitchDriver).Verify(t.Context(), "normal")
	assert.NotEqual(t, "", differences)
}

// The pretend 1700 is set through its page like the real one: no waiting for a person.
func TestSimulatedHP1700IsSetThroughItsPage(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	hardware.Profile.UseHP1700()
	assert.Nil(t, controller.Start("fms"))
	change := waitForChange(t, controller)
	assert.Equal(t, "done", change.State)
	for _, step := range change.Steps {
		if step.Id == "switch" {
			log := strings.Join(step.Log, "\n")
			assert.Contains(t, log, "Set on the switch's page")
			assert.NotContains(t, log, "Waiting for the VLANs to be set by hand")
		}
	}
	differences, err := hardware.Switch().(ManualSwitchDriver).Verify(t.Context(), "fms")
	assert.Nil(t, err)
	assert.Equal(t, "", differences)
}
