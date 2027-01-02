---
title: What you need
description: Computers, switch, access point and radios for a practice field with Galaxia FMS, what is optional, and what is known to work.
---

# What you need

This page is for the person who buys or collects the equipment for a practice field. You need less than the full list to begin: read
the first table, and stop at the row that does what you want.

## How much field do you want?

| You want | You need |
|---|---|
| To see what Galaxia is | One computer. [Try it](try-it.md) |
| The clock, sounds, scoring and screens for practice, while the drivers enable their own robots | One computer and a network that the tablets and TVs can join |
| One robot on a field radio, field electronics, and a laptop that gets to the robot quickly | The full list below, for one robot |
| Matches with up to six robots, enabled and stopped by the field | The full list below, with a driver station computer for each robot |

## The full list

| What | What it has to be |
|---|---|
| **Field computer** | Windows 10 or 11, with a network socket. It gets the fixed address `10.0.100.5` |
| **Driver station computer** | Windows, with a network socket, and the Driver Station by *FIRST* on it |
| **Managed switch** | One that can do VLANs, which are separate networks on one switch. It needs a port for each driver station, the field radio, the field computer and the Wi-Fi: 9 for a full field |
| **Field radio** | A Vivid-Hosting VH-109 or VH-113, as the access point that the robots join |
| **The radio's firmware** | Two files from Vivid-Hosting: the practice-field access point firmware for FMS mode, and the ordinary one for normal mode |
| **Robot radio** | A VH-109 on each robot |
| **Network cables** | One for each computer, radio and Wi-Fi router |

Galaxia FMS itself also runs on Linux and macOS. Galaxia Field, which sets the radio and the switch, is for Windows.

An ordinary switch without VLANs is enough if the teams bring radios of their own and you set the network up by hand. The three kinds of
network are compared in [The field network](../field-network.md).

## What is known to work

One practice field has this equipment. It is no promise for another model, or for another firmware of the same model.

- **Switch:** HP ProCurve 1700-24. There are also settings for ProCurve switches with a command line and for a Cisco Catalyst 3500, but nobody
  has reported on those with Galaxia.
- **Field radio:** a VH-109 with the practice-field firmware 1.2.9. That firmware was a beta in November 2026 and not on Vivid-Hosting's public
  page, so ask them for it before you buy.
- **Wi-Fi for phones and field devices:** TP-Link Archer C80.

## Good to have

| What | What for |
|---|---|
| **A Wi-Fi router** with an access point mode, on 2.4 GHz and 5 GHz | Phones, tablets, TVs and field devices. ESP32 boards need the 2.4 GHz. |
| **Tablets or phones** | Scoring and refereeing in a browser, or the [phone app](../app/index.md) |
| **A TV or a projector** | Clock and score, in a browser |
| **Wired stop buttons** | An extra stop beside each driver. See [Build your field's electronics](../electronics/index.md) |
| **ESP32 boards, sensors, LED strips** | Counting and lights. See the [parts lists](../electronics/index.md) |
| **USB cameras**, or a Raspberry Pi with a camera | Films of every run. See [Cameras](../cameras/index.md) |
| **Internet** | Downloads, a livestream, DogLog. Nothing on the field needs it during a match |

## What you do not need

- **The electronics of an official field.** Galaxia runs a match without a single field device.
- **A server or an account with us.** Everything runs on your own computers.
- **All of it at once.** Devices, cameras and the app can be added later, one by one.

> [!WARNING]
> Whatever you build, somebody sits at the Driver Station of each robot, and the robot's main breaker stays within reach. A stop that goes
> through the network is an extra one.

## Next

1. [Try it on one computer](try-it.md), if you have not.
2. [Setting up a field](../setup/index.md), from the first installation.
3. [The field network](../field-network.md), before you buy a switch.
