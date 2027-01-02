---
title: Reach the robot from the field computer
description: Give the field computer an address on the robot's network, and choose which computers on the field can reach the robot.
---

# Reach the robot from the field computer

In normal mode the robot has its own network, `10.TE.AM.x`. This page is about the field computer's way into it, and about who else may reach
the robot. For a programmer's laptop, go to [A new computer to the robot](../joining.md).

> [!NOTE]
> Tried in simulation, and the address on a real Windows. Not tried with a real robot and radio yet.

## Reach the robot

Galaxia's **Robot** page, its recordings of the robot's data and the **Programming** page read the robot from the field computer. For that it needs an
address there.

1. Put the field in normal mode, with your team number on the **Radio** tab.
2. On the **Field** tab, at **This computer**, press **Reach the robot**. The same button is at the top of the **Network** tab.
3. It says **The robot answers**, or that it does not.

**Leave the robot's network** takes the address off.

- The address is `10.TE.AM.250`, or `.251` to `.253` if another computer has that. Do not give these to anything by hand.
- It goes away by itself: before a change to an FMS mode, when the team number changes, and when Galaxia Field closes. It does not come back by itself.
- In FMS mode it would do harm, because the field computer would look for that team's driver station in the wrong place.
- An address that somebody typed is shown too, and a change to an FMS mode takes it off for good.
- Nobody can open Galaxia at that address. Others use `10.0.100.5`.

## Who can reach the robot

**In normal mode every device on the field's network can reach the robot:** drive it, put code on it, open its pages. A list on the robot can stop that.

What you need: the robot on, normal mode, and a robot with the FIRST SystemCore image.

1. On the **Network** tab press **Who can reach the robot**.
2. The first time, press **Set the robot up**. This puts a small program on the robot, over SSH.
3. Press **Allow** at each device that should get in, such as the driver station computer. The field computer is on the list by itself, as `Field-PC`.
4. Press **Switch the list on**. Galaxia Field tries a new connection through the list. Only if that works does the list stay on. Otherwise it is off again within a minute.

**Remove** cuts a device off at once, **also one that is driving**. A USB cable to the robot always works.

What to know about it:

- The robot holds the list in its own firewall, by MAC address. It stays after a restart, and while Galaxia Field is closed. Somebody who copies an allowed MAC address gets in.
- It only works if the robot sees each device's own MAC address. Galaxia Field checks that, and does not switch the list on if the radios hide it.
- A laptop that was [let in to work on the robot](../joining.md) is put on the list and taken off by itself.
- Somebody who [signs in](../access.md) comes through the field computer. They reach the robot's pages without a place on the list, and can never drive.
- The robot's login is kept in `galaxia-field.yaml`. Galaxia Field tries the image's own password first. Change that password on the robot, and do not share the file.

What runs on the robot is described in
[mock-systemcore](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#who-can-reach-the-robot).

## If it does not work

| What you see | Do |
|---|---|
| **Reach the robot** is grey | The reason stands beside it: FMS mode, a match, or no team number |
| The address is there, and the robot does not answer | The robot is off, or its radio is not linked: look at **Connections** |
| The list does not switch on | The radios hide the devices' addresses, or the robot did not take the password |
| You locked yourself out | Use a USB cable to the robot |

Next: [The Robot page](../robot-data.md), [A new computer to the robot](../joining.md).
