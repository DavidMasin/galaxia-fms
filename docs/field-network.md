# The field network

Robots, driver stations and the FMS meet on the field network. Something on it has to give each team its own
addresses and route driver stations to the FMS; which device does that decides how the FMS is set up. There are
three setups, chosen on Setup → Settings → Field:

| Setup | Access point | Switch | Routes and gives out addresses | Configure the access point | Configure the Layer 3 switch |
|-------|--------------|--------|--------------------------------|----------------------------|------------------------------|
| [One ordinary network](#one-ordinary-network) | none, or set up by hand | any | whatever the network already has | off | off |
| [Layer 2 switch](#a-layer-2-switch-the-access-point-routes) | Vivid-Hosting field access point, practice-field firmware | Layer 2, VLANs set up once by hand | the access point | on | off |
| [Layer 3 Cisco switch](#a-layer-3-cisco-switch) | Vivid-Hosting VH-113 | Cisco Catalyst 3500-series | the switch, reconfigured for every match | on | on |

What the two settings do:

- **Configure the access point for every match**: before each match the access point is given each station's
  team as an SSID (the team number) and the team's WPA key, so a robot can only join its own team's network.
- **Configure the Layer 3 switch for every match**: before each match the switch gives each station's VLAN the
  addresses of its team and its DHCP pool. Cheesy Arena's own setup; only for the Cisco switch.
- With the Layer 3 switch configured, a driver station plugged into another team's station is told it is in the
  wrong one, and the field monitors show where it belongs. The FMS can tell because the switch gives each station
  the addresses of the team assigned to it, `10.TE.AM.x`. A driver station that reaches the FMS from an address
  that belongs to no team, such as the field network's own `10.0.100.x`, is never called wrong.

## A Layer 2 switch: the access point routes

A Layer 2 switch carries VLANs but cannot route between them or hand out addresses, which is what the Cisco switch
does in Cheesy Arena's setup. Vivid-Hosting's practice-field firmware for its access points moves that work onto
the access point. This section follows an answer on the Chief Delphi forum
([topic 472122](https://www.chiefdelphi.com/t/472122)) describing a field set up this way. The firmware variant
was a beta, and on 2026-11-30 Vivid-Hosting's
[beta page](https://frc-radio.vivid-hosting.net/advanced-topics/beta-release-candidates) listed no public builds:
ask Vivid-Hosting for it.

**The access point.** A Vivid-Hosting VH-113, or a VH-109 running its field firmware, with the practice-field
variant installed. That variant turns on IP routing and a DHCP server on the access point.

**The switch**, configured once by hand; it never changes between matches and the FMS never touches it:

- Each station's port is an access port in its station's VLAN. The numbering Cheesy Arena's switch uses, and the
  one the forum answer describes, is:

  | Station | Red 1 | Red 2 | Red 3 | Blue 1 | Blue 2 | Blue 3 |
  |---------|-------|-------|-------|--------|--------|--------|
  | VLAN    | 10    | 20    | 30    | 40     | 50     | 60     |

  Check the numbering against the access point's firmware notes: what matters is that a station's port and its
  SSID on the access point share a VLAN.
- The access point's port is a trunk with all six VLANs tagged, and one more VLAN untagged (native) for the field
  network itself. Call it VLAN X.
- The FMS computer's port is an access port in VLAN X.
- No routing on the switch.

**The FMS computer** needs the address driver stations look for, with the access point as its gateway:

| Address | Mask | Gateway |
|---------|------|---------|
| 10.0.100.5 | 255.255.255.0 | 10.0.100.2 (the access point) |

On Windows, in an administrator's command prompt (the adapter's name is in the first command's list):

```bash
netsh interface show interface
```

```bash
netsh interface ipv4 set address name="Ethernet" static 10.0.100.5 255.255.255.0 10.0.100.2
```

**Galaxia**, on Setup → Settings → Field:

- Configure the access point for every match: on. Access point address `10.0.100.2`, its API password, and the
  channel.
- Configure the Layer 3 switch for every match: off. The switch fields can stay empty.
- For practising with the same robots over several matches, also "Keep teams on the access point between
  matches", so that loading the next match does not take their radios off it.

In Cheesy Arena this setup needs its code changed so that the switch is not configured; in Galaxia that is the
second setting.

**What has been seen.** On 2026-11-27 a field ran this way: a VH-109 reporting the firmware
`VH-109_AP_PRACTICE_1.2.9` at 10.0.100.2, with Galaxia's "radio only" setting, which these two settings replace.
The FMS saw the robot through the access point, and the driver station connected once a VLAN on the switch was put
right ([WORKLOG.md](https://github.com/Galaxia5987/galaxia-fms/blob/main/WORKLOG.md), 2026-11-27).

**The wrong-station check is off** in this setup, as it was with "radio only". Upstream Cheesy Arena makes it
whenever the access point is configured, which is right if the access point gives each station's VLAN the
addresses of its team and routes them to the FMS unchanged. That has not been seen here: it depends on the
firmware and on whether driver stations take their address from it or have a fixed one, and a field that works
without the check should not start telling driver stations they are in the wrong place.

## The per-team bandwidth limit

FRC fields hold each robot to a share of the Wi-Fi (4 Mbps for years). On this field nothing can do that: the access
point's API ([frc-radio-api](https://github.com/patfair/frc-radio-api)) takes SSIDs, keys, a channel and VLANs but no
bandwidth cap, and the ProCurve 1700's only "rate limit" is broadcast storm control in frames per second, one value for
every port. So Galaxia can watch instead. It is optional: Setup > Settings > Field has **Limit each team's bandwidth**, off
by default, and **Team bandwidth limit (Mbps)**, 4 unless changed and kept while the limit is off. While it is off
nothing is shown, recorded or published. While it is on, each second the access point reports every robot's traffic, sent and received together, as a five-second
average; a team over the limit is shown in red on Match Play and both field monitors, the FMS-style monitor says how
long it has been over in the match, the FMS log says when it went over, and a `station.bandwidth` event is published
when it goes over and when it comes back under (with its peak and its time over the limit since the match started).

A team that wants to know how it does on a real field still has to keep its own traffic down: on this field nothing
drops its packets when it goes over.

A cap would need something in the path of the traffic that can shape it: a switch with per-port rate limits (some
CLI-managed ProCurves have `rate-limit all`; each driver station's port carries its team's traffic, though not
traffic the robot sends to anything else), or a router between the driver stations and the access point.

In the simulated field (`galaxia-fms -simulate-access-point`, which `start-simulation.bat` uses) a pretend access point
inside the FMS links every team put on it, with traffic between 1 and 3 Mbps. While the limit is on, Red 2 and Blue 2
also go over 5 Mbps for ten seconds in every minute.

## A Layer 3 Cisco switch

Cheesy Arena's setup, unchanged: a Vivid-Hosting VH-113 access point and a Cisco Catalyst 3500-series switch,
loaded once with [`switch_config.txt`](https://github.com/Galaxia5987/galaxia-fms/blob/main/switch_config.txt). For every match the FMS logs into the switch over
Telnet and gives VLANs 10 to 60 their team addresses (`10.TE.AM.4`) and DHCP pools; the switch routes them to
the FMS on VLAN 100 and its access list lets through only what a driver station needs. Turn both settings on, and
fill in the switch's address and password. Upstream Cheesy Arena moved this to SSH with a username on
2026-11-17; Galaxia still uses Telnet.

SCC switches, if the field has SSH-capable switches in its station consoles, can turn the station ports off while
the network is reconfigured. That setting works with either of the other two.

## One ordinary network

Both settings off: the FMS configures nothing. Driver stations reach it at `10.0.100.5`, so the FMS computer needs
that address on whatever network the driver stations are on, and the wrong-station check is off. This is the setup
for a practice field where teams bring their own radios. The FMS listens for driver stations on `10.0.100.5`
only; `-dev` makes it listen on every address of the computer, for a driver station on the same computer.
