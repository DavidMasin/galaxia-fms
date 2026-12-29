// Which devices can reach the robot, chosen on the Network tab. The list and the lock are the robot's own (a MAC
// address filter in its firewall, mock-systemcore/sbin/galaxia-sc-access); the app signs in to the robot over SSH to
// read and change them, and puts that script on the robot the first time.
//
// The robot has to see each device's own MAC address, so this works in normal mode, where the field is one network:
// in FMS mode the radio routes, and everything from this computer reaches the robot with the radio's address.

package fieldctl

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	mocksystemcore "github.com/DavidMasin/galaxia-fms/mock-systemcore"
	"regexp"
	"slices"
	"strings"
)

const (
	robotAccessCommand = "/usr/local/sbin/galaxia-sc-access"
	robotAccessService = "/etc/systemd/system/galaxia-sc-access.service"
	// What the script says once the list is on for its trial, and what it waits for to leave it on.
	robotTrialPrompt = "Type KEEP"
	robotTrialAnswer = "KEEP\n"
	// The name this computer gets on the list.
	fieldPcName = "Field-PC"
)

// RobotLogin is how the app signs in to the robot. Empty fields are the SystemCore image's own login.
type RobotLogin struct {
	User     string `yaml:"user,omitempty" json:"user"`
	Password string `yaml:"password,omitempty" json:"-"`
	// The robot's host key, kept from the first time, so that another computer at its address does not pass for it.
	HostKey string `yaml:"host_key,omitempty" json:"-"`
}

func (login RobotLogin) user() string { return cmp.Or(login.User, "systemcore") }

func (login RobotLogin) password() string { return cmp.Or(login.Password, "systemcore") }

// RobotShell is a signed-in connection to the robot.
type RobotShell interface {
	// Run runs a command with input and returns what it printed; the error of a failed one is what it said.
	Run(command, input string) (string, error)
	// Trial runs a command that prints prompt and then waits: prove says whether to send it the answer.
	Trial(command, prompt string, prove func() error, answer string) (string, error)
	Close()
}

// Why the app could not sign in to the robot.
var (
	ErrRobotLogin   = errors.New("the robot did not take the password")
	ErrRobotHostKey = errors.New("this is not the robot the app knows: another robot has its address, or its SD card " +
		"was written again")
)

// RobotAccessRequest is one change to who can reach the robot.
type RobotAccessRequest struct {
	// prepare (put the script on the robot), add (Name, Mac), remove (Name), on, off, login (Password) or trust (take
	// the robot that answers now for the team's own). Empty only reads.
	Action   string `json:"action"`
	Name     string `json:"name"`
	Mac      string `json:"mac"`
	Password string `json:"password"`

	// The app itself takes off a line that it put there; see joining.go.
	own bool
}

// RobotAccessView is what the Network tab shows.
type RobotAccessView struct {
	Team int `json:"team"`
	// ready; prepare (the script is missing or older than this app's); team (no team number set); unreachable; login;
	// or hostkey. Everything below but Problem is only there when ready.
	State   string `json:"state"`
	Problem string `json:"problem"`
	On      bool   `json:"on"`
	// Why the list cannot be switched on from here, if it cannot.
	Blocked string        `json:"blocked"`
	Devices []RobotDevice `json:"devices"`
	// Devices on the field network that are not on the list.
	Nearby []RobotDevice `json:"nearby"`
}

// RobotDevice is a device that can reach the robot, or could be let in.
type RobotDevice struct {
	Name string `json:"name"`
	Mac  string `json:"mac"`
	Ip   string `json:"ip"`
	Kind string `json:"kind"`
	// This computer, which always stays on the list, since the app changes the list through it.
	This bool `json:"this"`
}

var robotDeviceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// robotDeviceNameFrom makes a name the robot takes from one a person typed or the map shows: "David's laptop" is
// Davids-laptop. It is "" when nothing is left of it.
func robotDeviceNameFrom(text string) string {
	var name strings.Builder
	for _, char := range strings.Join(strings.Fields(text), "-") {
		if char < 128 && (robotDeviceName.MatchString(string(char)) || strings.ContainsRune("._-", char)) {
			name.WriteRune(char)
		}
	}
	return strings.Trim(name.String()[:min(name.Len(), 40)], "._-")
}

// robotAddresses is where the robot may answer. In normal mode it takes a second address on the field's network
// (galaxia-sc-internet), which this computer reaches without an address of its own on the team's.
func robotAddresses(team int) []string {
	return []string{fmt.Sprintf("10.0.100.%d", 80+team%19), fmt.Sprintf("10.%d.%d.2", team/100, team%100)}
}

// RobotLoginSettings returns a copy of the robot's login, safe to read while it changes.
func (profile *Profile) RobotLoginSettings() RobotLogin {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	return profile.RobotLogin
}

func (profile *Profile) setRobotLogin(login RobotLogin) {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	profile.RobotLogin = login
}

// robotReport is what "galaxia-sc-access report" says.
type robotReport struct {
	on, applied bool
	// The MAC address this computer reaches the robot with, as the robot sees it; "" when it comes through a router.
	you     string
	devices []RobotDevice
	near    []Neighbor
}

// freeName numbers a name that is on the list already: the map calls every laptop of one maker the same.
func (report robotReport) freeName(name string) string {
	free := name
	for i := 2; slices.ContainsFunc(report.devices, func(d RobotDevice) bool { return d.Name == free }); i++ {
		free = fmt.Sprintf("%s-%d", name, i)
	}
	return free
}

func parseRobotReport(text string) robotReport {
	var report robotReport
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 2 && fields[0] == "access":
			report.on = fields[1] == "on"
		case len(fields) == 2 && fields[0] == "applied":
			report.applied = fields[1] == "yes"
		case len(fields) == 2 && fields[0] == "you":
			report.you = NormalizeMac(fields[1])
		case len(fields) == 3 && fields[0] == "device":
			report.devices = append(report.devices, RobotDevice{Mac: NormalizeMac(fields[1]), Name: fields[2]})
		case len(fields) == 3 && fields[0] == "near":
			report.near = append(report.near, Neighbor{Mac: NormalizeMac(fields[1]), Ip: fields[2]})
		}
	}
	return report
}

func robotAccessFiles() (script, service []byte, err error) {
	if script, err = mocksystemcore.File("sbin/galaxia-sc-access"); err != nil {
		return nil, nil, err
	}
	service, err = mocksystemcore.File("systemd/galaxia-sc-access.service")
	return script, service, err
}

// robotPrepared says whether the robot has this app's version of the script and its service.
func robotPrepared(shell RobotShell) (bool, error) {
	script, service, err := robotAccessFiles()
	if err != nil {
		return false, err
	}
	output, err := shell.Run("sha256sum "+robotAccessCommand+" "+robotAccessService+" 2>/dev/null; true", "")
	if err != nil {
		return false, err
	}
	for _, content := range [][]byte{script, service} {
		sum := sha256.Sum256(content)
		if !strings.Contains(output, hex.EncodeToString(sum[:])) {
			return false, nil
		}
	}
	return true, nil
}

func prepareRobot(shell RobotShell) error {
	script, service, err := robotAccessFiles()
	if err != nil {
		return err
	}
	for _, file := range []struct {
		path, mode string
		content    []byte
	}{{robotAccessCommand, "0755", script}, {robotAccessService, "0644", service}} {
		// Moved into place whole, so that a dropped connection leaves no half script behind.
		command := fmt.Sprintf("sudo -n sh -c 'cat >%[1]s.new && chmod %[2]s %[1]s.new && mv %[1]s.new %[1]s'", file.path,
			file.mode)
		if _, err = shell.Run(command, string(file.content)); err != nil {
			return fmt.Errorf("could not put the list's program on the robot: %w", err)
		}
	}
	_, err = shell.Run("sudo -n systemctl daemon-reload && sudo -n systemctl enable galaxia-sc-access", "")
	if err != nil {
		return fmt.Errorf("the robot would not start the list by itself after a restart: %w", err)
	}
	return nil
}

func readRobotReport(shell RobotShell) (robotReport, error) {
	// The shell on the robot knows the address this computer comes from.
	output, err := shell.Run(`sudo -n `+robotAccessCommand+` report "${SSH_CLIENT%% *}"`, "")
	if err != nil {
		return robotReport{}, fmt.Errorf("the robot did not say who can reach it: %w", err)
	}
	return parseRobotReport(output), nil
}

// robotAccess changes who can reach the robot, if the request asks for a change, and says how it is afterwards. A
// robot that cannot be read is part of the view; a change that did not work is an error.
func (controller *Controller) robotAccess(ctx context.Context, request RobotAccessRequest) (*RobotAccessView, error) {
	controller.robotMutex.Lock()
	defer controller.robotMutex.Unlock()
	profile := controller.Profile
	view := &RobotAccessView{Team: profile.RobotRadio.TeamNumber, Devices: []RobotDevice{}, Nearby: []RobotDevice{}}
	if view.Team <= 0 {
		view.State, view.Problem = "team", "Set your team number on the Radio tab first, so the app knows which robot is yours."
		return view, nil
	}
	login := profile.RobotLoginSettings()
	switch request.Action {
	case "login":
		login.Password = request.Password
	case "trust":
		login.HostKey = ""
	}
	connect := func() (RobotShell, error) {
		shell, known, err := controller.Hardware.Robot(ctx, robotAddresses(view.Team), login)
		if err == nil && known != profile.RobotLoginSettings() {
			login = known
			profile.setRobotLogin(known)
		}
		return shell, err
	}
	shell, err := connect()
	if err != nil {
		changing := request.Action != "" && request.Action != "login" && request.Action != "trust"
		switch {
		case errors.Is(err, ErrRobotLogin):
			view.State = "login"
		case errors.Is(err, ErrRobotHostKey):
			view.State = "hostkey"
		default:
			view.State = "unreachable"
			err = fmt.Errorf("the robot does not answer. It has to be on, with the field in normal mode (%w)", err)
		}
		if changing {
			return nil, err
		}
		view.Problem = capitalize(err.Error()) + "."
		return view, nil
	}
	defer shell.Close()

	if request.Action == "prepare" {
		if err = prepareRobot(shell); err != nil {
			return nil, err
		}
	}
	prepared, err := robotPrepared(shell)
	if err != nil {
		return nil, err
	}
	if !prepared {
		view.State = "prepare"
		return view, nil
	}
	report, err := readRobotReport(shell)
	if err != nil {
		return nil, err
	}
	if changed, err := controller.changeRobotAccess(shell, connect, report, request); err != nil {
		return nil, err
	} else if changed {
		if report, err = readRobotReport(shell); err != nil {
			return nil, err
		}
	}
	controller.fillRobotAccess(ctx, view, report)
	return view, nil
}

// robotAccessBlocked says why the list cannot be switched on from this computer, or "".
func robotAccessBlocked(report robotReport, ownMacs []string) string {
	if report.you == "" {
		return "The robot does not see this computer directly, as in FMS mode. Switch the field to normal mode."
	}
	if !slices.Contains(ownMacs, report.you) {
		return "The robot sees this computer with another MAC address (" + report.you + "), so the radios hide the " +
			"devices' own and the list could not tell them apart."
	}
	return ""
}

// changeRobotAccess does what the request asks of a robot that is ready, and says whether there was anything to do.
func (controller *Controller) changeRobotAccess(shell RobotShell, connect func() (RobotShell, error),
	report robotReport, request RobotAccessRequest) (bool, error) {
	run := func(arguments ...string) error {
		_, err := shell.Run("sudo -n "+robotAccessCommand+" "+strings.Join(arguments, " "), "")
		return err
	}
	switch request.Action {
	case "", "prepare", "login", "trust":
		return false, nil
	case "add":
		// Both go into a command line on the robot, so only plain ones pass.
		name, mac := robotDeviceNameFrom(request.Name), NormalizeMac(request.Mac)
		if !robotDeviceName.MatchString(name) {
			return false, errors.New("give the device a name with English letters or digits, such as Davids-laptop")
		}
		if mac == "" {
			return false, errors.New("a MAC address looks like a4:5e:60:12:34:56")
		}
		return true, run("add", report.freeName(name), mac)
	case "remove":
		if !slices.ContainsFunc(report.devices, func(d RobotDevice) bool { return d.Name == request.Name }) ||
			!robotDeviceName.MatchString(request.Name) {
			return false, errors.New("that device is not on the list any more")
		}
		for _, device := range report.devices {
			if device.Name == request.Name && device.Mac == report.you {
				return false, errors.New("this computer stays on the list: the app changes the list through it")
			}
		}
		return true, run("remove", request.Name)
	case "off":
		return true, run("off")
	case "on":
		if blocked := robotAccessBlocked(report, controller.Hardware.OwnMacs()); blocked != "" {
			return false, errors.New(blocked)
		}
		if !slices.ContainsFunc(report.devices, func(d RobotDevice) bool { return d.Mac == report.you }) {
			if err := run("add", report.freeName(fieldPcName), report.you); err != nil {
				return false, err
			}
		}
		// The robot keeps the list on only if a new connection from here gets through it.
		_, err := shell.Trial("sudo -n "+robotAccessCommand+" on", robotTrialPrompt, func() error {
			second, err := connect()
			if err != nil {
				return fmt.Errorf("this computer could not get back in through the list, so the robot switches it off "+
					"again within a minute (%w)", err)
			}
			second.Close()
			return nil
		}, robotTrialAnswer)
		return true, err
	}
	return false, fmt.Errorf("unknown action %q", request.Action)
}

// fillRobotAccess puts the robot's report in the view, with the names the network map has for the devices.
func (controller *Controller) fillRobotAccess(ctx context.Context, view *RobotAccessView, report robotReport) {
	view.State = "ready"
	view.On = report.on && report.applied
	if report.on && !report.applied {
		view.Problem = "The list is set to on, but the robot's firewall does not have it: every device can reach the " +
			"robot. Switch it on again."
	}
	own := controller.Hardware.OwnMacs()
	view.Blocked = robotAccessBlocked(report, own)
	seen := map[string]bool{"": true, report.you: true}
	for _, mac := range own {
		seen[mac] = true
	}
	// The robot itself, its radio and the field's radio, which the map may take for computers.
	parts := robotAddresses(view.Team)
	for _, host := range []int{1, 4} {
		parts = append(parts, fmt.Sprintf("10.%d.%d.%d", view.Team/100, view.Team%100, host))
	}
	ips := map[string]string{}
	for _, near := range report.near {
		// A device can have IPv6 addresses beside its IPv4 one, which is the one people know.
		if ips[near.Mac] == "" || !strings.Contains(near.Ip, ":") {
			ips[near.Mac] = near.Ip
		}
	}
	nodes := map[string]MapNode{}
	for _, node := range controller.NetworkMap(ctx).Nodes {
		if mac := NormalizeMac(node.Mac); mac != "" {
			nodes[mac] = node
		}
	}
	for _, device := range report.devices {
		seen[device.Mac] = true
		device.This = device.Mac == report.you
		device.Kind = nodes[device.Mac].Kind
		device.Ip = cmp.Or(nodes[device.Mac].Ip, ips[device.Mac])
		view.Devices = append(view.Devices, device)
	}
	for mac, node := range nodes {
		// The field's own hardware never drives a robot.
		if !seen[mac] && !slices.Contains(parts, node.Ip) && !slices.Contains([]string{"fms", "switch", "radio", "robot", "router"}, node.Kind) {
			view.Nearby = append(view.Nearby, RobotDevice{Name: node.Name, Mac: mac,
				Ip: cmp.Or(node.Ip, ips[mac]), Kind: node.Kind})
		}
		seen[mac] = true
	}
	for mac, ip := range ips {
		if !seen[mac] && !slices.Contains(parts, ip) {
			view.Nearby = append(view.Nearby, RobotDevice{Mac: mac, Ip: ip, Kind: "computer"})
		}
	}
	slices.SortFunc(view.Nearby, func(a, b RobotDevice) int { return strings.Compare(a.Name+a.Mac, b.Name+b.Mac) })
}
