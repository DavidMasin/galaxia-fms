---
title: Cheat sheet for the field operator
description: "One page to print for the person at the field computer: the stops, the match in seven presses, and what to do when it does not start."
---

# Cheat sheet for the field operator

For the person at the field computer. Press Ctrl+P: it is one A4 page. The long form is [the handbook](../handbook.md).

## Stop

| | In a match (FMS mode) | Normal mode, or driver stations in control |
|---|---|---|
| **Everybody** | **Abort match**, or the field's wired stop | Each driver at their own Driver Station |
| **One robot** | **E-STOP** in its Galaxia Driver Station, or its wired button | **Space bar** on its Driver Station |
| **It still moves** | Pull the network cable of its driver station computer | The same |

In a match do **not** count on the space bar. A robot at rest: main breaker. Nobody goes onto the field while a robot is enabled.

## Open the field

1. Switch, radio, Wi-Fi on. Then the computers.
2. Galaxia Field, tab **Field**: hold **FMS mode**. Wait until it says that FMS mode is ready. Do not unplug the radio.
3. **Try every stop**, robots on blocks.
4. Open the screens: **Displays → On a TV or phone (QR codes)**.

## A match

1. **Match play**: load the match, or type the teams and press Enter.
2. **Bypass empty stations**.
3. Wait for **Ready to start.** Otherwise the line says who lacks what.
4. Look: nobody on the field, gates closed, drivers behind the line.
5. **Start match**. One hand stays near **Abort match**.
6. Over, and the robots stand still: people may go on.
7. Scorers and referees done? **Commit and post**, or **Commit, same teams again**.

## It does not start

| Match play shows | Do |
|---|---|
| **DS** grey | Cable in that station's port? Team number in the Driver Station? |
| **DS** green, **Radio** not | Robot on? Key of this field in its radio? Wait a minute |
| **Radio** green, **Robot** not | The robot's program does not run |
| Battery too low | Change it |
| An emergency stop, or device faults | Release the button, then **Clear device faults** |
| One robot is not ready in time | **Bypass** |

## Close

Last match committed. Robots off. [Logs](match-logs.md) to the teams. **Setup → Settings → Save Copy of Database**. Programs, computers, then switch and radio.

<style>
/* Keeps this page on one printed sheet. */
@media print {
  @page { margin: 10mm 14mm; }
  .md-typeset h1 { margin: 0 0 .3em; font-size: 18pt; }
  .md-typeset h2 { margin: .7em 0 .25em; font-size: 13pt; }
  .md-typeset p, .md-typeset ol { margin: .3em 0; }
  .md-typeset ol li { margin-bottom: .1em; }
  .md-typeset .md-typeset__table { margin: 0 0 .3em; }
  .md-typeset table:not([class]) :is(th, td) { padding: .35em .8em; }
}
</style>
