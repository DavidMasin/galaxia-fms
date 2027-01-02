---
title: One ordinary network
description: The simplest setup for Galaxia FMS, any router or switch, with teams that bring their own radios.
---

# One ordinary network

The simplest setup: every computer is on one network, and Galaxia configures nothing. Use it when teams bring robots that
already have a radio of their own, or to try Galaxia with one or two driver stations.

Nothing keeps teams apart here, and Galaxia does not see the robots' radios. For six robots on one field radio use
[a Layer 2 switch](layer-2-switch.md).

## What you need

- A field computer with Galaxia FMS ([Installing](../installing.md)).
- Any switch or router, and a cable for each computer.

## Steps

1. **Give the field computer the address `10.0.100.5`.** Driver stations look for the FMS there and nowhere else. On
   Windows, open a Command Prompt as administrator and find the name of the network adapter:

    ```bash
    netsh interface show interface
    ```

    Then, with that name in place of `Ethernet`:

    ```bash
    netsh interface ipv4 set address name="Ethernet" static 10.0.100.5 255.255.255.0
    ```

    This replaces the address that adapter had. To go back: `netsh interface ipv4 set address name="Ethernet" dhcp`.

2. **Start Galaxia FMS.** Open **Setup → Settings**, the **Field** tab, and check that **Configure the access point for every
   match** and **Configure the Layer 3 switch for every match** are both off. They are off in a new Galaxia.

3. **Let each driver station computer reach `10.0.100.5`.** It needs an address on the same network as well as the one for
   its robot. With one network adapter for both, add a second address, such as `10.0.100.21`, in Windows' settings for
   that adapter. Each computer gets its own number. Do not use 2, 3, 5 or 9.

4. **Check it.** On the driver station computer open `http://10.0.100.5:8080`. You should see Galaxia's page. Then open the
   Driver Station: within a few seconds it shows that it found an FMS, and on **Match Play** the **DS** box of its team's station
   turns green once that team is in the loaded match.

## Good to know

- Galaxia does not say that a driver station is in the wrong place. That check needs
  [the Cisco switch](layer-3-cisco.md).
- Galaxia FMS listens for driver stations on `10.0.100.5` only. To use a Driver Station on the same computer, start Galaxia with
  `-dev`, which listens on every address.

## If it does not work

| What you see | Do |
|---|---|
| `http://10.0.100.5:8080` does not open from another computer | Windows' firewall on the field computer: let Galaxia in on private **and** public networks. See [Ports and firewall](ports.md) |
| It opens, but the Driver Station does not find the FMS | The firewall again: TCP 1750 and UDP 1160. And check that the team number in the Driver Station is in the loaded match |
| Another computer also has `10.0.100.5` | Only the field computer may have it |

Next: [Running matches](../running-matches.md), or [the robot and the programmers](../programming.md).
