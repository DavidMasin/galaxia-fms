---
title: A field device does not work
description: A sensor, button or light of the field does not show up, does not count, or holds a stop. What each message means and what to do.
---

# A field device does not work

For whoever looks after the field's sensors, buttons and lights. **Setup → Field electronics** has one sentence for each problem of a
[device](glossary.md#field-device). Start there.

> [!NOTE]
> **Tried in simulation only.** The ready-made devices have not run on a real field yet.
> [Tell us](https://github.com/Galaxia5987/galaxia-fms/issues) how it went.

## The device does not show up

A new device appears under **Setup → Field electronics** and **Setup → Devices**, waiting to be let in. If it does not:

1. **Power.** Is its light on? Try another USB cable and another supply.
2. **Wi-Fi name and password.** They are in the device, and have to be those of the field's Wi-Fi, letter by letter.
3. **2.4 GHz.** An ESP32 joins only 2.4 GHz networks. The router has to have that band on.
4. **The FMS address.** The device looks for `10.0.100.5`, unless it was set up with another one.
5. **Galaxia FMS runs**, and Windows lets it answer: **Open the firewall** in Galaxia Field if it offers that.
6. **Read what the device says.** Plug it into a computer and open its serial monitor:

| The device prints | Do this |
|---|---|
| cannot reach the FMS | Steps 4 and 5 |
| wrong token: this id is approved with another token | [It is refused](#what-the-page-says-about-a-device), below |
| the device is blocked on the Devices page | **Setup → Devices**, **Unblock** |

## What the page says about a device

| It says | Do this |
|---|---|
| **Waiting to be let in** | Make it blink. If it is yours, let it in and give it a job |
| **Not connected** | Check its power first, then the devices' Wi-Fi. If its light is on, switch it off and on |
| **It has not connected yet** | Switch it on, near the Wi-Fi |
| **It is refused, because it came back with another key** | A board that was erased makes a new key. If it is the same board, accept the new key |
| **Blocked: it is refused when it connects** | Somebody blocked it. Unblock it in **Setup → Devices** |
| **It has no job yet** | Choose what it does |
| **A job does not work: ...** | Give that part a new job |
| **Weak Wi-Fi (... dBm)** | Bring it or the router closer, or take metal out of the way |
| **Lost its connection ... times in half an hour** | The Wi-Fi is too far away, or the power supply is weak |
| **Restarted by itself ... times in half an hour** | A weak power supply or a loose plug. If its program crashes, load newer firmware |
| **It is connected but has stopped reporting**, **It is almost out of memory** | Switch it off and on |
| **Battery at ...%** | Charge it |
| **Nobody has tried this stop yet: ...** | Press it once in the field check, before robots drive |

## The device is connected, but nothing happens

1. Has it been let in, and does its part have a job? A device without a job does nothing.
2. Open **Setup → Devices** and press the button or cover the sensor. Does the value change there? If not, it is the wire or the sensor.
3. Is a match running, in autonomous or driving? Most scoring jobs count only then.
4. Is the job for this game and this [field profile](glossary.md#field-profile)? Each has its own.
5. Counts more than one for each piece: the signal is not clean. Keep the wire short, and look at the sensor's place.

**A light, sound or motor stays off:** open **Run → Field control**. **Held off by the FMS** names each one and why: a stop, a longest time, a device that
was away, or outputs that were switched off. After a stop, moving parts stay still until somebody presses **Let them move**. Look at the field first.

## A stop is held

A stop device that loses its connection, is silent for a second, or has a cut wire counts as pressed. The stop then stays, also when the device is back,
until a person clears it. **Match play** shows **Device faults: their stops are held until cleared.**

1. Look at the field. Find out why it stopped.
2. Get the device back: power, cable, Wi-Fi. Release its button.
3. Press **Clear device faults** on Match play, or **Clear the fault** at the device.

| It is refused, because | Do this |
|---|---|
| the device is offline | Get it back first |
| it is not sending heartbeats | Switch it off and on |
| it still reports its stop as active | Release the button. If it is released, a wire is broken: a stop is wired so that a cut wire stops |

**The stop panel of Galaxia Driver Station** is such a device too. In FMS mode its fault has to be cleared once the program is back.

> [!WARNING]
> A wireless stop is an extra stop. Never let it be the only one. The field's stops reach a robot only in FMS mode with the FMS in control. In Normal mode, and while the driver stations are in control, use the
> Driver Station's space bar or the robot's main breaker.

## Still wrong?

- [Add your first sensor](../tutorial-first-sensor.md#if-it-does-not-work) · [Field devices, the reference](../devices.md) ·
  [When something breaks](../automation.md#when-something-breaks) · [Tell us](report-a-fault.md)
