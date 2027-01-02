---
title: The cameras do not work
description: No camera picture, nothing recorded, an amber recording light, or films that do not arrive in DogLog. What to do about each.
---

# The cameras do not work

For whoever looks after the cameras. Work at the driver station computer: the cameras page is `http://localhost:8791` there, and opens on no other
computer unless you allow it.

## The recording light is amber

Press the words beside it. They say what is wrong and what to do.

| The light says | Do this |
|---|---|
| **... sends no pictures** | [No camera picture](#no-camera-picture) |
| **... is black**, **... shows nothing** | Look for something over the lens, and at the light in the room. Then pull the camera's plug and put it back |
| **... is frozen** | Pull the camera's plug and put it back |
| **... is far too dark** | Turn on the light. If the exposure was locked on the setup page, let the camera choose by itself |
| **... is late**, **... is far behind** | Close other programs on its computer. Use a cable in place of Wi-Fi |
| **... sends no video** | Turn the camera off and on again on the cameras page |
| **Nothing starts by itself, ...** | The FMS does not answer, or wants an API token. [Below](#nothing-was-recorded) |
| **Nothing is written** | Press **Record** on the cameras page. If that does not help, restart the camera program |
| **The disk is nearly full**, **The disk is full** | Make room, or delete recordings. Below 5 GB free nothing is recorded |
| **The disk does not answer**, **The disk has a problem** | Look at the disk. Restart the computer if it stays so |
| **DogLog has not been reached for an hour** | The films are safe on this computer. Look at its internet |

The light speaks of the cameras only. It never says whether a robot is enabled.

## No camera picture

1. **The page itself does not open:** the camera program does not run. Start `start-receiver.bat`.
2. **Not plugged in:** plug the camera in again. It comes back by itself.
3. **The camera keeps stopping:** another USB port, no hub, a shorter cable.
4. **This USB port carries too much already:** put one camera into another port of the computer itself.
5. **... wants to send pictures:** a camera computer is new here. Compare the code with the one on that computer's setup page, then press **Let it in**.
6. **Windows' firewall keeps out the cameras:** press **Open the setup page**, then **Let them in**.
7. **The Pi gets too little power:** give it its own power supply, and a shorter and thicker cable.
8. **A phone as a camera:** its page is closed or the phone is asleep. Open the page on it again.

Every warning is in [What the warnings mean](../cameras.md#what-the-warnings-mean). `check.bat` in the camera programs' folder goes through everything on one
computer.

## Nothing was recorded

Galaxia FMS tells the cameras when a robot is enabled, so it has to run and to answer.

1. Open Galaxia FMS on the field computer.
2. **The FMS wants a login**: this starts when the field gets its first account. In the FMS make an API token of the **Team** role
   (**Setup → Accounts**), run `galaxia-cameras-setup.exe` again, and give it there.
3. **Update Galaxia FMS**: recording every enable needs 1.3.0 or newer.
4. Until it works, press **Record** on the cameras page.

The list of recordings also shows enables without a film, and why: **The camera program was not running**, **The cameras had only just started**, **Not kept: enabled only
for a moment**. After an enable, a film can still be made from what the cameras remember, if the program hears of it soon.

## The film does not fit the robot's values

See [Check that a film fits the robot's log](../cameras.md#check-that-a-film-fits-the-robots-log).

## A recording does not arrive in DogLog

Open `http://localhost:8791/doglog` on the driver station computer and press **Check everything**. The first line that is not **Works** says what to do.
[What each line mostly means](../doglog.md#when-something-does-not-work).

For one recording, look at the recording itself: it says why, and **Send again** puts it back. Uploads are slow during a livestream.

## The livestream stops or stutters

See [Livestream: when something is wrong](../live-stream.md#when-something-is-wrong).

## Still wrong?

- [The field cameras](../cameras.md) · [The recording light](../recording-light.md) · [Tell us](report-a-fault.md)
