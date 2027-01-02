---
title: Radios and their firmware
description: The VH-109 and VH-113 on a practice field, which firmware each mode needs, and how to program the robot's radio.
---

# Radios and their firmware

Two kinds of radio meet on a field: the **field radio**, on a cable at the switch, and a **robot radio** in every robot. Both can be
a Vivid-Hosting VH-109. This page is for whoever sets them up.

> [!NOTE]
> **Seen on a real field:** a VH-109 as the field radio, on the practice firmware 1.2.9 and on the ordinary firmware 2.0.1, with a robot linked.
> **Not tried by us:** a VH-113, six robots at once, and programming a robot radio from Galaxia Field on a real one.

## The field radio

| | VH-109 | VH-113 |
|---|---|---|
| What it is | the robot radio, used as an access point | the access point that events use |
| [A Layer 2 switch](layer-2-switch.md) | yes | yes, with the practice firmware |
| [A Cisco switch](layer-3-cisco.md) | | yes |
| Normal mode of Galaxia Field | yes | no: normal mode is the VH-109's ordinary firmware |

- **Cable.** With a managed switch, plug the radio's **DS** port into the switch. Vivid-Hosting
  [asks for that port](https://frc-radio.vivid-hosting.net/access-points/vh-109-to-vh-113-conversion).
- **Power.** The VH-117 PoE adapter, or 12 V at 1 A. Vivid-Hosting says that an access point
  [must not run from a battery](https://frc-radio.vivid-hosting.net/overview/practicing-at-home).
- **Place.** High, and in sight of the whole field.

## The two firmware files

| For | Download from Vivid-Hosting | Release that Galaxia Field knows |
|---|---|---|
| FMS mode | [FMS AP firmware](https://frc-radio.vivid-hosting.net/access-points/fms-ap-firmware-releases), the **Practice** file | 1.2.9 |
| Normal mode | [VH-109 firmware](https://frc-radio.vivid-hosting.net/overview/firmware-releases) | 2.0.1 |

Take **Practice** and not **Offseason**. Practice gives out addresses to the teams and lets them through to the FMS. Offseason does neither,
and is meant for a field with a router of its own.

1. Download both files. Leave their names as they are: Galaxia Field tells them apart by the name.
2. Put them into the folder `firmware`, beside `galaxia-field.yaml`. Installed with the setup program that is
   `C:\ProgramData\Galaxia\firmware`. The line **Saved to** on the **Setup** tab shows where the file is.
3. Open the **Radio** tab. Under **Field radio** each mode shows its file with **(found in the firmware folder)**.

You can also choose a file there for each mode. That one is then used whatever the folder holds.

**Another release** needs its checksum, because the radio refuses a file whose checksum is wrong. Paste the SHA-256 from Vivid-Hosting's page into
**Firmware checksum**, or put it beside the file as a `.sha256` file.

> [!WARNING]
> Use current files for both. Since release 1.2.0 the files are locked with a new key, and a radio on 1.2 or newer does not take older files.
> And never cut the radio's power while it changes its firmware.

To change the firmware without Galaxia Field, follow
[Vivid-Hosting's steps](https://frc-radio.vivid-hosting.net/overview/upgrading-firmware).

## The robot's radio

A robot radio joins the 6 GHz Wi-Fi that is named after its team number, with its key, wherever that Wi-Fi is. So it is programmed
once, and then links in both modes, if the field uses the same key.

![The Radio tab of Galaxia Field: the robot's Wi-Fi, where it is set now, and programming a robot radio](../images/network/radio-tab.png)

### Your own robot

1. On the **Radio** tab type the **Team number** and the **6 GHz key (field Wi-Fi)**: 8 to 16 letters and digits. **Make one** makes a key. Press **Save**.

    A new installation shows an example team number. Change it to yours.

2. Put the field in FMS mode. In normal mode the field radio has the same address as the robot radio, and they get in each other's way.
3. Cable the robot radio's **DS** or **RIO** port into a spare port of the field network, not a driver station's port. Power it: switch on the robot, or use its adapter.
4. Under **Program a robot radio** press **Check**, then **Program**. Its Wi-Fi restarts within a minute.
5. Put it back on the robot. In the **Connections** list your robot goes to **Connected**.

If your robot's radio already has a key that you know, type that one in step 1 and leave out the rest.

**Where it is set now** compares the saved key with the field radio's and with Galaxia's. If one differs, a button puts it right.

### Other teams

1. In Galaxia, open **Setup → Team list** and give each team a WPA key.
2. Program each visiting radio: on the **Radio** tab open **A visiting team's radio**, type the team number and Galaxia's key for it, and press **Program**. Neither is saved
   in Galaxia Field.

Afterwards that team has to program its radio again for its own shop, or keep your key there.

> [!IMPORTANT]
> Galaxia Field keeps the keys and passwords in `galaxia-field.yaml`. Do not share that file.

## If it does not work

| What you see | Do |
|---|---|
| **The field radio does not answer** | Power, and the cable in port 7. After a change of firmware give it two minutes |
| A check says that the firmware is another release than the app knows | Paste the checksum of that release, or download the one in the table |
| The pre-match check wants other firmware | It looks for `AP_PRACTICE` in the version. You have the Offseason file, or your version has another name: **Setup → Settings → Pre-Match Check** |
| The robot links in normal mode, not in FMS mode | Galaxia has another key for the team: **Give Galaxia the key** |
| The robot links in FMS mode, not in normal mode | **Give the field radio the saved team and key** |
| **Program** refuses the radio | It answers as an access point: that is the field radio. Unplug the field radio for a minute, or go to FMS mode |

Next: [FMS mode and normal mode](modes.md).
