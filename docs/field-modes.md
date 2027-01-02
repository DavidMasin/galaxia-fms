---
title: Galaxia Field and its modes
description: What Galaxia Field and the driver station app do, with a link to the page for each part.
---

# Field modes and the driver station app

Two programs look after the field around Galaxia FMS. **Galaxia Field** (`galaxia-field`) runs on the field computer. It switches the radio and the switch
between the field's modes, and says what is wrong. **The driver station app** (`galaxia-ds`) runs on the computer that drives the robot.

Each part has a page of its own. This page says which.

| You want to | Page |
|---|---|
| Understand the network | [The field's network](network/index.md) |
| Switch between practice and matches | [FMS mode and normal mode](network/modes.md) |
| Set up the switch | [Switches](network/switches.md) |
| Set up the radios | [Radios and their firmware](network/radios.md) |
| Give phones, devices and TVs a Wi-Fi | [Wi-Fi for devices, phones and screens](network/wifi.md) |
| Have the internet | [Internet for the field](network/internet.md) |
| See everything on the network | [The network map](network/network-map.md) |
| Know what is wrong | [Connections and health](network/connections-and-health.md) |
| Set up the computer that drives | [The driver station app](network/driver-station-app.md) |
| Reach the robot | [Reach the robot](network/reach-the-robot.md) |
| Connect a sensor or button | [Recipes](network/field-app-recipes.md) |
| Look at it all without equipment | [Try it without a field](network/try-without-a-field.md) |

The rest of this page keeps the names of the old, long guide, so that a link to one of its parts still leads somewhere.

### Windows of their own

On Windows, `galaxia-fms.exe`, `galaxia-field.exe` and `galaxia-ds.exe` are desktop programs: each opens its own
window with its own icon and title and no browser bar or tabs, and shows in the taskbar under its own name. The page
inside is drawn by WebView2, the Edge engine that Windows 10 and 11 already have (code in `desktop/`). The pages are
still served as before, so tablets, phones, the audience display and other computers open them in a browser.

- **Closing the window closes the program.** It asks first, since the driver station apps, phones and tablets lose
  it (and says so when a match or a mode change is running). When the field app stops Galaxia FMS it closes it
  without asking.
- **Starting a program again** brings its open window to the front instead of starting a second one.
- **Galaxia FMS** no longer leaves a console window open when it is started by a double-click, by the field app or by
  `start-simulation.bat`; its log goes to `galaxia-fms.log` beside the database. Started from a Command Prompt it
  logs there as before, and `galaxia-fms game ...` works as always. `-no-window` starts it without a window.
- Without WebView2 (rare: very old Windows 10), the field and driver station apps fall back to Edge or Chrome in app
  mode as before, and Galaxia FMS opens no window.
- The icons, names and versions in the .exe files come from `rsrc_windows_amd64.syso` files that
  `tools/winres` writes (`cd tools/winres && go run .`); the release workflow runs it so the version is current.
  The icons themselves are drawn by `tools/brand/make_logos.py`.

## Building them

```bash
go build -ldflags -H=windowsgui -o galaxia-field.exe ./cmd/galaxia-field
go build -ldflags -H=windowsgui -o galaxia-ds.exe ./cmd/galaxia-ds
```

`-H=windowsgui` keeps a console window from opening. Each writes a log beside itself (`galaxia-field.log`,
`galaxia-ds.log`; the simulated field its own, `galaxia-field-simulated.log`). A release's Windows bundle has both.

Put `galaxia-field.exe` in the same folder as `galaxia-fms.exe` on the FMS computer. `galaxia-ds.exe` can live
anywhere on the driver station computer.

Start `galaxia-field.exe` only on the FMS computer, also when its folder is shared. Opened over the network from another
computer, it would be a second field app for the same field, so it asks first; answer No.

## The modes

**FMS mode** is for matches: each station has its own network, and the field radio takes six teams. **Normal mode** is for practice: one robot, as at home. What
each one does to the radio, the switch and Galaxia: [FMS mode and normal mode](network/modes.md).

### FMS mode with the driver stations in control

The same network as in FMS mode, and each Driver Station enables its own robot. **The FMS's E-stops and A-stops do nothing in this mode**: stop at the Driver Station. See [the three modes](network/modes.md#fms-mode-with-the-driver-stations-in-control).

## When something is wrong

Galaxia Field says what is wrong, and what to do first: [Connections and health](network/connections-and-health.md#what-is-wrong-now).

## Switching

Hold the mode's button for a second: [Switch the mode](network/modes.md#switch-the-mode).

### Ports that are not the field's

Galaxia Field leaves ports outside its list as they are, and **Ports it may not change** protects more: [Switches](network/switches.md).

### Checks before a change

**What changes?** shows every step first: [Switch the mode](network/modes.md#switch-the-mode).

### When a change is refused

Nothing was changed, and the reason stands there: [When a change is refused](network/modes.md#when-a-change-is-refused).

### When a change fails

It says which step failed, and **Put it back to** returns to the mode before: [When a change fails](network/modes.md#when-a-change-fails).

### The setup guide

**Setup guide**, on the **Setup** tab, goes through the equipment the first time. See [A new field](new-field.md).

### Radio firmware files

One file for each mode, in the folder `firmware`: [The two firmware files](network/radios.md#the-two-firmware-files).

### The robot's radio (the Radio tab)

The team number, the key, and programming a robot's radio: [The robot's radio](network/radios.md#the-robots-radio).

### The switch: HP ProCurve 1700-24

[HP ProCurve 1700](network/procurve-1700.md).

### The switch: HP ProCurve with a command line

[HP ProCurve with a command line](network/procurve-command-line.md).

## Field automation

The **Automation** tab connects sensors and buttons: [Recipes for sensors and buttons](network/field-app-recipes.md).

## The driver station app

[The driver station app](network/driver-station-app.md) has the whole guide.

### Arranged for what the field is used for

Where the windows go for a match, practice and programming: [The driver station app](network/driver-station-app.md#arranged-for-what-you-do).

### The stops

E-STOP and A-STOP on the screen, and when they do nothing: [The driver station app](network/driver-station-app.md#the-stops).

### Recordings

The films of this computer's cameras: [The driver station app](network/driver-station-app.md#recordings).

### Who may use the app's page

Only this computer: [The driver station app](network/driver-station-app.md#letting-this-computer-change-the-field).

### Letting this computer change the field

Letting this computer change the field: [The driver station app](network/driver-station-app.md#letting-this-computer-change-the-field).

### Ready to drive?

What is checked, in order, before the robot can move: [The driver station app](network/driver-station-app.md#ready-to-drive).

### Live health beside the stops

Under the stop buttons the app shows its station's links, every second. In FMS mode they come from Galaxia: the team, the Driver Station, the radio and robot links, the
battery, trip time, lost packets and any stop. In normal mode it shows whether a robot is linked to the field radio.

## Practice timer

**Timer** in the field app (and **Practice timer** in the driver station app) opens a match timer for practice in
normal mode, when Galaxia is not running matches: pick a game (the built-in ones, or any in the `games` folder
beside the app), and Start, Pause and Reset. The phases count down with their colours and Galaxia's sounds (from
`static/audio` beside the app; a beep without it). Every screen that opens it shows the same timer, so a phone, the
driver station and a TV agree; starting and stopping it from another computer takes the same as changing the mode
(see [access.md](access.md)). It does not
enable robots: the Driver Station does. Where the [field cameras](https://github.com/Galaxia5987/galaxia-fms/tree/main/field-devices/camera) run, they record each run of
the timer.

## Wireless field devices

They need a Wi-Fi of their own, with a password that you choose: [Wi-Fi for devices, phones and screens](network/wifi.md).

### Screens on the Wi-Fi: the audience display on a TV

Any screen with a browser: [Screens](network/wifi.md#screens-the-audience-display-on-a-tv).

### Internet for the field

Through the Wi-Fi router, and apart from the robots: [Internet for the field](network/internet.md).

#### The guide

The list that does it step by step: [Steps](network/internet.md#steps).

## Connections

[What is connected now](network/connections-and-health.md#what-is-connected-now).

## Health over the event

[How it went](network/connections-and-health.md#how-it-went).

## Network map and access

[The network map](network/network-map.md), and [what a port or a device may do](network/network-map.md#say-what-a-port-or-a-device-may-do).

### The shared folder

[The shared folder](network/network-map.md#the-shared-folder).

### Reach the robot

[Reach the robot from the field computer](network/reach-the-robot.md#reach-the-robot).

### Who can reach the robot

In normal mode every device on the field's network can, unless the robot's own list is on: [Who can reach the robot](network/reach-the-robot.md#who-can-reach-the-robot).

## A mock SystemCore as the robot

A Raspberry Pi 5 with the FIRST SystemCore image stands in for a SystemCore in every mode once it has the kit in
[mock-systemcore/](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md): it answers at 10.TE.AM.2 behind the robot radio and reports a
battery voltage through its Driver Station, so the field, the FMS and both apps need no setting for it. When a
linked robot's Driver Station reports 0 V, Galaxia reads the voltage from the robot itself (`/sys/battery` on port
6810), which covers a mock SystemCore whose Driver Station link does not pass it on.

## Trying it without the field

[Try it without a field](network/try-without-a-field.md).

## Ports

[Ports and the firewall](network/ports.md).
