---
title: Drills and each driver's progress
description: "Exercises for drivers in Galaxia: cycles against the clock, targets called at random, personal bests, and how each driver gets better."
---

# Drills and each driver's progress

A drill is an exercise with a result, so that you can see whether a driver gets better. This page is for the coach. You need what every
[practice run](../practice.md) needs: in FMS mode the robot and its Driver Station. In Normal mode a drill works as a clock.

> [!NOTE]
> **Tried in simulation only.** No real robot, sensor or lamp has played a drill yet. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Play one

1. Open **Practice**. Type the **Team** and choose its **Station**.
2. Under **Drill or part of the match** choose a drill.
3. Type the **Driver**. Without a name the result belongs to nobody.
4. When the page says **Ready** and nobody is on the field, press **Start**. The field counts down, then the robot is enabled.
5. Press **Count a cycle** each time the robot has done one, or **The robot is there** for a target. A phone with the same page works too.
   **Take the last mark back** undoes a wrong press.
6. At the end the page shows the result, and whether it was this driver's best. **Start again** is the next try.

**Big clock** opens the same on a screen that the driver sees from the field. It shows no name. **Sounds on this device** says the last three seconds and
the name of each target.

![The big clock in a drill: four seconds, five of ten cycles done](../images/run/big-clock.jpg)

**Stop** ends the drill and stops the robot. In Normal mode it ends only the clock. A drill that was stopped, or that ran out of time before its
goal, counts for nothing.

## The four ready ones

| Drill | What the driver does | Result |
|---|---|---|
| **Two minutes of cycles** | As many cycles as fit | Cycles, more is better |
| **Ten cycles, fast** | Ten cycles, then it ends. Given up after five minutes | Time, less is better |
| **Follow the target** | To the target that is called, ten times: Left, Middle or Right, never the same twice in a row | Seconds for each target, less is better |
| **Six minutes without a break** | Cycles for six minutes | Cycles, more is better |

## Make your own

![The Drills page with the four ready drills, each with Choose, Change and Remove](../images/run/drills.jpg)

1. On **Practice** press **Drills**, then **Make a drill**.
2. Give it a name, and choose what the driver does.
3. Set how long it lasts, or how many cycles or targets end it.
4. **Who counts a cycle**: leave **A person presses**, or choose a [sensor of the field](../tutorial-first-sensor.md). The button goes on working
   beside the sensor. **After a cycle the sensor waits** makes several balls one after another one cycle.
5. For targets, give each a name that is easy to hear. A target can have a sensor and a lamp of its own.
6. Press **Save**. **Choose** takes it to the Practice page.

**Remove** takes a drill off the list, and **Bring back** returns it. A drill switches lights only. An output that may be a motor cannot
be chosen until somebody has said on **Run → Programming** that nothing moves on it. If a sensor or lamp is away, the page says so and the drill goes on
with presses.

## Progress

![The Progress page of Driver A: best 2.15 s and usual 2.62 s in Ten cycles, fast, with a falling line](../images/run/progress.jpg)

**Progress** on the Practice page has, for each driver and drill:

- **Best**, and **Usual**: the one in the middle of all results;
- **Last five**, once there are enough;
- a line over the days, and **All results**.

Runs that are no drill also show how long a cycle takes, if somebody pressed **Mark this moment** at each one.

Good to know:

- Capital letters do not matter: *Driver A* and *driver a* are one driver.
- When you change what a drill asks, its bests start again. A new name for it changes nothing.
- A wrong driver is put right with **Edit** beside the run, and the progress follows.
- **Table (CSV)** downloads every run of that driver for a spreadsheet.
- Once the field has [accounts](../accounts.md), names and progress are only for people who are signed in. Before that everybody on the field's
  network can read them.

## If it does not work

- **No "personal best" appears.** Was the driver typed, and did the drill reach its end?
- **The sensor counts twice.** Make **After a cycle the sensor waits** longer.
- **Start stays grey.** The page says what it waits for. See [Before the start](before-the-start.md).

## Next

[Driver practice](../practice.md) has everything else a run can be. [Coaching from the phone](../app-practice.md) does drills in the app.
