// The field switch. Each mode says which VLANs every port carries (SwitchMode); a driver turns that into what the
// switch understands. HP ProCurve switches, and the Aruba ones that kept their ProVision command line, configure
// VLANs per VLAN ("vlan 10", "untagged 1", "tagged 7"), over Telnet (on by default) or SSH.

package fieldctl

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SwitchDriver applies a mode's VLAN layout to the switch.
type SwitchDriver interface {
	// Commands is what will be sent, shown in the app before anything is.
	Commands(modeId string) []string
	// Apply sends them, reporting each line of the switch's answer.
	Apply(ctx context.Context, modeId string, log func(string)) error
	// Identify connects and reads the switch's model and firmware, sending nothing that changes it.
	Identify(ctx context.Context) (*SwitchIdentity, error)
}

// SwitchIdentity is what the switch says it is.
type SwitchIdentity struct {
	Model       string `json:"model"`
	ProductCode string `json:"productCode"`
	Firmware    string `json:"firmware"`
	Name        string `json:"name"`
	Raw         string `json:"raw"`
}

// NewSwitchDriver picks the profile's driver. The manual driver has nothing to connect to: the app shows the
// layout and David sets it on the switch's own web page.
func NewSwitchDriver(profile *Profile) SwitchDriver {
	switch profile.Switch.Driver {
	case "procurve":
		return &ProCurve{profile: profile, dial: dialTerminal}
	case "hp1700":
		return newHP1700(profile)
	}
	return &ManualSwitch{profile: profile}
}

// VlanPlan is a mode's layout seen per VLAN, the way ProCurve switches are configured.
type VlanPlan struct {
	Vlan     int    `json:"vlan"`
	Name     string `json:"name"`
	Untagged []int  `json:"untagged"`
	Tagged   []int  `json:"tagged"`
	// Ports tagged in this VLAN in another mode, which must stop being tagged in it.
	Untag []int `json:"untag"`
}

// PlanVlans works out, for one mode, every VLAN any mode uses and the ports it should carry.
func PlanVlans(profile *Profile, modeId string) []VlanPlan {
	plans := map[int]*VlanPlan{}
	get := func(vlan int) *VlanPlan {
		if plans[vlan] == nil {
			plans[vlan] = &VlanPlan{Vlan: vlan, Name: vlanName(profile, vlan)}
		}
		return plans[vlan]
	}
	for _, mode := range profile.Modes {
		for _, vlans := range profile.portLayout(mode) {
			get(vlans.Untagged)
			for _, vlan := range vlans.Tagged {
				get(vlan)
			}
		}
	}
	mode := profile.Modes[modeId]
	if mode == nil {
		return nil
	}
	taggedHere := map[[2]int]bool{}
	for port, vlans := range profile.portLayout(mode) {
		get(vlans.Untagged).Untagged = append(get(vlans.Untagged).Untagged, port)
		for _, vlan := range vlans.Tagged {
			get(vlan).Tagged = append(get(vlan).Tagged, port)
			taggedHere[[2]int{vlan, port}] = true
		}
	}
	for otherId, other := range profile.Modes {
		if otherId == modeId {
			continue
		}
		for port, vlans := range profile.portLayout(other) {
			for _, vlan := range vlans.Tagged {
				if !taggedHere[[2]int{vlan, port}] && !containsInt(get(vlan).Untag, port) {
					get(vlan).Untag = append(get(vlan).Untag, port)
				}
			}
		}
	}
	result := make([]VlanPlan, 0, len(plans))
	for _, plan := range plans {
		sort.Ints(plan.Untagged)
		sort.Ints(plan.Tagged)
		sort.Ints(plan.Untag)
		result = append(result, *plan)
	}
	// VLANs that gain untagged ports come first, so that a port is never left without one.
	sort.Slice(result, func(i, j int) bool {
		if (len(result[i].Untagged) > 0) != (len(result[j].Untagged) > 0) {
			return len(result[i].Untagged) > 0
		}
		return result[i].Vlan < result[j].Vlan
	})
	return result
}

func vlanName(profile *Profile, vlan int) string {
	// A VLAN that carries one station alone, in some mode, is named for it; the VLAN everything shares is the
	// field's; another is named by number.
	for _, modeId := range profile.ModeIds() {
		var roles []string
		for role, ports := range profile.Modes[modeId].Switch.Ports {
			if ports.Untagged == vlan {
				roles = append(roles, role)
			}
		}
		if len(roles) == 1 {
			for _, station := range StationRoles {
				if roles[0] == station {
					return strings.ToUpper(station)
				}
			}
		}
	}
	for _, mode := range profile.Modes {
		if fms, ok := mode.Switch.Ports["fms"]; ok && fms.Untagged == vlan {
			return "FIELD"
		}
	}
	if vlan == profile.Network.isolatedVlan() {
		return "ISOLATED"
	}
	if profile.Internet.Router != "" && vlan == profile.Internet.vlan() {
		return "INTERNET"
	}
	return fmt.Sprintf("VLAN%d", vlan)
}

func containsInt(list []int, value int) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// PortList writes ports the ProCurve way: 1-6,8.
func PortList(ports []int) string {
	sorted := append([]int(nil), ports...)
	sort.Ints(sorted)
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", sorted[i], sorted[j]))
		} else {
			parts = append(parts, strconv.Itoa(sorted[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// ManualSwitch is a switch the app cannot reach: it shows the layout to set by hand.
type ManualSwitch struct {
	profile *Profile
}

func (manual *ManualSwitch) Commands(modeId string) []string {
	return ProCurveCommands(manual.profile, modeId)
}

func (manual *ManualSwitch) Apply(ctx context.Context, modeId string, log func(string)) error {
	return ErrManualStep
}

func (manual *ManualSwitch) Identify(ctx context.Context) (*SwitchIdentity, error) {
	return nil, fmt.Errorf("the switch is set up by hand; choose the ProCurve driver on Setup to let the app " +
		"reach it")
}

// ErrManualStep says a step needs David: the app shows what to do and waits for him to confirm it.
var ErrManualStep = fmt.Errorf("this step is done by hand")

// ProCurve drives an HP ProCurve (ProVision) switch over its command line.
type ProCurve struct {
	profile *Profile
	dial    func(ctx context.Context, settings SwitchSettings) (Terminal, error)
}

// ProCurveCommands is the configuration that puts a ProCurve switch in a mode. A port can be untagged in one VLAN
// only, so naming it untagged in its new VLAN takes it out of its old one.
func ProCurveCommands(profile *Profile, modeId string) []string {
	commands := []string{"configure"}
	for _, plan := range PlanVlans(profile, modeId) {
		commands = append(commands, fmt.Sprintf("vlan %d", plan.Vlan), fmt.Sprintf("name %q", plan.Name))
		if len(plan.Untagged) > 0 {
			commands = append(commands, "untagged "+PortList(plan.Untagged))
		}
		if len(plan.Tagged) > 0 {
			commands = append(commands, "tagged "+PortList(plan.Tagged))
		}
		if len(plan.Untag) > 0 {
			commands = append(commands, "no tagged "+PortList(plan.Untag))
		}
		commands = append(commands, "exit")
	}
	power := profile.portPower()
	ports := make([]int, 0, len(power))
	for port := range power {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	for _, port := range ports {
		if power[port] {
			commands = append(commands, fmt.Sprintf("interface %d enable", port))
		} else {
			commands = append(commands, fmt.Sprintf("interface %d disable", port))
		}
	}
	if mode := profile.Modes[modeId]; mode != nil {
		commands = append(commands, mode.Switch.ExtraCommands...)
	}
	return append(commands, "write memory", "end")
}

func (procurve *ProCurve) Commands(modeId string) []string {
	return ProCurveCommands(procurve.profile, modeId)
}

func (procurve *ProCurve) session(ctx context.Context, log func(string)) (Terminal, error) {
	terminal, err := procurve.dial(ctx, procurve.profile.Switch)
	if err != nil {
		return nil, fmt.Errorf("could not reach the switch at %s over %s: %w", procurve.profile.Switch.Address,
			procurve.profile.Switch.Protocol, err)
	}
	if err = procurveLogin(terminal, procurve.profile.Switch, log); err != nil {
		terminal.Close()
		return nil, err
	}
	return terminal, nil
}

func (procurve *ProCurve) Apply(ctx context.Context, modeId string, log func(string)) error {
	terminal, err := procurve.session(ctx, log)
	if err != nil {
		return err
	}
	defer terminal.Close()
	for _, command := range procurve.Commands(modeId) {
		log("> " + command)
		output, err := terminal.Command(command, 20*time.Second)
		for _, line := range cleanLines(output, command) {
			log(line)
		}
		if err != nil {
			return fmt.Errorf("%q: %w", command, err)
		}
		if problem := procurveError(output); problem != "" {
			return fmt.Errorf("the switch refused %q: %s", command, problem)
		}
	}
	return nil
}

var (
	productCodePattern = regexp.MustCompile(`\b(J\d{4}[A-Z])\b`)
	modelPattern       = regexp.MustCompile(`(?i)\b((?:HP |Aruba )?(?:ProCurve )?(?:Switch )?\d{4}[a-z]{0,2}-\d{2}[A-Za-z-]*)`)
	firmwarePattern    = regexp.MustCompile(`(?i)Software revision\s*:\s*(\S+)`)
	namePattern        = regexp.MustCompile(`(?i)System Name\s*:\s*(.+)`)
)

func (procurve *ProCurve) Identify(ctx context.Context) (*SwitchIdentity, error) {
	var banner strings.Builder
	terminal, err := procurve.session(ctx, func(line string) { banner.WriteString(line + "\n") })
	if err != nil {
		return nil, err
	}
	defer terminal.Close()
	output, _ := terminal.Command("show system-information", 10*time.Second)
	return ParseSwitchIdentity(banner.String() + "\n" + output), nil
}

// ParseSwitchIdentity reads the model from the login banner and "show system-information".
func ParseSwitchIdentity(text string) *SwitchIdentity {
	identity := &SwitchIdentity{Raw: text}
	if match := productCodePattern.FindStringSubmatch(text); match != nil {
		identity.ProductCode = match[1]
	}
	if match := modelPattern.FindStringSubmatch(text); match != nil {
		identity.Model = strings.TrimSpace(match[1])
	}
	if match := firmwarePattern.FindStringSubmatch(text); match != nil {
		identity.Firmware = match[1]
	}
	if match := namePattern.FindStringSubmatch(text); match != nil {
		identity.Name = strings.TrimSpace(match[1])
	}
	return identity
}

var promptPattern = regexp.MustCompile(`(?m)[\w.\-() ]+[#>] ?$`)

// procurveLogin gets from the banner to a manager prompt: "Press any key to continue", then a username and a
// password if the switch has them, then "enable" from an operator prompt.
func procurveLogin(terminal Terminal, settings SwitchSettings, log func(string)) error {
	deadline := time.Now().Add(20 * time.Second)
	sentUser, sentPassword, sentEnable := false, false, false
	for time.Now().Before(deadline) {
		output, _ := terminal.ReadUntil(func(text string) bool {
			lower := strings.ToLower(text)
			return strings.Contains(lower, "press any key") || strings.HasSuffix(strings.TrimSpace(lower), "name:") ||
				strings.HasSuffix(strings.TrimSpace(lower), "password:") || promptPattern.MatchString(text)
		}, 6*time.Second)
		for _, line := range cleanLines(output, "") {
			log(line)
		}
		trimmed := strings.ToLower(strings.TrimSpace(output))
		switch {
		case strings.Contains(trimmed, "press any key"):
			terminal.Send("\r")
		case strings.HasSuffix(trimmed, "name:") && !sentUser:
			sentUser = true
			terminal.Send(settings.Username + "\r")
		case strings.HasSuffix(trimmed, "password:"):
			if sentPassword && !sentEnable {
				return fmt.Errorf("the switch refused the password")
			}
			if sentEnable {
				terminal.Send(settings.Enable + "\r")
			} else {
				sentPassword = true
				terminal.Send(settings.Password + "\r")
			}
		case strings.HasSuffix(trimmed, "#"):
			_, _ = terminal.Command("no page", 5*time.Second)
			return nil
		case strings.HasSuffix(trimmed, ">"):
			if sentEnable {
				return fmt.Errorf("the switch refused the enable password")
			}
			sentEnable = true
			terminal.Send("enable\r")
		case trimmed == "":
			terminal.Send("\r")
		}
	}
	return fmt.Errorf("no command prompt from the switch; is it a ProCurve with its command line on?")
}

func procurveError(output string) string {
	for _, line := range strings.Split(output, "\n") {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "invalid input") || strings.Contains(lower, "incomplete input") ||
			strings.Contains(lower, "not a valid") || strings.HasPrefix(lower, "error") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b[=>EM78]`)

// cleanLines takes terminal output apart into printable lines, without the echoed command.
func cleanLines(output, command string) []string {
	output = ansiPattern.ReplaceAllString(output, "")
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r", "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" || strings.TrimSpace(line) == command {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// ManualSwitchDriver is a driver whose changes are made by hand: it says what to do, given what the switch has
// now, and checks it when it can.
type ManualSwitchDriver interface {
	ManualSteps(ctx context.Context, modeId string) []string
	// Verify says what still differs from the mode, "" when nothing does.
	Verify(ctx context.Context, modeId string) (string, error)
}

// SwitchInspector is a driver that can read what is plugged in where, sending nothing that changes the switch.
type SwitchInspector interface {
	Inspect(ctx context.Context) (*SwitchSnapshot, error)
}

// SwitchSnapshot is each port's link and the MAC addresses the switch has learned on it.
type SwitchSnapshot struct {
	Ports []SwitchPort `json:"ports"`
	// How long the switch has been up, when it says (over SNMP).
	Uptime time.Duration `json:"uptime,omitempty"`
}

// SwitchPort is one port as the switch sees it.
type SwitchPort struct {
	Port    int        `json:"port"`
	Enabled bool       `json:"enabled"`
	Up      bool       `json:"up"`
	Speed   string     `json:"speed"`
	Macs    []MacEntry `json:"macs"`
	// The switch's error counters for the port (bad frames received, frames it could not send), when it says.
	InErrors  uint64 `json:"inErrors,omitempty"`
	OutErrors uint64 `json:"outErrors,omitempty"`
}

// MacEntry is a MAC address learned on a port, in a VLAN (0 when the switch does not say).
type MacEntry struct {
	Mac  string `json:"mac"`
	Vlan int    `json:"vlan"`
}

func (procurve *ProCurve) Inspect(ctx context.Context) (*SwitchSnapshot, error) {
	terminal, err := procurve.session(ctx, func(string) {})
	if err != nil {
		return nil, err
	}
	defer terminal.Close()
	interfaces, err := terminal.Command("show interfaces brief", 10*time.Second)
	if err != nil {
		return nil, err
	}
	macs, err := terminal.Command("show mac-address", 10*time.Second)
	if err != nil {
		return nil, err
	}
	return ParseSwitchSnapshot(interfaces, macs), nil
}

var (
	// "  5      100/1000T | No        Yes     Up     1000FDx    off  0"
	interfaceLine = regexp.MustCompile(`^\s*(\d+)\s+\S+\s*\|.*?\b(Yes|No)\s+(Up|Down)\s+(\S+)`)
	// "  001b3f-a1b2c3 5      100" (the VLAN column only on some firmware)
	macLine = regexp.MustCompile(`^\s*([0-9a-fA-F]{6}-[0-9a-fA-F]{6}|(?:[0-9a-fA-F]{2}[:-]){5}[0-9a-fA-F]{2})\s+(\d+)(?:\s+(\d+))?\s*$`)
)

// ParseSwitchSnapshot reads a ProCurve's "show interfaces brief" and "show mac-address".
func ParseSwitchSnapshot(interfaces, macs string) *SwitchSnapshot {
	ports := map[int]*SwitchPort{}
	var order []int
	port := func(number int) *SwitchPort {
		if ports[number] == nil {
			ports[number] = &SwitchPort{Port: number}
			order = append(order, number)
		}
		return ports[number]
	}
	for _, line := range cleanLines(interfaces, "") {
		if match := interfaceLine.FindStringSubmatch(line); match != nil {
			number, _ := strconv.Atoi(match[1])
			entry := port(number)
			entry.Enabled, entry.Up, entry.Speed = match[2] == "Yes", match[3] == "Up", match[4]
		}
	}
	for _, line := range cleanLines(macs, "") {
		if match := macLine.FindStringSubmatch(line); match != nil {
			number, _ := strconv.Atoi(match[2])
			vlan, _ := strconv.Atoi(match[3])
			entry := port(number)
			entry.Macs = append(entry.Macs, MacEntry{Mac: NormalizeMac(match[1]), Vlan: vlan})
		}
	}
	sort.Ints(order)
	snapshot := &SwitchSnapshot{}
	for _, number := range order {
		snapshot.Ports = append(snapshot.Ports, *ports[number])
	}
	return snapshot
}
