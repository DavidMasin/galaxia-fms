---
title: Ask, or report a fault
description: Where to ask about Galaxia FMS, what to attach so that somebody can help, and what never to attach.
---

# Ask, or report a fault

For anybody who did not find the answer here. A good report takes five minutes and saves days.

**Where:** the project's [issues on GitHub](https://github.com/Galaxia5987/galaxia-fms/issues). You need a free GitHub account. Search first: somebody may have
had the same.

> [!CAUTION]
> Issues are public. Everybody can read what you write and attach, for good. Read [what never to attach](#never-attach) first.

**A stop did not stop a robot?** Do not drive that robot again until you know why. Report it first of all, and put "stop" in the title.

## What to write

1. **What you did**, step by step.
2. **What you saw**, in the exact words of the screen, and what you expected.
3. **When**, so that it can be found in a log.
4. **The version**: in Galaxia Field under **Setup**, **Version and updates**.
5. **The mode**: FMS mode, FMS mode with the driver stations in control, or Normal mode.
6. **Your equipment**: the switch, the field radio, the robot's computer, and whether they are real or simulated.
7. Whether it happens again when you do the same.

It also helps to hear that something **works**. Most of Galaxia has run only in simulation.

## What to attach

Open each file in Notepad and read it before you send it. These files have names, network addresses and computer names in them. Take out what should
not be public.

| What | Where it is | What is in it |
|---|---|---|
| The report of the first evening | **Setup → First evening**, **Save the report** | Your answers, the equipment, what was wrong, what was done. Also names of people and addresses. No passwords or keys |
| The health of the field | Galaxia Field, **Health** tab, **Download report** | How each connection did over the event |
| A picture of the screen | Windows key + Shift + S | Crop it to what matters |
| A log | [Below](#the-logs) | What the program did |

### The logs

| Program | File | Folder |
|---|---|---|
| Galaxia Field | `galaxia-field.log` | `C:\ProgramData\Galaxia` on the field computer |
| Galaxia FMS | `galaxia-fms.log` | The same |
| Galaxia Driver Station | `galaxia-ds.log` | `%LOCALAPPDATA%\Galaxia` on the driver station computer |
| Installing and updating | `switch.log` | The programs' folder |

Type the folder into the address line of Windows Explorer. Send the part around the time it happened, not the whole file.

## Never attach

- **Passwords and keys**: Wi-Fi passwords, a robot's Wi-Fi key, API tokens, stream keys.
- **A backup of the field** (`.galaxia-field.json`), with a password or without.
- **The database** (`event.db`) and its copies. The accounts are in it.
- **Settings files** (`galaxia-field.yaml`, `galaxia-ds.yaml`). They hold passwords and keys.
- **The WPA keys report**, the cards and QR codes of invitations, or a picture that shows one.
- **Films or pictures of people** who did not say yes.

If you posted one by mistake, deleting it is not enough. Change that password or key.

## Changing something yourself

The code is open to read, and a fix is welcome as a pull request. Read the [licence](https://github.com/Galaxia5987/galaxia-fms/blob/main/LICENSE) and the
[notice](https://github.com/Galaxia5987/galaxia-fms/blob/main/NOTICE.md) first, then [for developers](../architecture.md).
