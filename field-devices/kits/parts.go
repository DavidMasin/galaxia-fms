// The kinds of part a board can have: which pins they take, how they are wired and what to buy for them.

package kits

import (
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Item is one line of a parts list.
type Item struct {
	Name  string  `json:"name" yaml:"name"`
	Count int     `json:"count" yaml:"count"`
	Price float64 `json:"price" yaml:"price"` // A rough price of one in US dollars, to plan with.
	Note  string  `json:"note,omitempty" yaml:"note"`
}

// partType is what is the same for every part of a kind.
type partType struct {
	title      string // For "add a part".
	about      string
	pins       int
	maxN       int // Highest n, for parts that have one.
	single     bool
	devkitOnly bool
	fresh      Part // A new part of the kind, for "make your own".
	via        string
	checkPins  func(board string, part Part) error
	wiring     func(part KitPart, volts string) []block
	buy        func(part KitPart, volts int) []Item
}

// Nets of the drawing besides the pins.
const (
	netGround = "GND"
	net3V3    = "3.3 V"
	net5V     = "5 V"
	netExtra  = "+" // The kit's other supply.
)

func pinNet(pin int) string { return strconv.Itoa(pin) }

func wrongPin(pin int) error { return fmt.Errorf("pin %d cannot be used for this on this board", pin) }

func inputPins(board string, part Part) error {
	for _, pin := range []int{part.Pin, part.Pin2} {
		// Pins 34 and up have no pull-up of their own, so a button there would read noise.
		if pin != 0 && (!canRead(board, pin) || pin >= 34) {
			return wrongPin(pin)
		}
	}
	if part.Pin == 0 {
		return wrongPin(0)
	}
	return nil
}

func outputPins(board string, part Part) error {
	if !canDrive(board, part.Pin) {
		return wrongPin(part.Pin)
	}
	if part.Pin2 != 0 && !canDrive(board, part.Pin2) {
		return wrongPin(part.Pin2)
	}
	return nil
}

func twoOutputPins(board string, part Part) error {
	if !canDrive(board, part.Pin2) {
		return wrongPin(part.Pin2)
	}
	return outputPins(board, part)
}

var mosfet = Item{
	Name: "MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal)", Count: 1, Price: 2,
	Note: "Not an IRF520 module: it needs 10 V on its gate. A relay board works too if it has VCC and JD-VCC apart: " +
		"VCC on 3.3 V, JD-VCC on 5 V. Tick \"turns on with a low signal\" for it.",
}

var shifter = Item{
	Name: "74AHCT125 level shifter", Count: 1, Price: 2,
	Note: "The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board.",
}

var partTypes = map[string]partType{
	"stop": {
		title: "Stop button", about: "A latching mushroom button with two contacts. A cut or crushed cable stops too.",
		pins: 2, checkPins: inputPins, fresh: Part{Name: "Stop button", Job: "estop"},
		wiring: func(part KitPart, _ string) []block {
			rows := []row{
				{left: "Closed contact (NC) 1", net: pinNet(part.Pin)}, {left: "Closed contact (NC) 2", net: netGround},
			}
			if part.Pin2 != 0 {
				rows = append(rows, row{left: "Open contact (NO) 3", net: pinNet(part.Pin2)},
					row{left: "Open contact (NO) 4", net: netGround})
			}
			return []block{{title: part.Name, rows: rows}}
		},
		buy: func(part KitPart, _ int) []Item {
			color := "red mushroom head on a yellow background"
			if part.Job == "astop" {
				color = "black or blue mushroom head, so that nobody takes it for the E-stop"
			}
			return []Item{{
				Name:  "22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact",
				Count: 1, Price: 8, Note: "For \"" + part.Name + "\": " + color + ".",
			}}
		},
	},
	"button": {
		title: "Button or switch", about: "A push button, a limit switch, a reed contact: anything that closes a contact.",
		pins: 1, checkPins: inputPins, fresh: Part{Name: "Button"},
		wiring: func(part KitPart, _ string) []block {
			if part.Open {
				return []block{{title: part.Name, rows: []row{
					{left: "Closed contact (NC)", net: pinNet(part.Pin)}, {left: "Common (C)", net: netGround},
				}}}
			}
			return []block{{title: part.Name, rows: []row{
				{left: "Contact 1 (NO)", net: pinNet(part.Pin)}, {left: "Contact 2 (C)", net: netGround},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			if part.Load != "" {
				return []Item{{Name: part.Load, Count: 1, Price: 4, Note: "For \"" + part.Name + "\"."}}
			}
			return []Item{{Name: "Push button with an open (NO) contact", Count: 1, Price: 4, Note: "For \"" + part.Name + "\"."}}
		},
	},
	"counter": {
		title: "Counter", about: "A beam that a game piece breaks. The board counts, so none is missed.",
		pins: 1, checkPins: inputPins, fresh: Part{Name: "Counter", Job: "count"},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: part.Name + " (receiver)", rows: []row{
				{left: "Red", net: net3V3}, {left: "White (signal)", net: pinNet(part.Pin)}, {left: "Black", net: netGround},
			}}, {title: part.Name + " (sender)", rows: []row{
				{left: "Red", net: net3V3}, {left: "Black", net: netGround},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{
				Name: "Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike)", Count: 1, Price: 6,
				Note: "For \"" + part.Name + "\". Reaches about 50 cm. A sensor that puts out 5 V or more needs an " +
					"optocoupler: the board's pins take 3.3 V.",
			}}
		},
	},
	"lamp": {
		title: "Lamp", about: "A light that is on or off: a small LED, or a 12 or 24 V lamp through a switch module.",
		pins: 1, checkPins: outputPins, fresh: Part{Name: "Lamp", Job: "lamp"}, via: "led",
		wiring: switched, buy: buySwitched,
	},
	"relay": {
		title: "Switched output", about: "A horn, a motor, a solenoid. It goes off by itself when the FMS is gone.",
		pins: 1, checkPins: outputPins, fresh: Part{Name: "Switch", Job: "pulse", Moving: true, Max: 5000}, via: "mosfet",
		wiring: switched, buy: buySwitched,
	},
	"servo": {
		title: "Servo", about: "Turns to a position and stays there, also when the FMS is gone.", single: true,
		pins: 1, checkPins: outputPins, fresh: Part{Name: "Servo", Min: 1000, Max: 2000},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: part.Name, rows: []row{
				{left: "Signal (white or yellow)", net: pinNet(part.Pin)}, {left: "+ (red)", net: net5V},
				{left: "- (black or brown)", net: netGround},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{Name: "Metal gear servo for 5 V, 20 kg cm", Count: 1, Price: 15, Note: "For \"" + part.Name + "\"."}}
		},
	},
	"strip": {
		title: "LED strip", about: "WS2812B LEDs that show colours, bars and patterns from the Lighting page.",
		pins: 1, maxN: 600, checkPins: outputPins, fresh: Part{Name: "LED strip", Job: "lights", N: 60, Limit: 0.5},
		wiring: func(part KitPart, _ string) []block {
			return ledBlocks(part, fmt.Sprintf("LED strip, %d LEDs", part.N))
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{
				{Name: "WS2812B LED strip, 5 V, 60 LEDs a metre", Count: (part.N + 299) / 300, Price: 25,
					Note: fmt.Sprintf("%d LEDs for \"%s\"; sold in rolls of 5 m.", part.N, part.Name)},
				shifter, {Name: "330 ohm resistor", Count: 1, Price: 0.1, Note: "In the strip's data wire, at the strip."},
				{Name: "1000 uF capacitor, 10 V or more", Count: 1, Price: 0.5, Note: "Across 5 V and GND where the strip starts."},
			}
		},
	},
	"matrix": {
		title: "Clock or sign, 8 x 32 dots", about: "MAX7219 blocks, 10 to 13 cm wide for four. Good for a table.",
		pins: 1, maxN: 16, single: true, devkitOnly: true, checkPins: outputPins,
		fresh: Part{Name: "Match clock", N: 4, Show: "clock"},
		wiring: func(part KitPart, _ string) []block {
			signals := []row{
				{left: "1A in", net: "23", right: "1Y out", far: "DIN"}, {left: "2A in", net: pinNet(part.Pin), right: "2Y out", far: "CS"},
				{left: "3A in", net: "18", right: "3Y out", far: "CLK"},
			}
			rows := append(signals, row{left: "VCC", net: net5V, far: "VCC", tag: net5V},
				row{left: "GND, 1OE, 2OE, 3OE", net: netGround, far: "GND", tag: netGround})
			return []block{{title: "74AHCT125 level shifter", far: fmt.Sprintf("%s, %d blocks", part.Name, part.N), rows: rows}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{
				Name: "MAX7219 LED matrix, 4 blocks in a row (FC-16)", Count: (part.N + 3) / 4, Price: 7,
				Note: "For \"" + part.Name + "\". Blocks chain from DOUT to DIN.",
			}, shifter}
		},
	},
	"digits": {
		title: "Big digits", about: "Four large digits made of one LED strip, for a clock the whole hall can read.",
		pins: 1, maxN: 10, checkPins: outputPins, fresh: Part{Name: "Big clock", N: 3, Show: "clock", Limit: 0.5},
		wiring: func(part KitPart, _ string) []block {
			return ledBlocks(part, fmt.Sprintf("Four digits, %d LEDs", digitLeds(part.N)))
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{
				{Name: "WS2812B LED strip, 5 V, 60 LEDs a metre", Count: 1, Price: 25,
					Note: fmt.Sprintf("%d LEDs: 7 pieces of %d for each digit and 2 for the colon.", digitLeds(part.N), part.N)},
				shifter, {Name: "330 ohm resistor", Count: 1, Price: 0.1, Note: "In the data wire, at the first LED."},
				{Name: "1000 uF capacitor, 10 V or more", Count: 1, Price: 0.5, Note: "Across 5 V and GND where the strip starts."},
			}
		},
	},
	"scale": {
		title: "Scale", about: "A load cell that weighs what lies on it.", single: true,
		pins: 2, fresh: Part{Name: "Weight", Job: "measure"},
		checkPins: func(board string, part Part) error {
			if !canRead(board, part.Pin) {
				return wrongPin(part.Pin)
			}
			if !canDrive(board, part.Pin2) {
				return wrongPin(part.Pin2)
			}
			return nil
		},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: "HX711 amplifier", far: part.Name + " (load cell)", rows: []row{
				{left: "VCC", net: net3V3, right: "E+", far: "Red"}, {left: "GND", net: netGround, right: "E-", far: "Black"},
				{left: "DT", net: pinNet(part.Pin), right: "A-", far: "White"},
				{left: "SCK", net: pinNet(part.Pin2), right: "A+", far: "Green"},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{
				Name: "Bar load cell with an HX711 amplifier board", Count: 1, Price: 9,
				Note: "For \"" + part.Name + "\". Pick one for about twice the heaviest load.",
			}}
		},
	},
	"tag": {
		title: "Tag reader", about: "Reads a tag held within about 3 cm, for a game piece or a token.", single: true,
		devkitOnly: true, pins: 2, checkPins: twoOutputPins, fresh: Part{Name: "Tag reader", Job: "read_option"},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: part.Name + " (RC522)", rows: []row{
				{left: "3.3V", net: net3V3}, {left: "RST", net: pinNet(part.Pin2)}, {left: "GND", net: netGround},
				{left: "MISO", net: "19"}, {left: "MOSI", net: "23"}, {left: "SCK", net: "18"}, {left: "SDA (SS)", net: pinNet(part.Pin)},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{Name: "RC522 reader module", Count: 1, Price: 4, Note: "For \"" + part.Name + "\". 3.3 V only."},
				{Name: "13.56 MHz tags (MIFARE Classic or NTAG), pack of 10", Count: 1, Price: 6}}
		},
	},
	"distance": {
		title: "Distance sensor", about: "Measures up to about 1.2 m with light.", single: true,
		pins: 2, checkPins: twoOutputPins, fresh: Part{Name: "Distance", Job: "measure"},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: part.Name + " (VL53L0X)", rows: []row{
				{left: "VIN", net: net3V3}, {left: "GND", net: netGround}, {left: "SDA", net: pinNet(part.Pin)},
				{left: "SCL", net: pinNet(part.Pin2)},
			}}}
		},
		buy: func(part KitPart, _ int) []Item {
			return []Item{{Name: "VL53L0X distance sensor board", Count: 1, Price: 6, Note: "For \"" + part.Name + "\"."}}
		},
	},
	"battery": {
		title: "Battery level", about: "Shows how full a battery is on the FMS's page.", single: true, pins: 1,
		fresh: Part{Name: "Battery", Full: 2100, Empty: 1650},
		checkPins: func(board string, part Part) error {
			if part.Pin < 32 || !canRead(board, part.Pin) {
				return wrongPin(part.Pin)
			}
			return nil
		},
		wiring: func(part KitPart, _ string) []block {
			return []block{{title: "Two 100 kohm resistors", rows: []row{
				{left: "Battery + to first one", net: "", tag: "Battery +"}, {left: "Where they meet", net: pinNet(part.Pin)},
				{left: "End of the second one", net: netGround},
			}}}
		},
		buy: func(KitPart, int) []Item {
			return []Item{{Name: "100 kohm resistor", Count: 2, Price: 0.1,
				Note: "Halve the voltage of one lithium cell (4.2 V at most). A higher voltage would break the pin."}}
		},
	},
}

// digitLeds is the number of LEDs of four digits and a colon (firmware/src/clock_face.h).
func digitLeds(perSegment int) int { return 4*7*perSegment + 2 }

func ledBlocks(part KitPart, strip string) []block {
	return []block{{title: "74AHCT125 level shifter", far: strip, rows: []row{
		{left: "1A in", net: pinNet(part.Pin), right: "1Y out", far: "DIN", inline: "330 ohm"},
		{left: "VCC", net: net5V, far: "5 V", tag: net5V},
		{left: "GND and 1OE", net: netGround, far: "GND", tag: netGround},
	}}}
}

func switched(part KitPart, volts string) []block {
	load := part.Load
	if load == "" {
		load = part.Name
	}
	if part.Via == "led" {
		return []block{{title: "330 ohm resistor", far: load, rows: []row{
			{left: "One end", net: pinNet(part.Pin), right: "Other end", far: "LED + (long leg)"},
			{far: "LED - (short leg)", tag: netGround},
		}}}
	}
	if part.Via == "relays" {
		// Two change-over relays turn a motor both ways. With both off, both of its wires are on the - side: it brakes.
		return []block{{title: "Relay for " + part.Name, far: "Motor", rows: []row{
			{left: "IN", net: pinNet(part.Pin)}, {left: "VCC", net: net3V3}, {left: "JD-VCC (jumper off)", net: net5V},
			{left: "GND", net: netGround}, {left: "NO", net: netExtra}, {left: "NC", net: netGround},
			{right: "COM", far: "Wire for " + part.Name},
		}}}
	}
	rows := []row{
		{left: "Signal (TRIG or PWM)", net: pinNet(part.Pin)}, {left: "GND (signal side)", net: netGround},
		{left: "VIN+", net: netExtra, right: "OUT+", far: "+"}, {left: "VIN-", net: netGround, right: "OUT-", far: "-"},
	}
	if part.Type == "relay" {
		rows = append(rows, row{far: "Diode 1N5822: ring to +"})
	}
	return []block{{title: "MOSFET switch for " + part.Name, far: load, rows: rows}}
}

func buySwitched(part KitPart, volts int) []Item {
	if part.Via == "led" {
		return []Item{{Name: "LED with a 330 ohm resistor", Count: 1, Price: 0.3, Note: "For \"" + part.Name + "\"."}}
	}
	if part.Via == "relays" {
		return []Item{{Name: "Relay board, 5 V, with VCC and JD-VCC apart and an optocoupler", Count: 1, Price: 3,
			Note: "One relay for \"" + part.Name + "\". Take the jumper between VCC and JD-VCC off, or 5 V reaches the pin."}}
	}
	items := []Item{mosfet}
	if part.Load != "" {
		items = append(items, Item{Name: part.Load, Count: 1, Price: 12, Note: "For \"" + part.Name + "\"."})
	}
	if part.Type == "relay" {
		items = append(items, Item{Name: "1N5822 diode (3 A)", Count: 1, Price: 0.3,
			Note: "Across every coil or motor, with its ring to +. Without it the switch module dies soon."})
	}
	return items
}

// amps5V is what the parts take from the 5 V supply at the most, the board included.
func amps5V(parts []KitPart) float64 {
	amps := 0.5
	for _, part := range parts {
		limit := part.Limit
		if limit == 0 {
			limit = 0.5
		}
		switch part.Type {
		case "strip":
			amps += float64(part.N) * 0.06 * limit
		case "digits":
			amps += float64(digitLeds(part.N)) * 0.06 * limit
		case "matrix":
			amps += float64(part.N) * 0.2
		case "servo":
			amps += 2.5
		}
	}
	return amps
}

// supply5V is the size of the 5 V supply to buy, in amps; 0 when a USB charger does.
func supply5V(board string, parts []KitPart) int {
	amps := amps5V(parts)
	if amps <= 1.5 && board == BoardDevKit {
		return 0
	}
	sizes := []int{2, 3, 5, 10, 15, 20, 30, 40}
	i := slices.IndexFunc(sizes, func(size int) bool { return float64(size) >= amps*1.2 })
	if i < 0 {
		return int(math.Ceil(amps * 1.2))
	}
	return sizes[i]
}

// ShoppingList is everything to buy for a board with these parts.
func ShoppingList(kit *Kit, board string, parts []KitPart) []Item {
	var items []Item
	add := func(more ...Item) {
		for _, item := range more {
			same := slices.IndexFunc(items, func(one Item) bool { return one.Name == item.Name && item.Note == one.Note })
			switch {
			case same < 0:
				items = append(items, item)
			case item.Name != shifter.Name:
				items[same].Count += item.Count
			}
		}
	}
	if board == BoardEth {
		add(Item{Name: "WT32-ETH01 board", Count: 1, Price: 12, Note: "An ESP32 with a network socket."},
			Item{Name: "USB to serial adapter, 3.3 V (CP2102 or CH340)", Count: 1, Price: 5,
				Note: "This board has no USB socket. Only to load the firmware; one adapter does for all boards."},
			Item{Name: "Network cable to the field's switch", Count: 1, Price: 6})
	} else {
		add(Item{Name: "ESP32 DevKit board (ESP32-WROOM-32)", Count: 1, Price: 7,
			Note: "The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins."},
			Item{Name: "USB cable that carries data", Count: 1, Price: 4})
	}
	if size := supply5V(board, parts); size > 0 {
		add(Item{Name: fmt.Sprintf("5 V supply, %d A", size), Count: 1, Price: 8 + float64(size)*1.2,
			Note: "Feeds the board and the parts on 5 V."})
		add(Item{Name: fmt.Sprintf("Fuse holder with a %d A fuse", size), Count: 1, Price: 2, Note: "In the + wire of the 5 V supply."})
	} else {
		add(Item{Name: "USB charger, 5 V 2 A", Count: 1, Price: 8, Note: "Feeds the board."})
	}
	for _, part := range parts {
		add(partTypes[part.Type].buy(part, kit.Volts)...)
	}
	if usesExtra(parts) {
		volts, amps := max(kit.Volts, 12), max(kit.Amps, 2)
		add(Item{Name: fmt.Sprintf("%d V supply, %d A", volts, amps), Count: 1, Price: 8 + float64(amps)*2, Note: "For what the switches switch."},
			Item{Name: fmt.Sprintf("Fuse holder with a %d A fuse", amps), Count: 1, Price: 2,
				Note: fmt.Sprintf("In the + wire of the %d V supply.", volts)})
	}
	for _, item := range kit.Buy {
		add(item)
	}
	return items
}

func usesExtra(parts []KitPart) bool {
	return slices.ContainsFunc(parts, func(part KitPart) bool {
		return (part.Type == "lamp" || part.Type == "relay") && part.Via != "led"
	})
}
