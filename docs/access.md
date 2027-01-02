---
title: Who can reach what
description: One page for what every person, computer and phone may reach, the sign-in page on the field's Wi-Fi, and what cannot be enforced.
---

# Who can reach what

This guide is for whoever decides what people and computers may reach. It needs [accounts](accounts.md) first.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real field, switch, Wi-Fi router or robot yet, as far as we know. Tell us how it went:
> <https://github.com/Galaxia5987/galaxia-fms/issues>.

Setup → **Who can reach what** (`/setup/access`) lists every person, computer, phone and device, and what each can
reach. Press a line to change it; every change is saved at once, and "Who changed what" keeps it. It needs an account
that manages accounts.

![The page Who can reach what: a line for each person, and Yes or No for matches, scores, devices, the robot and more](images/people/people.png)

![One person's panel: the role, for how long, and a switch for each single thing](images/people/one-person.png)

There is one rule for each side, and the page puts them together:

| | Decided by | Kept in |
|---|---|---|
| **People** | their account: the role, and single permissions added or taken away | Galaxia's database |
| **Computers, phones, devices** | a rule for the device, and under it one for its switch port | the field app's profile, the same rules as on its Network tab |

- A device has four quick choices (**As everybody**, **Trusted computer**, **Internet only**, **Keep out**) and one
  choice for each thing below them.
- **For how long**: an account, or what is chosen for a device, can be for tonight (until 5:00) or for a week. An account
  that ended cannot sign in and loses what it has open within seconds; it stays in the list, to be let in again. A
  device is as everybody again, and keeps its name and who may open it. An admin's account never ends by itself. The
  time goes by the clock of the field's computer. An older Galaxia does not know ends, so after going back to one,
  what was for a time stays.
- The panel starts with what the person or device can do in a sentence or two.
- **Asks who they are** means that whoever uses it signs in, and their account decides. That is the safe choice: a
  device is only known by its MAC address, which another one can copy. So being an admin, or changing the field's mode,
  without signing in is not given to a device any more. Devices that had it keep it, with a note on the page.
- **Opened by** is which other computers may open this one. The switch cannot keep two computers on one network apart,
  so the computer does it itself, with a small program, `galaxia-guard`. Run it there once; it then asks here, with a
  code to compare: let it in, then answer Yes on that computer ([computers.md](computers.md)). Until it runs, the page
  says that everybody still can.
- **Can another computer open it now?** tries it, from the field's computer or from one that has a guard, and says what came
  of it. For a computer without a guard it says what the rules make of it, and that it was not tried.
- **Robot** is the robot's own list, the same one as on the field app's Network tab
  ([field-modes.md](field-modes.md#who-can-reach-the-robot)). The line above the devices says whether the list is on, and
  switches it; a device is put on it or taken off in its panel. The robot is asked in normal mode only, and not while a
  match runs. Taking a device off, or switching the list on, asks once more, since it may cut off a robot that drives;
  the field app itself refuses it without that second answer, so the phone app or a script asks too. The page says when
  the robot was last read: what changes on the robot after that is not on it yet.
  The field's own computer is always on the list. **Keep out** does not touch the robot's list, and neither does an
  end time: a device on the list stays there until somebody takes it off. When the robot does not
  answer, or wants a password, the page says so; the password is typed on the field's computer.

    ![The robot's list, switched on: every device says Kept out in the column Robot](images/people/robot-list.png)

- **Computers that work on the robot** are the laptops that were let in to put code on it, and those that ask
  ([joining.md](joining.md)). It takes the permission **Let computers in to the robot**.
- Where something cannot be held back with today's equipment, the page says "Not blocked" and why. What it cannot
  enforce is listed [below](#what-it-enforces-and-what-it-cannot).
- It refuses to keep out the field's own computer, a driver station, a field device, the computer that collects the
  cameras, the device you are using, and a device that is not here now, which may be any of them. Stopping a robot can never be taken from a role that has it.

The page is `web/setup_access.go` over `GET /api/v1/access`; the devices come from `fieldctl/accessoverview.go`.

## When a computer's time ends

A computer that was [let in to the robot](joining.md) for a time may be driving the robot at that moment, and a robot that loses
its driver station stops where it is. So the end is announced, and it waits for the robot, but not for ever:

1. **A quarter of an hour before**, a warning is on the computer itself, in Galaxia Field, and on Galaxia's pages for its owner
   and for whoever may let computers in. Those give **one more hour** with one press, and somebody at the computer can ask for it.
   A press gives up to 12 hours, and a computer never has more than 13 ahead of it this way.
2. **At the end** it loses the robot at once if it is not here, if it does not reach the robot, if the field is in FMS mode, or
   once the robot has been disabled for 20 seconds. A practice run's short breaks do not count as that.
3. **While the robot is enabled**, or when Galaxia cannot tell, it keeps the robot: ten minutes at most if the warning was on the
   computer's screen, and an hour at most if nobody there saw it. Galaxia can only tell when the field computer has an address on the
   robot's network. In normal mode it often has none, so count on **up to an hour past the end** for a laptop that reaches the robot.

The last moment is there on purpose. That the robot is enabled is what the robot's own network says, and any computer there can
say it: that may put an end off, and never prevents one. **Take it off** waits for nothing. This is about computers that were let
in; the end of a device's rule or of a sign-in on the Wi-Fi comes at its time, and neither of them can drive.

**Somebody's own laptop:** whoever lets a computer in can say whose it is. It is then remembered as long as the admin chose
(Setup → Accounts, This field), also when a mentor lets it in. If that person's account is turned off, ends, or may no longer use
the robot and its code, the laptop loses the robot a quarter of an hour later, with the same
warning. Galaxia has to run for that: Galaxia Field alone does not know the accounts, and only keeps to the time it was given. Nobody but an admin lets a
computer in for longer than a week otherwise.

## Signing in on the field network

People join the field devices' Wi-Fi, sign in with their account of this field, and their account decides what their
device may reach: Galaxia's pages, and in normal mode the robot, while the device stays on the field network. "Just
use Wi-Fi" gives a device the internet and nothing else.

![The Access tab of Galaxia Field: a laptop that asks, and the sign-in page switched off](images/people/field-access.png)

It is off until you switch it on, on the **Access** tab of the field app (`fieldctl/access.go`). Accounts live in
Galaxia ([accounts.md](accounts.md)). Driver stations, field devices, stop panels and matches never depend on it.

### Setting it up

1. Make the accounts in Galaxia (Setup, Accounts). `Reach the robot` lets an account reach the robot's pages and
   dashboards; `Put code on the robot` adds SSH; admins, mentors and programmers have it.
2. Set the internet up (field app, Setup, Internet) with "Phones and tablets on the Wi-Fi get the internet too". The
   Wi-Fi router has to give out this computer, `10.0.100.5`, as the only DNS server, as that guide says.
3. Field app, **Access**: tick what you want and press **Save**. Everything connected at that moment, except phones,
   is put on the "never asked" list, so a Raspberry Pi or an ESP32 goes on working. A new one that has no browser is
   added there from "Waiting on the sign-in page". A Raspberry Pi, an ESP32, and anything the switch hears on another
   port than the Wi-Fi router's, is never asked, also when it comes later. That needs a switch the app can read.

To undo it, untick "Sign-in page on" and save. The page, the extra addresses and every sign-in go. The firewall rules
are removed too, and nothing on the switch, router or robot was ever changed.

### What people see

- A phone or computer that joins the Wi-Fi opens the sign-in page by itself, because every name it looks up leads to
  this computer until it has chosen. The page is also at `http://galaxiafms.local`, `http://galaxiafms.internal` and
  `http://10.0.100.5`. `.local` is answered by Galaxia (mDNS); `.internal` by this computer's DNS, for devices that do
  not do mDNS.
- A phone's own pop-up is a separate browser. Somebody who signed in there signs in once more in Safari or Chrome to
  use "Open Galaxia" or make a robot key. The device keeps its access meanwhile.
- A device somebody is already signed in to Galaxia from, in a browser or the phone app, does not have to sign in
  again.
- A sign-in lasts 12 hours unless changed, and ends sooner when the person signs out, the account is changed or
  removed, somebody signs the device out on the panel, or another device turns up with its address. The field app
  starting again forgets them all; robot keys stay.

### Reaching the robot while on the field network

Normal mode only. The field computer passes connections on; it does not route or share networks in Windows.

| Way in | For | Needs |
|---|---|---|
| `10.0.100.6` (or `robot.galaxiafms.internal`) | a browser, a dashboard or a tool that takes an address | a sign-in on that device |
| `10.TE.AM.2`, with a robot key | a program that insists on the robot's own address | the free WireGuard app, once, and a sign-in on that device |

Only TCP passes, and only to these ports: 22 (with `Put code on the robot`), 80, 443, 554, 1180-1190, 1250, 1735 and
5800-5810. The Driver Station's do not, so nobody can drive a robot this way. Ping does not pass either. A team
account reaches only its own team's robot.

It closes by itself before the first step of a mode change, while a match runs, in both FMS modes, and when the mode
is not known. Connections that were open are ended.

While it is open the field computer has two more addresses, `10.0.100.6` and `10.TE.AM.9`. Give neither to another
device. Both can be changed in `galaxia-field.yaml` (`access:`, `robot_door` and `own_host`).

### Changing the field from another computer

Changing the mode, undoing, confirming, cancelling and the practice timer from another computer (the driver station
app's Field page) needs one of these:

- the driver station app let in once, by its own key: see below. This is the one to use for a driver station;
- somebody signed in to Galaxia on that computer, with an account that may change the field's mode. A browser proves
  that with its own sign-in. For a driver station app that was not let in, the field app looks whether somebody used Galaxia on
  that computer in the last five minutes, by its address and MAC address. That does not work from a station's port in FMS mode,
  where a router stands between; use the key there;
- the computer allowed by name: it then shows under "Asked to change the field, and may not" on the Access tab, with a
  button, which sets the same rule as the Network tab's "control the field";
- the field key, when the field has one.

This holds with the sign-in page off as well. Watching the mode, and a stop panel joining, need nothing. The
Network and Health tabs take the same as changing the field, since they list every device.

#### Letting a driver station in, once

1. Start Galaxia Driver Station on that computer. Under **Field** it shows a code.
2. On the field computer, open Galaxia Field, **Access**. The computer is under **Driver stations**. If the code is the
   same, press **Let it in**. Read the code on that computer's own screen: any program on the network can ask under any name,
   and only the code tells them apart. Galaxia's page Who can reach what asks the same, for whoever manages accounts, and
   lists the driver stations that were let in.

From then on that app may switch the field's mode, whatever address or network port the computer has, also after
restarts and without the field key. It gives nothing in Galaxia, nothing on the way to the robot, and none of the field computer's
setup. For the robot, press **Reach the robot too** in that app: one let-in then covers its address on the robot's network and the
robot's own list as well ([joining.md](joining.md)). A mode change is still refused during a match or while another one runs, and a computer that the Network tab
keeps out stays out.

- **Take it off** ends it at once. The driver station app then says that it must be let in again.
- **Stops never need it.** The stop panel, the Driver Station's space bar and matches work the same for a driver station that
  was not let in.
- **What worked before goes on:** an older driver station app, a computer allowed by its address, the field key, a sign-in.
  A computer that is let in and also allowed by its address has **Stop going by its address**, since an address can be
  copied. It appears once the key has been seen to work.
- **The practice timer opens in the browser**, which does not have the app's key. It still needs a sign-in, the field key, or the
  computer allowed by its address.

The key is `driver-station.key` in the private folder of the Windows user (`%LOCALAPPDATA%\Galaxia\private`). It is not in
Galaxia's own folder, so copying that folder to another computer, or a thumb drive with it, does not copy the key: the other
computer asks for itself. Another Windows user on the same computer asks for itself, too. Do not copy the key file: two computers
with one key are one driver station to the field.

### What it enforces, and what it cannot

| | How sure |
|---|---|
| Galaxia's pages and controls | Enforced by Galaxia, by account. A sign-in on the Wi-Fi page never gives a device a role there |
| Changing the field from another computer, in a browser | Enforced by the field app, by the browser's own sign-in |
| The same from a driver station app that was let in | Enforced by the app's own key |
| The same from one that was not | Enforced by address and MAC address, which can be copied |
| The way to the robot through the field computer | Enforced for each connection, by device address and MAC address |
| The robot, for a device that gives itself a `10.TE.AM.x` address | **Not enforced.** In normal mode the whole field is one network, and a ProCurve 1700-24 cannot filter one device from another. The robot's own list of allowed devices is what stops it |
| The internet, for a device that has not chosen | **A courtesy.** The router is the way out, and a device with another DNS server typed in does not meet the page |
| "Just use Wi-Fi" being cut off from the field | **Partly.** Such a device can still open what is open to everybody: pages Galaxia shows without a login, and other devices on the same network |
| Somebody copying a signed-in device's address and MAC address | **Not enforced** for the robot; they get no further in Galaxia |
| Passwords on the Wi-Fi | Sent over plain HTTP. The Wi-Fi's own password is what protects them; do not reuse a password that matters |

What a device that has not signed in can reach through the field app: the sign-in page (port 80), name lookups, the
field app's status page and practice timer, and Galaxia's sign-in page and whatever Galaxia leaves open.

To make the last four rows real, something has to stand between the devices and the rest: an access point with a guest
network and VLANs (such as a UniFi or Omada one) on the switch we have, with a small Linux gateway or a managed router
between the VLANs. The Archer C80's guest network keeps guests from the field, but offers no login.

### Notes for developers

- `fieldctl/access.go`: sign-ins and the page's port. `robotrelay.go`: the way to the robot and every check on it.
  `robottunnel.go`: robot keys (WireGuard and gVisor's TCP stack, inside the app). `fieldcontrol.go`: who may change
  the field. `cmd/galaxia-field/welcome.go`: the page.
- `driverstations.go`: the driver station apps' keys. Each request is signed (`X-Galaxia-Station`: key, word, number,
  Ed25519 signature of these with the method, path and body). The app gets the word from `POST /api/ds/hello`; it counts for
  30 seconds, so clocks do not matter, and a number counts once. The let-in keys are `network.driver_stations` in the profile. A
  field app from before the keys drops them when it saves the profile, and the driver stations then have to be let in again.
- Sign-ins are kept in memory. Robot keys are kept with this user's secrets
  (`%LOCALAPPDATA%\Galaxia\private`), without their private halves, since the profile's folder may be shared.
- Never switch on forwarding, Internet Connection Sharing or NAT on the field computer: it would join the teams'
  networks. The way to the robot refuses to open when forwarding is on.

## Where to go next

- [What Galaxia protects and what it does not](people/security.md)
- [Which computers can open which](computers.md)
- [A new computer to the robot](joining.md)
