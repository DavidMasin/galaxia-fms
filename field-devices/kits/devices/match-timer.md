# Match timer

A small clock for the table or a driver station that shows the time left in the match.

## Look out for

- It keeps its own clock between messages, so it does not jump. The FMS has to say nothing about it.
- The blocks have an arrow or DIN on one end. The wires go there.
- Printed case: matrix_frame. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

It shows ---- so that nobody takes an old number for the time.

## ESP32 DevKit (Wi-Fi)

![Wiring](match-timer-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | MAX7219 LED matrix, 4 blocks in a row (FC-16). For "Match timer". Blocks chain from DOUT to DIN. | $7 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
