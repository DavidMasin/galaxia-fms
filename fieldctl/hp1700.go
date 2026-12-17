// The HP ProCurve 1700 series (1700-8 J9079A, 1700-24 J9080A): web-managed switches with no command line, Telnet or
// SSH. Their Management and Configuration Guide (July 2009) gives them a web page, behind a password with no
// username, and a read-only SNMP agent, on by default. So the app sets their VLANs by sending the forms of that page
// the way a browser does (hp1700web.go), and reads the switch over SNMP to see the ports and MAC addresses for the
// network map and to check the VLANs once they are set. When the page cannot be driven, it shows the clicks on the
// switch's own page, in the order the page allows, and the SNMP check ends the wait by itself.
//
// What the guide says about VLANs, which the steps follow:
//   - VLANs → VLAN Setup creates up to 64 802.1Q VLANs (1 to 4094) and ticks the ports that are members of each.
//   - VLANs → VLAN Port Config sets each port's PVID (the VLAN of the untagged frames it receives), its Packet Type
//     (All, or Tagged only) and Ingress Filtering. "It is not possible to remove a port from VLAN 1 unless its PVID
//     has been changed to something other than 1."
//   - "The switch management interface is on VLAN 1 (this cannot be changed)", so the field network is VLAN 1 on
//     this switch: the FMS computer's port must be in it to reach the switch's page at all.
//
// How a port in several VLANs tags what it sends is not spelled out in the guide; the steps rely on its PVID's VLAN
// going out untagged and the others tagged (the radio's trunk), and the SNMP check reads which are untagged.

package fieldctl

import (
	"context"
	"fmt"
	"github.com/gosnmp/gosnmp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// HP1700PortCount is the 1700-24's ports; ports past it are trunks and the switch itself.
const HP1700PortCount = 24

// HP1700 is a ProCurve 1700 switch.
type HP1700 struct {
	profile *Profile
	// Reads the switch over SNMP; a test replaces it.
	snmp func(ctx context.Context) (snmpReader, error)
	// Drives the switch's web page; nil makes a new visit each time. A test sets it.
	web *hp1700Web
}

// snmpReader is the part of an SNMP client the driver uses.
type snmpReader interface {
	Get(oids []string) (*gosnmp.SnmpPacket, error)
	BulkWalkAll(rootOid string) ([]gosnmp.SnmpPDU, error)
	WalkAll(rootOid string) ([]gosnmp.SnmpPDU, error)
	Close()
}

type gosnmpReader struct{ *gosnmp.GoSNMP }

func (reader gosnmpReader) Close() { _ = reader.Conn.Close() }

func newHP1700(profile *Profile) *HP1700 {
	driver := &HP1700{profile: profile}
	driver.snmp = func(ctx context.Context) (snmpReader, error) {
		community := profile.Switch.Community
		if community == "" {
			community = "public"
		}
		client := &gosnmp.GoSNMP{Target: profile.Switch.Address, Port: 161, Community: community,
			Version: gosnmp.Version2c, Timeout: 2 * time.Second, Retries: 1, Context: ctx, MaxRepetitions: 20}
		if err := client.Connect(); err != nil {
			return nil, err
		}
		return gosnmpReader{client}, nil
	}
	return driver
}

// The SNMP objects read: MIB-II system and interfaces, BRIDGE-MIB and Q-BRIDGE-MIB.
const (
	oidSysDescr        = ".1.3.6.1.2.1.1.1.0"
	oidSysName         = ".1.3.6.1.2.1.1.5.0"
	oidSysUpTime       = ".1.3.6.1.2.1.1.3.0"
	oidIfInErrors      = ".1.3.6.1.2.1.2.2.1.14"
	oidIfOutErrors     = ".1.3.6.1.2.1.2.2.1.20"
	oidIfAdminStatus   = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOperStatus    = ".1.3.6.1.2.1.2.2.1.8"
	oidIfSpeed         = ".1.3.6.1.2.1.2.2.1.5"
	oidBasePortIfIndex = ".1.3.6.1.2.1.17.1.4.1.2"
	oidFdbPort         = ".1.3.6.1.2.1.17.4.3.1.2"
	oidQFdbPort        = ".1.3.6.1.2.1.17.7.1.2.2.1.2"
	oidVlanEgress      = ".1.3.6.1.2.1.17.7.1.4.3.1.2"
	oidVlanUntagged    = ".1.3.6.1.2.1.17.7.1.4.3.1.4"
	oidPvid            = ".1.3.6.1.2.1.17.7.1.4.5.1.1"
)

func (driver *HP1700) walk(reader snmpReader, oid string) ([]gosnmp.SnmpPDU, error) {
	pdus, err := reader.BulkWalkAll(oid)
	if err != nil || len(pdus) == 0 {
		return reader.WalkAll(oid)
	}
	return pdus, nil
}

// Commands is what to do on the switch's page to put it in a mode: shown before a change and on the map.
func (driver *HP1700) Commands(modeId string) []string {
	return HP1700Steps(driver.profile, modeId, nil)
}

// Apply sets the VLANs through the switch's web page (hp1700web.go), then checks them over SNMP. When the page
// cannot be driven, it says why and falls back to the steps done by hand.
func (driver *HP1700) Apply(ctx context.Context, modeId string, log func(string)) error {
	want := hp1700Layout(driver.profile, modeId)
	if len(want) == 0 {
		return ErrManualStep
	}
	var keep []int
	if port, ok := driver.profile.Switch.Ports["fms"]; ok && port > 0 {
		keep = append(keep, port)
	}
	web := driver.web
	if web == nil {
		web = newHP1700Web(driver.profile.Switch.Address, driver.profile.Switch.Password, nil, log)
	} else {
		web.log = log
	}
	log(fmt.Sprintf("Setting the VLANs on the switch's page at %s.", driver.profile.Switch.Address))
	if err := applyHP1700(ctx, web, want, keep); err != nil {
		log(fmt.Sprintf("Could not set them on the switch's page: %v. Showing the steps to do by hand.", err))
		return ErrManualStep
	}
	differences, err := driver.Verify(ctx, modeId)
	switch {
	case err != nil:
		log(fmt.Sprintf("Set on the switch's page (it read them back); SNMP did not answer to check: %v", err))
	case differences != "":
		log(fmt.Sprintf("Set on the switch's page, but SNMP still reads: %s. Showing the steps to do by hand.",
			differences))
		return ErrManualStep
	default:
		log("Set on the switch's page and checked over SNMP.")
	}
	return nil
}

// ManualSteps is the clicks still to do, worked out from what the switch has now when it can be read.
func (driver *HP1700) ManualSteps(ctx context.Context, modeId string) []string {
	current, _ := driver.ReadVlans(ctx)
	return HP1700Steps(driver.profile, modeId, current)
}

// Verify reads the switch's VLANs and says what still differs from the mode's, or "" when nothing does.
func (driver *HP1700) Verify(ctx context.Context, modeId string) (string, error) {
	current, err := driver.ReadVlans(ctx)
	if err != nil {
		return "", err
	}
	return current.differences(hp1700Layout(driver.profile, modeId)), nil
}

func (driver *HP1700) Identify(ctx context.Context) (*SwitchIdentity, error) {
	reader, err := driver.snmp(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not reach the switch at %s over SNMP: %w", driver.profile.Switch.Address, err)
	}
	defer reader.Close()
	packet, err := reader.Get([]string{oidSysDescr, oidSysName})
	if err != nil {
		return nil, fmt.Errorf("no SNMP answer from the switch at %s (is SNMP on, with the read community on "+
			"Setup?): %w", driver.profile.Switch.Address, err)
	}
	text := ""
	for _, pdu := range packet.Variables {
		if value, ok := pdu.Value.([]byte); ok {
			if pdu.Name == oidSysName {
				text += "\n System Name : " + string(value)
			} else {
				text = string(value) + text
			}
		}
	}
	return ParseSwitchIdentity(text), nil
}

// Inspect reads each port's link and the MAC addresses learned on it.
func (driver *HP1700) Inspect(ctx context.Context) (*SwitchSnapshot, error) {
	reader, err := driver.snmp(ctx)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	ports := map[int]*SwitchPort{}
	for port := 1; port <= HP1700PortCount; port++ {
		ports[port] = &SwitchPort{Port: port, Enabled: true}
	}
	// The base port table maps bridge ports (the front ports) to interfaces. Firmware VB.02.09 numbers the ports'
	// interfaces 5001-5024 (interface 1 is the switch's own IP interface), so the interface tables are read through
	// it; a switch that does not answer it is taken to number them as its ports.
	ifIndex := map[int]int{}
	portByIf := map[int]*SwitchPort{}
	if bases, err := driver.walk(reader, oidBasePortIfIndex); err == nil {
		for _, pdu := range bases {
			bridgePort, index := lastIndex(pdu.Name), int(gosnmp.ToBigInt(pdu.Value).Int64())
			ifIndex[bridgePort] = index
			if port := ports[bridgePort]; port != nil {
				portByIf[index] = port
			}
		}
	}
	portOfIf := func(oid string) *SwitchPort {
		if len(portByIf) > 0 {
			return portByIf[lastIndex(oid)]
		}
		return ports[lastIndex(oid)]
	}
	oper, err := driver.walk(reader, oidIfOperStatus)
	if err != nil {
		return nil, fmt.Errorf("no SNMP answer from the switch (is SNMP on, with the read community on Setup?): %w",
			err)
	}
	for _, pdu := range oper {
		if port := portOfIf(pdu.Name); port != nil {
			port.Up = gosnmp.ToBigInt(pdu.Value).Int64() == 1
		}
	}
	if admin, err := driver.walk(reader, oidIfAdminStatus); err == nil {
		for _, pdu := range admin {
			if port := portOfIf(pdu.Name); port != nil {
				port.Enabled = gosnmp.ToBigInt(pdu.Value).Int64() == 1
			}
		}
	}
	if speeds, err := driver.walk(reader, oidIfSpeed); err == nil {
		for _, pdu := range speeds {
			if port := portOfIf(pdu.Name); port != nil && port.Up {
				port.Speed = speedText(gosnmp.ToBigInt(pdu.Value).Int64())
			}
		}
	}
	// The error counters and the switch's uptime are for the Health tab; a switch that does not say leaves them 0.
	for _, counter := range []struct {
		oid string
		set func(*SwitchPort, uint64)
	}{
		{oidIfInErrors, func(port *SwitchPort, value uint64) { port.InErrors = value }},
		{oidIfOutErrors, func(port *SwitchPort, value uint64) { port.OutErrors = value }},
	} {
		if values, err := driver.walk(reader, counter.oid); err == nil {
			for _, pdu := range values {
				if port := portOfIf(pdu.Name); port != nil {
					counter.set(port, gosnmp.ToBigInt(pdu.Value).Uint64())
				}
			}
		}
	}
	var uptime time.Duration
	if packet, err := reader.Get([]string{oidSysUpTime}); err == nil {
		for _, pdu := range packet.Variables {
			if pdu.Name == oidSysUpTime && pdu.Value != nil {
				// Hundredths of a second.
				uptime = time.Duration(gosnmp.ToBigInt(pdu.Value).Int64()) * 10 * time.Millisecond
			}
		}
	}
	// The forwarding tables give bridge ports: read through the base port table when it names a front port, and as
	// the front port itself otherwise (interfaces 5001-5024 name none).
	portOf := func(bridgePort int) *SwitchPort {
		if port := ports[ifIndex[bridgePort]]; port != nil {
			return port
		}
		return ports[bridgePort]
	}
	seen := map[string]bool{}
	// Q-BRIDGE first, which also says the VLAN; BRIDGE-MIB otherwise.
	if fdb, err := driver.walk(reader, oidQFdbPort); err == nil {
		for _, pdu := range fdb {
			vlan, mac := fdbIndex(pdu.Name, oidQFdbPort, true)
			if port := portOf(int(gosnmp.ToBigInt(pdu.Value).Int64())); port != nil && mac != "" && !seen[mac] {
				seen[mac] = true
				port.Macs = append(port.Macs, MacEntry{Mac: mac, Vlan: vlan})
			}
		}
	}
	if len(seen) == 0 {
		if fdb, err := driver.walk(reader, oidFdbPort); err == nil {
			for _, pdu := range fdb {
				_, mac := fdbIndex(pdu.Name, oidFdbPort, false)
				if port := portOf(int(gosnmp.ToBigInt(pdu.Value).Int64())); port != nil && mac != "" && !seen[mac] {
					seen[mac] = true
					port.Macs = append(port.Macs, MacEntry{Mac: mac})
				}
			}
		}
	}
	snapshot := &SwitchSnapshot{Uptime: uptime}
	for port := 1; port <= HP1700PortCount; port++ {
		snapshot.Ports = append(snapshot.Ports, *ports[port])
	}
	return snapshot, nil
}

func lastIndex(oid string) int {
	value, _ := strconv.Atoi(oid[strings.LastIndex(oid, ".")+1:])
	return value
}

// fdbIndex reads a forwarding table entry's index: [VLAN.]six numbers of the MAC address.
func fdbIndex(oid, root string, withVlan bool) (int, string) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimPrefix(oid, root), "."), ".")
	vlan := 0
	if withVlan {
		if len(parts) != 7 {
			return 0, ""
		}
		vlan, _ = strconv.Atoi(parts[0])
		parts = parts[1:]
	}
	if len(parts) != 6 {
		return 0, ""
	}
	bytes := make([]string, 6)
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || value > 255 {
			return 0, ""
		}
		bytes[i] = fmt.Sprintf("%02x", value)
	}
	return vlan, strings.Join(bytes, ":")
}

func speedText(bitsPerSecond int64) string {
	switch {
	case bitsPerSecond >= 1_000_000_000:
		return fmt.Sprintf("%dG", bitsPerSecond/1_000_000_000)
	case bitsPerSecond >= 1_000_000:
		return fmt.Sprintf("%dM", bitsPerSecond/1_000_000)
	case bitsPerSecond > 0:
		return fmt.Sprintf("%d", bitsPerSecond)
	}
	return ""
}

// SwitchVlans is a switch's VLANs as it has them: the member ports of each VLAN, the ones it sends untagged, and
// each port's PVID.
type SwitchVlans struct {
	Members  map[int][]int `json:"members"`
	Untagged map[int][]int `json:"untagged"`
	Pvid     map[int]int   `json:"pvid"`
}

// ReadVlans reads the VLANs from Q-BRIDGE-MIB.
func (driver *HP1700) ReadVlans(ctx context.Context) (*SwitchVlans, error) {
	reader, err := driver.snmp(ctx)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	vlans := &SwitchVlans{Members: map[int][]int{}, Untagged: map[int][]int{}, Pvid: map[int]int{}}
	egress, err := driver.walk(reader, oidVlanEgress)
	if err != nil {
		return nil, fmt.Errorf("the switch did not say its VLANs over SNMP: %w", err)
	}
	if len(egress) == 0 {
		return nil, fmt.Errorf("the switch does not say its VLANs over SNMP")
	}
	for _, pdu := range egress {
		if bits, ok := pdu.Value.([]byte); ok {
			vlans.Members[lastIndex(pdu.Name)] = portListBits(bits)
		}
	}
	if untagged, err := driver.walk(reader, oidVlanUntagged); err == nil {
		for _, pdu := range untagged {
			if bits, ok := pdu.Value.([]byte); ok {
				vlans.Untagged[lastIndex(pdu.Name)] = portListBits(bits)
			}
		}
	}
	if pvids, err := driver.walk(reader, oidPvid); err == nil {
		for _, pdu := range pvids {
			vlans.Pvid[lastIndex(pdu.Name)] = int(gosnmp.ToBigInt(pdu.Value).Int64())
		}
	}
	return vlans, nil
}

// portListBits reads a Q-BRIDGE PortList: one bit a port, the first port the highest bit of the first byte.
func portListBits(bits []byte) []int {
	var ports []int
	for i, value := range bits {
		for bit := 0; bit < 8; bit++ {
			if value&(0x80>>bit) != 0 {
				if port := i*8 + bit + 1; port <= HP1700PortCount {
					ports = append(ports, port)
				}
			}
		}
	}
	return ports
}

// hp1700Port is one port as a mode wants it on a 1700.
type hp1700Port struct {
	pvid    int
	members []int // Every VLAN the port is in, its PVID's first.
}

// hp1700Layout is every port of the switch in a mode: the ports the mode and the rules place, and the field
// network for the rest, which is how the switch comes from the factory.
func hp1700Layout(profile *Profile, modeId string) map[int]hp1700Port {
	layout := map[int]hp1700Port{}
	mode := profile.Modes[modeId]
	if mode == nil {
		return layout
	}
	field := 1
	if fms, ok := mode.Switch.Ports["fms"]; ok {
		field = fms.Untagged
	}
	placed := profile.portLayout(mode)
	for port := 1; port <= HP1700PortCount; port++ {
		vlans, ok := placed[port]
		if !ok {
			vlans = PortVlans{Untagged: field}
		}
		layout[port] = hp1700Port{pvid: vlans.Untagged, members: append([]int{vlans.Untagged}, vlans.Tagged...)}
	}
	return layout
}

func (vlans *SwitchVlans) differences(want map[int]hp1700Port) string {
	var problems []string
	members := map[int]map[int]bool{}
	for vlan, ports := range vlans.Members {
		members[vlan] = map[int]bool{}
		for _, port := range ports {
			members[vlan][port] = true
		}
	}
	untagged := map[int]map[int]bool{}
	for vlan, ports := range vlans.Untagged {
		untagged[vlan] = map[int]bool{}
		for _, port := range ports {
			untagged[vlan][port] = true
		}
	}
	ports := make([]int, 0, len(want))
	for port := range want {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	for _, port := range ports {
		wanted := want[port]
		if pvid, ok := vlans.Pvid[port]; ok && pvid != wanted.pvid {
			problems = append(problems, fmt.Sprintf("port %d has PVID %d, not %d", port, pvid, wanted.pvid))
		}
		in := map[int]bool{}
		for _, vlan := range wanted.members {
			in[vlan] = true
			if !members[vlan][port] {
				problems = append(problems, fmt.Sprintf("port %d is not in VLAN %d", port, vlan))
			}
		}
		for vlan, set := range members {
			if set[port] && !in[vlan] {
				problems = append(problems, fmt.Sprintf("port %d is still in VLAN %d", port, vlan))
			}
		}
		if len(vlans.Untagged) > 0 {
			for _, vlan := range wanted.members[1:] {
				if untagged[vlan][port] {
					problems = append(problems, fmt.Sprintf("port %d sends VLAN %d untagged, not tagged", port, vlan))
				}
			}
		}
	}
	if len(problems) > 6 {
		problems = append(problems[:6], fmt.Sprintf("and %d more", len(problems)-6))
	}
	return strings.Join(problems, "; ")
}

// HP1700Steps is the clicks on a 1700's page that put it in a mode, in an order the page allows. With what the
// switch has now (current, read over SNMP), only what differs; without it, everything, which does no harm where
// it is already so.
func HP1700Steps(profile *Profile, modeId string, current *SwitchVlans) []string {
	want := hp1700Layout(profile, modeId)
	if len(want) == 0 {
		return nil
	}
	isMember := func(vlan, port int) bool {
		if current == nil {
			return false
		}
		for _, member := range current.Members[vlan] {
			if member == port {
				return true
			}
		}
		return false
	}
	wantedIn := map[int][]int{}
	for port, layout := range want {
		for _, vlan := range layout.members {
			wantedIn[vlan] = append(wantedIn[vlan], port)
		}
	}
	vlanIds := func(set map[int][]int) []int {
		ids := make([]int, 0, len(set))
		for id := range set {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		return ids
	}

	address := nonEmpty(profile.Switch.Address, "the switch's address")
	steps := []string{fmt.Sprintf("Open http://%s/ in a browser on this computer and log in (the switch asks for "+
		"its password only; it has none until one is set). The page is only reachable from a port in VLAN 1: if it "+
		"does not open, plug this computer into a port the field does not use for these steps.", address)}

	// 1. Every VLAN gets the ports it gains; nothing is taken out yet.
	for _, vlan := range vlanIds(wantedIn) {
		var add []int
		for _, port := range wantedIn[vlan] {
			if !isMember(vlan, port) {
				add = append(add, port)
			}
		}
		if len(add) == 0 {
			continue
		}
		exists := vlan == 1
		if current != nil {
			_, exists = current.Members[vlan]
		}
		verb := fmt.Sprintf("Modify VLAN %d", vlan)
		if !exists {
			verb = fmt.Sprintf("Add VLAN %d if it is not in the list, then modify it", vlan)
		}
		steps = append(steps, fmt.Sprintf("VLANs → VLAN Setup: %s (%s): tick port%s %s. Apply.", verb,
			vlanName(profile, vlan), plural(add), PortList(add)))
	}

	// 2. PVIDs, so that ports can leave VLAN 1.
	byPvid := map[int][]int{}
	for port, layout := range want {
		if current == nil || current.Pvid[port] != layout.pvid {
			byPvid[layout.pvid] = append(byPvid[layout.pvid], port)
		}
	}
	if len(byPvid) > 0 {
		var parts []string
		for _, pvid := range vlanIds(byPvid) {
			sort.Ints(byPvid[pvid])
			parts = append(parts, fmt.Sprintf("PVID %d on port%s %s", pvid, plural(byPvid[pvid]), PortList(byPvid[pvid])))
		}
		steps = append(steps, "VLANs → VLAN Port Config: "+strings.Join(parts, ", ")+
			". Packet Type All and VLAN Aware on every one of them. Apply.")
	}

	// 3. Ports leave the VLANs they are no longer in.
	known := map[int][]int{}
	if current != nil {
		known = current.Members
	} else {
		for _, mode := range profile.Modes {
			for _, vlans := range profile.portLayout(mode) {
				for _, vlan := range append([]int{vlans.Untagged}, vlans.Tagged...) {
					known[vlan] = nil
				}
			}
		}
	}
	for _, vlan := range vlanIds(known) {
		var remove []int
		for port := 1; port <= HP1700PortCount; port++ {
			inWanted := false
			for _, wanted := range want[port].members {
				inWanted = inWanted || wanted == vlan
			}
			if inWanted {
				continue
			}
			if current == nil || isMember(vlan, port) {
				remove = append(remove, port)
			}
		}
		if len(remove) == 0 {
			continue
		}
		if current == nil {
			steps = append(steps, fmt.Sprintf("VLANs → VLAN Setup: Modify VLAN %d (%s): its ports are exactly %s; "+
				"untick any other. Apply.", vlan, vlanName(profile, vlan), nonEmpty(PortList(wantedIn[vlan]), "none")))
		} else {
			steps = append(steps, fmt.Sprintf("VLANs → VLAN Setup: Modify VLAN %d (%s): untick port%s %s. Apply.",
				vlan, vlanName(profile, vlan), plural(remove), PortList(remove)))
		}
	}
	if len(steps) == 1 {
		return nil
	}
	return append(steps, "The switch keeps what is applied; nothing else to save. The app reads the switch and "+
		"goes on by itself once it matches.")
}

func plural(list []int) string {
	if len(list) == 1 {
		return ""
	}
	return "s"
}

// The model a profile names before anyone told the app which switch it is.
const oldDefaultSwitchModel = "HP ProCurve"

// UseHP1700 sets a profile up for a ProCurve 1700: its driver, its factory address (with an address for this
// computer beside it on that subnet), and the field network moved to VLAN 1, the only VLAN the switch's own address
// can be in. It reports whether anything changed.
func (profile *Profile) UseHP1700() bool {
	changed := false
	set := func(target *string, value string) {
		if *target != value {
			*target, changed = value, true
		}
	}
	set(&profile.Switch.Model, "HP ProCurve 1700-24")
	set(&profile.Switch.Driver, "hp1700")
	// The field's address for the switch. From the factory it is 192.168.2.10, which its page changes (System →
	// IP); David's is 10.0.100.3, on the field network. An address set by hand is kept.
	if profile.Switch.Address == "" {
		set(&profile.Switch.Address, "10.0.100.3")
	}
	for _, mode := range profile.Modes {
		fms, ok := mode.Switch.Ports["fms"]
		if !ok || fms.Untagged == 1 {
			continue
		}
		field := fms.Untagged
		for role, vlans := range mode.Switch.Ports {
			if vlans.Untagged == field {
				vlans.Untagged = 1
			}
			for i, vlan := range vlans.Tagged {
				if vlan == field {
					vlans.Tagged[i] = 1
				}
			}
			mode.Switch.Ports[role] = vlans
		}
		changed = true
	}
	if strings.HasPrefix(profile.Switch.Address, "192.168.2.") {
		for _, mode := range profile.Modes {
			if mode.Address.Kind != "static" {
				continue
			}
			found := false
			for _, extra := range mode.Address.Extra {
				found = found || strings.HasPrefix(extra, "192.168.2.")
			}
			if !found {
				mode.Address.Extra = append(mode.Address.Extra, "192.168.2.5/255.255.255.0")
				changed = true
			}
		}
	}
	return changed
}
