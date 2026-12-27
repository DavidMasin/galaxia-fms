# Printable cases for the device kits

**Nothing here has been printed yet.** The parts are checked on the computer only: each is one closed solid, fits a 256 mm printer (Bambu X1C), and clears stand-ins of the boards and contact blocks at the sizes below. Expect to correct a hole or two, so print `fit_test` first and try the real button, board, gland and insert in it.

    pip install cadquery trimesh
    python cases.py out        # one STL per part, lying the way it prints, and cases.step

All sizes are named at the top of `cases.py`.

## Parts

| For | Print | Outside size |
|---|---|---|
| Sensor, light or clock with an ESP32 DevKit | `node_base_esp32`, `node_lid`, `board_clamp` | 101 x 64 x 50 mm |
| The same with a WT32-ETH01 | `node_base_wt32`, `node_lid`, `board_clamp` | 101 x 64 x 50 mm |
| Stop buttons or a panel | `panel_base_esp32` or `panel_base_wt32`, `board_clamp`, one lid | 136 x 102 x 90 mm |
| Its lid | `panel_lid_1x22`, `_2x22` (E-stop and A-stop, 62 mm apart), `_4x22`, `_4x12`, `_plain` | |
| One gate of beam sensors | 2 x `beam_holder`, 2 x `beam_cover` | takes an edge up to about 18 mm |
| A box on a 1 inch tube or an edge | `field_clamp` | jaw 30 mm |
| 32x8 matrix | `matrix_frame`, `matrix_screen`, `matrix_back`, 2 x `matrix_foot` | 160 x 43 x 28 mm |
| Clock with big digits | 4 x `digit_body`, `_screen`, `_mask`, and 1 x `colon_body`, `_screen`, `_mask` | 440 x 170 x 22 mm |
| Unused gland holes | `gland_plug` | |

The board is held by its two short ends, because pin headers fill its long edges, so narrow and wide DevKits both fit. The pins point down, with 24 mm below the board for jumper wires. Slide the front end into the groove at the opening, centre the board, push `board_clamp` against the other end and tighten its two screws. The clamp reaches boards from 50 to 61 mm long.

## Print settings

0.4 mm nozzle, 0.2 mm layers, no supports, in the orientation of the STL.

| Part | Material | Walls | Infill |
|---|---|---|---|
| Bases, lids, clamps, feet, frame | PETG (ASA in the sun) | 4 | 20 % |
| `beam_holder`, `field_clamp` | PETG | 5 | 40 % |
| `digit_body`, `colon_body` | white PLA or PETG | 3 | 15 % |
| `digit_screen`, `colon_screen`, `matrix_screen` | white or natural | 2 | 100 % |
| `digit_mask`, `colon_mask` | matte black | 2 | 100 % |

Print the lid of an emergency stop in yellow.

## Hardware

- M3 heat-set inserts (4.6 mm outside, about 5 mm long) and M3 x 8 button head screws: 4 per lid, 2 per `board_clamp`, 2 per `beam_holder`, 2 per `field_clamp`, 4 per matrix, 4 per digit and for the colon. For screws straight into the plastic set `M3_INSERT = 2.7`.
- `beam_holder` and `field_clamp`: one M5 nut and M5 x 25 screw each, with a rubber foot or a washer. Or two 4 mm screws through the upper jaw.
- PG7 cable glands: one in the small box, up to three in the panel box. Without a gland, tie the cable to the bridge beside the hole.
- Digits: M3 x 8 screws and nuts between neighbours, two per joint.
- Matrix: 2 mm foam tape between the module and the ribs of the back.

## The big digit

Three LEDs per segment of a 60 LED/m strip (10 mm wide), so 86 LEDs for four digits and the colon. Cut the strip into 28 pieces of three and two single LEDs, and join them with short wires that pass under the light walls. Seen from the front, the strip runs as in `../firmware/src/clock_face.h`: in at the middle left, then middle, top right (upwards), top, top left (downwards), bottom left, bottom, bottom right, and out at the middle right. The colon comes between the second and third digit.

At full white 86 LEDs can draw about 5 A at 5 V. Feed the strip at both ends and limit the brightness.

## Sizes used, and how sure they are

| What | Size | Source |
|---|---|---|
| 22 mm hole | 22.5 mm (22.3 +0.4) | [Schneider XA2ES542 datasheet](https://docs.rs-online.com/e88d/A700000014718530.pdf) |
| Notch against turning | 24.1 x 3.2 mm, printed 24.3 x 3.4 | From memory of IEC 60947-5-1, no source found. **Try it in `fit_test`.** |
| Depth behind the panel | 43 mm with one layer of contacts, head 40 mm | [XB2-BS542 drawing](https://evelta.com/content/datasheets/408-XB2-BS542.pdf), and 42.7 mm in the Schneider datasheet |
| ESP32 DevKit, 30 pins | 28.2 x 51.8 mm | [measured by a Fritzing user](https://forum.fritzing.org/t/doit-esp32-devkit-v1/6158/9) |
| ESP32 DevKit, 38 pins | about 25.5 x 52 mm | [Fritzing forum](https://forum.fritzing.org/t/parts-help-esp32-devkit-v1-38-pin/29201). Wider and longer ones exist, so 28.4 x 55 mm is checked too |
| WT32-ETH01 | 60 x 25 to 26 x 17 mm | [CNX Software](https://www.cnx-software.com/2020/11/09/6-wt32-eth01-is-a-tiny-esp32-board-with-ethernet/), [Kunkune](https://kunkune.co.uk/shop/esp32-esp8266/esp32-eth01-ethernet-module-esp32wroom-32/?amp=1). No drawing found. **Measure the board**, above all how far the socket stands out |
| Beam sensor | 20 x 10 x 8 mm | [Adafruit 2168](https://www.adafruit.com/product/2168), the same for [2167](https://www.adafruit.com/product/2167). The place of the LED is not given, so the window runs along the whole sensor |
| Matrix, four blocks | 128 x 32 to 33 x 15 mm | [Makers Electronics](https://makerselectronics.com/product/max7219-module-4-in-1-8x8-led-matrix-module-red/). The pin headers at the ends are a guess |
| LED strip | 10 mm wide, 16.67 mm per LED | [Waveshare](https://www.waveshare.com/product/rgb-5050-5v-ip65-60d-1m.htm) |

A second layer of contact blocks behind the first adds about 25 mm and reaches the board. Put a second contact beside the first, or make `PANEL` deeper.

The boxes are not waterproof, and a printed case does not make a stop button a safety device: see the kit's own instructions for what the button may and may not do.
