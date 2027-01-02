---
title: A Raspberry Pi as a robot controller
description: Turn a Raspberry Pi 5 into a mock SystemCore that the field, the Driver Station and robot code treat as a robot. What to buy and the short way.
---

# A Raspberry Pi 5 as a robot controller (mock SystemCore)

For a team that wants to write and try code for the [SystemCore](https://galaxia5987.github.io/galaxia-fms/help/glossary/#systemcore), the robot controller of 2027, without having one. A
Raspberry Pi 5 runs the SystemCore's own image, and a kit from Galaxia adds what the Pi lacks: the team's address, the CAN buses, the battery
voltage and a Robot Signal Light.

It is a stand-in for practice. **Do not plan to bring it to a competition:** the game's rules name the controllers that are allowed there.

> [!NOTE]
> **Partly tried on a real Pi.** See [what was tried](#what-was-tried-and-what-was-not) before you buy.

## What you need

| Part | Notes |
|---|---|
| Raspberry Pi 5 | |
| microSD card | 16 GB or more. Everything on it is erased |
| Power for the Pi | 5 V, 5 A, from the robot |
| CAN: a dual MCP2515 CAN HAT, or a CANivore, or both | The kit's settings are for a Waveshare 2-CH CAN HAT (interrupts on GPIO 23 and 25) |
| Robot radio (VH-109) and an Ethernet cable | As on any robot |
| PDP or PDH on a CAN bus | For the battery voltage. Without one, [one line in the robot program](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#battery-voltage) does |
| A Windows computer with an SD card reader | For the setup |

> [!WARNING]
> - Work on the wiring with the robot's main breaker off and the battery unplugged.
> - The Pi's pins take **3.3 V at most**. 5 V or 12 V on one destroys it.
> - The first time you enable, put the robot on blocks, with a hand near the main breaker.

## The short way

1. Read the crystal beside each chip on the CAN HAT, a small silver can: `16.000`, `12.000` or `8.000`. Note it.
2. Download `galaxia-sc-setup.exe` from [the newest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest). Put the card in the
   computer and start the program. Windows asks to let it make changes: it needs that to write the card.
3. Choose **1**, "Everything". Give the team number and the crystal, and pick the card. **Look twice that it is the right card.**
4. It downloads the SystemCore image (875 MB, once) and the CANivore's driver, writes the card and checks it. You should see
   **Ready**, with your team's address. If Windows offers to format a part of the card, press **Cancel**.
5. Put the card in the Pi and power it. It sets itself up and restarts once by itself. Give it two minutes.
6. To see how it went, put the card back into the computer: `galaxia\check.txt` on its boot drive lists the CAN buses, the address and the
   voltage, and says what to do about each failure.
7. Connect the Pi to the robot radio. It answers at 10.TE.AM.2, as a robot does, and you deploy to it as always.

By hand, for another image, or from Linux: [the kit's guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md).

**Build the robot code with the WPILib that goes with the image.** The image 2027.1.1 that the program offers first goes with WPILib 2027.1-1 and
Phoenix 6 27.0.0-beta-1. [CTRE's page](https://github.com/wpilibsuite/SystemcoreTesting/blob/main/CTR-Phoenix.md) has the newest pairs. Code of
another version may not start.

## What was tried, and what was not

| Seen on one real Pi 5, in December 2026 | Not tried on a real one yet |
|---|---|
| A prepared card setting itself up, with image 2027.1.0 | Image 2027.1.1, which the program offers first now |
| A CAN HAT with a 16 MHz crystal, and a power distribution board's voltage over it, **after** its two interrupt pins were swapped by hand. Until then both buses were silent | A card from the kit as it is now. The kit has the right pins since then, but no card written by it has shown working CAN yet |
| A CANivore, after CTRE's driver was installed by hand | The Robot Signal Light |
| A robot program, after a deploy | The kit installing CTRE's CANivore driver by itself |
| The robot's own internet, in normal mode | Writing the card on Windows with today's program |
| | Whether the Driver Station shows the voltage. The FMS reads it from the robot when the Driver Station says 0 V |

[Tell us](https://github.com/Galaxia5987/galaxia-fms/issues) what worked on yours.

## The Robot Signal Light

The kit runs the light from **GPIO 16, which is pin 36** of the header: solid while the robot is disabled, blinking while it is enabled.

> [!WARNING]
> **Never wire the light to the pin.** The light runs on 12 V. The pin may only work a MOSFET or relay board that accepts a 3.3 V signal and puts
> no more than 3.3 V back on the pin. A dark light does not mean that the robot is off.

The wiring, step by step, is in [the kit's guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#robot-signal-light).

## If it does not work

On the Pi, `galaxia-sc check` says what is wrong and what to do. The usual ones:

| What you see | Do |
|---|---|
| Phoenix Tuner X lists no devices | Deploy a robot program first. Tuner X asks the program, not the CAN bus |
| A CAN bus hears nothing | The wrong crystal, a missing 120 ohm at an end, or the two wires swapped |
| The CANivore has no CAN interface | Its driver does not fit the image's kernel: [which one fits](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#the-canivores-driver) |
| 0 V on the Driver Station | No power distribution board on CAN. `galaxia-sc voltage` shows what the kit finds |
| The Pi starts as if nothing was done | [What to do](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#the-short-way) when its image ignored the setup |

The kit's guide has the [whole table](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#when-something-is-wrong), and also internet on the robot, driving from home, and
who may reach the robot.
