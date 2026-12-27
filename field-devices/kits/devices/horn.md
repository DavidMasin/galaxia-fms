# Horn

A real horn for the start and the end of the match.

## Look out for

- The board itself ends every blast after three seconds, whatever the FMS says.
- Keep it away from ears. A car horn makes about 110 dB at one metre.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

It goes silent within a second.

## ESP32 DevKit (Wi-Fi)

![Wiring](horn-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal). Not an IRF520 module: it needs 10 V on its gate. A relay board works too if it has VCC and JD-VCC apart: VCC on 3.3 V, JD-VCC on 5 V. Tick "turns on with a low signal" for it. | $2 |
| 1 | 12 V horn of 3 A or less. For "Horn". | $12 |
| 1 | 1N5822 diode (3 A). Across every coil or motor, with its ring to +. Without it the switch module dies soon. | $0.3 |
| 1 | 12 V supply, 5 A. For what the switches switch. | $18 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 12 V supply. | $2 |

## WT32-ETH01 (network cable)

![Wiring](horn-eth.svg)

| | Buy | About |
|---|---|---|
| 1 | WT32-ETH01 board. An ESP32 with a network socket. | $12 |
| 1 | USB to serial adapter, 3.3 V (CP2102 or CH340). This board has no USB socket. Only to load the firmware; one adapter does for all boards. | $5 |
| 1 | Network cable to the field's switch | $6 |
| 1 | 5 V supply, 2 A. Feeds the board and the parts on 5 V. | $10.4 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 5 V supply. | $2 |
| 1 | MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal). Not an IRF520 module: it needs 10 V on its gate. A relay board works too if it has VCC and JD-VCC apart: VCC on 3.3 V, JD-VCC on 5 V. Tick "turns on with a low signal" for it. | $2 |
| 1 | 12 V horn of 3 A or less. For "Horn". | $12 |
| 1 | 1N5822 diode (3 A). Across every coil or motor, with its ring to +. Without it the switch module dies soon. | $0.3 |
| 1 | 12 V supply, 5 A. For what the switches switch. | $18 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 12 V supply. | $2 |
