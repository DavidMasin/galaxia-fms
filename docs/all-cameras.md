---
title: All cameras at once
description: Every field camera side by side on one clock, for a recording or live, with the robot's values below and slow motion.
---

# All cameras at once

On the driver station computer, `http://localhost:8791/recordings/grid` shows every camera beside the others, as a security monitor
does: a recording with all its films on one clock, or what the cameras see now. It is for looking at a run again together, from every side.

> [!NOTE]
> **Tried in simulation only.** It has played films of simulated cameras, six at a time. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

Open it with a press on a card in the [Recordings window](cameras/recordings-window.md), or with **All cameras** at a recording.

![Four simulated cameras of one recording, the evening above them, and the robot's values below](images/all-cameras.jpg)

## A recording

- **Click a camera** (or press its number) and it is large, with the others small beside it; click it again for all of them. The
    list at the top right also has *Only one* and two, three or four in a row. With more than nine cameras the wall scrolls.
- **The films stay together.** The page has one clock, and every film is held to it. When one has to load, all wait for it, for 3
    seconds at most; then the others go on and it catches up.
- **A camera without a film of that moment says so**, and why, while the others go on.
- **The strip below** shows what the robot did: autonomous and driving, the battery, and the values you chose. *Show another value*
    adds one, × takes it away. It is the same choice as on the [replay page](cameras.md#replay-the-film-and-the-robots-values-on-one-time-line).
    Click or drag there to go to a moment. The diamonds are marks and alerts; *Mark ▸* goes to 2 seconds before the next one.
- **0:00 is the recording's start**, for most of them the moment when the robot was enabled. Go back from there and the clock shows
    -0:03: the films begin some seconds earlier.
- **In a low window** the pictures keep at least half of it. The robot's values below then scroll, and *Copy this moment*, *Show
    another value* and a few others are behind *More*.
- **Copy this moment** copies an address that opens the same recording at the same second. It opens on this computer only.
- **Pictures only** fills the window with the cameras. It never covers the driver station app's stops or the Driver Station.

## Live

**Live** shows what the cameras see now. A camera that is late says by how much.

**Back 30 seconds** shows the last seconds again, on all cameras together, without any recording: the camera program always keeps the
last minute in its memory. You can go back up to a minute, slowly or picture by picture. At its end the page is live again.

## Keys

| Key | |
|-----|---|
| K | Play, pause |
| J, L | 10 seconds back, forward |
| ← → | 1 second, with Shift 10 |
| , and . | One picture back, forward |
| + and − | Faster, slower: from 0.1× to 2× |
| M, Shift M | The next mark, the one before |
| 1 to 9, 0 | One camera large, all of them |
| V, B | Live, back 30 seconds |
| F, Esc | Pictures only, everything again |
| C | Copy this moment |

**The space bar and Enter do nothing here, on purpose.** The FIRST Driver Station hears them from any window: the space bar is its
emergency stop while the robot is enabled, and Enter disables.

## When it is not smooth

The page says so when the computer leaves pictures out, and offers to show only one camera. The films themselves are whole. Cameras
that are not in sight are not played, so *Only one* costs the least.

The clocks of the cameras are not exactly the same: in a film of many minutes one camera's pictures can be a little later than
another's although the page plays both at the same moment.

## If it does not work

- **A camera's place says that there is no film:** [Enables that left no film](cameras/missing-films.md).
- **The page does not open:** it opens only on the driver station computer, and only while the camera program runs there
    ([If there is no picture](cameras/no-picture.md)).

Next: [save a clip of it](clips.md), or go on to the [next recording of the evening](evening-strip.md).
