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

A run is a test match. Its start waits for the same things as a match's: the robot's connection, stops, the start gate, field checks,
the pre-match check. The countdown, sounds, lights, automations, scoring panels, displays, recordings and robot logs work as they do in a match.
Stations without a team are left out by themselves.

After a run, **Start again** starts the next one. If nobody presses it, the same setup is made ready after 15 seconds, or when
the tablets that are open are done with the score. It is never started without a press. When every robot in a run has been emergency
stopped, the run ends.

**More robots** puts teams at other stations. A team that is not in the team list is added to it.

## When it is only a clock

In normal mode, and while the driver stations are in control, Galaxia neither enables nor stops a robot. The page says so, the button
says **Start the clock**, no robot has to be connected, and the field itself notes no battery or connection for the run. The driver
enables and stops the robot on the Driver Station.

If the field also recorded the robot meanwhile (**Run**, **Robot**), the run links to each recording, in every mode. When it was only a
clock, the link says the lowest battery of that recording and whether the connection was lost.

## The list of runs

It keeps the last 5000 runs: when, driver, team, part, time, marks, score, the lowest battery and how long the robot was not
connected. **Clear Practice Data** in Settings deletes them all, and a backup has them in it.

Whoever may watch in Galaxia can read the list with the drivers' names. While Galaxia has no accounts that is everybody on the field's
network. Leave **Driver** empty if you do not want that.

| To | Permission |
|---|---|
| See practice and the runs | View |
| Set up, start, correct or delete | Run matches |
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
`practice.ended`, with `run`, `startedAt`, `driver`, `teams`, `part`, `partName`, `seconds` and `stopped`.
