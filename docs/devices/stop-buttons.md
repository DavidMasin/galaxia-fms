---
title: What a stop button does
description: What a stop button on the field does in Galaxia FMS, what wins over what, and how to clear a stop fault.
---

# What a stop button does

What happens when somebody presses a stop on the field, in which mode it works, and what to do afterwards. Read this before you
build a stop box, and show it to everybody who runs a match.

> [!CAUTION]
> **A stop button that goes through the FMS is an extra stop, never the only one.** It needs its board, the network, the FMS
> computer and the Driver Station to work. The robot's main breaker always stays within reach.
>
> - **In a match in FMS mode**, rely on the field's wired stops and on **Abort match** on Match play. WPILib's guide says that a
>     Driver Station connected to an FMS ignores its own keys. Whether it does so with Galaxia has not been tried.
> - **When each Driver Station enables its own robot**, its keys are the stop: **Enter** disables, the **space bar** E-stops.

> [!NOTE]
> **Tried in simulation only.** No real stop box has run with this yet. Test yours hard before you trust it, and tell us how it
> went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## When it stops a robot

| The field is in | A stop button of the field |
|-----------------|----------------------------|
| **FMS mode**, robots held by the FMS | Stops the robot |
| FMS mode with **Driver stations in control** on | **Does not stop a robot.** Each Driver Station enables its own robot |
| **Normal mode** | **Does not stop a robot.** The FMS has no link to it |

In the last two rows, the Driver Station's own keys are the stop. A stop button of the field stops the field's
[moving parts](../automation.md#moving-parts) in every mode. [Field modes](../network/modes.md) explains the modes.

## The three stops

| Job | What it does | Until |
|-----|--------------|-------|
| **Emergency stop of one station** (E-stop) | Disables that station's robot. The match goes on for the others | The match is over and the button is released |
| **Autonomous stop of one station** (A-stop) | Disables that station's robot in autonomous | Autonomous is over and the button is released |
| **Stop the whole field** | Aborts the match and disables every robot | A new match is loaded |

An E-stop or a field stop during the countdown calls the start off. While a stop is pressed, no match starts.

Every one of them also stops [moving parts](../automation.md#moving-parts): an E-stop and a field stop stop all of them, an A-stop
those of devices at that station.

## What wins over what

1. **Any stop wins.** A station is stopped if one of its buttons says so: a field device, the PLC, the stop panel of Galaxia Driver Station
    or the team's E-stop display. No other button can overrule it.
2. **A stop wins over the jobs, the lights and the automations.** They cannot block, delay or lift a stop. Stops also work during
    the field check, with automations paused, and with every output switched off.
3. **Silence is a stop.** A stop box that is not heard for one second counts as pressed. So does one that loses its
    connection.
4. **A broken wire is a stop**, if the button is wired as a stop circuit: the closed contact (NC) opens when the button is pressed
    or the wire breaks.
5. **Only a person ends it.** After a fault the stop is held until somebody clears it, and it can be cleared only when the box is
    back and its button released.

## Add one

1. Build it: [Build your field's electronics](../electronics/stop-buttons.md) has the wiring, and **Team stop buttons** and **Field stop
    button** are in [the list](ready-made-list.md#stops-and-buttons). Use a board with a network cable.
2. [Add the device](add-a-device.md). For its stop, choose one of the three jobs and the station.
    ![Choosing Emergency stop of one station, for station R1](../images/devices/stop-job.png)
3. **Press it and release it** in the step **Try it**. Until somebody has, the device's page says "Nobody has tried this stop yet".

An ordinary button can be a stop too, but the page warns you: a cut wire then looks like a button that nobody presses. Use an input
made as a **safety channel**, as the ready-made boxes have.

## After a stop

1. Make sure that everybody is safe, and find out why it was pressed.
2. Release the button: twist or pull.
3. On **Match play**, the red box **Device faults** says which stop is held and why. Press **Clear device faults**. The button is
    also on the device's own page.
    ![Match play with a device fault of a stop box and the button Clear device faults](../images/devices/stop-fault.png)
4. If parts of the field move, look at the field and press **Let them move**.

An E-stop that was pressed during a match stays until that match is over, also after the fault is cleared.

| The fault says | It means |
|----------------|----------|
| "its safety channel ... read 0: the stop was pressed or its circuit opened" | The button was pressed, or its wire is broken |
| "no heartbeat for 1.0 seconds" | The box went silent: its program hangs, or the network is lost |

## Before each event

- Press every stop during a test match, and watch the station on **Match play**.
- Pull the box's network cable once: the station must stop within about a second.
- Leave time for it. A match does not start while a stop box is missing or its fault is not cleared.

## Next

- [Look after the devices](look-after.md): the check before an event, and what each warning means
- [The exact rules](../devices.md#safety) of stops, in the reference
