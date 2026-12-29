// A client for the parts of Galaxia FMS's own web API the field app uses: the devices, the bindings and the game.
// The field app runs on the FMS computer, so it reaches the FMS at localhost, where the pages are open unless
// logins have been turned on (then the profile's API token is sent).

package fieldctl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Fms talks to Galaxia FMS.
type Fms struct {
	Url    string
	Token  string
	Client *http.Client
}

// ErrNotInThisGalaxia says that the Galaxia that runs is older than what it was asked for.
var ErrNotInThisGalaxia = errors.New("this version of Galaxia FMS does not have this")

func NewFms(settings FmsSettings) *Fms {
	return &Fms{Url: strings.TrimRight(settings.Url, "/"), Token: settings.Token,
		Client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			// Galaxia sends a request it wants a login for to its login page; followed, that page would come back
			// as an answer that does not read.
			return http.ErrUseLastResponse
		}}}
}

// loginError says what to do when Galaxia wants a login the field app does not have.
func (fms *Fms) loginError() error {
	if fms.Token != "" {
		return fmt.Errorf("Galaxia FMS did not take the field app's API token: make a new admin API token on " +
			"Setup → Accounts and put it in the field app's Setup")
	}
	return fmt.Errorf("Galaxia FMS wants a login: make an admin API token on Setup → Accounts " +
		"and put it in the field app's Setup")
}

func (fms *Fms) request(ctx context.Context, method, path string, body any, result any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, fms.Url+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	if fms.Token != "" {
		request.Header.Set("Authorization", "Bearer "+fms.Token)
	}
	response, err := fms.Client.Do(request)
	if err != nil {
		if ctx.Err() == nil && isTimeout(err) {
			return fmt.Errorf("Galaxia FMS at %s did not answer in time; it may be busy or stuck", fms.Url)
		}
		return fmt.Errorf("Galaxia FMS does not answer at %s; is it running?", fms.Url)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden ||
		response.StatusCode/100 == 3 && strings.Contains(response.Header.Get("Location"), "/login") {
		return fms.loginError()
	}
	if response.StatusCode == http.StatusNotFound && strings.HasPrefix(path, "/api/v1/practice") {
		return ErrNotInThisGalaxia
	}
	if response.StatusCode/100 != 2 {
		var problem struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &problem) == nil && problem.Error != "" {
			return fmt.Errorf("Galaxia FMS: %s", problem.Error)
		}
		// Galaxia's pages answer an error as plain text; its first line says what went wrong.
		if text := firstLine(data); text != "" && !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
			return fmt.Errorf("Galaxia FMS answered %s: %s", response.Status, text)
		}
		return fmt.Errorf("Galaxia FMS answered %s", response.Status)
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			return fmt.Errorf("the answer from %s could not be read (%v); is it Galaxia FMS, and the same version "+
				"as the field app?", fms.Url, err)
		}
	}
	return nil
}

// DevicesState is the part of the Devices page's state the field app reads.
type DevicesState struct {
	Game    string        `json:"game"`
	Profile string        `json:"profile"`
	Devices []device.Info `json:"devices"`
}

func (fms *Fms) Devices(ctx context.Context) (*DevicesState, error) {
	state := &DevicesState{}
	return state, fms.request(ctx, http.MethodGet, "/setup/devices/state", nil, state)
}

// Approve approves a pending device, which pins the token it presented.
func (fms *Fms) Approve(ctx context.Context, id string) error {
	return fms.request(ctx, http.MethodPost, "/setup/devices/"+url.PathEscape(id)+"/approve", nil, nil)
}

// BindingsState is the binding set in force.
type BindingsState struct {
	Game     string             `json:"game"`
	Profile  string             `json:"profile"`
	Stations []string           `json:"stations"`
	Set      *device.BindingSet `json:"set"`
	Error    string             `json:"error"`
}

func (fms *Fms) Bindings(ctx context.Context) (*BindingsState, error) {
	state := &BindingsState{}
	return state, fms.request(ctx, http.MethodGet, "/setup/bindings/state", nil, state)
}

// SaveBindings replaces the binding set; the FMS checks it first and refuses it whole if anything is wrong.
func (fms *Fms) SaveBindings(ctx context.Context, set *device.BindingSet) error {
	return fms.request(ctx, http.MethodPost, "/setup/bindings/save", set, nil)
}

// Game reads and parses a game definition.
func (fms *Fms) Game(ctx context.Context, id string) (*gamedef.Game, error) {
	var response struct {
		Yaml string `json:"yaml"`
	}
	if err := fms.request(ctx, http.MethodGet, "/api/v1/games/"+url.PathEscape(id), nil, &response); err != nil {
		return nil, err
	}
	game, diagnostics := gamedef.Parse([]byte(response.Yaml))
	if game == nil {
		return nil, fmt.Errorf("the game %s does not load: %v", id, diagnostics)
	}
	return game, nil
}

// AddBindings adds input bindings to the set in force, replacing any with the same id.
func (fms *Fms) AddBindings(ctx context.Context, inputs []*device.InputBinding) error {
	state, err := fms.Bindings(ctx)
	if err != nil {
		return err
	}
	set := state.Set
	if set == nil {
		set = &device.BindingSet{}
	}
	for _, input := range inputs {
		replaced := false
		for i, existing := range set.Inputs {
			if existing.ID == input.ID {
				set.Inputs[i] = input
				replaced = true
			}
		}
		if !replaced {
			set.Inputs = append(set.Inputs, input)
		}
	}
	return fms.SaveBindings(ctx, set)
}

// RemoveBindings takes input bindings out of the set in force by id.
func (fms *Fms) RemoveBindings(ctx context.Context, ids []string) error {
	state, err := fms.Bindings(ctx)
	if err != nil || state.Set == nil {
		return err
	}
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	kept := state.Set.Inputs[:0]
	for _, input := range state.Set.Inputs {
		if !remove[input.ID] {
			kept = append(kept, input)
		}
	}
	state.Set.Inputs = kept
	return fms.SaveBindings(ctx, state.Set)
}

type driverStationControl struct {
	Enabled bool `json:"enabled"`
}

// DriverStationControl says whether Galaxia turns driver stations away, so that each one enables its own robot.
func (fms *Fms) DriverStationControl(ctx context.Context) (bool, error) {
	var state driverStationControl
	err := fms.request(ctx, http.MethodGet, "/setup/field/driver_station_control", nil, &state)
	return state.Enabled, err
}

func (fms *Fms) SetDriverStationControl(ctx context.Context, on bool) error {
	return fms.request(ctx, http.MethodPost, "/setup/field/driver_station_control", driverStationControl{on}, nil)
}

// FieldStatus is what Galaxia says about the settings the field's modes rely on.
type FieldStatus struct {
	DriverStationsInControl bool   `json:"driverStationsInControl"`
	LoginsRequired          bool   `json:"loginsRequired"`
	AdminPasswordSet        bool   `json:"adminPasswordSet"`
	AccessPointConfigured   bool   `json:"accessPointConfigured"`
	AccessPointAddress      string `json:"accessPointAddress"`
	AccessPointPasswordSet  bool   `json:"accessPointPasswordSet"`
	SwitchManaged           bool   `json:"switchManaged"`
	// A match is under way (from its countdown to its end), when the field must not be switched.
	MatchRunning bool `json:"matchRunning"`
}

func (fms *Fms) FieldStatus(ctx context.Context) (*FieldStatus, error) {
	var status FieldStatus
	err := fms.request(ctx, http.MethodGet, "/setup/field/status", nil, &status)
	return &status, err
}

// SetFieldNetwork has Galaxia configure the access point for every match and leave the switch alone.
func (fms *Fms) SetFieldNetwork(ctx context.Context, accessPoint, password string) error {
	body := map[string]string{"accessPointAddress": accessPoint, "accessPointPassword": password}
	return fms.request(ctx, http.MethodPost, "/setup/field/network", body, nil)
}

// teamWpaKey is a team's WPA key in Galaxia, as /setup/field/team_wpa_key/{team} has it.
type teamWpaKey struct {
	Team   int    `json:"team"`
	Exists bool   `json:"exists"`
	WpaKey string `json:"wpaKey"`
}

// TeamWpaKey reads a team's WPA key, which Galaxia gives the field radio for the team's network in each match.
func (fms *Fms) TeamWpaKey(ctx context.Context, team int) (string, bool, error) {
	var answer teamWpaKey
	err := fms.request(ctx, http.MethodGet, fmt.Sprintf("/setup/field/team_wpa_key/%d", team), nil, &answer)
	return answer.WpaKey, answer.Exists, err
}

// SetTeamWpaKey sets a team's WPA key, adding the team to Galaxia's team list when it is not in it.
func (fms *Fms) SetTeamWpaKey(ctx context.Context, team int, key string) error {
	return fms.request(ctx, http.MethodPut, fmt.Sprintf("/setup/field/team_wpa_key/%d", team),
		map[string]string{"wpaKey": key}, nil)
}

// Lock turns Galaxia's logins on with an admin password, and returns the admin API token it made for this app.
func (fms *Fms) Lock(ctx context.Context, adminPassword string) (string, error) {
	var answer struct {
		Token string `json:"token"`
	}
	body := map[string]string{"adminPassword": adminPassword, "tokenName": "field app"}
	err := fms.request(ctx, http.MethodPost, "/setup/field/lock", body, &answer)
	return answer.Token, err
}

// StationHealth is one station's link to its driver station and robot, as Galaxia sees it.
type StationHealth struct {
	Station       string  `json:"station"`
	Team          int     `json:"team"`
	DriverStation bool    `json:"driverStation"`
	RadioLinked   bool    `json:"radioLinked"`
	RobotLinked   bool    `json:"robotLinked"`
	Battery       float64 `json:"battery"`
	TripTimeMs    int     `json:"tripTimeMs"`
	MissedPackets int     `json:"missedPackets"`
	SignalNoise   int     `json:"signalNoise"`
	Bypassed      bool    `json:"bypassed"`
	EStop         bool    `json:"eStop"`
	AStop         bool    `json:"aStop"`
}

func (fms *Fms) StationHealth(ctx context.Context) ([]StationHealth, error) {
	var stations []StationHealth
	err := fms.request(ctx, http.MethodGet, "/setup/field/stations", nil, &stations)
	return stations, err
}

// FmsClients is everything connected to Galaxia, with addresses, for the network map.
type FmsClients struct {
	DriverStations []struct {
		Station     string `json:"station"`
		Team        int    `json:"team"`
		Address     string `json:"address"`
		RobotLinked bool   `json:"robotLinked"`
		RadioLinked bool   `json:"radioLinked"`
	} `json:"driverStations"`
	Devices []struct {
		Id      string `json:"id"`
		Name    string `json:"name"`
		State   string `json:"state"`
		Sdk     string `json:"sdk"`
		Online  bool   `json:"online"`
		Address string `json:"address"`
	} `json:"devices"`
	Web []struct {
		Address  string    `json:"address"`
		LastSeen time.Time `json:"lastSeen"`
		Who      string    `json:"who"`
		Page     string    `json:"page"`
	} `json:"web"`
	Cameras struct {
		Receivers []CameraReceiver `json:"receivers"`
	} `json:"cameras"`
	// Whether Galaxia was given the access rules since it started; nil from an older one, which does not say.
	AccessSet *bool `json:"accessSet"`
}

// CameraReceiver is a computer that collects the field cameras' pictures, as it reports to Galaxia.
type CameraReceiver struct {
	Address   string `json:"address"`
	Computer  string `json:"computer"`
	Live      bool   `json:"live"`
	Recording bool   `json:"recording"`
	Problem   string `json:"problem"`
	Cameras   []struct {
		Name    string `json:"name"`
		Label   string `json:"label"`
		From    string `json:"from"` // The address of the computer it is plugged into.
		Live    bool   `json:"live"`
		State   string `json:"state"`
		Problem string `json:"problem"`
		Warning string `json:"warning"` // What does not go well though it is live.
		Check   string `json:"check"`   // Why somebody should look whether it still sees what it should.
		Width   int    `json:"width"`
		Height  int    `json:"height"`
	} `json:"cameras"`
}

func (fms *Fms) Clients(ctx context.Context) (*FmsClients, error) {
	var clients FmsClients
	err := fms.request(ctx, http.MethodGet, "/setup/field/clients", nil, &clients)
	return &clients, err
}

// AddressGrant lets an address into Galaxia as a role, or keeps it out ("blocked").
type AddressGrant struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Access  string `json:"access"`
}

// SetAccess replaces every address grant in Galaxia.
func (fms *Fms) SetAccess(ctx context.Context, grants []AddressGrant) error {
	if grants == nil {
		grants = []AddressGrant{}
	}
	return fms.request(ctx, http.MethodPut, "/setup/field/access", grants, nil)
}

// isTimeout says whether a request failed for taking too long.
func isTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

// firstLine is the first line of an answer's text, cut short when long.
func firstLine(data []byte) string {
	text, _, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		text = text[:200] + "…"
	}
	return text
}

// Version is the version the FMS says it is, or "" for one from before it did.
func (fms *Fms) Version(ctx context.Context) string {
	var field struct {
		Version string `json:"version"`
	}
	if err := fms.request(ctx, http.MethodGet, "/api/v1/field", nil, &field); err != nil {
		return ""
	}
	return field.Version
}

// Practice is what the field app shows of driver practice in Galaxia (see Practice in docs/openapi.yaml).
type Practice struct {
	State        string         `json:"state"`
	OnField      string         `json:"onField"`
	RobotsHeld   bool           `json:"robotsHeld"`
	Teams        map[string]int `json:"teams"`
	Part         string         `json:"part"`
	Driver       string         `json:"driver"`
	WaitingFor   []string       `json:"waitingFor"`
	RemainingSec float64        `json:"remainingSec"`
	Parts        []PracticePart `json:"parts"`
}

type PracticePart struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func (fms *Fms) Practice(ctx context.Context) (*Practice, error) {
	var practice Practice
	err := fms.request(ctx, http.MethodGet, "/api/v1/practice", nil, &practice)
	return &practice, err
}

// PracticePress starts or stops a run, or makes the next one ready: command is start, stop or next.
func (fms *Fms) PracticePress(ctx context.Context, command string) (*Practice, error) {
	var practice Practice
	err := fms.request(ctx, http.MethodPost, "/api/v1/practice/"+command, nil, &practice)
	return &practice, err
}
