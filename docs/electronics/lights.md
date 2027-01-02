---
title: Lights
description: "Put a WS2812B LED strip on a goal or along the field: level shifter, resistor, capacitor, supply, fuse and wiring."
---

# Lights

A strip of LEDs around a goal or along the field, in the colours and patterns that the FMS sends. This page is for wiring one so that it does not flicker, and does not burn.

> [!NOTE]
> **Tried in simulation only.** No real strip has been connected to a board with this program yet. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> A strip of 5 m can take 18 A, which heats a thin wire until it burns. Split it. Read [Power: LED strips](power.md#led-strips) first, use a fuse, and do not leave a new strip alone in its first hour.
> Fast blinking can hurt people with epilepsy: keep patterns slow in a hall with an audience.

## What to buy

| Part | Look for | Avoid |
|---|---|---|
| LED strip | **WS2812B**, **5 V**, 60 LEDs a metre, 3 wires | 12 V strips, and plain RGB strips with 4 wires: the program does not drive them |
| Level shifter | **74AHCT125** | 74**HC**125 or 74**AHC**125: they do not understand 3.3 V well enough |
| Resistor | 330 ohm ([300 to 500](https://learn.adafruit.com/adafruit-neopixel-uberguide/best-practices) is right) | |
| Capacitor | 1000 µF, 10 V or more ([why](https://learn.adafruit.com/adafruit-neopixel-uberguide/best-practices)) | One for less than 6.3 V |
| Supply and fuse, 10 A at most | From the [table of supplies](power.md#led-strips) | A phone charger for more than a few LEDs |
| Wire | 1.5 mm², red and black | Thin jumper wires for the 5 V |

**Why the level shifter?** At 5 V a WS2812B wants a signal of [at least 3.5 V](https://cdn-shop.adafruit.com/datasheets/WS2812B.pdf), and the board gives 3.3 V. The
[74AHCT125](https://www.ti.com/lit/ds/symlink/sn74ahct125.pdf) understands anything above 2 V and sends out nearly 5 V. Without it a strip may work on the table and flicker on the field.

## Wire it

Wire with the power off.

[![Wiring of an LED strip: 5 volt 5 amp supply through a fuse, pin 4 of the ESP32 into 1A of the 74AHCT125, from 1Y through 330 ohm to DIN of the strip, and 5 V and GND from the supply to the strip](../images/build-electronics/goal-lights-wiring.svg)](../images/build-electronics/goal-lights-wiring.svg)

The drawing is for 150 LEDs at brightness 0.4, which take 3.6 A. For another strip, take the supply and the fuse from the
[table](power.md#led-strips).

1. **Ground first.** Join the supply's **-**, the board's **GND**, the level shifter's GND and the strip's GND.
2. Supply **+**, then the **fuse**, then the strip's **5 V** with thick wire, 1.5 mm². Solder it to the strip, because the strip's own thin leads are often made for only a few amps.
    From behind the fuse, a second wire goes to the board's **5V** pin and to the level shifter. With a fuse of up to 5 A, this wire is 0.75 mm² or thicker. With a bigger fuse, take 0.5 mm² or thicker and give it
    a small fuse of its own, 2 A, where it branches off: [Fuses](power.md#fuses).
3. The level shifter, as a chip with 14 legs:

    | Leg | Name | To |
    |---|---|---|
    | 14 | VCC | 5 V |
    | 7 | GND | GND |
    | 1 | 1OE | GND |
    | 2 | 1A | pin **4** of the board |
    | 3 | 1Y | 330 ohm resistor, then **DIN** of the strip |
    | 5, 9, 12 | 2A, 3A, 4A | GND |
    | 4, 10, 13 | 2OE, 3OE, 4OE | 5 V |

    The last two rows are the three parts of the chip that you do not use. The program's drawing leaves them out, but the maker says that
    [no input may stay open](https://www.ti.com/lit/ds/symlink/sn74ahct125.pdf). Leave legs 6, 8 and 11 free. A ready-made little board with this chip may do this for you.

4. Put the **resistor** close to the strip, and the **capacitor** across 5 V and GND where the strip starts. Its striped side goes to GND. Backwards, it can burst.
5. Connect the end of the strip that says **DIN**. The arrows point away from it.
6. For a strip of more than 1 m, run more pairs of thick wires from behind the fuse and from GND: to every second metre, and to the far end.

Keep the board and the level shifter near the start of the strip. Make the 5 V wires long if you must, not the data wire.

## Load it

1. **Load the board with its 5V wire taken off**, over USB: [Load an ESP32 DevKit](boards.md#load-an-esp32-devkit). Pick **Goal and field lights**, or **Goal counter** with its light.
2. Type the real **Number of LEDs** before you load. The program works out the supply and the fuse from it.
3. Leave **Brightness, 0.1 to 1** as it is at first. If you raise it, look at the supply again.
4. Unplug USB, put the 5V wire back, and switch the supply on.
5. Two amber LEDs blink slowly: the strip has power, and the FMS does not say anything to it yet.
6. In the FMS, open **Setup → Field electronics**, press **Set it up** and give the strip the job **Field lights**. What it shows is on **Setup → Lighting**: [The Lighting page](../devices.md#the-lighting-page).

Let it shine bright white for a few minutes, then switch it off and feel the wires, the plug and the fuse holder. If one is hot, the wire is too thin or a
screw is loose. Put that right before you use the strip.

## If it does not work

| You see | Do |
|---|---|
| Nothing lights up | Is the supply on, and the fuse whole? Is the strip connected at **DIN**, not at its other end? |
| Wrong colours, or flicker | Check the common ground and the level shifter. Shorten the data wire |
| The far end is yellow or dim | Feed 5 V and GND there too |
| The first LED is odd, the rest dark | The first LED or its data wire is broken. Cut off one LED and try again |
| The board restarts when the strip gets bright | The supply is too small, or the capacitor is missing |
| The fuse blows | Look for a short. Check the number of LEDs and the brightness. **Do not put in a bigger fuse** |

## Next

[Parts lists](parts.md), and [Cases to print](cases.md) for the board.
