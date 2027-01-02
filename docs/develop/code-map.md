---
title: A map of the code
description: Where everything lives in the repository of Galaxia FMS, grouped by part, with a picture of the programs and packages.
---

# A map of the code

This page helps you find the file you need. It is for people who want to change Galaxia FMS and do not know the repository yet.
It names the folders, grouped by what it is for. For rules on how to write code here, read
[`AGENTS.md`](https://github.com/Galaxia5987/galaxia-fms/blob/main/AGENTS.md); for how a match runs,
[the architecture](../architecture.md).

Almost everything is written in Go. The pages are plain HTML, CSS and JavaScript without a build step. The phone app is
TypeScript, and the programs on boards are C++ and Python.

## The programs

Galaxia is several programs that talk to each other over the network. An arrow points from the program that asks to the one that
answers.

```mermaid
flowchart LR
  BROWSER[Browsers, displays] --> FMS
  PHONE[Phone app] --> FMS
  DEV[Field devices] --> FMS
  FDS[FIRST Driver Station] <--> FMS
  DS[galaxia-ds] --> FMS
  DS --> FIELD
  STREAM[galaxia-stream] --> CAM[galaxia-camera]
  STREAM --> FMS
  CAM --> FMS
  FMS[galaxia-fms] <--> FIELD[galaxia-field]
  FMS --> NET[Radio, switch]
  FIELD --> NET
```

`galaxia-fms` and `galaxia-field` run on the field computer. `galaxia-ds`, `galaxia-camera` and `galaxia-stream` run on the
driver station computer, and `galaxia-camera` also on every computer that has a camera.

`galaxia-fms` is built from the top folder. Each other program has a folder in `cmd/`:

| Folder | The program |
|--------|-------------|
| `main.go` | Galaxia FMS: the web server, and the commands `galaxia-fms game ...` and `galaxia-fms device ...` |
| `cmd/galaxia-field/` | Galaxia Field: switches the field between its modes |
| `cmd/galaxia-ds/` | Galaxia Driver Station |
| `cmd/galaxia-camera/`, `cmd/galaxia-stream/` | The cameras, and the live stream with OBS |
| `cmd/galaxia-join/`, `cmd/galaxia-guard/` | Brings a laptop to the robot; keeps other computers of the field out of this one |
| `cmd/galaxia-device-setup/` | Loads a board with the firmware of a ready-made device |
| `cmd/galaxia-setup/`, `cmd/galaxia-cameras-setup/`, `cmd/galaxia-sign/` | The setup programs, and signing a release |
| `cmd/galaxia-sc-setup/`, `cmd/galaxia-sc-agent/`, `cmd/galaxia-relay/` | A Raspberry Pi 5 as a robot controller, and reaching a robot from home |

## Inside Galaxia FMS

The arena in `field/` is the centre. It asks the game engine what the score is, and tells the rest what happened through the bus.

```mermaid
flowchart TB
  GAMES[games: game files] --> GAMEDEF[gamedef: reads and checks them]
  GAMEDEF --> SCORING[scoring: works out the score]
  SCORING --> FIELD[field: the arena]
  DEVICE[device: sensors, buttons, lights] <--> FIELD
  FIELD <--> MODEL[(model: database)]
  FIELD <--> WEB[web: pages and API]
  FIELD --> BUS((bus: events))
  BUS --> AUTOMATION[automation]
  BUS --> WEBHOOK[webhook]
```

| Folder | What lives there |
|--------|------------------|
| **The game** | |
| `gamedef/`, `rules/`, `scoring/` | The game engine: game files, expressions, the score |
| `games/` | The example games, which are built into the program |
| `gamecli/` | The commands `galaxia-fms game ...` |
| **The match** | |
| `field/` | The arena: stations, driver stations, the clock, the live score |
| `tournament/`, `playoff/`, `schedules/` | Schedules, rankings, brackets |
| `drills/` | The drills of driver practice |
| `predict/` | The chance of winning. No page uses it yet |
| `model/` | What is stored, in a BoltDB file |
| `bus/` | The events that the parts tell each other |
| **The field's electronics** | |
| `device/`, `devicecli/` | Field devices: who is connected, what they may do, safety; and the commands `galaxia-fms device ...` |
| `lighting/`, `automation/` | The lights, and what the field does by itself |
| `bench/` | Devices for robot code without a match |
| `network/`, `plc/` | The access point and the switch; the PLC |
| **The pages** | |
| `web/` | Every page's Go side, and the API |
| `templates/`, `static/` | The HTML of the pages; their JavaScript, CSS, pictures and sounds |
| `font/` | The fonts of the PDF reports |
| `websocket/` | Live messages to the browsers |
| `notices/`, `push/` | The bell, and telling a locked phone |
| `webhook/`, `partner/` | Telling other programs; The Blue Alliance, Nexus and others |
| `diag/`, `backup/`, `discovery/` | Connection reports, the backup file, and finding the FMS by name |

## The robot and its data

| Folder | What lives there |
|--------|------------------|
| `robotdata/`, `nt4/` | Reads the robot's values over NetworkTables and records every enable |
| `robotcheck/`, `battery/` | Says what is wrong with the robot; which battery to take |
| `robotlog/`, `logfile/` | Fetches the robot's own log files; opens a log file that somebody brings |
| `codejournal/` | Which code ran on the robot, and when |
| `mock-systemcore/` | The kit for the Raspberry Pi 5 as a robot controller |

## Cameras, stream and DogLog

| Folder | What lives there |
|--------|------------------|
| `camera/` | The camera program: live pictures, recordings, and the pages to watch them |
| `blur/` | What is made unrecognisable before a film leaves the computer |
| `stream/`, `obs/` | The live stream; talking to OBS |
| `load/` | Who may use the computer and its internet now: recording comes first |
| `doglog/`, `studiolink/` | Sending recordings to DogLog; opening them in DogLog Studio |

## The field's computers

| Folder | What lives there |
|--------|------------------|
| `fieldctl/` | What Galaxia Field does: radio, switch, addresses, field modes |
| `dsctl/` | What Galaxia Driver Station does: windows, stop panel |
| `join/`, `guard/` | What their two programs do |
| `update/`, `autostart/`, `desktop/` | Installing and updating, starting with Windows, the programs' own windows |
| `look/` | The colours and the font that the programs' pages share |
| `secrets/`, `disk/` | Where keys are kept; how much room a disk has |

## For boards, robots and phones

| Folder | What lives there |
|--------|------------------|
| `sdk/` | [The libraries](../sdk/index.md) for devices, and for robot code in `sdk/robot/` |
| `examples/` | Small projects that use them |
| `field-devices/` | Ready-made devices, the cameras' folder, the 3D field, and the robot that follows a person |
| `app/` | The phone app |

## Tools, tests and guides

| Folder | What lives there |
|--------|------------------|
| `tools/rehearsal/`, `tools/soak/` | Play an evening of matches, or a hard week, on the real program |
| `tools/pretend-field/`, `tools/pretend-robot/`, `tools/pretend-doglog/`, `tools/pretend-studio/` | Stand-ins for what you do not have on your desk |
| `tools/installer/`, `tools/winres/` | Build and test the setup programs; the icons in the `.exe` files |
| `tools/lineup/`, `tools/load-trial/`, `tools/viewer-try/`, `tools/try/` | Measure and try the cameras and recordings; a package to try unmerged work |
| `tools/audio/`, `tools/brand/` | Make the countdown's sounds; the logo and the icons |
| `tools/docs-site/` | Builds this site |
| `docs/` | The guides, which are this site's pages |
| `.github/workflows/` | What GitHub checks and builds |

Tests lie beside what they test, in files that end in `_test.go`.

## Where do I change ...?

| You want to change | Look in |
|--------------------|---------|
| A page of the FMS | `templates/<page>.html`, `static/js/<page>.js` and the file in `web/` with the same name |
| A colour or a size | `static/css/tokens.css` for the FMS, `look/` for the other programs |
| What a game scores | The game's `games/<id>/game.yaml`. [Never the code](one-rule.md) |
| What a device may say | `device/`, and [the devices reference](../devices.md) |
| A page's address | `web/web.go` and the `web/routes_*.go` files |

## Next

- [Build, run, test and send a change](index.md)
- [The one rule that matters most](one-rule.md)
- [How a match runs](../architecture.md)
