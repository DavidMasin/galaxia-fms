---
title: Command line
description: Every program of Galaxia FMS with its commands, options and their defaults.
---

<!-- Written by tools/docs-gen/command_line.py from what each program says. Change that script or the program,
not this page. -->

# Command line

Every program of Galaxia, its commands and its options. This page is for somebody who starts a program from a
terminal, a script or a shortcut. To run a field you need none of it: the setup programs make the icons.

Write an option with one dash or two, and its value after a space or an equals sign: `-port 8081`,
`--port=8081`. An option that is on or off needs the equals sign to turn it off: `-start-fms=false`.
`-help` shows a program's options; for a program with commands, write the command first. On Windows the names
end in `.exe`.

> [!NOTE]
> The defaults are those on Linux. On Windows the folders are others, and `-help` shows yours. The setup
> programs and the apps' windows are for Windows; on Linux and a Mac the programs are built from source.

## galaxia-fms

The field management system. Its pages are at `http://localhost:8080` once it runs.

### `galaxia-fms`

Runs the field.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-data` | string |  | Folder for the database, games, logs and backups, apart from the program's own files (default: the working folder, or the data folder of an installed Galaxia) |
| `-db` | string | `./event.db` | Path of the event database file |
| `-dev` | on or off | `off` | Bind driver station listeners to all IP addresses for development |
| `-forget-accounts` | on or off | `off` | Delete every account and the admin password, for when nobody can log in, and go on |
| `-no-window` | on or off | `off` | Do not open the app window on Windows |
| `-port` | int | `8080` | Port the web interface is served on |
| `-server-ip` | string | `10.0.100.5` | IP address the driver station listeners bind to (ignored with -dev) |
| `-simulate-access-point` | on or off | `off` | Use a pretend field access point inside the FMS, for the simulated field |

### `galaxia-fms game`

Works on game files and never starts the field. See [Games](../game-definition.md).

```text
Work with game definitions.

Usage:
  galaxia-fms game validate <path>...        Check game definitions. A path is a game.yaml, a game's
                                             directory, or a directory of games.
  galaxia-fms game test <path>...            Run each game's worked examples (tests.yaml).
  galaxia-fms game score [-json] <game> <state.yaml>
                                             Compute the score of a raw state written in the compact
                                             form used by tests.yaml. The file may hold "state",
                                             "params" and "playoff".
  galaxia-fms game schema                    Print the JSON Schema for game definitions.
```

### `galaxia-fms device`

Pretends to be a field device of a running FMS. See [Devices](../devices.md).

```text
Pretend to be a field device of a running Galaxia FMS.

Usage:
  galaxia-fms device sim --broker <host:port> --id <id> --token <token> --manifest <file.json>

The simulator connects to the FMS's MQTT broker as the device the manifest describes (docs/devices.md), then
reads commands, one per line:
  in <channel> <value>   Report an input: 0 or 1 (or true and false) for a digital input, a number for an analog
                         or encoder input, the running total of a counter (or +n to add n to it), any text for a
                         text input.
  hb on|off              Send heartbeats with the safety channels, or stop as a device that hangs would. They are
                         on from the start when the manifest has a safety channel.
  status                 Say whether the device is connected and approved, and what its inputs read.
  help                   Show the commands.
  quit                   Disconnect and exit; so does the end of the input.
Outputs and commands the FMS sends are printed as they arrive. A new device waits for approval on the Devices page.
```

## galaxia-field

Galaxia Field, the app of the field computer. Its page is at `http://localhost:8770`.

Runs the app.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-no-window` | on or off | `off` | Do not open the app window |
| `-port` | int | `8770` | The port the app and its API listen on |
| `-profile` | string |  | The field profile (default galaxia-field.yaml beside the app, or in the data folder of an installed one) |
| `-simulate` | on or off | `off` | Run against a pretend field, to try the app anywhere |
| `-simulate-fault` | string |  | With -simulate, what is wrong with the pretend field, to try the Field tab's advice: cable, adapter, address, other-network, switch-address, vlans, radio, second-app, other-vlan |
| `-with-fms` | on or off | `off` | Start Galaxia FMS too, once the field is seen to be in FMS mode |

## galaxia-ds

Galaxia Driver Station, the app of the driver station computer.

Runs the app.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-no-window` | on or off | `off` | Do not open the app window |
| `-port` | int | `8780` | The port the app's pages listen on |
| `-settings` | string | `<the program's folder>/galaxia-ds.yaml` | The app's settings |

## galaxia-camera

Sends, receives and records the field's cameras. See [Cameras](../cameras.md).

### `galaxia-camera start`

Sets the computer up as one of the field's and opens the camera page. On Windows a double click does the same.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-cameras` | string |  | the first time: "all" to use every camera without asking |
| `-hidden` | on or off | `off` | only start it, without opening the page |
| `-name` | string |  | the first time: what to call the cameras here, such as field-pc |
| `-page-port` | int | `8793` | port of the camera setup page |
| `-receive` | on or off | `off` | the first time: this computer receives the pictures |
| `-to` | string |  | the first time: address of the computer that receives, instead of finding it |

### `galaxia-camera run`

Does the work in this window. A Raspberry Pi runs this.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-cameras` | string |  | the first time: "all" to use every camera without asking |
| `-name` | string |  | the first time: what to call the cameras here, such as field-pc |
| `-page-port` | int | `8793` | port of the camera setup page |
| `-receive` | on or off | `off` | the first time: this computer receives the pictures |
| `-settings` | string | `<your user folder>/.config/galaxia-cameras` | folder for the settings |
| `-to` | string |  | the first time: address of the computer that receives, instead of finding it |

### `galaxia-camera card`

Makes a Raspberry Pi's SD card into a field camera's.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-drive` | string |  | the card's drive, such as E:\; found when there is only one |
| `-name` | string | `pi` | what to call the camera |
| `-protect` | on or off | `off` | write nothing but settings later, so that a pulled plug does no harm |
| `-wifi` | string |  | the Wi-Fi's name, without a cable |
| `-wifi-password` | string |  | the Wi-Fi's password |

### `galaxia-camera check`

Says what works on this computer and what does not.

### `galaxia-camera demo`

Runs a receiver with simulated cameras, to try things out.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-cameras` | int | `3` | how many simulated cameras, 1 to 16 |
| `-folder` | string |  | where the pictures go; a temporary folder when empty |
| `-port` | int | `8791` | the receiver's port |
| `-receive-options` | string |  | more options for the receiver, with spaces between |
| `-videos` | string |  | video files to show instead of test pictures, with commas between |

### `galaxia-camera receive`

Only receives and records.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-address` | string |  | listen only on this address of this computer, such as 127.0.0.1 |
| `-field-app` | string |  | the field app's address, to record practice by its timer (default: the FMS's computer) |
| `-fms` | string | `10.0.100.5:8080` | the FMS's address, to follow its matches; "" for no FMS |
| `-fms-token` | string |  | an API token of the FMS, when it wants logins |
| `-folder` | string | `field-cameras` | where the pictures go |
| `-keep-gb` | int | `100` | delete the oldest recordings above this many GB; 0 keeps all. What is chosen on the cameras page wins |
| `-phone-port` | int | `8796` | port for phones that are used as a camera; 0 for none |
| `-port` | int | `8791` | port to listen on |
| `-record-matches` | on or off | `on` | record every match of the FMS, practice by the field app's timer, and every enable of the robot unless that was turned off on the cameras page |
| `-recordings` | string |  | where recordings go (default: recordings in the folder) |
| `-tracker` | string | `<your user folder>/.config/galaxia-cameras/tracker` | folder for the program that follows robots and balls for the field in 3D |
| `-until-input-ends` | on or off | `off` | stop when the standard input is closed |
| `-viewers` | string |  | addresses of other computers that may look at the pictures, with commas between; without this only this computer may |

### `galaxia-camera send`

Only sends.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-camera` | string |  | which camera, by a part of its name (see list), or "all"; asks when there are several |
| `-name` | string |  | what to call this camera: small letters, digits and dashes |
| `-rate` | float | `30` | pictures a second in the live view, 1 to 30 |
| `-to` | string |  | address of the computer that receives, such as 10.0.100.20; several with commas between |

### `galaxia-camera list`

Lists the cameras of this computer.

### `galaxia-camera compare <before.jpg> <now.jpg>...`

Says whether a camera moved between two pictures.

### `galaxia-camera doglog check`

Compares the recordings here, the files in the storage and DogLog's list. See [DogLog](../doglog.md).

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-port` | int | `8791` | the port of the camera program on this computer |

### `galaxia-camera doglog repair`

The same, then shows what can be mended and asks before doing it.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-all` | on or off | `off` | also undo what somebody seems to have done in Studio, such as a run that was removed |
| `-port` | int | `8791` | the port of the camera program on this computer |
| `-yes` | on or off | `off` | mend everything that can be mended, without asking |

### `galaxia-camera doglog push`

Sends the recordings that were never sent, the newest first.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-days` | int |  | only recordings of the last days; 0 for all |
| `-port` | int | `8791` | the port of the camera program on this computer |
| `-stop` | on or off | `off` | send no more older recordings |

## galaxia-stream

Streams the field's cameras through OBS. See [Live stream](../live-stream.md).

Runs the program.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-settings` | string | `<your user folder>/.config/Galaxia stream/stream.json` | the file with the settings |

## galaxia-guard

Keeps other computers of the field out of the computer it runs on, as the field's list says. See [Computers](../computers.md).

### `galaxia-guard`

Without a command it puts itself on the computer, or says how things stand if it is there already.

### `galaxia-guard install`

Puts it on the computer.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-field` | string |  | The field app's address, when it is not 10.0.100.5:8770 |
| `-folder` | string | `/var/lib/galaxia-guard` | Where the guard keeps its key and the last list |

### `galaxia-guard confirm <code>`

Says that the field computer shows the same code.

### `galaxia-guard status`

Says how things stand.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-field` | string |  | The field app's address, when it is not 10.0.100.5:8770 |
| `-folder` | string | `/var/lib/galaxia-guard` | Where the guard keeps its key and the last list |

### `galaxia-guard remove`

Takes it off. The computer is then as open as before.

### `galaxia-guard run`

What the installed one does.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-field` | string |  | The field app's address, when it is not 10.0.100.5:8770 |
| `-folder` | string | `/var/lib/galaxia-guard` | Where the guard keeps its key and the last list |

## galaxia-join

Brings a laptop to the field's robot, for whoever writes the robot's code. See [A new computer to the robot](../joining.md).

### `galaxia-join`

Without a command it puts itself on the computer, or opens its page if it is there already.

### `galaxia-join add`

Puts it on the computer.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-field` | string |  | The field app's address, when it is not the usual one |
| `-folder` | string | `/var/lib/galaxia-join` | Where the program keeps its key |
| `-station` | string |  | The key of the driver station app on this computer |

### `galaxia-join remove`

Takes it off.

### `galaxia-join run`

What the installed one does.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-field` | string |  | The field app's address, when it is not the usual one |
| `-folder` | string | `/var/lib/galaxia-join` | Where the program keeps its key |
| `-station` | string |  | The key of the driver station app on this computer |

## galaxia-relay

Helps to drive the robot from home: it runs on the field computer and lets the robot reach Tailscale.

Runs the program.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-allow` | string | `.tailscale.com` | end of the server names the robot may reach |
| `-page` | string | `https://controlplane.tailscale.com/key?v=100` | page that shows Tailscale answers |

## galaxia-setup

The setup program of the field computer (`galaxia-field-setup.exe`) and of the driver station computer (`galaxia-ds-setup.exe`). It is for Windows. See [Installing](../installing.md).

### `galaxia-field-setup.exe, galaxia-ds-setup.exe`

Installs Galaxia. With no options it opens a window and asks.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-at-sign-in` | on or off | `on` | Start when somebody signs in to Windows |
| `-data` | string | `<your user folder>/galaxia/field-pc-data` | The folder for settings and data |
| `-from` | string |  | A folder to take settings and data along from |
| `-home` | string | `<your user folder>` | That user's folder, where older copies are looked for |
| `-open` | on or off | `on` | Start the program after installing |
| `-quiet` | on or off | `off` | Install without a window and without questions |
| `-root` | string | `<your user folder>/galaxia/field-pc` | The folder for the programs |
| `-start-fms` | on or off | `on` | Then start Galaxia FMS too, if the field is in FMS mode |
| `-user` | string |  | The Windows user it is for, as a security identifier |

### `galaxia-setup back [-quiet]`

On a computer with Galaxia installed: goes back to the version before.

### `galaxia-setup uninstall [-quiet]`

Takes Galaxia off the computer.

## galaxia-cameras-setup

The setup program of the cameras, `galaxia-cameras-setup.exe`. It is for Windows.

Installs the camera program.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-computer` | string |  | With -quiet: which computer this is, ds, field, other |
| `-quiet` | on or off | `off` | Install without a window and without questions |

## galaxia-device-setup

Puts the software of a field device on its board. See [Devices](../devices.md).

Opens its page in the browser.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-no-window` | on or off | `off` | do not open the page in a browser |
| `-port` | int | `8795` | the port of the page |

## galaxia-sc-setup

Makes the SD card of a pretend SystemCore, a Raspberry Pi that stands in for the robot's controller.

Asks for what is not given. Writing a card erases it.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-agent` | string |  | the voltage program built for the Pi, when this program does not carry it |
| `-canivore` | string |  | CTRE's canivore-usb .ipk to put on the card, instead of downloading the one for the OS build |
| `-card` | string |  | only set up a card the image is already written to: its boot drive, such as E: |
| `-disk` | string |  | the SD card to write: its disk number on Windows (as the program lists them), its device elsewhere, such as /dev/sdb |
| `-hat-oscillator` | int | `16000000` | the crystal on the CAN HAT in hertz |
| `-image` | string |  | a SystemCore image file (.img, or packed as .xz, .gz or .zip) to use instead of downloading one |
| `-no-canivore` | on or off | `off` | leave the CANivore driver off the card |
| `-no-flash` | on or off | `off` | only make the prepared image (beside the image), and do not write a card |
| `-no-hat` | on or off | `off` | there is no CAN HAT |
| `-os` | string |  | the SystemCore OS build: 2027.1.1 (the usual one) or 2027.0.0-beta17 |
| `-out` | string |  | only write the prepared image to this file, and do not write a card |
| `-team` | int |  | the team number |
| `-voltage` | string | `auto` | where the battery voltage comes from: auto, can, nt, fixed or off |

## galaxia-sc-agent

Runs on that Raspberry Pi, where the setup put it. It is started by the system and seldom by hand.

### `galaxia-sc-agent voltage`

Reports the battery's voltage.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-fixed` | float |  | the voltage to report when the source is fixed |
| `-probe` | duration |  | listen for this long, say what was found and stop, publishing nothing |
| `-rate` | float | `20` | how many times a second to publish |
| `-robot` | string | `127.0.0.1:5810` | the robot program's NetworkTables server |
| `-source` | string | `auto` | auto, can, nt, fixed or off |
| `-system` | string | `127.0.0.1:6810` | the SystemCore system server |
| `-topics` | string | `/Galaxia/BatteryVoltage` | robot program topics to read, in order of preference, separated by commas or spaces |

### `galaxia-sc-agent rsl`

Runs the robot signal light.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-enabled-file` | string | `/dev/mrccan/enabledro` | where the robot's enabled state is read |
| `-gpio` | string | `16` | the GPIO number of the pin the light is on, or off for no light |
| `-invert` | on or off | `off` | the light is on while the pin is low |
| `-test` | on or off | `off` | show the light's patterns once, whatever the robot does, and stop |

### `galaxia-sc-agent nt-dump`

Prints NetworkTables values, to look for a fault.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-prefix` | string | `/sys/` | print the topics that start with this |
| `-server` | string | `127.0.0.1:6810` | the NetworkTables server |
| `-wait` | duration | `1.5s` | how long to collect values |

## galaxia-sign

Signs a release, so that the Update button accepts it. Only for whoever publishes Galaxia.

Signs a release.

| Option | Value | Default | Meaning |
|---|---|---|---|
| `-keep-password` | on or off | `off` | Make the key with a password that Windows makes up and keeps, for whoever is signed in to Windows as you |
| `-key` | string | `<your user folder>/Galaxia signing/galaxia-signing-key.json` | The key's file |
| `-release` | string |  | The release to sign, such as v1.2.0; the newest one if left out |
