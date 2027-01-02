---
title: How a field evening goes
description: One page with the whole evening on a practice field with Galaxia FMS, from turning it on to closing up, with links to the steps.
---

# How a field evening goes

For whoever runs the field for the first time, or wants to know what an evening asks of them. This is the overview. The steps, with pictures, are in
[the handbook](../handbook.md), which Galaxia FMS also shows under **Handbook**, without internet.

> [!NOTE]
> **Tried in simulation only.** A whole evening like this has not been reported from a real field yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

**Before you start**, the two computers are [installed](../handbook.md#1-install-the-two-computers) and the field is
[set up](../handbook.md#2-set-up-the-field). Both are done once.

```mermaid
flowchart TB
  A["Turn it on"] --> B["Choose the mode"]
  B --> C["Try the stops"]
  C --> D["Programming, practice<br>or matches"]
  D --> E["Close the field"]
```

## The evening

1. **Turn it on.** Switch, field radio and Wi-Fi first, then the two computers. Galaxia Field shows what is not right yet, and what to do about it.
   [Open the field](../handbook.md#3-open-the-field)
2. **Choose the mode.** In Galaxia Field, press and hold **Normal mode** for one robot that its own Driver Station enables, or **FMS mode** for practice
   runs and matches that Galaxia enables.
3. **Say how a robot is stopped.** Everybody who drives should know it before a robot is enabled, and it is not the same in the two modes:
   see the table below. Then try each stop once.
4. **Do what you came for.** Often more than one of these:
    - **Programming**, in either mode: [work on the robot's code](../handbook.md#work-on-the-robots-code)
    - **Driver practice**, with a run that starts again with one press: [practise driving](../handbook.md#4-practise-driving)
    - **Matches**, with teams from a queue or a schedule: [run matches](../handbook.md#5-run-matches)
5. **Look at it again.** Each run links to its recording, if the field has cameras:
   [films of what the robot did](../handbook.md#films-of-what-the-robot-did)
6. **Close the field.** Commit the last match and switch the robots off, then follow the steps of [closing the field](../handbook.md#7-close-the-field).

## Which stop works when

| | Normal mode | A match or a run in FMS mode |
|---|---|---|
| Space bar on the Driver Station | **Yes.** This is the stop | Do not count on it. The Driver Station ignores it while it is connected to an FMS |
| **E-STOP** in Galaxia Driver Station | It presses the space bar for you | Yes, through the network |
| **Abort match**, or **Stop** on the Practice page | No, Galaxia does not hold the robot | Yes, every robot, through the network |
| Wired stop buttons of the field | No | Yes, through the FMS |
| The robot's main breaker | **Yes** | **Yes** |

These are how the stops are made to work. **None of the stops through the network has been reported from a real robot yet**, so try each one
with the robot on blocks before you count on it.

There is a third mode, **FMS mode, driver stations in control**. For stops it is like normal mode: each robot is stopped at its own Driver
Station, and **Abort match** stops nothing.

> [!WARNING]
> A stop through the network can fail with the network. Somebody sits at each Driver Station, and somebody can reach the robot's main breaker. If a robot
> does not stop in a match, pull the network cable out of its driver station computer.

## Who does what

One person can run practice alone. For matches with several teams it helps to have:

- a **field operator** at the field computer, who watches **Match play** and does nothing else during a match
- a **scorer** for each alliance, on a tablet
- a **head referee**, who calls fouls on a tablet
- **one person at each Driver Station**

## If something goes wrong

[When something is wrong](../handbook.md#when-something-is-wrong) in the handbook is for the evening itself. [Help](../help/index.md) starts from what you see.

## Next

- [The handbook](../handbook.md)
- [First evening on the real field](../first-try.md), for the very first time with a real robot
