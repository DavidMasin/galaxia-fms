---
title: A programmer's evening
description: What a programming team gets from the field in one evening - join the laptop, check the robot, drive with live values, and look at every run afterwards.
---

# A programmer's evening

For a team that writes robot code and wants to try it on the field. This page goes through one evening from the first laptop to
going home, with a link to the details at each step. No match and no schedule is needed.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> **Keep a hand near the stop.** Which stop works depends on [the mode](../field-modes.md#the-modes):
>
> - **Normal mode**, and **FMS mode, driver stations in control**: the robot is stopped at its own Driver Station. Enter disables
>   it, the space bar is the E-stop. The field's stop buttons and Galaxia's
>   **Stop** and **Abort match** do nothing to a robot there.
> - **A match in FMS mode**: use the field's stops. WPILib's guide says that a Driver Station connected to a field ignores those
>   two keys. That has not been tried with Galaxia, so do not rely on the space bar there.
>
> In every mode the robot's main breaker stays within reach. Try new code with the robot on blocks first. Nothing on the pages
> below stops a robot. More is in the [handbook](../handbook.md#stopping-a-robot).

## Before the evening

- The field is in **normal mode** ([the modes](../field-modes.md#the-modes)), and Galaxia FMS runs on the field computer.
- The field computer can reach the robot. If not, press **Reach the robot** in Galaxia Field
  ([how](../field-modes.md#reach-the-robot)).
- The robot's program logs something. With Java, [a few lines with DogLog](doglog.md) are enough; AdvantageKit works too.

## The evening

1. **Join your laptop.** On the field's Wi-Fi open `http://join.local`, start Galaxia Join, and have somebody let it in
   ([A new computer to the robot](../joining.md)). You should see **You can put code on the robot**. This is done once for each laptop.
2. **Say that you have the robot.** On **Run → Robot**, under **Who has it**, press **Change** and write your name, so that two people do
   not deploy at once.
3. **Put your code on the robot**, as always. **Code** on the same page shows the commit that runs, if the program says it.
   **Run → Code on the robot** [keeps a journal of it](../code-journal.md): write there what you changed.
4. **Check the robot.** Press **Check the robot** and put right what it lists ([Check the robot](check-the-robot.md)).
5. **Pin the values you work on** under **All values**, and drive. Each pinned value is a graph of the last 30 seconds.
6. **Mark what you see.** **Mark this moment** keeps the moment of your press; type what it was afterwards.
7. **Look at it after.** Every enable was recorded by itself. Open it, say **Worked** or **Did not**, and lay two over each other
   ([Look at a run again](replay.md)).
8. **Change the battery** when **Run → Batteries** says so ([The robot's batteries](../batteries.md)).

![The Robot page: battery, code, the strip "Before you drive", four pinned graphs and the list of recordings](../images/robot/robot-page.jpg)

It works on a phone too:

![The Robot page on a phone, with the button Check the robot](../images/robot/phone-robot.jpg){ width="300" }

## Going home

**The whole evening**, on **Run → Code on the robot**, shows the evening on one page: starts of the program, time enabled, the lowest
battery, notes. **Make a PDF** gives it to a mentor who was not there. It has names of people and computers in it.

Recordings stay on the field computer and are not in the field's backup. Download the ones you want to keep
(**Download for AdvantageScope**).

## If it does not work

| What you see | Do |
|---|---|
| **Not connected** on the Robot page, and the robot is on | Press **Reach the robot** in Galaxia Field, on the field computer ([more](../robot-data.md#the-first-time)) |
| The page asks for a team | Press **Settings** and enter it. Galaxia cannot know the robot when several teams are on its list |
| **Code** says nothing | The program has to say which code it is: [two files to copy](field-in-code.md#which-code-is-on-the-robot) |
| A recording has nearly nothing in it | The program publishes no values: [Log with DogLog](doglog.md) |
| The robot reacts late | [Why does my robot lag?](why-it-lags.md) |

## More for programmers

- [The field for the programmers](../programming.md): sensors, lamps and measurements without a match
- [The field in your robot code](field-in-code.md): the same sensors and lamps from Java, Kotlin and Python
- [Compare one autonomous over the code versions](../compare-autonomous.md)
- [Open a log file with its films](../log-files.md)
- [A Raspberry Pi as a robot controller](mock-systemcore.md)
- [The robot on the phone](../robot-on-the-phone.md)
