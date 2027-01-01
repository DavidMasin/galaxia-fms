# Driver practice

**Practice** is for your own drivers: no schedule, no other teams, nothing to post. The page is the first word in Galaxia's menu, at
`http://<field computer>:8080/practice`, and works on a phone. How to use it is in [the handbook](handbook.md#4-practise-driving).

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

## Drills

Four are ready: as many cycles as fit in two minutes, ten cycles as fast as possible, ten targets called at random, and six minutes
without a break. **Drills**, beside the choice on the Practice page, is where you make your own, change one or take one off the list.
A drill that was taken off can be brought back.

| Kind | Ends | Result |
|---|---|---|
| As many cycles as fit | By the clock | Cycles, more is better |
| A number of cycles, fast | At the last cycle | Its time, less is better |
| Targets | At the last target | Seconds a target on average, less is better |
| Endurance | By the clock | Cycles, more is better |

**No device is needed.** Somebody presses **Count a cycle**, or **The robot is there**, on the page or on a phone. If the field has a
sensor, the drill can count by it; the button goes on working. After a cycle the sensor counts nothing for a moment you choose, so
that several balls are one cycle. **Take the last mark back** undoes a wrong count.

**Targets** are places with a name. One at a time is shown large, never the same twice in a row, and Galaxia times how long the
robot needs. A target can have a lamp of its own on the field, which is lit with it.

A drill only switches lights. It never moves a moving part, and an output that may be a motor cannot be chosen until somebody has said on
**Programming** that nothing moves on it. When a sensor or a lamp is not connected the page says so, and the drill can be driven
with presses.

A drill has a result only when it was played to its end. One that was stopped, or given up by the clock before its goal, counts for
nothing.

**Again** is one press, the same button. **Sounds on this device** says the last three seconds before the start and each target's
name, with the voice of that computer or phone. **Big clock** is the same page for a screen that is seen from the field. It shows no
driver's name.

## Progress

**Progress**, beside the runs, has for each driver and drill the best result, the usual one (the one in the middle), the last five,
and a line over the weeks. Other runs with marks show how long a cycle takes. At the end of a run the page says whether it was a personal
best.

- Only results with a driver's name count. *Noa* and *noa* are one driver.
- When what a drill asks is changed, its results count from there. A new name changes nothing.
- Correct a run's driver in the list and the progress follows. Deleting a run takes its result away.
- **Table (CSV)** is every run of that driver for a spreadsheet, with name, times, marks and notes. It is a download; nothing is sent.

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
connected. **Clear Practice Data** in Settings deletes them all, and a backup has them in it.

Once Galaxia has accounts, drivers' names, notes and **Progress** are for people who are signed in. Somebody who only watches sees the
runs without them. While Galaxia has no accounts everybody on the field's network can read them: leave **Driver** empty if you do
not want that.

| To | Permission |
|---|---|
| See practice and the runs | View |
| See drivers' names, notes and progress | View, signed in |
| Set up, start, correct or delete, make and change drills | Run matches |
| Stop | Run matches or stop robots |
| Mark a moment | Run matches or score |

## In the other programs

- **Galaxia Field** shows practice on the **Field** tab. Start and stop are there on the field computer; other computers get a link to the
  page, which asks who may run matches.
- **Galaxia Driver Station** has **Open practice** while Galaxia runs. The practice timer works without Galaxia.

## What the field is used for

At the bottom of the first page: **Programming**, **Driver practice** or **Event**. It decides what the first page, the menu and the
phone show first, and nothing else. Until somebody with the settings permission chooses, a field with a qualification schedule counts as an event,
and any other as programming.

## For programs

The routes are in [openapi.yaml](openapi.yaml) under `/api/v1/practice` and `/api/v1/field-use`. `/api/v1/app/live` sends `practice` when
something changes; count the seconds from its `startedAt` or `remainingSec`. On the event bus are `practice.started` and
`practice.ended`, with `run`, `startedAt`, `driver`, `teams`, `part`, `partName`, `seconds` and `stopped`, and for a drill `drill`, `result` and `resultText`.

A drill is a part named `drill:` and its id. Its cycles and targets are the marks of the run, so `/api/v1/practice/mark` counts one.
