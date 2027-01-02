---
title: What Galaxia FMS is
description: The programs of Galaxia FMS, what each one is for, and which computer runs which.
---

# What Galaxia FMS is

This page is for somebody who has never seen Galaxia. It says what the programs are, which computer runs which, and the few words
you need for the rest of the site.

An FMS, a field management system, is the program that runs a field. It connects to the robots' driver stations, starts and ends
each match for all of them at once, and keeps the score. Galaxia FMS does that for a practice field. Around it are programs for the
field's network, the driver station, the cameras and the phone.

## Which computer runs what

```mermaid
flowchart TB
  subgraph field["Field computer"]
    FMS["Galaxia FMS<br>matches, scores, devices"]
    GF["Galaxia Field<br>radio, switch, modes"]
  end
  NET(["Switch, radio, Wi-Fi"])
  subgraph ds["Driver station computer"]
    DS["Driver Station by FIRST"]
    GDS["Galaxia Driver Station<br>stops, screen layout"]
    CAM["Cameras and stream"]
  end
  OTHER["Robot<br>Phones<br>Tablets<br>TVs<br>Field devices"]
  field --- NET
  NET --- ds
  NET --- OTHER
```

Two computers are the usual setup, because people write code and drive on one while the field runs on the other. Galaxia FMS by itself
runs on [one computer](try-it.md).

## The programs

| Program | Runs on | What it is for |
|---|---|---|
| **Galaxia FMS** (`galaxia-fms`) | The field computer | Matches, practice, scores, displays, field devices, accounts. Everybody else opens its pages in a browser |
| **Galaxia Field** (`galaxia-field`) | The field computer | Switches the field between its [modes](#a-few-words): the radio, the switch and the computer's address. Shows what is wrong on the network |
| **Galaxia Driver Station** (`galaxia-ds`) | The driver station computer | Sits beside the Driver Station by *FIRST* and does not replace it. Has **E-STOP** and **A-STOP**, arranges the windows, opens the recordings |
| **The cameras** (`galaxia-camera`) | Both computers, or a Raspberry Pi | Show the field live and record it |
| **The livestream** (`galaxia-stream`) | The driver station computer | Makes a stream out of the cameras, with OBS Studio |
| **The phone app** | iPhone, iPad, Android | Scoring, refereeing, practice, the field's state and a second stop |

These help once, or now and then:

| Program | What it is for |
|---|---|
| `galaxia-field-setup.exe`, `galaxia-ds-setup.exe`, `galaxia-cameras-setup.exe` | Install all of the above on Windows: [Installing](../installing.md) |
| Galaxia Device Setup | Puts ready-made software on an ESP32 board: [Devices](../devices.md) |
| Galaxia Join | Lets a programmer's laptop reach the robot after one yes: [A new computer to the robot](../joining.md) |
| Galaxia Guard | Chooses which computers may open another one: [Which computers can open which](../computers.md) |
| `galaxia-sc-setup.exe` | Makes a robot controller for practice out of a Raspberry Pi 5: [the kit](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md) |

## A few words

- **FMS mode**: Galaxia runs the match and enables the robots, up to six.
- **Normal mode**: one robot, enabled from its own Driver Station, as at home. Galaxia then neither enables nor stops it.
- **Driver Station**: the program by *FIRST*. **Galaxia Driver Station** is ours, and runs beside it.
- **E-stop**: stops a robot for the rest of the match. **A-stop**: stops it for the autonomous part only.
- **Game definition**: the file that says what a game is. Nothing about a game is fixed in the programs.
- **Field device**: a button, sensor, counter, light or screen that belongs to the field and not to a robot.

More words are in the [glossary](../help/glossary.md).

## What it is usually used for

1. **Programming.** The team works on its robot in normal mode, with the field's sensors, recordings and live values.
   See [Robot and programming](../robot/index.md).
2. **Driver practice.** One press starts a whole match, a part of it or a drill. See [Driver practice](../practice.md).
3. **Matches with other teams.** With a queue or a full schedule, referees and rankings. See
   [Running matches](../running-matches.md).

On its first page, Galaxia FMS asks which of these your field is used for most, and shows that first. Everything else stays in the menu.

## Next

- [Try it in ten minutes on one computer](try-it.md)
- [What you need](what-you-need.md) for a real field
- [How a field evening goes](field-evening.md), on one page
- [Where everything is](site-map.md), a map of this site
