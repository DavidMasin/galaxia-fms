---
title: The field in 3D
description: See where the robot and the balls are in 3D, live or in a recording, worked out from the field cameras. It only looks.
---

# The field in 3D

Galaxia can work out from the cameras' pictures where the robot and the balls are, and draw them in 3D. This is for a team that wants to
see the robot's path, live or after a run. Nothing is put on the robot.

> [!NOTE]
> **Tried in simulation only.** This has not run with real cameras or a real robot yet. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

**It only looks.** It reads the cameras on the driver station computer and sends nothing to the robot, the FMS or the internet. The program
that can drive a robot is [something else](robot-follow.md).

![The robot and the balls of a pretend field in 3D, with the robot's path and the two cameras](../images/field-3d.jpg)

## What you need

- Two or more cameras that see the same floor.
- Their places, [measured](choosing-and-placing.md#measure-their-places), and still true: no camera was moved since.
- **Python 3.12 or newer** on the driver station computer, from [python.org](https://www.python.org/downloads/), and the internet
    once, for about 100 MB.
- About half a processor core for two cameras.

## Look at the example first

Open the cameras page (<http://localhost:8791>) and press **3D field**. **Show an example** needs no camera and no setup.

## Set it up

Not during a match. It takes a few minutes.

1. Press **3D field** on the cameras page.
2. If it asks where the cameras hang, give it `positions.json` and `field-map.json`: on the cameras page, **Aim the cameras**, then
    **Measured places**. Without the drawing of the field it shows the floor that the cameras see.
3. Press **Set it up and turn it on**. The page says what it is doing, and then shows the field.
4. **Try a recording first.** Choose one at the bottom, at **Recording**, and compare with its film: is the robot where the film shows it?
5. Then choose **Live cameras**, and look at Windows' Task Manager for a minute. If the computer has too much to do, press **Turn off**.

From then on it starts with the camera program.

With two or more robots, press **Name** with a team's number and then click that robot. A question mark behind a name means that
two robots touched and may have changed places.

## What it cannot do

- **Say which way the robot looks.** It is drawn round for that reason.
- **Tell people from robots for certain.** Somebody who walks on the field can show up as a second robot.
- **Place balls in the air.** They are drawn at a wrong place on the floor.
- **Count points.** Nothing of it goes into the score.

With pretend pictures the robot was 10 to 23 cm off in the middle. Real pictures are worse, and the cameras' places are not exact either.

## If it does not work

| You see | What to do |
|---------|-----------|
| **Where do the cameras hang?** | The measured places are missing: step 2 |
| **Python 3.12 or newer is not on this computer.** | Install it, and press the button again |
| The robot is beside where the film shows it | A camera was moved: measure the places again |
| No robot | Do two cameras see it? Is it light enough? |

How it works, its numbers, and how to add a new game: [its guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/tracker/README.md).

Next: [choose and place the cameras](choosing-and-placing.md) so that two see the same floor, or [all cameras at once](../all-cameras.md).
