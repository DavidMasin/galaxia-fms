---
title: Match logs, and the download for a team
description: "What Galaxia records about each robot in a match, how to read it, and how to give a team its log as one file."
---

# Match logs, and the download for a team

After every match Galaxia has a log for each robot: battery, connection, when it was enabled. This page is for a field operator who
wants to give a team its log, and for a team that wants to know why its robot stopped. Nothing has to be switched on.

> [!NOTE]
> **Tried in simulation only.** The logs were made by pretended driver stations. Tell us how it went with a real robot: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Give a team its logs

1. Open **Run → Match logs**.
2. Type the team under **Logs by team** and press **Show**, or press the team's number.
3. There is one row for every time the team played, the newest on top. Press **Download** at the one they want.
4. Give them the file: on a thumb drive, or let them open the same page on their own laptop on the field's network.

![The match logs of team 1234: four rows with the connection, the lowest battery, and View and Download](../images/handbook/match-logs.jpg)

**Download all**, beside a match in the list of matches, has every team of that match in one file, with a folder for each.

Everybody on the field's network can open this page, also without a sign-in. The logs hold team numbers and what the robots did, and no
people's names.

## What is in the file

| File | What |
|---|---|
| `replay.html` | **Open this one.** Charts of the match that can be played back, in any browser, without internet |
| `README.txt` | The result and the connection in a few lines |
| `telemetry.csv` | What the field noted twice a second, for a spreadsheet |
| `events.jsonl` | Everything that happened on the field in the match, for programs |
| `match.json` | The match, its result and the connection report, for programs |

![The replay page: the connection is good, the lowest battery 12.50 V, and a chart of the battery over the match](../images/run/replay.jpg)

## Read it

| Column | What to look for |
|---|---|
| **Connection** | **Good**, **Worth a look** or **Problems**. Hold the mouse over it for the reason |
| **Lowest battery** | Under about 7 V the robot switches parts of itself off |
| **Brownout risk** | How long the battery was under 7 V |
| **Packets lost**, **Round trip** | Many lost packets or long times mean a bad Wi-Fi link |
| **Robot disconnected** | How long the field did not hear the robot |

**The robot stopped in the middle of a match.** Press **View**, and look at the moment it stopped. If the battery falls first, look at the battery and
its cables. If the connection goes first while the battery is fine, look at the radio and its power. If neither moves, look at the robot's own log.

## What is kept, and what is not

- Test matches and practice runs have logs too, under **Test match**. Their score is not kept, and their logs are.
- While the driver stations are in control, and in Normal mode, the field does not hear the robots, so there is nothing in these logs. The
  [Robot page](../robot-data.md) records the robot in every mode.
- The field logs what it can see. What the robot's program measured is in the [robot's own log](../log-files.md).

## If it does not work

- **"No match log has been recorded for team ..."**: the team has not played a match that was started on this field.
- **The replay does not open.** Unpack the zip file first, then open `replay.html`.

## Next

[Close the field](../handbook.md#7-close-the-field), or [Cameras](../cameras.md) for a film of the same match.
