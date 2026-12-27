// The wiring drawing of a board and its parts, made from the same settings the board gets, so that the two agree.

package kits

import (
	"fmt"
	"html"
	"strings"
)

// row is one line of a block: a terminal on its left, joined to a net, and one on its right, joined to the same line of
// what the block drives.
type row struct {
	left   string
	net    string // A pin, a supply, or empty.
	right  string
	inline string // What sits in the wire between right and far.
	far    string
	tag    string // Where a far terminal goes that no wire of this block reaches.
}

// block is one thing in the drawing, and what it drives.
type block struct {
	title string
	far   string
	rows  []row
}

const (
	rowHeight   = 24
	titleHeight = 28
	boardWidth  = 170
	railStart   = 214
	railGap     = 20
	blockX      = 340
	blockWidth  = 262
	farX        = 700
	farWidth    = 240
	drawWidth   = 960
)

// The colours of the wires. Signals take turns, so that two next to each other differ.
var (
	netColors    = map[string]string{netGround: "#1b1f23", net3V3: "#c2570c", net5V: "#cf2a2a", netExtra: "#7a1fa2"}
	signalColors = []string{"#1f6fd1", "#138a4b", "#8a6d00", "#0d8a9c", "#a0338f"}
)

// pinLabel is what is printed next to a pin.
func pinLabel(board, pin string) string {
	if board == BoardEth {
		// These four have a name of their own on the WT32-ETH01.
		if name := map[string]string{"5": "RXD", "17": "TXD", "32": "CFG", "33": "485_EN"}[pin]; name != "" {
			return name + " (IO" + pin + ")"
		}
		return "IO" + pin
	}
	switch pin {
	case "16":
		return "16 (RX2)"
	case "17":
		return "17 (TX2)"
	case "36":
		return "36 (VP)"
	case "39":
		return "39 (VN)"
	}
	return pin
}

// Wiring draws a board with parts as an SVG picture.
func Wiring(kit *Kit, board string, parts []KitPart) string {
	extra := fmt.Sprintf("%d V", max(kit.Volts, 12))
	var blocks []block
	supply := supply5V(board, parts)
	if supply > 0 {
		blocks = append(blocks, block{title: fmt.Sprintf("5 V supply, %d A", supply), rows: []row{
			{left: fmt.Sprintf("+ through a %d A fuse", supply), net: net5V}, {left: "-", net: netGround},
		}})
	}
	if usesExtra(parts) {
		amps := max(kit.Amps, 2)
		blocks = append(blocks, block{title: fmt.Sprintf("%s supply, %d A", extra, amps), rows: []row{
			{left: fmt.Sprintf("+ through a %d A fuse", amps), net: netExtra}, {left: "-", net: netGround},
		}})
	}
	for _, part := range parts {
		blocks = append(blocks, partTypes[part.Type].wiring(part, extra)...)
	}

	used := make(map[string]bool)
	for _, one := range blocks {
		for _, row := range one.rows {
			used[row.net] = true
		}
	}
	var rails []string
	for _, net := range []string{netGround, net3V3, net5V, netExtra} {
		if used[net] {
			rails = append(rails, net)
		}
	}
	railX := make(map[string]int)
	for i, net := range rails {
		railX[net] = railStart + i*railGap
	}

	var wires, shapes strings.Builder
	text := func(x, y int, anchor, style, words string) {
		fmt.Fprintf(&shapes, `<text x="%d" y="%d" text-anchor="%s" class="%s">%s</text>`+"\n", x, y, anchor, style,
			html.EscapeString(words))
	}
	dot := func(x, y int, color string) {
		fmt.Fprintf(&shapes, `<circle cx="%d" cy="%d" r="4" fill="%s"/>`+"\n", x, y, color)
	}
	wire := func(x1, x2, y int, color string) {
		// A white edge shows that a wire passes over another one without touching it.
		fmt.Fprintf(&wires, `<path d="M%d %dH%d" stroke="#fff" stroke-width="7"/><path d="M%d %dH%d" stroke="%s" `+
			`stroke-width="2.5"/>`+"\n", x1, y, x2, x1, y, x2, color)
	}

	top := 20
	boardRight := 20 + boardWidth
	y := top + titleHeight + rowHeight/2
	// The board's own supply pins come first, then each signal beside the part it goes to.
	railEnd := make(map[string]int)
	railTop := make(map[string]int)
	for _, net := range rails {
		if net == netExtra || net == net5V && supply == 0 && board == BoardEth {
			continue
		}
		label := map[string]string{netGround: "GND", net3V3: "3V3", net5V: "5V (VIN)"}[net]
		if board == BoardEth && net == net5V {
			label = "5V"
		}
		text(boardRight-10, y+5, "end", "t", label)
		dot(boardRight, y, netColors[net])
		wire(boardRight, railX[net], y, netColors[net])
		railTop[net], railEnd[net] = y, y
		y += rowHeight
	}
	if supply == 0 {
		text(30, y+5, "start", "s", "USB charger, 5 V 2 A")
		y += rowHeight
	}
	y += 6
	signal := 0
	var dots []func()
	for _, one := range blocks {
		blockTop := y
		farTop, farBottom := -1, 0
		text(blockX+10, blockTop+19, "start", "h", one.title)
		y = blockTop + titleHeight + rowHeight/2
		for _, line := range one.rows {
			at := y
			color := netColors[line.net]
			if line.left != "" {
				text(blockX+12, at+5, "start", "t", line.left)
			}
			switch {
			case line.net == "" && line.tag != "" && line.far == "":
				wire(blockX-70, blockX, at, "#1b1f23")
				text(blockX-74, at+5, "end", "s", line.tag)
				dot(blockX, at, "#1b1f23")
			case line.net == "":
			case color != "":
				wire(railX[line.net], blockX, at, color)
				x, net := railX[line.net], line.net
				dots = append(dots, func() { dot(x, at, netColors[net]); dot(blockX, at, netColors[net]) })
				if railTop[net] == 0 {
					railTop[net] = at
				}
				railEnd[net] = at
			default:
				color = signalColors[signal%len(signalColors)]
				signal++
				shade, pin := color, line.net
				wire(boardRight, blockX, at, color)
				dots = append(dots, func() { dot(boardRight, at, shade); dot(blockX, at, shade) })
				text(boardRight-10, at+5, "end", "b", pinLabel(board, pin))
			}
			if line.right != "" {
				text(blockX+blockWidth-12, at+5, "end", "t", line.right)
			}
			if line.far != "" {
				if farTop < 0 {
					farTop = at - rowHeight/2
				}
				farBottom = at + rowHeight/2
				text(farX+12, at+5, "start", "t", line.far)
				shade := color
				if shade == "" || line.right != "" && netColors[line.net] != "" {
					shade = "#5b6770"
				}
				switch {
				case line.right != "":
					wire(blockX+blockWidth, farX, at, shade)
					dots = append(dots, func() { dot(blockX+blockWidth, at, shade); dot(farX, at, shade) })
					if line.inline != "" {
						middle := (blockX + blockWidth + farX) / 2
						dots = append(dots, func() {
							fmt.Fprintf(&shapes, `<rect x="%d" y="%d" width="62" height="18" rx="4" class="c"/>`+"\n",
								middle-31, at-9)
							text(middle, at+4, "middle", "s", line.inline)
						})
					}
				case line.tag != "":
					shade = netColors[line.tag]
					wire(farX-26, farX, at, shade)
					text(farX-30, at+5, "end", "s", line.tag)
					dots = append(dots, func() { dot(farX, at, shade) })
				}
			}
			y += rowHeight
		}
		bottom := y - rowHeight/2 + 6
		fmt.Fprintf(&wires, `<rect x="%d" y="%d" width="%d" height="%d" rx="8" class="c"/>`+"\n", blockX, blockTop,
			blockWidth, bottom-blockTop)
		if farTop >= 0 {
			// The title of what is driven stands beside the block's own.
			fmt.Fprintf(&wires, `<rect x="%d" y="%d" width="%d" height="%d" rx="8" class="c"/>`+"\n", farX, blockTop,
				farWidth, farBottom-blockTop+6)
			text(farX+10, blockTop+19, "start", "h", one.far)
		}
		y = bottom + 16
	}
	height := y + 4
	for _, draw := range dots {
		draw()
	}

	var out strings.Builder
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="Wiring of %s">`+
		"\n", drawWidth, height, html.EscapeString(kit.Title))
	out.WriteString(`<style>text{font-family:Rubik,"Segoe UI",system-ui,sans-serif;fill:#0b1013}.t{font-size:13px}` +
		`.b{font-size:14px;font-weight:700}.h{font-size:14px;font-weight:600}.s{font-size:12px;fill:#4b5d66}` +
		`.c{fill:#f3f6f7;stroke:#738690;stroke-width:1.5}</style>` + "\n")
	fmt.Fprintf(&out, `<rect width="%d" height="%d" fill="#fff"/>`+"\n", drawWidth, height)
	name := "ESP32 DevKit"
	if board == BoardEth {
		name = "WT32-ETH01"
	}
	fmt.Fprintf(&out, `<rect x="20" y="%d" width="%d" height="%d" rx="8" class="c"/>`+"\n", top, boardWidth, height-top-20)
	fmt.Fprintf(&out, `<text x="30" y="%d" class="h">%s</text>`+"\n", top+19, name)
	for _, net := range rails {
		if railEnd[net] > railTop[net] {
			fmt.Fprintf(&out, `<path d="M%d %dV%d" stroke="%s" stroke-width="2.5"/>`+"\n", railX[net], railTop[net],
				railEnd[net], netColors[net])
		}
	}
	out.WriteString(wires.String())
	out.WriteString(shapes.String())
	out.WriteString("</svg>\n")
	return out.String()
}
