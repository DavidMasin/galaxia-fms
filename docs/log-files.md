---
title: Open a log file with its films
description: Open a robot's .wpilog on the driver station computer and see the cameras' films of each enable beside the log's values.
---

# Open a log file with its films

You have a log of the robot, a `.wpilog` from its USB drive, from DogLog, or from last week, and want to see what the
cameras saw. On the driver station computer open `http://localhost:8791/recordings/open`, choose the file or drop it on the page.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot's log yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

- **On the left** is each time the robot was enabled in the log. Autonomous and driving after each other are one, as they are one
  film. A full green dot: this is the film. An empty green one: it is likely. Yellow: perhaps. None: no camera filmed it.
- **On the right** are the films with the log's own values below, at the same moment. *Show another value* adds any number or
  switch that the log has. This is the [replay page](cameras.md#replay-the-film-and-the-robots-values-on-one-time-line), or the
  grid of all cameras where the camera program has it.
- **N and P** (or ▸ and ◂) go to the next time and the one before, **K** plays. The space bar and Enter do nothing on
  purpose: the Driver Station hears them from every window, and the space bar stops the robot.
- **Slide the log** when film and values do not fit: enable, look for something that moves, and slide until both move at once.
- **Film** chooses another film by hand, or none.

A log without films opens too, with its values alone. So does one that breaks off in the middle, as after a power cut.

## How it finds the film

The robot writes the time of day into its log, but its clock can be wrong. So the page also looks at how long the robot
was enabled each time, and takes the time that brings the most of them onto films of the same length. *This is the film* means
that both agree, or that at least four lengths do. *Likely* and *perhaps* mean less, and the page says what it goes by.

Where the FMS knew the robot (Run, Robot), the film has the robot's own word for the moment it was enabled, and the two fit
to about a tenth of a second. Without that they can be off by up to a second: slide.

## What happens to the file

It stays where it is. The page gives it to the camera program on the same computer, which reads it as it passes and writes
nothing to the disk; the values of the time that is open are kept in memory until another one is. Nothing is sent to another
computer, and the page opens only on the computer with the films. A file of 1 GB takes some 10 seconds to open.

It reads logs of WPILib, DogLog, AdvantageKit and Galaxia, up to 2026 and from 2027 on. Structs are read by the description in
the log; what has none is left out, and the page names it. Text is not shown. Logs of CTRE (`.hoot`), REV (`.revlog`) and the
Driver Station (`.dslog`) do not open here; the page says which program does.

## From a recording to its log

On the replay page, **Save the log file** gives the robot's values of that recording as a `.wpilog`, for DogLog Studio or
AdvantageScope. It comes from the FMS, so the FMS has to run and still have it: the file that the robot wrote itself when the
FMS has that, and otherwise what it told over the network. **Show in folder** opens the folder with the films.

## Next

- [Log with DogLog](robot/doglog.md), so that there is something to see
- [Compare an autonomous over code versions](compare-autonomous.md)
