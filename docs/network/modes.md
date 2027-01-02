---
title: FMS mode and normal mode
description: What the modes of a Galaxia field are, how to switch between them with one press, and what to do when a switch stops.
---

# FMS mode and normal mode

Galaxia Field changes the whole field between matches and programming with one press: the radio's firmware, the switch's
VLANs, the field computer's address and Galaxia FMS. This page is for whoever runs the field computer.

You need Galaxia Field set up with your switch and radio ([A Layer 2 switch, step by step](layer-2-switch.md)), and
both [firmware files](radios.md#the-two-firmware-files).

> [!NOTE]
> Both modes have been used on a real field with a VH-109. We have no record yet of Galaxia Field doing a **whole** change by
> itself on real equipment, with the switch's VLANs and the radio's firmware. Watch the first one, and
> [tell us](https://github.com/Galaxia5987/galaxia-fms/issues) how it went.

![The Field tab of Galaxia Field in normal mode: what to put right, and a card for each of the three modes](../images/network/field-tab.png)

## The modes

| | FMS mode | FMS mode, driver stations in control | Normal mode |
|---|---|---|---|
| For | matches | practice with several robots, without starting matches | programming, testing one robot |
| Who enables a robot | Galaxia FMS | each Driver Station, its own | the robot's Driver Station |
| Robots | up to six | up to six | one team |
| Field radio's firmware | access point, **Practice** | the same | ordinary VH-109 firmware, as an access point |
| Field radio's address | `10.0.100.2` | the same | `192.168.69.1` |
| Switch | each station in its own VLAN | the same | every port in the field network |
| Galaxia FMS | started | started | left as it is, and turns driver stations away |

The field computer has `10.0.100.5` and `192.168.69.5` in every mode, so it reaches the radio on either firmware. Its port and
the switch's own address never change, so that Galaxia Field cannot cut itself off.

### FMS mode with the driver stations in control

The network is that of FMS mode, and Galaxia still sets up the access point for the loaded match. But it turns the driver stations
away, and a Driver Station that finds no FMS runs on its own. Load a match with the teams in their stations: without that the
access point has no network for them.

> [!WARNING]
> **In this mode the FMS's E-stops and A-stops do nothing.** Each robot is stopped at its own Driver Station: Enter disables it, the
> space bar is the E-stop. The E-STOP button of Galaxia Driver Station presses that space bar. Keep the robot's main breaker
> within reach.

A match can still be started for its timer and score. Galaxia then counts a robot as connected once its radio is linked. Changing between this mode and
FMS mode changes one setting and takes seconds.

### Galaxia in normal mode

Galaxia may keep running, for its screens, field devices and the programming pages. It turns every driver station away, so no
Driver Station shows an FMS by accident. Its stops do not reach a robot in this mode either: use the Driver Station's own.

## Switch the mode

1. Make sure that nobody drives. A change cuts every robot off.
2. On the **Field** tab, **press and hold** the mode's button for a second. The hold is there so that nobody does it by accident.
3. The checks run first. If all are green the change starts. If not, you see a list. Press the button beside a line that Galaxia
   Field can fix, or **Switch anyway**.
4. Watch the steps. A change of firmware takes two to three minutes, and at most six.
5. It ends with the mode's name and **is ready**.

> [!CAUTION]
> Do not unplug the radio while its firmware is changing.

**Check** runs the checks alone. **What changes?** shows the VLANs and what will be sent to the switch, before anything is sent. A
step that finds everything right says **Already right**, so holding **Run the checks again** on the mode in use is a quick test
of the field.

You can also switch from [Galaxia Driver Station](driver-station-app.md#letting-this-computer-change-the-field), once that
computer was let in.

![What changes? for FMS mode: the VLANs of each port, and what is to be done on the switch](../images/network/what-changes.png)

### What the steps do

| Step | What happens |
|---|---|
| **Leave the robot's network** (FMS modes) | Takes off the address that [Reach the robot](reach-the-robot.md) gave this computer. If Windows keeps it, the change stops here |
| **This computer's address** | Sets the field addresses. Windows wants an administrator for it, so Galaxia Field asks when it starts |
| **Switch VLANs** | Sets them, or shows you what to click and waits. See [Switches](switches.md) |
| **Radio firmware** | Finds the radio, sends it the mode's firmware, and waits until it comes back |
| **Radio as an access point** (normal mode) | Gives the radio your team number and key, so that your robot links to it |
| **Start Galaxia FMS** (FMS modes) | Starts it if it does not run |
| **Galaxia's field network** (FMS modes) | Turns the setting for the access point on, and the one for a Cisco switch off |
| **Your robot's Wi-Fi key in Galaxia** (FMS modes) | Gives Galaxia your team's key, if one is saved on the **Radio** tab |
| **The FMS enables robots**, **Driver stations in control** or **Driver stations off Galaxia** | Who enables the robots |
| **Check everything** | The radio answers in the new mode, and Galaxia too |

### Ports that are not the field's

A switch may also carry something else, such as a building's internet in a VLAN of its own. On an HP ProCurve 1700 Galaxia
Field reads every port first:

- A port that the field does not use, in a VLAN that Galaxia did not set up, stays there. **What changes?** names it.
- A port that the field does need, in such a VLAN, stops the change before anything is changed, and you are told which one.

On the other switches only the ports that the field uses are ever named.

## When a change is refused

Nothing has been changed yet. The reason stands under the mode's button.

| Reason | Do |
|---|---|
| A match is running in Galaxia | Wait for its end, or abort it |
| Galaxia runs and does not say whether a match is running | Close Galaxia, or let Galaxia Field in again (an **Admin API token** in **Setup → Galaxia FMS**) |
| The mode's firmware file is missing | Put it into the `firmware` folder, or choose it on the **Radio** tab |
| Another change is under way | Wait for it |

## When a change fails

Press **Put it back to** and the mode the field was in. It runs that mode's steps, and skips what was never changed. A radio that had
already taken its new firmware goes on with it whatever you press: leave it plugged in, and the next change waits for it.

| The change stopped at | Look at |
|---|---|
| This computer's address | Start Galaxia Field as an administrator. Is the right adapter chosen in **Setup → Field**? |
| Switch VLANs | It shows what is left to set by hand. Set that on the switch; then it goes on, or press **Done** |
| Radio firmware: the radio does not answer | Its power, and its cable in the radio's port of the switch (7 unless you changed it) |
| Radio firmware: refused | A wrong or damaged file: [which files](radios.md#the-two-firmware-files) |
| Radio as an access point | The team's key on the **Radio** tab: 8 to 16 letters and digits |

## Why the VLANs stay when the driver stations are in control

Whether a robot is enabled by the FMS depends only on whether its Driver Station reaches the FMS. The VLANs have nothing to do with it, and
this access point needs them: each team's Wi-Fi is in its station's VLAN, so a station port outside that VLAN would have no way to its robot.

Next: [What the Field tab says is wrong](connections-and-health.md), [Stopping a robot](../handbook.md#stopping-a-robot),
[A new computer to the robot](../joining.md).
