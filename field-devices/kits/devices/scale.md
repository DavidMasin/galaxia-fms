# Scale

Weighs what lies in a basket or on a platform and turns it into a number of game pieces.

## Look out for

- Fix one end of the load cell and let the other end hang free. It has an arrow that points the way the load pushes.
- Set zero and one known weight on the FMS's page. Do it again when it was moved.
- Set the amplifier board to 80 readings a second if it has a jumper for it.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

Nothing is scored. The FMS gets the weight again when it is back.

## ESP32 DevKit (Wi-Fi)

![Wiring](scale-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | Bar load cell with an HX711 amplifier board. For "Weight". Pick one for about twice the heaviest load. | $9 |

## WT32-ETH01 (network cable)

![Wiring](scale-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Bar load cell with an HX711 amplifier board. For "Weight". Pick one for about twice the heaviest load. | $9 |
