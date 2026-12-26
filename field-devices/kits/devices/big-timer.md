# Big match timer

Four digits, 17 cm tall, that the whole hall can read.

## Look out for

- Cut the strip into 28 pieces of 3 LEDs and 2 single ones. The cases' page shows the way the strip runs.
- Feed 5 V to the strip at both ends, or the far digits turn yellow.
- Printed case: digit_body, digit_screen and digit_mask four times, and the colon. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

It shows ---- in dim amber.

## ESP32 DevKit (Wi-Fi)

![Wiring](big-timer-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | 5 V supply, 5 A. Feeds the board and the parts on 5 V. | $14 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 86 LEDs: 7 pieces of 3 for each digit and 2 for the colon. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the data wire, at the first LED. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |

## WT32-ETH01 (network cable)

![Wiring](big-timer-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 5 A. Feeds the board and the parts on 5 V. | $14 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 86 LEDs: 7 pieces of 3 for each digit and 2 for the colon. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the data wire, at the first LED. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |
