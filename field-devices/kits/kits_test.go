package kits

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	assert.GreaterOrEqual(t, len(All()), 20)
	assert.Nil(t, Find("no-such-kit"))
	for _, kit := range All() {
		assert.Same(t, Find(kit.ID), Find(kit.ID))
		for what, text := range map[string]string{"title": kit.Title, "summary": kit.Summary, "without": kit.WithoutFMS} {
			assert.NotEmpty(t, text, kit.ID+" "+what)
		}
		assert.NotEmpty(t, kit.Build, kit.ID)
		assert.Contains(t, []string{"", PlaceStation, PlaceAlliance, PlaceField}, kit.Place, kit.ID)
		for _, board := range kit.Boards {
			if len(kit.Parts) == 0 {
				continue
			}
			for _, optional := range []bool{true, false} {
				config := kit.Config(board, optional)
				assert.Nil(t, config.Check(), kit.ID+" on "+board)
				parts := kit.PartsOn(board, optional)
				assert.NotEmpty(t, ShoppingList(&kit, board, parts))
				decoder := xml.NewDecoder(strings.NewReader(Wiring(&kit, board, parts)))
				var err error
				for err == nil {
					_, err = decoder.Token()
				}
				assert.True(t, errors.Is(err, io.EOF), "%s: %v", kit.ID, err)
			}
		}
	}
}

// A stop that one broken wire or one stuck contact can defeat is no stop.
func TestStopsFailSafe(t *testing.T) {
	stops := 0
	for _, kit := range All() {
		for _, part := range kit.Parts {
			if part.Type != "stop" {
				continue
			}
			stops++
			for board, pins := range part.Pins {
				assert.Len(t, pins, 2, "%s on %s: a stop needs both of its contacts", kit.ID, board)
			}
		}
	}
	assert.GreaterOrEqual(t, stops, 3)
}

// Whatever moves ends by itself, and a motor that runs both ways cannot be told to do both.
func TestMovingPartsEnd(t *testing.T) {
	for _, kit := range All() {
		for _, part := range kit.Parts {
			if part.Type == "relay" {
				assert.Greater(t, part.Max, 0, kit.ID+": "+part.ID+" has no longest time on")
			}
			if part.Via == "relays" {
				assert.NotEmpty(t, part.Never, kit.ID+": "+part.ID)
				assert.NotEmpty(t, part.Until, kit.ID+": "+part.ID)
			}
		}
	}
}

func TestCheck(t *testing.T) {
	good := func() Config { return Find("gate-motor").Config(BoardDevKit, true) }
	for want, change := range map[string]func(*Config){
		"kind of device":      func(c *Config) { c.Kind = "No Good" },
		"choose a board":      func(c *Config) { c.Board = "uno" },
		"no network socket":   func(c *Config) { c.Net = NetEth },
		"Wi-Fi name":          func(c *Config) { c.SSID = "" },
		"8 to 63":             func(c *Config) { c.Pass = "short" },
		"address is missing":  func(c *Config) { c.FMS = "" },
		"no parts":            func(c *Config) { c.Parts = nil },
		"used twice":          func(c *Config) { c.Parts[1].ID = "open" },
		"both use pin 16":     func(c *Config) { c.Parts[1].Pin = 16 },
		"pin 6 cannot":        func(c *Config) { c.Parts[0].Pin = 6 },
		"pin 34 cannot":       func(c *Config) { c.Parts[2].Pin = 34 },
		"no button or switch": func(c *Config) { c.Parts[0].Until = "x" },
		"no other switched":   func(c *Config) { c.Parts[0].Never = "open" },
		"closed contact":      func(c *Config) { c.Parts[2].Open = false },
		"no part of the type": func(c *Config) { c.Parts[0].Type = "laser" },
	} {
		config := good()
		change(&config)
		assert.ErrorContains(t, config.Check(), want)
	}
}

func TestPlanPicksPins(t *testing.T) {
	kit := Find("make-your-own")
	wanted := Config{Kind: "x", Board: BoardDevKit, Net: NetUSB}
	var parts []KitPart
	for _, name := range []string{"matrix", "stop", "strip", "button"} {
		part := KitPart{Part: partTypes[name].fresh}
		part.Type, part.ID = name, name
		parts = append(parts, part)
	}
	plan := kit.MakePlan(wanted, parts)
	assert.Equal(t, "", plan.Problem)
	assert.Equal(t, "make-your-own", plan.Config.Kind)
	assert.Greater(t, plan.Total, 20.0)
	// The pins that were picked stay when the plan is made again.
	assert.Equal(t, plan.Config, kit.MakePlan(wanted, plan.Parts).Config)

	wanted.Board = BoardEth
	assert.Contains(t, kit.MakePlan(wanted, parts).Problem, "ESP32 DevKit")
	many := []KitPart{}
	for range 12 {
		many = append(many, KitPart{Part: Part{Type: "button", ID: "b" + string(rune('a'+len(many)))}})
	}
	assert.Contains(t, kit.MakePlan(wanted, many).Problem, "no free pin")
}

func TestSupplies(t *testing.T) {
	strip := func(n int) []KitPart { return []KitPart{{Part: Part{Type: "strip", N: n, Limit: 0.5}}} }
	assert.Equal(t, 0, supply5V(BoardDevKit, strip(30)))
	assert.Equal(t, 2, supply5V(BoardEth, strip(30)))
	assert.Equal(t, 10, supply5V(BoardDevKit, strip(150)))
	assert.Equal(t, 44, supply5V(BoardDevKit, strip(1200)))
}

func TestFirmware(t *testing.T) {
	version, images, err := Firmware()
	assert.Nil(t, err)
	assert.NotEmpty(t, version)
	assert.Len(t, images, 4)
	for _, image := range images {
		assert.Len(t, image.Data, image.Size)
		// The board's settings and its password to the FMS live here.
		end := int(image.Offset) + image.Size
		assert.True(t, end <= 0x9000 || image.Offset >= 0xe000, image.Name)
	}
}

// TestWriteForFirmware writes every kit as firmware/test/test_firmware.py reads them: KITS_FILE=<file> go test -run Write.
func TestWriteForFirmware(t *testing.T) {
	file := os.Getenv("KITS_FILE")
	if file == "" {
		t.Skip("KITS_FILE is not set")
	}
	type entry struct {
		ID       string          `json:"id"`
		Board    string          `json:"board"`
		Config   Config          `json:"config"`
		Manifest json.RawMessage `json:"manifest"`
	}
	var entries []entry
	version, _, _ := Firmware()
	for _, kit := range All() {
		for _, board := range kit.Boards {
			if len(kit.Parts) == 0 {
				continue
			}
			config := kit.Config(board, true)
			config.ID = kit.ID + "-" + board
			entries = append(entries, entry{kit.ID, board, config, config.Manifest(version)})
		}
	}
	data, err := json.MarshalIndent(entries, "", " ")
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(file, data, 0o644))
}

// The catalog as pages for people who read the repository. After a change: UPDATE=1 go test ./field-devices/kits -run Pages
func TestPagesAreCurrent(t *testing.T) {
	for name, text := range pages() {
		file := filepath.Join("devices", name)
		if os.Getenv("UPDATE") != "" {
			assert.Nil(t, os.MkdirAll("devices", 0o755))
			assert.Nil(t, os.WriteFile(file, []byte(text), 0o644))
		}
		data, err := os.ReadFile(file)
		assert.Nil(t, err)
		assert.True(t, strings.ReplaceAll(string(data), "\r\n", "\n") == text,
			"%s is old: run UPDATE=1 go test ./field-devices/kits -run Pages", file)
	}
}

func pages() map[string]string {
	files := make(map[string]string)
	var index strings.Builder
	index.WriteString("# The ready-made devices\n\nMade from `../catalog/` by `kits_test.go`; do not edit. The setup program " +
		"shows the same and lets you change it.\nNone of them has been built yet: see [what was tried](../README.md#what-was-tried)." +
		" Prices are rough guesses to plan with.\n")
	for _, group := range Groups {
		index.WriteString("\n## " + group + "\n\n")
		for _, kit := range All() {
			if kit.Group != group {
				continue
			}
			if len(kit.Parts) == 0 {
				index.WriteString("- **" + kit.Title + "**: " + kit.Summary + "\n")
				continue
			}
			index.WriteString("- [" + kit.Title + "](" + kit.ID + ".md): " + kit.Summary + "\n")
			files[kit.ID+".md"] = page(&kit, files)
		}
	}
	files["README.md"] = index.String()
	return files
}

func page(kit *Kit, files map[string]string) string {
	var text strings.Builder
	text.WriteString("# " + kit.Title + "\n\n" + kit.Summary + "\n\n## Look out for\n\n")
	for _, line := range kit.Build {
		text.WriteString("- " + line + "\n")
	}
	if kit.Case != "" {
		text.WriteString("- Printed case: " + kit.Case + ". See [the cases](../cases/README.md).\n")
	}
	text.WriteString("\n## When the FMS is off or out of reach\n\n" + kit.WithoutFMS + "\n")
	for _, board := range kit.Boards {
		parts := kit.PartsOn(board, true)
		drawing := kit.ID + "-" + board + ".svg"
		files[drawing] = Wiring(kit, board, parts)
		name := map[string]string{BoardDevKit: "ESP32 DevKit (Wi-Fi)", BoardEth: "WT32-ETH01 (network cable)"}[board]
		text.WriteString("\n## " + name + "\n\n![Wiring](" + drawing + ")\n\n| | Buy | About |\n|---|---|---|\n")
		for _, item := range ShoppingList(kit, board, parts) {
			line := fmt.Sprintf("| %d | %s", item.Count, item.Name)
			if item.Note != "" {
				line += ". " + item.Note
			}
			text.WriteString(line + fmt.Sprintf(" | $%g |\n", item.Price*float64(item.Count)))
		}
	}
	return text.String()
}
