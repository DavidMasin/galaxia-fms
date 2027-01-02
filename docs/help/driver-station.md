---
title: The driver station
description: The Driver Station does not connect to the FMS, Galaxia Driver Station is not ready to drive, or its stops are not linked.
---

# The driver station

For whoever sits at a [driver station computer](glossary.md#driver-station-computer). Two programs run there: the FIRST
[Driver Station](glossary.md#driver-station), which talks to the robot, and [Galaxia Driver Station](glossary.md#galaxia-driver-station),
which checks everything around it.

## The Driver Station does not connect to the FMS

**In Normal mode, and in FMS mode with the driver stations in control, that is right.** Galaxia turns Driver Stations away on purpose there, so
that each one enables its own robot. Nothing is broken.

**In FMS mode**, go through this:

1. The cable goes into the port of this station on the field's switch. Galaxia Driver Station names the port.
2. A match with your team at this station is loaded in Galaxia. Without one, the port gives the computer no address. Wait half a minute after
   loading.
3. The Driver Station has your team number.
4. The computer gets its address by itself (DHCP). An address that was typed in for Normal mode gets in the way: Galaxia Driver Station
   offers **Get the address by itself** and keeps the old one.
5. Close the Driver Station and open it again.

If **Match play** says that a team **belongs in** another station, the cable is in the wrong port. Move the cable, or put the team at that
station. Galaxia says this only on a field with a Cisco switch (Layer 3). On other fields follow the cable with your eyes.

If no driver station connects, look at the field computer: Galaxia FMS has to run there, at the address `10.0.100.5`. See
[the field and its network](network.md).

## Not ready to drive yet

Galaxia Driver Station goes through these in order. Lines below the first problem wait: **Looked at once the ones above are right.**

| Line | It says | Do this |
|---|---|---|
| **Station** | Choose the station this computer plays at | Choose it below the list, or press **This is ...** if it is offered. Until then the stops act for Red 1 |
| **Network cable** | No network cable has a link on this computer | Plug it in. The small light beside the plug comes on. If not, try another cable, and look whether the switch has power |
| **This computer's address** | The network gave this computer no address | In FMS mode: load a match with a team at this station. In Normal mode: the computer needs a fixed address in `10.0.100.x`, with a last number nobody else has, to reach the field. To reach the robot it needs a second one, `10.TE.AM.x`: the button in the last row of this table adds it |
| | ... is an address of another network, not the field's | The cable goes to a wall socket or a home router. Put it into the field's switch |
| | This computer is on the field's own network | Put the cable into the port of your station |
| | Galaxia has no team at ... | Load a match with a team at this station, or choose the right station |
| | This computer is plugged in at ..., but the app is set to ... | Press **This is ...** if you play there. Otherwise move the cable |
| | It has a fixed address | Press **Get the address by itself** |
| | Its fixed address was taken off for FMS mode | Press **Put ... back** |
| | It has no address on the robot's network | Press the button beside it: **Reach the robot too** or **Add an address for the robot** |
| | This computer has 10.0.100.5, the FMS computer's address, left from the simulation | Run `simulation-address.ps1 -Remove` as administrator, or restart the computer |
| **Field app** | Galaxia Field does not answer | [It does not find the field](#it-does-not-find-the-field) |
| | It answers, but cannot tell which mode the field is in | Look at the **Field** tab on the field computer |
| **FIRST Driver Station** | It is not where it is usually installed | Install it, or paste its path at the bottom of the page |
| | It is not open | Press **Open it** |
| | It is open, but not connected to Galaxia | Set its team number. Then close it and open it again |
| **Robot's radio** | Not connected to the field radio | [The robot does not connect](robot.md#the-robot-does-not-connect) |
| | The field radio does not answer | [The field radio](network.md#the-switch-and-the-field-radio) |
| **Robot's computer** | The radio is connected, but nothing answers | Wait a minute. Then check the cable from the robot's radio to its computer, and the team number |
| **Robot code** | The robot is on, but no robot code runs on it | [No robot code](robot.md#the-radio-is-connected-but-there-is-no-robot-code) |
| **E-stop button** | In a match it may stop nothing, or the buttons here stop nothing yet | [The stops are not linked](#the-stops-are-not-linked) |

Disable the robot before you press a button that changes the address: the connection drops for some seconds.
These buttons are refused during a match.

## The stops are not linked

> [!WARNING]
> Start no match in FMS mode while a driver station says this. Its **E-STOP** may stop nothing. Use the field's own stop and **Abort match**.

| It says | It means | Do this |
|---|---|---|
| **Stops are not linked**, **No stop is linked** | The buttons stop nothing | In FMS mode: open Galaxia FMS on the field computer and check the cable. In Normal mode: open the FIRST Driver Station |
| **May stop nothing in a match: use the field's E-stop** | The link to Galaxia FMS is not there yet | Wait some seconds. If it stays, as above |
| **Stops nothing: the Driver Station is not open** | In Normal mode the button presses the Driver Station's space bar | Open the Driver Station |
| **Only the robot this computer drives** | That is right for Normal mode | Nothing |
| **STILL ENABLED: ...** | The robot was not stopped | Do what it says, at once |
| **Galaxia has not confirmed it: use the field's stop** | Nobody knows whether the stop arrived | Use the field's stop |

If **Match play** says that a stop panel has a fault after this link was lost, [clear the fault](devices.md#a-stop-is-held).

## It does not find the field

**Galaxia Field does not answer**, or **Field not found**:

1. Start Galaxia Field on the field computer, and look at the top of its **Field** tab.
2. If it says **Windows may block the field from this computer**, press **Open the firewall** there.
3. On this computer, open **Field app address** and type `10.0.100.5:8770`.
4. In FMS mode a fixed address on this computer keeps it from the field computer. Press **Get the address by itself**.

**To switch the field from here, let this computer in once** is not a fault. On the field computer open **Access**, compare the code, and press **Let it
in**. The stops work without it.

## Still wrong?

- [Everything Galaxia Driver Station does](../field-modes.md#the-driver-station-app) · [The robot](robot.md) · [Tell us](report-a-fault.md)
