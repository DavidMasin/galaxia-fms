---
title: Linux, a Mac, and building from source
description: How to run Galaxia FMS on Linux or macOS, build it from its source, choose its options, and run a second copy for testing.
---

# Linux, a Mac, and building from source

This page is for somebody who wants to run Galaxia FMS on Linux or a Mac, or to build it. For the two computers of a real field use Windows and
the [setup programs](../installing.md).

> [!NOTE]
> The steps for Linux and for building were done on Linux with version 1.6.1. The ones for a Mac have not been tried on one. Tell us how it
> went: <https://github.com/Galaxia5987/galaxia-fms/issues>

## What runs where

| Program | Windows | Linux and Mac |
|---|---|---|
| Galaxia FMS: matches, displays, devices, practice | Yes, in a window of its own | Yes, in a browser |
| Galaxia Field: the radio, the switch and the field's modes | Yes | Built from source, it opens, and its simulated field works. It does not set the computer's address or the firewall there |
| Galaxia Driver Station | Yes | No: it arranges Windows programs |
| Setup programs and the Update button | Yes | No |
| Galaxia Join, for a laptop that should reach the robot | Yes | Yes: [A new laptop to the robot](../joining.md) |

## Run a release

1. Open [the newest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest) and download the file for your computer:

    | Computer | File |
    |---|---|
    | Linux, Intel or AMD | `galaxia-fms.<version>.linux.x64.zip` |
    | Mac with an Apple chip (M1 or newer) | `galaxia-fms.<version>.macos.arm64.zip` |
    | Mac with an Intel chip | `galaxia-fms.<version>.macos.x64.zip` |

2. Unpack it, open a terminal in the folder `galaxia-fms`, and start it:

    ```
    ./galaxia-fms -dev
    ```

    On a Mac, macOS may refuse to open it, as it is not signed for Apple. Allow it in **System Settings**, **Privacy & Security**, and start
    it again.

    You should see "Serving HTTP and HTTPS requests on port 8080".

3. Open <http://localhost:8080> in a browser.
4. To stop it, press Ctrl+C in the terminal.

The event is in `event.db` in that folder. Start it from the same folder the next time: it needs the folders `templates` and `static` beside it.

**A newer version:** stop it, unpack the new zip into a folder of its own, and copy `event.db` there, and the folders `games`, `journal` and
`db` if you want your own games and the records too.

## Build it from source

You need [Git](https://git-scm.com/) and [Go](https://go.dev/dl/) 1.26.7 or newer.

```
git clone https://github.com/Galaxia5987/galaxia-fms.git
cd galaxia-fms
go build
./galaxia-fms -dev
```

The first build takes some minutes, as it downloads what it needs. On Windows the program is `galaxia-fms.exe`, and opens a window of its own.

The other programs are built the same way, such as Galaxia Field with a pretended field:

```
go build ./cmd/galaxia-field
./galaxia-field -simulate
```

It is then at <http://localhost:8770>. For Windows, `go build -ldflags -H=windowsgui ./cmd/galaxia-field` leaves the black window away.

How the code is laid out and how to send a change is in [For developers](../develop/index.md).

## Options

Galaxia FMS takes these when it starts. An installed one on Windows needs none.

| Option | Without it | What it is for |
|---|---|---|
| `-dev` | off | Runs without the field's network: driver stations may connect on every address of this computer |
| `-server-ip` | `10.0.100.5` | The address driver stations connect to. `-dev` ignores it |
| `-port` | `8080` | The port of its pages |
| `-db` | `./event.db` | The file with the event |
| `-data` | the folder it is started in | The folder for the event, games, logs and backups, apart from the program |
| `-no-window` | off | On Windows: no window of its own, only the pages |
| `-simulate-access-point` | off | A pretended field radio inside the FMS |
| `-forget-accounts` | off | Deletes every account and the admin password, and goes on. For when nobody can sign in ([Accounts](../accounts.md)) |

`./galaxia-fms -h` lists them. Games can be checked from a terminal, without starting the field:

```
./galaxia-fms game validate games
./galaxia-fms game test games
```

## On a real field's network

Driver stations look for the FMS at 10.0.100.5. That address is fixed in the Driver Station software. So the computer needs exactly that address on the
adapter that goes to the field, set by hand on Linux and Mac. Then start Galaxia FMS without `-dev`.

Galaxia Field cannot do its part there, so the switch and the radio are set up as [The field network](../field-network.md) says.

## A second copy, for testing

Two copies can run side by side when each has an address, a port and an event of its own. On Linux:

```
./galaxia-fms -server-ip 127.0.0.1 -db first.db
./galaxia-fms -server-ip 127.0.0.2 -db second.db -port 8090
```

Neither may be started with `-dev`, which takes the driver stations' ports on every address. A Mac has only 127.0.0.1 until you add the other:
`sudo ifconfig lo0 alias 127.0.0.2`.

The second copy says that it could not open port 1883. Its pages work, but its field devices do not. To give it ports of its own, open
**Setup → Settings**, **Field Devices**, in the second copy, and start it again.

## If it does not work

| What it says | What to do |
|---|---|
| "This computer does not have the address 10.0.100.5 at the moment" | Start it with `-dev`, or give the adapter that address and check that its cable is in and the switch is on |
| "bind: address already in use" | Another Galaxia FMS runs. Close it, or see [a second copy](#a-second-copy-for-testing) |
| "Error during startup: timeout" | Another Galaxia FMS has the same event file open. Close it, or give this one another `-db` |
| "the database is damaged" | See [When the database is damaged](../backup.md#when-the-database-is-damaged) |
| "permission denied" when you start it | `chmod +x galaxia-fms` |
| Pages without colours, or an error about `templates` | Start it from its own folder |

Next: [Setting up a new field](../new-field.md), or [Something is wrong](../help/index.md).
