---
title: Where to start
description: "Build electronics for your practice field: what to build first, in which order, and what to leave until the game is known."
---

# Where to start

This guide is for a team that wants buttons, counters, lights and stop buttons on its own field. It says what to buy, how
to wire it and how to test it on a table. You do not write code: one program loads every board.

> [!NOTE]
> **Tried in simulation only.** The program for the boards has run on a simulated ESP32 against a real Galaxia FMS, and never on a real board. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> Nothing in this guide is a safety device. Keep the Driver Station's own stop and the robot's main breaker within reach.
> Wire with the power off. Work only on the 5 V side: leave mains voltage to finished, closed power supplies.

## Before the game is known

**Do not build anything for one game yet.** Until the game is out, nobody knows what the field has to count, light or move.
Three things are useful in almost every game: a button, a counter and a light. Start with them.

## Build in this order

1. **[First try](first-try.md)**: one button, one counter and one light on a breadboard. You learn to load a board and to let
    it into the FMS. Do this even if you only want stop buttons, because a mistake costs nothing here.
2. **A goal counter with lights**: a light beam [counts the pieces](counting.md) and an [LED strip](lights.md) shows what
    the goal is doing.
3. **[Stop buttons](stop-buttons.md)** for one driver station. Test one box hard before you build the next.
4. **What the game needs**, once you have read its rules:

| The game has | Look at |
|---|---|
| Pieces that go through an opening | Goal counter: [Counting game pieces](counting.md) |
| Levers, doors or plates that are pushed | "Switches and touch sensors" |
| A robot or a lift at a certain height or place | "Distance sensor", good to [about 1.2 m](https://learn.adafruit.com/adafruit-vl53l0x-micro-lidar-distance-sensor-breakout) |
| Pieces collected in a basket | "Scale" |
| Gates or other moving parts | "Small gate or latch" and "Motor gate with end switches", on a board with a cable. Read [Power on the field](power.md#motors-horns-and-other-heavy-loads) first |

The names in quotes are ready-made devices. `galaxia-device-setup.exe` lists all of them, with parts and wiring:

![The first page of Galaxia device setup, with a card for each ready-made device, sorted into stops and buttons, lights, clocks and signs, and more](../images/build-electronics/choose.png)

## What you need to decide

| Question | Page |
|---|---|
| Which board do I buy? | [Which board](boards.md) |
| How do I get power to it? | [Power on the field](power.md) |
| What do I put in the basket? | [Parts lists](parts.md) |
| What do I put it in? | [Cases to print](cases.md) |

## Get the program

`galaxia-device-setup.exe` is in the folder of an installed field computer. It is also in the Windows zip of the
[newest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest), the file that ends in `windows.x64.zip`. Start
it, and its page opens in the browser.

**No parts yet?** Pick a device and choose **Without hardware** in step 5 of the page. The program then acts as the
device, and your FMS sees it like a real one.

## Next

Build the [First try](first-try.md). When the board is in the FMS, [Add your first sensor](../tutorial-first-sensor.md) shows how to
give it a job, and [Field devices](../devices.md) has all the details.
