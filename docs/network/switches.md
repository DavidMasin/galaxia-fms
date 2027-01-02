---
title: Which switch
description: Which network switches Galaxia Field can set up by itself, which were tried on a real one, and what to look for when buying.
---

# Which switch

A field for several robots needs a **managed switch**: one on which you can put ports into VLANs. This page says which ones
Galaxia knows, and what "knows" means for each. It is for whoever buys or sets up the switch.

| Switch | Who sets its VLANs | Network map shows its ports | Tried on a real one? |
|---|---|---|---|
| [HP ProCurve 1700-24 (J9080A)](procurve-1700.md) | Galaxia Field, through the switch's web page | yes | **Reading it: yes**, firmware VB.02.09. **Changing it:** no record yet |
| HP ProCurve 1700-8 (J9079A) | the same page, but it has eight ports: too few for six stations | | no |
| [HP ProCurve and Aruba with the ProVision command line](procurve-command-line.md) | Galaxia Field, over Telnet or SSH | yes | no: written from HP's manuals |
| [Any other managed switch](switch-by-hand.md) | you, once or at each change of mode | no | one field ran this way in November 2026 |
| [Cisco Catalyst 3500-series](layer-3-cisco.md) | Galaxia FMS, for every match | no | not by us: it is Cheesy Arena's code |

In **Setup → Switch → Driver** of Galaxia Field these are:

- **HP ProCurve 1700 (set through its web page, checked over SNMP)**
- **HP ProCurve with a command line (Telnet or SSH)**
- **Another switch, by hand**

Cisco switches have no driver in Galaxia Field. ProCurve 1800 and 1810 switches have only a web page and no driver: set them by hand.

## What to look for

- **802.1Q VLANs**, with a port that is untagged in one VLAN and tagged in others. Every managed switch has that.
- **Nine ports** or more: six stations, the field radio, the field computer, the Wi-Fi for devices. Two more for
  [the internet](internet.md), and some for screens: 16 or 24 is comfortable.
- It need not route ("Layer 3"). The access point does that.
- It need not give power over the cable (PoE). The field radio has its own adapter.

> [!TIP]
> If you never change between the modes, any switch will do: set it by hand once. A switch that Galaxia Field can set pays off
> when the field is used for programming one evening and matches the next.

## Before you start with a used switch

Reset it to its factory settings, as its manual says. Old VLANs or a password that nobody knows are the most common trouble. Then
set a password of your own.

Next: [A Layer 2 switch, step by step](layer-2-switch.md).
