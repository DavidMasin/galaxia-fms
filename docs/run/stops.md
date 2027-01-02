---
title: Stopping a robot
description: "What E-stop, A-stop and Abort match do in Galaxia, which stop works in which field mode, and which one always wins."
---

# Stopping a robot

What each stop does, and which one works when. This page is for everybody who drives, referees or stands at the field. Read it before the
first robot is enabled.

> [!WARNING]
> Every stop of Galaxia goes through computers and the network. It is an **extra** stop. Somebody always sits at the
> robot's Driver Station, and the robot's **main breaker** is the one stop that needs no network and no program.

> [!NOTE]
> **Tried in simulation only.** The stops below were tried with pretended driver stations, not with a real robot in a match. Try each one at
> the start of every evening, with the robot on blocks. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Which stop works when

| Stop | FMS mode, in a match | Normal mode, or FMS mode with the driver stations in control |
|---|---|---|
| The robot's main breaker | Works | Works |
| Keys of the Driver Station: space bar (E-stop), Enter (disable) | **Do not count on them** (see below) | Work |
| A wired E-stop button of the field | Stops its robot, or the whole match | **Stops no robot** |
| **Abort match** on Match play, **Stop** on Practice | Stops every robot | **Stops no robot**, ends only the clock |
| **E-STOP** in Galaxia Driver Station | Stops the robot of its station | Presses the space bar for you |
| The team E-stop screen | Stops the robot of its station | **Stops no robot** |
| The stop in the phone app | Stops a robot or the match | **Stops no robot** |

**Why not the space bar in a match?** While the FIRST Driver Station is connected to a field system in a match, it ignores its own keys,
[says WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html). Whether that is so
with Galaxia was never tried on a real one. Find out in a test match, and until then act as if it is so.

**Who wins?** Any stop is enough. No other button, program or person can enable a robot while one stop holds it, and bypassing a station
keeps its robot disabled too.

## E-stop: this robot, until the match is over

- The robot is disabled at once and stays so for the rest of the match. Nothing in Galaxia takes it back.
- It can be pressed from the countdown on. **During the countdown it calls the start off** for everybody, and the match can be started again.
- On Match play the station says **E-stop**. The other robots drive on.
- In driver practice the run ends when every robot in it is E-stopped.
- Between matches Galaxia keeps the robots disabled, so **E-STOP** on a screen is grey then. A wired button that is pressed then keeps the next
  match from starting.

A robot stopped with the Driver Station's own space bar has to be restarted before it can be enabled again.

## A-stop: only the autonomous part

- The robot is disabled until autonomous is over. **Then it drives again**, so an A-stop is not for danger. Use it when autonomous goes wrong
  but is harmless.
- It can be pressed before the match too: the robot then sits out autonomous. Before the match a second tap takes it back.
- After autonomous it does nothing.

## Stop everything

- **Abort match** on **Match play** disables every robot and ends the match. It does not ask first.
- **Stop** on the **Practice** page does the same for a run.
- A wired button bound as **field stop** aborts the match, and no match starts while it is pressed.

**The red bar on Match play** after **Abort match** means that the press has not arrived. It is sent again for 30 seconds. Do not wait for it: use
a wired button or **E-STOP** in Galaxia Driver Station. If a robot still moves, pull the network cable out of its driver station computer.

## The team E-stop screen

A tablet at each driver station, with two large buttons for that station's robot.

![The team E-stop screen of Red 1 during the countdown: a red E-STOP and an orange A-STOP button, above them the clock and team 1234](../images/run/team-estop.jpg)

1. On the tablet open `http://<field computer>:8080/displays/team_estop?station=R1`. The stations are `R1` to `R3` and `B1` to `B3`.
   It is also in the menu, under **Displays**.
2. If the field has accounts, tap **NOT LOGGED IN** and sign in with an account that may stop robots, or with the account of the team at
   that station. The sign-in lasts 16 hours.
3. Compare the station and the team number with where the tablet stands.
4. Try both buttons in a test match.

What else to know about this screen:

- **DISCONNECTED** means that the buttons reach nothing.
- **DRIVER STATIONS IN CONTROL** means the same: use the Driver Station's own stop.
- A wireless tablet must never be the only stop of a station.

## Wired buttons

A stop button on a field device or on a PLC stops its station, or the whole field, as you set it. How to wire one and bind it is in
[Field devices](../devices.md#safety).

- It is wired so that a **broken wire counts as a stop**.
- A stop box that Galaxia does not hear for **one second** counts as pressed.
- After either one the stop is held until the box is back and somebody presses **Clear device faults** on Match play.
- No match starts while a stop box is away.

**Moving parts of the field** stop with an E-stop, a field stop and an aborted match. They stay still until somebody presses **Let them move
again** on **Run → Field control**.

## Try the stops, every evening

Put the robot on blocks. For each stop you count on:

1. **Match play**, **Load test match**, type the team at its station and press Enter, then **Bypass empty stations** and **Start match**.
2. When the wheels turn, press the stop. They must stop.
3. Press **Abort match**, then **Commit, same teams again**, and try the next one.

A stop that failed once is not a stop. Do not drive with others on the field until you know why.

## Next

- [Before the start](before-the-start.md): what a match waits for.
- [Cheat sheet](cheat-sheet.md): one page to print, with the stops on top.
- [Phone app](../app.md): the stop in the app.
