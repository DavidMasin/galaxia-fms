---
title: Milestone reports
description: What each milestone report of Galaxia FMS is about, and how far the plan of November 2026 is.
search:
  boost: 0.5
---

# Milestone reports

Galaxia FMS was built in steps called milestones, and most finished ones have a report: what works, how to try it, how it was
checked, and its known limits. They are for people who work on the code and want to know why a part is as it is.

> [!NOTE]
> A report says how things were on its date. Some limits in the older ones are long gone. For today, read
> [the architecture](../architecture.md) and the guide of the part.

| Report | Finished | What it is about |
|--------|----------|------------------|
| [1. Plan and fork setup](01-fork-setup.md) | 12 November 2026 | The approved plan, and a clean start from Team 254's Cheesy Arena |
| [2. Game engine](02-game-engine.md) | 12 November 2026 | Games as files: checking them, and working out the score from them |
| [3. Panels and displays](03-generated-panels-and-displays.md) | 13 November 2026 | Matches, scoring panels and every display run from the selected game file |
| [4. Events, API, logins and webhooks](04-events-api.md) | 21 November 2026 | How other programs read the field, and who may do what |
| [5. Field devices, bindings and lighting](05-devices.md) | 13 November 2026 | Sensors, buttons and lights join the field from the browser |
| [6. Device SDKs](06-sdks.md) | 13 November 2026 | Libraries for the ESP32, the Pico W and Python, with examples |
| [9, first part. The countdown](09-countdown.md) | 22 November 2026 | 3, 2, 1, GO at the same moment on every screen, and what was measured |
| [Exercise: the 2025 game](kickoff-2025.md) | 22 November 2026 | A game the FMS had never seen, made to run from its manual alone |
| [The team E-stop display](team-estop-display.md) | 1 December 2026 | A touch screen at each station with which a team stops its own robot |

## How far the plan is

[The plan](../PLAN.md#16-milestones) has twelve milestones. This table compares it with the code of release 1.6.1. Since
December 2026 the work has followed what the field needed and not the plan's order, so much of what was built since is in no
milestone; [What is new](../releases/index.md) has that.

| # | Milestone | State | What differs from the plan |
|---|-----------|-------|----------------------------|
| 1 | Plan and fork setup | Done | |
| 2 | Game engine | Done | |
| 3 | Generated panels and displays | Done, with gaps | Only games with two alliances of at most three robots can be played. One lock took the place of the planned command queue. The test that searches the code for words of a game was not made |
| 4 | Events and API | Done | |
| 5 | Device framework | Done | |
| 6 | SDKs and firmware | Done | |
| 7 | Practice modes | In part | [Practice](../practice.md), drivers, drills and [the queue](../practice-queue.md) are there. The scrimmage wizard is not. Unattended evenings are played by a developer's tool, `tools/rehearsal`, and not from a page |
| 8 | Diagnostics | In part | Connection reports, match logs and the network setups are there, the setups [in another form](../field-network.md) than planned |
| 9 | Media | In part | The countdown and [OBS](../obs-and-streaming.md) are there. Recording is done by [the camera programs](../cameras.md). Changing the look and the sounds from the settings page is not there |
| 10 | Integrations | In part | The Blue Alliance, Nexus and exports are there. The chance of winning is worked out in the package `predict`, which no page uses yet |
| 11 | Operations and polish | In part | [Setup programs and updates](../installing.md) and [backups](../backup.md) are there. Watching a UPS and a game editor with forms are not: a game is edited as text |
| 12 | Optional extras | In part | Streaming to YouTube goes through OBS. Uploading a match's film to YouTube is not there |
