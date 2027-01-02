---
title: Running matches with few presses
description: "From one match to the next in two presses: same teams again, what the page waits for, a tablet that loses its connection, and corrections."
---

# Running matches with few presses

How one person gets from one match to the next in two presses, and what to do when a tablet drops out or a result is wrong. It is for the
field operator who has played a match once, as in [the handbook](handbook.md#5-run-matches). For your own driver, without teams to call
and scores to post, use **Practice** ([Driver practice](practice.md)).

> [!NOTE]
> **Tried in simulation only: pretended driver stations, no real robots or tablets.** Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

Everything here is on **Match play** unless it says otherwise. It is in the menu itself while the field is used for an event,
and under **Tournament** otherwise. Starting a match is always a press by a person, and
**Abort match** never asks anything.

![Match play right after Commit, same teams again: ready to start](images/running-matches.jpg)

## A practice evening with one or a few robots

1. Type the team numbers in the stations they use and press Enter. A team that is not in the team list yet is
   added with one press on the note that appears (not once there is a qualification schedule, as the list is closed
   then).
2. Press **Bypass empty stations**. It leaves out the stations that have no team, and only those: a team whose robot is
   not there still holds up the start until its own **Bypass** is pressed. A team that is put into an empty station
   later is not bypassed any more.
3. **Start match.**
4. When it is over, **Commit, same teams again** posts the result and puts the same teams back in the same
   stations, with the empty ones bypassed. The next press is **Start match**. A practice match is repeated as a new
   practice match, so every result is kept. A robot that was bypassed is not bypassed again: it has to be there, or be
   bypassed.

After an ordinary **Commit and post** the field is empty, and **Same teams again** brings the last teams back.
**Discard results** of a test match keeps its teams too, as for any other match, for when a start went wrong.

## What the page waits for

The line under the controls says what the start still needs, with the team and what it lacks ("5987 in R1: driver
station not connected"). After a match it names who has not finished with the score. In a test or practice match only
the tablets that are open count, so with nobody scoring, **Commit and post** posts at once. A qualification or playoff
match also asks when a scoring panel or the head referee's panel is not open. What holds up a start, and the lights of the stations, are in
[Before the start](run/before-the-start.md).

The screen above a driver station says the same to the drive team before a match: "Connect the driver station",
"Change the battery: 11.2 V, needs 12.0 V", or "Ready", and then whom the start still waits for. A station without a
team says so, a bypassed team is sent to the field staff, and after a match the screen asks to wait to be let onto the
field. The audience's overlay says "Starting soon" before a match and "Score being checked" after it.

![The screens over two driver stations, one ready and one without its driver station](images/station-screens.jpg)

## When a tablet loses its connection

A scoring panel or a referee's tablet that loses the Wi-Fi in a match notices within about five seconds and says so at
the top. Scoring presses and new fouls are kept, and the bar counts them. When the connection is back they are sent, each
one once, if the match is still in the same phase and they are at most 30 seconds old. Otherwise they would count for the
wrong phase, so a yellow bar names them ("Not counted: Red Fuel +1 (3 times)") and the person enters them again. A timer
is never started or stopped late. Anything else pressed meanwhile, such as a card, a correction or a commit, is not sent.

A tablet that had committed, or a line referee who was done, is still so when it comes back, and it counts as one tablet
all the time. Reloading the page forgets what was kept.

**Abort match** on Match play is also kept, for 30 seconds, and sent as soon as the connection is back while the match still
runs. Until then a red bar says that it has not reached Galaxia: use an emergency stop if a robot has to stop now.

## Putting something right

- Pressing **Load** after a match whose result is not committed asks first, since that result would be gone for good.
  The app is refused until the match is committed or discarded.
- A scorer who committed too early presses **Not done yet: change the score** on the panel, until the match is posted.
- A posted result is corrected with **Correct**, beside the shown match result, or in **Run → Match review**.
- A team leaves the practice queue on the phone it joined with.

## Next

- A queue that [loads its matches by itself](practice-queue.md#loading-the-next-match-by-itself)
- [Stopping a robot](run/stops.md)
- [Match logs](run/match-logs.md) for the teams
