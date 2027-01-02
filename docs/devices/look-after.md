---
title: Look after the devices
description: Check the whole field before an evening, read a device's health, replace a broken board and update its firmware.
---

# Look after the devices

How to find out in a few minutes whether every sensor, button and light works, what a warning means, and how to swap a broken
board. It is for the person who keeps the field running.

> [!NOTE]
> **Tried in simulation only.** This has not run on a real board yet. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## How each one is doing

**Setup → Field electronics** shows every device with one word.

![Field electronics with the devices and their state](../images/devices/field-electronics.png)

| Badge | Meaning |
|-------|---------|
| **Working** | Nothing to do |
| **Not finished** | Something is left, such as a part without a job or one that nobody has tried |
| **Look at it** | It works, and may not go on doing so |
| **Does not work** | It needs you now |

Press a device to read what is wrong, what to do, and what happened to it since the FMS started.

| It says | Usually it is |
|---------|---------------|
| "Not connected" | No power. Then the Wi-Fi |
| "Weak Wi-Fi" | Too far from the access point, or metal in between. It warns under -75 dBm |
| "Lost its connection 3 times in half an hour" | Wi-Fi too far away, or a weak supply |
| "Restarted by itself 2 times in half an hour" | A weak supply or a loose plug. After a crash: newer firmware |
| "... stays on" | The sensor is blocked, or a button or its wire is stuck, for 2 minutes |
| "Battery at ..." | Charge it. It warns under 20 % |
| "A job does not work" | The game or the device changed. Give that part a new job |
| "A stop is held" | See [What a stop button does](stop-buttons.md#after-a-stop) |

## Check the field

Do this before every event, with a phone in your hand.

![The field check on a phone](../images/devices/field-check-phone.png){ width="320" }

1. Open **Setup → Field electronics** on your phone and press **Check the field**.
2. Walk from device to device. Press each button and release it, pass something through each beam, press and release each stop.
    The page ticks it off by itself.
3. For a light, press **Show** and then **It works** or **It does not**. Something that moves does so only while you hold its
    button.

    > [!WARNING]
    > Look at the part before you hold the button, and keep hands away from it.

4. Go on until the page says **Everything works**.

While the page is open, buttons do nothing to the field, so you can press the start button without starting a match. **Stops always
work.** The check ends when a match begins or when you leave the page.

## Replace a broken board

1. Switch the new board on, with the same parts on it. It appears under **New here**. Leave it there.
2. Open the **broken** device and press **Replace it**.
3. Under **The new one**, choose the new board. The page says which part takes over from which. It refuses if a part has no equal.
4. Press **Replace it**. The new board has the name, the place, the jobs and the lights. The old one is forgotten.
5. Press **Try it** before the next match.

Automations and the rules for moving parts go along.

**The same board, erased?** It comes back with a new key and is refused. Press **It is the same board** on its page.

## Update a board's firmware

Only for a board that can do it, such as the ready-made ones, and never during a match.

1. Open the device and press **Update its firmware**.
2. Press **Add a file** and choose the firmware, a `.bin` file, from your computer. Then press **Load this** beside it.
3. Leave the board switched on. It checks the file, restarts, and comes back after about a minute.

If something goes wrong it goes back to the old firmware. The file can be fetched from the FMS without signing in: never put a password
into firmware that you update this way.

## Take one away

| You want | Press |
|----------|-------|
| To keep it, but to do nothing with a part | The × beside its job |
| To refuse it from now on | **Block it** |
| To forget it and what it does | **Remove it**. If it connects again, it is a new device |

A match still waits for a device that is missing? It has a stop job, or **A match waits for it** is on.

## Next

- [Add a device](add-a-device.md)
- [What a stop button does](stop-buttons.md), before you let anybody near a moving part
