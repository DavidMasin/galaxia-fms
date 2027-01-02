---
title: Marks and code in the robot's log
description: Mark a moment while the cameras record, and find it again in the film and in the log that goes to DogLog.
---

# Marks and code in the robot's log

A log says what the robot measured. It does not say when somebody saw something odd, which code was on the robot, or that a camera
had stopped. Galaxia writes that into the logs that it sends to DogLog, so that it stands beside the robot's values there. The
recording on this computer stays as it is.

This page is for whoever watches a run and wants to find a moment again, and for programmers who read the log in
[DogLog](doglog.md). Marking a moment needs no DogLog.

> [!NOTE]
> **Tried in simulation only.** Nothing of it was seen in the real DogLog Studio yet. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

## Marking a moment

On the driver station computer, open the field cameras (`http://localhost:8791`) and press **Mark this moment**, or the key **X**, while
something is recorded. The film shows a mark from 3 seconds before the press, as you see something first and press then. In the log
the mark stands at the press itself.

Afterwards, *Replay with data* has **Add a mark here**, with a note if you like.

The button never takes the keyboard's focus and does not listen to Space or Enter: the Driver Station hears those from every window,
as emergency stop and disable.

## What is in the log

Everything is under `/GalaxiaField/`. Names under `/Galaxia/` are those of the robot's own code.

| Name | What it says |
|---|---|
| `Mark` | "Mark 1", "Mark 2", each until the next one. In DogLog Studio, drag it into the bands of a graph |
| `Alerts/warnings` | Every mark and every value past its limit for 2 seconds, and "No film from ..." while a camera did not film. Studio shows these on its time line by itself |
| `Mode`, `Practice`, `Match` | Autonomous or driving; the part that was practised; the match's phases and scores |
| `Code/Commit`, `Code/Branch`, `Code/NotCommitted` | The code, as the robot's program said it |
| `Battery` | The number on the battery's label |
| `Filmed/<camera>` | Whether that camera has a film of the moment |

With two logs in a run, Studio's time line shows the warnings of the one at the top.

## Names of people

Not in the log: who marked, who drove, who built the code, the names of drills, limits and batteries, titles and notes of a run. What
you type at a mark goes in only after somebody ticked that on the DogLog page; without it a mark is "Mark 1". A branch goes in as it
is called, and a camera with the name that it has in DogLog. What the robot's own program publishes is in its log as before.

A note that is added or changed later makes Galaxia send the log again.

## For programs

- `POST /recordings/mark` with `{"ago": 0.2, "text": ""}` marks everything that is being recorded; `ago` is how many seconds ago the
    press was. `409` when nothing is recorded. `GET` says `{"recording": true}` while there is something to mark.
- `POST /recordings/{id}/marks` with `{"at": 12.5, "text": "it shook"}` adds a mark to a finished recording, or changes the note of
    the mark that was made there. With `"remove": true` it is taken away.

Both answer on that computer only, and want `Content-Type: application/json`.

## If it does not work

- **No button "Mark this moment":** nothing is being recorded. Look at the [recording light](recording-light.md).
- **The mark is not in DogLog Studio:** has that recording been sent? The [DogLog page](doglog.md) says it. Studio on your computer may
    show a copy from before a later note.
