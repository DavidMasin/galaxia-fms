---
title: Connections and health
description: What Galaxia Field says about the radio, switch, robots and devices, now and over a whole event.
---

# Connections and health

Galaxia Field watches everything that the field needs. Three places show it: what is wrong now, what is connected now, and how it went over the whole
event. This page is for whoever looks after the field during an evening.

## What is wrong now

At the top of the **Field** tab stands what is to be put right, with what to do first, and a button where Galaxia Field can do it. The number on the tab counts these.

| It watches | For example |
|---|---|
| This computer | the field's cable is out, another network adapter, no field address |
| The switch | it does not answer, it has another address, its ports are set for another mode |
| The field radio | off, silent, on firmware of no mode, set for another team or key |
| Galaxia | not running, not set up for this radio, not letting Galaxia Field in |
| Around it | the firewall, the Wi-Fi router, the internet, a second Galaxia Field on the network |

One fault often hides what is behind it. So what only follows from another problem is not listed: put the first one right, then look again. Robots that have not connected yet
stand apart, under **The field also waits for**.

**Nothing is changed until you press a button.** A button that could cut robots off is refused during a match.

Every message, with what to do, is on [Network problems](../help/network.md).

## What is connected now

**Connections**, on the same tab, lists everything the field is reaching:

| | Who looks | How often |
|---|---|---|
| Field radio | Galaxia Field, at the address of each mode | 3 s |
| Switch | Galaxia Field, over SNMP (only an HP ProCurve 1700) | 10 s |
| Galaxia FMS | Galaxia Field | 3 s |
| Each robot, in FMS mode | Galaxia, in three steps: driver station, robot radio, robot code | 1 s |
| The robot, in normal mode | the field radio: is the robot's radio linked | 3 s |
| The Wi-Fi for devices | the link of its switch port | 10 s |
| Each field device that was approved | Galaxia | 3 s |

| It says | That means |
|---|---|
| **Connected** | it answers |
| **Trying to connect** | it has not answered yet. The line says what it waits for |
| **Connection lost** | it answered before, and stopped. Galaxia Field keeps trying |
| **Not watched now** | this mode does not need it |

For a robot, the step that turns is where it is stuck. If the driver stations are in control, only the robot's radio can be seen.

## How it went

The **Health** tab keeps a record of the event, so that after a day you can see what let the field down, and when.

- **A line for each thing:** green is connected, amber is trying, red is lost, grey is not needed, and striped means that Galaxia Field was not running. Beside it is the share of the time
  that it was up when it was needed, and how often it dropped. Click it for the reasons.
- **Switch ports** (HP ProCurve 1700): how often each cable lost its link, and the errors on it. Errors that keep rising on one port mean a bad cable or plug.
- **Cameras**, while Galaxia runs.
- **What happened:** every change, the newest first. **Problems only** leaves the faults.

**Download report** saves it as a file for a spreadsheet. **Start a new event** empties it, so download first. The record survives a restart.

## Try it

`galaxia-field -simulate -simulate-fault radio` shows a field with a fault, without any equipment: [Try it without a field](try-without-a-field.md).
