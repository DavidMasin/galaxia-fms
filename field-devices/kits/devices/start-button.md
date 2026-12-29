# Start button

A big green button for the head referee. It says that the field is clear, or starts the match.

## Look out for

- As delivered it only says "ready". Turn on "Require the start button" in the FMS under Settings, Field.
- To make it start the match itself, give it the job "Start the match" on the FMS's page.
- Printed case: panel_base with panel_lid_1x22. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

Pressing it does nothing. A press is not kept for later.

## ESP32 DevKit (Wi-Fi)

![Wiring](start-button-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | 22 mm green push button with an open (NO) contact. For "Start button". | $4 |
| 1 | LED with a 330 ohm resistor. For "Button light". | $0.3 |

## WT32-ETH01 (network cable)

![Wiring](start-button-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | 22 mm green push button with an open (NO) contact. For "Start button". | $4 |
| 1 | LED with a 330 ohm resistor. For "Button light". | $0.3 |
