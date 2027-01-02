---
title: Parts lists
description: "Shopping lists for field electronics by build: first try, goal counter with lights, and stop buttons for one driver station."
---

# Parts lists

What to buy for each build in this guide, what to look for and what to avoid. There are no shops and no prices here, because both change.

> [!NOTE]
> **Tried in simulation only.** The lists come from the program's own parts lists and from datasheets. Nobody has built from them yet, so buy for **one** device first. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

`galaxia-device-setup.exe` makes the list for every other ready-made device, and for your own changes, under **2. Buy**.

## First try

For the [First try](first-try.md).

| | Part | Look for | Avoid |
|---|---|---|---|
| 1 | ESP32 DevKit | **ESP32-WROOM-32**, 30 or 38 pins | S2, S3, C3, C6, WROVER |
| 1 | USB cable | Carries **data**, fits the board | A cable only for charging |
| 1 | USB charger | 5 V, 2 A | |
| 1 | Breadboard with jumper wires | | |
| 1 | Push button | Open (NO) contact | |
| 1 | LED, and a 330 ohm resistor | Any colour | An LED without a resistor |
| 1 | Infrared break-beam pair | 5 mm, works at 3.3 V, open collector | Sensors for 12 or 24 V |

Buy a second DevKit if you can. A spare tells you at once whether the board or the wiring is at fault.

## Goal counter with lights

For [Counting](counting.md) and [Lights](lights.md): one goal, up to 60 LEDs.

| | Part | Look for | Avoid |
|---|---|---|---|
| 1 | ESP32 DevKit, with a USB cable to load it | As above | As above |
| 1 for each lane | Infrared break-beam pair | As above | As above |
| 1 | LED strip, 1 m | **WS2812B**, **5 V**, 60 LEDs a metre | 12 V strips, 4-wire RGB strips |
| 1 | 5 V supply | **3 A**, closed, with a plug, certified | Open supplies with mains terminals |
| 1 | Fuse holder and fuse | **3 A** | A fuse bigger than the supply |
| 1 | Level shifter | **74AHCT125** | 74HC125, 74AHC125 |
| 1 | Resistor | 330 ohm | |
| 1 | Capacitor | 1000 µF, 10 V or more | |
| a few metres | Wire, red and black | 1.5 mm² for the 5 V | |

For a longer strip, take the supply and the fuse from the [table of supplies](power.md#led-strips).

## Stop buttons for one driver station

For [Stop buttons](stop-buttons.md).

| | Part | Look for | Avoid |
|---|---|---|---|
| 1 | WT32-ETH01 | Exactly this name | **WT32-ETH01 EVO**, which has another chip |
| 1 for all boards | USB to serial adapter | **3.3 V** signals, CP2102 or CH340 | 5 V signals |
| 1 | E-stop button | 22 mm, red mushroom on yellow, stays pressed, twist to release, **1 NC + 1 NO** | Only a head without contacts |
| 1 | A-stop button | The same, black or blue | Red |
| 1 | 5 V supply | 2 A, closed, with a plug | A power bank |
| 1 | Fuse holder and fuse | 2 A | |
| a little | Wire, red and black, from the supply to the board | [0.5 mm² or thicker](power.md#fuses) | Thin jumper wires |
| 1 | Network cable | Long enough to lie along the wall | |
| 1 | Green LED, and a 330 ohm resistor | If you want the light | |

**With PoE instead of the 5 V supply:**

| | Part | Look for | Avoid |
|---|---|---|---|
| 1 for each board | PoE splitter | **802.3af**, **5 V** output, 2 A or more | "Passive" PoE, 12 V output |
| 1 | PoE switch, or an injector for one board | **802.3af** or 802.3at | "Passive" or "24 V" PoE |

Few shops keep the WT32-ETH01. Order it first, because it is probably the part you wait for.

## Tools

- A **multimeter**. You need it for the polarity of a splitter and for the contacts of a stop button.
- A soldering iron. Many boards come with loose pins, and the strip's wires are soldered.
- A wire stripper, small screwdrivers, heat-shrink tube.

## Next

While the parts are on their way, load a spare board and look at it in the FMS: [First try](first-try.md). Before you wire a strip or a stop box, read [Power on the field](power.md).
