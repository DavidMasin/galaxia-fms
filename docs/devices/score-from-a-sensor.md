---
title: Score from a sensor
description: Make a button, beam, scale or tag reader change the score with a binding, and limit when it counts.
---

# Score from a sensor

A **binding** is the rule that connects one input of a device to the game, such as "when the red beam counts, add to Balls for
Red". The [guide for adding a device](add-a-device.md) makes bindings for you. This page is for changing them, and for rules the
guide does not offer.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real board yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## Before you start

- The device is let in ([Add a device](add-a-device.md)).
- The right game is active. Bindings belong to one game and one **field profile**, a named setup such as "gym". The page shows
    both at the top. You choose them on **Setup → Settings**.

## Make a binding

1. Open **Setup → Bindings** and press **Add input binding**.
2. A card appears that reads as a sentence. Choose in it the device, its input, and what happens.
    ![A binding card: when the red goal beam break counts, add the count to Balls for Red](../images/devices/binding.png)
3. Open **More options** to say when it counts:

    - **Only during**: the periods of the match in which it counts. None chosen means all of them.
    - For a button or switch: **Invert**, and **Debounce**, how many milliseconds the input must be steady before it counts.

4. Trigger the sensor. The card shows its value under **Now**.
5. Press **Save**. The FMS checks every change. A set with a mistake cannot be saved, and the card says what is wrong.
6. Play a test match with every station bypassed, and trigger the sensor again. The score changes.

## Which rule for which sensor

| You have | And want | Choose |
|----------|----------|--------|
| A beam that counts on the board (`counter`) | Each piece to score | **add** the count to a counter |
| A button (`digital`) | Each press to score | **add**, with an amount |
| A switch at a climb | It stays done once it was touched | **set** to true |
| A plate a robot stands on | Time to count while it is on | **run the timer** |
| A scale (`analog`) | The weight as a number | **set**, with **Scale** and **Offset** |
| A scale or distance sensor | It to act as a switch | the same rules as a button, with a **Threshold** |
| A tag reader (`text`) | The tag to choose a result | **set**, on an element with several results. The tag's text must be the id of the result |

A `counter` here is an input that counts on the board; a counter of the game is what earns points.
Use a `counter` for game pieces if you can. The board counts by itself and sends its total, and the FMS adds the
difference, so a lost message loses no piece.

## As text

The tab **YAML** shows the same rules as text, to copy or to keep in a file (**YAML → Export**):

```yaml
inputs:
  - id: red-goal
    device: beam-red-1
    channel: count
    action: { score: balls, op: increment, alliance: red }
    phases: [auto, teleop]
  - id: red-climb
    device: climb-red
    channel: plate
    debounce_ms: 30
    action: { score: climb, op: set, value: high, alliance: red, robot: 1 }
```

`balls` is in the game **Ball Count**. `climb` with the result `high` is an example: use the names of your own game. Every key
is in [the reference](../devices.md#input-bindings).

## If it does not work

| You see | Why |
|---------|-----|
| The element is not in the list | The game does not let devices change it: add `device` to its `edit` list ([game definition](../game-definition.md)) |
| The value changes, the score does not | No match is running, or the period is not one of **Only during** |
| The device's page shows a refusal | The game did not take the change. The refusal says why |
| One piece counts twice | On a button or switch, raise **Debounce**. On a counter, clean up the sensor's signal: shorter wire, shade from the sun |
| The rule was fine and now shows a problem | The device changed what it has, or another game is active |

## Next

- [Lights and LED strips](lights.md) for the other direction: what the field shows
- [What the field does by itself](../automation.md) for several steps, such as "after 3 seconds on the plate, flash and score"
