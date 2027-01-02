---
title: Why does my robot lag?
description: Find out why the robot reacts late or loses its connection, from graphs of the delay, the radio signal, the data and the battery over the evening.
---

# Why does my robot lag?

For a driver who says "it reacts late", or when the robot was gone for a moment. Galaxia keeps how the connection was for the last day,
so you can look after it happened.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot or field radio yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).


## Look at it

1. Open **Run → Robot** and, under **Before you drive**, open **Why does my robot lag?**
2. Choose **half hour**, **4 hours** or **24 hours**.
3. Read the sentences on top. They say for how long the robot was slow or gone, and what most of those moments have in common.
4. Look at the graphs under them at the same moment: the delay, the radio's signal, what the robot sends, the battery.

![Four graphs over an evening. For eight minutes the delay is high while the radio signal is below its red line](../images/robot/robot-lag.jpg)

A moment counts as slow when the answer took more than 50 ms, when more than one answer in twenty took over 100 ms, or when none came.
What goes together is **a hint of where to look and no proof**.

## What the sentence means

| It says | Do |
|---|---|
| The radio's signal was weak | Look where the robot was. Move it nearer to the field's radio, and take metal away from around the robot's radio |
| The robot sent much, over 6 Mbit/s | Make camera pictures smaller or fewer, and publish fewer values |
| The battery was very low | A robot that browns out loses its connection too. Change the battery and look at [Voltage under load](check-the-robot.md#what-to-do-about-a-line) |
| The robot's program started again | Look for a crash in what the Driver Station prints, and for a loose power cable |
| The field's radio told nothing | Galaxia Field has to run on the field computer, or the signal is not known |
| The signal was good, the battery held and little was sent | Look at **Loop time**, and at the computer and the cables between it and the field's radio |
| That is too little to say why | There were fewer than three slow moments of 10 seconds. Drive on and look later |

## What it cannot see

The delay is measured **from the FMS's computer** to the robot's program and back. It goes through the program's loop, so a slow program looks
like a slow network. What happens between the driver's hands and the Driver Station's computer, such as a slow laptop, is not in it. The
Driver Station's own graphs show that computer's side.

## Next

- [Check the robot](check-the-robot.md) for how it is now
- [The network of the field](../network/index.md)
