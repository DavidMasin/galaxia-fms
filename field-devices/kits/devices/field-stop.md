# Field stop button

One stop button at the scoring table that stops every robot at once.

## Look out for

- It adds to the E-stops of the stations and never replaces them.
- Use the board with the network cable, on the same switch as the FMS.
- Losing this box in a match stops the match, so tape down its cable.
- Test it before each event day.
- Printed case: panel_base with panel_lid_1x22, in yellow. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

The FMS counts it as pressed when it does not hear it for one second.

## WT32-ETH01 (network cable)

![Wiring](field-stop-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "Field stop": red mushroom head on a yellow background. | $8 |
| 1 | LED with a 330 ohm resistor. For "Listening light". | $0.3 |

## ESP32 DevKit (Wi-Fi)

![Wiring](field-stop-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "Field stop": red mushroom head on a yellow background. | $8 |
| 1 | LED with a 330 ohm resistor. For "Listening light". | $0.3 |
