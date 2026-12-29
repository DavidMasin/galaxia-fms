package main

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"go.yaml.in/yaml/v3"
	"os"
	"strings"
)

// settings is galaxia-ds.yaml.
type settings struct {
	// The screen the Driver Station, Elastic and the stops go on, as Windows names it (\\.\DISPLAY2).
	Monitor string `yaml:"monitor" json:"monitor"`
	// The station this driver station plays at, R1 to B3: the stops are bound to it.
	Station string `yaml:"station" json:"station"`
	// Nobody has chosen the station yet: a first start begins at R1, which may be another computer's.
	StationUnchosen bool `yaml:"station_unchosen,omitempty" json:"stationUnchosen"`
	// The field app's address, host:port; empty finds it on the network.
	Field    string `yaml:"field" json:"field"`
	FieldKey string `yaml:"field_key,omitempty" json:"-"`
	// Where the programs are; empty finds them where they are usually installed.
	DriverStation string `yaml:"driver_station" json:"driverStation"`
	Elastic       string `yaml:"elastic" json:"elastic"`
	PanelWidth    int    `yaml:"panel_width" json:"panelWidth"`
	// Arrange the screen when the app starts, and put windows back when they are moved or restarted.
	ArrangeOnStart bool `yaml:"arrange_on_start" json:"arrangeOnStart"`
	KeepArranged   bool `yaml:"keep_arranged" json:"keepArranged"`
	// What the screen is arranged for, one of dsctl's kinds; empty goes by what the field is used for, which is kept as
	// Galaxia last said it. See strip.go.
	Layout   string `yaml:"layout,omitempty" json:"layout"`
	FieldUse string `yaml:"field_use,omitempty" json:"fieldUse"`
	// The program over the Driver Station in the programming layout, one of dashboard.go's; empty is Elastic. Where
	// AdvantageScope is, and the program that was chosen from the open ones.
	Dashboard      string        `yaml:"dashboard,omitempty" json:"dashboard"`
	AdvantageScope string        `yaml:"advantage_scope,omitempty" json:"advantageScope"`
	OtherProgram   dsctl.Program `yaml:"other_program,omitempty" json:"otherProgram"`
	// No stops in normal mode, where the space bar does all that they do.
	HideStops bool `yaml:"hide_stops,omitempty" json:"hideStops"`
	// The code editor stays where it is.
	LeaveEditor bool `yaml:"leave_editor,omitempty" json:"leaveEditor"`
	// The stop panel's identity in Galaxia.
	DeviceId string `yaml:"device_id" json:"deviceId"`
	Token    string `yaml:"token" json:"-"`
	// The address typed into Windows by hand, kept when the app set the adapter to get one by itself; see check.go.
	FixedAddress *dsctl.FixedAddress `yaml:"fixed_address,omitempty" json:"fixedAddress"`

	path string
}

func loadSettings(path string) (*settings, error) {
	loaded := &settings{Station: "R1", ArrangeOnStart: true, KeepArranged: true}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err = yaml.Unmarshal(data, loaded); err != nil {
			return nil, err
		}
	}
	loaded.StationUnchosen = loaded.StationUnchosen || err != nil
	loaded.path = path
	loaded.Field = normalizeFieldAddress(loaded.Field) // typed by hand in the file, perhaps without its port
	// Typed by hand too, perhaps as "r2": the stops, the station buttons and the switch port all go by "R2".
	if station, ok := normalizeStation(loaded.Station); ok {
		loaded.Station = station
	} else {
		loaded.Station = "R1"
	}
	if !validLayout(loaded.Layout) {
		loaded.Layout = layoutAuto
	}
	if loaded.DeviceId == "" {
		host, _ := os.Hostname()
		loaded.DeviceId = deviceId(host)
	}
	if loaded.Token == "" {
		loaded.Token = dsctl.NewToken()
	}
	return loaded, loaded.save()
}

// deviceId makes a Galaxia device id from the computer's name: lowercase letters, digits and dashes.
func deviceId(host string) string {
	var builder strings.Builder
	builder.WriteString("ds-")
	for _, r := range strings.ToLower(host) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			builder.WriteRune(r)
		default:
			builder.WriteRune('-')
		}
	}
	id := strings.Trim(builder.String(), "-")
	if len(id) > 40 {
		id = id[:40]
	}
	if id == "ds" {
		id = "ds-panel"
	}
	return id
}

func (s *settings) save() error {
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	header := "# Galaxia Driver Station settings. Change them in the app, or here.\n"
	return fieldctl.WriteFileAtomic(s.path, append([]byte(header), data...), 0o600)
}

// normalizeStation reads a station as R1 to B3, whatever its case and spaces, and says whether it is one.
func normalizeStation(typed string) (string, bool) {
	station := strings.ToUpper(strings.TrimSpace(typed))
	if len(station) == 2 && (station[0] == 'R' || station[0] == 'B') && station[1] >= '1' && station[1] <= '3' {
		return station, true
	}
	return station, false
}
