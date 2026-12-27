# Team stop buttons

An E-stop and an A-stop for one driver station, with a light that shows that the FMS listens.

## Look out for

- This is never the only stop. The driver station's own stop, and the robot's main breaker, always stay.
- Use the board with the network cable. A Wi-Fi stop works, but Wi-Fi can be crowded in a full hall.
- Use both contacts of each button. The closed one stops when a wire breaks, the open one when the closed one jams.
- Test every button before each event day: press it, look at the match page, twist it back, clear the fault.
- A cut wire, a pulled network cable or a dead board also stops the robot. That is meant to be so.
- Printed case: panel_base with panel_lid_2x22, in yellow. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

The FMS counts a stop button it does not hear for one second as pressed. While the FMS itself is off, this box stops nothing. Use the driver station's own stop.

## WT32-ETH01 (network cable)

![Wiring](team-stop-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "E-stop": red mushroom head on a yellow background. | $8 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "A-stop": black or blue mushroom head, so that nobody takes it for the E-stop. | $8 |
| 1 | LED with a 330 ohm resistor. For "Listening light". | $0.3 |

## ESP32 DevKit (Wi-Fi)

![Wiring](team-stop-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "E-stop": red mushroom head on a yellow background. | $8 |
| 1 | 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact. For "A-stop": black or blue mushroom head, so that nobody takes it for the E-stop. | $8 |
| 1 | LED with a 330 ohm resistor. For "Listening light". | $0.3 |
