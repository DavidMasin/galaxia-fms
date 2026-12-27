// The firmware's own rules for its settings (firmware/src/settings.cpp and parts.cpp), so that a mistake shows before a
// board is touched. The board checks everything again and has the last word.

package kits

import (
	"fmt"
	"regexp"
	"slices"
)

const maxParts = 16

var (
	validID      = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	validChannel = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	// Pins that can read, and with 34 and up left out, drive. The network board gave many away to its network chip.
	readPins = map[string][]int{
		BoardDevKit: {25, 26, 27, 14, 32, 33, 13, 16, 17, 4, 21, 22, 19, 18, 23, 34, 35, 36, 39},
		BoardEth:    {4, 14, 32, 33, 17, 5, 15, 35, 36, 39},
	}
)

func canDrive(board string, pin int) bool {
	return pin < 34 && slices.Contains(readPins[board], pin) || board == BoardDevKit && pin == 5
}

func canRead(board string, pin int) bool { return slices.Contains(readPins[board], pin) }

// partPins returns every pin a part takes, the fixed ones of its bus included.
func partPins(part Part) []int {
	pins := []int{part.Pin}
	if part.Pin2 != 0 {
		pins = append(pins, part.Pin2)
	}
	switch part.Type {
	case "matrix":
		pins = append(pins, 23, 18)
	case "tag":
		pins = append(pins, 18, 19, 23)
	}
	return pins
}

// Check says what is wrong with the settings, in words for the person who chose them.
func (config *Config) Check() error {
	if !validID.MatchString(config.Kind) {
		return fmt.Errorf("the kind of device is missing or not a valid name")
	}
	if config.ID != "" && (!validID.MatchString(config.ID) || config.ID == "plc" || config.ID == "inline") {
		return fmt.Errorf("the id must be 1 to 40 lowercase letters, digits and dashes")
	}
	if len(config.Name) > 60 {
		return fmt.Errorf("the name is longer than 60 characters")
	}
	if config.Board != BoardDevKit && config.Board != BoardEth {
		return fmt.Errorf("choose a board")
	}
	switch config.Net {
	case NetWifi:
		if config.SSID == "" || len(config.SSID) > 32 {
			return fmt.Errorf("the Wi-Fi name is missing or too long")
		}
		if config.Pass != "" && (len(config.Pass) < 8 || len(config.Pass) > 63) {
			return fmt.Errorf("a Wi-Fi password has 8 to 63 characters")
		}
	case NetEth:
		if config.Board != BoardEth {
			return fmt.Errorf("this board has no network socket")
		}
	case NetUSB:
	default:
		return fmt.Errorf("choose how the board reaches the FMS")
	}
	if config.Net != NetUSB && (config.FMS == "" || len(config.FMS) > 60) {
		return fmt.Errorf("the FMS's address is missing")
	}
	if len(config.Parts) == 0 {
		return fmt.Errorf("there are no parts on this board")
	}
	if len(config.Parts) > maxParts {
		return fmt.Errorf("a board has at most %d parts", maxParts)
	}
	used := make(map[int]string)
	ids := make(map[string]string)
	single := make(map[string]bool)
	for _, part := range config.Parts {
		kind, ok := partTypes[part.Type]
		if !ok {
			return fmt.Errorf("there is no part of the type %q", part.Type)
		}
		label := part.Name
		if label == "" {
			label = part.ID
		}
		if part.Type != "battery" {
			if !validChannel.MatchString(part.ID) {
				return fmt.Errorf("%q: a part's id is 1 to 32 lowercase letters, digits and underscores", label)
			}
			if ids[part.ID] != "" {
				return fmt.Errorf("the id %q is used twice", part.ID)
			}
			ids[part.ID] = part.Type
		}
		if kind.single {
			if single[part.Type] {
				return fmt.Errorf("a board can have only one part like %q", label)
			}
			single[part.Type] = true
		}
		if config.Board == BoardEth && kind.devkitOnly {
			return fmt.Errorf("%s: the network board has no free pins for this; use the ESP32 DevKit", label)
		}
		if err := kind.checkPins(config.Board, part); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		for _, pin := range partPins(part) {
			if other := used[pin]; other != "" {
				return fmt.Errorf("%s and %s both use pin %d", other, label, pin)
			}
			used[pin] = label
		}
		if kind.maxN > 0 && (part.N < 1 || part.N > kind.maxN) {
			return fmt.Errorf("%s: the number has to be 1 to %d", label, kind.maxN)
		}
	}
	open := make(map[string]bool)
	for _, part := range config.Parts {
		open[part.ID] = part.Open
	}
	for _, part := range config.Parts {
		if part.Until != "" && ids[part.Until] == "button" && !open[part.Until] {
			return fmt.Errorf("%s: the switch that stops it has to be on its closed contact", part.ID)
		}
		if part.Until != "" && ids[part.Until] != "button" {
			return fmt.Errorf("%s: there is no button or switch called %q", part.ID, part.Until)
		}
		if part.Never != "" && (ids[part.Never] != "relay" || part.Never == part.ID) {
			return fmt.Errorf("%s: there is no other switched output called %q", part.ID, part.Never)
		}
	}
	return nil
}

// FreePins picks pins for a new part of a type among those the others left, or says that there are none.
func FreePins(board string, parts []Part, partType string) ([]int, error) {
	used := make(map[int]bool)
	for _, part := range parts {
		for _, pin := range partPins(part) {
			used[pin] = true
		}
	}
	kind, ok := partTypes[partType]
	if !ok {
		return nil, fmt.Errorf("there is no part of the type %q", partType)
	}
	if partType == "matrix" || partType == "tag" {
		// The bus of these two has fixed pins, which another part may already have.
		for _, pin := range partPins(Part{Type: partType})[1:] {
			if used[pin] {
				return nil, fmt.Errorf("another part uses pin %d, which this one needs", pin)
			}
			used[pin] = true
		}
	}
	var pins []int
	candidates := append(slices.Clone(readPins[board]), 5)
	for len(pins) < kind.pins {
		found := false
		for _, pin := range candidates {
			part := Part{Type: partType, Pin: pin, Pin2: pin}
			if used[pin] || kind.checkPins(board, part) != nil {
				continue
			}
			used[pin], found = true, true
			pins = append(pins, pin)
			break
		}
		if !found {
			return nil, fmt.Errorf("there is no free pin left on this board")
		}
	}
	return pins, nil
}
