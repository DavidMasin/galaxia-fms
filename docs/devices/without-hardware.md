---
title: Try it without hardware
description: Use virtual devices or the device simulator to try sensors, lights and stop buttons before you build them.
---

# Try it without hardware

Everything in the FMS can be tried with devices that do not exist. This page is for learning how devices work, and for trying your
field's rules at home before you build anything.

## Before you start

Only the FMS, on any computer. Nothing on a real field changes, unless you do this on the field's own FMS: then a virtual device
counts like a real one.

## Make a virtual device

1. Open **Setup → Devices** and press **Virtual devices**.
2. Press one of the seven kinds: **Button**, **Beam-break counter**, **E-stop box**, **Analog sensor**, **RFID reader**,
    **LED strip (30 px)** or **Stack light (4 relays)**. Give it a name and press **Create**.
3. It waits for approval, as a real board does. [Add it](add-a-device.md) on **Setup → Field electronics**, with a job.
4. Go back to **Virtual devices** and use it: **+1** on a counter, **Press** or **Hold** on a button, **STOP** on a stop box. Lights
    show there what a real one would show.
    ![The Virtual devices page with a button, a stop box and an LED strip](../images/devices/virtual-devices.png)

On **Setup → Field electronics**, **Add a device → Just try it** makes the same devices.

It keeps running when you close the page, and is gone when the FMS stops. **Switch off** acts as if its power was cut. On a stop box
you can also switch off the **heartbeat**, and watch the FMS stop that robot within a second.

Your own device is not in the list? Open **Or paste a manifest** and describe its parts
([manifest](../devices.md#manifest)).

## Play a match with it

1. Choose the game on **Setup → Settings**, tab **Game**. **Ball Count** is the simplest.
2. Open **Tournament → Match play** and press **Bypass** at all six stations.
3. Press **Start match**, go to **Virtual devices** and press **+1**. The score goes up.

To see a whole match in a moment, use **Setup → Automation**, tab **Try without hardware**
([What the field does by itself](../automation.md)).

## Pretend to be a board on the network

The command `device sim` connects over the network as a real board does. That also tests the address, the port and the
firewall. Save this as `manifest.json` in the folder with the FMS program:

```json
{
  "proto": 1,
  "id": "beam-red-1",
  "name": "Red goal beam break",
  "channels": [
    { "id": "count", "dir": "in", "type": "counter", "name": "Balls through goal" }
  ]
}
```

Then open a second terminal in the folder with the FMS program, and use the address of your FMS. On Windows, write
`.\galaxia-fms.exe` for `./galaxia-fms`:

```sh
./galaxia-fms device sim --broker localhost:1883 --token any-secret --manifest manifest.json
```

It says:

```text
Device beam-red-1 (1 channels), connecting to localhost:1883. Type help for the commands.
Connected to localhost:1883.
Waiting for approval: approve beam-red-1 on the Devices page (Setup > Devices).
```

Let it in, and it says `Approved: inputs count from now on.` Now type:

| Type | What it does |
|------|--------------|
| `in count +1` | One more on a counter |
| `in button 1` | Sets an input: 0 or 1, a number, or a text |
| `hb off` | Stops the heartbeat of a stop box, as a frozen board would |
| `status` | Says whether it is connected and approved |
| `quit` | Ends it |

## Two more

- **A ready-made device:** `galaxia-device-setup` acts as any of them, with its cable pulled or its power cut
    ([Ready-made devices](ready-made.md#try-one-before-you-buy-anything)).
- **A phone:** open `/panels/element` of the FMS on a phone. It becomes a counter, a button and a light. **Add a device → A phone or
    tablet** shows a code to scan.

## What this does not tell you

It tests your rules, and with `device sim` your network. It says nothing about wires, Wi-Fi range, supplies or how a sensor behaves in
the sun. [Check the field](look-after.md#check-the-field) with the real devices before you rely on them.
