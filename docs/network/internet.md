---
title: Internet for the field
description: Bring a building's internet to the field computer, phones and tablets through the field's Wi-Fi router, safely apart from the robots.
---

# Internet for the field

A field works without the internet. With it, you can stream, send recordings, update, and use the phone app's notices. This page shows how
to bring a building's internet to the field computer and the field's Wi-Fi without joining the two networks. It is for whoever
runs the field computer.

> [!NOTE]
> **Used on one real field** since December 2026: an HP ProCurve 1700-24 with a TP-Link Archer C80 on a building's network. Other routers have not
> been tried. With 1.6.0 and older, **Turn on** could fail with "already in the list" on Windows. Update to 1.6.1 or newer.

## How it works

```mermaid
flowchart TB
  WALL["The building's<br>wall socket"] -->|port 23| V["Switch: VLAN 900<br>these two ports alone"]
  V -->|port 22| WAN["Wi-Fi router, WAN port"]
  WAN --- LAN["Wi-Fi router, LAN port<br>10.0.100.9"]
  LAN -->|port 9| F["Switch: field network"]
  F --- PC["Field computer<br>10.0.100.5"]
```

- The building's network goes through the switch in a VLAN of its own and ends at the router. Nothing of the field is in it.
- **Robots, and driver stations in FMS mode, never get to the router.** Their way out is the field radio.
- The field computer sends only what is not for the field to the router.
- Phones ask the field computer for names, and it answers only while the internet is on, and only those who may have it.

## What you need

- A managed switch with two free ports, 22 and 23 unless you choose others.
- A Wi-Fi router that can be set to router mode. Galaxia's steps name the pages of TP-Link Archers.
- **The permission of whoever runs the building's network.** Many schools let in only devices they know. Galaxia Field writes the note to them for you.

## Steps

1. Open Galaxia Field. On the **Field** tab, at **Internet**, press **Set it up**. (Later this is **Guide and test**.)
2. A list opens. Do what the line marked **Do this next** says. The list looks again every five seconds by itself, so a cable that goes in turns its line green.

    ![The internet guide of Galaxia Field, with the first line marked Do this next](../images/network/internet-guide.png)

3. Press **Use the usual setup**, if ports 22 and 23 and the address `10.0.100.9` are right for you.
4. Press **Set up the switch**, and wait for that line to turn green.

    > [!WARNING]
    > **Only then plug in the building's cable**, and only into port 23. Before that, it would join the two networks.

5. Plug in the two cables: the wall socket into port 23, and the router's **WAN** port into port 22. Its LAN port stays in port 9.
6. Set the router's pages, as the list says:

    | Page | Setting |
    |---|---|
    | Operation mode | **Wireless Router** |
    | Internet (WAN) | **Dynamic IP** |
    | LAN | `10.0.100.9`, mask `255.255.255.0` |
    | DHCP server | on, `10.0.100.100` to `10.0.100.199`; gateway `10.0.100.9`; primary DNS `10.0.100.5`; **secondary DNS empty** |

7. Press **Turn the internet on**. When every line is green, you are done.
8. Turn each phone's Wi-Fi off and on once.

From then on, **Turn on** and **Turn off** are on the **Field** tab. During a match you can turn it off and not on.

## Who gets it

| Who | Gets it |
|---|---|
| The field computer | while it is on |
| Phones and tablets on the Wi-Fi | while it is on, if **Setup → Internet** says so for all. Each one can be allowed or kept off on the [Network tab](network-map.md) |
| A cable port with **The venue's internet** | always, and nothing of the field |
| Robots, and driver stations in FMS mode | never |

**Off is not a lock.** It stops names, and with them browsing and apps. An app that uses a bare address still gets through. To be sure, pull the
router's WAN cable.

## What a building's network may do

| The network | What you see | Do |
|---|---|---|
| The socket is dead | No link, or a link and nothing heard | Another socket, or ask IT to switch it on |
| Lets in only devices it knows | A link, and no address for the router | Send IT the note under **A note for the school's IT**. It holds the router's MAC address |
| Gives out fixed addresses only | The same | Set **Static IP** at the router, with what IT gives you |
| Wants a login in a browser | An address, and every page goes to the login | Log in once, from a phone on the field's Wi-Fi |
| Opens and checks secure pages | Plain pages work, secure ones do not | Ask IT to leave the router out of that filter |
| Uses addresses that begin with `10.` | The internet works, and the building's own pages do not open from the field computer | Open those from a phone |
| Uses `10.0.100.x` itself | The router changes its own address | The two cannot work together. Ask for another network |

Do not go around a building's filter. Ask.

## If it does not work

| What you see | Do |
|---|---|
| It worked, and after a restart of the router phones have the internet although it is off | Some Archer C80 firmware forgets the DNS setting. Set the primary DNS to `10.0.100.5` again |
| The internet is on, and robots no longer connect | Turn it off. Look at the lines **Driver stations' networks** and **Field network** in the guide |
| A driver station computer in normal mode has internet and no robot | The router gave it an address. Give it a fixed one: `10.TE.AM.5` |
| **Turn on** is grey | A match is running |

Do not use Windows' own **Internet Connection Sharing** on the field computer. It takes over the field's address and hands out addresses to the whole field.

Next: [The livestream](../live-stream.md), [Recordings to DogLog](../doglog.md).
