---
title: A Layer 2 switch, step by step
description: Six robots on one field with a managed switch and a Vivid-Hosting access point, set up once and used for every match.
---

# A Layer 2 switch: the access point routes

This is the setup for a practice field with up to six robots: an ordinary managed switch, and a Vivid-Hosting access
point that does the routing. It is for whoever builds the field's network.

A Layer 2 switch keeps networks apart (VLANs) but cannot pass traffic between them or hand out addresses. Vivid-Hosting's
**practice** firmware moves that work to the access point. The idea comes from
[a field described on Chief Delphi](https://www.chiefdelphi.com/t/472122).

> [!NOTE]
> **Tried on one real field,** in November 2026: a VH-109 with the firmware `VH-109_AP_PRACTICE_1.2.9`. Galaxia saw the
> robot, and its driver station connected. Six robots at once and a VH-113 have not been tried by us.

## What you need

- A managed switch with VLANs (802.1Q) and at least nine ports. [Which switch](switches.md)
- A Vivid-Hosting VH-109 or VH-113, with the **Practice** access point firmware. [Radios and firmware](radios.md)
- Mains power for it, such as the VH-117 PoE adapter. Vivid-Hosting says not to run an access point from a battery.
- The field computer, a cable for each driver station, and a WPA key for each team.

## The quick way: let Galaxia Field do it

On Windows, with Galaxia installed by its setup program:

1. Open **Galaxia Field** on the field computer. The first time, a guide of seven pages opens. Later it is **Setup → Setup guide**.
2. Choose the network adapter whose cable goes to the switch, and which switch you have. If it is none of the two HP
   kinds, choose **Another switch, by hand**.
3. On **Cables**, plug each thing into the port the table says. You can change the ports in **Setup → Switch ports**.
4. On **The radio**, type your team number and the robot radio's 6 GHz key. Put both firmware files into the `firmware`
   folder ([which files](radios.md#the-two-firmware-files)).
5. Finish the guide. On the **Field** tab, **press and hold** the button of **FMS mode**.
6. Watch the steps. Changing the firmware takes two to three minutes. **Do not unplug the radio meanwhile.** At the end it
   says **FMS mode is ready**.

Then go to [Load a match and look](#load-a-match-and-look). What each step does is on [FMS mode and normal mode](modes.md).

## By hand

For another system than Windows, or if you want to know what is set.

### 1. The switch

Set this once. It does not change between matches, and Galaxia FMS never touches it.

| Port | VLAN |
|---|---|
| Each station's port | untagged in its station's VLAN, in no other |
| The access point's port | untagged in the field network's VLAN, and tagged in all six stations' VLANs (a trunk) |
| The field computer's port, and ports for devices | untagged in the field network's VLAN |

| Station | Red 1 | Red 2 | Red 3 | Blue 1 | Blue 2 | Blue 3 |
|---|---|---|---|---|---|---|
| VLAN | 10 | 20 | 30 | 40 | 50 | 60 |

The field network's VLAN can be any other number, such as 100. Leave routing on the switch off.
[A switch set by hand](switch-by-hand.md) has an example.

### 2. The access point

1. Install the **Practice** firmware ([how](radios.md#the-two-firmware-files)).
2. Plug the access point's **DS** port into the trunk port. Vivid-Hosting says that it has to be that port, with a managed switch.
3. It now answers at `10.0.100.2`.

### 3. The field computer

| Address | Mask | Gateway |
|---|---|---|
| `10.0.100.5` | `255.255.255.0` | `10.0.100.2`, the access point |

The gateway matters: the driver stations are in other networks, and the access point is the way to them. On Windows, in an
administrator's Command Prompt (the first command lists the adapters' names):

```bash
netsh interface show interface
```

```bash
netsh interface ipv4 set address name="Ethernet" static 10.0.100.5 255.255.255.0 10.0.100.2
```

### 4. Galaxia FMS

Open **Setup → Settings**, the **Field** tab:

| Setting | Value |
|---|---|
| **Configure the access point for every match** | on |
| **Keep teams on the access point between matches** | on for practice with the same robots, so that their radios stay linked while the next match is loaded |
| **AP Address** | `10.0.100.2` |
| **AP API Password** | the access point's password, empty if it has none |
| **AP Channel (6 GHz)** | any. Change it if the Wi-Fi is bad |
| **Configure the Layer 3 switch for every match** | **off**. It sends Cisco commands |

### 5. The teams

In **Setup → Team list**, give each team a WPA key. Each robot's radio has to have the same key:
[program it](radios.md#the-robots-radio).

## Load a match and look

1. In Galaxia, open **Match play** and load a match with your team in a station.
2. Plug its driver station computer into **that station's** port, and leave it on DHCP. It should get an address `10.TE.AM.x`.
3. Switch the robot on. On **Match play**, the boxes **Radio**, **DS** and **Robot** in the row of that station turn green. A radio can take two minutes to start.

## Good to know

- Before each match the access point gets a network for each team, named by the team's number. A robot can only join its own.
- **Galaxia does not say that a driver station is in the wrong station** in this setup. It could be wrong about it with this firmware, and
  a field that works should not tell people that they sit in the wrong place. Look at the cable.
- A team's Wi-Fi traffic can be [watched but not limited](../field-network.md#the-per-team-bandwidth-limit).

## If it does not work

| What you see | Look at |
|---|---|
| The **Radio** box stays red | Does the team have a WPA key in Galaxia, and the robot radio the same one? Is the access point on the **Practice** firmware? |
| The radio is linked, the driver station has no address | The station's port is in the wrong VLAN, or the access point's port does not carry that VLAN tagged |
| The driver station has `10.TE.AM.x` and finds no FMS | The field computer's address and its gateway `10.0.100.2`, then the [firewall](ports.md) |
| The access point does not answer at `10.0.100.2` | Its cable is in the **DS** port? The field network is untagged on its switch port? |
| The switch refuses commands, or Galaxia shows a switch error | Turn **Configure the Layer 3 switch for every match** off |

More in [Help](../help/network.md).

Next: [Accounts](../accounts.md), so that not everybody can change everything. Then [your first match](../running-matches.md).
