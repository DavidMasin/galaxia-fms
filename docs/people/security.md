---
title: What Galaxia protects and what it does not
description: What is open without a login, what is encrypted, what the keys and the firewall guard do, and where the limits are, said plainly.
---

# What Galaxia protects and what it does not

This page is for the mentor who wants to know, before the field is used, what a stranger on its network could do. Galaxia is made for
a field with a network of its own. **The Wi-Fi's password is your first lock, and much of the rest counts on it.**

> [!NOTE]
> **Tried in simulation only.** What is below was checked in the code and on simulated networks, not on a real field. Nobody from
> outside has tested Galaxia's security. Tell us what you find: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Do this first

1. Give the field's Wi-Fi a password of its own, and do not hang it on the wall.
2. Make the first account and leave **Ask for a login to control the field** on ([how](index.md#logins-are-off-until-you-want-them)).
3. Do not put the field computer straight on the internet or on the school's network. No port of it belongs in a router's port
   forwarding.
4. Use no password here that you use anywhere else.
5. Keep a stop within reach that needs no network ([below](#a-stop-through-the-network)).

## What is open without a login

**With no account on the field: everything in Galaxia.** Anybody on the network can start matches, change scores and change settings. Only
making the first account takes more: the field computer itself, or the setup code shown there.

**With accounts, and watching left open** (so it is at first):

| Open to everybody on the network | Needs an account |
|---|---|
| The displays, the match list, results, rankings and reports | Match Play, the panels, the practice queue's settings |
| Match logs, teams, the schedule | Everything under Setup, and the list of the teams' Wi-Fi keys |
| The list of field devices, the cameras' names and whether they work, and the event stream | The robot's page, its recordings and code; changing devices |
| The practice and programming pages, to look at | Running practice, trying devices |
| **Putting a team in the practice queue** (`/queue`) | Taking somebody else's team out of it |
| The handbook, the page with the Android app | Accounts, invites, backups and the activity log |

To close watching too, untick **Let everybody watch without a login** on **Setup → Accounts**, under **This field**. Displays then need a
login as well. The queue page stays open either way.

**Galaxia Field**, the program for the field's network (port 8770), shows its status and the practice timer to everybody. Changing the
mode from another computer takes a sign-in, a driver station that was let in, a computer allowed by its address, or the field key. Its
setup, which holds the passwords of the switch and the radio, opens only on the field computer.

## What is encrypted

| Between | Encrypted? |
|---|---|
| The phone app and Galaxia | **Encrypted.** The app takes only the field's own certificate, which comes with the QR code |
| A browser at `https://10.0.100.5:8080` | **Encrypted**, after a warning: no authority on the internet vouches for your field's certificate. Compare the [check code](../accounts.md#encrypted-sign-in) before you go on |
| A browser at `http://` | **Not encrypted.** Somebody on the same network may read the password you type |
| The sign-in page of the field's Wi-Fi | **Not encrypted** |
| Field devices, displays, scripts | **Not encrypted.** A device's token can be read on the way |
| Camera pictures, except from a phone | **Not encrypted.** Who can listen on the network can see them |

The login page offers the encrypted address by itself:

![The login page on a phone, with the link "Log in encrypted instead"](../images/people/login-phone.png){ width="320" }

Passwords are stored as salted hashes (PBKDF2), and API tokens and invite codes as hashes. The exception is the older **admin
password** under Setup → Settings: it is stored as it is, so an admin account is better. Whoever can open the folder with Galaxia's database
can copy the accounts and try passwords, so never share that folder.

## Keys: computers that were let in once

Some computers prove who they are with a key that they made themselves. Somebody compares a code on both screens and lets the computer
in once. The secret half never leaves the computer, and what somebody recorded on the network cannot be sent again.

| Key of | It may | It may not |
|---|---|---|
| A driver station with Galaxia Driver Station ([how](../access.md#letting-a-driver-station-in-once)) | Change the field's mode | Do anything in Galaxia, or reach the robot without a further yes |
| A computer with cameras | Send pictures | See anything |
| A programmer's laptop ([how](../joining.md)) | Reach the robot, put code on it and drive it | Do anything in Galaxia |
| A computer with `galaxia-guard` ([how](../computers.md)) | Get its rule from the field | Change a rule |

**Always compare the code.** Any computer can ask under any name; only the code tells them apart. Cameras that were set up before there were
keys go on without one until their computer is let in.

A rule for an address, or for a network adapter (MAC address), is weaker. Both can be copied in a minute.

## A stop through the network

> [!WARNING]
> A stop on a phone, a web page or a field device goes through the network and the field computer. If one of them fails, it does nothing.
> It is **one more** stop, never the only one.

- **In FMS mode** Galaxia can stop robots: E-stop, A-stop and aborting the match.
- **In FMS mode, driver stations in control, and in normal mode** Galaxia cannot stop a robot: its stops, also those on a phone, do
  nothing to it. Each driver stops their own robot. The E-STOP button of Galaxia Driver Station then presses the space bar of the Driver Station on
  that same computer, and stops only the robot that is driven from there.
- **The Driver Station's own stop** is the first one wherever Galaxia does not hold the robots: Enter disables, the space bar E-stops. In a
  match connected to an FMS, WPILib's guide says, the Driver Station ignores both keys. That was not tried with Galaxia.
- **The robot's main breaker** always works. Somebody who can reach it safely stands by.

Once logins are on, stopping takes an account too. Every role except Team and Viewer may stop any robot, and a team's account its own. So sign
in on a phone **before** the robot drives, not when you need the stop. A driver station's stop panel and approved stop buttons need no account.

## What the firewall guard does

Computers on one network can reach each other without passing the field computer, so Galaxia cannot keep them apart from there.
`galaxia-guard` is a small program for the computer you want to protect. It sets that computer's own firewall, so that only the computers you
choose may open it. It is off until you set it up there.

It does not protect the robot, and not a computer without it. An administrator of that computer can take it off. Camera ports and
ping stay open. All of it is in [Which computers can open which](../computers.md).

## The robot

In normal mode the whole field is one network. **Until the robot's own list is on, any device on it can take an address on the robot's network and
reach the robot**, whatever its owner's account says. The list is a small program on the robot; you switch it on under
[Who can reach what](../access.md). It goes by the MAC address, which can be copied.

![The robot's list is on, and every device says "Kept out" in the column Robot](../images/people/robot-list.png)

## What Galaxia does not do

- **It does not stop somebody who can listen in and copies a device's address.** That takes other equipment: an access point and a switch that keep
  networks apart.
- **It does not protect the field computer from who sits at it.** They can do everything, and can delete all accounts.
- **It does not hold a visitor back from the internet for certain.** The sign-in page on the Wi-Fi is a courtesy; typing in another DNS server goes
  around it.
- **It does not lock the camera program for the computers you let look.** They get the whole live video, also of
  [blurred](../blur.md) cameras.
- **It does not check what the robot says.** Anything that reaches the robot can write its values.

## What it does against guessing and false pages

- After 10 failed logins in a minute an address has to wait. After 20 in a quarter of an hour, each further try at that account
  waits, up to 30 seconds. An account is never locked for good, so nobody can lock an admin out on purpose.
- Changes that a page of another website asks for are refused, and Galaxia does not answer to a name that somebody on the internet
  can own. Stops and the messages of field devices are let through on purpose.
- Accounts, invites and API tokens cannot be managed by a computer that is only known by its address.
- An account that is turned off, or that ends, loses what it has open within seconds.
- The activity log says who changed what: **Setup → Who can reach what**, under **Who changed what**.

## Where to go next

- [What leaves the field](privacy.md)
- [Who can reach what](../access.md#what-it-enforces-and-what-it-cannot), with a table of how sure each rule is
- [Networks of a field](../field-network.md)
