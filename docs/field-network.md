---
title: Choose a network setup
description: The three ways to build the field's network, which equipment each one needs, and what to switch on in Galaxia.
---

# Choose a network setup

Robots, driver stations and the FMS meet on the field network. Something on it has to give each team its own addresses, and bring driver stations to the FMS. Which device does
that decides how you set Galaxia up. This page helps you choose one of three ways.

New to this? Read [The field's network](network/index.md) first.

| Setup | Good for | Access point | Switch | Gives out addresses |
|---|---|---|---|---|
| [One ordinary network](network/one-network.md) | trying Galaxia, a practice field | none, or set up by hand | any | the network you have |
| [A Layer 2 switch](network/layer-2-switch.md) | a real practice field | VH-109 or VH-113 with the **practice** firmware | managed, with VLANs | the access point |
| [A Layer 3 Cisco switch](network/layer-3-cisco.md) | a field built as for Cheesy Arena | VH-113 | Cisco Catalyst 3500 series | the switch, new for each match |

Two settings in Galaxia, under **Setup → Settings → Field**, say which one you have:

| Setup | Configure the access point for every match | Configure the Layer 3 switch for every match |
|---|---|---|
| One ordinary network | off | off |
| Layer 2 switch | on | off |
| Layer 3 Cisco switch | on | on |

- **Configure the access point for every match:** before each match the access point gets each station's team number as a Wi-Fi name, and that team's key. A robot can
  then join only its own team's network.
- **Configure the Layer 3 switch for every match:** before each match the switch gives each station the addresses of its team.

With the Cisco switch, a driver station that is plugged into another team's station is told so. The other two setups do not check this.

## A Layer 2 switch: the access point routes

The setup that has been seen working on a real field, in November 2026. The steps: [A Layer 2 switch](network/layer-2-switch.md).

## The per-team bandwidth limit

FRC fields hold each robot to a share of the Wi-Fi (4 Mbps for years). On this field nothing can do that: the access
point's API ([frc-radio-api](https://github.com/patfair/frc-radio-api)) takes SSIDs, keys, a channel and VLANs but no
bandwidth cap, and the ProCurve 1700's only "rate limit" is broadcast storm control in frames per second, one value for
every port. So Galaxia can watch instead. It is optional: Setup > Settings > Field has **Limit each team's bandwidth**, off
by default, and **Team bandwidth limit (Mbps)**, 4 unless changed and kept while the limit is off. While it is off
nothing is shown, recorded or published. While it is on, each second the access point reports every robot's traffic, sent and received together, as a five-second
average; a team over the limit is shown in red on Match play and both field monitors, the FMS-style monitor says how
long it has been over in the match, the FMS log says when it went over, and a `station.bandwidth` event is published
when it goes over and when it comes back under (with its peak and its time over the limit since the match started).

A team that wants to know how it does on a real field still has to keep its own traffic down: on this field nothing
drops its packets when it goes over.

A cap would need something in the path of the traffic that can shape it: a switch with per-port rate limits (some
CLI-managed ProCurves have `rate-limit all`; each driver station's port carries its team's traffic, though not
traffic the robot sends to anything else), or a router between the driver stations and the access point.

In the simulated field (`galaxia-fms -simulate-access-point`, which `start-simulation.bat` uses) a pretend access point
inside the FMS links every team put on it, with traffic between 1 and 3 Mbps. While the limit is on, Red 2 and Blue 2
also go over 5 Mbps for ten seconds in every minute.

## A Layer 3 Cisco switch

Cheesy Arena's own setup. Not tried with Galaxia on a real switch. The steps: [A Layer 3 Cisco switch](network/layer-3-cisco.md).

## One ordinary network

Galaxia sets up nothing, and only needs its address. The steps: [One ordinary network](network/one-network.md).
