---
title: Add a device
description: Let a new field device into Galaxia FMS, name it, give each part a job and try it, step by step.
---

# Add a device

How to let a device into the field and give it something to do. It is for the person who sets up the field, on a computer
or a phone, and takes two minutes for each device.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real board yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## Before you start

- The FMS is running, and the game you play is chosen on **Setup → Settings**, tab **Game**. The jobs you can choose come from
    the game.
- The device has its program and is set to the FMS computer's address: a [ready-made device](ready-made.md), a board with
    [your own program](../tutorial-first-sensor.md), or a [simulated one](without-hardware.md).
- Nobody has started a match. Jobs cannot be changed during one.

## Step by step

1. **Switch the device on.** Open **Setup → Field electronics**. After up to half a minute it appears under **New here**.
    ![A new device waiting under New here, with the buttons Set it up and Not ours](../images/devices/waiting.png)
2. Press **Set it up**. Do you have several boards on the table? Press **Let it in and make it blink**, to be sure
    that it is the one in your hand.
3. **Name it** as you would call it on the radio, such as "Red goal sensor". Choose **where it is**: a side, a station, the
    middle of the field. The place also decides what is suggested in the next step.
    ![The step Name it, with a name and buttons for the places](../images/devices/name-it.png)
4. Press **This is ours, go on**. The device is let in now. It still does nothing.
5. **Choose what it does.** Each part of the device has a line. Press **Choose**, pick a job, answer its questions and press
    **Use this**. A ready-made device suggests its job, so often there is only **Use this** left to press. A part you do not
    need can stay without a job.
    ![Choosing the job Count game pieces: Balls, for Red](../images/devices/choose-a-job.png)
6. Press **Next** and **try it**: press the button, pass a hand through the beam, or press **Show** for a light and say
    whether you saw it. The page ticks each part off. While you try it, its buttons do nothing to the field; stops always work.
    ![The step Try it, with the counter ticked off](../images/devices/try-it.png)
7. Press **Next**. Turn on **A match waits for it** if no match may start without this device. Press **Done**.

## The jobs

| The part is | It can |
|-------------|--------|
| A button, switch or sensor (on or off) | Count game pieces, mark something done, be a yes for as long as it is on, set a result, run a timer, start or abort a match, say that the field is ready, signal the crew, post the score, load the next match, stop a robot or the field |
| A counter | Count game pieces |
| A measurement, such as a scale | Put its value into the score, or act as a switch from a reading you choose |
| A tag reader | Set the result that the tag names |
| A lamp, a relay or an LED strip | Follow the match by itself (**Field lights**). A lamp or relay can also be on while one thing is true, or go on for a moment, as a horn does |
| A display | Show the match clock, a score or a team number |

You only see the jobs that fit the part and the game. A scoring job is missing? The game decides what devices may change:
an element needs `device` in its `edit` list ([game definition](../game-definition.md)).

A phone or tablet can never start a match or stop a robot.

## More than one of the same

- **For the other side:** open the new device, and under **Do the same as another device** choose the first one and press
    **Copy for the other alliance**.
- **Labels:** **Print its label** makes a sticker with a code. Scanning it opens the device's page.
- **Map:** **Put it on the map** shows everybody where it is.

## By hand

**Setup → Devices** does the same without the guide: press **Approve**, then make the rule on **Setup → Bindings**. Its button
**Add device** works the other way round: it makes the device first and shows its **token**, the device's password, once.
Put the token into your program, and the device is let in as soon as it connects.

## If it does not work

| You see | Do |
|---------|----|
| The device does not show up | Does it have power? Is it on the devices' Wi-Fi, which must be 2.4 GHz for an ESP32? Does it have the FMS computer's address? Does Windows Firewall let `galaxia-fms` through (port 1883)? The page lists the same under **It does not show up** |
| "MQTT is turned off in Settings" | **Setup → Settings**, tab **Field**, **Field Devices**: set the MQTT port to 1883 |
| "It is refused, because it came back with another key" | The board was erased and made a new token. If it is the same board, press **It is the same board** |
| You pressed **Not ours** by mistake | Open **Blocked devices** at the bottom of **Field electronics** and press **Let it wait again** |
| The score does not move | A job that scores works only during a match. Look at the device's page: it says what the FMS did not take, and why |

## Next

- [Score from a sensor](score-from-a-sensor.md): rules the guide does not offer
- [Lights and LED strips](lights.md)
- [Look after the devices](look-after.md): check the whole field before an evening
