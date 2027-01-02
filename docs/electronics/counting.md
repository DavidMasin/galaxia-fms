---
title: Counting game pieces
description: "Count game pieces with an infrared beam across a goal: which sensor to buy, one beam for each lane, wiring and testing."
---

# Counting game pieces

A light beam goes across the opening of a goal. Each game piece that breaks it counts as one. This page is for building that counter; a strip that
shows the goal's state is on the same board.

> [!NOTE]
> **Tried in simulation only.** Neither the sensor nor the strip has been connected to a real board with this program yet. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## What to buy

An **infrared break-beam pair**: a sender with two wires and a receiver with three. The one the program was made for is the
[5 mm pair from Adafruit, number 2168](https://www.adafruit.com/product/2168), or one like it:

- works at **3.3 V**;
- **open collector** output, which only pulls the signal down and never puts a voltage on the board's pin;
- reaches about **50 cm**. That is at 5 V; at 3.3 V expect less, and try it over your real opening first.

> [!WARNING]
> Industrial light barriers run on 12 or 24 V. Their signal destroys the board's pin. Use them only through an optocoupler, or not at all.

## One beam for each lane

Two pieces that go through side by side break the beam once, and count as **one**. So make sure that only one piece at a time can pass a beam:

- put the beam where the pieces already run one behind the other, such as in a chute or a pipe;
- or divide the opening into lanes as wide as one piece, with a beam in each lane.

The ready-made **Goal counter** has two beams, and you can add more with **Add a part...**. Aim at the middle of the piece. A piece with holes or gaps can count twice: raise
**Ignore bounces shorter than (us)** under **Change it**, which starts at 5000 microseconds, or 5 milliseconds.

## Wire it

> [!WARNING]
> Wire with the power off. The strip needs its own 5 V supply and a fuse. Before you plug a USB cable into the board, take the wire off its **5V** pin: a board
> gets its power in [one way at a time](boards.md#rules-for-the-pins).

[![Wiring of the goal counter: two beam receivers on pins 27 and 32, their senders on 3.3 V, and a strip of 60 LEDs on pin 4 through a 74AHCT125 level shifter, with a 5 volt 3 amp supply and a fuse](../images/build-electronics/goal-counter-wiring.svg)](../images/build-electronics/goal-counter-wiring.svg)

| Part | Wire | ESP32 DevKit |
|---|---|---|
| Receiver 1 | red, white, black | 3V3, pin **27**, GND |
| Receiver 2 | red, white, black | 3V3, pin **32**, GND |
| Both senders | red, black | 3V3, GND |
| Strip | data, through the level shifter | pin **4** |

Without the strip you need only the board, the beams and a USB charger. The strip, its level shifter and its supply are explained in [Lights](lights.md#wire-it).

> [!NOTE]
> The program starts with 30 LEDs and then draws the strip on the board's own 5V pin, with a USB charger. Give the strip its own supply, as in the drawing above. It is the program's drawing for
> 60 LEDs.

## Put it on the goal

1. Fix the sender and the receiver on opposite sides, pointing straight at each other. There is a [holder to print](cases.md).
2. Keep the sun and strong lamps off the receiver.
3. Load the board with **Goal counter**: [Load an ESP32 DevKit](boards.md#load-an-esp32-devkit).
4. Look at the number on the page. It must stand still while nothing passes. Then tighten the screws.
5. Drop **20 pieces** through, one after another, as fast as in a match. The number must go up by 20. Do this before every event.
6. In the FMS, open **Setup → Field electronics**, press **Set it up** and give it its job: [Add your first sensor](../tutorial-first-sensor.md).

The board counts by itself and sends the total, so a slow Wi-Fi loses no piece. If the board restarts while it is away from the FMS, what it counted in that time is lost.

## If it does not work

| You see | Do |
|---|---|
| The number never changes | Aim again. Move the two closer together and see if it works there |
| It counts without a piece | Sunlight on the receiver, a beam that only just arrives, or a loose wire |
| It counts too many | Raise **Ignore bounces shorter than (us)**, or aim at a part of the piece without holes |
| It counts too few | Two pieces pass at once: one lane for each beam |
| The beam is too short at 3.3 V | The **sender's** red wire may go to 5 V, because the sender has no signal wire. Leave the receiver on 3V3 |

## Next

[Lights](lights.md) for the goal's strip, [Parts lists](parts.md) for the whole basket.
