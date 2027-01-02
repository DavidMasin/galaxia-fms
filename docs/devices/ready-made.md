---
title: Ready-made devices
description: Build a stop button, goal counter, light or clock without programming, with galaxia-device-setup.
---

# Ready-made devices

Twenty-two devices that you build without programming: you pick one, buy the parts, wire it from a drawing, and the program
`galaxia-device-setup` loads the board. It is for teams that want a working goal counter or a clock and not a software project.

[**See all of them, with drawings and parts**](ready-made-list.md)

> [!NOTE]
> **No real board has run this yet.** The boards' program ran on a simulated ESP32 against a real FMS, and the setup program in
> a browser. Wi-Fi, the network cable, LED strips, displays, sensors, motors and the printed cases are untried. Start with
> **First try** on a breadboard, and tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## Before you start

- A Windows computer with Galaxia's programs. `galaxia-device-setup.exe` comes with them
    ([latest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest)).
- An original ESP32 board: an **ESP32 DevKit** (Wi-Fi), or a **WT32-ETH01** (network cable) for stops. The program refuses an S2,
    S3, C3 or C6.
- The name and password of the devices' Wi-Fi, and the address of the FMS computer.

## Build one

1. Start `galaxia-device-setup`. Its page opens in the browser.
    ![The first page of Galaxia device setup, with the devices to choose from](../images/devices/device-setup.png)
2. **Choose** a device. Untick the parts you do not want. The parts list and the drawing follow your choice.
3. **Buy** and **wire** it, with all power off.
4. Under **Where it goes**, choose the place and the name, how it reaches the FMS, and the Wi-Fi.

    > [!IMPORTANT]
    > The page starts with the Wi-Fi `galaxia-devices` and a password that is printed in the public code. Choose your own
    > password in the router, and put the same one here for each device.

5. Plug the board in, choose its **USB port**, and press **Load this board**. The page then shows each button and lets you test
    each light.
6. In the FMS, [add the device](add-a-device.md). The board says what each part is for, so the right job is already open when
    you press **Choose**.

[Build your field's electronics](../electronics/index.md) has the long version: boards, power, wiring, cases and the first test on
the table.

## Try one before you buy anything

In step 5 choose **Without hardware**, type the address of the FMS (`localhost` if it runs on the same computer) and press
**Start**. The program now acts as the device. You can break its beam, press its stop, and also **Pull the network cable**, **Cut the
power** and **Freeze its program** to see what the field does then.

## Change one later

- **Settings only:** plug it in and press **Only send the settings**.
- **Without the program:** hold the board's BOOT button for three seconds. It opens a Wi-Fi of its own with a small page, at
    `http://192.168.4.1`.
- **New firmware:** the FMS can send it over the network ([Look after the devices](look-after.md#update-a-boards-firmware)).

## What it does when the FMS is gone

- Everything that moves stops at once when the connection is lost. Lamps and strips follow after about a second. If the FMS is
    connected but silent, it takes up to two and a half seconds.
- A servo stays where it is.
- A counter goes on counting, and the pieces are added when the FMS is back.
- A stop button counts as pressed after one second of silence.

## Next

- [All ready-made devices](ready-made-list.md)
- [What a stop button does](stop-buttons.md), before you build one
- [The libraries](../sdk/index.md), when no ready-made device fits
