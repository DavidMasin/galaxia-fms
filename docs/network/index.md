---
title: The field's network
description: The whole network of an FRC practice field on one page, with who has which address and which cable goes where.
---

# The field's network

This page shows how the computers, the switch, the radios and the robots of a Galaxia field are connected, and which
address each one has. It is for whoever plugs the field together. Read it once before you buy or cable anything.

A robot, its driver station and the FMS must find each other, and each team must stay apart from the others. Three
things do that together: a **switch** the cables go into, a **field radio** the robots join by Wi-Fi, and the **field
computer**, which runs Galaxia FMS and Galaxia Field.

## First: which setup do you have?

| You have | Use | Robots at once |
|---|---|---|
| Any network, and teams bring their own radios | [One ordinary network](one-network.md) | as many as have their own radio |
| A managed switch with VLANs and a Vivid-Hosting VH-109 or VH-113 | [A Layer 2 switch](layer-2-switch.md) | six |
| A Cisco Catalyst 3500-series switch and a VH-113 | [A Layer 3 Cisco switch](layer-3-cisco.md) | six |

The rest of this page is about the second one, which is what Galaxia Field is made for. **With an HP ProCurve switch
Galaxia Field is written to do the switch's part for you.** With another switch it shows you what to set. See
[Which switch](switches.md).

## Two modes

The same cables serve two ways of using the field. [Galaxia Field](modes.md) changes between them with one press.

| | FMS mode | Normal mode |
|---|---|---|
| For | matches, and driver practice with several robots | programming and testing one robot |
| Who enables the robot | Galaxia FMS | the robot's own Driver Station |
| The field radio | gives each of six teams a Wi-Fi network of its own | is an ordinary access point for one team |
| The switch | keeps the six stations apart, each in its own VLAN | joins every port into one network |

There is a third, [FMS mode with the driver stations in control](modes.md#fms-mode-with-the-driver-stations-in-control):
the network of FMS mode, but each Driver Station enables its own robot.

## How it is connected

```mermaid
flowchart TB
  FMS["Field computer<br>Galaxia FMS, Galaxia Field<br>10.0.100.5"]
  SW["Managed switch<br>10.0.100.3"]
  AP["Field radio (VH-109)<br>10.0.100.2 in FMS mode<br>192.168.69.1 in normal mode"]
  DS["Up to six driver station computers<br>10.TE.AM.x"]
  WIFI["Wi-Fi router for devices and phones<br>10.0.100.9"]
  DEV["Field devices, phones, tablets, screens<br>10.0.100.100 to 10.0.100.199"]
  R["Robots: robot radio 10.TE.AM.1<br>robot 10.TE.AM.2"]
  FMS ---|port 8| SW
  DS ---|ports 1 to 6| SW
  SW ---|port 7| AP
  SW ---|port 9| WIFI
  AP -.-|"6 GHz Wi-Fi"| R
  WIFI -.-|"2.4 GHz Wi-Fi"| DEV
```

A line is a cable, a dotted line is Wi-Fi. Robots and field devices use **different** Wi-Fi: the field radio is for
robots only.

![The Network tab of Galaxia Field: the switch in the middle, the computers, the field radio and the robot around it](../images/network/network-map.png)

Galaxia Field draws the same thing live, on its [Network tab](network-map.md).

## Which cable goes where

These are the ports that Galaxia Field uses until you change them, in **Setup → Switch ports**. On your own field the same
table, made from your ports, is shown there and in the setup guide of Galaxia Field.

| Switch port | Plug in | VLAN in FMS mode | VLAN in normal mode |
|---|---|---|---|
| 1, 2, 3 | driver station computers of Red 1, Red 2, Red 3 | 10, 20, 30 | field network |
| 4, 5, 6 | driver station computers of Blue 1, Blue 2, Blue 3 | 40, 50, 60 | field network |
| 7 | the field radio, in its **DS** port | field network, and 10 to 60 tagged | field network |
| 8 | the field computer | field network | field network |
| 9 | a LAN port of the Wi-Fi router for devices | field network | field network |
| 22 | that router's WAN port, [only for the internet](internet.md) | 900 | 900 |
| 23 | the building's internet, [only for the internet](internet.md) | 900 | 900 |

A **VLAN** is a network inside the switch: ports in different VLANs cannot talk to each other. "Tagged" means that one
cable carries several VLANs, each packet marked with its number. The field network is VLAN 1 in
Galaxia Field, and an HP ProCurve 1700 allows nothing else. The Cisco setup has it in VLAN 100.

> [!WARNING]
> Never plug the building's internet or network into another port. It would join that network to the field's: two
> networks hand out addresses at once, and both can stop working.

## Who has which address

| Address | Who |
|---|---|
| `10.0.100.5` | the field computer. Driver stations look for the FMS here and nowhere else |
| `10.0.100.2` | the field radio, in FMS mode |
| `10.0.100.3` | the switch's own page or command line |
| `10.0.100.9` | the Wi-Fi router for devices, when it also brings the internet |
| `10.0.100.100` to `10.0.100.199` | devices, phones and tablets, given out by that router |
| `192.168.69.1` | a VH-109 on ordinary firmware, at its cable: the field radio in normal mode, or a robot radio |
| `192.168.69.5` | the field computer's second address, to reach that one |
| `10.TE.AM.1`, `10.TE.AM.2` | the robot's radio and the robot |
| `10.TE.AM.220` to `.249` | computers that [Galaxia Join](../joining.md) brought to the robot |
| `10.TE.AM.250` to `.253` | the field computer, while it [reaches the robot](reach-the-robot.md) |

`10.TE.AM` is the team number in two halves: team 1234 is `10.12.34`, team 254 is `10.2.54`, team 12 is `10.0.12`. The
mask is `255.255.255.0` everywhere.

### The driver station computer

It needs another address in each mode:

| Mode | Address | How it gets it |
|---|---|---|
| FMS mode | `10.TE.AM.x` of the team in its station | by itself (DHCP), from the field radio. A fixed address is in the way |
| Normal mode, to reach **the field** | `10.0.100.x` | by itself from the Wi-Fi router, or a fixed one that nobody else has |
| Normal mode, to reach **the robot** | `10.TE.AM.5`, mask `255.255.255.0` | typed in beside the other one: Windows can hold both |

[Galaxia Driver Station](driver-station-app.md#ready-to-drive) checks this, and has a button for each.

### If that computer also collects the cameras

[The cameras](../cameras.md) send their pictures to `10.0.100.20`, the usual address of the driver station computer.

**In normal mode it has both addresses.** You type in `10.0.100.20` once, and Galaxia Driver Station or [Galaxia Join](../joining.md) adds the robot's
`10.TE.AM.x` beside it. Every port is in the field network, so the pictures arrive.

**In FMS mode it cannot have both on one cable.** A station's port is in its team's network alone. Galaxia Driver Station says so, and **Get the address by itself** takes
`10.0.100.20` off and keeps it for later. Cameras that are plugged into that computer itself go on. Pictures from other computers do not arrive until you are
back in normal mode and have pressed **Put 10.0.100.20/24 back**.

To have every camera during matches with the FMS, collect them on a computer that drives no robot:

1. Plug it into a free port of the field network, not one of the ports 1 to 6.
2. Give it the address `10.0.100.20`, mask `255.255.255.0`. No other computer may have that one.
3. Run `galaxia-cameras-setup.exe` there and choose **Driver station computer**, although it drives no robot. See [Cameras](../cameras.md).

The cameras' page and the films are then only on that computer, and not under **Recordings** on the one that drives.

> [!NOTE]
> Both addresses on one cable in normal mode were used on one real field, in December 2026. What is said here about FMS mode follows from the
> programs and the switch's settings. Nobody has tried it with cameras on a real field yet.

## What has run on a real field

| Part | On real equipment? |
|---|---|
| A Layer 2 switch with a VH-109 on the practice firmware 1.2.9, robot and driver station through Galaxia FMS | yes, on one field, November 2026 |
| Reading an HP ProCurve 1700-24: ports, computers, VLANs | yes, on one field, December 2026 |
| Internet through a TP-Link Archer C80 on that switch | yes, on one field, December 2026 |
| Galaxia Field changing the VLANs of a ProCurve 1700 by itself | no record of it yet; tried against a pretend switch |
| A ProCurve with a command line, a Cisco switch, a VH-113 | not by us |

Something behaves differently on yours? [Tell us](https://github.com/Galaxia5987/galaxia-fms/issues).

## Where to go next

| You want to | Page |
|---|---|
| Put it together | [Choose a network setup](../field-network.md), then [A Layer 2 switch, step by step](layer-2-switch.md) |
| Set up the switch | [Which switch](switches.md): [HP ProCurve 1700](procurve-1700.md), [ProCurve with a command line](procurve-command-line.md), [any other, by hand](switch-by-hand.md) |
| Set up the rest | [Radios](radios.md), [Wi-Fi for devices](wifi.md), [Internet](internet.md) |
| Change between the modes | [FMS mode and normal mode](modes.md) |
| Bring a laptop to the robot | [A new computer to the robot](../joining.md) |
| Keep computers apart | [Which computers can open which](../computers.md) |
| Connect a sensor or a button | [Recipes](field-app-recipes.md) |
| Look at it without equipment | [Try it without a field](try-without-a-field.md) |
| Open a firewall | [Ports and the firewall](ports.md) |
| Put something right | [Connections and health](connections-and-health.md) and [Help](../help/network.md) |
