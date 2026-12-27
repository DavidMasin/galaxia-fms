# Small gate or latch

A servo that opens a small gate, drops a piece or turns a flag.

## Look out for

- After each start of the FMS nothing moves until a person presses "Let them move" on its Field electronics page.
- Keep fingers out of its way. It moves as soon as the FMS says so.
- Set how far it turns with the shortest and longest pulse. Start with 1300 and 1700 and widen from there.
- It stays without power until the first command, so it does not jump when the board starts.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

It stays where it is.

## ESP32 DevKit (Wi-Fi)

![Wiring](gate-servo-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | 5 V supply, 5 A. Feeds the board and the parts on 5 V. | $14 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Metal gear servo for 5 V, 20 kg cm. For "Gate". | $15 |

## WT32-ETH01 (network cable)

![Wiring](gate-servo-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 5 A. Feeds the board and the parts on 5 V. | $14 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Metal gear servo for 5 V, 20 kg cm. For "Gate". | $15 |
