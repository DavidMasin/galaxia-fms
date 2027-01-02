---
title: Which board
description: "Which ESP32 board to buy for field electronics: a DevKit on Wi-Fi or a WT32-ETH01 on a network cable, and which ones do not work."
---

# Which board

Two boards work with Galaxia's ready-made program. This page helps you to pick one, to avoid the ones that look the same and
do not work, and to load it.

> [!NOTE]
> **Tried in simulation only.** No real board of either kind has run the program yet. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## The short answer

| | ESP32 DevKit | WT32-ETH01 |
|---|---|---|
| Use it for | Lights, displays, counters, sensors | Stop buttons, and everything that moves |
| Reaches the FMS by | Wi-Fi, 2.4 GHz only | Network cable to the field's switch |
| Power | A USB charger | Its own 5 V supply, or a [PoE splitter](power.md#one-cable-for-power-and-network-poe) |
| Loading | Its USB socket | A USB to serial adapter, 3.3 V |
| Pins for parts | 19 | 10 |

Both have the same chip and run the same program. The difference is the cable: a full hall can crowd the Wi-Fi, and a stop
button must not depend on that.

## What to look for when you buy

- **ESP32 DevKit:** the name of the metal can on the board is **ESP32-WROOM-32**, also with a letter behind it such as 32E. Boards with 30 and with 38 pins
  both work.
- **WT32-ETH01:** exactly this name. **Not the WT32-ETH01 EVO**: it looks alike but has an ESP32-C3, and the program does not run on it. Some
  shops [send the one for the other](https://community.platformio.org/t/eth01-wt32-new-c3-board/54076), so ask before you order.

## What does not work, and why

| Board | Why not |
|---|---|
| ESP32-S2, S3, C3, C6 | The program is built for the original ESP32 only. `galaxia-device-setup` sees another chip and refuses: "the kits need the original ESP32 (ESP32-WROOM-32)" |
| ESP32-WROVER | The same chip, but [pins 16 and 17 are taken](https://docs.espressif.com/projects/esp-dev-kits/en/latest/esp32/esp32-devkitc/user_guide.html), and some of the devices use them |
| Arduino Uno | It has no network |
| Raspberry Pi | It works, with [its own program](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/README.md), but not with the ready-made devices. It is more than a button or a light needs |

If you write your own program, the [Arduino library](https://github.com/Galaxia5987/galaxia-fms/tree/main/sdk/arduino) is there for it.

## Rules for the pins

- **The pins take [3.3 V](https://www.espressif.com/sites/default/files/documentation/esp32_datasheet_en.pdf). Never connect 5 V to one.** Only the pin marked 5V (or VIN) takes 5 V.
- **Use the pins in the drawing.** Some others are used by the board itself or decide how it starts. If you
  choose pins yourself in the program, it says when one cannot do the job.
- **Power the board in one way at a time**: USB, or the 5V pin, or the 3V3 pin. Two at once
  [can damage the board or the supply](https://docs.espressif.com/projects/esp-dev-kits/en/latest/esp32/esp32-devkitc/user_guide.html).
  Before you plug a USB cable into a DevKit that has its own supply, take the wire off its 5V pin.

## Load an ESP32 DevKit

1. Plug the board into the computer with a USB cable that carries data. Many charging cables do not.
2. In `galaxia-device-setup`, pick the device and fill in **4. Where it goes**: the place, the Wi-Fi name and password, and the
    address of the FMS computer. The Wi-Fi fields are filled with Galaxia's usual ones. Those are public, so choose
    your own password for your field's Wi-Fi and type it here.
3. In **5. Load and try**, choose the **USB port** and press **Load this board**. It should take about a minute.
4. The page then shows every part of the device. Press its real buttons and see them change; press **Test** to try a light.

## Load a WT32-ETH01

This board has no USB socket. You need a USB to serial adapter with **3.3 V** signals (CP2102 or CH340), and only for loading.

> [!WARNING]
> Some adapters have a switch or a jumper for 5 V. Set it to 3.3 V first. Leave the adapter's own power pin unconnected: the board
> gets its power from the 5 V supply.

1. With all power off, join the adapter to the short row of pins that has IO0 on it:

    | Adapter | WT32-ETH01 |
    |---|---|
    | TX | RXD (RXD0) |
    | RX | TXD (TXD0) |
    | GND | GND |

    The long rows also have pins called TXD and RXD. Those are other pins (IO17 and IO5). Do not use them for loading.

2. Join **IO0** to **GND** with a wire.
3. Give the board 5 V.
4. Press **Load this board**.
5. Take the wire off IO0. Then switch the power off and on.

## If it does not work

| You see | Do |
|---|---|
| No USB port in the list | Try another cable, one that carries data. Then look for the driver of the board's USB chip: CP210x or CH340 |
| "the board does not answer", on a DevKit | Hold **BOOT**, press **EN** once, let go of **BOOT** and try again |
| "the board does not answer", on a WT32-ETH01 | Check that IO0 is joined to GND, switch the power off and on, try again. Then swap TX and RX |
| "this board has an ..." | It is the wrong chip. See the table above |
| "It does not hear a Wi-Fi called ..." | The board hears only 2.4 GHz. Check the name: capital letters count |

## Next

[Power on the field](power.md), then the [First try](first-try.md).
