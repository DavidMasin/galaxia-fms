// What a mode change touches, behind one interface, so that the plan runs the same against the real field and
// against the simulated one the app offers for trying it out.

package fieldctl

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Hardware is everything a mode change reaches.
type Hardware interface {
	Radio(address string) RadioApi
	Switch() SwitchDriver
	// AdapterAddresses lists the IPv4 addresses with masks ("10.0.100.5/24") on the named network adapter.
	AdapterAddresses(adapter string) ([]string, error)
	Adapters() []string
	// What is wrong with the field (problems.go): the adapters with whether their cable is in, the first of the
	// addresses a ProCurve 1700 answers at ("" for none), and the field name of a field app at host. They only read.
	AdapterStates() []AdapterState
	FindSwitch(ctx context.Context, addresses []string) string
	FieldAppAt(ctx context.Context, host string) (fieldName string, found bool)
	SetAddress(ctx context.Context, adapter string, address AddressMode) error
	FmsRunning(ctx context.Context) bool
	StartFms(ctx context.Context) error
	StopFms(ctx context.Context) error
	// Whether Galaxia turns driver stations away, so that each one enables its own robot.
	DriverStationControl(ctx context.Context) (bool, error)
	SetDriverStationControl(ctx context.Context, on bool) error
	// Galaxia's field settings, and setting up the network its FMS mode uses.
	FieldStatus(ctx context.Context) (*FieldStatus, error)
	SetFieldNetwork(ctx context.Context, accessPoint, password string) error
	// A team's WPA key in Galaxia ("" with exists false when the team is not in its team list), and setting it,
	// adding the team when it is missing.
	TeamWpaKey(ctx context.Context, team int) (key string, exists bool, err error)
	SetTeamWpaKey(ctx context.Context, team int, key string) error
	// StationHealth is each station's driver station and robot link, from Galaxia.
	StationHealth(ctx context.Context) ([]StationHealth, error)
	// LockFms turns Galaxia's logins on with an admin password and returns an admin API token for this app.
	LockFms(ctx context.Context, adminPassword string) (string, error)
	// Whether the firewall lets driver stations, devices and phones reach this computer, and opening it.
	FirewallOpen(ctx context.Context) (bool, error)
	OpenFirewall(ctx context.Context) error
	// Whether something answers on a TCP address, such as the switch's Telnet port.
	Answers(ctx context.Context, address string) bool
	// The addresses this computer has talked to on the local network, with their MAC addresses, and this
	// computer's own MAC addresses, for the network map.
	Neighbors(ctx context.Context) ([]Neighbor, error)
	OwnMacs() []string
	// Everything connected to Galaxia, and the addresses it lets in or keeps out.
	FmsClients(ctx context.Context) (*FmsClients, error)
	SetFmsAccess(ctx context.Context, grants []AddressGrant) error
	// The shared folder (share.go): sharing it with its two accounts, taking it down (its files stay), and the
	// addresses the firewall lets reach it.
	SetupShare(ctx context.Context, setup ShareSetup) error
	RemoveShare(ctx context.Context, setup ShareSetup) error
	SetShareFirewall(ctx context.Context, addresses []string) error
	// Robot signs in to the robot at the first of the addresses that answers (robotaccess.go), and returns the login
	// with the host key it found, when that was not known before.
	Robot(ctx context.Context, addresses []string, login RobotLogin) (RobotShell, RobotLogin, error)
	// The internet through the field devices' Wi-Fi router (see internet.go): turning it on or off, where this
	// computer sends a packet for an address ("" for its own network), a name lookup on a DNS server (the number of
	// answers), the start of a web page (a *PortalError when the network sends the browser to a login page first),
	// and the first routers on the way to an address ("" for one that did not answer; nil when it cannot be told).
	SetInternet(ctx context.Context, routing InternetRouting, on bool) error
	RouteNextHop(ctx context.Context, ip string) (string, error)
	RouteHops(ctx context.Context, ip string, hops int) []string
	AskDns(ctx context.Context, server, name string) (int, error)
	FetchText(ctx context.Context, url string) (string, error)
	// Access by login (access.go): one more address on the adapter while the way to the robot is open, the firewall
	// for the sign-in page and that way, and whether this computer passes traffic between its networks by itself.
	SetExtraAddress(ctx context.Context, adapter, ip string, on bool) error
	SetAccessFirewall(ctx context.Context, on bool) error
	// OpenJoinFirewall lets new computers find their page by its short name (joinname.go).
	OpenJoinFirewall(ctx context.Context) error
	Forwarding() bool
	// This computer's own address on the robot's network (robotaddress.go).
	TakeRobotAddress(adapter, ip string) error
	DropRobotAddress(ctx context.Context, adapter, ip string, forGood bool) error
	RobotAddressLost(adapter, ip string) bool
	RobotAnswers(ctx context.Context, own, address string) bool
}

// RadioApi is the part of the radio's API a mode change uses.
type RadioApi interface {
	Status(ctx context.Context) (*RadioStatus, error)
	UploadFirmware(ctx context.Context, path, checksum string, progress func(sent, total int64)) error
	ConfigureTeamAccessPoint(ctx context.Context, config TeamAccessPoint) error
	ConfigureRobotRadio(ctx context.Context, config RobotRadioSettings) error
}

// RealHardware is the field itself.
type RealHardware struct {
	Profile *Profile
}

func (real *RealHardware) Radio(address string) RadioApi {
	return NewRadio(address, real.Profile.Radio.Password)
}

func (real *RealHardware) Switch() SwitchDriver {
	return NewSwitchDriver(real.Profile)
}

func (real *RealHardware) Adapters() []string {
	interfaces, _ := net.Interfaces()
	var names []string
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback == 0 {
			names = append(names, iface.Name)
		}
	}
	return names
}

func (real *RealHardware) AdapterAddresses(adapter string) ([]string, error) {
	iface, err := net.InterfaceByName(adapter)
	if err != nil {
		return nil, fmt.Errorf("no network adapter called %q", adapter)
	}
	addresses, err := iface.Addrs()
	if err != nil {
		return nil, err
	}
	var result []string
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil {
			result = append(result, network.String())
		}
	}
	return result, nil
}

// SetAddress gives the adapter its addresses with netsh, which needs an administrator: the field app asks Windows
// for that when it starts.
func (real *RealHardware) SetAddress(ctx context.Context, adapter string, address AddressMode) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("setting the address is only done on Windows; set it by hand here")
	}
	var commands [][]string
	name := "name=" + adapter
	switch address.Kind {
	case "dhcp":
		commands = append(commands, []string{"interface", "ipv4", "set", "address", name, "dhcp"})
	case "static":
		command := []string{"interface", "ipv4", "set", "address", name, "static", address.Ip, address.Mask}
		if address.Gateway != "" {
			command = append(command, address.Gateway)
		}
		commands = append(commands, command)
		for _, extra := range address.Extra {
			ip, mask, _ := SplitAddress(extra)
			commands = append(commands, []string{"interface", "ipv4", "add", "address", name, ip, mask})
		}
	default:
		return nil
	}
	for _, command := range commands {
		netsh := exec.CommandContext(ctx, "netsh", command...)
		hideWindow(netsh) // the app has no console: each netsh would flash one up
		output, err := netsh.CombinedOutput()
		text := strings.TrimSpace(string(output))
		// Adding an address the adapter already has is not a failure. Windows says so in its own language, so the
		// adapter is asked as well as the message read.
		if err != nil && command[2] == "add" && real.adapterHas(adapter, command[5]) {
			continue
		}
		if err != nil && !strings.Contains(strings.ToLower(text), "already exists") {
			// The token says it whatever language Windows answers in; the message is read as well.
			if !elevated() || strings.Contains(strings.ToLower(text), "elevation") ||
				strings.Contains(text, "administrator") {
				return fmt.Errorf("Windows wants an administrator for this: start the field app with " +
					"\"Run as administrator\"")
			}
			return fmt.Errorf("netsh %s: %s", strings.Join(command, " "), text)
		}
	}
	return nil
}

// adapterHas says whether the adapter has the address ip.
func (real *RealHardware) adapterHas(adapter, ip string) bool {
	have, _ := real.AdapterAddresses(adapter)
	for _, address := range have {
		if strings.HasPrefix(address, ip+"/") {
			return true
		}
	}
	return false
}

func (real *RealHardware) FmsRunning(ctx context.Context) bool {
	galaxia, _ := probeFms(ctx, real.Profile.Fms.Url)
	return galaxia
}

// probeFms says whether Galaxia answers at url, or whether something else does: another web server on its port
// (8080 is a common one) is not Galaxia, and Galaxia could not start beside it.
func probeFms(ctx context.Context, url string) (galaxia, other bool) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/v1/games", nil)
	if err != nil {
		return false, false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false, false
	}
	response.Body.Close()
	return isGalaxiaAnswer(response), !isGalaxiaAnswer(response)
}

// isGalaxiaAnswer says whether an answer to /api/v1/games came from Galaxia: its list of games, or its JSON refusal
// when logins are on.
func isGalaxiaAnswer(response *http.Response) bool {
	if strings.Contains(response.Header.Get("WWW-Authenticate"), "galaxia-fms") {
		return true
	}
	json := strings.HasPrefix(response.Header.Get("Content-Type"), "application/json")
	switch response.StatusCode {
	case http.StatusOK, http.StatusUnauthorized, http.StatusForbidden:
		return json
	}
	return false
}

func (real *RealHardware) StartFms(ctx context.Context) error {
	galaxia, other := probeFms(ctx, real.Profile.Fms.Url)
	if galaxia {
		if folder := real.Profile.StrangeFms(); folder != "" {
			return strangeFmsError(folder)
		}
		return nil
	}
	if other {
		return fmt.Errorf("another program answers at %s, so Galaxia FMS cannot start there: close it, or give "+
			"Galaxia another port (its address on Setup and its -port argument)", real.Profile.Fms.Url)
	}
	exe := real.Profile.FmsProgram()
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("Galaxia FMS is not at %s; set its place on Setup", exe)
	}
	command := exec.Command(exe, real.Profile.Fms.Args...)
	command.Dir = filepath.Dir(exe)
	detach(command)
	if err := command.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if real.FmsRunning(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-exited:
			// It closed before answering, for example because another program holds its port or its database:
			// say so now rather than after the whole wait.
			if real.FmsRunning(ctx) {
				return nil
			}
			if address := galaxiaServerAddress(real.Profile.Fms.Args); address != "" && !hasAddress(address) {
				// Galaxia listens for driver stations on that address only, and stops when it cannot.
				return fmt.Errorf("Galaxia FMS closed as it started: this computer does not have %s, which it "+
					"listens for driver stations on. Is the field cable plugged in and the switch on?", address)
			}
			why := "it gave no error"
			if err != nil {
				why = err.Error()
			}
			return fmt.Errorf("Galaxia FMS closed as it started (%s); start %s by hand to see why", why, exe)
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("Galaxia FMS started but its web page did not answer at %s", real.Profile.Fms.Url)
}

// StopFms asks Galaxia to close, and ends it if it does not: started without a window, it has nothing a polite
// request reaches. Its database is safe to end at any moment.
func (real *RealHardware) StopFms(ctx context.Context) error {
	name := filepath.Base(real.Profile.FmsProgram())
	for _, force := range []bool{false, true} {
		var command *exec.Cmd
		switch {
		case runtime.GOOS == "windows" && force:
			command = exec.CommandContext(ctx, "taskkill", "/F", "/IM", name)
		case runtime.GOOS == "windows":
			command = exec.CommandContext(ctx, "taskkill", "/IM", name)
		case force:
			command = exec.CommandContext(ctx, "pkill", "-9", "-x", strings.TrimSuffix(name, ".exe"))
		default:
			command = exec.CommandContext(ctx, "pkill", "-x", strings.TrimSuffix(name, ".exe"))
		}
		hideWindow(command)
		_ = command.Run()
		for attempt := 0; attempt < 5; attempt++ {
			if !real.FmsRunning(ctx) {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return fmt.Errorf("Galaxia FMS still answers at %s after being asked to stop; close it by hand",
		real.Profile.Fms.Url)
}

func (real *RealHardware) DriverStationControl(ctx context.Context) (bool, error) {
	return NewFms(real.Profile.FmsAccess()).DriverStationControl(ctx)
}

func (real *RealHardware) SetDriverStationControl(ctx context.Context, on bool) error {
	return NewFms(real.Profile.FmsAccess()).SetDriverStationControl(ctx, on)
}

func (real *RealHardware) FieldStatus(ctx context.Context) (*FieldStatus, error) {
	return NewFms(real.Profile.FmsAccess()).FieldStatus(ctx)
}

func (real *RealHardware) SetFieldNetwork(ctx context.Context, accessPoint, password string) error {
	return NewFms(real.Profile.FmsAccess()).SetFieldNetwork(ctx, accessPoint, password)
}

func (real *RealHardware) TeamWpaKey(ctx context.Context, team int) (string, bool, error) {
	return NewFms(real.Profile.FmsAccess()).TeamWpaKey(ctx, team)
}

func (real *RealHardware) SetTeamWpaKey(ctx context.Context, team int, key string) error {
	return NewFms(real.Profile.FmsAccess()).SetTeamWpaKey(ctx, team, key)
}

func (real *RealHardware) Answers(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (real *RealHardware) LockFms(ctx context.Context, adminPassword string) (string, error) {
	return NewFms(real.Profile.FmsAccess()).Lock(ctx, adminPassword)
}

func (real *RealHardware) StationHealth(ctx context.Context) ([]StationHealth, error) {
	return NewFms(real.Profile.FmsAccess()).StationHealth(ctx)
}

func (real *RealHardware) Neighbors(ctx context.Context) ([]Neighbor, error) {
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/net/arp")
		return ParseArp(string(data)), err
	}
	command := exec.CommandContext(ctx, "arp", "-a")
	hideWindow(command)
	output, err := command.Output()
	return ParseArp(string(output)), err
}

func (real *RealHardware) OwnMacs() []string {
	interfaces, _ := net.Interfaces()
	var macs []string
	for _, iface := range interfaces {
		if mac := NormalizeMac(iface.HardwareAddr.String()); mac != "" {
			macs = append(macs, mac)
		}
	}
	return macs
}

func (real *RealHardware) FmsClients(ctx context.Context) (*FmsClients, error) {
	return NewFms(real.Profile.FmsAccess()).Clients(ctx)
}

func (real *RealHardware) SetFmsAccess(ctx context.Context, grants []AddressGrant) error {
	return NewFms(real.Profile.FmsAccess()).SetAccess(ctx, grants)
}

// galaxiaServerAddress is the address Galaxia, started with args, listens for driver stations on: 10.0.100.5 unless
// -server-ip says otherwise, and none ("") with -dev, which listens on every address.
func galaxiaServerAddress(args []string) string {
	address := "10.0.100.5"
	for i, arg := range args {
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch {
		case name == "dev" && strings.HasPrefix(arg, "-") && (!hasValue || value == "true"):
			return ""
		case name == "server-ip" && strings.HasPrefix(arg, "-") && hasValue:
			address = value
		case name == "server-ip" && strings.HasPrefix(arg, "-") && i+1 < len(args):
			address = args[i+1]
		}
	}
	return address
}

// hasAddress says whether one of this computer's network adapters has the IPv4 address.
func hasAddress(address string) bool {
	addresses, _ := net.InterfaceAddrs()
	for _, have := range addresses {
		if network, ok := have.(*net.IPNet); ok && network.IP.String() == address {
			return true
		}
	}
	return false
}
