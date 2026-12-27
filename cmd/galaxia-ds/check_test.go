package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readyFacts is a driver station at Red 1 with everything right, in a mode.
func readyFacts(mode string) checkFacts {
	state := &fieldctl.FieldState{Mode: mode, Team: 5987,
		Modes: []fieldctl.ModeView{{Id: "fms", Title: "FMS mode", UsesFms: true},
			{Id: "fms-ds", Title: "FMS mode, driver stations in control", UsesFms: true, DriverStationsInControl: true},
			{Id: "normal", Title: "Normal mode"}},
		Radio:        fieldctl.RadioView{Reachable: true, Linked: 1},
		Fms:          fieldctl.FmsView{Running: mode != "normal", DriverStationUrl: "http://10.0.100.5:8080"},
		StationPorts: map[string]int{"red1": 1, "blue2": 5},
	}
	facts := checkFacts{
		settings: settings{Station: "R1"}, field: fieldView{Found: true, Address: "10.0.100.5:8770", State: state},
		adapters: []dsctl.Adapter{
			{Name: "Ethernet 6", Index: 12, Cable: true, Plugged: true, Addresses: []string{"10.59.87.101/24"}},
			{Name: "Wi-Fi", Index: 3, Plugged: true, Addresses: []string{"192.168.1.30/24"}},
		},
		supported: true, driverStation: programView{Path: "ds.exe", Running: true},
		panel: dsctl.PanelState{Route: "fms"}, robot: robotProbe{team: 5987, computer: true, program: true},
	}
	if mode != "normal" {
		state.Health = []fieldctl.StationHealth{
			{Station: "R1", Team: 5987, DriverStation: mode == "fms", RadioLinked: true, RobotLinked: mode == "fms"},
			{Station: "B2", Team: 1690}}
	}
	if mode != "fms" {
		facts.panel.Route = "driver-station"
	}
	if mode == "normal" {
		facts.adapters[0].Fixed = true
		facts.adapters[0].Addresses = []string{"10.0.100.20/24", "10.59.87.20/24"}
	}
	return facts
}

func TestReadyWhenAllIsRight(t *testing.T) {
	for _, mode := range []string{"fms", "fms-ds", "normal"} {
		result := checkReadiness(readyFacts(mode))
		assert.True(t, result.Ready, "%s: %s", mode, result.Title)
	}
	// A field app from before it named its team: what it does not say is not called wrong.
	facts := readyFacts("normal")
	facts.field.State.Team = 0
	facts.adapters[0].Addresses = []string{"10.0.100.20/24"}
	assert.True(t, checkReadiness(facts).Ready)
}

func TestReadiness(t *testing.T) {
	cable := func(facts *checkFacts, fixed bool, addresses ...string) {
		facts.adapters[0].Fixed, facts.adapters[0].Addresses = fixed, addresses
	}
	lost := func(facts *checkFacts) {
		facts.field = fieldView{Address: "10.0.100.5:8770", Error: errNoField.Error()}
		facts.panel.Route = "driver-station"
	}
	tests := []struct {
		name   string
		mode   string
		change func(facts *checkFacts)
		next   string
		detail string
		fix    string
	}{
		{"first start", "fms", func(facts *checkFacts) { facts.settings.StationUnchosen = true }, "station",
			"Choose the station", ""},
		{"cable out in an FMS mode", "fms", func(facts *checkFacts) { facts.adapters[0].Plugged = false }, "cable",
			"No network cable", ""},
		{"no address", "fms", func(facts *checkFacts) { lost(facts); cable(facts, false, "169.254.3.4/16") },
			"address", "gave this computer no address", ""},
		{"home network", "fms", func(facts *checkFacts) { lost(facts); cable(facts, false, "192.168.1.7/24") },
			"address", "another network", ""},
		{"school network", "fms", func(facts *checkFacts) { lost(facts); cable(facts, false, "10.10.3.7/20") },
			"address", "another network", ""},
		{"fixed address at a station in FMS mode", "fms", func(facts *checkFacts) {
			lost(facts)
			cable(facts, true, "10.0.100.20/24", "10.59.87.20/24")
		}, "field", "does not answer at 10.0.100.5:8770", fixAutoAddress},
		{"on the field network in FMS mode", "fms", func(facts *checkFacts) {
			cable(facts, true, "10.0.100.20/24", "10.59.87.20/24")
		}, "address", "the field's own network", fixAutoAddress},
		{"plugged in at another station", "fms", func(facts *checkFacts) { cable(facts, false, "10.16.90.103/24") },
			"address", "plugged in at Blue 2 (team 1690)", "station-B2"},
		{"no team at the station", "fms", func(facts *checkFacts) { facts.field.State.Health[0].Team = 0 },
			"address", "no team at Red 1", ""},
		{"no address for the robot", "normal", func(facts *checkFacts) { cable(facts, true, "10.0.100.20/24") },
			"address", "cannot reach robot 5987", fixRobotAddress},
		{"fixed address taken off before", "normal", func(facts *checkFacts) {
			cable(facts, false, "169.254.3.4/16")
			facts.settings.FixedAddress = &dsctl.FixedAddress{Adapter: "Ethernet 6",
				Addresses: []string{"10.0.100.20/24", "10.59.87.20/24"}}
		}, "address", "taken off for FMS mode", fixPutBack},
		{"field app closed", "normal", lost, "field", "does not answer", fixAutoAddress},
		{"field app wants a key", "normal", func(facts *checkFacts) {
			lost(facts)
			facts.field.Error = "this field has a key: enter it in the driver station app"
		}, "field", "keeps this computer out", ""},
		{"Driver Station closed", "normal", func(facts *checkFacts) { facts.driverStation.Running = false },
			"driver-station", "not open", fixDriverStation},
		{"Driver Station not on the FMS", "fms", func(facts *checkFacts) {
			facts.field.State.Health[0].DriverStation = false
		}, "driver-station", "not connected to Galaxia at Red 1", ""},
		{"robot off", "normal", func(facts *checkFacts) {
			facts.field.State.Radio.Linked, facts.robot = 0, robotProbe{team: 5987}
		}, "robot-radio", "Not connected", ""},
		{"robot's computer off", "normal", func(facts *checkFacts) { facts.robot = robotProbe{team: 5987} },
			"robot-computer", "nothing answers at 10.59.87.2", ""},
		{"no robot code", "normal", func(facts *checkFacts) { facts.robot.program = false }, "robot-program",
			"no robot code runs", ""},
		{"the robot asked was another team's", "normal", func(facts *checkFacts) { facts.robot.team = 1690 },
			"robot-computer", "nothing answers at 10.59.87.2", ""},
		{"stops not through Galaxia yet", "fms", func(facts *checkFacts) {
			facts.panel = dsctl.PanelState{Route: "driver-station", Error: "waiting to be let in"}
		}, "stops", "does not go through Galaxia to Red 1 yet (waiting to be let in)", ""},
		{"no stop at all", "normal", func(facts *checkFacts) { facts.panel.Route = "none" }, "stops",
			"stop nothing yet", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			facts := readyFacts(test.mode)
			test.change(&facts)
			result := checkReadiness(facts)
			assert.False(t, result.Ready)
			assert.Equal(t, test.next, result.Next)
			assert.Contains(t, result.Title, test.detail)
			for _, check := range result.Checks {
				if check.Id != test.next {
					continue
				}
				assert.Equal(t, test.fix, check.Fix)
				assert.Equal(t, test.fix != "", check.FixLabel != "")
			}
		})
	}
}

// Behind a cable that is out, nothing else is called wrong.
func TestReadinessLeavesLaterForLater(t *testing.T) {
	facts := readyFacts("fms")
	facts.adapters[0].Plugged = false
	facts.field = fieldView{Error: errNoField.Error()}
	facts.panel.Route = "driver-station"
	states := map[string]string{}
	for _, check := range checkReadiness(facts).Checks {
		states[check.Id] = check.State
	}
	assert.Equal(t, map[string]string{"cable": "fail", "address": "wait", "field": "wait", "driver-station": "ok",
		"robot-radio": "wait", "robot-computer": "wait", "robot-program": "wait", "stops": "ok"}, states)
}

// The one-computer simulation has no cable, no field address and no real robot to look for.
func TestReadinessInTheSimulation(t *testing.T) {
	facts := readyFacts("normal")
	facts.field.State.Simulated, facts.fieldHere, facts.adapters = true, true, nil
	facts.robot = robotProbe{}
	assert.True(t, checkReadiness(facts).Ready)
}

func TestReadinessNamesTheFieldsProblems(t *testing.T) {
	facts := readyFacts("normal")
	facts.field.State.Problems = []fieldctl.Problem{{Level: "bad", Title: "The switch is not set for Normal mode"},
		{Level: "wait", Title: "Robot 5987 is not connected"}}
	assert.Equal(t, []string{"The switch is not set for Normal mode"}, checkReadiness(facts).Field)
}

func TestTeamOf(t *testing.T) {
	for address, team := range map[string]int{"10.59.87.20/24": 5987, "10.0.100.20/24": 0, "10.1.18.5/24": 118,
		"192.168.1.4/24": 0, "10.10.3.7/20": 0, "10.59.187.4/24": 0, "nonsense": 0} {
		assert.Equal(t, team, teamOf(address, "10.0.100."), address)
	}
}

func TestFreeRobotAddress(t *testing.T) {
	free := func(context.Context, string) bool { return false }
	address, err := freeRobotAddress(t.Context(), 5987, []string{"169.254.1.33/16", "10.0.100.42/24"}, free)
	assert.Nil(t, err)
	assert.Equal(t, "10.59.87.42/24", address)
	address, err = freeRobotAddress(t.Context(), 5987, []string{"10.0.100.42/24"},
		func(_ context.Context, ip string) bool { return ip == "10.59.87.42" || ip == "10.59.87.20" })
	assert.Nil(t, err)
	assert.Equal(t, "10.59.87.21/24", address)
	_, err = freeRobotAddress(t.Context(), 0, nil, free)
	assert.NotNil(t, err)
}

func TestFixesOnlyWhatIsOffered(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(a.routes())
	defer server.Close()
	press := func(fix string) int {
		request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/checks/fix/"+fix, nil)
		response, err := http.DefaultClient.Do(request)
		assert.Nil(t, err)
		response.Body.Close()
		return response.StatusCode
	}
	assert.Equal(t, http.StatusConflict, press("station-B2"))
	assert.Equal(t, "R1", a.settings.Station)

	a.ready = readiness{Checks: []*fieldctl.Check{{Id: "address", Fix: "station-B2"}}}
	assert.Equal(t, http.StatusOK, press("station-B2"))
	assert.Equal(t, "B2", a.settings.Station)
	assert.False(t, a.settings.StationUnchosen)
	assert.Equal(t, http.StatusConflict, press(fixAutoAddress))
}

func TestAddressStaysDuringAMatch(t *testing.T) {
	answer, status := `{"busy":true,"why":"a match is running"}`, http.StatusOK
	field := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, answer)
	}))
	defer field.Close()
	a := testApp(t)
	a.field = fieldView{Found: true, Address: strings.TrimPrefix(field.URL, "http://")}
	for _, fix := range []string{fixAutoAddress, fixRobotAddress, fixPutBack} {
		a.ready = readiness{Checks: []*fieldctl.Check{{Id: "address", Fix: fix}}}
		assert.ErrorContains(t, a.fixCheck(t.Context(), fix), "a match is running", fix)
	}
	assert.Nil(t, a.settings.FixedAddress)

	answer, status = `{}`, http.StatusNotFound
	assert.ErrorContains(t, a.mayChangeAddress(t.Context()), "does not say whether a match is running")
	answer, status = `{"busy":false}`, http.StatusOK
	assert.NoError(t, a.mayChangeAddress(t.Context()))
	// A wrong address is often why the field does not answer.
	a.field, a.lastFound = fieldView{}, time.Now()
	assert.NoError(t, a.mayChangeAddress(t.Context()))
}

func TestFirstStartAsksForTheStation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-ds.yaml")
	loaded, err := loadSettings(path)
	assert.Nil(t, err)
	assert.True(t, loaded.StationUnchosen)
	// Still so at the next start, until somebody chooses.
	loaded, err = loadSettings(path)
	assert.Nil(t, err)
	assert.True(t, loaded.StationUnchosen)
	loaded.StationUnchosen = false
	assert.Nil(t, loaded.save())
	loaded, err = loadSettings(path)
	assert.Nil(t, err)
	assert.False(t, loaded.StationUnchosen)
}

// A field app from before problems.go sends neither its problems nor its team.
func TestOlderFieldAppStateReads(t *testing.T) {
	var state fieldctl.FieldState
	assert.Nil(t, json.Unmarshal([]byte(`{"mode": "normal", "modes": [{"id": "normal", "title": "Normal mode"}],
		"radio": {"reachable": true, "linked": 1}, "fms": {"driverStationUrl": "http://10.0.100.5:8080"}}`), &state))
	facts := readyFacts("normal")
	facts.field.State = &state
	assert.True(t, checkReadiness(facts).Ready)
}
