---
title: The field and its network
description: What each problem that Galaxia Field lists means, why a mode change stops, and what to do when Galaxia FMS does not start.
---

# The field and its network

For whoever sits at the [field computer](glossary.md#field-computer). Galaxia Field looks at the cables, the switch, the field radio and Galaxia FMS every
few seconds, and the top of its **Field** tab lists what is wrong. It changes nothing until you press a button.

![Galaxia Field with the field cable out: the Field tab lists two things to put right and marks the first one with Start here](../images/help/field-problem.png)

Put the problem with **Start here** right first. **One fault hides others**, so the list may change after it.

## What Galaxia Field says

### This computer

| Problem | Do this |
|---|---|
| **The field cable is out of this computer** | Put the cable from the named switch port into this computer. The small light beside the plug comes on. No light: look whether the switch has power, then try another cable |
| **The field's network adapter is not on this computer**, **Choose the network adapter the field cable is in** | Windows gives a USB network adapter a new name in another USB port. Put it back in its old port, or press **Use ...**, or choose it on **Setup** |
| **This computer does not have its field address**, **... is missing one of its field addresses** | Press **Set the address**, on the field computer only. If the cable in that plug is this computer's internet, leave it there and use another network plug for the field |
| **Another computer runs this field**, **Galaxia Field also runs at ...** | Close Galaxia Field on one of the two. A driver station needs only Galaxia Driver Station |
| **This computer is still on the robot's network** | Press **Take it off** |
| **Windows may block the field from this computer** | Press **Open the firewall** |

### The switch and the field radio

| Problem | Do this |
|---|---|
| **Neither the switch nor the field radio answers** | Look whether the switch has power and this computer's cable is in the named port. Then the radio's power and cable. Just switched on: wait two minutes |
| **The switch does not answer at ...** | Compare its address on **Setup** with the one on the switch's own page. Check that SNMP is on there. An HP ProCurve 1700 put back to factory settings is at `192.168.2.10` |
| **The switch is at another address** | Press **Use ...** |
| **The switch is not set for ...**, **The switch was last set for another mode** | Hold **Hold to set the switch**. Not while a robot drives |
| **The field radio is off or unplugged** | Check its power and its cable |
| **The field radio is starting** | Wait a minute or two |
| **The field radio does not answer** | Wait two minutes. Check power and cable. Then switch it off, wait ten seconds, and switch it on. If the text says that its port is turned off in the switch, turn the port on in the **Network** tab and press **Apply to switch** |
| **The field radio is in none of the field's modes** | Hold the mode you want. The change puts the right [firmware](../network/radios.md#the-two-firmware-files) on it |

What it says about your robot and its key is on [the robot's page](robot.md#the-robot-does-not-connect).

### Galaxia FMS and the rest

| Problem | Do this |
|---|---|
| **Galaxia FMS is not running** | Press **Start Galaxia** |
| **Galaxia FMS does not let this app in** | In Galaxia FMS, **Setup → Accounts**, make an API token of the admin role, and put it into Galaxia Field's **Setup** |
| **Galaxia is not set up for this field's radio** | Press **Set it up** |
| **The field Wi-Fi router is off or unplugged** | Check its power, and the cable from its LAN side to the named port |
| **The internet is not working** | [Below](#the-internet-does-not-work) |

**What the field waits for** stands apart, such as a robot that is still off. That is no fault.

## The mode does not change

> [!IMPORTANT]
> Do not unplug the field radio while a change runs. It may be loading its firmware, which can take up to six minutes.

**The button is grey.** The reason is under it:

- **A match is running in Galaxia**: wait for its end, or abort it on **Match play**.
- **No firmware for ...**: put the file from Vivid-Hosting into the folder `C:\ProgramData\Galaxia\firmware` of an installed Galaxia, or
  choose it on the **Radio** tab. A Galaxia that was unpacked from a zip has the `firmware` folder beside the program. See
  [radio firmware files](../network/radios.md#the-two-firmware-files).
- **A mode change is already under way**: wait.

**A list opens in place of the change.** Each line that is not green says what is missing, some with a button. Put them right and press **Check again**.
**Switch anyway** goes on without.

**The change stopped on the way.** The line that failed says why.

| It stopped at | Mostly it is |
|---|---|
| This computer's address | Galaxia Field needs to run as administrator. Close it and start it from its own icon |
| The switch | It does not answer, or a port that the field needs is in a VLAN of something else. The text names the port |
| Radio firmware | The wrong file, or a file whose checksum is not known. See [radio firmware files](../network/radios.md#the-two-firmware-files) |
| **Radio as an access point** | The robot's key is not saved. **Radio** tab: enter or make the 6 GHz key, **Save**, and change again |

Then press **Put it back to ...** to return to the mode before, or hold the mode once more: steps that are already right are skipped.

## The internet does not work

In Galaxia Field open **Guide and test** at **Internet**. It tests each part in order, and the first line that is not right says what to do. Often it is one
of these:

- The router is in access point mode. It has to be in router mode.
- The place's network wants a login in a browser. Join a phone to the field's Wi-Fi, open any page, and log in there. It may have to be done again each day.
- The place's network lets only known devices in. Ask whoever runs it. The guide has the text for them.
- **... already in the list**, after **Turn on**: a fault of versions up to 1.6.0. Press **Turn on** again, or update to 1.6.1.

Matches, practice and the robot need no internet.

## Galaxia FMS does not start

| It says | Do this |
|---|---|
| **This computer does not have the address 10.0.100.5 at the moment** | On the field: the field's cable is out, the switch is off, or the address is not set. Galaxia Field's **Field** tab puts it right. Without a field: start it with `-dev` |
| **Another program uses it. Is Galaxia FMS running already?** | Look for its window in the taskbar. If there is none, restart the computer |
| **If that file is damaged: press OK, then rename it, do not delete it** | Do that with the file it names. Then copy the newest earlier one from the folders it lists, and give the copy the old name. See [when the database is damaged](../backup.md#when-the-database-is-damaged) |
| **A Galaxia FMS that was copied by hand runs from ...** | An older copy is open, with the matches of another folder. Close its window when no match is running, and start again |

Closed by mistake? Open it again. Teams, matches and results are still there.

On Windows that first message goes into the log and not onto the screen: if the window closes at once, read the end of `galaxia-fms.log`
([where it is](report-a-fault.md#the-logs)).

## One computer does not reach another

If a computer has Galaxia Guard, it lets in only the ones that were chosen. See [Which computers can open which](../computers.md#when-something-is-wrong).

## Still wrong?

- [FMS mode and normal mode](../network/modes.md) · [The field network](../field-network.md) · [Tell us](report-a-fault.md)
