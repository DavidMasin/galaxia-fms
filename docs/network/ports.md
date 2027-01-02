---
title: Ports and the firewall
description: Every network port that Galaxia's programs use, which computer listens, and what to allow in the firewall.
---

# Ports and the firewall

This page lists the network ports that Galaxia's programs use. It is for whoever looks after a firewall or wants to know what listens on a
computer. (For the ports on the switch, see [FMS mode and normal mode](modes.md).)

## Allow the programs in Windows

The first time a program starts, Windows asks whether it may use the network. Allow it on **private and public** networks. A field has no internet, so Windows often calls it
public, and a program that was allowed on private networks only is then blocked.

To change it later: **Windows Security → Firewall & network protection → Allow an app through firewall**. The setup programs make these rules by themselves.

## On the field computer

| Port | For |
|---|---|
| TCP 8080 | Galaxia's pages |
| TCP 1883 | field devices (MQTT) |
| TCP 8083 | field devices in a browser (MQTT over WebSocket) |
| TCP 1750 | driver stations |
| UDP 1160 | what driver stations report |
| TCP 8770 | Galaxia Field's page |
| UDP 8771 | Galaxia Field's beacon, which the driver station app looks for |
| TCP 80 and 443, UDP 5353 | `join.local`, the short address for [a new laptop](../joining.md) |
| UDP 53 | names for phones, for [the internet](internet.md) and signing in |
| UDP 51820 | the robot by [a person's own key](../access.md) |
| TCP 445 | [the shared folder](network-map.md#the-shared-folder), only for the addresses you allow |

Galaxia sends to driver stations on UDP 1121 (1120 for older ones).

## On other computers

| Port | Where | For |
|---|---|---|
| TCP 8780 | driver station computer, only for itself | the driver station app's page |
| TCP 8775 | a laptop with Galaxia Join, only for itself | Galaxia Join's page |
| TCP and UDP 8791 | the cameras' computer | [the camera program's page](../cameras.md) and pictures |
| TCP 8796 | the cameras' computer | a phone as a camera |
| TCP 8792 | the computer that streams | [the livestream program's page](../live-stream.md) |
| TCP 8774 | a computer with galaxia-guard | tries of [who can open what](../computers.md) |

## On the equipment

| Port | Where | For |
|---|---|---|
| UDP 161 (SNMP) | HP ProCurve 1700 | reading the ports |
| TCP 80 | HP ProCurve 1700, field radio | their own pages, which Galaxia Field uses too |
| TCP 23 or 22 | a switch with a command line | Telnet or SSH |

## Is it safe?

The pages use plain HTTP, and devices plain MQTT. Somebody on the same network can read what goes over it, passwords too. So:

- Use a good password for the devices' Wi-Fi, and [accounts](../accounts.md) for people.
- Never forward any of these ports from the internet.
- For a phone app that signs in over an encrypted connection, see [Encrypted sign-in](../accounts.md#encrypted-sign-in).
