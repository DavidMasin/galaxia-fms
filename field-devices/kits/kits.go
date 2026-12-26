// Package kits holds the ready-made field devices: what each is made of, how it is wired, what to buy for it, and the
// settings that make a board with the kits' firmware (firmware/) that device. A kit is a file in catalog/; its parts are
// the ones in parts.go. See field-devices/kits/README.md.
package kits

import (
	"embed"
	"fmt"
	"go.yaml.in/yaml/v3"
	"path"
	"slices"
	"strings"
)

// Boards the firmware runs on.
const (
	BoardDevKit = "devkit" // An ESP32 DevKit: Wi-Fi, USB.
	BoardEth    = "eth"    // A WT32-ETH01: network cable.
)

// Ways a board reaches the FMS.
const (
	NetWifi = "wifi"
	NetEth  = "eth"
	NetUSB  = "usb"
)

// Where a kit can stand.
const (
	PlaceStation  = "station"  // One of R1 to B3.
	PlaceAlliance = "alliance" // red or blue.
	PlaceField    = "field"
)

//go:embed catalog/*.yaml
var catalog embed.FS

// Part is one thing connected to a board, as the firmware's settings have it (see firmware/src/parts.cpp).
type Part struct {
	Type   string            `json:"t" yaml:"t"`
	ID     string            `json:"id,omitempty" yaml:"id"` // The channel it makes.
	Name   string            `json:"name,omitempty" yaml:"name"`
	Job    string            `json:"job,omitempty" yaml:"job"`
	Pin    int               `json:"pin,omitempty" yaml:"-"`
	Pin2   int               `json:"pin2,omitempty" yaml:"-"`
	Low    bool              `json:"low,omitempty" yaml:"low"`
	Open   bool              `json:"open,omitempty" yaml:"open"`
	Moving bool              `json:"moving,omitempty" yaml:"moving"`
	N      int               `json:"n,omitempty" yaml:"n"`
	Min    int               `json:"min,omitempty" yaml:"min"`
	Max    int               `json:"max,omitempty" yaml:"max"`
	Rest   int               `json:"rest,omitempty" yaml:"rest"`
	Ms     int               `json:"ms,omitempty" yaml:"ms"`
	Us     int               `json:"us,omitempty" yaml:"us"`
	Full   int               `json:"full,omitempty" yaml:"full"`
	Empty  int               `json:"empty,omitempty" yaml:"empty"`
	Limit  float64           `json:"limit,omitempty" yaml:"limit"`
	Show   string            `json:"show,omitempty" yaml:"show"`
	Until  string            `json:"until,omitempty" yaml:"until"`
	Never  string            `json:"never,omitempty" yaml:"never"`
	Tags   map[string]string `json:"tags,omitempty" yaml:"tags"`
}

// KitPart is a part of a kit: the part, its pins on each board, and what a person has to know to wire it.
type KitPart struct {
	Part `yaml:",inline"`
	// Pins on each board. A board that is missing here cannot be used for the kit.
	Pins map[string][]int `json:"pins,omitempty" yaml:"pins"`
	// Via is what stands between the pin and the load of a lamp or relay part: led or mosfet.
	Via string `json:"via,omitempty" yaml:"via"`
	// Load is what hangs on the part, for the drawing and the parts list.
	Load     string `json:"load,omitempty" yaml:"load"`
	Optional bool   `json:"optional,omitempty" yaml:"optional"`
}

// Kit is one ready-made device.
type Kit struct {
	ID      string `json:"id" yaml:"-"` // The name of its file.
	Title   string `json:"title" yaml:"title"`
	Group   string `json:"group" yaml:"group"`
	Summary string `json:"summary" yaml:"summary"`
	// Place is where it can stand: station, alliance or field. Empty means anywhere, or nowhere in particular.
	Place string `json:"place" yaml:"place"`
	// Boards it can be built with, the best one first.
	Boards []string `json:"boards" yaml:"boards"`
	// Volts and Amps of the supply it needs besides the board's own 5 V; 0 for none.
	Volts int       `json:"volts,omitempty" yaml:"volts"`
	Amps  int       `json:"amps,omitempty" yaml:"amps"`
	Parts []KitPart `json:"parts" yaml:"parts"`
	Case  string    `json:"case,omitempty" yaml:"case"` // Which printed case fits (cases/).
	Buy   []Item    `json:"-" yaml:"buy"`               // What the parts do not bring along themselves.
	Build []string  `json:"build" yaml:"build"`         // What to look out for.
	// WithoutFMS is what it does while the FMS is off, asleep or out of reach.
	WithoutFMS string `json:"withoutFms" yaml:"without_fms"`
	// Recipes are the ready-made jobs and automations that fit: files of fieldctl/recipes and of automation/templates.
	Recipes []string `json:"recipes,omitempty" yaml:"recipes"`
}

// Config is what the firmware keeps in its flash.
type Config struct {
	Kind  string `json:"kind"`
	ID    string `json:"id,omitempty"` // Empty: the kind and the board's own number.
	Name  string `json:"name,omitempty"`
	Place string `json:"place,omitempty"`
	Board string `json:"board"`
	Net   string `json:"net"`
	SSID  string `json:"ssid,omitempty"`
	Pass  string `json:"pass,omitempty"`
	FMS   string `json:"fms,omitempty"`
	Port  int    `json:"port,omitempty"`
	Parts []Part `json:"parts"`
}

// Groups in the order they are shown.
var Groups = []string{"Stops and buttons", "Lights, clocks and signs", "Scoring sensors", "Things that move", "Your own"}

var all = load()

// All returns every kit, by group and then in the order of the catalog.
func All() []Kit { return all }

// Find returns the kit with an id, or nil.
func Find(id string) *Kit {
	for i := range all {
		if all[i].ID == id {
			return &all[i]
		}
	}
	return nil
}

func load() []Kit {
	entries, err := catalog.ReadDir("catalog")
	if err != nil {
		panic(err)
	}
	var kits []Kit
	for _, entry := range entries {
		data, err := catalog.ReadFile(path.Join("catalog", entry.Name()))
		if err != nil {
			panic(err)
		}
		kit, err := parse(strings.TrimSuffix(entry.Name(), ".yaml"), data)
		if err != nil {
			panic(err) // The tests read every kit, so this never reaches a user.
		}
		kits = append(kits, *kit)
	}
	slices.SortStableFunc(kits, func(a, b Kit) int {
		return slices.Index(Groups, a.Group) - slices.Index(Groups, b.Group)
	})
	return kits
}

func parse(id string, data []byte) (*Kit, error) {
	kit := Kit{ID: id}
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&kit); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if !slices.Contains(Groups, kit.Group) {
		return nil, fmt.Errorf("%s: unknown group %q", id, kit.Group)
	}
	for _, board := range kit.Boards {
		config := kit.Config(board, true)
		if err := config.Check(); err != nil && len(kit.Parts) > 0 {
			return nil, fmt.Errorf("%s on %s: %w", id, board, err)
		}
	}
	return &kit, nil
}

// Config returns the settings of the kit on a board, with or without its optional parts. The network is the board's
// usual one; its name, address and the device's place are the caller's to fill in.
func (kit *Kit) Config(board string, optional bool) Config {
	config := Config{Kind: kit.ID, Name: kit.Title, Board: board, Net: NetWifi, SSID: "network", FMS: "10.0.100.5"}
	if board == BoardEth {
		config.Net, config.SSID = NetEth, ""
	}
	for _, part := range kit.PartsOn(board, optional) {
		config.Parts = append(config.Parts, part.Part)
	}
	return config
}

// PartsOn returns the kit's parts with their pins on a board.
func (kit *Kit) PartsOn(board string, optional bool) []KitPart {
	var parts []KitPart
	for _, part := range kit.Parts {
		if part.Optional && !optional {
			continue
		}
		pins := part.Pins[board]
		if len(pins) > 0 {
			part.Pin = pins[0]
		}
		if len(pins) > 1 {
			part.Pin2 = pins[1]
		}
		parts = append(parts, part)
	}
	return parts
}
