---
title: Questions people ask
description: What Galaxia FMS costs, what it needs, which games it runs, how it differs from Cheesy Arena, and what was tried on a real field.
---

# Questions people ask

For teams who wonder whether Galaxia is for them. Short answers, each with the page that has more.

## Is it allowed at official FRC events?

No. Official events use FIRST's own system. Galaxia is for your own practice field, scrimmages and off-season events. It is not made, checked or
supported by FIRST or by Team 254.

## What does it cost?

The software costs nothing. You need your own computers, network and field parts; what you need depends on
[how far you want to go](#what-do-i-need). Sending films to [DogLog](../doglog.md#what-it-costs) uses a storage company that may charge you above a free amount.

## May I change it and pass it on?

It is a changed version of Cheesy Arena, so Team 254's licence holds. You may use and change it for testing, scrimmages, off-season events and evaluation.
Passing on a changed version needs Team 254's permission; a fork on GitHub for a pull request is allowed. Read the
[licence](https://github.com/Galaxia5987/galaxia-fms/blob/main/LICENSE) and the [notice](https://github.com/Galaxia5987/galaxia-fms/blob/main/NOTICE.md) themselves.

## How is it different from Cheesy Arena?

[Cheesy Arena](https://github.com/Team254/cheesy-arena) by Team 254 is the base. Running the match, talking to the driver stations, schedules and publishing come from it.

| | Cheesy Arena | Galaxia FMS |
|---|---|---|
| The game | Written into the program for each season | A [file](../game-definition.md) that you can write and change |
| Field electronics | A PLC as on FIRST's fields | The PLC, and [small devices](../devices.md) over Wi-Fi, cable or USB |
| Practice | Matches | Also [driver practice](../practice.md), drills, and [work on robot code](../programming.md) without a match |
| Setting the field up | By hand | [Galaxia Field](../field-modes.md) sets the radio and the switch |
| Cameras, robot data, phone app | Not part of it | [Cameras](../cameras.md), the [Robot page](../robot-data.md), the [app](../app.md) |

Cheesy Arena has run many real events. Galaxia has not. For an off-season event with many teams, think about that first.

## Which games can it run?

Any game with two alliances of up to three robots that you can describe in a game file. Four come with it:

| Game | What it is |
|---|---|
| Ball Count | The smallest useful game, to start your own from |
| Reefscape | The FRC game of 2025 |
| Rebuilt-style | Modelled on the FRC game of 2026 |
| Orbital Rush | An invented example that shows everything a game file can say. It has three alliances, so it **cannot be chosen** to play |

For a new season somebody has to write the file. See [Game definition](../game-definition.md).

## What do I need?

- **To try it:** one computer, no field. See the next question.
- **One robot, as at home:** a field computer with Windows, a driver station computer, a switch, and a field radio for the robot's radio to join.
- **Matches with a network for each team:** also a switch with [VLANs](glossary.md#vlan) and a radio with field firmware. [The field network](../field-network.md)
  has the three ways to build it.
- **Without that radio and switch:** matches also run on one ordinary network where teams bring their own radios. Then nothing keeps the teams apart.

## Can I run it on one laptop?

Yes, to try it. Galaxia FMS, Galaxia Field and Galaxia Driver Station run on one computer with a [pretend field](../field-modes.md#trying-it-without-the-field),
without a switch, radio or robot. On a real field use two: one runs the field, the other drives.

## Does it run on a Mac or on Linux?

Galaxia FMS does; there is a ready version for each in the [releases](https://github.com/Galaxia5987/galaxia-fms/releases/latest). The programs that set up the
field and arrange the driver station are made for Windows. A programmer's laptop can be any of the three.

## Does it need the internet?

Not for matches, practice, scoring, the phone app or the cameras. The internet is needed for the Update button, for livestreams, for DogLog, and for getting team
names by themselves.

## Does it send anything anywhere?

Nothing by itself about your field or your people. When you add teams it asks The Blue Alliance for their names, which can be switched off. Streaming, DogLog, webhooks and publishing results send something only after you set them up. See
[People and access](../people/index.md).

## Does it work with my radio and my switch?

Galaxia was made with a Vivid-Hosting VH-109 as the field radio and an HP ProCurve 1700-24 switch. Galaxia Field can set that switch by itself, and has commands for
ProCurve switches with a command line. For a Cisco Catalyst 3500-series switch it uses Cheesy Arena's way. With another switch you set the VLANs once by hand:
Galaxia Field shows the table.

## Does it limit each robot's bandwidth as FIRST does?

No. It can watch the traffic and show who is over the limit. It cannot hold anybody back. See [the bandwidth limit](../field-network.md#the-per-team-bandwidth-limit).

## Can it replace emergency stop buttons?

No. A stop that goes through the network, a phone or the FMS is an extra stop. Somebody sits at each Driver Station, and the robot's main breaker stays in reach. In a
match in FMS mode the Driver Station ignores its space bar, says
[WPILib's guide](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html). Nobody has tried that with Galaxia. So a real match needs stops that were tried
that day. See [Stopping a robot](../handbook.md#stopping-a-robot).

## Where do I get the phone app?

It is in no store. The iPhone app is given out for testing through Apple's TestFlight, and the Android app by the field computer itself. See
[the phone app](../app.md) and [Android phones](../app-android.md). Without it, the pages open in a phone's browser too.

## What was tried on a real field?

Little, compared with what is there. This is what is written down:

| When | What was seen on a real field |
|---|---|
| November 2026 | Galaxia FMS saw a robot through a VH-109 with practice firmware, and its Driver Station connected |
| December 2026 | Galaxia Field watched a real ProCurve 1700-24. The field's own router brought internet to it. Cameras around the field sent pictures and were measured |
| 1 January 2027 | The practice clock in Normal mode waited for a stop panel that was not there. Fixed in 1.6.1, and the fix not yet tried there |

**There is no written result yet** of a full match with several real robots, of each stop on a real robot in FMS mode, of the ready-made devices on real boards, or of a whole
event. Those ran in simulation only. Pages about such parts say so at the top.

For your own first evening, **Setup → [First evening](../first-try.md)** leads through everything in a safe order. [Tell us](report-a-fault.md) how it went, also when it worked.

## Who makes it?

The people of [Galaxia5987 on GitHub](https://github.com/Galaxia5987), on top of Cheesy Arena, the work of Team 254 and everybody who helped with it.

## Something else?

- [Something is wrong](index.md) · [Glossary](glossary.md) · [Ask us](report-a-fault.md)
