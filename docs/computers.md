---
title: Which computers can open which
description: Choose which computers on the field may open another one, with galaxia-guard and its firewall rules.
---

# Which computers can open which

By default every computer on the field network can reach every other one. `galaxia-guard` lets you choose, for one
computer, which others may: nobody, or only the ones you tick. It is off until you set it up on that computer and
choose a rule. This page is for whoever looks after the field's computers.

> [!NOTE]
> Tried on test computers with Windows and Linux. Not tried on a real field yet.

## Setting it up

1. On the computer you want to protect, open **Galaxia Guard** in the Start menu: both setup programs bring it, and it
   does nothing until you open it. On a computer without Galaxia, copy `galaxia-guard.exe` there and double-click it.
   Windows asks for an administrator. It shows a code.
2. On the field computer, open Galaxia Field, **Network**, and click that computer on the map. Under **Who can open
   this computer**, press **Let it in** if the code there is the same.
3. Back at the protected computer, answer **Yes** if the codes were the same (double-click the program again if you
   closed it). Until then it follows nobody.
4. On the field computer, choose **No other computer** or **Only the ones I tick**, and press **Save**. Within about ten
   seconds it says **Holds**.

On a Raspberry Pi or another Linux computer: `sudo ./galaxia-guard install`, and in step 3 `sudo galaxia-guard confirm`
with the code the field computer shows. It needs `nftables`.

To undo it, choose **Every computer, as today**. To take the guard off, double-click `galaxia-guard.exe` again on that
computer, or press **Stop guarding it** on the field computer. Each of these removes all its firewall rules.

## Can this one open that one now?

At the bottom of the same panel, choose a computer and press **Try it now**. If that computer has a guard, it really tries,
from there, and the answer comes in words: it got through, or it was kept out, and whether that is what you chose. A
computer without a guard cannot be asked, so the answer is worked out from the rules and says **Not tried**. A rule you
changed has to be saved first.

A try is a connection to a few usual ports: shared folders, remote desktop, SSH, web pages, VNC and the guard's own.

## Who may look at the cameras

By itself, only the computer that collects the cameras' pictures (the driver station PC) shows them. To let others look, put
the guard on that computer, click it on the map, and tick them under **Who may look at the cameras**. Tick **This field
computer** for the pictures in the phone app. They see the live pictures and no recordings, and can change nothing.
Somebody you take off the list stops seeing within about ten seconds, but only while the field app runs: when it is off,
the last list stays.

The list is by address, so somebody who takes a viewer's address sees the pictures. A viewer that has a guard is on the
list only while it is on. The camera program's own `-viewers` setting still works, and adds to the ticked ones.

## What always gets in

The field computer, the robot and its radio, the field radio, the switch and the Wi-Fi router. The rule is only about
connections that others open, so everything the guarded computer opens itself works as before: the FMS, the robot,
stops, dashboards, the internet. Driver stations and matches do not depend on it.

The guard itself holds this, whatever list the field sends. A guard that is older than the field's rule leaves its computer
open and says so.

**Somebody at the guarded computer can always switch it off, without the network:** double-click `galaxia-guard.exe` there,
answer No to the first question and Yes to the second (on Linux, `sudo galaxia-guard remove`).

Two things stay open to everybody: camera pictures and the page for phone cameras (TCP 8791 and 8796, UDP 8791), which
have keys of their own, and ping.

## What is really blocked, and where

| From, to | Can it be blocked? | Where |
|---|---|---|
| Any computer, to a computer with the guard | **Yes** | In that computer's own firewall, for its file sharing, remote desktop and every program on it |
| Any computer, to a computer without the guard | **No.** They reach each other through the switch, without passing the field computer | |
| Everything on one switch port, from everything else | **Yes**, all or nothing | In the switch: the port's **Isolated** choice on the map |
| Computers on one switch port or VLAN, from each other | **No.** The ProCurve 1700-24 has VLANs, but no rules between computers | |
| Visitors on Wi-Fi, to the field | **Yes** | In the Archer C80: a guest network, with "Allow guests to access my local network" not ticked. They get the internet only. Set by hand on the router, and not tried here |
| Devices on the field's own Wi-Fi, from each other and from the wired computers | **No**, except with the guard | |
| A computer, to the shared folder on the field computer | **Yes** | In the field computer's firewall and by password: **Shared folder** on the map |
| A computer, to Galaxia and the field app | **Yes** | In those programs: [accounts.md](accounts.md), [access.md](access.md) |
| A computer, to the robot | **Not by the guard.** The robot needs a list of its own | |
| Looking at the cameras | **Yes** | In the camera program: see below |

## How sure it is

- The guard follows only the field whose code a person confirmed, by its key. Another computer that takes the field computer's
  address changes nothing.
- When the field app is closed or does not answer, the last list stays, also after a restart.
- A chosen computer is known by its network adapter (MAC address) and address. Somebody who copies both gets in. If
  the chosen computer has a guard as well, it is known by its key: its address stops working for others within two
  minutes after it goes off, but can still be copied while it is on.
- Guarded computers try each other every 20 seconds, and the map shows who was kept out. If one gets in that should
  not, the map says so instead of **Holds**. That happens when an antivirus program runs its own firewall in place of
  Windows'.
- An administrator of the guarded computer can take the guard off.
- It is about the field's network and the team's robot network. On another network, such as at home or over
  Tailscale, the computer is as Windows has it.
- A chosen computer that has a second address, such as `10.TE.AM.x`, is let in from it only when it has a guard.

## When something is wrong

| The map or the guard says | Do this |
|---|---|
| Its guard does not run | See whether the computer is on. Double-click `galaxia-guard.exe` there: it says how things stand |
| Another field computer answers | The field computer was replaced, or its private folder was lost. Double-click `galaxia-guard.exe`, answer Yes, let it in and confirm the code again |
| Windows' firewall is switched off | Switch it on in Windows Security on that computer |
| Not let in yet, because the field has not seen its address | Open any Galaxia page on the chosen computer once |

Next: [The network map](network/network-map.md), [Who can reach the robot](network/reach-the-robot.md#who-can-reach-the-robot).

## For developers

- `guard/`: the messages and their signatures, the address ranges, the firewalls (`netsh` on Windows, `nft` on Linux), the
  loop. `cmd/galaxia-guard/`: the service. `fieldctl/computers.go`: the field's side, and `fieldctl/computertest.go` the tries.
- The rule is `Access.Computers` and `Access.ComputersFrom` on the computer that is reached, in the field app's profile.
  Let-in guards are `network.guards` there. The field's own key is `field-guard.key` in the private folder, and is in no
  backup.
- `POST /api/guard` is the only call from outside. Reports and answers are signed (Ed25519), an answer is bound to one report, and
  a report counts once. It is answered also for a computer that is kept out of the field app.
- On Windows a block rule wins over every allow rule, so the guard does not touch the rules of other programs. Its own
  are named `Galaxia guard ...`. IPv6 from neighbours is blocked too, while the computer has
  an address on one of the field's networks.
- `TestComputersOnANetwork` (`fieldctl/computers_linux_test.go`) plays the network with real firewalls.
  `TestOnThisComputer` (`cmd/galaxia-guard/windows_test.go`) installs the real service on Windows.
