// Internet for the field: for this computer, for the phones and tablets on the field devices' Wi-Fi, and for any
// other port chosen on the Network tab, switched on and off from the Field tab.
//
// The venue's internet cable goes into the switch, on a VLAN of its own (the internet VLAN, 900), with the field
// devices' Wi-Fi router's WAN port (a TP-Link Archer C54 on David's field). The router, in router mode, has its own LAN
// address on the field network (10.0.100.9) and its LAN port on the field devices' port, as before: it is the field
// network's one way out, and the phones keep reaching Galaxia at 10.0.100.5. Windows cannot share this computer's
// internet onto the field network safely (its Internet Connection Sharing takes over the field adapter's address and
// starts a DHCP server of its own there), and the router has no VLANs of its own, so the switch keeps the venue's
// network and the field's apart and the router joins them, with its NAT between.
//
// What keeps the field safe:
//   - The internet VLAN holds only the venue's cable, the router's WAN port and ports given "The venue's internet" on
//     the Network tab, in every mode: nothing on the field is in it.
//   - Robots and driver stations are on the station VLANs, whose gateway is the field radio; nothing there leads to
//     the router. This computer never forwards between networks.
//   - This computer sends only addresses outside 10.0.0.0/8 to the router, by two half-routes (0.0.0.0/1 and
//     128.0.0.0/1) that are more specific than any default route, while 10.0.0.0/8 stays pinned to the field radio,
//     as the driver stations' networks need. Turning the internet on or off never touches the field address itself.
//   - The phones' name lookups come to this computer (dns.go), which passes them on only while the internet is on,
//     and only for the phones that may have it (Setup → Internet, and each one on the Network tab).
//
// Turning it on waits for a running match to end; turning it off never waits.

package fieldctl

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// InternetSettings is the field's way to the internet. Empty Router is none.
type InternetSettings struct {
	// The Wi-Fi router's LAN address on the field network, for example 10.0.100.9.
	Router string `yaml:"router,omitempty" json:"router"`
	// The phones and tablets on the Wi-Fi get the internet while it is on, unless the Network tab says otherwise for
	// one of them. Without it, only those the Network tab allows do.
	Wifi bool `yaml:"wifi,omitempty" json:"wifi"`
	// The internet VLAN, and the switch ports of the venue's internet cable and of the router's WAN port; 0 is the
	// default.
	Vlan       int `yaml:"vlan,omitempty" json:"vlan"`
	UplinkPort int `yaml:"uplink_port,omitempty" json:"uplinkPort"`
	RouterPort int `yaml:"router_port,omitempty" json:"routerPort"`
}

// The defaults: two ports at the end of a 24-port switch, out of the stations' and field's way.
const (
	DefaultInternetVlan       = 900
	DefaultInternetUplinkPort = 23
	DefaultInternetRouterPort = 22
)

func (settings InternetSettings) vlan() int {
	if settings.Vlan > 0 {
		return settings.Vlan
	}
	return DefaultInternetVlan
}

func (settings InternetSettings) uplinkPort() int {
	if settings.UplinkPort > 0 {
		return settings.UplinkPort
	}
	return DefaultInternetUplinkPort
}

func (settings InternetSettings) routerPort() int {
	if settings.RouterPort > 0 {
		return settings.RouterPort
	}
	return DefaultInternetRouterPort
}

// ports is the switch ports on the internet VLAN in every mode, or none when the internet is not set up.
func (settings InternetSettings) ports() []int {
	if settings.Router == "" {
		return nil
	}
	return []int{settings.routerPort(), settings.uplinkPort()}
}

// DefaultInternetRouter is the address the setup steps give the Wi-Fi router.
const DefaultInternetRouter = "10.0.100.9"

// Addresses that tell the routes apart: one on a driver station's network (team 1234), which must reach the field
// radio, and one on the internet.
const (
	internetTeamProbe   = "10.12.34.5"
	internetPublicProbe = "1.1.1.1"
	internetTestName    = "www.msftconnecttest.com"
	internetTestUrl     = "http://www.msftconnecttest.com/connecttest.txt"
	internetTestText    = "Microsoft Connect Test"
	internetSecureUrl   = "https://www.gstatic.com/generate_204"
)

// InternetRouting is what turning the internet on changes on this computer.
type InternetRouting struct {
	// The field adapter, its gateway (the field radio, which routes the stations' networks) and the Wi-Fi router.
	Adapter string
	Gateway string
	Router  string
	// Let the Wi-Fi's phones ask this computer for names.
	Wifi bool
}

// fieldAddressing is this computer's address on the field network, its mask and its gateway, from the first mode that
// gives it a static address, FMS mode first.
func (profile *Profile) fieldAddressing() (ip, mask, gateway string) {
	ids := append([]string{"fms"}, profile.ModeIds()...)
	for _, id := range ids {
		if mode := profile.Modes[id]; mode != nil && mode.Address.Kind == "static" && mode.Address.Ip != "" {
			return mode.Address.Ip, mode.Address.Mask, mode.Address.Gateway
		}
	}
	return "", "", ""
}

// fieldNetwork is the field network as a subnet, or nil when this computer has no static field address.
func (profile *Profile) fieldNetwork() *net.IPNet {
	ip, mask, _ := profile.fieldAddressing()
	parsed, parsedMask := net.ParseIP(ip).To4(), net.ParseIP(mask).To4()
	if parsed == nil || parsedMask == nil {
		return nil
	}
	return &net.IPNet{IP: parsed.Mask(net.IPMask(parsedMask)), Mask: net.IPMask(parsedMask)}
}

// validateInternet says what is wrong with the internet settings, for Setup.
func (profile *Profile) validateInternet() []string {
	router := profile.Internet.Router
	if router == "" {
		return nil
	}
	parsed := net.ParseIP(router).To4()
	if parsed == nil {
		return []string{fmt.Sprintf("internet: the Wi-Fi router's address %q is not an IPv4 address", router)}
	}
	ip, _, gateway := profile.fieldAddressing()
	network := profile.fieldNetwork()
	switch {
	case network == nil:
		return []string{"internet: this computer needs a static field address in FMS mode first"}
	case !network.Contains(parsed):
		return []string{fmt.Sprintf("internet: the Wi-Fi router's address %s is not on the field network %s, so "+
			"the phones could not reach Galaxia through it", router, network)}
	case router == ip:
		return []string{fmt.Sprintf("internet: %s is this computer's own address", router)}
	case router == gateway:
		return []string{fmt.Sprintf("internet: %s is the field radio, which the driver stations' networks need", router)}
	case parsed[3] == 0 || parsed[3] == 255:
		return []string{fmt.Sprintf("internet: %s is not an address a router can have", router)}
	}
	var problems []string
	vlan := profile.Internet.vlan()
	if vlan < 2 || vlan > 4094 {
		problems = append(problems, fmt.Sprintf("internet: VLAN %d is out of range (2 to 4094)", vlan))
	}
	if vlan == profile.Network.isolatedVlan() {
		problems = append(problems, fmt.Sprintf("internet: VLAN %d is the isolated ports' VLAN", vlan))
	}
	for id, mode := range profile.Modes {
		for role, vlans := range mode.Switch.Ports {
			if vlans.Untagged == vlan || containsInt(vlans.Tagged, vlan) {
				problems = append(problems, fmt.Sprintf("internet: VLAN %d is used by port %s in mode %s: choose "+
					"a VLAN nothing on the field uses", vlan, role, id))
			}
		}
	}
	uplink, wan := profile.Internet.uplinkPort(), profile.Internet.routerPort()
	if uplink == wan {
		problems = append(problems, "internet: the venue's cable and the router's WAN port need two ports")
	}
	rules := profile.NetworkRules()
	for _, port := range []int{uplink, wan} {
		if port < 1 || port > 512 {
			problems = append(problems, fmt.Sprintf("internet: port %d is not a port number", port))
		}
		if role := profile.roleOfPort(port); role != "" {
			problems = append(problems, fmt.Sprintf("internet: port %d is the %s port", port, role))
		}
		if rule := rules.Ports[port]; rule != nil && rule.Network != NetworkLeave {
			problems = append(problems, fmt.Sprintf("internet: port %d has a rule on the Network tab: remove it "+
				"first", port))
		}
	}
	sort.Strings(problems)
	return problems
}

// InternetRouting is what the profile turns on.
func (profile *Profile) internetRouting() InternetRouting {
	_, _, gateway := profile.fieldAddressing()
	return InternetRouting{Adapter: profile.Adapter, Gateway: gateway, Router: profile.Internet.Router,
		Wifi: profile.Internet.Wifi}
}

// internetSwitchSteps is the switch's part of the setup: the internet VLAN on the two ports, before any cable.
func internetSwitchSteps(profile *Profile) []string {
	settings := profile.Internet
	vlan, uplink, wan := settings.vlan(), settings.uplinkPort(), settings.routerPort()
	pair := PortList([]int{min(uplink, wan), max(uplink, wan)})
	switch profile.Switch.Driver {
	case "hp1700":
		address := nonEmpty(profile.Switch.Address, "the switch's address")
		return []string{
			fmt.Sprintf("The switch, before any cable: “Set up the switch” in the internet's guide has the app put "+
				"ports %s in VLAN %d alone, through the switch's page. By hand, should its page refuse: open "+
				"http://%s/ on this computer and log in.", pair, vlan, address),
			fmt.Sprintf("VLANs → VLAN Setup: Add VLAN %d (name INTERNET, if the page asks for one), tick ports %s. "+
				"Apply.", vlan, pair),
			fmt.Sprintf("VLANs → VLAN Port Config: PVID %d on ports %s. Packet Type All and VLAN Aware. Apply.", vlan,
				pair),
			fmt.Sprintf("VLANs → VLAN Setup: Modify VLAN 1 (FIELD): untick ports %s. Apply. If they are in any "+
				"other VLAN, untick them there too: they are in VLAN %d alone.", pair, vlan)}
	case "procurve":
		return []string{fmt.Sprintf("The switch, before any cable: the app puts ports %s in VLAN %d alone with each "+
			"mode change, and with “Set up the switch” in the internet's guide (vlan %d untagged %s).", pair, vlan,
			vlan, pair)}
	}
	return []string{fmt.Sprintf("The switch, before any cable: make VLAN %d, with ports %s untagged in it and in no "+
		"other VLAN.", vlan, pair)}
}

// routerName is what the steps call the field devices' Wi-Fi router.
func routerName(profile *Profile) string {
	return nonEmpty(profile.DevicesAccessPoint, "the field devices' Wi-Fi router")
}

// internetVenueCableSteps and internetRouterCableSteps are the two cables.
func internetVenueCableSteps(profile *Profile) []string {
	uplink := profile.Internet.uplinkPort()
	return []string{
		fmt.Sprintf("Plug the school's internet cable (from its wall socket) into switch port %d, and nowhere else: "+
			"any other port would join the school's network to the field's.", uplink),
		"No light on the port: try another cable, then another wall socket. Many school sockets are not connected " +
			"until their IT turns them on."}
}

func internetRouterCableSteps(profile *Profile) []string {
	devicesPort := "the switch port it is on now"
	if port := profile.Switch.Ports["devices"]; port > 0 {
		devicesPort = fmt.Sprintf("switch port %d, as now", port)
	}
	return []string{fmt.Sprintf("%s's WAN port (the blue one, marked Internet) into switch port %d. One of its LAN "+
		"ports stays cabled to %s: the router has two cables to the switch.", capitalize(routerName(profile)),
		profile.Internet.routerPort(), devicesPort)}
}

// internetRouterSteps is the Wi-Fi router's own pages, written for TP-Link's Archer routers (C54, C80).
func internetRouterSteps(profile *Profile) []string {
	router := nonEmpty(profile.Internet.Router, DefaultInternetRouter)
	ip, mask, _ := profile.fieldAddressing()
	ip, mask = nonEmpty(ip, "10.0.100.5"), nonEmpty(mask, "255.255.255.0")
	return []string{
		fmt.Sprintf("On a phone or laptop on the galaxia-devices Wi-Fi, open the router's page: http://%s/ if it has "+
			"that address already, or http://tplinkwifi.net, and log in with its password.", router),
		"Advanced → Operation Mode (under Advanced → System on some Archers): choose Wireless Router, not Access " +
			"Point. Save. It restarts, and may go back to its factory address (http://tplinkwifi.net finds it).",
		"Advanced → Network → Internet: Dynamic IP, so the school's network gives it an address. Save. The page " +
			"shows an address there once the school's internet reaches it.",
		fmt.Sprintf("Advanced → Network → LAN: IP address %s, subnet mask %s. Save. The page moves to http://%s/.",
			router, mask, router),
		fmt.Sprintf("Advanced → Network → DHCP Server: on, addresses 10.0.100.100 to 10.0.100.199, Default Gateway "+
			"%s (the router itself), Primary DNS %s (this computer, which passes the phones' lookups on only while "+
			"the internet is on, and only for those allowed), Secondary DNS empty: a second DNS server would let "+
			"phones around the switch. Save.", router, ip),
		"Wireless: keep the network name galaxia-devices and its password, so field devices and phones join as " +
			"before. Then turn each phone's Wi-Fi off and on, so it takes the new settings."}
}

// InternetSteps is how to set the internet up, by hand, in order: the switch's VLAN, the cables, the Wi-Fi router's
// pages, and this app. The addresses and ports come from the profile, so the steps match the field. The internet's
// guide (InternetGuide) shows the same steps beside what it finds, one stage at a time.
func InternetSteps(profile *Profile) []string {
	settings := profile.Internet
	router := nonEmpty(settings.Router, DefaultInternetRouter)
	_, _, gateway := profile.fieldAddressing()
	vlan, uplink, wan := settings.vlan(), settings.uplinkPort(), settings.routerPort()
	gatewayText := "this computer's field gateway"
	if gateway != "" {
		gatewayText = "the field radio (" + gateway + ")"
	}
	pair := PortList([]int{min(uplink, wan), max(uplink, wan)})
	var steps []string
	if settings.Router == "" {
		steps = append(steps, fmt.Sprintf("On Setup → Internet: enter %s as the Wi-Fi router and Save first, so "+
			"that every mode change keeps ports %s on the internet VLAN.", router, pair))
	}
	steps = append(steps, internetSwitchSteps(profile)...)
	steps = append(steps, "Cables: "+internetVenueCableSteps(profile)[0]+" "+internetRouterCableSteps(profile)[0])
	steps = append(steps, internetRouterSteps(profile)...)
	steps = append(steps,
		fmt.Sprintf("Driver stations need nothing: their networks lead to %s, never to the router. In normal mode "+
			"every station port is on the field network, so give a driver station a static address there "+
			"(10.TE.AM.5) rather than DHCP.", gatewayText),
		fmt.Sprintf("Other things: on the Network tab, a port set to “The venue's internet” joins VLAN %d (the "+
			"internet, and nothing on the field), and each phone or tablet can be allowed or kept off the internet. "+
			"A school socket that lets one device on may shut when it sees a second one this way.", vlan),
		fmt.Sprintf("Here: Setup → Internet, the router %s and the ports, Save, then Test the internet. Turn it on "+
			"and off from the Internet tile on the Field tab.", router))
	return steps
}

// Hardware: the real computer.

// SetInternet turns this computer's internet through the Wi-Fi router on or off, with netsh, which needs an
// administrator, as setting the field address does.
func (real *RealHardware) SetInternet(ctx context.Context, routing InternetRouting, on bool) error {
	if routing.Router == "" {
		return errors.New("no Wi-Fi router is set up for the internet")
	}
	switch runtime.GOOS {
	case "windows":
		return setInternetWindows(ctx, runQuiet, internetHalves, routing, on)
	case "linux":
		return setInternetLinux(ctx, routing, on)
	}
	return fmt.Errorf("turning the internet on is only done on Windows; set the routes by hand here")
}

func runQuiet(ctx context.Context, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	hideWindow(command)
	output, err := command.CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

// internetHalves are the two halves of the internet: together more specific than any default route.
var internetHalves = []string{"0.0.0.0/1", "128.0.0.0/1"}

// runCommand runs a program and gives back what it said, as runQuiet does.
type runCommand func(ctx context.Context, name string, args ...string) (string, error)

// setInternetWindows may find any part of it done already: Windows keeps the name server across restarts, and the
// routes outlive the app. So turning it on twice is no error, whatever language Windows says "already there" in.
func setInternetWindows(ctx context.Context, run runCommand, halves []string, routing InternetRouting, on bool) error {
	adapter := "interface=" + routing.Adapter
	deleteDns := func() {
		_, _ = run(ctx, "netsh", "interface", "ipv4", "delete", "dnsservers", "name="+routing.Adapter,
			"address="+routing.Router, "validate=no")
	}
	if !on {
		// Each may be gone already; what is left is read back by the caller.
		for _, half := range halves {
			_, _ = run(ctx, "netsh", "interface", "ipv4", "delete", "route", "prefix="+half, adapter,
				"nexthop="+routing.Router, "store=active")
		}
		deleteDns()
		return nil
	}
	problem := func(output string, args []string) error {
		if !elevated() || strings.Contains(strings.ToLower(output), "elevation") ||
			strings.Contains(output, "administrator") {
			return errors.New("Windows wants an administrator for this: start the field app with \"Run as " +
				"administrator\"")
		}
		return fmt.Errorf("netsh %s: %s", strings.Join(args, " "), output)
	}
	addRoute := func(args ...string) error {
		add := append([]string{"interface", "ipv4", "add", "route"}, args...)
		output, err := run(ctx, "netsh", add...)
		if err == nil || strings.Contains(strings.ToLower(output), "already exists") {
			return nil
		}
		// "set" only works on a route that is there.
		if _, err = run(ctx, "netsh", append([]string{"interface", "ipv4", "set", "route"}, args...)...); err == nil {
			return nil
		}
		return problem(output, add)
	}
	// The driver stations' networks first, so that no moment sends them anywhere but the field radio. Kept across
	// restarts: it says only what the field's gateway says already.
	if routing.Gateway != "" {
		if err := addRoute("prefix=10.0.0.0/8", adapter, "nexthop="+routing.Gateway, "metric=1",
			"store=persistent"); err != nil {
			return err
		}
	}
	// The internet only until the computer restarts, which leaves it off.
	for _, half := range halves {
		if err := addRoute("prefix="+half, adapter, "nexthop="+routing.Router, "metric=1",
			"store=active"); err != nil {
			return err
		}
	}
	// Taken off the list first: Windows refuses a name server that is on it already, and it has to be the first one.
	deleteDns()
	dns := []string{"interface", "ipv4", "add", "dnsservers", "name=" + routing.Adapter, "address=" + routing.Router,
		"index=1", "validate=no"}
	if output, err := run(ctx, "netsh", dns...); err != nil &&
		!strings.Contains(strings.ToLower(output), "already in the list") {
		return problem(output, dns)
	}
	if routing.Wifi {
		return openDnsFirewall(ctx)
	}
	return nil
}

func setInternetLinux(ctx context.Context, routing InternetRouting, on bool) error {
	verb := "replace"
	if !on {
		verb = "del"
	}
	if on && routing.Gateway != "" {
		if output, err := runQuiet(ctx, "ip", "route", "replace", "10.0.0.0/8", "via", routing.Gateway); err != nil {
			return fmt.Errorf("ip route: %s", output)
		}
	}
	for _, half := range internetHalves {
		if output, err := runQuiet(ctx, "ip", "route", verb, half, "via", routing.Router); err != nil && on {
			return fmt.Errorf("ip route: %s", output)
		}
	}
	return nil
}

var nextHopPattern = regexp.MustCompile(`\bvia (\S+)`)

// RouteNextHop says where this computer sends a packet for ip: the gateway's address, or "" when it is on a network
// of its own.
func (real *RealHardware) RouteNextHop(ctx context.Context, ip string) (string, error) {
	switch runtime.GOOS {
	case "windows":
		output, err := runQuiet(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"(Find-NetRoute -RemoteIPAddress '"+ip+"' | Where-Object { $_.NextHop } | Select-Object -First 1).NextHop")
		if err != nil {
			return "", fmt.Errorf("Windows did not say how it reaches %s: %s", ip, output)
		}
		if hop := strings.TrimSpace(output); hop != "0.0.0.0" {
			return hop, nil
		}
		return "", nil
	case "linux":
		output, err := runQuiet(ctx, "ip", "route", "get", ip)
		if err != nil {
			return "", fmt.Errorf("ip route get %s: %s", ip, output)
		}
		if match := nextHopPattern.FindStringSubmatch(output); match != nil {
			return match[1], nil
		}
		return "", nil
	}
	return "", fmt.Errorf("cannot read the routes on %s", runtime.GOOS)
}

func (real *RealHardware) AskDns(ctx context.Context, server, name string) (int, error) {
	return AskDns(ctx, server, name)
}

// FetchText reads the start of a web page.
func (real *RealHardware) FetchText(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
	switch {
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return "", &PortalError{Location: response.Header.Get("Location")}
	case response.StatusCode == http.StatusNoContent:
		return "", nil
	case response.StatusCode != http.StatusOK:
		return string(body), fmt.Errorf("the page answered %s", response.Status)
	}
	return string(body), nil
}

// PortalError is a web page that did not come: the network sent the browser to a page of its own first, as a
// school's or hotel's login page does.
type PortalError struct {
	Location string
}

func (portal *PortalError) Error() string {
	return "the network sends the browser to its own page first (" + nonEmpty(portal.Location, "a login page") + ")"
}

var (
	hopLinePattern    = regexp.MustCompile(`^\s*\d+\s`)
	hopAddressPattern = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
)

// RouteHops asks the system's traceroute for the first routers on the way to ip.
func (real *RealHardware) RouteHops(ctx context.Context, ip string, hops int) []string {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var output string
	switch runtime.GOOS {
	case "windows":
		output, _ = runQuiet(ctx, "tracert", "-d", "-h", fmt.Sprint(hops), "-w", "500", ip)
	case "linux":
		output, _ = runQuiet(ctx, "traceroute", "-n", "-q", "1", "-w", "1", "-m", fmt.Sprint(hops), ip)
	}
	return parseRouteHops(output)
}

// parseRouteHops reads tracert's or traceroute's lines: a hop number, then times and the router's address, or
// stars when it did not answer.
func parseRouteHops(output string) []string {
	var found []string
	for _, line := range strings.Split(output, "\n") {
		if !hopLinePattern.MatchString(line) {
			continue
		}
		addresses := hopAddressPattern.FindAllString(line, -1)
		if len(addresses) == 0 {
			found = append(found, "")
		} else {
			found = append(found, addresses[len(addresses)-1])
		}
	}
	return found
}

// The controller.

// InternetView is what the Field tab shows.
type InternetView struct {
	// Set up on Setup.
	Configured bool   `json:"configured"`
	Router     string `json:"router"`
	Wifi       bool   `json:"wifi"`
	On         bool   `json:"on"`
	// Why turning it on would wait.
	Blocker string       `json:"blocker,omitempty"`
	Error   string       `json:"error,omitempty"`
	Dns     DnsRelayView `json:"dns"`
}

func (controller *Controller) internetPath() string {
	return controller.statePath + ".internet"
}

// startInternet puts back what the internet was when the app last closed, and keeps the phones' name lookups
// answered.
func (controller *Controller) startInternet(ctx context.Context) {
	controller.configureDns()
	if !controller.Simulated {
		go controller.dns.Run(ctx)
	}
	data, _ := os.ReadFile(controller.internetPath())
	wanted := strings.TrimSpace(string(data)) == "on"
	if !wanted || controller.Profile.Internet.Router == "" {
		return
	}
	// A computer that restarted lost the routes: put them back, unless a match is running.
	if controller.liveMatchRunning() {
		controller.setInternetState(false, "The internet was on when the app closed. A match is running: turn it on "+
			"again once the match ends.")
		return
	}
	routing := controller.Profile.internetRouting()
	if err := controller.Hardware.SetInternet(ctx, routing, true); err != nil {
		// As in SetInternet: what got through is taken back, so that "off" is true.
		_ = controller.Hardware.SetInternet(ctx, routing, false)
		controller.setInternetState(false, "The internet was on when the app closed, and could not be turned on "+
			"again: "+err.Error())
		return
	}
	controller.setInternetState(true, "")
}

// ipMacCache is the MAC address of each address on the field network, from this computer's ARP table, for the
// phones' internet rules, which the Network tab keeps by MAC address.
type ipMacCache struct {
	mutex sync.Mutex
	macs  map[string]string
	read  time.Time
}

func (controller *Controller) macOf(ip string) string {
	cache := &controller.ipMacs
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if mac, ok := cache.macs[ip]; ok && time.Since(cache.read) < time.Minute {
		return mac
	}
	if time.Since(cache.read) < 3*time.Second {
		return cache.macs[ip]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	neighbors, _ := controller.Hardware.Neighbors(ctx)
	cache.macs, cache.read = map[string]string{}, time.Now()
	for _, neighbor := range neighbors {
		cache.macs[neighbor.Ip] = neighbor.Mac
	}
	return cache.macs[ip]
}

// InternetAllowed says whether a phone or tablet on the field network may have the internet while it is on: as
// Setup → Internet says for the Wi-Fi, unless the Wi-Fi's port or the device itself has a rule on the Network tab.
func (controller *Controller) InternetAllowed(ip net.IP) bool {
	profile := controller.Profile
	if own, _, _ := profile.fieldAddressing(); ip.String() == own {
		// This computer's own lookups, the check's among them.
		return true
	}
	allowed := profile.Internet.Wifi
	rules := profile.NetworkRules()
	if port := profile.Switch.Ports["devices"]; port > 0 {
		if rule := rules.Ports[port]; rule != nil && rule.Internet != "" {
			allowed = rule.Internet == "allow"
		}
	}
	if mac := controller.macOf(ip.String()); mac != "" {
		if rule := rules.Devices[mac]; rule != nil && rule.Internet != "" {
			allowed = rule.Internet == "allow"
		}
	}
	return allowed
}

// configureDns answers the phones' name lookups whenever the internet is set up, passing them on while it is on.
func (controller *Controller) configureDns() {
	profile := controller.Profile
	ip, _, _ := profile.fieldAddressing()
	controller.mutex.Lock()
	on := controller.internetOn
	controller.mutex.Unlock()
	if profile.Internet.Router == "" && !profile.AccessSettings().On {
		ip = ""
	}
	controller.dns.SetLocal(controller.localName, controller.Access.mustChoose)
	controller.dns.SetAllow(controller.InternetAllowed)
	controller.dns.Configure(ip, profile.fieldNetwork(), profile.Internet.Router, on)
}

func (controller *Controller) setInternetState(on bool, problem string) {
	controller.mutex.Lock()
	controller.internetOn, controller.internetError = on, problem
	controller.mutex.Unlock()
	controller.configureDns()
	view := controller.internetView()
	controller.update(func(state *FieldState) { state.Internet = view })
}

// internetView is the Field tab's internet tile. The caller does not hold the mutex.
func (controller *Controller) internetView() InternetView {
	profile := controller.Profile
	view := InternetView{Configured: profile.Internet.Router != "", Router: profile.Internet.Router,
		Wifi: profile.Internet.Wifi, Dns: controller.dns.View()}
	if controller.Simulated && view.Configured {
		ip, _, _ := profile.fieldAddressing()
		view.Dns.Listening, view.Dns.Address, view.Dns.Clients = true, ip, 3
	}
	controller.mutex.Lock()
	view.On, view.Error = controller.internetOn, controller.internetError
	if controller.matchRunning {
		view.Blocker = "A match is running: the internet can be turned on once it ends."
	}
	controller.mutex.Unlock()
	return view
}

// SetInternet turns the internet on or off. On waits for a running match to end; off is always allowed, since it
// only takes away the routes to the Wi-Fi router.
func (controller *Controller) SetInternet(ctx context.Context, on bool) error {
	routing := controller.Profile.internetRouting()
	if routing.Router == "" {
		return errors.New("the internet is not set up: enter the Wi-Fi router's address on Setup → Internet")
	}
	if on && controller.liveMatchRunning() {
		return errors.New("a match is running in Galaxia: turn the internet on once it ends")
	}
	if on && routing.Adapter == "" {
		return errors.New("choose this computer's network adapter to the field on Setup first")
	}
	err := controller.Hardware.SetInternet(ctx, routing, on)
	if err != nil && on {
		// Whatever got through is taken back, so that the field is as it was.
		_ = controller.Hardware.SetInternet(ctx, routing, false)
		controller.setInternetState(false, err.Error())
		return err
	}
	state := "off"
	if on {
		state = "on"
	}
	_ = os.WriteFile(controller.internetPath(), []byte(state+"\n"), 0o644)
	controller.setInternetState(on, "")
	return nil
}

// CheckWait is a line of the internet's guide whose turn has not come: an earlier line has to be right first.
const CheckWait = "wait"

// The fixes the internet's guide offers.
const (
	InternetFixDefaults = "defaults"
	InternetFixSwitch   = "switch"
	InternetFixOn       = "on"
)

// InternetGuide is the internet's setup as the app finds it, in the order it is done: each line says what it sees,
// and the first one that is not right says what to do. Note is what the school's IT may want to know.
type InternetGuide struct {
	Checks []*Check `json:"checks"`
	Note   string   `json:"note"`
	// The Wi-Fi router's WAN port's MAC address, as the switch heard it; "" until it has.
	RouterMac string `json:"routerMac,omitempty"`
}

// internetFacts is what the switch says about the internet's two ports.
type internetFacts struct {
	// Whether the switch's ports could be read, and then each cable's link and what the switch hears on it.
	read       bool
	venueUp    bool
	routerUp   bool
	venueSpeed string
	venueMacs  int
	routerMac  string
}

// UseDefaultInternet sets the internet up the usual way: the Wi-Fi router at the address the steps give it, the
// two ports at the end of the switch, and the Wi-Fi's phones allowed.
func (profile *Profile) UseDefaultInternet() error {
	before := profile.Internet
	if profile.Internet.Router == "" {
		profile.Internet.Router, profile.Internet.Wifi = DefaultInternetRouter, true
	}
	if problems := profile.validateInternet(); len(problems) > 0 {
		profile.Internet = before
		return errors.New(capitalize(strings.TrimPrefix(problems[0], "internet: ")) + ". Choose the address and " +
			"the ports on Setup → Internet")
	}
	return nil
}

// InternetFix does what a line of the guide offers: setting the switch's ports, or turning the internet on.
func (controller *Controller) InternetFix(ctx context.Context, fix string) error {
	switch fix {
	case InternetFixSwitch:
		return controller.ApplyNetwork("The internet's ports, from the internet's guide.")
	case InternetFixOn:
		return controller.SetInternet(ctx, true)
	}
	return fmt.Errorf("no fix called %q", fix)
}

// InternetNote is a few lines for the school's IT: what will be plugged into their socket and what it needs.
func InternetNote(profile *Profile, routerMac string) string {
	mac := "on the label under the router (the switch has not heard it yet)"
	if routerMac != "" {
		mac = strings.ToUpper(routerMac)
	}
	return fmt.Sprintf("We would like to plug one device into the network socket at our robotics practice field: a "+
		"Wi-Fi router (%s). Its MAC address is %s. It asks for an address by DHCP and needs ordinary internet "+
		"access (web and DNS). Everything of ours stays behind it on a private network of its own, so your network "+
		"sees this one device only, and nothing of ours hands out addresses on your network. If your network wants "+
		"devices registered, a login, or a fixed address, please register this MAC address, or tell us the address, "+
		"mask, gateway and DNS servers to enter.", routerName(profile), mac)
}

// InternetCheck is the guide's lines alone.
func (controller *Controller) InternetCheck(ctx context.Context) []*Check {
	return controller.InternetGuide(ctx).Checks
}

// InternetGuide tests the internet's setup, one line each and in the order it is set up: the settings, the switch's
// VLAN, the two cables, the Wi-Fi router, the school's internet through it, this computer, the phones, and that the
// driver stations' networks and the field are as they were. It changes nothing.
func (controller *Controller) InternetGuide(ctx context.Context) *InternetGuide {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	profile := controller.Profile
	hardware := controller.Hardware
	routing := profile.internetRouting()
	view := controller.internetView()
	ip, _, gateway := profile.fieldAddressing()
	guide := &InternetGuide{}
	add := func(id, title, state, detail string) *Check {
		check := &Check{Id: id, Title: title, State: state, Detail: detail}
		guide.Checks = append(guide.Checks, check)
		return check
	}

	if problems := profile.validateInternet(); routing.Router == "" || len(problems) > 0 {
		setup := add("internet-setup", "This app's settings", CheckFail, "")
		if len(problems) > 0 {
			setup.Detail = capitalize(strings.TrimPrefix(problems[0], "internet: ")) + ". Change it on Setup → Internet."
		} else {
			settings := profile.Internet
			setup.Detail = fmt.Sprintf("Not set up yet. The usual setup: the school's cable on switch port %d, %s's "+
				"WAN port on switch port %d, and the router at %s. Other ports or another address: Setup → Internet.",
				settings.uplinkPort(), routerName(profile), settings.routerPort(), DefaultInternetRouter)
			setup.Fix, setup.FixLabel = InternetFixDefaults, "Use the usual setup"
		}
		guide.Note = InternetNote(profile, "")
		return guide
	}
	settings := profile.Internet
	add("internet-setup", "This app's settings", CheckOk, fmt.Sprintf("Wi-Fi router at %s on the field network, its "+
		"WAN on port %d and the school's cable on port %d, in VLAN %d; %s.", routing.Router, settings.routerPort(),
		settings.uplinkPort(), settings.vlan(), map[bool]string{
			true:  "phones and tablets on the Wi-Fi get the internet unless the Network tab keeps one off",
			false: "phones and tablets get it only where the Network tab allows it"}[routing.Wifi]))
	switchChecks, facts := controller.checkInternetSwitch(ctx)
	guide.Checks = append(guide.Checks, switchChecks...)
	guide.RouterMac = facts.routerMac
	guide.Note = InternetNote(profile, facts.routerMac)
	// Later lines wait for the cables: without them they could only repeat that nothing answers.
	cabled := !facts.read || (facts.venueUp && facts.routerUp)
	wait := func(id, title, after string) {
		add(id, title, CheckWait, "Comes once "+after+".")
	}

	reached := hardware.Answers(ctx, net.JoinHostPort(routing.Router, "80"))
	router := add("internet-router", "Wi-Fi router's address", CheckOk, "")
	if reached {
		router.Detail = fmt.Sprintf("%s answers at %s.", capitalize(routerName(profile)), routing.Router)
	} else {
		router.State = CheckFail
		router.Detail = fmt.Sprintf("Nothing answers at %s: the router does not have that address yet, or its LAN "+
			"cable to the switch is out.", routing.Router)
		router.Steps = append(internetRouterSteps(profile), fmt.Sprintf("If it answered at %s until the school's "+
			"cable went in: the school's network uses the field's own addresses, and the router moved its own out "+
			"of the way. Say so in the thread: the field's addresses then need changing.", routing.Router))
	}

	routerInternet := false
	switch {
	case !reached:
		wait("internet-lookups", "School's internet at the router", "the router answers")
	case !cabled:
		wait("internet-lookups", "School's internet at the router", "both cables are linked")
	default:
		lookups := add("internet-lookups", "School's internet at the router", CheckOk, "")
		answers, err := hardware.AskDns(ctx, routing.Router, internetTestName)
		if err == nil && answers > 0 {
			routerInternet = true
			lookups.Detail = "The router looks names up on the internet: it is in router mode and the school's " +
				"network lets it through."
			break
		}
		why := "it gave no address"
		if err != nil {
			why = err.Error()
		}
		lookups.State = CheckFail
		lookups.Detail = fmt.Sprintf("The router answers, but does not reach the internet (%s).", why)
		lookups.Link, lookups.LinkLabel = "http://"+routing.Router+"/", "Open the router's page"
		lookups.Steps = []string{
			fmt.Sprintf("Open the router's page (http://%s/) and look at its Internet status.", routing.Router),
			"If it is in Access Point mode: change it to Wireless Router (Advanced → Operation Mode), then set " +
				"its LAN address and DHCP server again, as the step above lists: the change resets them.",
		}
		heard := "The switch cannot say whether the school's side is alive."
		if facts.read && facts.venueMacs == 0 {
			heard = "The switch hears nothing from the school's side of the cable, so that wall socket looks " +
				"closed or dead: try another socket, or ask the school's IT to open it."
		} else if facts.read {
			heard = fmt.Sprintf("The switch hears %d device(s) on the school's side, so the school's network is "+
				"there but does not let the router on: it most likely wants the router registered. Send the "+
				"school's IT the note below (it has the router's MAC address).", facts.venueMacs)
		}
		lookups.Steps = append(lookups.Steps,
			"If its Internet address is 0.0.0.0: the school's network gives it none. "+heard,
			"If the school gave a fixed address: Advanced → Network → Internet, choose Static IP and enter the "+
				"address, mask, gateway and DNS servers they gave.",
			"If it has an address and still no internet: the school's network wants a login. Join a phone to "+
				"galaxia-devices and open any page: the login page that comes up covers everything behind the router.")
	}

	computer := &Check{Id: "internet-computer", Title: "This computer's internet", State: CheckOk}
	switch {
	case !routerInternet:
		wait("internet-computer", "This computer's internet", "the router reaches the internet")
	case !view.On:
		guide.Checks = append(guide.Checks, computer)
		computer.State = CheckWarn
		computer.Detail = "Off. Turn it on to test the internet from this computer; the Internet tile on the Field " +
			"tab turns it on and off afterwards."
		if view.Blocker == "" {
			computer.Fix, computer.FixLabel = InternetFixOn, "Turn the internet on"
		} else {
			computer.Detail += " " + view.Blocker
		}
	default:
		guide.Checks = append(guide.Checks, computer)
		controller.checkComputerInternet(ctx, computer)
	}

	if !reached {
		wait("internet-phones", "Phones and tablets on the Wi-Fi", "the router answers")
	} else {
		phones := add("internet-phones", "Phones and tablets on the Wi-Fi", CheckOk, "")
		_, relayErr := hardware.AskDns(ctx, ip, internetTestName)
		switch {
		case !view.Dns.Listening:
			phones.State = CheckFail
			phones.Detail = nonEmpty(capitalize(view.Dns.Error), "This computer is not answering name lookups yet") +
				". Another program may hold port 53 (Windows' Internet Connection Sharing does: turn it off)."
		case view.On && relayErr != nil && routerInternet:
			phones.State = CheckFail
			phones.Detail = fmt.Sprintf("This computer did not pass a lookup on to the router: %v.", relayErr)
		case !view.On && !errors.Is(relayErr, ErrDnsRefused):
			phones.State = CheckWarn
			phones.Detail = fmt.Sprintf("The internet is off, but a lookup was not refused (%v).", relayErr)
		case view.Dns.Clients == 0:
			phones.State = CheckWarn
			phones.Detail = fmt.Sprintf("No phone or tablet has asked this computer for a name in the last 10 " +
				"minutes, so the app cannot tell yet whether the router hands this computer out as their DNS " +
				"server. Until it does, phones get the internet whenever the router has it, whatever this app says.")
			phones.Steps = []string{
				fmt.Sprintf("On the router's page: Advanced → Network → DHCP Server, Primary DNS %s, Secondary DNS "+
					"empty. Save.", ip),
				"Turn a phone's Wi-Fi off and on, open any page on it, and look here again.",
				"Some Archer C80 firmware forgets this setting when the router restarts: if this line comes back " +
					"after a power cut, set it again, and update the router's firmware (Advanced → System → " +
					"Firmware Update)."}
		default:
			state := "refused while the internet is off"
			if view.On {
				state = "passed on to the router for those allowed"
			}
			phones.Detail = fmt.Sprintf("%d phone(s) or tablet(s) asked this computer for names in the last 10 "+
				"minutes, so the router hands it out; their lookups are %s.", view.Dns.Clients, state)
		}
	}

	// The driver stations' networks must reach the field radio, whatever the internet does.
	stations := add("internet-stations", "Driver stations' networks", CheckOk, "")
	if gateway == "" {
		stations.State = CheckWarn
		stations.Detail = "This computer has no field gateway, so the app cannot pin the stations' networks to it."
	} else if hop, err := hardware.RouteNextHop(ctx, internetTeamProbe); err != nil {
		stations.State, stations.Detail = CheckWarn, capitalize(err.Error())
	} else if hop == gateway {
		stations.Detail = fmt.Sprintf("10.x.x.x goes to the field radio (%s), as matches need. Robots and driver "+
			"stations never reach the Wi-Fi router.", gateway)
	} else {
		stations.State = CheckFail
		stations.Detail = fmt.Sprintf("This computer sends the stations' networks to %s, not the field radio (%s). "+
			"Turn the internet off and on again: it pins 10.0.0.0/8 to the radio.", nonEmpty(hop, "its own network"),
			gateway)
	}

	field := add("internet-field", "Field network", CheckOk, "")
	state := controller.State()
	switch {
	case !state.Radio.Reachable:
		field.State = CheckWarn
		field.Detail = "The field radio does not answer. The internet does not touch it: check it on the Field tab."
	case !state.Computer.Ok:
		field.State = CheckWarn
		field.Detail = "This computer's field address is not as the mode expects. The internet does not change it."
	default:
		field.Detail = "The field radio answers and this computer keeps its field address."
	}
	return guide
}

// checkComputerInternet tests the internet from this computer while it is on: its route, a plain page (which a
// school's login page answers instead), a secure page (which a school's filter may open), and where the school's
// network is.
func (controller *Controller) checkComputerInternet(ctx context.Context, computer *Check) {
	hardware := controller.Hardware
	router := controller.Profile.Internet.Router
	hop, err := hardware.RouteNextHop(ctx, internetPublicProbe)
	if err != nil {
		computer.State, computer.Detail = CheckWarn, capitalize(err.Error())
		return
	}
	if hop != router {
		computer.State = CheckFail
		computer.Detail = fmt.Sprintf("On, but this computer sends the internet to %s, not the router. Turn it off "+
			"and on again.", nonEmpty(hop, "its own network"))
		return
	}
	text, err := hardware.FetchText(ctx, internetTestUrl)
	var portal *PortalError
	switch {
	case errors.As(err, &portal) || (err == nil && !strings.Contains(text, internetTestText)):
		computer.State = CheckFail
		computer.Detail = "On, through the router, but the school's network wants a login in a browser first."
		where := "any page (try http://neverssl.com)"
		if portal != nil && portal.Location != "" {
			where = portal.Location
			if host := portalHost(portal.Location); host == nil || !host.Equal(host.To4()) || host.To4()[0] != 10 {
				computer.Link, computer.LinkLabel = portal.Location, "Open the login page"
			}
		}
		computer.Steps = []string{
			fmt.Sprintf("Join a phone or laptop to the galaxia-devices Wi-Fi and open %s. Log in there.", where),
			"One login covers this computer and every phone: the school's network sees only the router.",
			"A login that runs out (daily, often) brings this line back: log in again the same way. To be spared " +
				"that, ask the school's IT to register the router (the note below).",
			"This computer cannot open a school page whose address starts with 10: those addresses go to the " +
				"field radio here. A phone on galaxia-devices can."}
		return
	case err != nil:
		computer.State = CheckFail
		computer.Detail = "On, through the router, but the internet did not answer: " + err.Error() + "."
		return
	}
	computer.Detail = "On: the internet answers through the Wi-Fi router."
	if hops := hardware.RouteHops(ctx, internetPublicProbe, 2); len(hops) >= 2 && hops[1] != "" {
		computer.Detail += fmt.Sprintf(" The school's network is at %s.", hops[1])
		if parsed := net.ParseIP(hops[1]).To4(); parsed != nil && parsed[0] == 10 {
			computer.Detail += " It uses 10.x addresses, as the field does: the internet is not affected, but this " +
				"computer cannot open pages inside the school's own network."
		}
	}
	if _, err = hardware.FetchText(ctx, internetSecureUrl); err != nil {
		computer.State = CheckWarn
		var expired x509.CertificateInvalidError
		var unknown x509.UnknownAuthorityError
		switch {
		case errors.As(err, &expired) && expired.Reason == x509.Expired:
			computer.Detail += " Secure sites (https) fail because this computer's clock is wrong: set its date " +
				"and time, and they work."
		case errors.As(err, &unknown):
			computer.Detail += " Secure sites (https) fail: the school's filter opens secure traffic and signs it " +
				"itself. Ask the school's IT to leave this router unfiltered, or for their certificate to install " +
				"on this computer. Until then The Blue Alliance, Nexus and streaming will not work from here."
		default:
			computer.Detail += " Plain pages work but a secure one (https) did not: " + err.Error() + ". The " +
				"school's filter may block it."
		}
	}
}

// portalHost is the address in a login page's URL, or nil when it is a name.
func portalHost(location string) net.IP {
	parsed, err := url.Parse(location)
	if err != nil {
		return nil
	}
	return net.ParseIP(parsed.Hostname())
}

// vlanReader is a switch driver that reads its VLANs (the ProCurve 1700, over SNMP).
type vlanReader interface {
	ReadVlans(ctx context.Context) (*SwitchVlans, error)
}

// checkInternetSwitch checks that the internet VLAN holds the school's cable and the router's WAN port and nothing
// of the field's, and that each cable is linked, and says what the switch hears on them.
func (controller *Controller) checkInternetSwitch(ctx context.Context) ([]*Check, internetFacts) {
	profile := controller.Profile
	settings := profile.Internet
	vlan := settings.vlan()
	uplink, wan := settings.uplinkPort(), settings.routerPort()
	ports := map[int]string{uplink: "the school's cable", wan: "the router's WAN"}
	numbers := settings.ports()
	sort.Ints(numbers)
	driver := controller.Hardware.Switch()
	var facts internetFacts
	var snapshot *SwitchSnapshot
	var snapshotErr error
	inspector, inspects := driver.(SwitchInspector)
	if inspects {
		if snapshot, snapshotErr = inspector.Inspect(ctx); snapshotErr == nil && snapshot != nil {
			facts.read = true
			for _, seen := range snapshot.Ports {
				switch seen.Port {
				case uplink:
					facts.venueUp, facts.venueSpeed, facts.venueMacs = seen.Up, seen.Speed, len(seen.Macs)
				case wan:
					facts.routerUp = seen.Up
					if len(seen.Macs) == 1 {
						facts.routerMac = seen.Macs[0].Mac
					}
				}
			}
		}
	}

	vlans := &Check{Id: "internet-vlan", Title: fmt.Sprintf("Switch ports %s kept apart (VLAN %d)", PortList(numbers),
		vlan), State: CheckOk}
	controller.mutex.Lock()
	apply := controller.network.apply
	controller.mutex.Unlock()
	vlanSet := true
	if reader, ok := driver.(vlanReader); ok {
		current, err := reader.ReadVlans(ctx)
		if err != nil {
			vlans.State, vlans.Detail = CheckWarn, "Could not read the switch's VLANs: "+err.Error()
		} else {
			var problems []string
			for _, port := range numbers {
				if pvid, known := current.Pvid[port]; known && pvid != vlan {
					problems = append(problems, fmt.Sprintf("port %d has PVID %d, not %d", port, pvid, vlan))
				}
				in := false
				for id, members := range current.Members {
					if !containsInt(members, port) {
						continue
					}
					if id == vlan {
						in = true
					} else {
						problems = append(problems, fmt.Sprintf("port %d (%s) is still in VLAN %d %s", port,
							ports[port], id, vlanName(profile, id)))
					}
				}
				if !in {
					problems = append(problems, fmt.Sprintf("port %d (%s) is not in VLAN %d", port, ports[port], vlan))
				}
			}
			for _, port := range current.Members[vlan] {
				if _, ours := ports[port]; ours {
					continue
				}
				if rule := profile.NetworkRules().Ports[port]; rule == nil || rule.Network != NetworkInternet {
					problems = append(problems, fmt.Sprintf("port %d is in VLAN %d without being set to the "+
						"internet on the Network tab", port, vlan))
				}
			}
			sort.Strings(problems)
			switch {
			case len(problems) == 0:
				vlans.Detail = fmt.Sprintf("Ports %s are in VLAN %d alone, apart from every field VLAN: the "+
					"school's network and the field's cannot reach each other.", PortList(numbers), vlan)
			case apply.Running:
				vlanSet = false
				vlans.State, vlans.Detail = CheckWarn, "The app is setting the switch now…"
			default:
				vlanSet = false
				vlans.State = CheckFail
				vlans.Detail = capitalize(strings.Join(problems, "; ")) + "."
				if facts.venueUp {
					vlans.Detail = fmt.Sprintf("Unplug the school's cable from port %d until this is set: the "+
						"school's network and the field's are joined now. ", uplink) + vlans.Detail
				}
				if apply.Error != "" {
					vlans.Detail += " The app's last try: " + apply.Error + "."
				} else if apply.Manual {
					vlans.Detail += " The app could not set them on the switch's page: do the steps by hand."
				}
				vlans.Fix, vlans.FixLabel = InternetFixSwitch, "Set up the switch"
				vlans.Steps = internetSwitchSteps(profile)
			}
		}
	} else if profile.Switch.Driver == "procurve" {
		vlans.Detail = fmt.Sprintf("The app puts ports %s in VLAN %d alone with each mode change.", PortList(numbers),
			vlan)
		vlans.Fix, vlans.FixLabel = InternetFixSwitch, "Set the switch again"
	} else {
		vlans.State = CheckWarn
		vlans.Detail = fmt.Sprintf("The app cannot read this switch: check by hand that ports %s are in VLAN %d and "+
			"no other, before the school's cable goes in.", PortList(numbers), vlan)
		vlans.Steps = internetSwitchSteps(profile)
	}
	checks := []*Check{vlans}
	if !inspects {
		return checks, facts
	}
	venue := &Check{Id: "internet-venue-cable", Title: fmt.Sprintf("School's cable in switch port %d", uplink),
		State: CheckOk}
	routerCable := &Check{Id: "internet-router-cable", Title: fmt.Sprintf("Router's WAN port in switch port %d", wan),
		State: CheckOk}
	checks = append(checks, venue, routerCable)
	switch {
	case snapshotErr != nil || !facts.read:
		detail := "Could not read the switch's ports"
		if snapshotErr != nil {
			detail += ": " + snapshotErr.Error()
		}
		venue.State, venue.Detail = CheckWarn, detail+"."
		routerCable.State, routerCable.Detail = CheckWarn, detail+"."
		return checks, facts
	case !vlanSet:
		venue.State, venue.Detail = CheckWait, "Comes once the switch's ports are set: not before."
		routerCable.State, routerCable.Detail = CheckWait, "Comes once the switch's ports are set."
		return checks, facts
	}
	if facts.venueUp {
		venue.Detail = fmt.Sprintf("Linked at %s.", nonEmpty(facts.venueSpeed, "an unknown speed"))
		if facts.venueMacs > 0 {
			venue.Detail += fmt.Sprintf(" The switch hears %d device(s) of the school's network on it.",
				facts.venueMacs)
		} else {
			venue.Detail += " The switch has heard nothing from the school's side yet."
		}
	} else {
		venue.State = CheckFail
		venue.Detail = fmt.Sprintf("No link on port %d.", uplink)
		venue.Steps = internetVenueCableSteps(profile)
	}
	if facts.routerUp {
		routerCable.Detail = "Linked."
		if facts.routerMac != "" {
			routerCable.Detail = fmt.Sprintf("Linked. The router's MAC address there is %s: the one the school's "+
				"IT would register.", strings.ToUpper(facts.routerMac))
		}
	} else {
		routerCable.State = CheckFail
		routerCable.Detail = fmt.Sprintf("No link on port %d.", wan)
		routerCable.Steps = internetRouterCableSteps(profile)
	}
	return checks, facts
}
