---
title: The Recordings window
description: Find, watch, keep and compare the films of an evening in Galaxia Driver Station, without touching the Driver Station's keys.
---

# The Recordings window

Every film of the evening, in a window of Galaxia Driver Station. For drivers and programmers who want to see what the robot just did
without leaving the driver station.

> [!NOTE]
> **Tried in simulation only.** The window has run with simulated cameras, also on Windows, and not yet beside a real robot, real
> cameras and the FIRST Driver Station. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

**You need** the camera program on this computer ([the first picture](overview.md#the-first-picture)) and Galaxia Driver Station
([installing](../installing.md)).

> [!WARNING]
> **The space bar and Enter belong to the FIRST Driver Station, also while this window is in front.** It hears them from any window: the
> space bar stops an enabled robot at once, and Enter disables it. So nothing in this window uses them. Type in the search only while the
> robot is disabled.

## Open it

1. In Galaxia Driver Station press **Recordings**, at the top right.
2. The window opens where the dashboard and the code editor are. It never covers the strip, the stop buttons or the Driver
    Station.

Without that program, open <http://localhost:8791/recordings/library> in a browser on the driver station computer. It is the same page.

![The Recordings window: the evening's recordings with a picture of each, the search, and the buttons for the kinds](../images/cameras/library.jpg)

## Find a recording

The newest evening is at the top. An evening goes on until 5 in the morning.

- **Search** takes a driver's name, a team, a part of the code's version or branch, a camera, a day or a time such as `19:4`.
- **Enables, Practice, Matches, By hand, Clips** show one kind. **★ Kept** and **With alerts** leave out the others.
- Each card says how long the film is and how many cameras it has. When the robot tells them, also the lowest battery, the code that
    ran and the number of alerts.
- **Go on at ...** comes back to the recording and the second where you were.

**Recording now** is not ready to be opened yet: it can be played when it has ended.

## Look at it

Press a card. All its cameras play together ([All cameras at once](../all-cameras.md)). The bar at the top goes on to:

| Name | What |
|------|------|
| **All cameras** | Every camera on one clock |
| **Graphs** | The films above the robot's values ([Replay](../cameras.md#replay-the-film-and-the-robots-values-on-one-time-line)) |
| **Compare** | One autonomous over several versions of the code ([Compare autonomous](../compare-autonomous.md)) |
| **Open a log file** | A `.wpilog` from the robot beside its films ([Log files](../log-files.md)) |
| **3D field** | The robot and the balls in 3D ([The field in 3D](field-3d.md)) |
| **Live cameras** | What the cameras see now |

**Two side by side:** press **Compare** on one card and then on another, and **Compare them** at the bottom.

**Keep one for good:** **☆ Keep**. The oldest recordings are deleted by themselves when their room is full, and kept ones never are. This window has no button to delete; that is under
*Recordings* on the cameras page.

## The strip

While the cameras record, the strip of Galaxia Driver Station shows the [recording light](../recording-light.md) and **Mark this
moment**. Press it with the mouse when you see something odd; the film then has a mark there. It never takes the keyboard away from the
Driver Station.

## Keys

| Key | |
|-----|---|
| Arrows | From one recording to the next |
| O | Open it |
| C | Compare it |
| S | Keep it |
| / | Search; Esc leaves the search |

## If it does not work

| You see | What to do |
|---------|-----------|
| **The camera program is not running** | Start **Galaxia Camera Setup** from the Start menu, or `start-receiver.bat`. The page goes on by itself |
| **Nothing has been recorded on this computer yet** | Enable the robot once. Still nothing: [Enables that left no film](missing-films.md) |
| **The camera program here keeps no recordings** | It is too old: run the newest `galaxia-cameras-setup.exe` |
| A plain list without pictures | The same: an older camera program |
| **No film** on a card | [Why there is none](missing-films.md) |

## Where to go next

- [Moving between an evening's recordings](../evening-strip.md)
- [Clips to share](../clips.md)
