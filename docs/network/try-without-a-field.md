---
title: Try it without a field
description: Run Galaxia Field, the FMS and the driver station app on one computer against a pretend radio, switch and robots.
---

# Try it without a field

Every program runs on one ordinary computer against a pretend field. Use it to learn the screens, to train helpers, or to see what a fault looks like. Nothing on a network is
changed.

## Everything at once, on Windows

1. Download the Windows zip from the [latest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest) and unpack it.
2. In its folder, double-click `start-simulation.bat`.
3. Windows asks once for administrator rights, to add the address `10.0.100.5` to this computer. Driver Stations look for an FMS there and nowhere else.
4. Three windows open: Galaxia (`http://localhost:8080`), Galaxia Field and the driver station app.

`start-simulation.bat no-address` leaves the address out.

> [!CAUTION]
> Take the address off before this computer joins a real field, where the field computer has it: restart Windows, or run
> `simulation-address.ps1 -Remove` in PowerShell.

## One program

```bash
galaxia-fms -dev -db simulation.db
galaxia-field -simulate
galaxia-ds
```

In PowerShell write `.\` in front of each, as in `.\galaxia-field.exe -simulate`.

- The pretend radio takes a few seconds to change its firmware, and the pretend switch answers like a ProCurve.
- It has settings of its own (`galaxia-field-simulated.yaml`), so yours stay as they are.
- Driver station apps on other computers ignore a pretend field.
- Galaxia Field talks to a pretend Galaxia of its own. So the robots on its screen are pretend, and yours shows on **Match play** at `http://localhost:8080`.

## See a fault

```bash
galaxia-field -simulate -simulate-fault radio
```

| Word | The fault |
|---|---|
| `cable` | the field's cable is out |
| `adapter` | another network adapter is chosen |
| `address` | this computer has no field address |
| `other-network` | the cable goes to another network |
| `switch-address` | the switch has another address |
| `vlans` | the switch is set for another mode |
| `radio` | the field radio does not answer as it should |
| `second-app` | a second Galaxia Field is on the network |
| `other-vlan` | two ports are in a VLAN that somebody set by hand |

The buttons on the **Field** tab put the pretend field right.

## A match with cameras

Put `galaxia-camera.exe` and `ffmpeg.exe` into the same folder before you start `start-simulation.bat`. Three pretend cameras then run, with their page at `http://localhost:8791`.

1. On **Match play** press **Load test match** and bypass the stations.
2. Press **Start match**.
3. After the match, open **Run → Cameras** to see its recording.

Do not do this on a computer where the real camera program runs: both need the same port.

## If it does not work

| What you see | Do |
|---|---|
| The DS box on Match play stays grey | This computer has no `10.0.100.5`. Run `start-simulation.bat` without `no-address` |
| Radio and robot stay red or grey | Right: there is no robot. Bypass the station |
| It asks whether to close the running Galaxia Field | The real one is open. Only one runs at a time |
| Windows says that it protected your PC | See [Installing](../installing.md) |

Next: [FMS mode and normal mode](modes.md).
