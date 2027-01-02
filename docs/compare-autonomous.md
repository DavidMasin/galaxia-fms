---
title: Compare one autonomous over the code versions
description: Every run of one autonomous beside the code that was on the robot, with films and graphs, and what changed when it stopped working.
---

# Compare one autonomous over the code versions

"It worked an hour ago, what changed?" On the driver station computer, **Compare** in the bar above the
recordings, or `http://localhost:8791/recordings/compare`, shows every run of one
autonomous that was recorded, in a box for each code that was on the robot.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot and real cameras yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

![The last run that worked beside the first that did not, with their films and one value](images/compare-autonomous.jpg)

## What to do with it

1. Choose the autonomous at the top. The newest run stands beside the last one with other code.
2. Click runs on the left to look at them, up to three. Their films and curves begin at the same moment: the start of autonomous.
3. Say at a run whether it **Worked** or **Did not work**.
4. **What broke it?** opens the last run that worked and the first after it that did not, and says how their code and their battery
   differ. Runs between them without a mark are named, as looking at those brings the two closer.

The value in the graph is any that the robot told; the thin grey lines are the other runs. Click or drag on the graph to go to a moment.
**K** plays, **J** and **L** go ten seconds, the arrows one, `,` and `.` one picture. The space bar does nothing here: the Driver Station
hears it from every window, as an emergency stop.

## How it knows what ran

Every time the robot is enabled is recorded, unless somebody switched off **Record every time the robot is enabled, also without a match or
practice** in the list of recordings on the cameras page. What the page takes for the name, the first that says something:

| What the robot tells | The page says |
|----------------------|---------------|
| `/DriverStation/OpMode`, which WPILib 2027 tells by itself | the name |
| A text named `Auto`, `AutoName`, `Selected Auto` or the like | likely |
| A dashboard's chooser with "auto" in its name. It says what was chosen, not what ran | likely |
| The one command that began with autonomous, or the only chooser there is | a guess |

A command-based program does best with one line at the start of autonomous, such as `DogLog.log("Auto", command.getName())`. **Another
one?** at a run puts a wrong name right, and what a person says wins.

**Which code** comes from the FMS's [journal](code-journal.md), so the program has to tell its commit as described there. Two runs are in
one box only when their code was surely the same: the same commit without changes, or the same build that stayed on the robot. With
changes that were not committed every build is a code of its own, and so it is when the program does not tell `GitDirty`. Without a
build time too, the page goes by the commit and says that this is not sure. Without code facts there is a box for each start of the program.

## Good to know

- It works without a film: the curves and marks are there. Without the FMS the runs stay, and the page says that it does not
  know their code.
- A film with two autonomous has two runs here.
- *Good* and *Bad* of the FMS's Robot page count where nobody marked a run here. Marks made here are not sent to the FMS.
- What was found is kept beside the film, in `auto.json`: the name, the code's version, and the mark. No person's name is in it.
- Finding it takes a moment for each recording, some seconds after its end, and waits while a match is played.
- `/recordings/compare?id=<recording>` opens one recording's autonomous.
- Nothing on this page reaches the robot, and it opens only on the driver station computer.

## Next

- [Look at one recording again](robot/replay.md)
- [Open a log file beside the film](log-files.md)
- [The code journal](code-journal.md): which code ran on which evening
