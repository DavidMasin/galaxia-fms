---
title: The robot does not connect or move
description: What to do when the robot will not enable, does not connect, has no code, does not come back after a stop, or lags.
---

# The robot does not connect or move

For the drive team and the programmers. Go from top to bottom: each part needs the one before it. First look at
[which mode](glossary.md#fms-mode) the field is in, at the top of Galaxia Field or Galaxia Driver Station, because the answer depends on it.

## The robot will not enable

| The field is in | Who enables the robot | Look at |
|---|---|---|
| **FMS mode** | Galaxia, when a match or a practice run starts. The Driver Station's own enable does nothing | **Match play** or **Practice**: [what the start waits for](match.md#not-ready-to-start) |
| **FMS mode, driver stations in control** | The Driver Station | The Driver Station itself |
| **Normal mode** | The Driver Station | The Driver Station itself |

If the robot is in a match and stands still while others drive:

1. Is its station bypassed? On **Match play** a station with **Bypass** on stays disabled.
2. Was it stopped? After an [E-stop](glossary.md#e-stop) it stays off until the match is over. After an [A-stop](glossary.md#a-stop) it drives again
   when autonomous ends.
3. Are **DS**, **Radio** and **Robot** green for its station? If not, go on below.

## The robot does not connect

On **Match play** each station has **DS**, **Radio** and **Robot**. The first one that is not green is the one to fix.

**DS is not green:** see [the Driver Station does not connect to the FMS](driver-station.md#the-driver-station-does-not-connect-to-the-fms).

**DS is green, Radio is not:**

1. Switch the robot on and give its radio two minutes.
2. In FMS mode, load a match with the team in it. The field radio has a team's network only while that team is at a station.
3. Still nothing? The robot's radio has another team number or another key than the field. In Galaxia Field open **Radio** and use
   **Program a robot radio**, with the robot's radio on a cable. For another team's robot use **A visiting team's radio** there.

**In Normal mode** there is no station. Galaxia Field says **is not connected** for your team under what it waits for. Its radio has to
be programmed with the same team number and 6 GHz key that the **Radio** tab has.

| Galaxia Field says | Do this |
|---|---|
| **The field radio is not an access point** | Press **Set the field radio** |
| **The field radio is set for team ...** | The same button. First see that the **Radio** tab has your team |
| **The field radio has another Wi-Fi key than your robot** | The same button |
| **The robot's Wi-Fi key is not saved in this app** | Type the team number and the 6 GHz key on the **Radio** tab and save |

A robot that is connected drops for about a minute when you set the field radio.

## The radio is connected, but there is no robot code

1. Just switched on? The robot's computer takes about a minute, and the code up to a minute more.
2. Check the cable between the robot's radio and its computer.
3. Check that the robot's computer is set to your team number.
4. Deploy the code from WPILib. A new or newly written SD card has none.
5. Deployed already? Read the Driver Station's messages: code that crashes starts over and over.

## The robot does not come back after a stop

| What stopped it | How it comes back |
|---|---|
| The space bar | Find out why first. Then switch the robot off and on |
| **E-STOP** in a match in FMS mode | It stays stopped until the match is over, and as long as a wired button or a stop device is pressed |
| A stop device that lost its connection | [Clear its fault](devices.md#a-stop-is-held), once the field is safe |
| **Abort match** | Commit or discard the result, load a match, and start again |

## The Robot page says "Not connected"

**Run → Robot** reads the robot from the field computer. In Normal mode that computer needs an address on the robot's network:

1. On the field computer, in Galaxia Field, tab **Field**, press **Reach the robot**.
2. It says whether the robot answers. Go back to the Robot page.

The address goes away by itself when the mode changes, when Galaxia Field closes and when the computer restarts. Press it again then.

| The button says | Do this |
|---|---|
| The team number is not set on the Radio tab | Set it there |
| The field's mode is not known, because its radio does not answer | Fix the [field radio](network.md#the-switch-and-the-field-radio) first |
| This is for normal mode | In FMS mode Galaxia reaches the robot another way: load a match with your team |
| The switch is still set for another mode than the field's radio | Choose Normal mode again |
| A match is running in Galaxia | Wait for it to end |

## I cannot put code on the robot

A laptop that is new here has to be let in once: see [A new computer to the robot](../joining.md). If it worked before, open Galaxia Join on
the laptop. Its page says what is missing, and [this list](../joining.md#when-something-is-wrong) says what to do.

If one computer reaches the robot and another does not, the robot may have a list of its own. On the field computer: **Network**,
**Who can reach the robot**, and press **Allow** for that computer.

If somebody's time has ended, whoever runs the field lets the laptop in again. See
[When a computer's time ends](../access.md#when-a-computers-time-ends).

## The robot lags or drops out

1. Press **Run → Robot → Why does my robot lag?** and do what it says.
2. Press **Check the robot** on the same page before you drive again. It looks at the battery, the code, the joysticks and more.
3. Look for a brownout: put in a charged battery, and pull at its cables and at the main breaker's.
4. If the computer drives over Wi-Fi, use a cable.

More is in [Check the robot before you drive](../robot-data.md#check-the-robot-before-you-drive).

## Still wrong?

- [The driver station](driver-station.md) · [The field and its network](network.md) · [Tell us](report-a-fault.md)
