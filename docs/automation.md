---
title: What the field does by itself
description: Automations, moving parts, checks before a match and a dry run of a whole match, without programming.
---

# What the field does by itself

Lights that flash when an alliance scores, a horn at the start and the end, a gate that must be closed before a match,
a stage that rises at 0:30 and goes back between matches. This page explains how to set that up in Galaxia, how to try
it without any hardware, and what happens when something breaks. It is for whoever sets up the field. The details for a
programmer are at the end.

> [!NOTE]
> **Tried in simulation only.** Automations and moving parts ran with simulated devices. No real motor, gate or horn has run
> with them yet. Tell us how it went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

![The Automation page with two automations: a strip that flashes when red scores, and a gate that opens in teleop](images/devices/automation-page.png)

## In five minutes

1. [Add the device](devices/add-a-device.md) on **Setup → Field electronics**. With nothing at hand,
    [make a virtual one](devices/without-hardware.md): it behaves like a real one.
2. Open **Setup → Automation** and press **Add automation**. Choose a ready-made one, answer its questions (which
    output, which sensor, how long), and add it. Everything it adds can be changed afterwards.
3. Open **Try without hardware** and press **Play a match**. It plays a whole match inside the FMS in a moment, without
    touching the field, and shows on a time line when every output would be on. It names each automation that never
    started. With **Add something that happens** you can press a button, let a sensor count or stop the match at a
    moment.
    ![The dry run: a time line with a gate that moves at the start of teleop and an LED strip in red](images/devices/dry-run.png)
4. With the field clear, press **Rehearse on the real field**. That plays a real match with every robot bypassed, so
    lights, sounds and moving parts work and no robot is enabled.

During an event, **Run → Field Control** is the page for a tablet beside the field: hold a button to move a part, start
an automation, see what keeps a match from starting, call people onto the field, and stop everything that moves.

![Field control: moving parts with Stop moving parts, people on the field, and Switch every output off](images/devices/field-control.png)

## The ready-made ones

| Automation | What it is for |
|------------|----------------|
| Horn or light at the start and end of the match | A horn, siren or lamp on a relay |
| Warning in the last seconds | A lamp or LEDs that blink before the end |
| Flash when an alliance scores | LEDs on a goal, in the alliance's colour |
| Sound when something is pressed or passes | Feedback for a sensor |
| Lamp shows that a sensor is on | Seeing from afar that a sensor works |
| Reward for holding something for some seconds | A plate or button that must be held |
| Move something at a moment in the match | A gate, a dispenser, a stage |
| Button on the field moves something | A human player's button |
| Put a part back to its start between matches | Field reset, by a button on Field Control |
| Check that a part is at its start before the match | Keeps the match from starting |
| Field gate must be closed | The same, for the gate; a message if it is opened during a match |
| Safe to enter light | On only when robots are off and a person said so |
| Call the volunteers after the match | The volunteers signal, some seconds after the end |
| Load the next match after posting the score | One step less for the scorekeeper, who still posts the score |
| Tell me when a sensor is stuck | A message when an input stays on too long |
| Warning light while a stop is pressed | A light. It is not the stop |

## What it will not do

- An automation cannot start a match, press the start button, enable a robot, commit a score or let locked parts move.
    A person does those.
- Stops do not go through here. An emergency stop, the field stop and a stop device work with the automations paused,
    full of mistakes or broken.
- A sensor that dies does not stop a match. Automations that need it do not start, and a check that needs it says so.
- An automation stops at the first step that cannot be done and says so on Match play. It does not go on as if a part had
    moved.

## Moving parts

> [!WARNING]
> The rules below are software. They do not replace a cover, a limit switch wired into the motor's circuit, or an emergency
> stop that cuts its power. Anything that can hurt somebody needs those too. Look at the part before you let it move.

Anything that can catch a hand is marked as a moving part: by its board (`"moving": true`), or by you under
**Moving parts**. These rules then hold for whatever asks it to move:

- It moves only during a match, unless you choose "at any time". Even then, between matches it moves only when a person
    starts it, never because of a sensor or a clock. A button of the field counts as a person only if you tick that.
- It turns off after its longest time (10 seconds if you say nothing).
- Two parts that must never move together (motor up and motor down) do not.
- After any stop, an aborted match and every start of the FMS, everything stays still until a person presses **Let them
    move**. Nothing goes on by itself: what was asked before has to be asked again.
- It does not move while the field is marked safe to enter.
- A board that does not turn its output off by itself when it loses the FMS is moved only while a person holds its
    button.

> [!TIP]
> Set the longest time of a part a little above the time your automation moves it, under **Moving parts → Edit**. The ready-made
> ones set both to the same number. The part then moves as it should, but **What happened** says that the automation
> "stopped", and steps after that one do not run.

## When something breaks

| What happens | Lamps, LEDs and sounds | Moving parts | The match |
|--------------|------------------------|--------------|-----------|
| The FMS is closed in its window or for an update | Off at once, on every board | Off at once | |
| The FMS crashes, or its PC sleeps | Off after a second with the boards' ready-made programs, unless a channel is set to keep; a program of your own decides for itself | Off within a second, if the board marks them as moving | [What a stop button does](devices/stop-buttons.md) |
| The FMS starts again | Set again from what is in force | Locked until a person lets them move | |
| The devices' Wi-Fi goes away | As above | Off within a second, as above | Goes on, except for a stop device: its silence stops |
| A device restarts | Gets its outputs again, but a horn waits to be asked anew | Stays off until asked again | Goes on |
| A sensor's wire breaks | Its automations do not start, or see it as "off" | | A check says it before the next match |
| A check has a mistake, or cannot be read | | | Does not start until it is corrected or ignored for that match |
| An automation has a mistake | It alone does not run; the page says what to correct | | Goes on |
| The automations themselves crash | They stop, and a red message says so | Off | Goes on. The next one does not start if there were checks, until a person sets that aside for the match |

Wire a gate switch so that it is **on when the gate is closed**. A broken wire then reads as an open gate.

## Switching it off

- **Pause all** ends every running automation and starts no more. Checks and the rules for moving parts go on.
- The switch beside an automation turns that one off.
- **Held off by the FMS**, on Field Control, names every light, sound and moving part that something asks for and that is
    kept off or still, with the reason: a stop, a longest time, a rest, a device that was away, outputs switched off.
- **Switch every output off**, on Field Control, turns off every lamp, sound and motor until it is lifted. Stops work
    on.
- **Ignore for this match** lets a match start with a check that fails. It counts again in the next match.

Who may do what ([accounts.md](accounts.md)): anybody who may stop a match may pause, end an automation, stop moving
parts and switch outputs off. Mentors, field operators and field technicians may start things and hold moving parts. Referees may
signal that people can enter too. Only admins, mentors and field technicians change what is set up.

**Next:** [Look after the devices](devices/look-after.md), and [what a stop button does](devices/stop-buttons.md) to the moving
parts. The rest of this page is for several games and for people who edit the setup as text.

## Several games

Automations belong to the game they were made in, unless "For every game" is ticked. Moving parts and checks belong to
the field and count in every game. All of it is kept per field profile, is part of a backup, and moves along when a
device is replaced. **File → Export** gives a YAML file, and Import reads one.

## The file

```yaml
automations:
  - id: stage-up
    name: The stage rises
    alliance: red                 # Optional: sets "own" and the colour "alliance".
    when: { input: field-box/button, is: pressed, person: true }
    phases: [teleop]              # Empty: at any time.
    if: "inputs['field-box'].home == 1"
    while: "match_state == 'running'"
    cooldown: 5
    steps:
      - { output: goal/strip, look: { p: blink, c: [alliance] }, stay: true }
      - { output: stage/up, level: "1", until: "inputs['field-box'].top == 1", for: 8 }
      - { say: The stage is up }
moving_parts:
  - { output: stage/up, during: match, max_on: 8, min_off: 1, never_with: [stage/down] }
checks:
  - { id: gate, name: Field gate, that: "inputs['field-box'].gate == 1", say: the field gate is open }
```

- `when` has one of `event`, `input` (with `is`: pressed, released, counted, read, above, below), `becomes` (an
    expression that turns true), `changes` (with `to`: up, down, any) and `hand`. `for` is how long it must stay so.
    With `above` and `below`, `than` is the limit and `margin` how far back it must go before it counts again.
- A step has one of `output`, `sound`, `field`, `say` and `wait`. An output has a `level`, a `look`, a `text` or a
    `play`, and lasts `for` some seconds, `until` something is true (then `for` is the longest it may take, and `late` is `stop`
    or `go_on`), or `stay`s until the automation ends. `together` does it at the same time as the step before.
- `field` is one of `volunteers`, `field_reset`, `field_closed`, `next_match`, `stop_moving`, `abort_match`.
- `button: true` puts a button on Field Control; `every_game`, `off`, `repeat`, `again: ignore` and `during_stop` are
    the other choices.
- `on_stop: hold`, for a servo on a `pwm` output, keeps its position at a stop instead of letting go.
- The expressions are those of the game ([game-definition.md](game-definition.md)) and of
    [output bindings](devices.md#output-bindings).

## For programs

The routes under `/api/v1/automations` and `/api/v1/field_control` are described in
[openapi.yaml](openapi.yaml); moving a part by hand is `/api/v1/devices/{id}/channels/{channel}/move`. The events
`automation.*`, `motion.*`, `outputs.off` and `field.*` say when to ask again.

`/setup/automation?add=<template>&<question>=<answer>` opens a ready-made automation with its questions answered, for
other pages to link to. The templates are the files in `automation/templates/`, and a new file there is a new one on the
page: `fields` lists its questions, and `config` is the YAML above with the answers filled in.
