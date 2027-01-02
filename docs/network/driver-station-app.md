---
title: The driver station app
description: Set up Galaxia's app on the driver station computer, with its screens, stop buttons, checks and recordings.
---

# The driver station app

`galaxia-ds` runs on the computer that drives the robot, beside the FIRST Driver Station. It puts the windows in place, adds stop buttons, shows
whether everything is ready, and switches the field's mode. This page is for the drive team and whoever sets up that computer.

> [!NOTE]
> The stops and the checks were tried in simulation and on Windows test computers. Try both stop buttons with your own robot on blocks before you rely on them.

![The driver station app: what is not ready yet, the field's mode, the station and the stops](../images/network/driver-station-app.png)

> [!WARNING]
> **These stops are an extra, over the network.** Keep the Driver Station's own stop, the space bar, and the robot's main breaker within reach.

## Set it up

You need a Windows computer with the FIRST Driver Station, on a cable to the field.

1. Run `galaxia-ds-setup.exe` from the [latest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest). See [Installing](../installing.md).
2. Start **Galaxia Driver Station**. If Windows' firewall asks, allow it on private **and** public networks.
3. Wait until the field's mode shows at the top. The app finds Galaxia Field by itself. If it does not, type the field computer's address at **Field**: `10.0.100.5:8770`.
4. Choose the station you drive from.
5. Under **Screen**, click the screen to use. **Identify screens** shows each one's number.
6. Press **Arrange now**. The Driver Station goes to the bottom, the stops to the right edge, and Elastic over the rest. What is not running is started.

## Ready to drive?

The top of the page goes through everything between this computer and the robot, in order: network cable, address, field app, Driver Station, robot radio, robot
computer, robot code, and where the E-stop goes. **Do what the first wrong line says.** The ones behind it wait for it.

Some lines have a button:

| Button | What it does |
|---|---|
| **This is Blue 2** | The cable is in another station's port. The app, with its stops, moves to that station |
| **Get the address by itself** | In FMS mode the field gives the address. A fixed one is in the way, and is kept for later |
| **Put ... back** | Puts that fixed address back for normal mode |
| **Add an address for the robot** | In normal mode, adds a free address on the robot's network |
| **Reach the robot too** | Installs Galaxia Join, which [does that by itself](../joining.md) from then on |

The ones that change the network ask first, and are refused during a match.

## The stops

They stand along the right edge of the screen. Nothing covers them, and a press acts at once.

| When | E-STOP | A-STOP |
|---|---|---|
| FMS mode, linked to Galaxia | stops your station through the FMS, until the match is over and the button is released | stops your robot in autonomous |
| FMS mode, not linked yet | says **May stop nothing in a match: use the field's E-stop** | the same |
| **FMS mode, driver stations in control** | presses the space bar of the Driver Station on this computer: **only the robot this computer drives**. The FMS's own E-stops do nothing to a robot in this mode | off |
| Normal mode, or no FMS | presses that space bar too: **only the robot this computer drives** | off |

Galaxia Field links the stops to your station the first time the field is in FMS mode, and again when you change station.

After a press, the button says what became of the robot: **The robot is E-stopped**, **The robot is disabled**, **STILL ENABLED** with what to use instead (the space bar, or in a match the field's E-stop), or
that Galaxia does not know.

> [!IMPORTANT]
> **Outside a match the space bar is the first stop.** The Driver Station hears it from any window while the robot is enabled. **In a match with an FMS it does not**:
> then the field's stop buttons and this panel work
> ([WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html)
> says so; it was not tried with Galaxia).

If you always stop with the space bar, you can hide the stops in normal mode. They come back in FMS mode.

## Arranged for what you do

**Arrange for** follows what Galaxia says the field is used for, or stays on your choice:

| Arranged for | Above the Driver Station and the stops |
|---|---|
| **Match** | Elastic |
| **Driver practice** | the strip, and Elastic |
| **Programming** | the strip, the code editor that is open, and Elastic, Tuner X, AdvantageScope or another program |

**The strip** is one line along the top of the screen: the robot and its battery, the practice clock, the code that runs, the cameras, and how long this computer may
still reach the robot. **Mark this moment** puts a mark on the film. Press a part to open Galaxia's page about it.

The strip is a moment late. Look at the Driver Station before anybody goes near the robot.

## Recordings

**Recordings**, at the top, opens the films that [the cameras' program](../cameras.md) on this computer made. They stand by evening, the newest first. Search by driver,
team, code or time. Click one to open it. **Compare** on two shows them side by side, and **Keep** marks one that is never deleted by itself.

Keys: arrows to move, **O** opens, **C** compares, **S** keeps, **/** searches.

## Letting this computer change the field

Every computer on the field may watch. To switch the mode from this app, do one of these:

- Sign in to Galaxia on this computer with an account that may change the mode.
- On the field computer, open Galaxia Field's **Access** tab and allow this computer. It shows there after its first try.
- Set a field key on Galaxia Field's **Setup** tab, and type the same key here.

More on this: [Who may do what](../access.md).

The app's own page, `http://localhost:8780`, opens only on this computer.

## If it does not work

| What you see | Do |
|---|---|
| It does not find the field | Allow it in Windows' firewall on public networks too, or type `10.0.100.5:8770` |
| The stops say that they may stop nothing | The link to Galaxia is not there yet. Use the field's stop, and start no match. Is Galaxia open on the field computer, and the cable in? This computer does not have to be let in for its stops. More in [Help](../help/driver-station.md#the-stops-are-not-linked) |
| A space appears where you were typing | That was E-STOP. Its key goes to every window that listens |
| No strip and no stops | Windows' WebView2 is missing. Install it from Microsoft |
| The FIRST Driver Station is not found | Give its place under **Settings** |

Next: [Driver practice](../practice.md), [Running matches](../running-matches.md).
