---
title: Which code ran on the robot
description: A journal of every program that ran on the robot, with its recordings and your notes, and the whole evening on one page.
---

# Which code ran on the robot

**Run > Code on the robot** in Galaxia FMS keeps a journal by itself: each time the robot's program starts, it notes when,
and which code it was if the code says so. What was recorded while it ran is beside it, so you can see later which change did
what. It works in normal mode and in FMS mode, and needs the robot to answer Galaxia as the [Robot page](robot-data.md) does.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot or a real deploy yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

![Code on the robot: what runs now, and the journal with notes, links to recordings and films](images/robot/code-journal.png)

## What to do with it

- Write **what you changed** in the line under an entry. It is saved when you leave the line.
- **Compare with the code before** lays the newest recording of this code over the newest of the last code that has one.
- The other links open the recordings themselves.

## What it can know, and what not

- **Which code**: the program has to publish it. Any table will do, as `Metadata/GitSHA`, `GitBranch`, `GitDirty`, `BuildDate`,
  `GitMessage`, `BuiltBy` and `BuiltOn`. The simplest way is [two files to copy](robot/field-in-code.md#which-code-is-on-the-robot).
  AdvantageKit's templates do most of it with the gversion plugin. Without it the page
  says that the program started, which may be new code, a restart, or the robot being switched on.
- **One commit built twice is one code.** With changes that were not committed, two builds are two codes, if `BuildDate` is there.
- **Who**: nobody at the field can see which computer put code on the robot. The page shows the computers that were let in and
  there when the program started, and what the code says of its own build. Anything that reaches the robot can write
  that, so it is news and no proof.
- The robot's program is known to have started again when its clock begins anew, or when after a break all its values are
  newer than the break. After a short loss of the radio the same program goes on, and that is no new entry.
- During a match of the schedule robots are left alone. A start in that time is noted after it.

## Tonight

**The whole evening**, at the top of the page, opens the evening on one page: how often the program started, how often and how long
the robot was enabled, the lowest battery, faults, notes, who practised, and which computers were let in from Galaxia.
**Make a PDF** gives the same to print or send, for a mentor who was not there. It has the names of people and computers in it.

![The evening on one page: starts, time enabled, lowest battery, and the journal](images/robot/tonight.jpg)

An evening lasts from 5:00 to 5:00. Enables and faults come from the field's journal of events, which is kept for 30 days. For
older days they are counted from the recordings that are still there.

## Good to know

- The journal is the file `robot-code/journal.json` beside the field's database. It keeps 5000 starts, about 2 MB. When it is
  full, starts that lasted less than a minute go first, then the oldest, and those with a note last. It is
  part of the field's [backup](backup.md), in the open like the rest of what is no password; the recordings are not.
- Whoever may reach the robot sees the journal and writes notes. Which computers were let in is shown to those who may put code on the robot or let
  computers in. A team's account sees only its own team's robot.
- For programs: `/api/v1/robot/code`, `/api/v1/robot/code/journal` and `/api/v1/robot/tonight` ([openapi.yaml](openapi.yaml)).
