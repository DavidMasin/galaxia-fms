# Team light

A strip or ring of LEDs at a driver station that shows the team's state, like the lights over the glass.

## Look out for

- Choose what it shows on the FMS's Lighting page.
- Set the number of LEDs before you load the board. It also sets how big the supply has to be.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

Two amber LEDs blink slowly, so that a dark strip means no power.

## ESP32 DevKit (Wi-Fi)

![Wiring](team-light-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 30 LEDs for "Team light"; sold in rolls of 5 m. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the strip's data wire, at the strip. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |

## WT32-ETH01 (network cable)

![Wiring](team-light-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 30 LEDs for "Team light"; sold in rolls of 5 m. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the strip's data wire, at the strip. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |
