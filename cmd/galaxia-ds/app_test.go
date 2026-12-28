package main

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *app {
	settings, err := loadSettings(filepath.Join(t.TempDir(), "galaxia-ds.yaml"))
	assert.Nil(t, err)
	a := newApp(settings, 0)
	a.client.Timeout = 300 * time.Millisecond
	return a
}

func TestFieldCandidatesPreferWhatAnsweredThenLocalNetworks(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	for _, address := range []string{"192.168.69.5:8770", "10.0.100.5:8770", "10.0.100.6:8770"} {
		a.discovered[address] = fieldctl.Beacon{Address: address}
	}
	a.heard["192.168.69.5:8770"] = now
	a.heard["10.0.100.5:8770"] = now.Add(-time.Second)
	a.heard["10.0.100.6:8770"] = now.Add(-2 * time.Second)
	_, local, _ := net.ParseCIDR("10.0.100.20/24")

	assert.Equal(t, []string{"10.0.100.5:8770", "10.0.100.6:8770", "192.168.69.5:8770"},
		a.fieldCandidates([]*net.IPNet{local}), "this computer's own network first, newest first")
	a.answered = "10.0.100.6:8770"
	assert.Equal(t, "10.0.100.6:8770", a.fieldCandidates([]*net.IPNet{local})[0], "keep the one that answered")
	assert.Equal(t, "10.0.100.6:8770", a.fieldAddressLocked())
	a.settings.Field = "10.0.100.5:8770"
	assert.Equal(t, []string{"10.0.100.5:8770"}, a.fieldCandidates(nil), "an address typed in is the only one")
}

func TestPollFieldFindsTheAddressThatAnswers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(fieldctl.FieldState{FieldName: "Galaxia field", Mode: "fms"})
	}))
	defer server.Close()
	working := strings.TrimPrefix(server.URL, "http://")
	// A field app address heard more recently that cannot be reached from here.
	unreachable := "127.0.0.1:1"

	a := testApp(t)
	a.discovered[working] = fieldctl.Beacon{Address: working}
	a.heard[working] = time.Now().Add(-time.Second)
	a.discovered[unreachable] = fieldctl.Beacon{Address: unreachable}
	a.heard[unreachable] = time.Now()
	for i := 0; i < 3; i++ {
		a.pollField(context.Background())
		assert.True(t, a.field.Found)
		assert.Equal(t, working, a.field.Address)
		assert.Equal(t, working, a.fieldAddress())
	}
}

func TestNoFieldSaysHowToReachIt(t *testing.T) {
	a := testApp(t)
	a.pollField(context.Background())
	assert.False(t, a.field.Found)
	assert.Contains(t, a.field.Error, "type its address")
}

func TestStopsGoThroughTheFmsOnlyWhereItEnablesTheRobot(t *testing.T) {
	url := "http://10.0.100.5:8080"
	state := func(mode string) *fieldctl.FieldState {
		return &fieldctl.FieldState{Mode: mode, Fms: fieldctl.FmsView{Running: true, DriverStationUrl: url},
			Modes: []fieldctl.ModeView{{Id: "fms", UsesFms: true},
				{Id: "fms-ds", UsesFms: true, DriverStationsInControl: true}, {Id: "normal"}}}
	}
	assert.Equal(t, url, stopsThroughFms(state("fms"), nil, "R1"))
	assert.Equal(t, "", stopsThroughFms(state("fms-ds"), nil, "R1"))
	assert.Equal(t, "", stopsThroughFms(state("normal"), nil, "R1"), "Galaxia left running does not drive the robot")
	normal := state("normal")
	normal.Health = []fieldctl.StationHealth{{Station: "R1", Team: 5987, DriverStation: true}}
	assert.Equal(t, url, stopsThroughFms(normal, nil, "R1"), "unless the driver station connected to it")
	assert.Equal(t, "", stopsThroughFms(normal, nil, "B2"))
	stopped := state("fms")
	stopped.Fms.Running = false
	assert.Equal(t, "", stopsThroughFms(stopped, nil, "R1"))
}

func TestAStopPanelProblemGoesOnceTheStopsLeaveGalaxia(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(fieldctl.FieldState{Mode: "normal", Modes: []fieldctl.ModeView{{Id: "normal"}}})
	}))
	defer server.Close()
	a := testApp(t)
	a.settings.Field = strings.TrimPrefix(server.URL, "http://")
	a.message = stopPanelProblem + "the stop panel ds-x is blocked on Galaxia's Devices page"
	a.pollField(context.Background())
	assert.Equal(t, "", a.message)
}

func TestJoiningBindsTheStopsAndAgainAfterTheFmsChanges(t *testing.T) {
	joins := 0
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ds/join" {
			joins++
			if fail {
				http.Error(w, `{"error": "Galaxia has not heard from the stop panel yet"}`, http.StatusBadGateway)
				return
			}
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	a := testApp(t)
	a.settings.Field = strings.TrimPrefix(server.URL, "http://")

	fail = true
	a.joinField()
	assert.False(t, a.panel.State().Bound, "a failed join leaves the stops unbound")
	assert.Contains(t, a.message, stopPanelProblem)
	fail = false
	a.joinField()
	assert.True(t, a.panel.State().Bound)
	assert.Empty(t, a.message, "the stop panel's problem is over")

	// A join that works leaves the warning about this computer's address alone, and both show while both hold.
	a.conflict = addressConflictProblem + "10.0.100.5, the FMS computer's address."
	a.lastJoin, fail = "", true
	a.joinField()
	request := httptest.NewRequest(http.MethodGet, "http://localhost/api/state", nil)
	recorder := httptest.NewRecorder()
	a.routes().ServeHTTP(recorder, request)
	assert.Contains(t, recorder.Body.String(), addressConflictProblem)
	assert.Contains(t, recorder.Body.String(), stopPanelProblem)
	a.lastJoin, fail = "", false
	a.joinField()
	assert.Equal(t, addressConflictProblem+"10.0.100.5, the FMS computer's address.", a.conflict)
	a.conflict = ""

	// Another FMS (or the same one after a mode without it) has no binding for the panel yet.
	a.panel.SetFms("http://10.0.100.5:8080")
	assert.False(t, a.panel.State().Bound)
	a.joinField()
	assert.Equal(t, 5, joins)
	assert.True(t, a.panel.State().Bound)
}

func TestAFieldKeyThatCannotBeSavedIsSaidSo(t *testing.T) {
	a := testApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "missing-folder", "galaxia-ds.yaml")
	request := httptest.NewRequest(http.MethodPost, "http://localhost/api/field-key", strings.NewReader(`{"key": "k"}`))
	request.Host = "localhost"
	recorder := httptest.NewRecorder()
	a.routes().ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "could not be saved")
	assert.Equal(t, "k", a.settings.FieldKey, "it is in use all the same")
}

func TestAddressConflictWithTheFmsComputer(t *testing.T) {
	mine := map[string]bool{"10.0.100.5": true, "10.59.87.5": true}
	has := func(address string) bool { return mine[address] }
	url := "http://10.0.100.5:8080"
	// The field app on another computer, and this one still has the FMS's address from the simulation.
	assert.Contains(t, addressConflict(url, "10.0.100.6:8770", has), "simulation-address.ps1 -Remove")
	// The simulation itself: the field app is on this computer.
	assert.Equal(t, "", addressConflict(url, "10.0.100.5:8770", has))
	assert.Equal(t, "", addressConflict(url, "127.0.0.1:8770", has))
	// On the field, without the address.
	delete(mine, "10.0.100.5")
	assert.Equal(t, "", addressConflict(url, "10.0.100.5:8770", has))
	assert.Equal(t, "", addressConflict("http://fms.local:8080", "10.0.100.6:8770", has))
}

func TestJoiningSaysWhenAnotherStopPanelIsOnTheSameStation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"joined": true, "sharedWith": ["ds-other"]}`))
	}))
	defer server.Close()
	a := testApp(t)
	a.settings.Field = strings.TrimPrefix(server.URL, "http://")
	a.joinField()
	assert.True(t, a.panel.State().Bound)
	assert.Contains(t, a.message, "ds-other is also on R1")
}

func TestNormalizeFieldAddress(t *testing.T) {
	assert.Equal(t, "", normalizeFieldAddress("  "))
	assert.Equal(t, "10.0.100.5:8770", normalizeFieldAddress("10.0.100.5"))
	assert.Equal(t, "10.0.100.5:8770", normalizeFieldAddress("http://10.0.100.5:8770/"))
	assert.Equal(t, "10.0.100.5:9000", normalizeFieldAddress("10.0.100.5:9000"))
	assert.Equal(t, "fms.local:8770", normalizeFieldAddress("http://fms.local/#field"))
}

func TestWithNoBeaconTheFmsComputerIsTried(t *testing.T) {
	a := testApp(t)
	assert.Equal(t, []string{"10.0.100.5:8770"}, a.fieldCandidates(nil),
		"a station's own network does not pass the beacon, but reaches the FMS computer")
}

// The field key typed on the page while the field is polled: run with -race.
func TestTheFieldKeyChangesWhileTheFieldIsPolled(t *testing.T) {
	a := testApp(t)
	seen := make(chan string, 100)
	field := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case seen <- r.Header.Get("X-Field-Key"):
		default:
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer field.Close()
	address := strings.TrimPrefix(field.URL, "http://")
	routes := a.routes()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/field-key",
				strings.NewReader(`{"key":"k`+string(rune('a'+i))+`"}`))
			routes.ServeHTTP(httptest.NewRecorder(), request)
		}
	}()
	for i := 0; i < 20; i++ {
		assert.NoError(t, a.fieldRequestAt(t.Context(), address, http.MethodGet, "/api/state", nil, nil))
	}
	<-done
	assert.NoError(t, a.fieldRequestAt(t.Context(), address, http.MethodGet, "/api/state", nil, nil))
	var last string
	for len(seen) > 0 {
		last = <-seen
	}
	assert.Equal(t, "kt", last)
}

// A simulated field app is joined only on this computer, never from another computer of the field network.
func TestASimulatedFieldElsewhereIsNotJoined(t *testing.T) {
	_, local, _ := net.ParseCIDR("10.0.100.20/24")
	local.IP = net.ParseIP("10.0.100.20").To4()
	own := []*net.IPNet{local}
	assert.True(t, takeBeacon(fieldctl.Beacon{Address: "10.0.100.5:8770"}, own), "the real field app")
	assert.False(t, takeBeacon(fieldctl.Beacon{Address: "10.0.100.7:8770", Simulated: true}, own),
		"a laptop on the field network trying the app")
	assert.True(t, takeBeacon(fieldctl.Beacon{Address: "10.0.100.20:8770", Simulated: true}, own), "this computer")
	assert.True(t, takeBeacon(fieldctl.Beacon{Address: "127.0.0.1:8770", Simulated: true}, own), "this computer")
}

// A field app no longer heard (closed, moved, or a simulation that ended) is forgotten, so that it neither stays in
// the list nor takes a turn from the field app that is there.
func TestAFieldNoLongerHeardIsForgotten(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	for _, address := range []string{"10.0.100.5:8770", "10.0.100.7:8770"} {
		a.discovered[address] = fieldctl.Beacon{Address: address}
	}
	a.heard["10.0.100.5:8770"] = now
	a.heard["10.0.100.7:8770"] = now.Add(-time.Minute)
	assert.Equal(t, []string{"10.0.100.5:8770"}, a.fieldCandidates(nil))
	assert.Len(t, a.state().Fields, 1)
}

func TestABrokenFieldKeyRequestKeepsTheSavedKey(t *testing.T) {
	a := testApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "galaxia-ds.yaml")
	a.settings.FieldKey = "secret"
	for _, body := range []string{"", "not json", `{"other": 1}`, `{"key": 5}`} {
		request := httptest.NewRequest(http.MethodPost, "http://localhost/api/field-key", strings.NewReader(body))
		request.Host = "localhost"
		recorder := httptest.NewRecorder()
		a.routes().ServeHTTP(recorder, request)
		assert.Equal(t, http.StatusBadRequest, recorder.Code, body)
		assert.Equal(t, "secret", a.settings.FieldKey, body)
	}
	// Clearing it on purpose still works.
	request := httptest.NewRequest(http.MethodPost, "http://localhost/api/field-key", strings.NewReader(`{"key": ""}`))
	request.Host = "localhost"
	recorder := httptest.NewRecorder()
	a.routes().ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "", a.settings.FieldKey)
}

func TestSomethingElseAtTheFieldAddressIsNamed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>Galaxia FMS</html>"))
	}))
	defer server.Close()
	a := testApp(t)
	err := a.fieldRequestAt(context.Background(), strings.TrimPrefix(server.URL, "http://"), http.MethodGet,
		"/api/state", nil, &struct{}{})
	assert.ErrorContains(t, err, "is not the field app")
}

// Version 1.1.3 of the field app does not say which modes run the FMS.
func TestStopsThroughAnOlderField(t *testing.T) {
	older := func(mode string) *fieldctl.FieldState {
		state := &fieldctl.FieldState{Mode: mode, Modes: []fieldctl.ModeView{{Id: "fms"},
			{Id: "fms-ds", DriverStationsInControl: true}, {Id: "normal"}}}
		state.Fms.Running, state.Fms.DriverStationUrl = true, "http://10.0.100.5:8080"
		completeOlderState(state)
		return state
	}
	assert.Equal(t, "http://10.0.100.5:8080", stopsThroughFms(older("fms"), nil, "R1"))
	assert.Empty(t, stopsThroughFms(older("fms-ds"), nil, "R1"))
	assert.Empty(t, stopsThroughFms(older("normal"), nil, "R1"))
}

func TestListenSoonWaitsForThePort(t *testing.T) {
	older, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	port := older.Addr().(*net.TCPAddr).Port
	_, err = listenSoon(port, 150*time.Millisecond)
	assert.Error(t, err)
	time.AfterFunc(300*time.Millisecond, func() { older.Close() })
	listener, err := listenSoon(port, 10*time.Second)
	if assert.NoError(t, err) {
		listener.Close()
	}
}
