# Stack light

The tower light of the scoring table, red, blue, amber and green, with a buzzer.

## Look out for

- Buy a stack light whose lamps share the + wire. The switches here switch the - side.
- The voltage has to match: most stack lights are 24 V, some 12 V.

## When the FMS is off or out of reach

All lamps and the buzzer go off within about two seconds.

## ESP32 DevKit (Wi-Fi)

![Wiring](stack-light-devkit.svg)

| | Buy | About |
|---|---|---|
| 1 | ESP32 DevKit board (ESP32-WROOM-32). The original ESP32, not an S2, S3, C3 or C6. 30 or 38 pins. | $7 |
| 1 | USB cable that carries data | $4 |
| 1 | USB charger, 5 V 2 A. Feeds the board. | $8 |
| 5 | MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal). Not an IRF520 module: it needs 10 V on its gate. A relay board works too if it has VCC and JD-VCC apart: VCC on 3.3 V, JD-VCC on 5 V. Tick "turns on with a low signal" for it. | $10 |
| 1 | Stack light 24 V DC with red. For "Red". | $12 |
| 1 | Its blue lamp. For "Blue". | $12 |
| 1 | Its amber lamp. For "Amber". | $12 |
| 1 | Its green lamp. For "Green". | $12 |
| 1 | Its buzzer. For "Buzzer". | $12 |
| 1 | 1N5822 diode (3 A). Across every coil or motor, with its ring to +. Without it the switch module dies soon. | $0.3 |
| 1 | 24 V supply, 2 A. For what the switches switch. | $12 |
| 1 | Fuse holder with a 2 A fuse. In the + wire of the 24 V supply. | $2 |
