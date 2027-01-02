---
title: Enables that left no film
description: Why an enable of the robot has no film, what Galaxia saves afterwards by itself, and how to make sure the next one is recorded.
---

# Enables that left no film

The cameras record every enable of the robot. This page is for when one is missing: what the program does about it by itself, what each
reason means, and how to get the next one.

> [!NOTE]
> **Tried in simulation only**, with a pretend robot and simulated cameras. Tell us how it went with real ones:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

## What happens by itself

1. The camera program asks the FMS about twice a second whether the robot is enabled, and films from 3 seconds before until 5
    seconds after.
2. Some seconds after each enable it compares its recordings with what the FMS saw.
3. Is one missing, it is saved from **the last minute, which the cameras keep in memory**. So a very short enable, or one while the
    network was gone for a moment, still gets its film.
4. Is that minute over too, there is an entry without a film. It has what the robot told, and says why there is no film.

This goes back 15 minutes. What is older is only listed. What you deleted does not come back.

**Nobody can tell of an enable that began and ended while the FMS was not running.** Only the robot's own log knows it
([log files](../log-files.md)).

## Where it is said

- **Recordings** on the cameras page (<http://localhost:8791>): **... enables have no film**. Press it to see when and why.
- On the entry itself: **No film:** and the reason.

## What the reason means

| It says | What happened | The next time |
|---------|---------------|---------------|
| **No camera sent a video** | No camera was live | [If there is no picture](no-picture.md) |
| **The camera program was not running, or did not reach the FMS yet** | The computer had just started, or the program was ended | Sign in to Windows some minutes before. Is *Start by itself* ticked on the camera setup page? |
| **The cameras had only just started** | The same, for the cameras | Wait until the light says **Ready** |
| **The FMS did not answer the camera program** | The FMS or the network was gone for more than a minute | The network between the two computers |
| **The camera program heard of it too late** | The last minute was over already | If it happens often: an [issue](https://github.com/Galaxia5987/galaxia-fms/issues) |
| **Matches are not recorded on this computer** | Somebody started the program with `-record-matches=false` | Take that option out of its settings |
| **Not recording: the disk has less than 5 GB free** | The disk is full | Make room. **Change** under *Recordings* limits how much the films take |

## If nothing is recorded at all

Look at *Recordings* and at the [recording light](../recording-light.md). Then, in this order:

1. **Is it turned on?** *Recordings*, **Change**: **Record every time the robot is enabled, also without a match or practice**.
2. **Does the FMS know the robot?** It is the FMS that says when the robot is enabled. Its page Run → Robot has to show the robot as
    connected ([the robot's data](../robot-data.md)).
3. **Do people sign in to your FMS?** Then the camera program needs an API token of the role **Team**. Without it the page says **The robot is not recorded when it is enabled**.
    Make the token in the FMS under Setup → Accounts, run `galaxia-cameras-setup.exe` again on the driver station computer, and give it
    there ([the steps](../installing.md#the-cameras)).
4. **Is the FMS older than 1.3.0?** It does not know the robot yet: [update it](../installing.md#updating).

## Before something that you must not miss

Press **Record** on the cameras page yourself. A recording by hand runs for up to 3 hours, and it does not hang on the FMS. Look that the
light is red.

And **Save last 30 s** saves what has just happened, also when nothing was being recorded.

## Where to go next

- [The recording light](../recording-light.md)
- [How long recordings stay](../cameras.md#matches-and-practice-are-recorded)
