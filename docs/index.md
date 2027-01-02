---
title: Galaxia FMS
description: A field management system for an FRC practice field. It runs any game from a file, has plug-and-play field electronics, and works without a schedule.
---

# Galaxia FMS

**Galaxia FMS runs an FRC practice field: the matches, the scores, the screens, the field's sensors and lights, and the cameras.**
It is for a team with a field of its own, or for teams that share one.

![Match play while a match runs: six robots connected, blue 21, red 35, and a large red Abort match button](images/start/match-play.png)

*A 2025 match with six pretend robots.*

[**Try it in ten minutes on one computer**](start/try-it.md), without a field or a robot. Or read
[what it is](start/index.md) and [what you need](start/what-you-need.md) first.

## What it does

<div class="cards" markdown>

- **[Runs any game](games/index.md)**<br>
  A game is one file: its phases, points, fouls and sounds. Four games come with it, and you can write this year's.
- **[Practice without a schedule](practice.md)**<br>
  A whole match, one part of it, a drill, or free driving. Every run is kept, with its driver.
- **[Plug-and-play field electronics](devices/overview.md)**<br>
  Buttons, sensors, counters and lights join over Wi-Fi or USB, and you choose on a page what each one does.
- **[Cameras and recordings](cameras/overview.md)**<br>
  The cameras film every time the robot is enabled. Look at it again from every side, on one clock.
- **[The robot's data](robot/index.md)**<br>
  Live values, graphs and recordings for the programmers, and a check before you drive.
- **[A phone app](app.md)**<br>
  Scoring, practice, the field's state and a second stop, on an iPhone or an Android phone.

</div>

## Choose your way in

| You are | Start with |
|---|---|
| A mentor who sets up a field | [What you need](start/what-you-need.md), then [Setting up a field](setup/index.md) |
| Running the field tonight | [How a field evening goes](start/field-evening.md), then [the handbook](handbook.md) |
| A programmer | [Robot and programming](robot/index.md), and [getting your laptop to the robot](joining.md) |
| A drive coach | [Driver practice](practice.md) |
| Building field electronics | [Build your field's electronics](electronics/index.md) |
| A developer | [For developers](develop/index.md) and [the API](api/index.md) |
| Stuck | [Help](help/index.md), and [the glossary](help/glossary.md) for a word |

## How far it is

Galaxia is **work in progress**. It is used on one practice field and is being tried there part by part. Most of it has run
only in simulation: with pretend robots, switches, boards and cameras.

| Part | Seen on real equipment | Not reported from real equipment yet |
|---|---|---|
| Matches | In November 2026 the FMS saw a robot through a VH-109 access point, and a driver station connected to it | A full match with six robots |
| Normal mode | First tried on 1 January 2027. The practice clock did not start, and turning on the internet failed. Both were repaired in 1.6.1 | The two repairs |
| Stops | | **Every stop that goes through Galaxia.** Try each one yourself before you count on it |
| Field electronics | | The ready-made boards, lights and stop buttons |
| Cameras | Three cameras gave pictures and were measured in place in December 2026 | Recording a whole evening, the livestream, DogLog |

Each page says so where its part has not met the real thing.

> [!WARNING]
> Galaxia's stops go through the network, so they are an extra stop and never the only one. Somebody always sits at the
> Driver Station, and the robot's main breaker stays within reach. Read [Stopping a robot](run/stops.md)
> before you enable one.

## Where it comes from

Galaxia FMS is built on [Cheesy Arena](https://github.com/Team254/cheesy-arena) by Team 254, and keeps its match control, driver
station connection and network setup. Its [licence](https://github.com/Galaxia5987/galaxia-fms/blob/main/LICENSE) allows use for
testing, scrimmages, off-season events and evaluation, and limits passing on changed copies. Galaxia is not affiliated with or
endorsed by Team 254 or *FIRST*.
