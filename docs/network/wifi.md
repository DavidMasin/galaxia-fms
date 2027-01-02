---
title: Wi-Fi for devices, phones and screens
description: A second, ordinary Wi-Fi for field devices, phones, tablets and TVs, so that the field radio stays free for robots.
---

# Wi-Fi for devices, phones and screens

Field devices, phones, tablets and TVs need a Wi-Fi of their own. The field radio is for robots only. Any cheap 2.4 GHz router does it. This page
is for whoever sets that router up.

## What you need

A Wi-Fi router, a cable, and ten minutes. If this router should also bring the internet, set it up as on
[Internet for the field](internet.md) instead.

## Steps

1. Open the router's page and set its **operation mode** to **Access Point**.
2. Give the Wi-Fi a name, and **a password of your own**.

    > [!IMPORTANT]
    > Galaxia's examples and its screen list use the name `galaxia-devices` and the password `galaxia-field`. Everybody can read that password here. Whoever is on this Wi-Fi
    > reaches the FMS, and the robot in normal mode. Choose your own, and put the same one into each device. Galaxia Field's list goes on
    > showing the example.

3. Let it give out the addresses `10.0.100.100` to `10.0.100.199`, mask `255.255.255.0`. Some routers cannot do that in access point mode. Then give each
   device a fixed address in that range.
4. Plug one of its **LAN** ports into switch port 9. That port is in the field network in both modes.
5. Join with a phone and open `http://10.0.100.5:8080`. You should see Galaxia's page.

## Devices

An ESP32, a Pico W or a Raspberry Pi joins this Wi-Fi and connects to the FMS at `10.0.100.5`, MQTT port 1883. Start with
[Your first sensor](../tutorial-first-sensor.md), or with a [device over a cable or USB](../devices.md#usb-serial).

## Phones and tablets

| Who | Opens |
|---|---|
| Scorers, and everybody who is not sure | `http://10.0.100.5:8080` |
| Head referee | `http://10.0.100.5:8080/panels/referee` |
| Each line referee | `http://10.0.100.5:8080/panels/referee?hr=false`. It asks for their name once |
| A phone that should be [a field element](../devices.md#phones-and-tablets-as-field-elements) | `http://10.0.100.5:8080/panels/element` |

QR codes for these are on the **Field** tab of Galaxia Field, under **Screens on the field Wi-Fi**, and in Galaxia under **Setup → Displays**. If Galaxia has
[accounts](../accounts.md), each phone signs in once.

## Screens: the audience display on a TV

Every TV, projector or laptop that has a browser can show a display, without a login.

1. Join the screen to this Wi-Fi.
2. Open `http://10.0.100.5:8080/display` on it. It shows a number.
3. In Galaxia, open **Setup → Displays** and choose what that number shows. Its address never has to be typed again.

The audience display is offered on black for a TV. For a [stream](../obs-and-streaming.md) it has a green background to cut out.

## If it does not work

| What you see | Do |
|---|---|
| The phone joins and Galaxia does not open | Is the phone's address `10.0.100.x`? If not, the router is in router mode, and hides everything behind its own address. Set it to access point mode |
| It has the right address and Galaxia still does not open | The [firewall](ports.md) of the field computer, or a rule on port 9 in the [network map](network-map.md) that keeps it out |
| The phone leaves this Wi-Fi by itself | It has no internet, so the phone looks for another. Tell it to stay, or switch mobile data off |
| Devices lose the connection | Too far, or too many on one channel. Choose another 2.4 GHz channel: 1, 6 or 11 |

Next: [Your first sensor](../tutorial-first-sensor.md), or [Internet for the field](internet.md).
