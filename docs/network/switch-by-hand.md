---
title: A switch set by hand
description: Set the VLANs of any managed switch for a Galaxia field yourself, with the table for both modes.
---

# A switch set by hand

For every managed switch that Galaxia Field does not set by itself. You set the VLANs on the switch's own page or command line.
This is for whoever knows, or wants to learn, that page.

## The table

With the usual ports. U is untagged, T is tagged, and an empty field means that the port is not in that VLAN. The field network is VLAN 1 here,
as in Galaxia Field's own list.

**FMS mode**

| VLAN | 1 | 2 | 3 | 4 | 5 | 6 | 7 (radio) | 8 (field computer) | 9 (Wi-Fi) |
|---|---|---|---|---|---|---|---|---|---|
| 10 Red 1 | U | | | | | | T | | |
| 20 Red 2 | | U | | | | | T | | |
| 30 Red 3 | | | U | | | | T | | |
| 40 Blue 1 | | | | U | | | T | | |
| 50 Blue 2 | | | | | U | | T | | |
| 60 Blue 3 | | | | | | U | T | | |
| 1 field | | | | | | | U | U | U |

**Normal mode:** ports 1 to 9 untagged in VLAN 1, and nothing tagged.

Each port's **PVID** is the VLAN in which it is untagged. Many switches want that set on a page of its own, and do nothing useful
until it is.

## Steps

1. Reset the switch to its factory settings, and set a password.
2. Make the VLANs 10, 20, 30, 40, 50 and 60. VLAN 1 is there from the factory.
3. Set the ports as in the table for FMS mode. First add each port to its new VLAN, then set its PVID, then take it out of the old one.
   **Leave the port that you are sitting at until the end.**
4. Save. On many switches what is applied is lost at a restart until it is saved.
5. Keep the switch's own address in the field's VLAN, such as `10.0.100.3`. Then you still reach its page afterwards.
6. In **Galaxia Field → Setup → Switch** choose **Another switch, by hand**.

Now [load a match and look](layer-2-switch.md#load-a-match-and-look).

## At each change of mode

Galaxia Field shows the layout as a list, such as **VLAN 10 (RED1): untagged on ports 1; tagged on ports 7**, and waits. Set it on the switch and press
**Done**. It cannot see whether it is right, so check the last line, **Check everything**, and the robot.

If you only ever use one of the modes, you set the switch once.

## Good to know

- Without a driver, the [network map](network-map.md) shows the computers but not their ports, and the **Health** tab has no errors of cables.
- A rule for a port on the map shows you commands to type instead of setting it.

## If it does not work

| What you see | Usual cause |
|---|---|
| You lost the switch's page | Your port left the VLAN that holds the switch's address. Plug into a port that is still in it, or reset the switch |
| A driver station gets no address | Its PVID is still the old VLAN, or port 7 is not tagged in the station's VLAN |
| Only some teams work | Port 7 is missing in the other VLANs |
| The field computer does not reach the radio | Port 7 is not **untagged** in the field's VLAN |
| It worked until the switch was restarted | The settings were applied and not saved |

Next: [Radios and their firmware](radios.md), [FMS mode and normal mode](modes.md).
