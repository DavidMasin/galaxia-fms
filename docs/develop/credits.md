---
title: Credits and licences
description: What Galaxia FMS takes from Cheesy Arena by Team 254, what its licence allows, and the other software, fonts and sounds inside.
---

# Credits and licences

Galaxia FMS stands on other people's work. This page says whose, and what you may do with Galaxia. It is for everybody who wants
to use, change or pass on the code. It is a summary: the files it links to are what counts.

## Cheesy Arena, by Team 254

Galaxia FMS is a changed version of [Cheesy Arena](https://github.com/Team254/cheesy-arena), the field management system by
Team 254 and its contributors. The whole history of Cheesy Arena is in the history of this repository.

- **From Cheesy Arena:** match control, the connection to the driver stations, the network settings, schedules, playoffs and
    publishing to The Blue Alliance.
- **Made for Galaxia:** games from a file, field devices, practice, the event stream and the API, new displays, the field and
    driver station apps, the cameras and the phone app.

Galaxia FMS is not connected to or approved by Team 254 or *FIRST*.

## What you may do

Galaxia as a whole is under [Team 254's licence](https://github.com/Galaxia5987/galaxia-fms/blob/main/LICENSE), which is not a
usual open-source licence. In short:

| | |
|---|---|
| Use it for testing, scrimmages, off-season events and to try it out | Allowed |
| Change it for such use | Allowed |
| Pass on a changed version | Only with permission from Team 254 |
| Fork it on GitHub and send changes back to the original project | Allowed |

> [!IMPORTANT]
> Read the licence itself before you pass on Galaxia or build something on it. If you are not sure, ask Team 254.

**The parts for your own devices and robots are free to reuse.** The folders
[`sdk/`](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/LICENSE),
[`examples/`](https://github.com/Galaxia5987/galaxia-fms/blob/main/examples/LICENSE) and
[`field-devices/`](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/LICENSE) are under the MIT licence, so
they can go into any team's code.

## Fonts, icons, pictures and sounds

| What | By | Licence |
|------|----|---------|
| The font Rubik, in the programs and on this site | The Rubik Project Authors | [SIL Open Font License 1.1](https://github.com/Galaxia5987/galaxia-fms/blob/main/look/fonts/Rubik-OFL.txt) |
| The icons of Galaxia Field | [Lucide](https://lucide.dev), some from Feather | [ISC and MIT](https://github.com/Galaxia5987/galaxia-fms/blob/main/cmd/galaxia-field/ui/icons-LICENSE.txt) |
| The voice of the countdown | Made with Piper and its voice `en_US-ljspeech-high` | [Public domain](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/audio/LJSPEECH_MODEL_CARD.md) |
| The face finder that blurs films | YuNet, from the OpenCV Zoo | [MIT](https://github.com/Galaxia5987/galaxia-fms/blob/main/blur/yunet_LICENSE) |
| The drawing of the 3D field | [three.js](https://threejs.org) | [MIT](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/tracker/web/LICENSE-three.txt) |

## Libraries

- **In the Go programs:** the full list with versions is
    [`go.mod`](https://github.com/Galaxia5987/galaxia-fms/blob/main/go.mod). Among them are bbolt (the database), Mochi MQTT (the
    broker for the devices), expr (the expressions in game files), Gorilla WebSocket, goldmark (the handbook in the FMS),
    wireguard-go and gVisor (robot keys).
- **In the browser pages:** Bootstrap, jQuery, Chart.js, Handlebars, Moment.js, Popper, Tempus Dominus and a QR code generator.
    They lie in [`static/js/lib/`](https://github.com/Galaxia5987/galaxia-fms/tree/main/static/js/lib), with their notices where
    their makers put one.
- **In the phone app:** Expo and React Native; the list is
    [`app/package.json`](https://github.com/Galaxia5987/galaxia-fms/blob/main/app/package.json).
- **In the firmware of the ready-made devices:** the Arduino core for the ESP32 and eight libraries, some of them under the LGPL.
    [`NOTICE.md`](https://github.com/Galaxia5987/galaxia-fms/blob/main/NOTICE.md) has each with its version and licence, and says how
    to use a changed one.
- **This site:** [Material for MkDocs](https://squidfunk.github.io/mkdocs-material/).

## If you add something

Put the licence file beside what you add, and a line in `NOTICE.md`. Keep `LICENSE` and every Team 254 copyright header as they
are, and do not put those headers on new files.
