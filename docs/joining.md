---
title: A new computer to the robot
description: Bring a programmer's laptop onto the robot's network with Galaxia Join, and decide who lets it in and for how long.
---

# A new computer to the robot

For a programmer's laptop that comes to the field: from arriving to putting code on the robot. Once for each computer, in
**normal mode**. It needs one yes from somebody who may give it.

> [!NOTE]
> Tried on test computers with Windows, macOS and Linux. Not tried with a real robot on a real field yet.

## The laptop, once

1. Join the field's Wi-Fi, or plug a cable into the switch. Open **`http://join.local`**, or `http://10.0.100.5:8770/join` where the
   short name does not work ([why](#the-short-name-and-the-sign)). The page shows the steps for Windows, a Mac or Linux.
2. Get Galaxia Join. On Windows press **Download Galaxia Join**. On a Mac or Linux paste the line of the page into a terminal: a program
   that a browser downloaded would not start on a Mac.
3. Check the file ([below](#is-it-the-right-file)), then start it. It is not signed, so Windows says "Windows protected your PC", with an
   unknown publisher: **More info**, then **Run anyway**, only if the checksum is the right one. Then **Yes** when Windows asks. A Mac and
   Linux ask for your password. A page opens with a code.
4. Read the code to whoever runs the field. They press **Let it in** ([below](#letting-it-in)). Meanwhile the page says where your
   request shows and since when.
5. Press **Yes, the same code**. The page then tries the way to the robot and says **You can put code on the robot**, or what is missing.

![The page for a new computer, on a Mac](images/join-page.png)

That is all. On every later day the laptop reaches the robot by itself, by Wi-Fi or by cable. In the robot project, Elastic and
AdvantageScope only the team number has to be set. To see the laptop's page again, open **Galaxia Join** in the Start menu, or
`http://127.0.0.1:8775` on a Mac or Linux.

**A computer with Galaxia Driver Station** does not need the download. Press **Reach the robot too** in that app. If it was not let in yet, the
one **Let it in** covers switching the field's mode, the address and the robot's list together.

### Is it the right file

Anybody on the field's network can put up a false page and a false file, also under the name `join.local`. So the page shows no checksum:
it would prove nothing. It gives the command that shows the checksum of your file. Compare that with **the field computer's own
screen**: Galaxia Field, **Access**, **By hand, and checking the program**. If it is another one, delete the file.

### What the laptop tries

Every few seconds, once it is let in: that the way to the robot does not go
through a VPN or another network, that the robot answers, that it takes code (port 22), that its program runs (port 5810) and that its own page
opens (port 80). Each line that fails says what to do.

| While it waits | Once it is in |
|---|---|
| ![The laptop's page while it waits](images/join-laptop-waits.png) | ![The laptop's page](images/join-laptop.png) |

### Leaving

Nothing has to be done to go home: away from the field's network Galaxia Join does nothing. To put the laptop back as it was, press **Take
it off this computer** on its page, and once more. The address, the service, the program and its key go, and the field forgets the laptop
too. Without the field's network it works as well; then somebody takes the laptop off at the field, or its time ends.
In a terminal: `sudo galaxia-join remove`, on a Mac `sudo "/Library/Application Support/Galaxia Join/galaxia-join" remove`.

## Letting it in

| Where | Who |
|---|---|
| Galaxia Field, on the field computer: a card on the **Field** and **Access** tabs | whoever sits there |
| Galaxia, Setup → **Who can reach what**, from any computer or phone | an account that may **let computers in** |

Compare the code with the laptop's own screen. Any computer can ask under any name, and only the code tells them apart. Then choose for
how long: tonight, a week, or, as an admin, until you take it off. "Tonight" and "a week" end at 5:00 in the morning. On Who can reach what you can
also say **whose own laptop** it is: then it is remembered as long as the admin chose for everybody's (Setup → Accounts).

Admins and mentors may let computers in. To allow it to one more person, tick **Let computers in to the robot** for them on Who can reach
what. They also need what they give: reaching the robot and putting code on it, and for a driver station changing the field's mode. A team's account
never can. While Galaxia has no accounts, it is done on the field computer only.

![Computers that work on the robot, in Galaxia Field](images/join-field.png)

Where many wait, **find it by its code**. If two computers ask with the same code, neither can be let in: one of them pretends to be the
other. Take the second one off the network, or answer No to both and start again. One address on the network can have eight requests at most, and the
list shows one from each address first, so nobody can push a real request out of it.

**Take it off** ends it within seconds, also while that computer drives, so the app asks once more. After **No** the laptop can ask again, by a press
there, after ten minutes.

## The short name and the sign

Galaxia Field answers to `join.local` itself, also while Galaxia does not run. It leads to the page above and to nothing else, in every
mode. In FMS mode the page still opens and says that computers join in normal mode; a laptop asks and gets nothing until then. When the
[sign-in page](access.md) is on, that has port 80 and passes the name on.

The name is not `galaxia.local`, since a driver station computer may be called Galaxia. Some Android phones, and Wi-Fi that keeps
devices apart, do not find names that end in `.local`. If the router gives out the field computer as DNS, `http://join.internal` works there too.
The address with its number always works, so it is what the QR code holds.

For this Galaxia Field listens on ports 80 and 443 of the field address in every mode, and when it starts it lets the field's own network
reach them, and UDP 5353 for the name, through the Windows firewall. No press asks for that. If another program has port 80, the name leads
nowhere, so neither the pages nor the sign show it, and Galaxia Field takes the port when it is free. The name is
told on every network of the field computer, also one that is not the field's; all it gives there is the field computer's address.

**The sign** with the QR code, for a screen on the wall, a phone or paper: `http://10.0.100.5:8770/join/sign`, linked on the **Access** tab and
on Who can reach what. **Show the code to scan** on the Access tab is for one laptop or phone in front of you.

![The sign](images/join-sign.png)

## What being let in gives

- **It can put code on the robot, open its pages, and drive it.** On the robot's network one cannot be had without the other.
- An address on the robot's network, `10.TE.AM.220` to `10.TE.AM.249`, beside the one it has. The field gives each computer its own.
- A line on [the robot's own list](network/reach-the-robot.md#who-can-reach-the-robot), if the robot has the program for it. The line is added in normal mode, outside
  a match, and goes when the computer is taken off or its time ends. The list itself is only switched on or off by you.
- **Nothing in Galaxia, and not the field's mode.** In FMS mode it has no address on a team's network.

**What it does not do:** while the robot's list is off, somebody can still give a computer an address by hand and reach the robot. Switch the list on
to stop that.

## Good to know

- A quarter of an hour before a laptop's time ends, its page and the field say so, and one press at the field gives one more hour. If somebody
  drives from it then, it keeps the robot until the robot is disabled, and an hour at most
  ([when a computer's time ends](access.md#when-a-computers-time-ends)). A computer with Galaxia Driver Station that an admin let in has no end.
- If Galaxia Field is closed, a laptop keeps its address for up to 30 minutes, so that an update of Galaxia Field stops nobody's work.
- The laptop follows only the field whose code was confirmed on it. At home, at school or on another field it changes nothing.
- An address on the robot's network that was set by hand is used and left alone. By hand, take a number below 200: the field gives out
  220 to 249. If two computers take one address in the same moment, a laptop with Galaxia Join notices and gets another one.
- Some routers answer for every address on the network (proxy ARP), so that each one looks taken. Galaxia Join finds that out by asking for
  an address that nobody can have, and then does not count such an answer. Another computer that has the address is still found. On Windows
  its own check for duplicates is off for that moment. If Windows does not switch it on again, the laptop's page says to restart.
- On a Mac and Linux nothing in the network settings changes: the address is added beside them, and a restart forgets it.

## When something is wrong

| The laptop's page says | Do |
|---|---|
| Join the field's network | Join the Wi-Fi or plug in. In FMS mode, switch to normal mode |
| The field does not answer | Start Galaxia Field on the field computer |
| Compare the code | Press **Yes, the same code** there, if it was |
| This is not the field that let this computer in | The field computer was replaced, or another one answers in its place. If it was replaced: Galaxia Join in the Start menu, No, then Yes |
| This computer sends what is for the robot another way | A VPN, or a second network with the same numbers, takes it. Switch that off |
| The robot cannot be reached now | Switch the robot on, and look at its radio. If it is on, wait a minute: the field may still be putting this computer on the robot's list, which it does outside a match |
| The robot takes no code now | The robot's program answers, but not its port for code. Restart the robot |

The page offers no download: `galaxia-join.exe` and the four `galaxia-join-…` files for Mac and Linux have to lie beside `galaxia-field.exe`.
The field computer's setup program puts them there.

Next: [Programming on the field](programming.md), [Who may do what](access.md).

## For developers

- `join/`: what laptop and field say to each other, and the laptop's side. `cmd/galaxia-join/`: the service of Windows, systemd or
  launchd, and its page on `127.0.0.1:8775`. `fieldctl/joinname.go`: the short name and port 80.
  `fieldctl/joining.go`: the field's side. `cmd/galaxia-field/joining.go`: `/join` and the field app's own API.
  `web/api_computers.go`: `GET` and `POST /api/v1/computers`, in [openapi.yaml](openapi.yaml). `cmd/galaxia-ds/reach.go`: the driver station app's card.
- Every question carries a new number and is signed with the laptop's key, and every answer is signed with the field's and bound to
  the question. The code is made of both keys, so it differs if somebody stands between them.
- The address is added with Windows' own calls and not with `netsh`, which would switch DHCP off. Windows does not keep it over a restart.
- `galaxia-field -simulate` has a laptop that asks by itself. `TestJoinOnANetwork` (Linux, root) plays a field network with the real
  programs. With `GALAXIA_JOIN_TEST=1` and as root or administrator, the tests of `join` and `cmd/galaxia-join` give this computer addresses and
  install the real service on Windows, a Mac and Linux. GitHub runs them on its own machines.
