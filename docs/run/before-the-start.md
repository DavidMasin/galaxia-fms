---
title: Before the start
description: "What a match waits for in Galaxia: the lights of the pre-match check, bypass, the start button on the field, and the countdown."
---

# Before the start

What a match waits for before it can start, and what happens between **Start match** and the first move. This page is for the field operator. You
need **Match play** open and a match loaded, as in [the handbook](../handbook.md#5-run-matches).

> [!NOTE]
> **Tried in simulation only.** The check was tried with pretended driver stations and robots, not with a real field radio. Tell us how it
> went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## The line under the buttons

**Start match** stays grey until everything is there. The line below it says what is missing, with the team.

![Match play: not ready to start, team 9996 in Blue 1 has no driver station; its station number is red and that of team 1234 is green](../images/run/not-ready.jpg)

1. Read the line. It names the team, the station and the first thing that is missing.
2. Put it right, or press **Bypass** at that station. A [bypassed](../help/glossary.md#bypass) robot stays disabled for the whole match.
3. Press **Bypass empty stations** for the stations without a team.
4. The line says **Ready to start.**

The [screen above each driver station](displays.md#for-the-drive-teams) tells the team the same, in words for them.

## The light of each station

The number of a station is its pre-match check. **Green** is all well, **red** is not, and no colour is an empty or bypassed station. Hold the
mouse over it to see every item.

| Item | Green when | If not |
|---|---|---|
| Field radio | It runs and has this team's network. Only looked at when Galaxia sets up the radio | Wait a minute after loading a match |
| Driver station | It is connected, in the right station | Cable in that station's port? Right team number? |
| Robot radio | It is linked | Robot on? Key of this field in its radio? |
| Robot | Its program answers | Wait for it to start, then look in the Driver Station |
| Battery | At least 12.0 V | Change it |

**Without the driver station and the robot no match starts**, whatever the light says. A low battery alone does not hold up a start, unless you want
it to: **Setup → Settings**, tab **Field**, **Pre-Match Check**. There are the **Lowest battery (V)**, and **A red light stops the match from
starting**. Press **Save All Settings** after a change.

## A start button on the field

Somebody at the field can have the last word. With **Require the start button** (**Setup → Settings**, tab **Field**), **Start match**
waits until a button on the field is pressed. Each match needs its own press.

1. Add a device with a button: [Your first sensor](../tutorial-first-sensor.md).
2. In **Setup → Bindings** bind it to **let the match start (start button)**.
3. Turn **Require the start button** on. Without step 2 no match can start, and the line on Match play says so.

The line may also wait for a stop that is pressed, a device that is **required** and away, or a [check of your own](../automation.md).

## The countdown

**Start match** does not start the match at once. The screens, lights and field devices count down together, and **the robots are enabled at the
end of the count**.

![The audience screen in the countdown with a large 3, and the same screen in autonomous with the score bar](../images/run/audience.jpg)

- **Abort match** or an E-stop during the count calls the start off. The match can then be started again.
- How long it is comes from the game. **Setup → Settings**, tab **Game**, **Match start countdown** has **As the game says**, **Quick** and **Off**.
  With **Off** the robots are enabled the moment you press.
- If several audience screens are in one room, add `sound=false` to all but one: [options of a screen](displays.md#change-a-screen-from-the-field-computer).

Before you press: nobody on the field, gates closed, drivers behind their line, everybody clear of moving parts.

## If it does not start

- **The line still names a team that is there.** Its Driver Station has to show the same team number, and its cable has to be in that
  station's port.
- **"Driver stations are in control".** The field is in the other FMS mode. Hold **FMS mode** in Galaxia Field.
- **"an emergency stop is active"** or a red **Device faults** box. Release the button, then press **Clear device faults**.
- More is in [the handbook](../handbook.md#when-something-is-wrong).

## Next

[Running matches with few presses](../running-matches.md), and [Stopping a robot](stops.md).
