---
title: HP ProCurve 1700-24
description: Set up an HP ProCurve 1700-24 for a Galaxia field, so that Galaxia Field changes its VLANs and reads its ports.
---

# HP ProCurve 1700-24

How to prepare an HP ProCurve 1700-24 (J9080A) once, so that Galaxia Field can change its VLANs and show its ports. This
switch has a web page and no command line.

> [!NOTE]
> Galaxia Field has **read** a real 1700-24 (firmware VB.02.09): its pages, ports and computers. We have no record yet of it
> **changing** a real one. That was tried with a pretend switch that follows the same rules. If the page refuses, Galaxia Field shows
> you the clicks instead.

## What you need

The switch, a computer with a cable to it, and ten minutes. Do this before the switch is part of the field.

## Steps

1. Plug the computer into port 8. Give it the address `192.168.2.5`, mask `255.255.255.0`.
2. Open `http://192.168.2.10` in a browser. That is the switch's address from the factory. It asks for a password: there is none yet.
3. Set a password of your own. Write it down.
4. Under **System → IP Address**, set `10.0.100.3`, mask `255.255.255.0`. Leave its VLAN at 1. The page is then gone, because your
   computer is on the old network.
5. Leave **SNMP** on, as it is from the factory. Galaxia Field reads the ports with it.
6. Plug the field computer into port 8 and open **Galaxia Field → Setup**. Under **Switch** choose **HP ProCurve 1700**, the address
   `10.0.100.3`, and type the password in **Web page password**. Press **Save**.
7. Press **Identify the switch**. You should see its model.
8. Open the **Network** tab. The map shows the switch with a light at each port that has a link.

Then plug the cables in as the table in **Setup → Switch ports** says, and [switch the mode](modes.md#switch-the-mode).

## How a change of mode goes

Galaxia Field fills in the switch's pages as a browser would: first it adds ports to their new VLANs, then it sets which VLAN each port's
ordinary traffic belongs to (the PVID), and only then it takes ports out of the old ones. It reads each page back, and checks the
result over SNMP.

If that does not work, the step says why and shows **Set these on the switch's own web page, then press Done**, with only what is left to do. When
the switch has it, the change goes on by itself.

## Good to know

- **The field network is VLAN 1 on this switch.** Its own page can only be reached from VLAN 1, and that cannot be changed.
- Ports that the field does not use are in the field network, unless you put them in a VLAN of your own. Those
  [stay there](modes.md#ports-that-are-not-the-fields).
- It cannot switch a port off, or let a port follow a team. The map does not offer those choices.
- Its "Rate Limits" page limits broadcast storms, not a team's traffic.
- It has no rules between two computers in one VLAN: for that see [Which computers can open which](../computers.md).

## If it does not work

| What you see | Do |
|---|---|
| The switch does not answer at `10.0.100.3` | Is the field computer in a port of VLAN 1? Galaxia Field also looks for it at the factory address, and says so on the **Field** tab |
| **The switch did not take the password** | The password of the switch's page, in **Setup → Switch** |
| The map shows computers without their ports | SNMP is off, or its read community is not `public`: type yours in **SNMP read community** |
| The factory address and another device's are the same | Set up one switch at a time |

For how the web page works inside, see `fieldctl/hp1700web.go` in
[the repository](https://github.com/Galaxia5987/galaxia-fms/blob/main/fieldctl/hp1700web.go).
