---
title: The libraries
description: Which Galaxia library to use for an ESP32, a Pico W, a Raspberry Pi or robot code, and what all of them do.
---

# The libraries

These libraries connect a board, a program or robot code to Galaxia FMS with a few lines of code. This section is for people
who write such a program. Nothing to program? Take a [ready-made device](https://galaxia5987.github.io/galaxia-fms/devices/ready-made/): a stop button, a team light,
a timer or a sensor.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real ESP32, Pico W, Raspberry Pi or robot yet, as far as we know. Each
> page says what was tried. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Which one

| You have | Language | Library | Start here |
|---|---|---|---|
| An ESP32, with Wi-Fi | C++ (Arduino) | `Galaxia` | [ESP32](arduino.md) |
| An ESP32 with a network cable, such as a WT32-ETH01, or with a W5500 | C++ (Arduino) | `Galaxia` | [ESP32, with a cable](arduino.md#a-network-cable-instead-of-wi-fi) |
| An ESP32 on the USB cable of the field computer | C++ (Arduino) | `Galaxia` | [ESP32, over USB](arduino.md#usb-instead-of-a-network) |
| A Raspberry Pi Pico W or Pico 2 W | MicroPython | `galaxia` | [Pico W](micropython.md) |
| A Raspberry Pi with buttons and lights | Python | `galaxia-device` | [Python](python.md) |
| A vision program or a script on any computer | Python | `galaxia-device` | [Python](python.md) |
| Robot code | Java, Kotlin or Python | `Field.java`, `galaxia_field.py` | [Robot code](robot-code.md) |
| Something else | any | none | [Without our library](own-client.md) |

Not sure which board to buy? Read [Field electronics](../electronics/index.md) first. Never connected one? Follow
[Add your first sensor](../tutorial-first-sensor.md), then come back.

The libraries are free to use in any team's code (MIT licence). A robot is not a field device: its library reads the field's
sensors and asks for lamps.

## The words

- A **device** is your board or program. It has an **id**, such as `beam-red-1`, that no other device on the field has.
- A **channel** is one thing on it: an **input**, such as a button, or an **output**, such as a lamp. It has an id too, such as
  `count`.
- The **token** is the device's password. Each device has its own.
- A device that the FMS does not know waits until somebody lets it in. **Approve** on **Setup → Devices** is the short
  way; [Setup → Field electronics](https://galaxia5987.github.io/galaxia-fms/devices/add-a-device/) also gives it its job. Until then it can send
  nothing and is told nothing but the clock and the state of the match.
- What a channel is *for* is not in your program. Somebody chooses it in the FMS, on **Setup → Field electronics**.

The same kinds of channels are in all three device libraries:

| Inputs | | Outputs | |
|---|---|---|---|
| counter | balls through a goal | digital, relay | a lamp, a relay |
| digital | a button, a switch | pwm | a brightness, a servo |
| analog | a weight | LED strip | lights in patterns |
| encoder | a position | display | a text or a number |
| text | the number of a tag | sound | a buzzer by name |
| safety stop | a stop button | | |

## Getting a token

Either way works:

- **The FMS makes one.** On **Setup → Devices** press **Add device**. It shows the token once, with a program for each library to
  copy. Such a device is approved already.
- **You make one.** Put a long random text into the program. The device then waits, and **Approve** keeps that token.

Do not put a program with a real token or a Wi-Fi password where others can read it, such as a public repository.

## What the libraries do for you

They connect, and connect again after a break. They tell the FMS that the device is alive, keep the clock of the field, and draw
light strips in step with each other. A counter sends its total, so a lost message loses no ball.

## Without the FMS

An output never stays on because nobody is left to switch it off. Unless your program says otherwise:

| What happens | A moving part, or an output with a longest time on | Every other output |
|---|---|---|
| The connection is lost | Off at once | Off after 1 second |
| Connected, but nothing heard for 2.5 seconds | Off | Off |
| The FMS is back | Off until it is asked anew | What the FMS wants now |

Each library has functions to change this: for a servo that should stay where it is, or a lamp that should stay on. You must
**say** that an output moves something, with `moving`. The library cannot know. The exact rules are in
[sdk/README.md](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/README.md#without-the-fms).

> [!WARNING]
> None of this is a safety device. A part that can hurt somebody needs a guard, a fuse and a stop button that cuts its power. A
> stop button through a library and the FMS is an extra stop: the robot's main breaker stays within reach.
>
> **In two modes it stops no robot:** in **Normal mode** and in
> [FMS mode, driver stations in control](../field-modes.md#fms-mode-with-the-driver-stations-in-control).
> There only the Driver Station's own stop and the main breaker stop a robot.
> What each stop does in each mode: [Stopping a robot](https://galaxia5987.github.io/galaxia-fms/run/stops/).

## Next

- [Examples](examples.md): nine small devices with their wiring, and three for robot code.
- [Field devices](../devices.md): everything about how devices and the FMS talk.
