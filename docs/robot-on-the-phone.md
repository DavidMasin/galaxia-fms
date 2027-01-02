---
title: The robot on the phone
description: The app's Programming screens for the team's programmers - live values, the side screen, recordings, code, batteries and letting a laptop in.
---

# The robot on the phone

The app's **Programming** screens are for the people who write the robot's code. They need no match and no schedule. Nothing here enables or
stops a robot.

> [!NOTE]
> **Tried with a simulated robot only.** These screens have not been used with a real robot yet. Tell us how it
> went: [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

![Two phone screens. Programming: the list of screens for the robot. Side screen: enabled in teleop, the battery and three values of the arm in big digits, and the button Mark this moment](images/app/programmer.jpg)

**You need** the app [connected to your field](app/connect.md), and an account that may reach the robot: an admin, a mentor, a programmer or a driver, or a
team's account for its own robot. To try the screens without any of that, use [the demo field](app/connect.md#look-around-without-a-field).

## The phone beside the laptop

1. Open **Programming**. It is a tab, and for an event a row under **More**. At the top you see the robot, and whether it is enabled.
1. Press **Side screen**, then **Choose what is shown**. Switch on up to 6 values, and go back.
1. Put the phone where you can see it. It shows enabled or disabled, the battery with its last minute, and your values in big digits. It stays awake.
1. Press **Mark this moment** when something happens. The mark goes into the recording that is going on, or into one that ended up to 2 minutes
    ago. You see **Marked at** and the time; words can be added later in the recording.

What you choose is kept on this phone. It starts with the values pinned on the FMS's [Robot page](robot-data.md) and does not change that page. The
field's sensors can be chosen too.

> [!WARNING]
> Never go near a robot because a phone says **Disabled**. Its driver can enable it at any moment. While the driver stations are in control,
> and in the field's normal mode, only the robot's own Driver Station stops it.

## All the screens

Each needs an account that may reach the robot, except where the table says otherwise. A screen that came later names the Galaxia it needs on the
field computer.

| Screen | What it is for |
|---|---|
| **The first one** | The robot as it says itself: enabled or not, battery, alerts, limits, code version, what the code printed. Mark a moment in the recording, record while disabled, and say who has the robot. |
| **Values** | Any value of the robot by a part of its name, and up to 4 of them as charts of the last 30 seconds. |
| **Recordings** | What the field recorded each time the robot was enabled: alerts, limits, marks, charts, a name, a note and how it went. |
| **New computers** | Letting a computer in that wants to put code on the robot. Only for accounts with "Let computers in to the robot". |
| **Devices without a match** | Sensors live, lamps, displays and sounds to try, stopwatches between two sensors, sharing with the robot. Everybody sees it; changing needs "Add and test field devices" or "Put code on the robot". |
| **Side screen** | The phone beside the laptop, as above. From Galaxia 1.3.0. |
| **Compare with another (in a recording)** | Two recordings over each other, from the start, autonomous or teleop, and what was different: code, battery, result. From Galaxia 1.3.0. |
| **Check the robot** | What to look at before driving, and what to do about it. From Galaxia 1.4.0. |
| **Code on the robot** | What runs now, what ran before, and a note at each ([journal](code-journal.md)). From Galaxia 1.4.0. |
| **Batteries** | Which one is in: press it, or scan its label. Then say yes ([batteries](batteries.md)). From Galaxia 1.4.0. |
| **Measurements (in Devices without a match)** | Results in groups by the code, and whether the newest is better; a stopwatch has them on its own card. Everybody sees it. From Galaxia 1.4.0. |

## Films and marks

**More → Films** lists what the field's cameras recorded, by evening. It is there when a computer of the field records its cameras.

![Two phone screens. Films: the button Mark this moment and the films of today, most of them in DogLog. One film: its length, its cameras, a way to what the robot said, and its name in DogLog](images/app/films.jpg)

- **No film plays on the phone.** Films stay on the computer that made them. What the robot said during the film opens here.
- **Mark this moment** works while the robot is enabled and recorded. The mark is shown with the film and in the robot's recording. In a qualification or
    playoff match the referee marks moments instead.
- **Open in DogLog Studio** is there for a film that was sent to [DogLog](doglog.md). You have to be signed in there, and in the team.

## Good to know

- What the robot said more than two seconds ago is shown as "Not known". No state of the robot is ever green: a disabled
    robot can be enabled by its driver at any moment.
- When a computer begins to wait, the app says so on every screen to those who may let one in. The alert only opens the
    screen. **Compare the code there with the one on the computer's own screen** before you let it in: its name and address
    say nothing about whose it is. Without a code there is no button.
    A driver station that wants the robot too is let in there as well, and **Who can reach what** leads there.
- A chart holds each value until the robot says another one, and ends where the robot was last heard.
- An output that was switched on goes off by itself soon after the screen is closed. Parts that move are not there.
    A relay, a plain output or a servo output could drive a motor, so it has no switch until somebody who may set up devices says that nothing
    on it moves.
- While the driver stations are in control, the screen and the stop bar say that only the robot's own driver station stops it.
- A row is there only when the field's Galaxia has it.
- The label of a battery holds an address. The app never opens it: only the name of a battery that the field knows counts.
- "Let in then" beside a code are the computers that could have put it on the robot. Nobody can tell which one did.

## If it does not work

- **There is no Programming tab.** For an event it is a row under **More**. Otherwise the Galaxia on the field computer is older than 1.3.0.
- **Not connected**, or **Not known**. The field does not hear the robot. [The Robot page](robot-data.md) says what it needs.
- **A moment can be marked while the robot is enabled.** It is disabled now, or the field does not know.

## Where next

[The field for the programmers](programming.md) is the same work on a computer. [A new computer to the robot](joining.md) has the laptop's side of
**New computers**.
