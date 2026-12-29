# Field gate switch

Tells the FMS that a gate of the field is closed, so that no match starts while somebody stands inside.

## Look out for

- Use a contact that is closed while the gate is closed. Then a broken wire reads as an open gate.
- Choose the automation "Gate closed" on the FMS's Automation page.
- It keeps people from starting too early. It does not replace looking.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

The FMS counts a gate it does not hear as not closed.

## ESP32 DevKit (Wi-Fi)

![Wiring](gate-switch-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | Magnet contact that closes when the gate is closed. For "Gate closed". | $4 |
| 1 | Magnet contact that closes when the gate is closed. For "Second gate closed". | $4 |

## WT32-ETH01 (network cable)

![Wiring](gate-switch-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Magnet contact that closes when the gate is closed. For "Gate closed". | $4 |
| 1 | Magnet contact that closes when the gate is closed. For "Second gate closed". | $4 |
