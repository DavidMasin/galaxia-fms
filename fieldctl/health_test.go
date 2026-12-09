package fieldctl

import (
	"errors"
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthUptimeDropsAndErrors(t *testing.T) {
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	health := NewHealth("", start)
	at := func(minutes float64) time.Time { return start.Add(time.Duration(minutes * float64(time.Minute))) }

	// The radio answers at once, drops at 30 min for 10 min, then is back.
	radio := Link{Id: "radio", Kind: "radio", Name: "VH-109", State: LinkConnected}
	health.ObserveLinks([]Link{radio}, at(0))
	health.ObserveLinks([]Link{{Id: "radio", Kind: "radio", Name: "VH-109", State: LinkLost, Attempts: 1,
		Error: "No answer"}}, at(30))
	health.ObserveLinks([]Link{{Id: "radio", Kind: "radio", Name: "VH-109", State: LinkLost, Attempts: 2,
		Error: "No answer"}}, at(31))
	// The same try reported again is not another error.
	health.ObserveLinks([]Link{{Id: "radio", Kind: "radio", Name: "VH-109", State: LinkLost, Attempts: 2,
		Error: "No answer"}}, at(32))
	health.ObserveLinks([]Link{radio}, at(40))

	report := health.Report(at(60), false)
	assert.Equal(t, 1, len(report.Items))
	item := report.Items[0]
	assert.Equal(t, 1, item.Drops)
	assert.Equal(t, 2, item.Failures)
	assert.Equal(t, []HealthError{{Text: "No answer", Count: 2, Last: at(31)}}, item.Errors)
	assert.InDelta(t, 50.0/60, report.Uptime["radio"], 0.0001)
	assert.Equal(t, 3, len(item.Segments))
	assert.Equal(t, "Connected again", report.Events[0].Text)
	assert.Equal(t, "Connection lost: No answer", report.Events[1].Text)

	// A link that is never wanted is not recorded; one that goes away is no longer expected and stops counting.
	health.ObserveLinks([]Link{radio, {Id: "switch", State: LinkOff}}, at(60))
	health.ObserveLinks(nil, at(70))
	report = health.Report(at(120), false)
	assert.Equal(t, 1, len(report.Items))
	assert.Equal(t, LinkOff, report.Items[0].State)
	assert.InDelta(t, 60.0/70, report.Uptime["radio"], 0.0001)
}

func TestHealthKeptAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field-health.json")
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	health := NewHealth(path, start)
	health.ObserveLinks([]Link{{Id: "fms", Kind: "fms", Name: "Galaxia FMS", State: LinkConnected}}, start)
	health.Save(start.Add(10*time.Minute), true)

	// The app was closed for twenty minutes: a gap, counted neither up nor down.
	again := NewHealth(path, start.Add(30*time.Minute))
	again.ObserveLinks([]Link{{Id: "fms", Kind: "fms", Name: "Galaxia FMS", State: LinkConnected}},
		start.Add(30*time.Minute))
	report := again.Report(start.Add(40*time.Minute), false)
	assert.Equal(t, start, report.Started)
	assert.Equal(t, 1.0, report.Uptime["fms"])
	assert.InDelta(t, 20*60, report.Items[0].WantedSeconds, 0.001)
	states := []string{}
	for _, segment := range report.Items[0].Segments {
		states = append(states, segment.State)
	}
	assert.Equal(t, []string{LinkConnected, healthGap, LinkConnected}, states)
	assert.Equal(t, "The field app was not running for 20 min", report.Events[1].Text)

	again.Reset(nil, start.Add(41*time.Minute))
	report = NewHealth(path, start.Add(42*time.Minute)).Report(start.Add(42*time.Minute), false)
	assert.Equal(t, start.Add(41*time.Minute), report.Started)
	assert.Equal(t, 0, len(report.Items))
}

func TestHealthSwitchPorts(t *testing.T) {
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	health := NewHealth("", start)
	roles := map[int]string{9: "devices"}
	read := func(up bool, in, out uint64, uptime time.Duration) *SwitchSnapshot {
		return &SwitchSnapshot{Uptime: uptime, Ports: []SwitchPort{{Port: 9, Enabled: true, Up: up, InErrors: in,
			OutErrors: out}}}
	}
	// Errors counted before the event are not the event's.
	health.ObserveSwitch(read(true, 500, 7, time.Hour), nil, roles, start)
	health.ObserveSwitch(read(true, 512, 7, time.Hour+time.Minute), nil, roles, start.Add(time.Minute))
	health.ObserveSwitch(read(false, 512, 9, time.Hour+2*time.Minute), nil, roles, start.Add(2*time.Minute))
	// The switch restarted: its counters started again from zero.
	health.ObserveSwitch(read(true, 3, 0, 30*time.Second), nil, roles, start.Add(3*time.Minute))
	health.ObserveSwitch(nil, errors.New("no answer"), roles, start.Add(4*time.Minute))

	report := health.Report(start.Add(5*time.Minute), false)
	port := report.Ports[0]
	assert.Equal(t, "Port 9 · Field devices Wi-Fi", port.Label)
	assert.Equal(t, uint64(15), port.InErrors)
	assert.Equal(t, uint64(2), port.OutErrors)
	assert.Equal(t, 1, port.Flaps)
	assert.True(t, port.Up)
	assert.Equal(t, 1, report.Switch.Restarts)
	assert.Equal(t, "no answer", report.Switch.ReadError)
}

func TestDevicesAccessPointFollowsItsPort(t *testing.T) {
	profile := DefaultProfile()
	controller := NewController(profile, NewSimulatedHardware(profile, "normal"), true)
	port := profile.Switch.Ports["devices"]
	controller.trackDevicesAccessPoint(&SwitchSnapshot{Ports: []SwitchPort{{Port: port, Enabled: true, Up: true,
		Speed: "100M", Macs: []MacEntry{{Mac: "a"}, {Mac: "b"}, {Mac: "c"}}}}}, nil)
	link := linkOf(controller.State(), "devices-ap")
	assert.Equal(t, LinkConnected, link.State)
	assert.Equal(t, "TP-Link Archer C54", link.Name)
	assert.Equal(t, "Link up at 100M · 2 devices behind it", link.Detail)

	controller.trackDevicesAccessPoint(&SwitchSnapshot{Ports: []SwitchPort{{Port: port, Enabled: true}}}, nil)
	link = linkOf(controller.State(), "devices-ap")
	assert.Equal(t, LinkLost, link.State)
	assert.Contains(t, link.Error, "No link on switch port 9")
	assert.Equal(t, 1, controller.HealthReport().Items[0].Drops)
}

func TestASteadyFieldStillSavesWhenItStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field-health.json")
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	health := NewHealth(path, start)
	health.ObserveLinks([]Link{{Id: "fms", Kind: "fms", Name: "Galaxia FMS", State: LinkConnected}}, start)
	health.Save(start, true)
	// An hour with nothing changing, saved now and then as the app does, and the app stops at 60 min.
	for minute := 1; minute <= 60; minute++ {
		health.Save(start.Add(time.Duration(minute)*time.Minute), false)
	}

	again := NewHealth(path, start.Add(61*time.Minute))
	report := again.Report(start.Add(61*time.Minute), false)
	// The hour it ran counts as wanted and up; only the minute it was closed is a gap.
	assert.InDelta(t, 60*60, report.Items[0].WantedSeconds, 0.001)
	assert.Equal(t, 1.0, report.Uptime["fms"])
}

func TestARestartDoesNotRaiseEveryLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field-health.json")
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	roles := map[int]string{7: "ap", 9: "devices"}
	read := &SwitchSnapshot{Uptime: time.Hour, Ports: []SwitchPort{{Port: 7, Up: true}, {Port: 9, Up: true}}}
	health := NewHealth(path, start)
	health.ObserveSwitch(read, nil, roles, start)
	health.Save(start, true)

	again := NewHealth(path, start.Add(10*time.Minute))
	read.Uptime += 10 * time.Minute
	again.ObserveSwitch(read, nil, roles, start.Add(10*time.Minute))
	for _, event := range again.Report(start.Add(10*time.Minute), false).Events {
		assert.NotEqual(t, "port", event.Kind, event.Text)
	}
	// After that first read, a link that goes is seen as before.
	read.Ports[1].Up = false
	again.ObserveSwitch(read, nil, roles, start.Add(11*time.Minute))
	report := again.Report(start.Add(11*time.Minute), false)
	assert.Equal(t, "The cable lost its link", report.Events[0].Text)
	assert.Equal(t, 1, report.Ports[1].Flaps)
}
