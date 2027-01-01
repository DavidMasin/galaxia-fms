package fieldctl

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"net"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func internetProfile(t *testing.T) (*Controller, *SimulatedHardware) {
	controller, hardware := simulatedController(t, "fms")
	controller.Profile.UseHP1700()
	controller.Profile.Internet = InternetSettings{Router: "10.0.100.9", Wifi: true}
	hardware.addresses = append(hardware.addresses, "192.168.2.5/24")
	return controller, hardware
}

func TestInternetSettingsValidate(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings InternetSettings
		problem  string
	}{
		{"none", InternetSettings{}, ""},
		{"defaults", InternetSettings{Router: "10.0.100.9"}, ""},
		{"not an address", InternetSettings{Router: "c54"}, "not an IPv4 address"},
		{"off the field", InternetSettings{Router: "192.168.0.1"}, "not on the field network"},
		{"this computer", InternetSettings{Router: "10.0.100.5"}, "this computer's own address"},
		{"the radio", InternetSettings{Router: "10.0.100.2"}, "field radio"},
		{"a field VLAN", InternetSettings{Router: "10.0.100.9", Vlan: 1}, "used by port"},
		{"a station's port", InternetSettings{Router: "10.0.100.9", UplinkPort: 3}, "the red3 port"},
		{"one port", InternetSettings{Router: "10.0.100.9", UplinkPort: 22}, "need two ports"},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := DefaultProfile()
			profile.UseHP1700()
			profile.Internet = test.settings
			problems := strings.Join(profile.validateInternet(), "; ")
			if test.problem == "" {
				assert.Empty(t, problems)
			} else {
				assert.Contains(t, problems, test.problem)
			}
		})
	}
}

func TestInternetPortsStayOnTheirVlanInEveryMode(t *testing.T) {
	profile := DefaultProfile()
	profile.UseHP1700()
	for id, mode := range profile.Modes {
		layout := profile.portLayout(mode)
		_, has := layout[23]
		assert.False(t, has, "mode %s before the internet is set up", id)
	}
	profile.Internet = InternetSettings{Router: "10.0.100.9"}
	for id, mode := range profile.Modes {
		layout := profile.portLayout(mode)
		assert.Equal(t, PortVlans{Untagged: 900}, layout[22], id)
		assert.Equal(t, PortVlans{Untagged: 900}, layout[23], id)
		// The field and the stations are where they were.
		assert.Equal(t, 1, layout[8].Untagged, id)
	}
	steps := strings.Join(HP1700Steps(profile, "fms", nil), "\n")
	assert.Contains(t, steps, "Add VLAN 900 if it is not in the list, then modify it (INTERNET): tick ports 22-23")
	assert.Contains(t, steps, "PVID 900 on ports 22-23")

	// A port with a network rule cannot take the internet's ports, and a port may be given the internet.
	assert.Error(t, profile.SetPortAccess(23, &PortAccess{Network: NetworkField}))
	assert.NoError(t, profile.SetPortAccess(15, &PortAccess{Network: NetworkInternet}))
	assert.Equal(t, PortVlans{Untagged: 900}, profile.portLayout(profile.Modes["fms"])[15])
}

func TestInternetSteps(t *testing.T) {
	profile := DefaultProfile()
	profile.UseHP1700()
	profile.Internet = InternetSettings{Router: "10.0.100.9", Wifi: true}
	steps := strings.Join(InternetSteps(profile), "\n")
	for _, want := range []string{
		"Add VLAN 900", "PVID 900 on ports 22-23", "Modify VLAN 1 (FIELD): untick ports 22-23",
		"school's internet cable (from its wall socket) into switch port 23",
		"WAN port (the blue one, marked Internet) into switch port 22",
		"cabled to switch port 9", "Wireless Router", "IP address 10.0.100.9, subnet mask 255.255.255.0",
		"Primary DNS 10.0.100.5", "Secondary DNS empty", "never to the router",
	} {
		assert.Contains(t, steps, want)
	}
	// Before it is set up, the steps say to save the router first.
	profile.Internet = InternetSettings{}
	assert.Contains(t, InternetSteps(profile)[0], "Save first")
}

func TestDnsRefusal(t *testing.T) {
	question := dnsQuestion(0x1234, "example.com")
	// An EDNS record after the question goes.
	question = append(question, 0, 0, 41, 16, 0, 0, 0, 0, 0, 0, 0)
	question[11] = 1
	answer := dnsRefusal(question)
	assert.Equal(t, []byte{0x12, 0x34}, answer[:2])
	assert.Equal(t, byte(0x81), answer[2])
	assert.Equal(t, byte(0x80|dnsRefused), answer[3])
	assert.Equal(t, []byte{0, 1, 0, 0, 0, 0, 0, 0}, answer[4:12])
	assert.Equal(t, len(dnsQuestion(0, "example.com")), len(answer))
}

// fakeDnsServer answers every question with one answer, as the Wi-Fi router in router mode does.
func fakeDnsServer(t *testing.T) string {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	assert.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	go func() {
		buffer := make([]byte, 1500)
		for {
			size, from, err := conn.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			answer := append([]byte(nil), buffer[:size]...)
			answer[2] |= 0x80
			answer[3] = 0x80
			answer[7] = 1
			_, _ = conn.WriteToUDP(answer, from)
		}
	}()
	return conn.LocalAddr().String()
}

func TestDnsRelay(t *testing.T) {
	upstream := fakeDnsServer(t)
	relay := NewDnsRelay()
	probe, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	relay.port = probe.LocalAddr().(*net.UDPAddr).Port
	probe.Close()
	_, field, _ := net.ParseCIDR("127.0.0.0/8")
	var allowed atomic.Bool
	allowed.Store(true)
	relay.SetAllow(func(net.IP) bool { return allowed.Load() })
	relay.Configure("127.0.0.1", field, upstream, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go relay.Run(ctx)
	server := (&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: relay.port}).String()
	deadline := time.Now().Add(3 * time.Second)
	for !relay.View().Listening && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.True(t, relay.View().Listening)

	// Off: refused.
	_, err := AskDns(ctx, server, "example.com")
	assert.True(t, errors.Is(err, ErrDnsRefused), "%v", err)

	// On: passed on to the router.
	relay.Configure("127.0.0.1", field, upstream, true)
	answers, err := AskDns(ctx, server, "example.com")
	assert.NoError(t, err)
	assert.Equal(t, 1, answers)

	// On, but this phone is kept off.
	allowed.Store(false)
	_, err = AskDns(ctx, server, "example.com")
	assert.True(t, errors.Is(err, ErrDnsRefused), "%v", err)

	// Not on the field network: no answer at all.
	_, other, _ := net.ParseCIDR("10.0.100.0/24")
	relay.Configure("127.0.0.1", other, upstream, true)
	short, stop := context.WithTimeout(ctx, 500*time.Millisecond)
	defer stop()
	_, err = AskDns(short, server, "example.com")
	assert.Error(t, err)
	assert.False(t, errors.Is(err, ErrDnsRefused))

	view := relay.View()
	assert.Equal(t, 1, view.Clients)
	assert.Equal(t, 1, view.Forwarded)
	assert.Equal(t, 2, view.Refused)
}

func TestInternetOnAndOff(t *testing.T) {
	controller, hardware := internetProfile(t)
	controller.Refresh(t.Context())
	assert.True(t, controller.State().Computer.Ok)
	assert.True(t, controller.State().Internet.Configured)
	assert.False(t, controller.State().Internet.On)

	// Off: the stations' networks go to the radio, and so does everything else.
	hop, _ := hardware.RouteNextHop(t.Context(), internetTeamProbe)
	assert.Equal(t, "10.0.100.2", hop)

	assert.NoError(t, controller.SetInternet(t.Context(), true))
	assert.True(t, controller.State().Internet.On)
	hop, _ = hardware.RouteNextHop(t.Context(), internetPublicProbe)
	assert.Equal(t, "10.0.100.9", hop)
	hop, _ = hardware.RouteNextHop(t.Context(), internetTeamProbe)
	assert.Equal(t, "10.0.100.2", hop, "the driver stations' networks stay on the field radio")

	checks := controller.InternetCheck(t.Context())
	for _, check := range checks {
		assert.Equal(t, CheckOk, check.State, "%s: %s", check.Title, check.Detail)
	}
	ids := []string{}
	for _, check := range checks {
		ids = append(ids, check.Id)
	}
	assert.Equal(t, []string{"internet-setup", "internet-vlan", "internet-venue-cable", "internet-router-cable",
		"internet-router", "internet-lookups", "internet-computer", "internet-phones", "internet-stations",
		"internet-field"}, ids)
	guide := controller.InternetGuide(t.Context())
	assert.Equal(t, "30:de:4b:c8:00:01", guide.RouterMac)
	assert.Contains(t, guide.Note, "30:DE:4B:C8:00:01")
	assert.Contains(t, guide.Checks[6].Detail, "The school's network is at 172.16.4.1")

	// Off again, and the phones' lookups are refused.
	assert.NoError(t, controller.SetInternet(t.Context(), false))
	assert.False(t, controller.State().Internet.On)
	_, err := hardware.AskDns(t.Context(), "10.0.100.5", internetTestName)
	assert.ErrorIs(t, err, ErrDnsRefused)
}

func TestInternetWaitsForTheMatch(t *testing.T) {
	controller, hardware := internetProfile(t)
	_ = hardware.StartFms(t.Context())
	hardware.mutex.Lock()
	hardware.field.MatchRunning = true
	hardware.mutex.Unlock()
	err := controller.SetInternet(t.Context(), true)
	assert.ErrorContains(t, err, "match is running")
	assert.False(t, controller.State().Internet.On)
	// Turning it off never waits.
	assert.NoError(t, controller.SetInternet(t.Context(), false))
}

func TestInternetCheckFindsTheVlanNotSet(t *testing.T) {
	controller, hardware := internetProfile(t)
	// The pretend switch was last set before the internet ports were on the internet VLAN.
	hardware.mutex.Lock()
	hardware.switchMode = ""
	hardware.mutex.Unlock()
	var vlan *Check
	for _, check := range controller.InternetCheck(t.Context()) {
		if check.Id == "internet-vlan" {
			vlan = check
		}
	}
	if assert.NotNil(t, vlan) {
		assert.Equal(t, CheckFail, vlan.State)
		assert.Contains(t, vlan.Detail, "not in VLAN 900")
		// The school's cable is in already: it comes out until the ports are apart, and the app offers to set them.
		assert.Contains(t, vlan.Detail, "Unplug the school's cable from port 23")
		assert.Equal(t, InternetFixSwitch, vlan.Fix)
		assert.NotEmpty(t, vlan.Steps)
	}
	// The cables' lines wait for the switch.
	assert.Equal(t, CheckWait, internetCheckById(controller, "internet-venue-cable").State)
}

func internetCheckById(controller *Controller, id string) *Check {
	for _, check := range controller.InternetCheck(context.Background()) {
		if check.Id == id {
			return check
		}
	}
	return nil
}

// faultyInternet is the pretend field with something wrong on the school's side.
type faultyInternet struct {
	*SimulatedHardware
	dnsErr   error
	fetchErr map[string]error
	hops     []string
}

func (faulty *faultyInternet) AskDns(ctx context.Context, server, name string) (int, error) {
	if faulty.dnsErr != nil && server == faulty.Profile.Internet.Router {
		return 0, faulty.dnsErr
	}
	return faulty.SimulatedHardware.AskDns(ctx, server, name)
}

func (faulty *faultyInternet) FetchText(ctx context.Context, url string) (string, error) {
	if err := faulty.fetchErr[url]; err != nil {
		return "", err
	}
	return faulty.SimulatedHardware.FetchText(ctx, url)
}

func (faulty *faultyInternet) RouteHops(ctx context.Context, ip string, hops int) []string {
	if faulty.hops != nil {
		return faulty.hops
	}
	return faulty.SimulatedHardware.RouteHops(ctx, ip, hops)
}

func TestInternetGuideFromNothing(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	controller.Profile.UseHP1700()
	guide := controller.InternetGuide(t.Context())
	assert.Len(t, guide.Checks, 1)
	assert.Equal(t, InternetFixDefaults, guide.Checks[0].Fix)
	assert.Contains(t, guide.Note, "on the label under the router")

	assert.NoError(t, controller.Profile.UseDefaultInternet())
	assert.Equal(t, InternetSettings{Router: "10.0.100.9", Wifi: true}, controller.Profile.Internet)
	// A profile whose usual ports are taken is left as it was.
	controller.Profile.Internet = InternetSettings{}
	controller.Profile.Switch.Ports["red1"] = 23
	assert.ErrorContains(t, controller.Profile.UseDefaultInternet(), "red1")
	assert.Empty(t, controller.Profile.Internet.Router)
}

func TestInternetGuideSaysWhatTheSchoolsNetworkDoes(t *testing.T) {
	controller, hardware := internetProfile(t)
	faulty := &faultyInternet{SimulatedHardware: hardware, fetchErr: map[string]error{}}
	controller.Hardware = faulty
	controller.Refresh(t.Context())

	// The router answers but the school's network gives it nothing: the later lines wait, and the steps say the
	// school's side is alive and wants the router registered.
	faulty.dnsErr = errors.New("no answer")
	lookups := internetCheckById(controller, "internet-lookups")
	assert.Equal(t, CheckFail, lookups.State)
	assert.Contains(t, strings.Join(lookups.Steps, "\n"), "hears 2 device(s) on the school's side")
	assert.Equal(t, "http://10.0.100.9/", lookups.Link)
	assert.Equal(t, CheckWait, internetCheckById(controller, "internet-computer").State)
	faulty.dnsErr = nil

	// Off: the guide offers to turn it on.
	assert.Equal(t, InternetFixOn, internetCheckById(controller, "internet-computer").Fix)
	assert.NoError(t, controller.InternetFix(t.Context(), InternetFixOn))
	assert.True(t, controller.State().Internet.On)

	// A login page.
	faulty.fetchErr[internetTestUrl] = &PortalError{Location: "https://login.school.example/start"}
	computer := internetCheckById(controller, "internet-computer")
	assert.Equal(t, CheckFail, computer.State)
	assert.Contains(t, computer.Detail, "wants a login")
	assert.Equal(t, "https://login.school.example/start", computer.Link)
	// One at a 10.x address cannot be opened from this computer, so no link to it.
	faulty.fetchErr[internetTestUrl] = &PortalError{Location: "http://10.1.1.1/login"}
	computer = internetCheckById(controller, "internet-computer")
	assert.Empty(t, computer.Link)
	assert.Contains(t, computer.Steps[0], "http://10.1.1.1/login")
	delete(faulty.fetchErr, internetTestUrl)

	// A filter that opens secure traffic, and a school network on 10.x.
	faulty.fetchErr[internetSecureUrl] = fmt.Errorf("Get: %w", x509.UnknownAuthorityError{})
	faulty.hops = []string{"10.0.100.9", "10.20.0.1"}
	computer = internetCheckById(controller, "internet-computer")
	assert.Equal(t, CheckWarn, computer.State)
	assert.Contains(t, computer.Detail, "school's filter opens secure traffic")
	assert.Contains(t, computer.Detail, "It uses 10.x addresses")
}

func TestParseRouteHops(t *testing.T) {
	windows := "\r\nTracing route to 1.1.1.1 over a maximum of 2 hops\r\n\r\n" +
		"  1    <1 ms    <1 ms    <1 ms  10.0.100.9 \r\n  2     3 ms     2 ms     2 ms  172.16.4.1 \r\n\r\nTrace complete.\r\n"
	assert.Equal(t, []string{"10.0.100.9", "172.16.4.1"}, parseRouteHops(windows))
	silent := "  1    <1 ms    <1 ms    <1 ms  10.0.100.9\r\n  2     *        *        *     Request timed out.\r\n"
	assert.Equal(t, []string{"10.0.100.9", ""}, parseRouteHops(silent))
	linux := "traceroute to 1.1.1.1 (1.1.1.1), 2 hops max, 60 byte packets\n 1  10.0.100.9  0.412 ms\n 2  *\n"
	assert.Equal(t, []string{"10.0.100.9", ""}, parseRouteHops(linux))
	assert.Empty(t, parseRouteHops(""))
}

func TestInternetNotSetUp(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	assert.ErrorContains(t, controller.SetInternet(t.Context(), true), "not set up")
	checks := controller.InternetCheck(t.Context())
	assert.Len(t, checks, 1)
	assert.Equal(t, CheckFail, checks[0].State)
}

func TestInternetAllowed(t *testing.T) {
	controller, _ := internetProfile(t)
	controller.ipMacs.macs = map[string]string{"10.0.100.120": "aa:bb:cc:00:00:01"}
	controller.ipMacs.read = time.Now()
	phone := net.ParseIP("10.0.100.120")
	assert.True(t, controller.InternetAllowed(phone))
	assert.NoError(t, controller.Profile.SetDeviceAccess("aa:bb:cc:00:00:01", &Access{Internet: "block"}))
	assert.False(t, controller.InternetAllowed(phone))
	controller.Profile.Internet.Wifi = false
	assert.NoError(t, controller.Profile.SetDeviceAccess("aa:bb:cc:00:00:01", &Access{Internet: "allow"}))
	assert.True(t, controller.InternetAllowed(phone))
	assert.False(t, controller.InternetAllowed(net.ParseIP("10.0.100.121")))
	// This computer's own lookups always go through.
	assert.True(t, controller.InternetAllowed(net.ParseIP("10.0.100.5")))
}

// pretendNetsh is Windows' netsh as far as the internet goes: it refuses what is there already, in the words given.
type pretendNetsh struct {
	routes             map[string]bool
	dns                []string
	routeSaid, dnsSaid string
	refuseDns          bool
}

func (netsh *pretendNetsh) run(ctx context.Context, name string, args ...string) (string, error) {
	value := func(key string) string {
		for _, arg := range args {
			if after, found := strings.CutPrefix(arg, key+"="); found {
				return after
			}
		}
		return ""
	}
	failed := errors.New("exit status 1")
	route := value("prefix") + " " + value("nexthop")
	switch strings.Join(args[2:4], " ") {
	case "add route":
		if netsh.routes[route] {
			return netsh.routeSaid, failed
		}
		netsh.routes[route] = true
	case "set route":
		if !netsh.routes[route] {
			return "Element not found.", failed
		}
	case "delete route":
		delete(netsh.routes, route)
	case "add dnsservers":
		if netsh.refuseDns {
			return "The parameter is incorrect.", failed
		}
		if slices.Contains(netsh.dns, value("address")) {
			return netsh.dnsSaid, failed
		}
		netsh.dns = slices.Insert(netsh.dns, 0, value("address"))
	case "delete dnsservers":
		netsh.dns = slices.DeleteFunc(netsh.dns, func(server string) bool { return server == value("address") })
	}
	return "", nil
}

// The field computer of 2027-01-01: the router was still on Windows' list of name servers from the last time.
func TestInternetOnWindowsWhenPartOfItIsThereAlready(t *testing.T) {
	routing := InternetRouting{Adapter: "Ethernet", Gateway: "10.0.100.2", Router: "10.0.100.9"}
	for _, said := range [][2]string{
		{"The object already exists.", "The object is already in the list."},
		{"Das Objekt ist bereits vorhanden.", "Das Objekt befindet sich bereits in der Liste."},
	} {
		netsh := &pretendNetsh{routes: map[string]bool{}, dns: []string{"1.1.1.1", "10.0.100.9"}, routeSaid: said[0],
			dnsSaid: said[1]}
		for range 2 {
			assert.NoError(t, setInternetWindows(t.Context(), netsh.run, internetHalves, routing, true))
			assert.Equal(t, []string{"10.0.100.9", "1.1.1.1"}, netsh.dns)
			assert.Equal(t, map[string]bool{"10.0.0.0/8 10.0.100.2": true, "0.0.0.0/1 10.0.100.9": true,
				"128.0.0.0/1 10.0.100.9": true}, netsh.routes)
		}
		for range 2 {
			assert.NoError(t, setInternetWindows(t.Context(), netsh.run, internetHalves, routing, false))
			assert.Equal(t, []string{"1.1.1.1"}, netsh.dns)
			assert.Equal(t, map[string]bool{"10.0.0.0/8 10.0.100.2": true}, netsh.routes)
		}
		netsh.refuseDns = true
		assert.ErrorContains(t, setInternetWindows(t.Context(), netsh.run, internetHalves, routing, true),
			"parameter is incorrect", "what really fails is still said")
	}
}

// halfInternet is a computer on which turning the internet on fails halfway.
type halfInternet struct {
	*SimulatedHardware
}

func (half *halfInternet) SetInternet(ctx context.Context, routing InternetRouting, on bool) error {
	_ = half.SimulatedHardware.SetInternet(ctx, routing, on)
	if on {
		return errors.New("it failed halfway")
	}
	return nil
}

func TestInternetThatFailsAtTheStartIsTakenBack(t *testing.T) {
	controller, hardware := internetProfile(t)
	controller.Hardware = &halfInternet{hardware}
	assert.NoError(t, os.WriteFile(controller.internetPath(), []byte("on\n"), 0o644))
	controller.startInternet(t.Context())
	assert.False(t, controller.State().Internet.On)
	assert.Contains(t, controller.State().Internet.Error, "it failed halfway")
	hop, _ := hardware.RouteNextHop(t.Context(), internetPublicProbe)
	assert.Equal(t, "10.0.100.2", hop, "nothing goes to the router while the tile says off")
}
