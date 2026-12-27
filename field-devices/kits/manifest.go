// The manifest a board with these settings sends to the FMS, as firmware/src/parts.cpp and the Arduino SDK make it.

package kits

import "encoding/json"

// sdkName is the SDK the firmware is built with (sdk/arduino/src/Galaxia.h).
const sdkName = "galaxia-arduino/0.2.0"

type manifest struct {
	Proto    int       `json:"proto"`
	ID       string    `json:"id"`
	Name     string    `json:"name,omitempty"`
	Firmware string    `json:"fw,omitempty"`
	SDK      string    `json:"sdk"`
	Board    string    `json:"board"`
	Kind     string    `json:"kind,omitempty"`
	Place    string    `json:"place,omitempty"`
	OTA      bool      `json:"ota"`
	Channels []channel `json:"channels"`
}

type channel struct {
	ID       string `json:"id"`
	Dir      string `json:"dir"`
	Type     string `json:"type"`
	Name     string `json:"name,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Min      *int   `json:"min,omitempty"`
	Max      *int   `json:"max,omitempty"`
	Job      string `json:"job,omitempty"`
	Offline  string `json:"offline,omitempty"`
	Safety   bool   `json:"safety,omitempty"`
	Pixels   int    `json:"pixels,omitempty"`
	Moving   bool   `json:"moving,omitempty"`
	MaxOnMs  int    `json:"max_on_ms,omitempty"`
	MinOffMs int    `json:"min_off_ms,omitempty"`
}

// Manifest returns the JSON a board with these settings and this version of the firmware introduces itself with. The
// settings have to have an id; the board makes one of the kind and its own number when they have none.
func (config *Config) Manifest(firmware string) []byte {
	board := "ESP32 DevKit"
	if config.Board == BoardEth {
		board = "ESP32 with a network socket"
	}
	message := manifest{
		Proto: 1, ID: config.ID, Name: config.Name, Firmware: firmware, SDK: sdkName, Board: board, Kind: config.Kind,
		Place: config.Place, OTA: true, Channels: []channel{},
	}
	if message.Name == "" {
		message.Name = message.ID
	}
	for _, part := range config.Parts {
		if one := part.channel(); one.Type != "" {
			message.Channels = append(message.Channels, one)
		}
	}
	data, _ := json.Marshal(message) // Strings, numbers and booleans only: this cannot fail.
	return data
}

// channel is the channel a part makes. A battery makes none: its level is in the board's status.
func (part Part) channel() channel {
	one := channel{ID: part.ID, Name: part.Name, Job: part.Job, Dir: "in"}
	switch part.Type {
	case "stop":
		one.Type, one.Safety = "digital", true
	case "button":
		one.Type = "digital"
	case "counter":
		one.Type = "counter"
	case "scale":
		one.Type = "analog"
	case "tag":
		one.Type = "text"
	case "distance":
		low, high := 0, 2000
		one.Type, one.Unit, one.Min, one.Max = "analog", "mm", &low, &high
	case "lamp":
		one.Dir, one.Type = "out", "digital"
	case "relay":
		one.Dir, one.Type, one.Moving, one.MaxOnMs, one.MinOffMs = "out", "relay", part.Moving, part.Max, part.Rest
	case "servo":
		one.Dir, one.Type, one.Moving, one.Offline = "out", "pwm", true, "keep"
	case "strip":
		one.Dir, one.Type, one.Pixels = "out", "led_strip", part.N
	case "matrix", "digits":
		one.Dir, one.Type = "out", "display"
	}
	return one
}
