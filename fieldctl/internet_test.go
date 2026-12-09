package fieldctl

import (
	"context"
	"errors"
	"github.com/stretchr/testify/assert"
	"net"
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
		"venue's internet cable into switch port 23", "WAN port (the blue one, marked Internet) into switch port 22",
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
	assert.Equal(t, []string{"internet-setup", "internet-vlan", "internet-cables", "internet-stations",
		"internet-router", "internet-lookups", "internet-computer", "internet-phones", "internet-field"}, ids)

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
	}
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
