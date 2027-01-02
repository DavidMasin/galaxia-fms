---
title: First try
description: "Build a button, a counter and a light on a breadboard, load the ESP32 over USB and see it in Galaxia FMS."
---

# First try

One button, one counter and one light on a breadboard. This is the first thing to build, for anybody: it shows how a board is loaded and how it
gets into the FMS, and nothing here can do harm.

> [!NOTE]
> **Tried in simulation only.** The program and its page were tried with a pretended and a simulated board, not with these parts on a table. If you are the first, you help everybody by writing down what was different. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## What you need

- 1 ESP32 DevKit (ESP32-WROOM-32), see [Which board](boards.md)
- 1 USB cable that carries data, and a USB charger 5 V 2 A for later
- 1 breadboard with jumper wires
- 1 push button with an open (NO) contact
- 1 LED, any colour, and 1 resistor of 330 ohm
- 1 infrared break-beam pair that works at 3.3 V. You can leave it out at first
- Galaxia FMS running, and a 2.4 GHz Wi-Fi that reaches it: see [The field network](../field-network.md)

## Wire it

Do this with the USB cable unplugged.

[![Wiring of the first try: button from pin 13 to GND, beam receiver on pin 27 with 3.3 V and GND, beam sender on 3.3 V and GND, and an LED through a 330 ohm resistor from pin 26 to GND](../images/build-electronics/first-try-wiring.svg)](../images/build-electronics/first-try-wiring.svg)

| Part | From | To |
|---|---|---|
| Button | one contact | pin 13 |
| | other contact | GND |
| Light | pin 26 | 330 ohm resistor, then the LED's long leg |
| | the LED's short leg | GND |
| Beam receiver (three wires) | red | 3V3 |
| | white | pin 27 |
| | black | GND |
| Beam sender (two wires) | red | 3V3 |
| | black | GND |

No button at hand? Touch a wire from pin 13 to GND.

## Load it

1. Start `galaxia-device-setup.exe` and pick **First try**, the card under "Your own".
2. If you have no beam pair, untick **Counter**.
3. In **4. Where it goes**, type your Wi-Fi's name and password, and the address of the FMS computer. On a field set up by Galaxia that
    address is `10.0.100.5`.
4. Plug the board in, choose its **USB port** and press **Load this board**.
5. When it is loaded, the page shows the three parts. Press the button: **Button** changes. Pass a hand through the
    beam: **Counter** goes up by one. Press **Test** beside **Light**: the LED comes on.

![The parts of the first try on the page of Galaxia device setup: a button that is off, a counter at 2, and a light that is on, each with its own button to try it](../images/build-electronics/first-try-live.png)

*The same part of the page with **Without hardware**. There you press the buttons on the page instead of the real ones.*

## Let it into the FMS

1. The page says "The FMS sees it. Approve it on the FMS's Devices page."
2. In the FMS, open **Setup → Field electronics**. The board is under **New here**. Press **Set it up**, name it, and press **This is ours, go on**.
3. Within a few seconds the page says "Ready: it works with the FMS."

The same guide then asks for the job of each part. Without a job a part does nothing in a match. [Add your first sensor](../tutorial-first-sensor.md) shows every step.

Then pull the USB cable and plug the board into the charger. It should come back in the FMS by itself.

## If it does not work

| You see | Do |
|---|---|
| The board does not load | [Which board: if it does not work](boards.md#if-it-does-not-work) |
| "On the network, but the FMS does not answer at this address." | Check the address, that the FMS is running, and that Windows' firewall lets port 1883 through |
| The LED stays dark in the test | Turn the LED around: the long leg goes to the resistor |
| The counter never changes | Point the sender straight at the receiver. Start with 10 cm between them |
| The button is always on | The two legs you used are joined inside the button. Use two legs that are diagonal |

## Next

[Counting game pieces](counting.md) puts the beam on a goal. [Lights](lights.md) adds a strip.
