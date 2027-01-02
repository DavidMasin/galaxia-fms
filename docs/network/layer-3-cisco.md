---
title: A Layer 3 Cisco switch
description: Cheesy Arena's own network for Galaxia FMS, a Cisco Catalyst 3500-series switch that is set anew for every match.
---

# A Layer 3 Cisco switch

This is the network of Cheesy Arena, which Galaxia FMS is built on: a Vivid-Hosting VH-113 access point, and a Cisco Catalyst
3500-series switch that Galaxia sets anew for every match. Use it if you already have this equipment.

> [!NOTE]
> **Not tried by us on a real switch.** The code is Cheesy Arena's, which events use. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues). Galaxia Field has no driver for Cisco switches: this is set up
> in Galaxia FMS alone.

## What you need

- A Cisco Catalyst 3500-series switch with IP routing, and a way to its console (a serial console cable).
- A Vivid-Hosting VH-113 access point with its field firmware.
- Basic knowledge of the Cisco command line. Cheesy Arena's wiki explains the ideas:
  [Advanced Networking Concepts](https://github.com/Team254/cheesy-arena/wiki/Advanced-Networking-Concepts).

## Steps

1. **Load the configuration** [`switch_config.txt`](https://github.com/Galaxia5987/galaxia-fms/blob/main/switch_config.txt) into
   the switch, once, over its console.

    > [!IMPORTANT]
    > Take the file from **Galaxia's** repository. Cheesy Arena's newer file allows SSH only, and Galaxia still sets the switch
    > over Telnet.

2. **Change the passwords.** The file's password, `1234Five`, is public. It stands in three places: the `vty` lines (login), the
   `enable secret`, and the SNMP community. Galaxia sends one password for the login and for `enable`, so those two have to be the
   same.

3. **Plug in the cables.**

    | Switch port | For |
    |---|---|
    | 1 to 6 | trunks: the access point, or another managed switch |
    | 11, 13, 15 | Red 1, Red 2, Red 3 |
    | 12, 14, 16 | Blue 1, Blue 2, Blue 3 |
    | 7 to 10, and from 17 on | the field network: the field computer, screens, devices |

4. **Give the field computer** the address `10.0.100.5`, mask `255.255.255.0`, and the gateway `10.0.100.3`, which is the switch.

5. **In Galaxia**, open **Setup → Settings**, the **Field** tab:

    | Setting | Value |
    |---|---|
    | **Configure the access point for every match** | on, with **AP Address** `10.0.100.2` and its password |
    | **Configure the Layer 3 switch for every match** | on |
    | **Switch Address** | `10.0.100.3` |
    | **Switch Password** | the one you chose |

6. **Load a match.** Galaxia logs into the switch and gives each station's VLAN its team. This takes some seconds. A driver station
   that is on DHCP then gets an address of its team.

## What Galaxia sets for a match

- VLANs 10 to 60 get the address `10.TE.AM.4` of the team in that station.
- Each gets a DHCP pool that gives out `10.TE.AM.20` to `10.TE.AM.199`.
- The file's access list `DS-FMS` lets through to the field network only what a driver station needs: UDP 1160, TCP 1750, ping and DHCP.

**A driver station in the wrong station is told so** in this setup, and the field monitors show where it belongs. Galaxia knows
it from the address, since each station has its team's addresses. A computer on an address of no team, such as
`10.0.100.x`, is never called wrong.

## Switches in the station consoles

**Enable SCC switch management**, on the same tab, is for fields with an SSH-capable managed switch in each alliance's station
console. Galaxia runs your commands there to turn the team ports off while the network is set up. It works with every one of
the three setups.

## If it does not work

| What you see | Look at |
|---|---|
| The switch's status shows an error | The address, and the password: the same for the login and for `enable`. Telnet on (`line vty` with `login` and no `transport input ssh`) |
| A driver station has an address of the last match's team | Unplug its cable for a few seconds, or renew the address |
| Galaxia's page does not open from a station's port | That is meant: the access list allows only what a driver station needs |

Next: [Radios and firmware](radios.md), [Running matches](../running-matches.md).
