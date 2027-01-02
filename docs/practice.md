---
title: Driver practice
description: "Practice for your own drivers in Galaxia, without a schedule: whole matches, one part of a match, free driving, the clock and the list of runs."
---

# Driver practice

**Practice** is for your own drivers: no schedule, no other teams, nothing to post. This page is for the coach, and says what a run can be and
what is kept. The steps of an evening are in [the handbook](handbook.md#4-practise-driving).

> [!NOTE]
> **Tried mostly in simulation. Runs in which the field holds the robot were never driven with a real one.** Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

The page is the first word in Galaxia FMS's menu, at `http://<field computer>:8080/practice`, and works on a phone.

![The Practice page on a phone during a run: the clock at 2:15, team 1234 connected, and a large red Stop button](images/run/practice-phone.jpg){ width="300" }

## What a run can be

| Part of the match | What happens |
|---|---|
| Whole match | Every phase of the game, as in a match |
| Autonomous only, driving only | The game's autonomous phases, or everything after them |
| One phase | That phase alone, such as an endgame |
| Free driving | Teleop without phases. It ends by itself after 1 to 15 minutes, 10 unless you choose |
| A drill | Teleop as an exercise with a result, see below |

A run is a test match. Its start waits for the same things as a match's: the robot's connection, stops, the start gate, field checks,
the pre-match check. The countdown, sounds, lights, automations, scoring panels, displays, recordings and robot logs work as they do in a match.
Stations without a team are left out by themselves.

After a run, **Start again** starts the next one. If nobody presses it, the same setup is made ready after 15 seconds, or when
the tablets that are open are done with the score. It is never started without a press. When every robot in a run has been emergency
stopped, the run ends.

**More robots** puts teams at other stations. A team that is not in the team list is added to it.

While a match is loaded the page says **Not on the field**. **Get ready** puts practice there instead.

## Drills

Exercises with a result: cycles in a time, a number of cycles as fast as possible, targets called at random, and a long run without a break.
Four are ready, and **Drills** on the Practice page is where you make your own. Somebody presses for each cycle, or a sensor of the field
counts. All of it is in [Drills and each driver's progress](run/drills.md).

## Progress

**Progress** on the Practice page has each driver's best, usual and last results for every drill, over the weeks:
[how to read it](run/drills.md#progress).

## When it is only a clock

In normal mode, and while the driver stations are in control, Galaxia neither enables nor stops a robot. The page says so, the button
says **Start the clock**, no robot has to be connected, and the field itself notes no battery or connection for the run. The driver
enables and stops the robot on the Driver Station.

The stop panel of the driver station app is not in Galaxia then, and the clock does not wait for it. It does wait for everything else
that is set up to hold a start: stop boxes, field stops, required devices, the start button, field checks and the PLC.

If the field also recorded the robot meanwhile (**Run**, **Robot**), the run links to each recording, in every mode. When it was only a
clock, the link says the lowest battery of that recording and whether the connection was lost.

## The list of runs

It keeps the last 5000 runs (a few megabytes) and deletes the oldest: when, driver, team, part, time, marks, score, the lowest battery and how long the robot was not
connected. **Clear Practice Data** in **Setup → Settings** deletes them all, and a backup has them in it.

Once Galaxia has accounts, drivers' names, notes and **Progress** are for people who are signed in. Somebody who only watches sees the
runs without them. While Galaxia has no accounts everybody on the field's network can read them: leave **Driver** empty if you do
not want that.

| To | Permission |
|---|---|
| See practice and the runs | View |
| See drivers' names, notes and progress | View, signed in |
| Set up, start, correct or delete, make and change drills | Run driver practice, or run matches |
| Stop | One of these two, or stop robots |
| Mark a moment | One of these two, or score |

So a mentor, a programmer, a driver, a field operator and an admin may all run practice.

## In the other programs

- **Galaxia Field** shows practice on the **Field** tab. Start and stop are there on the field computer; other computers get a link to the
  page, which asks for an account that may run practice.
- **Galaxia Driver Station** has **Open practice** while Galaxia runs. The practice timer works without Galaxia.

## What the field is used for

At the bottom of the first page is **What is this field used for most of the time?** with **Programming**, **Driver practice** or **Event**. The choice decides what the first page, the menu and the
phone show first, and nothing else. Until somebody with the settings permission chooses, a field with a qualification schedule counts as an event,
and any other as programming.

## If it does not work

- **Start stays grey.** The page says what it waits for. See [Before the start](run/before-the-start.md).
- **"This is only a clock."** The field is in Normal mode, or the driver stations are in control. Hold **FMS mode** in Galaxia Field if
  the field shall hold the robot.
- **The robot does not stop with Stop.** Then it was only a clock. Use the Driver Station, and read [Stopping a robot](run/stops.md).

## Next

- [Drills and each driver's progress](run/drills.md): something to practise with a result.
- [The robot page](robot-data.md): what the robot did in each run.

## For programs

The routes are in [openapi.yaml](openapi.yaml) under `/api/v1/practice` and `/api/v1/field-use`. `/api/v1/app/live` sends `practice` when
something changes; count the seconds from its `startedAt` or `remainingSec`. On the event bus are `practice.started` and
`practice.ended`, with `run`, `startedAt`, `driver`, `teams`, `part`, `partName`, `seconds` and `stopped`, and for a drill `drill`, `result` and `resultText`.

A drill is a part named `drill:` and its id. Its cycles and targets are the marks of the run, so `/api/v1/practice/mark` counts one.
