---
title: The workshop screen
description: "A screen for the TV in the workshop: the robot, its battery and code, and the practice clock. What is on it and how to open it."
---

# The workshop screen

A screen for the TV in the room while you program the robot or practise. This page is for whoever sets that TV up.

> [!NOTE]
> **Tried in a computer's browser only, not on a real TV or with a real robot.** Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

Open `http://<field computer>:8080/displays/workshop`
in the TV's browser, or scan its code on **Setup → Displays**. Nobody has to sign in. A TV that already shows a Galaxia
display can be changed to **Workshop** in the table on that page.

![The screen on a practice evening, with made-up values](images/workshop/practice.jpg)

## What is on it

| Tile | When it is there |
|---|---|
| Robot: enabled, disabled, not connected, not known | Always, except at an event |
| Battery: the voltage, which battery, whether to change it | The robot is connected. Which one: when somebody said so on the Batteries page |
| Practice: the clock, what is played, what it waits for; in a drill how far it is and where to drive to | On a field for driver practice, or during a run and five minutes after it |
| Robot check: what is not in order | This Galaxia has the robot check |
| Code on the robot: branch, version, changes not committed, since when | The program says its version ([robot data](robot-data.md)). Since when: this Galaxia keeps the journal of robot code |
| Last run: score or what a drill came to, time, marks, lowest battery | With the practice tile, after a run |
| Cameras: whether they record, and which of them is in trouble, by its short name ([the recording light](recording-light.md)) | The camera program reports to this Galaxia |
| Field devices: those that are quiet | A device is let in |
| New computer: a code to scan, how many wait or are here | Galaxia Field runs on the field's computer |

What the field is used for (at the bottom of the home page) decides what comes first: the robot when you program, the clock
when you practise. At an event it shows only which match is on the field and the field's quiet devices, as other teams look at it.

## Good to know

- **It stops nothing and proves nothing.** The robot says itself whether it is enabled. After two seconds without a word from
  it, the screen says **Not known**. Look at the light on the robot before you go near it.
- When Galaxia does not answer, a yellow bar says so and nothing old stays on the wall.
- Anybody on the field's network can open it. So it has no names of people or their computers, no notes, and none of the texts that
  the robot's program writes: of its warnings it says how many.
- Low, for a battery, means under 12 V while the robot is disabled.
- A TV may go to sleep by itself. Switch that off in the TV's settings.

## If it does not work

- **The page does not open.** The TV is on another network. Connect it to the field's Wi-Fi.
- **It shows only which match is on the field.** The field is set to **Event**. Choose **Programming** or **Driver practice** at the bottom of
  Galaxia FMS's first page.

## Next

- [Every screen and its address](run/displays.md): the other screens, and how to put one on a TV.
- [The robot page](robot-data.md): the same values with their limits and recordings.
