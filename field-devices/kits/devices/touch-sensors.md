# Switches and touch sensors

Up to four switches that mark something as done, such as a lever pulled or a door closed.

## Look out for

- Anything that closes a contact works: a limit switch, a magnet contact, a pressure mat.
- For climbing or parking time, give a switch the job "Time while held".
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

Nothing is scored. When the FMS is back it sees how the switches stand then.

## ESP32 DevKit (Wi-Fi)

![Wiring](touch-sensors-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | Roller limit switch. For "Switch 1". | $4 |
| 1 | Roller limit switch. For "Switch 2". | $4 |
| 1 | Roller limit switch. For "Switch 3". | $4 |
| 1 | Roller limit switch. For "Switch 4". | $4 |

## WT32-ETH01 (network cable)

![Wiring](touch-sensors-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Roller limit switch. For "Switch 1". | $4 |
| 1 | Roller limit switch. For "Switch 2". | $4 |
| 1 | Roller limit switch. For "Switch 3". | $4 |
| 1 | Roller limit switch. For "Switch 4". | $4 |
