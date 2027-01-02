---
title: Lights and LED strips
description: Make LED strips and lamps follow the match in Galaxia FMS, choose their patterns and test them on the field.
---

# Lights and LED strips

How to make LED strips, stack lights and lamps follow the match: countdown, each period, safe to enter, stops. It is for whoever
decides how the field looks. Nothing is programmed: you choose a look for each
moment, which is a state of the match such as autonomous, the end game or an E-stop.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real board yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> A long LED strip can draw many amps. Give it a supply and a fuse that fit, and never power a strip of more than a few LEDs
> from the board. [Build your field's electronics](../electronics/index.md) says how. Blinking light can hurt people with
> photosensitive epilepsy: keep blinking slow and short.

## The quick way

1. [Add the device](add-a-device.md) and give its light the job **Field lights**.
2. Choose whose light it is: **Red**, **Blue**, or **None** for the whole field. Press **Use this**.

That is enough. The light now has a look for every moment:

| Moment | A new light shows |
|--------|-------------------|
| Waiting for a match | White |
| Countdown | Off, with a white flash on each beat and green for a second at the start |
| Each period of the match | The colour of its alliance |
| Field reset (safe to enter) | Green |
| Volunteers called | Purple |
| A device fault | Blinking orange |
| An emergency stop | Blinking red |

A plain lamp has no colours: it is on, off or blinking at these moments.

## Change a look

1. Open **Setup → Lighting**. **Fixtures** are your lights. **Scenes** is a table with the moments down the side and your lights
    across the top.
    ![The Lighting page with one LED strip and its look at each moment](../images/devices/lighting.png)
2. Press a cell, such as **Teleop** under your strip.
3. Choose a **Pattern** and a **Colour**. The strip at the top shows at once what it will look like.
    ![The window for one look: pattern, colour, brightness, and a condition](../images/devices/lighting-look.png)
4. Press **Save**. If that moment applies now, the light changes.

**The highest moment wins.** The table is in order of importance: an E-stop shows over everything. An empty cell lets the next
moment below it through, shown faded.

| Pattern | Good for |
|---------|----------|
| **Solid**, **Off** | Most of the time |
| **Blink** | Something that needs a look now |
| **Pulse** | Waiting |
| **Chase**, **Rainbow** | Celebration |
| **Progress** | A bar. Fill it with "Time left in the phase", or with any number from 0 to 1 of the match |

The colour **Alliance** is that of the light's own alliance, and **Winner** that of the alliance that won the last posted match.
Under **Only while** you can write a condition, such as `own.score > opp.score`.

## One strip in several parts

Press the pencil on a fixture and add **Segments**: a first LED and a number of LEDs, each with its own alliance if you like.
Every segment gets its own column. So one strip along the field can be red on one half and blue on the other.

In the same window you set the **brightness limit**, which also limits the current, and tick **Reversed** if the strip is mounted the other way round.

## Try it

- **Preview** shows on the page what each light would do at a moment. The field does not change.
- **Test on the field** shows the chosen moment on the real lights for 10 seconds.
- **Identify** blinks one light white for 3 seconds, to find it.

## Lamps that show one thing

For "a lamp that is on while the red beam is broken", or "a buzzer for half a second when a score is posted", use another job when
you add the device: **On while something is true** or **Horn, or a short signal**. Or make it by hand with **Add output binding** on
**Setup → Bindings** ([the reference](../devices.md#output-bindings)). A light is driven by a binding or by the Lighting page, never
by both.

## If it does not work

| You see | Do |
|---------|----|
| The light stays dark | Is the device connected? Press **Identify**. If that shows, a look is missing or **Off** |
| The light says "Not driven" | Something else has it: a binding or a hand test. Take it away there |
| The wrong number of LEDs lights up | The number of LEDs is set in the device, not here. Load it again with the right number |
| The far end of the strip turns yellow or flickers | Too little voltage reaches it: feed 5 V and ground again along the strip |
| Everything is off, and a page says outputs are switched off | Somebody pressed **Switch every output off** on **Run → Field control**. Lift it there |

## Next

- [What the field does by itself](../automation.md): flash when an alliance scores, warn in the last seconds
- [Every pattern and moment, exactly](../devices.md#the-lighting-page)
