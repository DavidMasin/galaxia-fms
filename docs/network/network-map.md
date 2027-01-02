---
title: The network map
description: See everything on the field's network live in Galaxia Field, and choose what each port and device may reach and do.
---

# The network map

The **Network** tab of Galaxia Field draws everything on the field's network, live, and lets you say what each thing may reach and do. It is
for whoever runs the field computer.

> [!NOTE]
> The map has been read from a real HP ProCurve 1700-24. The **rules** on this page were tried in simulation only.

![The Network tab: the switch with its ports, and the computers, the field radio and a robot around it](../images/network/network-map.png)

## Read the map

- In the middle is the switch, with a light at each port that has a link. Around it: this computer, the field radio and its robots, driver stations, and the devices'
  Wi-Fi with everything on it.
- Cables have the colour of their network. Moving dots are data travelling, on the cables it really takes. The buttons above the map hide or show each kind.
- A dashed ring that turns means that the field is still trying to reach that thing.
- Click something to see its address and its traffic.

It needs a switch that Galaxia Field can read ([which](switches.md)). With another one, computers show without their port. The building's own computers, behind
[the internet's](internet.md) two ports, are left out.

## Say what a port or a device may do

1. Click a port, or a device.
2. Press one of the quick choices (**Scoring table**, **Referee**, **Audience or pit screen**, **Field crew**, **Team pit laptop**, **Guest**), or choose yourself:

    | | Choices |
    |---|---|
    | **Reaches** (ports without a job only) | as the mode sets it, the field network, a station's robot, a team's robot wherever it plays, isolated, the venue's internet, switched off |
    | **In Galaxia** | logs in as usual, kept out, or signed in without a password as audience, referee, scorer or admin |
    | **In this app** | watch, kept out, or control the field |
    | **Internet** | as Setup says, allowed, kept off |
    | **Shared folder** | no access, read, read and write |

3. Press **Save**. Galaxia and Galaxia Field follow it at once.
4. If you changed what a port **reaches**, press **Apply to switch** at the top. Only then the switch is changed.

A device's own rule wins over its port's. That is how one phone on the Wi-Fi gets another rule than the rest: the whole Wi-Fi is one port. This computer can never be kept out.

An HP ProCurve 1700 cannot switch a port off or let a port follow a team, so it does not offer these two.

> [!WARNING]
> **These rules go by address, and an address can be copied.** Whoever plugs into a port that is signed in as admin is admin. Give that only to a port that you can see.
> For people, use [accounts](../accounts.md).

What one computer may open on another is [a page of its own](../computers.md), and so is [who can reach the robot](reach-the-robot.md#who-can-reach-the-robot).

## The shared folder

A folder on the field computer that others open like a network drive, for match files, code or pictures.

1. Press **Shared folder** at the top. Choose the folder and its name, or leave `C:\Galaxia shared` and `Galaxia`.
2. Press **Share the folder**. Galaxia Field has to run as administrator.
3. On the map, give each port or device **Read** or **Read and write**.
4. On the other computer, type `\\10.0.100.5\Galaxia` into the address bar of File Explorer, and sign in with the account that the panel shows: `galaxia-read` or `galaxia-write`.

Two locks hold it: the firewall lets in only the addresses you allowed, and the account decides between reading and writing. So a device that
may only read could write if somebody gave it the other password. **New passwords** replaces both.

Sharing also turns off Windows' own rules for file sharing on that computer, because they let in everybody. Other folders you shared there are then closed too. **Stop
sharing** keeps the folder and its files.

## If it does not work

| What you see | Do |
|---|---|
| No lights at the ports | The switch cannot be read: [Switches](switches.md) |
| A thing is missing | It has not sent anything yet. Open any page on it |
| Saved, and the port still reaches the same | Press **Apply to switch** |
| The shared folder asks for a password again and again | Windows kept an old one. Remove it in Windows' **Credential Manager** |

Next: [Who may do what](../access.md), [Which computers can open which](../computers.md).
