---
title: Open in DogLog Studio
description: Go from a film in Galaxia to the same second in DogLog Studio, let the films follow Studio's cursor, and what to do if it does not open.
---

# Open in DogLog Studio

You look at a film and want the graphs of that second. One button opens the recording in DogLog Studio at the same moment, and
another lets the films follow Studio. This page is for programmers at the driver station computer.

> [!NOTE]
> **Partly tried.** Opening a log and moving in it ran with the real Studio 2026.8.0 on Linux. Studio on Windows, and a run from
> a real DogLog Cloud, were not tried. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

You need [DogLog Studio](https://doglog.dev/studio/getting-started) as a program on the driver station computer. Without it a run that is in
DogLog opens in the browser, at its beginning. Studio asks you to sign in to your DogLog team for runs from the cloud.

## From the film to the graphs

1. On the driver station computer open a recording, under **All cameras**.
2. Go to the moment you want.
3. Press **Open in DogLog Studio**. It can take a minute when Studio is closed.
4. The page says **Open in Studio at 0:07. Look at its window.** Studio shows the run at that moment. **About 0:07** means that it
   can be off by a second or so.

![A recording under All cameras: three simulated cameras, the values below, and at the right the button Open in DogLog Studio](../images/stream-doglog/open-in-studio.png)

The button is also on each recording in the list that is **In DogLog**, and where you
[open a log file](../log-files.md).

**A recording that is not in DogLog** opens too, as the log alone and without films. The FMS has to run for that, as the log
comes from there.

## Let the films follow Studio

**Follow Studio** stands beside the button when Studio is installed. Press it, then move the cursor in Studio, or play there: the
films in Galaxia go to the same moment. When you open another recording of Galaxia in Studio with the button, the films
change to that one. Press it again to stop. When Studio is closed for a minute, following stops by itself.

## What Galaxia does in Studio, and what it does not

Galaxia starts the `doglog` command that Studio brings. It only opens and closes logs, asks where the cursor is, and moves it. It
closes only logs that it opened itself. **It never writes a value to the robot**, although that command could.

Space and Enter do not press these buttons, on purpose: the Driver Station hears them from every window, and the space bar stops
the robot.

## If it does not open

| The page says | Do this |
|---|---|
| DogLog Studio is not installed on this computer | Install Studio as a program. The website alone is not enough for this button |
| DogLog Studio did not answer in time. Is it asking something in its window? | Look at Studio's window. It may want a sign-in |
| DogLog Studio is still opening something | Wait a moment and press again |
| This is still being recorded | Wait until the recording has ended |
| There is no log of the robot with this recording | The FMS did not know the robot then: [the Robot page](../robot-data.md) |
| This program does not follow an FMS, which has the log | Start the FMS, and look at **FMS** on the cameras page |

To find out whether Studio's own command works, type this in a terminal. It opens a log file of this computer:

```
doglog source update --path <file.wpilog>
doglog timeline update --time 10
```

> [!WARNING]
> Do not use `doglog tunable update`. It changes values on the robot.
