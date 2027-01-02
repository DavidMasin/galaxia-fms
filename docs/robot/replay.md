---
title: Look at a run again
description: Replay a practice run or any enable - the robot's values, two runs over each other, and the cameras' film beside the graphs.
---

# Look at a run again

For programmers and drivers who want to know what happened a minute ago, or last week. Every time the robot is enabled, Galaxia records what
it said. With [cameras](../cameras.md), there is a film of it too.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).


| You want | Where |
|---|---|
| The robot's values, and two runs over each other | **Run → Robot**, on any computer that may reach the robot |
| The film with the values under it | `http://localhost:8791/recordings/review`, only on the driver station computer |
| One autonomous over many versions of the code | [Compare autonomous](../compare-autonomous.md), on the driver station computer |
| A `.wpilog` from somewhere else, with the films | [Open a log file](../log-files.md), on the driver station computer |

## The robot's values

1. Open **Run → Robot**. The list **Recordings** has one line for each enable: when, which code, how long, the lowest battery.
2. Open one. Choose values in the list at the end of the page; they are drawn over the same time.
3. Say **Worked** or **Did not** and write a note. It is saved while you type.
4. Drag over a graph to look closer. **Show all of it** goes back.

**To compare two**, tick them in the list and press **Compare two**. Lay them over each other from the start, from autonomous or from driving.

![Two recordings of an arm over each other](../images/robot/compare-two.jpg)

**To take one along**, press **Download for AdvantageScope** for a `.wpilog`, or **Download these graphs as CSV**.

## The film with the values under it

1. On the driver station computer, open `http://localhost:8791/recordings/review` and choose the recording at the top. In the bar above the
   recordings this page is **Graphs**; on the cameras page it is **Replay with data**.
2. Click or drag on a graph. The films jump to the same moment. **K** plays and pauses, the arrows go one second, `,` and `.` one picture.
3. At the side are the moments: the phases, your marks, the robot's alerts and the lowest battery. A click goes to two seconds before it.
4. **beside** puts a second run next to the first one.

![A recording of a simulated robot: the film above, its moments at the side, and the battery and the arm in graphs below](../images/robot/replay.jpg)

The space bar and Enter do nothing on these pages, on purpose: the Driver Station hears them from every window.

The details, such as how exactly film and values fit and who sees what, are in
[the cameras' guide](../cameras.md#replay-the-film-and-the-robots-values-on-one-time-line).

## A practice run

A recording knows the [practice runs](../practice.md) that went on in it. From the list of runs on the **Practice** page you come to the robot's
recordings of that run.

## If it does not work

| What you see | Do |
|---|---|
| No recording of an enable | The Robot page was not connected, recording is off in its **Settings**, or it was a qualification or playoff match, where robots are left alone |
| A recording without graphs | The program publishes no values: [Log with DogLog](doglog.md) |
| Old recordings are gone | They take at most 5 GB, and the oldest without a star go first. Star what you want to keep, or change it in **Settings** |
| A film without values | The FMS has to know the robot: look at **Run → Robot** |
| `localhost:8791` does not open | You are not at the computer with the camera program, or it does not run |

## Next

- [Compare an autonomous over code versions](../compare-autonomous.md)
- [Open the log that the robot wrote itself](../log-files.md)
