---
title: The match does not start
description: Every reason Galaxia FMS gives for not starting a match or a practice run, word for word, and what to do about each.
---

# The match does not start

For the [field operator](glossary.md#role). **Start match** works only when nothing is missing, and **Match play** says what is. It is in
Galaxia FMS under **Tournament → Match play**. Here is every reason, in the words of the screen.

## Not ready to start

| Not ready to start: | Do this |
|---|---|
| **not all robots are connected or bypassed (...)** | It names the team and the first thing it lacks. [Fix that](robot.md#the-robot-does-not-connect), or press **Bypass** at its station: the robot then stays disabled |
| **stations without a team are not bypassed (...)** | Press **Bypass empty stations** |
| **an emergency stop is active (...)** | Find out who pressed it and why. Release the button. A stop device may hold it: [clear its fault](devices.md#a-stop-is-held) |
| **an autonomous stop has not been reset since the previous match (...)** | Only on a field with a PLC: release the A-stop button at that station |
| **a match is still in progress or has results pending** | **Commit and post**, or **Discard results** |
| **... fails the pre-match check (...)** | See [the pre-match check](#the-pre-match-check) |
| **the start button on the field has not been pressed** | Press it. It counts once for each match |
| **the start button is required (Settings > Field), but no device input is bound to start_gate or start_match** | Give a button that job, or turn off **Require the start button** in **Setup → Settings** |
| **stop device ... has never connected**, **is offline** | Switch the device on. See [the device does not show up](devices.md#the-device-does-not-show-up) |
| **stop device ... is waiting for approval**, **is blocked** | **Setup → Devices**: approve or unblock it |
| **stop device ... has a fault (...)** | [Clear the fault](devices.md#a-stop-is-held) once the field is safe |
| **required device ... is offline** | Switch it on, or take **required** off it in **Setup → Devices** |
| **a field stop from device ... is active** | Make sure the field is safe, then release that stop |
| **field check: ...** | One of your own checks fails, such as an open gate. Put it right. **Ignore for this match** leaves it out once |
| **PLC is not healthy: it does not answer** | If the field has no PLC, leave **PLC Address** empty in **Setup → Settings** |
| **field emergency stop is active**, **FTA ready switch is not active**, **PLC ArmorBlock ... is not connected** | Only on a field with a PLC: release the stop, turn the switch, check that block's cable |
| **Galaxia FMS is closing for an update** | Wait about half a minute and open the page again |

**No teams on the field: type their numbers below and press Enter, or load a match.** Do that. If a team is not in the list, a note offers **Add it and set
teams**. Once there is a qualification schedule, the team list cannot be changed any more.

> [!WARNING]
> Do not bypass or ignore a stop that does not work to get a match started. Find out why it does not work.

## The pre-match check

The number of each station is green when all is well, and red when not. Point at it, and it says why. It stops a match only if that is switched on
in **Setup → Settings**, under **Pre-Match Check**.

| It says | Do this |
|---|---|
| **Driver station: not connected** | [The Driver Station does not connect](driver-station.md#the-driver-station-does-not-connect-to-the-fms) |
| **Driver station: team ... belongs in ...** | The cable is in another station's port. Move it. Galaxia sees this only with a Cisco switch (Layer 3) |
| **Robot radio: not linked**, **Robot: not linked** | [The robot does not connect](robot.md#the-robot-does-not-connect) |
| **Battery: ... V, needs ... V** | Charge it or change it. The limit is 12 V until you change it. 0 leaves the battery out |
| **Battery: no reading ...** | The robot is not linked, or nothing tells its voltage |
| **Field radio: access point is ...** | The field radio is not ready. Wait a minute, then look at Galaxia Field |
| **Field radio: firmware ..., expected ...** | The field radio has other firmware. Hold **FMS mode** in Galaxia Field |
| **Field radio: team ...'s network is not set up yet** | Wait. If it stays, load the match again |

## "Driver stations are in control"

The field is in the mode where each Driver Station enables its own robot. A match is then only a clock and a score, and **Galaxia's stops do nothing**.
If you want Galaxia to run the match, hold **FMS mode** in Galaxia Field.

## Practice does not start

- The **Practice** page waits for the same things, and says them.
- **Another match is on the field**: commit or discard it on **Match play**.
- **Start the clock** in place of **Start**: the field is in Normal mode, or the driver stations are in control. Galaxia then only counts the time. See
  [when it is only a clock](../practice.md#when-it-is-only-a-clock).
- In Normal mode on version 1.6.0 the clock waited for the stop panel of Galaxia Driver Station. That is fixed in 1.6.1.

## A start stops in the countdown

A stop, an abort or a field stop during the countdown calls the start off. No robot was enabled. Put right what stopped it, and press **Start match** again.

## The next match does not load

The result of the last one is not committed. **The match is over. Still waiting for: ...** names who is not done.

1. Scorers press **Commit**. Line referees press **Done calling fouls**.
2. Press **Commit and post**. To throw the result away, press **Discard results**.

## A tablet or a display shows nothing new

1. Is it on the field's Wi-Fi? Phones and tablets like to move to another one.
2. Load the page again.
3. **Lost the connection to Galaxia; reconnecting** on Match play: look whether Galaxia FMS runs on the field computer.
4. **ABORT HAS NOT REACHED GALAXIA**: if a robot has to stop now, use an emergency stop. The abort is sent when the connection is back.

## Still wrong?

- [Running matches](../running-matches.md) · [Field devices](devices.md) · [Tell us](report-a-fault.md)
