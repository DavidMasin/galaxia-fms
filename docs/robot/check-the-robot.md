---
title: Check the robot
description: Find out in a few seconds what is wrong with the robot before you drive - battery, CAN bus, loop time, radio - and what to do about each line.
---

# Check the robot before you drive

For whoever is about to enable the robot. **Check the robot** lists what the robot and the field's radio say is wrong, the worst
first, and what to do about it. It takes about three seconds.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot or radio yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> **"Nothing wrong was found" does not mean that the robot is safe to be near.** The check only reads. It cannot enable, disable or
> stop the robot. [Which stop works](../run/stops.md) depends on the mode; the main breaker always does.

## What you need

- **Run → Robot** in Galaxia FMS says **Disabled, says the robot**, so it is connected ([the first time](../robot-data.md#the-first-time)).
- For the line **Radio link**: Galaxia Field runs on the field computer.
- Your account may reach the robot.

## Do it

1. Disable the robot and wait some seconds. Only then can the battery be judged at rest.
2. On **Run → Robot** look at the strip **Before you drive**. It is always live. A tick is well, a triangle wants a look, a cross is wrong,
   and a question mark is *not known*.
3. Press **Check the robot**. The list opens, with what to do under each line.
4. Put the crosses right first. Press **Check the robot** again.

![The list of a robot with an empty battery, a brownout, a slow loop and CAN errors](../images/robot/robot-check.jpg)

## What to do about a line

| Line | Usual cause | Do |
|---|---|---|
| **Battery** | Not charged, or old | Put a charged one in. [Batteries](../batteries.md) says which |
| **Voltage under load** | A tired battery, a loose cable, too much current | Another battery, then pull at the battery's and the main breaker's cables, then set current limits |
| **CAN bus** | A device without power, a loose wire, a missing 120 ohm | Find the device that does not answer in Phoenix Tuner or REV Hardware Client, and look at the wire just before it |
| **Loop time** | The periodic code waits or prints | Look for reading a file, a slow sensor, many prints |
| **Robot code** | Changes that are not committed; or the program starts again and again | Commit. When nobody deployed, read what the Driver Station prints |
| **Driver Station**, **Joysticks** | Not open, wrong team number, controller unplugged | Look at the Driver Station's USB tab |
| **Radio link**, **Delay to the robot** | Far away, metal around the radio, too much data | [Why does my robot lag?](why-it-lags.md) |
| **Emergency stop** | Somebody pressed it | Find out who and why before you let it go |
| **The program's own warnings** | Your code says it | Read them on the Robot page |

Every limit, such as 11.8 V for an empty battery, is in [the table of the Robot page](../robot-data.md#check-the-robot-before-you-drive). They are
guidance and not rules of a game.

## When much is "not known"

The check knows only what the robot's program publishes. What nobody tells is listed under **What nobody tells** and never counts as well.
**AdvantageKit** publishes nearly all of it by itself. With **DogLog** or your own code, log the values you want in the check by
[these names](../robot-data.md#what-the-program-has-to-publish). The smallest useful set is in [Log with DogLog](doglog.md#the-lines).

**Lost packets** is known only in FMS mode, where the Driver Station tells the field.

## Next

Drive, and [look at the run again](replay.md).
