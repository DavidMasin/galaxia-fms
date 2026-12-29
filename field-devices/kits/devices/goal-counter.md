# Goal counter

Counts every game piece that breaks a light beam. The board does the counting, so a slow network misses none.

## Look out for

- Put the beam where one piece at a time passes. Two pieces side by side count as one.
- Aim the sender and the receiver at each other until the number stands still, then tighten the screws.
- Keep sun and stage lights off the receiver.
- Drop 20 pieces before each event day and compare the number.
- Printed case: node_base, and two beam_holder and beam_cover for each goal. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

It goes on counting. What it counted while the FMS was gone is added when it comes back, unless the board itself restarted.

## ESP32 DevKit (Wi-Fi)

![Wiring](goal-counter-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike). For "Goal". Reaches about 50 cm. A sensor that puts out 5 V or more needs an optocoupler: the board's pins take 3.3 V. | $6 |
| 1 | Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike). For "Second goal". Reaches about 50 cm. A sensor that puts out 5 V or more needs an optocoupler: the board's pins take 3.3 V. | $6 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 30 LEDs for "Goal light"; sold in rolls of 5 m. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the strip's data wire, at the strip. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |

## WT32-ETH01 (network cable)

![Wiring](goal-counter-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike). For "Goal". Reaches about 50 cm. A sensor that puts out 5 V or more needs an optocoupler: the board's pins take 3.3 V. | $6 |
| 1 | Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike). For "Second goal". Reaches about 50 cm. A sensor that puts out 5 V or more needs an optocoupler: the board's pins take 3.3 V. | $6 |
| 1 | WS2812B LED strip, 5 V, 60 LEDs a metre. 30 LEDs for "Goal light"; sold in rolls of 5 m. | $25 |
| 1 | 74AHCT125 level shifter. The LEDs run on 5 V and want a stronger signal than the board's 3.3 V. One is enough for the whole board. | $2 |
| 1 | 330 ohm resistor. In the strip's data wire, at the strip. | $0.1 |
| 1 | 1000 uF capacitor, 10 V or more. Across 5 V and GND where the strip starts. | $0.5 |
