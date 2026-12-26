# Motor gate with end switches

A gate or lift on a linear actuator that opens, closes and stops by itself at both ends.

## Look out for

- After each start of the FMS nothing moves until a person presses "Let them move" on its Field electronics page.
- Put a fence or a cover where a hand could be squeezed. Software is not a guard.
- Wire the end switches to their closed (NC) contact, as drawn. Then a broken wire stops the motor.
- Do not use these two switches to let a match start. A broken wire reads as "reached". Use the gate switch kit.
- Pull the 12 V fuse before you reach in.
- Wire a stop button that cuts the 12 V by hand where a person stands next to it.
- Printed case: node_base. See [the cases](../cases/README.md).

## When the FMS is off or out of reach

The motor stops at once when the connection is lost, and within one second when the FMS goes silent.

## ESP32 DevKit (Wi-Fi)

![Wiring](gate-motor-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 1 | Relay board, 5 V, with VCC and JD-VCC apart and an optocoupler. One relay for "Open". Take the jumper between VCC and JD-VCC off, or 5 V reaches the pin. | $3 |
| 1 | Relay board, 5 V, with VCC and JD-VCC apart and an optocoupler. One relay for "Close". Take the jumper between VCC and JD-VCC off, or 5 V reaches the pin. | $3 |
| 1 | Roller limit switch. For "Fully open". | $4 |
| 1 | Roller limit switch. For "Fully closed". | $4 |
| 1 | 12 V supply, 5 A. For what the switches switch. | $18 |
| 1 | Fuse holder with a 5 A fuse. In the + wire of the 12 V supply. | $2 |
| 1 | 12 V linear actuator or gear motor of 3 A or less | $35 |
| 1 | 1.5 mm2 wire for the motor and its supply | $5 |
