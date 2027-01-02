---
title: Field devices
description: How sensors, buttons, lights and displays join Galaxia FMS, get a job and take part in a match.
---

# Field devices

A field device is a small board, a Raspberry Pi, a phone or a program that tells the FMS something (a ball went in, a
button was pressed) or shows something (a light, a clock). This section is for whoever adds devices to a field and looks
after them. No programming is needed for the ready-made ones.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real board yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## How a device joins

```mermaid
flowchart TD
  A["The device connects and says what it has:<br>one counter, one light"] --> B["<b>You let it in</b><br>Setup → Field electronics"]
  B --> C["<b>You give each part a job</b><br>count balls for red, follow the match"]
  C --> D["<b>You try it once</b><br>the page ticks it off"]
  D --> E["The match uses it"]
  C -. "finer rules" .-> F["Setup → Bindings"]
  C -. "how lights look" .-> G["Setup → Lighting"]
  C -. "several things in a row" .-> H["Setup → Automation"]
```

- **Nothing is let in by itself.** Until you do it, what a new device sends counts for nothing.
- **A device does not know the game.** It says "my counter is at 12". You say on a page what that means. The same board works
  for next year's game.
- **The FMS knows each device again.** It comes back by itself after a restart or a lost connection.

## The pages in the FMS

| Page | What it is for |
|------|----------------|
| **Setup → Field electronics** | Start here. Adds a device step by step, says in plain words how each one is doing, and checks the whole field |
| **Setup → Devices** | Every value a device sends and every output, live. Tokens for your own programs |
| **Setup → Bindings** | The exact rules behind the jobs: what an input changes, what an output shows |
| **Setup → Lighting** | How LED strips and lamps look at each moment of the match |
| **Setup → Automation** | Things that happen by themselves, moving parts, and checks before a match |
| **Run → Field control** | For a tablet beside the field: move parts by hand, stop them, signal that the field is safe |

If your field has accounts, these need an admin or a technician ([accounts](../accounts.md)).

## What do you want to do?

| I want to | Page |
|-----------|------|
| See it work now, with nothing on the table | [Try it without hardware](without-hardware.md) |
| Build and program one sensor from start to end | [Add your first sensor](../tutorial-first-sensor.md) |
| Build a device without programming | [Ready-made devices](ready-made.md) and [the list of all of them](ready-made-list.md) |
| Let a device in and give it a job | [Add a device](add-a-device.md) |
| Let a sensor change the score in a special way | [Score from a sensor](score-from-a-sensor.md) |
| Make lights follow the match | [Lights and LED strips](lights.md) |
| Add a stop button | [Stop buttons](stop-buttons.md) |
| Make something happen by itself, or move something | [What the field does by itself](../automation.md) |
| Use a Raspberry Pi | [A Raspberry Pi as a device](raspberry-pi.md) |
| Find out what is wrong, replace a board, check the field | [Look after the devices](look-after.md) |
| Write a program for a device | [The libraries](../sdk/index.md) and [the reference](../devices.md) |
| Choose a board, power it and wire it | [Build your field's electronics](../electronics/index.md) |

> [!WARNING]
> A device is never the only way to stop a robot. Keep the Driver Station's own stop and the robot's main breaker within
> reach. [Stop buttons](stop-buttons.md) says what a stop on the field can and cannot do.
